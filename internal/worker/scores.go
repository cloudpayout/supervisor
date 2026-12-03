package worker

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

const (
	scoresBindingName    = "supervisorAviatorScores"
	maxScoresJSON        = 64 << 10
	scoresObserverBudget = 60 * time.Second
	scoresReadProbe        = 800 * time.Millisecond
	scoresRefreshHandler   = 10 * time.Second
	scoresTargetsProbe     = 3 * time.Second
	scoresMaxTargetReads     = 12
	scoresObserverPullPeriod = 2 * time.Second
	// ScoresSocketBudget is the capture socket response limit for one SCORES request.
	ScoresSocketBudget = 15 * time.Second
)

// ScoresBinding holds the latest Aviator history snapshot from the page binding.
type ScoresBinding struct {
	mu          sync.Mutex
	latest      []string
	hasSnapshot bool
	installed   bool
	gameCtx       map[target.ID]context.Context
	knownTargets  map[target.ID]string
}

// Apply stores a valid v1 snapshot payload. Malformed JSON, wrong version, or
// payloads over 64 KiB are ignored.
func (b *ScoresBinding) Apply(payload string) {
	if b == nil || len(payload) > maxScoresJSON {
		return
	}
	if b.storeSnapshot(payload) {
		return
	}
	// CDP bindingCalled payload is a JSON array of arguments. The page passes
	// one string: the snapshot object encoded as JSON.
	var args []json.RawMessage
	if err := json.Unmarshal([]byte(payload), &args); err != nil || len(args) == 0 {
		return
	}
	var inner string
	if err := json.Unmarshal(args[0], &inner); err != nil || len(inner) > maxScoresJSON {
		return
	}
	b.storeSnapshot(inner)
}

func (b *ScoresBinding) storeSnapshot(payload string) bool {
	var msg struct {
		V      int      `json:"v"`
		Kind   string   `json:"kind"`
		Scores []string `json:"scores"`
	}
	if err := json.Unmarshal([]byte(payload), &msg); err != nil {
		return false
	}
	if msg.V != 1 || msg.Kind != "snapshot" || msg.Scores == nil {
		return false
	}
	cp := append([]string(nil), msg.Scores...)
	b.mu.Lock()
	b.latest = cp
	b.hasSnapshot = true
	b.mu.Unlock()
	return true
}

// SnapshotJSON returns the latest scores as {"scores":[...]} or an error when
// no snapshot has arrived.
func (b *ScoresBinding) SnapshotJSON() ([]byte, error) {
	if b == nil {
		return nil, fmt.Errorf("scores unavailable")
	}
	b.mu.Lock()
	has := b.hasSnapshot
	scores := b.latest
	b.mu.Unlock()
	if !has {
		return nil, fmt.Errorf("aviator not ready")
	}
	if scores == nil {
		scores = []string{}
	}
	body, err := json.Marshal(struct {
		Scores []string `json:"scores"`
	}{Scores: scores})
	if err != nil {
		return nil, fmt.Errorf("scores unavailable")
	}
	if len(body) > maxScoresJSON {
		return nil, fmt.Errorf("payload too large")
	}
	return body, nil
}

func (b *ScoresBinding) markInstalled() {
	b.mu.Lock()
	b.installed = true
	b.mu.Unlock()
}

func (b *ScoresBinding) onBinding(ev any) {
	called, ok := ev.(*runtime.EventBindingCalled)
	if !ok || called.Name != scoresBindingName {
		return
	}
	b.Apply(called.Payload)
}

func enableScoresBinding(ctx context.Context) error {
	return chromedp.Do(ctx, chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		if _, err := cdp.Call(ctx, t, runtime.Enable, cdp.Empty{}); err != nil {
			return err
		}
		_, err := cdp.Call(ctx, t, runtime.AddBinding, runtime.AddBindingParams{Name: scoresBindingName})
		return err
	}))
}

// RegisterScoresBinding enables Runtime and adds supervisorAviatorScores on the root tab before navigation.
// Game iframes get their own listener in gameContext; root Listen does not see their bindingCalled events.
func RegisterScoresBinding(ctx context.Context, b *ScoresBinding) error {
	if err := chromedp.Listen(ctx, b.onBinding); err != nil {
		return err
	}
	if err := chromedp.ListenBrowser(ctx, b.onBrowserTarget); err != nil {
		return err
	}
	return enableScoresBinding(ctx)
}

func (b *ScoresBinding) onBrowserTarget(ev any) {
	var id target.ID
	var url string
	switch e := ev.(type) {
	case *target.EventTargetCreated:
		id, url = e.TargetInfo.TargetID, e.TargetInfo.URL
	case *target.EventTargetInfoChanged:
		id, url = e.TargetInfo.TargetID, e.TargetInfo.URL
	default:
		return
	}
	b.noteTarget(id, url)
}

