package worker

import (
	"context"
	"net/url"
	"strings"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

const luckyJetHost = "1play.gamedev-tech.cc"

// luckyJetCDPTargetURL reports whether raw is the single Lucky Jet game context
// (https://1play.gamedev-tech.cc). Outer 1win.com play URLs are never matched.
func luckyJetCDPTargetURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return strings.EqualFold(u.Hostname(), luckyJetHost)
}

// luckyJetGameFrameURL matches the live 1play.gamedev-tech.cc host or loopback
// stand-in frame markers (?frame=luckyjet, ?frame=live, ?frame=1).
func luckyJetGameFrameURL(raw string) bool {
	if luckyJetCDPTargetURL(raw) {
		return true
	}
	if !isLoopbackURL(raw) {
		return false
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	frame := strings.ToLower(u.Query().Get("frame"))
	return frame == "luckyjet" || frame == "live" || frame == "1"
}

// pickFirstLuckyJetCDPTarget returns the first page or iframe target matching 1play.gamedev-tech.cc.
func pickFirstLuckyJetCDPTarget(infos []*target.Info) *target.Info {
	for _, info := range infos {
		if info == nil {
			continue
		}
		if info.Type != "page" && info.Type != "iframe" {
			continue
		}
		if luckyJetCDPTargetURL(info.URL) {
			return info
		}
	}
	return nil
}

// pickPreferredLuckyJetFrame returns the Lucky Jet game frame from Page.getFrameTree,
// preferring live 1play.gamedev-tech.cc over loopback stand-in markers.
func pickPreferredLuckyJetFrame(frames []*cdp.Frame) *cdp.Frame {
	var fallback *cdp.Frame
	for _, fr := range frames {
		if fr == nil || !luckyJetGameFrameURL(fr.URL) {
			continue
		}
		if luckyJetCDPTargetURL(fr.URL) {
			return fr
		}
		if fallback == nil {
			fallback = fr
		}
	}
	return fallback
}

// evalLuckyJetPaneScript evaluates an async pane script inside the single Lucky Jet
// game context: first matching CDP target, then Page.getFrameTree (target or isolated world),
// then loopback root document fallback.
func evalLuckyJetPaneScript(
	ctx context.Context,
	expr, worldName string,
	logTargets bool,
	isRetryable func(string) bool,
	debugFn func(string, ...any),
) (ok bool, step string, sawGame bool) {
	var lastRetryable string
	consume := func(where, urlStr, raw string, evalErr error) (finished bool, success bool, failStep string) {
		if evalErr != nil {
			debugFn("%s eval_err url=%s err=%v", where, urlStr, evalErr)
			return false, false, ""
		}
		if raw == "" {
			debugFn("%s empty url=%s", where, urlStr)
			return false, false, ""
		}
		parsed, perr := parseAutoCashout(raw)
		if perr != nil {
			debugFn("%s bad_json url=%s raw=%q", where, urlStr, truncateAutoCashoutRaw(raw))
			return false, false, ""
		}
		if parsed.OK {
			debugFn("ok url=%s", urlStr)
			return true, true, ""
		}
		if parsed.Step == "" {
			return false, false, ""
		}
		debugFn("step=%s url=%s", parsed.Step, urlStr)
		if isRetryable != nil && isRetryable(parsed.Step) {
			lastRetryable = parsed.Step
			return false, false, ""
		}
		return true, false, parsed.Step
	}

	listCtx, listCancel := context.WithTimeout(ctx, autocashoutTargetsProbe)
	infos, err := chromedp.Targets(listCtx)
	listCancel()
	if err != nil {
		debugFn("targets err=%v", err)
	} else {
		if logTargets {
			for _, info := range infos {
				if info == nil {
					continue
				}
				debugFn("cdp target url=%s game=%v type=%s", info.URL, luckyJetGameFrameURL(info.URL), info.Type)
			}
		}
		if info := pickFirstLuckyJetCDPTarget(infos); info != nil {
			sawGame = true
			if finished, success, failStep := evalAutoCashoutOnTarget(ctx, expr, info.TargetID, info.URL, consume); finished {
				if success {
					return true, "", sawGame
				}
				return false, failStep, sawGame
			}
		}
	}

	frameCtx, frameCancel := context.WithTimeout(ctx, autocashoutTargetsProbe)
	frames, ferr := listPageFrames(frameCtx)
	frameCancel()
	if ferr != nil {
		debugFn("frame_tree err=%v", ferr)
	} else if fr := pickPreferredLuckyJetFrame(frames); fr != nil {
		debugFn("frame_tree count=%d pick=%s", len(frames), fr.URL)
		sawGame = true
		if id, found := matchTargetForFrameURL(infos, fr.URL); found {
			if f, s, st := evalAutoCashoutOnTarget(ctx, expr, id, fr.URL, consume); f {
				if s {
					return true, "", sawGame
				}
				return false, st, sawGame
			}
		}
		probe, probeCancel := autocashoutEvalProbe(ctx)
		raw, evalErr := evaluateInIsolatedWorld(probe, fr.ID, expr, isolatedWorldEval{
			WorldName:    worldName,
			AwaitPromise: true,
		})
		probeCancel()
		if f, s, st := consume("frame", fr.URL, raw, evalErr); f {
			if s {
				return true, "", sawGame
			}
			return false, st, sawGame
		}
	}

	locCtx, locCancel := context.WithTimeout(ctx, autocashoutTargetsProbe)
	rootURL, locErr := chromedp.Run(locCtx, chromedp.Location())
	locCancel()
	if locErr == nil && isLoopbackURL(rootURL) {
		probe, probeCancel := autocashoutEvalProbe(ctx)
		raw, evalErr := chromedp.Run(probe, chromedp.Evaluate[string](expr, chromedp.EvalAwaitPromise))
		probeCancel()
		if f, s, st := consume("root", rootURL, raw, evalErr); f {
			if s {
				return true, "", sawGame
			}
			return false, st, sawGame
		}
	}

	if lastRetryable != "" {
		return false, lastRetryable, sawGame
	}
	return false, "", sawGame
}
