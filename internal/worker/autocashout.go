package worker

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

//go:embed scripts/setting-autocashout.js
var settingAutocashoutJS string

const (
	autocashoutBudget       = 90 * time.Second
	autocashoutDomWaitCapMS = 55_000
	autocashoutTargetsProbe = 2 * time.Second
)

var autocashoutLog func(string)

func BindAutoCashoutDebug(log func(string)) {
	autocashoutLog = log
}

var retryableAutoCashoutSteps = map[string]bool{
	"no_pane":              true,
	"no_auto_tab":          true,
	"automatic_row_hidden": true,
	"no_cashout_block":     true,
	"no_cashout_switch":    true,
	"no_spinner":           true,
	"spinner_disabled":     true,
	"no_input":             true,
	"no_bet_button":        true,
}

func autoCashoutStepRetryable(step string) bool {
	return retryableAutoCashoutSteps[step]
}

// SetAutoCashout runs setting-autocashout.js through the shared Spribe probe
// (spribe_probe.go): priority-sorted CDP targets, then one preferred frame from
// Page.getFrameTree. Scores uses the same helpers and tries every matching frame.
func SetAutoCashout(ctx context.Context, multiplier float64) error {
	deadline, cancel := context.WithTimeout(ctx, autocashoutBudget)
	defer cancel()
	autocashoutDebug("begin multiplier=%s", jsonNumber(multiplier))
	var last = "no_pane"
	var poll int
	for {
		poll++
		if deadline.Err() != nil {
			return fmt.Errorf("autocashout_timeout")
		}
		domWait := domWaitMS(deadline)
		expr := buildAutocashoutExpr(multiplier, domWait)
		autocashoutDebug("poll %d dom_wait_ms=%d", poll, domWait)
		ok, step, sawGame := evalAutoCashout(deadline, expr, poll == 1)
		if ok {
			autocashoutDebug("done ok")
			return nil
		}
		if step != "" {
			autocashoutDebug("poll %d saw_game=%v step=%s", poll, sawGame, step)
			last = step
		}
		if sawGame && step != "" && !autoCashoutStepRetryable(step) {
			return fmt.Errorf("autocashout:%s", step)
		}
		select {
		case <-deadline.Done():
			autocashoutDebug("timeout last=%s polls=%d saw_game=%v", last, poll, sawGame)
			if last == "no_pane" || last == "" {
				return fmt.Errorf("autocashout_timeout")
			}
			return fmt.Errorf("autocashout:%s", last)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func buildAutocashoutExpr(multiplier float64, domWaitMS int) string {
	return fmt.Sprintf(
		"const AUTO_CASHOUT_DOM_WAIT_MS = %d;\nconst AUTO_CASHOUT_MULTIPLIER = %s;\n%s",
		domWaitMS,
		jsonNumber(multiplier),
		settingAutocashoutJS,
	)
}

func domWaitMS(deadline context.Context) int {
	dl, ok := deadline.Deadline()
	if !ok {
		return autocashoutDomWaitCapMS
	}
	left := time.Until(dl) - 500*time.Millisecond
	ms := int(left / time.Millisecond)
	if ms < 2000 {
		return 2000
	}
	if ms > autocashoutDomWaitCapMS {
		return autocashoutDomWaitCapMS
	}
	return ms
}

func autocashoutEvalProbe(parent context.Context) (context.Context, context.CancelFunc) {
	ms := domWaitMS(parent) + 1500
	return context.WithTimeout(parent, time.Duration(ms)*time.Millisecond)
}

func jsonNumber(v float64) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "0"
	}
	return string(b)
}

type autoCashoutResult struct {
	OK         bool   `json:"ok"`
	Step       string `json:"step"`
	Multiplier string `json:"multiplier"`
}

type autocashoutConsume func(where, url string, raw string, evalErr error) (finished bool, success bool, failStep string)

func evalAutoCashout(ctx context.Context, expr string, logTargets bool) (ok bool, step string, sawGame bool) {
	var lastRetryable string
	consume := func(where, url string, raw string, evalErr error) (finished bool, success bool, failStep string) {
		if evalErr != nil {
			autocashoutDebug("%s eval_err url=%s err=%v", where, url, evalErr)
			return false, false, ""
		}
		if raw == "" {
			autocashoutDebug("%s empty url=%s", where, url)
			return false, false, ""
		}
		parsed, perr := parseAutoCashout(raw)
		if perr != nil {
			autocashoutDebug("%s bad_json url=%s raw=%q", where, url, truncateAutoCashoutRaw(raw))
			return false, false, ""
		}
		if parsed.OK {
			autocashoutDebug("ok url=%s", url)
			return true, true, ""
		}
		if parsed.Step == "" {
			return false, false, ""
		}
		autocashoutDebug("step=%s url=%s", parsed.Step, url)
		if autoCashoutStepRetryable(parsed.Step) {
			lastRetryable = parsed.Step
			return false, false, ""
		}
		return true, false, parsed.Step
	}

	listCtx, listCancel := context.WithTimeout(ctx, autocashoutTargetsProbe)
	infos, err := chromedp.Targets(listCtx)
	listCancel()
	if err != nil {
		autocashoutDebug("targets err=%v", err)
	} else {
		if logTargets {
			for _, info := range infos {
				if info == nil {
					continue
				}
				autocashoutDebug(
					"cdp target url=%s game=%v priority=%d type=%s",
					info.URL,
					autocashoutGameFrameURL(info.URL),
					aviatorTargetPriority(info.URL),
					info.Type,
				)
			}
		}
		sortTargetsByAviatorPriority(infos)
		for _, info := range infos {
			if info == nil || info.Type != "page" || !autocashoutGameFrameURL(info.URL) {
				continue
			}
			if strings.Contains(strings.ToLower(info.URL), "aviaport.") {
				continue
			}
			sawGame = true
			if finished, success, failStep := evalAutoCashoutOnTarget(ctx, expr, info.TargetID, info.URL, consume); finished {
				if success {
					return true, "", sawGame
				}
				return false, failStep, sawGame
			}
		}
	}

	if finished, success, failStep, game := evalAutoCashoutFrameTree(ctx, expr, infos, consume); finished {
		if success {
			return true, "", game
		}
		return false, failStep, game
	} else if game {
		sawGame = true
	}

	if lastRetryable != "" {
		return false, lastRetryable, sawGame
	}
	return false, "", sawGame
}

func evalAutoCashoutOnTarget(
	parent context.Context,
	expr string,
	id target.ID,
	url string,
	consume autocashoutConsume,
) (finished bool, success bool, failStep string) {
	frameCtx, cancel := autocashoutTargetCtx(parent, id)
	defer cancel()
	probe, probeCancel := autocashoutEvalProbe(frameCtx)
	raw, evalErr := chromedp.Run(probe, chromedp.Evaluate[string](expr, chromedp.EvalAwaitPromise))
	probeCancel()
	return consume("target", url, raw, evalErr)
}

// evalAutoCashoutFrameTree probes one Spribe frame per poll (aviator-next before aviaport loader).
func evalAutoCashoutFrameTree(
	ctx context.Context,
	expr string,
	infos []*target.Info,
	consume autocashoutConsume,
) (finished bool, success bool, failStep string, sawGame bool) {
	listCtx, listCancel := context.WithTimeout(ctx, autocashoutTargetsProbe)
	frames, err := listPageFrames(listCtx)
	listCancel()
	if err != nil {
		autocashoutDebug("frame_tree err=%v", err)
		return false, false, "", sawGame
	}
	fr := pickPreferredGameFrame(frames, autocashoutGameFrameURL)
	if fr == nil {
		return false, false, "", sawGame
	}
	autocashoutDebug("frame_tree count=%d pick=%s", len(frames), fr.URL)
	sawGame = true
	if id, ok := matchTargetForFrameURL(infos, fr.URL); ok {
		if f, s, st := evalAutoCashoutOnTarget(ctx, expr, id, fr.URL, consume); f {
			return f, s, st, sawGame
		}
	}
	probe, probeCancel := autocashoutEvalProbe(ctx)
	raw, evalErr := evaluateInIsolatedWorld(probe, fr.ID, expr, isolatedWorldEval{
		WorldName:    "supervisorAutoCashout",
		AwaitPromise: true,
	})
	probeCancel()
	f, s, st := consume("frame", fr.URL, raw, evalErr)
	return f, s, st, sawGame
}

func autocashoutTargetCtx(parent context.Context, id target.ID) (context.Context, context.CancelFunc) {
	return chromedp.NewContext(parent, chromedp.WithTargetID(id), chromedp.WithDetachOnCancel())
}

func parseAutoCashout(raw string) (autoCashoutResult, error) {
	var out autoCashoutResult
	err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &out)
	return out, err
}

