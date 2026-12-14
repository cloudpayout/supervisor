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
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

const (
	scoresBindingName        = "supervisorAviatorScores"
	scoresObserverBudget     = 60 * time.Second
	scoresReadProbe          = 800 * time.Millisecond
	scoresRefreshHandler     = 10 * time.Second
	scoresTargetsProbe          = 3 * time.Second
	scoresObserverPullPeriod    = 2 * time.Second
	scoresBackgroundPollPeriod  = 3 * time.Second
	scoresBackgroundPollTimeout = 4 * time.Second
	scoresBaselineSeedBudget    = 2 * time.Second
	// ScoresSocketBudget is the capture socket response limit for one SCORES request.
	ScoresSocketBudget = 15 * time.Second
)

// ScoresBinding holds the Aviator session score log for one worker run.
// session is every multiplier recorded since initial iframe load baseline.
// lastVisible is the latest on-screen strip used as merge input. A new
// ScoresBinding starts empty (no carry-over across instance runs).
type ScoresBinding struct {
	mu              sync.Mutex
	refreshMu       sync.Mutex
	game            string
	session         []string
	lastVisible     []string
	pendingVisible  []string
	latest          []string
	hasSnapshot     bool
	baselineReady   bool
	sawEmptyInitial bool
	installed       bool
	gameCtx         map[target.ID]context.Context
	knownTargets    map[target.ID]string
}

// NewScoresBinding creates a ScoresBinding configured for the given crash game ("aviator" or "luckyjet").
func NewScoresBinding(game string) *ScoresBinding {
	return &ScoresBinding{game: game}
}

func (b *ScoresBinding) isLuckyJet() bool {
	return b != nil && b.game == "luckyjet"
}

func (b *ScoresBinding) readScript() string {
	if b.isLuckyJet() {
		return readLuckyJetScoresJS
	}
	return readScoresJS
}

func (b *ScoresBinding) observerScript() string {
	if b.isLuckyJet() {
		return installLuckyJetScoresObserverJS
	}
	return installScoresObserverJS
}

func (b *ScoresBinding) pickTarget(infos []*target.Info) *target.Info {
	if b.isLuckyJet() {
		return pickFirstLuckyJetCDPTarget(infos)
	}
	return pickFirstAviatorNextCDPTarget(infos)
}

