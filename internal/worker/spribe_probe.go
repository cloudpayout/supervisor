package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// aviatorNextCDPTargetRE matches the live Spribe game host (real aviator-next or demo aviator-demo,
// on .com or rotating spribegamingNNN.click).
var aviatorNextCDPTargetRE = regexp.MustCompile(`(?i)^https?://aviator-(?:next|demo)\.spribegaming(?:\d+\.click|\.com)(?:[:/?#]|$)`)

// aviatorNextCDPTargetURL reports whether url is the aviator-next game CDP target.
func aviatorNextCDPTargetURL(raw string) bool {
	u := strings.TrimSpace(raw)
	return u != "" && aviatorNextCDPTargetRE.MatchString(u)
}

// pickFirstAviatorNextCDPTarget returns the first page target matching aviatorNextCDPTargetURL.
func pickFirstAviatorNextCDPTarget(infos []*target.Info) *target.Info {
	for _, info := range infos {
		if info == nil || info.Type != "page" || !aviatorNextCDPTargetURL(info.URL) {
			continue
		}
		return info
	}
	return nil
}

// isolatedWorldEval configures Runtime.evaluate inside one frame's isolated world.
// Scores uses a synchronous read (AwaitPromise false). Auto-cashout awaits the
// setting-autocashout.js Promise.
type isolatedWorldEval struct {
	WorldName    string
	AwaitPromise bool
}

// listPageFrames returns every frame from Page.getFrameTree on the current
// target (the worker root tab). The caller owns the deadline on ctx.
// Out-of-process Spribe iframes often appear here when chromedp.Targets does not
// list them.
func listPageFrames(ctx context.Context) ([]*cdp.Frame, error) {
	var frames []*cdp.Frame
	err := chromedp.Do(ctx, chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		res, err := cdp.Call(ctx, t, page.GetFrameTree, cdp.Empty{})
		if err != nil {
			return err
		}
		var walk func(*page.FrameTree)
		walk = func(ft *page.FrameTree) {
			if ft == nil {
				return
			}
			if ft.Frame.ID != "" {
				frames = append(frames, ft.Frame)
			}
			for _, child := range ft.ChildFrames {
				walk(child)
			}
		}
		if res.FrameTree != nil {
			walk(res.FrameTree)
		}
		return nil
	}))
	return frames, err
}

// sortTargetsByAviatorPriority orders CDP targets so aviator-next is tried
// before other Spribe hosts, then aviaport. Nil entries sort last.
func sortTargetsByAviatorPriority(infos []*target.Info) {
	slices.SortFunc(infos, func(a, b *target.Info) int {
		if a == nil || b == nil {
			if a == nil && b == nil {
				return 0
			}
			if a == nil {
				return 1
			}
			return -1
		}
		pa, pb := aviatorTargetPriority(a.URL), aviatorTargetPriority(b.URL)
		if pa != pb {
			return pa - pb
		}
		return strings.Compare(a.URL, b.URL)
	})
}

// pickPreferredGameFrame returns one game frame for a poll.
// match decides which URLs are game documents (aviatorTargetURL or the
// auto-cashout stand-in wrapper). When any matching frame is aviator-next or
// aviator-demo, aviaport loader URLs are skipped. Remaining frames are ordered
// by aviatorTargetPriority.
func pickPreferredGameFrame(frames []*cdp.Frame, match func(string) bool) *cdp.Frame {
	var game []*cdp.Frame
	hasNext := false
	for _, fr := range frames {
		if fr == nil || match == nil || !match(fr.URL) {
			continue
		}
		lower := strings.ToLower(fr.URL)
		if strings.Contains(lower, "aviator-next") || strings.Contains(lower, "aviator-demo") {
			hasNext = true
		}
		game = append(game, fr)
	}
	if len(game) == 0 {
		return nil
	}
	slices.SortFunc(game, func(a, b *cdp.Frame) int {
		return aviatorTargetPriority(a.URL) - aviatorTargetPriority(b.URL)
	})
	for _, fr := range game {
		if hasNext && strings.Contains(strings.ToLower(fr.URL), "aviaport.") {
			continue
		}
		return fr
	}
	return game[0]
}

// evaluateInIsolatedWorld runs js in a named isolated world of frameID.
// A JSON string result is unquoted; other return-by-value payloads are returned as text.
func evaluateInIsolatedWorld(ctx context.Context, frameID cdp.FrameID, js string, opt isolatedWorldEval) (string, error) {
	var raw string
	err := chromedp.Do(ctx, chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		world, err := cdp.Call(ctx, t, page.CreateIsolatedWorld, page.CreateIsolatedWorldParams{
			FrameID:   frameID,
			WorldName: opt.WorldName,
		})
		if err != nil {
			return err
		}
		returnByValue := true
		params := runtime.EvaluateParams{
			Expression:    js,
			ContextID:     world.ExecutionContextID,
			ReturnByValue: &returnByValue,
		}
		if opt.AwaitPromise {
			awaitPromise := true
			params.AwaitPromise = &awaitPromise
		}
		res, err := cdp.Call(ctx, t, runtime.Evaluate, params)
		if err != nil {
			return err
		}
		if res.ExceptionDetails != nil {
			return fmt.Errorf("evaluate exception")
		}
		raw = decodeEvaluateValue(res.Result.Value)
		return nil
	}))
	return raw, err
}

func decodeEvaluateValue(value []byte) string {
	if len(value) > 0 && value[0] == '"' {
		var raw string
		if err := json.Unmarshal(value, &raw); err == nil {
			return raw
		}
	}
	return string(value)
}

// matchTargetForFrameURL finds a CDP target whose URL equals frameURL or is a
// prefix of it, either direction (case-insensitive).
func matchTargetForFrameURL(infos []*target.Info, frameURL string) (target.ID, bool) {
	want := strings.ToLower(strings.TrimSpace(frameURL))
	if want == "" {
		return "", false
	}
	for _, info := range infos {
		if info == nil || info.URL == "" {
			continue
		}
		got := strings.ToLower(info.URL)
		if got == want || strings.HasPrefix(got, want) || strings.HasPrefix(want, got) {
			return info.TargetID, true
		}
	}
	return "", false
}