func (b *ScoresBinding) pollKnownTargets(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		probe, cancel := context.WithTimeout(ctx, scoresTargetsProbe)
		infos, err := chromedp.Targets(probe)
		cancel()
		if err == nil {
			for _, info := range infos {
				if info != nil {
					b.noteTarget(info.TargetID, info.URL)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (b *ScoresBinding) noteTarget(id target.ID, url string) {
	if b == nil || id == "" || !aviatorTargetURL(url) {
		return
	}
	b.mu.Lock()
	if b.knownTargets == nil {
		b.knownTargets = map[target.ID]string{}
	}
	b.knownTargets[id] = url
	b.mu.Unlock()
}

func (b *ScoresBinding) mergeScoreTargets(from []*target.Info) []*target.Info {
	if b == nil {
		return from
	}
	seen := map[target.ID]bool{}
	for _, info := range from {
		if info != nil {
			seen[info.TargetID] = true
			b.noteTarget(info.TargetID, info.URL)
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.knownTargets) == 0 {
		return from
	}
	merged := append([]*target.Info(nil), from...)
	for id, url := range b.knownTargets {
		if seen[id] {
			continue
		}
		merged = append(merged, &target.Info{TargetID: id, URL: url, Type: "page"})
	}
	return merged
}

// gameContext attaches to a Spribe CDP target for the life of parent. Cancelling the
// returned context detaches without closing the iframe (WithDetachOnCancel).
func (b *ScoresBinding) gameContext(parent context.Context, id target.ID) (context.Context, error) {
	b.mu.Lock()
	if b.gameCtx == nil {
		b.gameCtx = map[target.ID]context.Context{}
	}
	if ctx, ok := b.gameCtx[id]; ok {
		b.mu.Unlock()
		return ctx, nil
	}
	b.mu.Unlock()

	ctx, cancel := chromedp.NewContext(parent, chromedp.WithTargetID(id), chromedp.WithDetachOnCancel())
	if err := chromedp.Listen(ctx, b.onBinding); err != nil {
		cancel()
		return nil, err
	}
	// AddBinding can fail on an already-created cross-origin iframe. The
	// evaluate read below still needs this session.
	_ = enableScoresBinding(ctx)
	b.mu.Lock()
	if existing, ok := b.gameCtx[id]; ok {
		b.mu.Unlock()
		cancel()
		return existing, nil
	}
	b.gameCtx[id] = ctx
	b.mu.Unlock()
	return ctx, nil
}

const installScoresObserverJS = `(() => {
	function publish(win, scores) {
		const payload = JSON.stringify({v:1, kind:"snapshot", scores: scores});
		const fn = (win && win.supervisorAviatorScores) || window.supervisorAviatorScores;
		if (typeof fn === "function") fn(payload);
	}
	function armBlock(doc, win, block) {
		if (!doc || !win || !block) return "wait";
		if (win.__supervisorScoresObs) return "ok";
		function snapshot() {
			const scores = [...block.querySelectorAll(".payout")].map((el) => (el.textContent || "").trim());
			publish(win, scores);
		}
		const obs = new MutationObserver(() => snapshot());
		obs.observe(block, {childList: true, subtree: true, characterData: true});
		win.__supervisorScoresObs = true;
		snapshot();
		return "ok";
	}
	function ensure(doc, win) {
		if (!doc || !win) return "wait";
		if (win.__supervisorScoresObs) return "ok";
		const block = doc.querySelector(".payouts-block");
		if (block) return armBlock(doc, win, block);
		if (win.__supervisorScoresBootstrap) return "pending";
		const root = doc.documentElement || doc;
		if (!root) return "wait";
		win.__supervisorScoresBootstrap = true;
		const boot = new MutationObserver(() => {
			const found = doc.querySelector(".payouts-block");
			if (!found) return;
			boot.disconnect();
			armBlock(doc, win, found);
		});
		boot.observe(root, {childList: true, subtree: true});
		return "pending";
	}
	let pending = false;
	const frames = [...document.querySelectorAll("iframe")];
	for (const f of frames) {
		try {
			const result = ensure(f.contentDocument, f.contentWindow);
			if (result === "ok") return "ok";
			if (result === "pending") pending = true;
		} catch (_) {}
	}
	const top = ensure(document, window);
	if (top === "ok") return "ok";
	if (top === "pending" || pending) return "pending";
	return "wait";
})()`

// readScoresJS returns a JSON array of .payout texts, or "" when .payouts-block is absent.
// The evaluate result is the snapshot. bindingCalled is not required.
const readScoresJS = `(() => {
	function read(doc) {
		if (!doc) return null;
		const block = doc.querySelector(".payouts-block");
		if (!block) return null;
		return [...block.querySelectorAll(".payout")].map((el) => (el.textContent || "").trim());
	}
	let scores = read(document);
	if (!scores) {
		for (const f of document.querySelectorAll("iframe")) {
			try {
				const inner = read(f.contentDocument);
				if (inner) { scores = inner; break; }
			} catch (_) {}
		}
	}
	if (!scores) return "";
	return JSON.stringify(scores);
})()`

// RequestSnapshot runs a bounded scores read for one SCORES socket request.
func (b *ScoresBinding) RequestSnapshot(parent context.Context) ([]byte, error) {
	readCtx, cancel := context.WithTimeout(parent, scoresRefreshHandler)
	defer cancel()
	b.Refresh(readCtx)
	return b.SnapshotJSON()
}

// targetEvalContext returns a one-off context for Runtime.evaluate (not the observer session).
func (b *ScoresBinding) targetEvalContext(parent context.Context, id target.ID) (context.Context, context.CancelFunc) {
	ctx, cancel := chromedp.NewContext(parent, chromedp.WithTargetID(id))
	return ctx, cancel
}

// Refresh reads the history strip from Aviator CDP targets, then the current document.
// An empty strip is stored. A missing block leaves the previous snapshot unchanged.
func (b *ScoresBinding) Refresh(ctx context.Context) bool {
	if b == nil || ctx.Err() != nil {
		return false
	}
	listCtx, listCancel := context.WithTimeout(ctx, scoresTargetsProbe)
	infos, err := chromedp.Targets(listCtx)
	listCancel()
	if err != nil {
		return false
	}
	infos = b.mergeScoreTargets(infos)
	slices.SortFunc(infos, func(a, b *target.Info) int {
		pa, pb := aviatorTargetPriority(a.URL), aviatorTargetPriority(b.URL)
		if pa != pb {
			return pa - pb
		}
		return strings.Compare(a.URL, b.URL)
	})
	var reads int
	for _, info := range infos {
		if !aviatorTargetURL(info.URL) {
			continue
		}
		if reads >= scoresMaxTargetReads {
			break
		}
		reads++
		frameCtx, cancel := b.targetEvalContext(ctx, info.TargetID)
		ok, _ := b.readScores(frameCtx)
		cancel()
		if ok {
			return true
		}
	}
	if ok, _ := b.readScoresFrameTree(ctx); ok {
		return true
	}
	rootOK, _ := b.readScores(ctx)
	return rootOK
}

func (b *ScoresBinding) frameTreeFrames(ctx context.Context) ([]*cdp.Frame, error) {
	probe, cancel := context.WithTimeout(ctx, scoresTargetsProbe)
	defer cancel()
	var frames []*cdp.Frame
	err := chromedp.Do(probe, chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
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

func evaluateInFrame(ctx context.Context, frameID cdp.FrameID, js string) (string, error) {
	var raw string
	err := chromedp.Do(ctx, chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		world, err := cdp.Call(ctx, t, page.CreateIsolatedWorld, page.CreateIsolatedWorldParams{
			FrameID:   frameID,
			WorldName: "supervisorScores",
		})
		if err != nil {
			return err
		}
		var returnByValue = true
		res, err := cdp.Call(ctx, t, runtime.Evaluate, runtime.EvaluateParams{
			Expression:    js,
			ContextID:     world.ExecutionContextID,
			ReturnByValue: &returnByValue,
		})
		if err != nil {
			return err
		}
		if res.ExceptionDetails != nil {
			return fmt.Errorf("evaluate exception")
		}
		if len(res.Result.Value) > 0 && res.Result.Value[0] == '"' {
			_ = json.Unmarshal(res.Result.Value, &raw)
			return nil
		}
		raw = string(res.Result.Value)
		return nil
	}))
	return raw, err
}

// readScoresFrameTree evaluates readScoresJS in frames whose URL matches Aviator hosts.
func (b *ScoresBinding) readScoresFrameTree(ctx context.Context) (bool, string) {
	frames, err := b.frameTreeFrames(ctx)
	if err != nil {
		return false, "eval_err"
	}
	for _, fr := range frames {
		if fr == nil || !aviatorTargetURL(fr.URL) {
			continue
		}
		probe, cancel := context.WithTimeout(ctx, scoresReadProbe)
		raw, evalErr := evaluateInFrame(probe, fr.ID, readScoresJS)
		cancel()
		if evalErr != nil || raw == "" {
			continue
		}
		var scores []string
		if err := json.Unmarshal([]byte(raw), &scores); err != nil || scores == nil {
			continue
		}
		cp := append([]string(nil), scores...)
		b.mu.Lock()
		b.latest = cp
		b.hasSnapshot = true
		b.mu.Unlock()
		return true, ""
	}
	return false, "empty"
}

func (b *ScoresBinding) readScores(ctx context.Context) (bool, string) {
	probe, cancel := context.WithTimeout(ctx, scoresReadProbe)
	defer cancel()
	raw, err := chromedp.Run(probe, chromedp.Evaluate[string](readScoresJS))
	if err != nil {
		return false, "eval_err"
	}
	if raw == "" {
		return false, "empty"
	}
	var scores []string
	if err := json.Unmarshal([]byte(raw), &scores); err != nil || scores == nil {
		return false, "json"
	}
	cp := append([]string(nil), scores...)
	b.mu.Lock()
	b.latest = cp
	b.hasSnapshot = true
	b.mu.Unlock()
	return true, ""
}

// InstallAviatorScoresObserver injects a bootstrap MutationObserver in the Spribe
// game document and seeds the in-memory snapshot when the strip is reachable.
// Entry=ready is not gated on this goroutine; failure only affects push updates.
func InstallAviatorScoresObserver(ctx context.Context, b *ScoresBinding) error {
	deadline := time.Now().Add(scoresObserverBudget)
	var lastPull time.Time
	pullFrameTree := func() {
		lastPull = time.Now()
		// Same OOPIF frame-tree read as SCORES / game scores; binding-only install
		// often misses aviator-next when CDP Targets list only the 1win tab.
		b.Refresh(ctx)
	}
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return fmt.Errorf("scores unavailable")
		}
		state, err := installScoresInTargets(ctx, b)
		if err != nil {
			return err
		}
		if state == "wait" {
			result, evalErr := chromedp.Run(ctx, chromedp.Evaluate[string](installScoresObserverJS))
			if evalErr == nil {
				state = result
			}
		}
		if state == "ok" || state == "pending" {
			b.markInstalled()
		}
		if lastPull.IsZero() || time.Since(lastPull) >= scoresObserverPullPeriod {
			pullFrameTree()
		}
		if hasScoresSnapshot(b) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("scores unavailable")
		case <-time.After(aviatorPollInterval):
		}
	}
	if time.Since(lastPull) >= scoresObserverPullPeriod {
		pullFrameTree()
	}
	if hasScoresSnapshot(b) {
		return nil
	}
	return fmt.Errorf("scores unavailable")
}

func hasScoresSnapshot(b *ScoresBinding) bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	ok := b.hasSnapshot
	b.mu.Unlock()
	return ok
}

func installScoresInTargets(ctx context.Context, b *ScoresBinding) (string, error) {
	infos, err := chromedp.Targets(ctx)
	if err != nil {
		return "wait", fmt.Errorf("scores unavailable")
	}
	best := "wait"
	for _, info := range infos {
		if !aviatorTargetURL(info.URL) {
			continue
		}
		frameCtx, err := b.gameContext(ctx, info.TargetID)
		if err != nil {
			continue
		}
		probe, probeCancel := context.WithTimeout(frameCtx, 2*time.Second)
		result, err := chromedp.Run(probe, chromedp.Evaluate[string](installScoresObserverJS))
		probeCancel()
		if err != nil {
			continue
		}
		if result == "ok" {
			return "ok", nil
		}
		if result == "pending" {
			best = "pending"
		}
	}
	return best, nil
}

// ReadScoresResponse reads an OK JSON body or an ERR line.
func ReadScoresResponse(r io.Reader) ([]string, error) {
	br := bufio.NewReader(r)
	line, err := br.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "ERR ") || line == "ERR" {
		reason := strings.TrimSpace(strings.TrimPrefix(line, "ERR"))
		if reason == "" {
			reason = "scores unavailable"
		}
		return nil, fmt.Errorf("%s", reason)
	}
	if !strings.HasPrefix(line, "OK ") {
		return nil, fmt.Errorf("bad response")
	}
	var n int
	if _, err := fmt.Sscanf(line, "OK %d", &n); err != nil || n < 2 || n > maxScoresJSON {
		return nil, fmt.Errorf("bad response")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(br, buf); err != nil {
		return nil, err
	}
	var body struct {
		Scores []string `json:"scores"`
	}
	if err := json.Unmarshal(buf, &body); err != nil || body.Scores == nil {
		return nil, fmt.Errorf("bad response")
	}
	return body.Scores, nil
}