// Apply stores a valid v1 visible-strip snapshot by merging it into the session log.
// Malformed JSON or the wrong version is ignored.
func (b *ScoresBinding) Apply(payload string) {
	if b == nil || payload == "" {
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
	if err := json.Unmarshal(args[0], &inner); err != nil {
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
	b.mergeVisibleIntoSession(msg.Scores)
	return true
}

// BeginSessionRecording drops multipliers observed before Aviator ready.
// Call it immediately before seeding the initial baseline and setting entry=ready.
func (b *ScoresBinding) BeginSessionRecording() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.session = nil
	b.lastVisible = nil
	b.pendingVisible = nil
	b.latest = nil
	b.hasSnapshot = false
	b.baselineReady = false
	b.sawEmptyInitial = false
	b.mu.Unlock()
}

// mergeVisibleIntoSession establishes the initial iframe history baseline on first
// observation, then appends only live multipliers seen since the last visible strip.
// An empty visible strip does not clear the session.
func (b *ScoresBinding) mergeVisibleIntoSession(visible []string) {
	if b == nil {
		return
	}
	cp := compactScores(visible)
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.baselineReady {
		if len(cp) == 0 {
			b.sawEmptyInitial = true
			b.latest = nil
			b.hasSnapshot = true
			return
		}
		if b.sawEmptyInitial && len(cp) == 1 {
			b.session = append(b.session, cp...)
			b.lastVisible = cp
			b.baselineReady = true
			b.latest = append([]string(nil), b.session...)
			b.hasSnapshot = true
			return
		}
		b.lastVisible = cp
		b.baselineReady = true
		b.latest = nil
		b.hasSnapshot = true
		return
	}
	if len(cp) == 0 {
		b.latest = append([]string(nil), b.session...)
		b.hasSnapshot = true
		return
	}

	if slices.Equal(b.lastVisible, cp) {
		b.pendingVisible = nil
		b.latest = append([]string(nil), b.session...)
		b.hasSnapshot = true
		return
	}
	// A shorter read that is already inside the last strip is a partial DOM sample.
	if len(b.lastVisible) > len(cp) && contiguousIn(b.lastVisible, cp) {
		b.latest = append([]string(nil), b.session...)
		b.hasSnapshot = true
		return
	}
	// Full visible window already recorded but lastVisible diverged (stale CDP read).
	if len(b.session) > 0 && sessionOverlap(b.lastVisible, cp) == 0 && contiguousIn(b.session, cp) {
		b.latest = append([]string(nil), b.session...)
		b.hasSnapshot = true
		return
	}

	var toAppend []string
	tracked := false
	if delta, ok := visibleDelta(b.lastVisible, cp); ok {
		toAppend = delta
		tracked = true
	} else if len(cp) == 1 && (len(b.session) == 0 || cp[0] != b.session[len(b.session)-1]) {
		toAppend = cp
		tracked = true
	} else if len(b.pendingVisible) > 0 {
		// If lastVisible fell completely behind the live strip (e.g. after a long pause),
		// recover only once a second read confirms the new window is actively advancing.
		// A frozen stale strip repeats itself and never produces a non-empty delta.
		if !slices.Equal(b.pendingVisible, cp) {
			if delta, ok := visibleDelta(b.pendingVisible, cp); ok && len(delta) > 0 {
				toAppend = delta
				tracked = true
			} else {
				b.pendingVisible = cp
			}
		}
	} else {
		b.pendingVisible = cp
	}
	if len(toAppend) > 0 {
		b.session = append(b.session, toAppend...)
	}
	if tracked {
		b.lastVisible = cp
		b.pendingVisible = nil
	}
	b.latest = append([]string(nil), b.session...)
	b.hasSnapshot = true
}

func sessionOverlap(session, visible []string) int {
	max := len(session)
	if len(visible) < max {
		max = len(visible)
	}
	for k := max; k > 0; k-- {
		if slices.Equal(session[len(session)-k:], visible[:k]) {
			return k
		}
	}
	return 0
}

// visibleDelta is the chronological pills in next that were not in prev.
// The on-screen window may insert, drop the head or tail, or slide by many
// pills between reads. Keep the longest remaining in-order core.
func visibleDelta(prev, next []string) ([]string, bool) {
	if len(prev) == 0 {
		return copyScores(next), true
	}
	if slices.Equal(prev, next) {
		return nil, true
	}
	bestKeep := -1
	var best []string
	// The on-screen window can slide by many pills between reads. Keep the
	// longest remaining core and append only the pills that were not in it.
	for dropHead := 0; dropHead < len(prev); dropHead++ {
		for dropTail := 0; dropHead+dropTail < len(prev); dropTail++ {
			core := prev[dropHead : len(prev)-dropTail]
			added, ok := subsequenceInsertAlign(core, next)
			if !ok {
				continue
			}
			// A short accidental core inside a long strip is not a window slide.
			if len(prev) > 8 && len(core)*3 < len(prev) && len(added) > 2 {
				continue
			}
			if len(core) > bestKeep || (len(core) == bestKeep && len(added) < len(best)) {
				bestKeep = len(core)
				best = added
			}
		}
	}
	if bestKeep < 0 {
		return nil, false
	}
	return best, true
}

// subsequenceInsert reports pills present in next but not in prev when prev
// still occurs in order inside next. Inserts ahead of surviving older pills are
// returned oldest→newest.
func subsequenceInsert(prev, next []string) ([]string, bool) {
	if len(prev) == 0 {
		return copyScores(next), true
	}
	var best []string
	for drop := 0; drop < len(prev); drop++ {
		added, ok := subsequenceInsertAlign(prev[drop:], next)
		if !ok || len(added) == 0 {
			continue
		}
		if len(best) == 0 || len(added) < len(best) {
			best = added
		}
	}
	if len(best) == 0 {
		return nil, false
	}
	return best, true
}

func subsequenceInsertAlign(prev, next []string) ([]string, bool) {
	if len(prev) == 0 {
		return copyScores(next), true
	}
	i := 0
	atEnd := true
	var added []string
	for _, v := range next {
		if i < len(prev) && prev[i] == v {
			if len(added) > 0 {
				atEnd = false
			}
			i++
			continue
		}
		added = append(added, v)
	}
	if i != len(prev) {
		return nil, false
	}
	added = copyScores(added)
	if !atEnd {
		slices.Reverse(added)
	}
	return added, true
}

// rollingTail appends the unseen tail when a long suffix of prev is a prefix of next.
// A one-pill accidental match against a long window is not a roll.
func rollingTail(prev, next []string) ([]string, bool) {
	k := sessionOverlap(prev, next)
	if k == 0 {
		return nil, false
	}
	if k == len(next) {
		return nil, true
	}
	if len(prev) > 0 && k*2 < len(prev) && len(next)-k > 2 {
		return nil, false
	}
	return copyScores(next[k:]), true
}

func commonPrefixLen(a, b []string) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	return i
}

