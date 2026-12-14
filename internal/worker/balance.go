package worker

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

//go:embed scripts/read-balance.js
var readBalanceJS string

//go:embed scripts/luckyjet-read-balance.js
var readLuckyJetBalanceJS string

const (
	// BalanceSocketBudget is the server-side socket deadline for a single BALANCE request.
	BalanceSocketBudget = 10 * time.Second
	balanceTargetProbe  = 2 * time.Second
	balanceEvalProbe    = 3 * time.Second
	maxBalancePayload   = 4 << 10
)

var (
	balanceLogMu sync.RWMutex
	balanceLogFn func(string)
)

// BindBalanceDebug registers an optional logger for SUPERVISOR_BALANCE_DEBUG=1.
func BindBalanceDebug(log func(string)) {
	balanceLogMu.Lock()
	balanceLogFn = log
	balanceLogMu.Unlock()
}

func balanceDebug(format string, args ...any) {
	balanceLogMu.RLock()
	fn := balanceLogFn
	balanceLogMu.RUnlock()
	if fn != nil {
		fn(fmt.Sprintf(format, args...))
	}
}

func aviaportCDPTargetURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return strings.EqualFold(u.Hostname(), "aviaport.spribegaming.com")
}

func pickFirstAviaportCDPTarget(infos []*target.Info) *target.Info {
	for _, info := range infos {
		if info == nil {
			continue
		}
		if info.Type != "page" && info.Type != "iframe" {
			continue
		}
		if aviaportCDPTargetURL(info.URL) {
			return info
		}
	}
	return nil
}

func isLoopbackURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func balanceFrameURL(raw string) bool {
	if aviaportCDPTargetURL(raw) {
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
	return frame == "aviaport" || frame == "live" || frame == "1"
}

func balanceFramePriority(raw string) int {
	if aviaportCDPTargetURL(raw) {
		return 0
	}
	if isLoopbackURL(raw) {
		if u, err := url.Parse(strings.TrimSpace(raw)); err == nil {
			switch strings.ToLower(u.Query().Get("frame")) {
			case "aviaport":
				return 1
			case "live", "1":
				return 2
			}
		}
	}
	return 3
}

func pickPreferredBalanceFrame(frames []*cdp.Frame) *cdp.Frame {
	var candidates []*cdp.Frame
	for _, fr := range frames {
		if fr != nil && balanceFrameURL(fr.URL) {
			candidates = append(candidates, fr)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	slices.SortFunc(candidates, func(a, b *cdp.Frame) int {
		pa, pb := balanceFramePriority(a.URL), balanceFramePriority(b.URL)
		if pa != pb {
			return pa - pb
		}
		return strings.Compare(a.URL, b.URL)
	})
	return candidates[0]
}

// NormalizeBalance collapses whitespace onto one line and treats empty or literal "null" as unavailable.
func NormalizeBalance(raw string) string {
	norm := strings.Join(strings.Fields(raw), " ")
	if norm == "" || strings.EqualFold(norm, "null") {
		return ""
	}
	return norm
}

type balancePayload struct {
	Balance string `json:"balance"`
}

func encodeBalancePayload(bal string) ([]byte, error) {
	return json.Marshal(balancePayload{Balance: bal})
}

func evalBalanceOnTargetWithScript(parent context.Context, id target.ID, urlStr, script string) string {
	frameCtx, cancel := chromedp.NewContext(parent, chromedp.WithTargetID(id), chromedp.WithDetachOnCancel())
	defer cancel()
	probe, probeCancel := context.WithTimeout(frameCtx, balanceEvalProbe)
	defer probeCancel()
	raw, err := chromedp.Run(probe, chromedp.Evaluate[string](script))
	if err != nil {
		balanceDebug("target eval_err url=%s err=%v", urlStr, err)
		return ""
	}
	return NormalizeBalance(raw)
}

func evalBalanceOnTarget(parent context.Context, id target.ID, urlStr string) string {
	return evalBalanceOnTargetWithScript(parent, id, urlStr, readBalanceJS)
}

// ReadBalanceForGame dispatches balance extraction for the given crash game ("aviator" or "luckyjet").
func ReadBalanceForGame(ctx context.Context, gameID string) ([]byte, error) {
	if gameID == "luckyjet" {
		return ReadLuckyJetBalance(ctx)
	}
	return ReadBalance(ctx)
}

// ReadLuckyJetBalance probes the single 1play.gamedev-tech.cc context (or loopback
// stand-in frame) and returns UTF-8 JSON {"balance":"..."}.
func ReadLuckyJetBalance(ctx context.Context) ([]byte, error) {
	listCtx, listCancel := context.WithTimeout(ctx, balanceTargetProbe)
	infos, err := chromedp.Targets(listCtx)
	listCancel()
	if err != nil {
		balanceDebug("luckyjet targets err=%v", err)
	} else if info := pickFirstLuckyJetCDPTarget(infos); info != nil {
		balanceDebug("luckyjet target pick=%s type=%s", info.URL, info.Type)
		if bal := evalBalanceOnTargetWithScript(ctx, info.TargetID, info.URL, readLuckyJetBalanceJS); bal != "" {
			return encodeBalancePayload(bal)
		}
	}

	frameCtx, frameCancel := context.WithTimeout(ctx, balanceTargetProbe)
	frames, ferr := listPageFrames(frameCtx)
	frameCancel()
	if ferr != nil {
		balanceDebug("luckyjet frame_tree err=%v", ferr)
	} else if fr := pickPreferredLuckyJetFrame(frames); fr != nil {
		balanceDebug("luckyjet frame_tree count=%d pick=%s", len(frames), fr.URL)
		if id, ok := matchTargetForFrameURL(infos, fr.URL); ok {
			if bal := evalBalanceOnTargetWithScript(ctx, id, fr.URL, readLuckyJetBalanceJS); bal != "" {
				return encodeBalancePayload(bal)
			}
		}
		probe, probeCancel := context.WithTimeout(ctx, balanceEvalProbe)
		raw, evalErr := evaluateInIsolatedWorld(probe, fr.ID, readLuckyJetBalanceJS, isolatedWorldEval{
			WorldName:    "supervisorBalance",
			AwaitPromise: false,
		})
		probeCancel()
		if evalErr != nil {
			balanceDebug("luckyjet frame eval_err url=%s err=%v", fr.URL, evalErr)
		} else if bal := NormalizeBalance(raw); bal != "" {
			return encodeBalancePayload(bal)
		}
	}

	locCtx, locCancel := context.WithTimeout(ctx, balanceTargetProbe)
	rootURL, locErr := chromedp.Run(locCtx, chromedp.Location())
	locCancel()
	if locErr == nil && isLoopbackURL(rootURL) {
		probe, probeCancel := context.WithTimeout(ctx, balanceEvalProbe)
		raw, evalErr := chromedp.Run(probe, chromedp.Evaluate[string](readLuckyJetBalanceJS))
		probeCancel()
		if evalErr == nil {
			if bal := NormalizeBalance(raw); bal != "" {
				balanceDebug("luckyjet root loopback ok url=%s", rootURL)
				return encodeBalancePayload(bal)
			}
		}
	}

	return nil, fmt.Errorf("balance unavailable")
}

// ReadBalance probes the aviaport.spribegaming.com context (or loopback stand-in frames)
// and returns UTF-8 JSON {"balance":"..."} when a non-empty balance is observed.
func ReadBalance(ctx context.Context) ([]byte, error) {
	listCtx, listCancel := context.WithTimeout(ctx, balanceTargetProbe)
	infos, err := chromedp.Targets(listCtx)
	listCancel()
	if err != nil {
		balanceDebug("targets err=%v", err)
	} else if info := pickFirstAviaportCDPTarget(infos); info != nil {
		balanceDebug("target pick=%s type=%s", info.URL, info.Type)
		if bal := evalBalanceOnTarget(ctx, info.TargetID, info.URL); bal != "" {
			return encodeBalancePayload(bal)
		}
	}

	frameCtx, frameCancel := context.WithTimeout(ctx, balanceTargetProbe)
	frames, ferr := listPageFrames(frameCtx)
	frameCancel()
	if ferr != nil {
		balanceDebug("frame_tree err=%v", ferr)
	} else if fr := pickPreferredBalanceFrame(frames); fr != nil {
		balanceDebug("frame_tree count=%d pick=%s", len(frames), fr.URL)
		if id, ok := matchTargetForFrameURL(infos, fr.URL); ok {
			if bal := evalBalanceOnTarget(ctx, id, fr.URL); bal != "" {
				return encodeBalancePayload(bal)
			}
		}
		probe, probeCancel := context.WithTimeout(ctx, balanceEvalProbe)
		raw, evalErr := evaluateInIsolatedWorld(probe, fr.ID, readBalanceJS, isolatedWorldEval{
			WorldName:    "supervisorBalance",
			AwaitPromise: false,
		})
		probeCancel()
		if evalErr != nil {
			balanceDebug("frame eval_err url=%s err=%v", fr.URL, evalErr)
		} else if bal := NormalizeBalance(raw); bal != "" {
			return encodeBalancePayload(bal)
		}
	}

	if !hasAviaportContext(infos, frames) {
		if bal, ok := readAviatorNextBalance(ctx, infos, frames); ok {
			return encodeBalancePayload(bal)
		}
	}

	locCtx, locCancel := context.WithTimeout(ctx, balanceTargetProbe)
	rootURL, locErr := chromedp.Run(locCtx, chromedp.Location())
	locCancel()
	if locErr == nil && isLoopbackURL(rootURL) {
		probe, probeCancel := context.WithTimeout(ctx, balanceEvalProbe)
		raw, evalErr := chromedp.Run(probe, chromedp.Evaluate[string](readBalanceJS))
		probeCancel()
		if evalErr == nil {
			if bal := NormalizeBalance(raw); bal != "" {
				balanceDebug("root loopback ok url=%s", rootURL)
				return encodeBalancePayload(bal)
			}
		}
	}

	return nil, fmt.Errorf("balance unavailable")
}

// hasAviaportContext reports whether an aviaport target or frame is present,
// ensuring aviator-next fallback runs only when aviaport is absent (030 plan Decision 3).
func hasAviaportContext(infos []*target.Info, frames []*cdp.Frame) bool {
	if pickFirstAviaportCDPTarget(infos) != nil {
		return true
	}
	for _, fr := range frames {
		if fr == nil {
			continue
		}
		if aviaportCDPTargetURL(fr.URL) {
			return true
		}
		if isLoopbackURL(fr.URL) {
			if u, err := url.Parse(strings.TrimSpace(fr.URL)); err == nil && strings.EqualFold(u.Query().Get("frame"), "aviaport") {
				return true
			}
		}
	}
	return false
}

// readAviatorNextBalance is a fallback for direct-launch casinos (e.g. brazino) that embed
// aviator-next without an aviaport wrapper frame (030 FR-012).
func readAviatorNextBalance(ctx context.Context, infos []*target.Info, frames []*cdp.Frame) (string, bool) {
	if info := pickFirstAviatorNextCDPTarget(infos); info != nil {
		balanceDebug("fallback target pick=%s", info.URL)
		if bal := evalBalanceOnTarget(ctx, info.TargetID, info.URL); bal != "" {
			return bal, true
		}
	}
	if fr := pickPreferredGameFrame(frames, aviatorNextCDPTargetURL); fr != nil {
		balanceDebug("fallback frame pick=%s", fr.URL)
		if id, ok := matchTargetForFrameURL(infos, fr.URL); ok {
			if bal := evalBalanceOnTarget(ctx, id, fr.URL); bal != "" {
				return bal, true
			}
		}
		probe, probeCancel := context.WithTimeout(ctx, balanceEvalProbe)
		raw, evalErr := evaluateInIsolatedWorld(probe, fr.ID, readBalanceJS, isolatedWorldEval{
			WorldName:    "supervisorBalance",
			AwaitPromise: false,
		})
		probeCancel()
		if evalErr == nil {
			if bal := NormalizeBalance(raw); bal != "" {
				return bal, true
			}
		}
	}
	return "", false
}

// ReadBalanceResponse parses an OK <nbytes>\n{"balance":"..."} or ERR response from the capture socket.
func ReadBalanceResponse(r io.Reader) (string, error) {
	br := bufio.NewReader(r)
	line, err := br.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "ERR ") || line == "ERR" {
		reason := strings.TrimSpace(strings.TrimPrefix(line, "ERR"))
		if reason == "" {
			reason = "balance unavailable"
		}
		return "", fmt.Errorf("%s", reason)
	}
	if !strings.HasPrefix(line, "OK ") {
		return "", fmt.Errorf("bad response")
	}
	var n int
	if _, err := fmt.Sscanf(line, "OK %d", &n); err != nil || n < 2 || n > maxBalancePayload {
		return "", fmt.Errorf("bad response")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(br, buf); err != nil {
		return "", err
	}
	var body balancePayload
	if err := json.Unmarshal(buf, &body); err != nil {
		return "", fmt.Errorf("bad response")
	}
	bal := NormalizeBalance(body.Balance)
	if bal == "" {
		return "", fmt.Errorf("balance unavailable")
	}
	return bal, nil
}