// autocashoutGameFrameURL matches scores frame/target selection (Spribe hosts + stand-in).
func autocashoutGameFrameURL(raw string) bool {
	u := strings.ToLower(strings.TrimSpace(raw))
	if strings.Contains(u, "frame=live") || strings.Contains(u, "frame=1") {
		return true
	}
	return aviatorTargetURL(raw)
}

// autocashoutCasinoPlayURL is only used in tests / debug labeling on 1win shells.
func autocashoutCasinoPlayURL(raw string) bool {
	u := strings.ToLower(strings.TrimSpace(raw))
	if !strings.Contains(u, "1win.") {
		return false
	}
	return strings.Contains(u, "v_spribe:aviator") || strings.Contains(u, "spribe:aviator")
}

// autocashoutExecURL is an alias for game frame URL (tests).
func autocashoutExecURL(raw string) bool {
	if aviatorTargetURL(raw) {
		u := strings.ToLower(raw)
		if strings.Contains(u, "1win.") {
			return false
		}
		return true
	}
	u := strings.ToLower(strings.TrimSpace(raw))
	return strings.Contains(u, "frame=live") || strings.Contains(u, "frame=1")
}

func autocashoutDebug(format string, args ...any) {
	if autocashoutLog == nil && os.Getenv("SUPERVISOR_AUTOCASHOUT_DEBUG") != "1" {
		return
	}
	line := fmt.Sprintf(format, args...)
	if autocashoutLog != nil {
		autocashoutLog(line)
		return
	}
	fmt.Fprintf(os.Stderr, "autocashout: %s\n", line)
}

func truncateAutoCashoutRaw(raw string) string {
	const max = 120
	if len(raw) <= max {
		return raw
	}
	return raw[:max] + "…"
}