func commonSuffixLen(a, b []string) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	i := 0
	for i < n && a[len(a)-1-i] == b[len(b)-1-i] {
		i++
	}
	return i
}

func contiguousIn(haystack, window []string) bool {
	if len(window) == 0 || len(window) > len(haystack) {
		return false
	}
	for i := 0; i+len(window) <= len(haystack); i++ {
		if slices.Equal(haystack[i:i+len(window)], window) {
			return true
		}
	}
	return false
}

func compactScores(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && s != "?" {
			out = append(out, s)
		}
	}
	return out
}

func copyScores(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	return append([]string(nil), in...)
}

func longestScores(cands [][]string) []string {
	var best []string
	for _, c := range cands {
		if len(c) > len(best) {
			best = c
		}
	}
	return best
}

// pickScoreWindow chooses the strip that continues lastVisible.
// Any candidate that adds new pills beats an exact duplicate of prev (stale CDP read).
func pickScoreWindow(prev []string, cands [][]string) []string {
	if len(cands) == 0 {
		return nil
	}
	if len(prev) == 0 {
		return longestScores(cands)
	}
	var best []string
	bestRank := -1
	for _, c := range cands {
		if len(c) == 0 {
			continue
		}
		if slices.Equal(prev, c) {
			continue
		}
		delta, ok := visibleDelta(prev, c)
		if !ok || len(delta) == 0 {
			continue
		}
		rank := len(delta)*1000 + len(c)
		if rank > bestRank {
			bestRank = rank
			best = c
		}
	}
	if best != nil {
		return best
	}
	for _, c := range cands {
		if slices.Equal(prev, c) {
			return c
		}
	}
	return longestScores(cands)
}

// SnapshotJSON returns the session log as {"scores":[...]} or an error when
// no snapshot has arrived. There is no maximum JSON size.
func (b *ScoresBinding) SnapshotJSON() ([]byte, error) {
	if b == nil {
		return nil, fmt.Errorf("scores unavailable")
	}
	b.mu.Lock()
	has := b.hasSnapshot
	scores := b.session
	b.mu.Unlock()
	if !has {
		if b.isLuckyJet() {
			return nil, fmt.Errorf("luckyjet not ready")
		}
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
	if b == nil || id == "" {
		return
	}
	matched := aviatorNextCDPTargetURL(url)
	if b.isLuckyJet() {
		matched = luckyJetCDPTargetURL(url)
	}
	if !matched {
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

const installLuckyJetScoresObserverJS = `(() => {
	function publish(win, scores) {
		const payload = JSON.stringify({v:1, kind:"snapshot", scores: scores});
		const fn = (win && win.supervisorAviatorScores) || window.supervisorAviatorScores;
		if (typeof fn === "function") fn(payload);
	}
	function readHistory(history) {
		return [...history.children]
			.map((el) => (el.textContent || "").trim())
			.filter((t) => t !== "" && t !== "?");
	}
	function armHistory(doc, win, history) {
		if (!doc || !win || !history) return "wait";
		if (win.__supervisorScoresObs) return "ok";
		function snapshot() {
			publish(win, readHistory(history));
		}
		const obs = new MutationObserver((mutationsList) => {
			let addedScore = false;
			for (const mutation of mutationsList) {
				if (mutation.type === "childList" && mutation.addedNodes.length > 0) {
					mutation.addedNodes.forEach((node) => {
						if (node.nodeType === Node.ELEMENT_NODE && (node.textContent || "").trim() !== "?") {
							addedScore = true;
						}
					});
				}
			}
			if (addedScore) snapshot();
		});
		obs.observe(history, {childList: true});
		win.__supervisorScoresObs = true;
		snapshot();
		return "ok";
	}
	function ensure(doc, win) {
		if (!doc || !win) return "wait";
		if (win.__supervisorScoresObs) return "ok";
		const history = doc.querySelector("div[data-history-strip]");
		if (history) return armHistory(doc, win, history);
		if (win.__supervisorScoresBootstrap) return "pending";
		const root = doc.documentElement || doc;
		if (!root) return "wait";
		win.__supervisorScoresBootstrap = true;
		const boot = new MutationObserver(() => {
			const found = doc.querySelector("div[data-history-strip]");
			if (!found) return;
			boot.disconnect();
			armHistory(doc, win, found);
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

const readLuckyJetScoresJS = `(() => {
	function read(doc) {
		if (!doc) return null;
		const history = doc.querySelector("div[data-history-strip]");
		if (!history) return null;
		return [...history.children]
			.map((el) => (el.textContent || "").trim())
			.filter((t) => t !== "" && t !== "?");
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
	b.refreshMu.Lock()
	defer b.refreshMu.Unlock()
	return b.refreshLocked(ctx)
}

func (b *ScoresBinding) tryRefresh(ctx context.Context) bool {
	if b == nil || ctx.Err() != nil {
		return false
	}
	if !b.refreshMu.TryLock() {
		return false
	}
	defer b.refreshMu.Unlock()
	return b.refreshLocked(ctx)
}

func (b *ScoresBinding) refreshLocked(ctx context.Context) bool {
	if visible, ok := b.pullPreferredVisible(ctx); ok {
		b.mergeVisibleIntoSession(visible)
		return true
	}
	return false
}

// pollScores periodically refreshes the visible Aviator strip for the lifetime of ctx.
// On live OOPIF frames where Runtime.addBinding cannot attach, this keeps session
// accumulation advancing even when the operator is not actively running game scores.
func (b *ScoresBinding) pollScores(ctx context.Context) {
	ticker := time.NewTicker(scoresBackgroundPollPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pollCtx, cancel := context.WithTimeout(ctx, scoresBackgroundPollTimeout)
			b.tryRefresh(pollCtx)
			cancel()
		}
	}
}

// pullPreferredVisible reads .payouts-block the same way autocashout finds the game:
// one aviator-next CDP target, then one preferred frame. A target whose strip has
// not changed loses to a frame read that contains new pills.
func (b *ScoresBinding) pullPreferredVisible(ctx context.Context) ([]string, bool) {
	var cands [][]string
	sawEmptyBlock := false
	tctx, tcancel := context.WithTimeout(ctx, scoresTargetsProbe)
	infos, err := chromedp.Targets(tctx)
	tcancel()
	if err == nil {
		infos = b.mergeScoreTargets(infos)
		if info := b.pickTarget(infos); info != nil {
			if visible, ok := b.pullVisibleEphemeral(ctx, info.TargetID); ok {
				if len(visible) > 0 {
					cands = append(cands, visible)
				} else {
					sawEmptyBlock = true
				}
			}
		}
	}
	listCtx, listCancel := context.WithTimeout(ctx, scoresTargetsProbe)
	frames, ferr := listPageFrames(listCtx)
	listCancel()
	if ferr == nil {
		var fr *cdp.Frame
		if b.isLuckyJet() {
			fr = pickPreferredLuckyJetFrame(frames)
		} else {
			fr = pickPreferredGameFrame(frames, autocashoutGameFrameURL)
		}
		if fr != nil {
			if id, ok := matchTargetForFrameURL(infos, fr.URL); ok {
				if visible, ok := b.pullVisibleEphemeral(ctx, id); ok {
					if len(visible) > 0 {
						cands = append(cands, visible)
					} else {
						sawEmptyBlock = true
					}
				}
			}
			probe, cancel := context.WithTimeout(ctx, scoresReadProbe)
			raw, evalErr := evaluateInIsolatedWorld(probe, fr.ID, b.readScript(), isolatedWorldEval{
				WorldName: "supervisorScores",
			})
			cancel()
			if evalErr == nil {
				if visible, ok := parseVisibleJSON(raw); ok {
					if len(visible) > 0 {
						cands = append(cands, visible)
					} else {
						sawEmptyBlock = true
					}
				}
			}
		}
	}
	if v, ok := b.pullVisible(ctx); ok {
		if len(v) > 0 {
			cands = append(cands, v)
		} else {
			sawEmptyBlock = true
		}
	}
	chosen := pickScoreWindow(b.lastVisibleSnapshot(), cands)
	if len(chosen) > 0 {
		return chosen, true
	}
	if sawEmptyBlock {
		return []string{}, true
	}
	return nil, false
}

// pullVisibleEphemeral evaluates on a fresh target session. The observer's
// long-lived gameContext is not reused for reads; a detached session kept
// returning the first strip.
func (b *ScoresBinding) pullVisibleEphemeral(parent context.Context, id target.ID) ([]string, bool) {
	frameCtx, cancel := chromedp.NewContext(parent, chromedp.WithTargetID(id), chromedp.WithDetachOnCancel())
	defer cancel()
	return b.pullVisible(frameCtx)
}

func (b *ScoresBinding) lastVisibleSnapshot() []string {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return copyScores(b.lastVisible)
}

func parseVisibleJSON(raw string) ([]string, bool) {
	if raw == "" {
		return nil, false
	}
	var scores []string
	if err := json.Unmarshal([]byte(raw), &scores); err != nil || scores == nil {
		return nil, false
	}
	return scores, true
}

func (b *ScoresBinding) pullVisible(ctx context.Context) ([]string, bool) {
	probe, cancel := context.WithTimeout(ctx, scoresReadProbe)
	defer cancel()
	raw, err := chromedp.Run(probe, chromedp.Evaluate[string](b.readScript()))
	if err != nil {
		return nil, false
	}
	return parseVisibleJSON(raw)
}

// InstallScoresObserverForGame injects a bootstrap MutationObserver in the game
// document (Aviator or Lucky Jet) and seeds the in-memory snapshot.
func InstallScoresObserverForGame(ctx context.Context, b *ScoresBinding) error {
	return InstallAviatorScoresObserver(ctx, b)
}

// InstallAviatorScoresObserver injects a bootstrap MutationObserver in the game
// document and seeds the in-memory snapshot when the strip is reachable.
// Entry=ready is not gated on this goroutine; failure only affects push updates.
func InstallAviatorScoresObserver(ctx context.Context, b *ScoresBinding) error {
	deadline := time.Now().Add(scoresObserverBudget)
	var lastPull time.Time
	pullFrameTree := func() {
		lastPull = time.Now()
		// Same OOPIF frame-tree read as SCORES / game scores; binding-only install
		// often misses OOPIF targets when CDP Targets list only the 1win tab.
		b.Refresh(ctx)
	}
	obsJS := b.observerScript()
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return fmt.Errorf("scores unavailable")
		}
		state, err := installScoresInTargets(ctx, b)
		if err != nil {
			return err
		}
		if state == "wait" {
			result, evalErr := chromedp.Run(ctx, chromedp.Evaluate[string](obsJS))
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
	info := b.pickTarget(infos)
	if info == nil {
		return "wait", nil
	}
	frameCtx, err := b.gameContext(ctx, info.TargetID)
	if err != nil {
		return "wait", nil
	}
	probe, probeCancel := context.WithTimeout(frameCtx, 2*time.Second)
	result, evalErr := chromedp.Run(probe, chromedp.Evaluate[string](b.observerScript()))
	probeCancel()
	if evalErr != nil {
		return "wait", nil
	}
	return result, nil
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
	if _, err := fmt.Sscanf(line, "OK %d", &n); err != nil || n < 2 {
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
