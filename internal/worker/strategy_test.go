package worker

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/registry"
	"github.com/cloudpayout/supervisor/internal/strategy"
)

func TestStrategyUsesAccumulatedSessionOrder(t *testing.T) {
	prog, err := strategy.Load("fivelow")
	if err != nil {
		t.Fatal(err)
	}
	b := &ScoresBinding{}
	// Baseline strip is excluded; only subsequent live rounds accumulate.
	b.mergeVisibleIntoSession([]string{"0.90x", "3.00x"})
	b.mergeVisibleIntoSession([]string{"3.00x", "1.10x"})
	b.mergeVisibleIntoSession([]string{"1.10x", "1.20x"})
	b.mergeVisibleIntoSession([]string{"1.20x", "1.30x"})
	b.mergeVisibleIntoSession([]string{"1.30x", "1.40x"})
	b.mergeVisibleIntoSession([]string{"1.40x", "1.50x"})

	raw, err := b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	var msg struct {
		Scores []string `json:"scores"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatal(err)
	}
	if len(msg.Scores) != 5 {
		t.Fatalf("expected 5 accumulated live scores, got %v", msg.Scores)
	}
	values := strategy.ParseMultipliers(msg.Scores)
	var cur strategy.Cursor
	cur.Rounds = len(values)
	if !prog.Fire(&cur, values) {
		t.Fatalf("expected fivelow to fire on trailing 5 of %v", values)
	}

	// Trailing high score must prevent firing even if earlier 5 were low.
	b2 := &ScoresBinding{}
	b2.mergeVisibleIntoSession([]string{"0.90x", "1.10x"})
	b2.mergeVisibleIntoSession([]string{"1.10x", "1.20x"})
	b2.mergeVisibleIntoSession([]string{"1.20x", "1.30x"})
	b2.mergeVisibleIntoSession([]string{"1.30x", "1.40x"})
	b2.mergeVisibleIntoSession([]string{"1.40x", "1.50x"})
	b2.mergeVisibleIntoSession([]string{"1.50x", "3.00x"})
	raw2, err := b2.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	msg.Scores = nil
	if err := json.Unmarshal(raw2, &msg); err != nil {
		t.Fatal(err)
	}
	cur2 := strategy.Cursor{Rounds: len(msg.Scores)}
	if prog.Fire(&cur2, strategy.ParseMultipliers(msg.Scores)) {
		t.Fatalf("expected fivelow not to fire when newest is 3.00 in %v", msg.Scores)
	}
}

func TestStrategyIgnoresPreloadHistoryAndDoesNotBlend(t *testing.T) {
	prog, err := strategy.Load("fivelow")
	if err != nil {
		t.Fatal(err)
	}
	b := &ScoresBinding{}
	// Pre-load history already has 5 low scores, which would satisfy fivelow if ingested.
	b.mergeVisibleIntoSession([]string{"1.10x", "1.20x", "1.30x", "1.40x", "1.50x"})
	raw, err := b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	var msg struct {
		Scores []string `json:"scores"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatal(err)
	}
	var cur strategy.Cursor
	if prog.Fire(&cur, strategy.ParseMultipliers(msg.Scores)) {
		t.Fatalf("strategy fired on pre-load history: %v", msg.Scores)
	}

	// FR-005: 4 live low rounds must NOT blend with pre-load history to satisfy k=5.
	for i, s := range []string{"1.11x", "1.12x", "1.13x", "1.14x"} {
		prev := append([]string{"1.10x", "1.20x", "1.30x", "1.40x", "1.50x"}, []string{"1.11x", "1.12x", "1.13x", "1.14x"}[:i+1]...)
		b.mergeVisibleIntoSession(prev)
		raw, err := b.SnapshotJSON()
		if err != nil {
			t.Fatal(err)
		}
		msg.Scores = nil
		if err := json.Unmarshal(raw, &msg); err != nil {
			t.Fatal(err)
		}
		cur.Rounds = len(msg.Scores)
		if prog.Fire(&cur, strategy.ParseMultipliers(msg.Scores)) {
			t.Fatalf("strategy blended pre-load with %d live rounds: %v", i+1, msg.Scores)
		}
		_ = s
	}

	// 5th live low round satisfies fivelow.
	b.mergeVisibleIntoSession([]string{"1.10x", "1.20x", "1.30x", "1.40x", "1.50x", "1.11x", "1.12x", "1.13x", "1.14x", "1.15x"})
	raw, err = b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	msg.Scores = nil
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatal(err)
	}
	cur.Rounds = len(msg.Scores)
	if !prog.Fire(&cur, strategy.ParseMultipliers(msg.Scores)) {
		t.Fatalf("expected strategy to fire after 5 live low rounds: %v", msg.Scores)
	}
}

func TestStrategyWaitRoundsCountsLiveRoundsOnly(t *testing.T) {
	prog, err := strategy.Parse("wait rounds 3\nbet\n")
	if err != nil {
		t.Fatal(err)
	}
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"2.00x", "3.00x", "4.00x", "5.00x"})
	var cur strategy.Cursor
	// Before any live round, wait counter stays 0.
	raw, err := b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	var msg struct {
		Scores []string `json:"scores"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatal(err)
	}
	if len(msg.Scores) != 0 || prog.Fire(&cur, strategy.ParseMultipliers(msg.Scores)) {
		t.Fatalf("expected wait rounds not to advance on pre-load history: %v", msg.Scores)
	}

	// Two live rounds are not enough for wait rounds 3.
	b.mergeVisibleIntoSession([]string{"2.00x", "3.00x", "4.00x", "5.00x", "1.50x", "1.60x"})
	raw, _ = b.SnapshotJSON()
	msg.Scores = nil
	_ = json.Unmarshal(raw, &msg)
	cur.Rounds = len(msg.Scores)
	if prog.Fire(&cur, strategy.ParseMultipliers(msg.Scores)) {
		t.Fatalf("fired after only 2 live rounds")
	}

	// Third live round satisfies wait rounds 3.
	b.mergeVisibleIntoSession([]string{"2.00x", "3.00x", "4.00x", "5.00x", "1.50x", "1.60x", "1.70x"})
	raw, _ = b.SnapshotJSON()
	msg.Scores = nil
	_ = json.Unmarshal(raw, &msg)
	cur.Rounds = len(msg.Scores)
	if !prog.Fire(&cur, strategy.ParseMultipliers(msg.Scores)) {
		t.Fatalf("expected wait rounds 3 to fire after 3 live rounds")
	}
}

func TestStrategyWhenNewestExcludesPreloadAndFiresOnBaselineRepeat(t *testing.T) {
	prog, err := strategy.Parse("when newest equals 1.50\nbet\n")
	if err != nil {
		t.Fatal(err)
	}
	b := &ScoresBinding{}
	// Pre-load history ends with 1.50x, which would satisfy `when newest equals 1.50` if ingested.
	b.mergeVisibleIntoSession([]string{"2.20x", "1.50x"})
	raw, err := b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	var msg struct {
		Scores []string `json:"scores"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatal(err)
	}
	var cur strategy.Cursor
	if prog.Fire(&cur, strategy.ParseMultipliers(msg.Scores)) {
		t.Fatalf("when newest fired on pre-load history: %v", msg.Scores)
	}

	// FR-006 / SC-004: live round repeating the newest baseline value (1.50x) must still
	// be recorded and trigger the strategy.
	b.mergeVisibleIntoSession([]string{"2.20x", "1.50x", "1.50x"})
	raw, err = b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	msg.Scores = nil
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatal(err)
	}
	cur.Rounds = len(msg.Scores)
	if !prog.Fire(&cur, strategy.ParseMultipliers(msg.Scores)) {
		t.Fatalf("expected when newest to fire on live round repeating baseline value: %v", msg.Scores)
	}
}

func TestRunStrategyActivityStateTransitions(t *testing.T) {
	prog, err := strategy.Load("fivelow")
	if err != nil {
		t.Fatal(err)
	}
	store := registry.Store{Path: filepath.Join(t.TempDir(), "registry.json")}
	const id = "inst-1"
	if err := store.Update(func(doc *registry.Document) error {
		doc.Instances = append(doc.Instances, registry.Instance{
			ID:            id,
			State:         registry.StateRunning,
			CreatedAt:     time.Now().UTC(),
			ProfileDir:    t.TempDir(),
			Casino:        "onewin",
			Entry:         "ready",
			Strategy:      prog.Name,
			ActivityState: string(prog.ActivityState(strategy.Cursor{}, nil)),
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	b := &ScoresBinding{}
	b.BeginSessionRecording()

	var mu sync.Mutex
	var transitions []strategy.ActivityState
	var notices []string
	var bets int
	onState := func(st strategy.ActivityState) {
		mu.Lock()
		transitions = append(transitions, st)
		mu.Unlock()
		_ = store.Update(func(doc *registry.Document) error {
			i := doc.Find(id)
			if i >= 0 {
				doc.Instances[i].ActivityState = string(st)
			}
			return nil
		})
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		runStrategyWithDeps(ctx, prog, 2.35, 5, b, cancel, func(msg string) {
			mu.Lock()
			notices = append(notices, msg)
			mu.Unlock()
		}, strategyRunnerDeps{
			pollInterval: 5 * time.Millisecond,
			verify:       func(context.Context, float64, float64) error { return nil },
			placeBet: func(context.Context) error {
				mu.Lock()
				bets++
				mu.Unlock()
				return nil
			},
			onState: onState,
		})
	}()

	pushScores := func(scores ...string) {
		raw, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": scores})
		b.Apply(string(raw))
	}
	readState := func() string {
		var got string
		_ = store.View(func(doc *registry.Document) error {
			if i := doc.Find(id); i >= 0 {
				got = doc.Instances[i].ActivityState
			}
			return nil
		})
		return got
	}
	waitState := func(want strategy.ActivityState) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if readState() == string(want) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for state %q, got %q", want, readState())
	}

	// Initial state is waiting; first snapshot establishes pre-load baseline.
	waitState(strategy.StateWaiting)
	pushScores("3.00x")

	// 1st low round activates careful immediately.
	pushScores("3.00x", "1.10x")
	waitState(strategy.StateCareful)

	// Rounds 2..4 stay careful without redundant transition writes.
	pushScores("3.00x", "1.10x", "1.20x")
	pushScores("3.00x", "1.10x", "1.20x", "1.30x")
	pushScores("3.00x", "1.10x", "1.20x", "1.30x", "1.40x")
	time.Sleep(40 * time.Millisecond)
	waitState(strategy.StateCareful)

	// High round breaks streak -> waiting.
	pushScores("1.10x", "1.20x", "1.30x", "1.40x", "3.00x")
	waitState(strategy.StateWaiting)

	// Next 1st low round -> careful; 4 more low rounds -> betting.
	pushScores("1.20x", "1.30x", "1.40x", "3.00x", "1.05x")
	waitState(strategy.StateCareful)
	pushScores("1.30x", "1.40x", "3.00x", "1.05x", "1.06x")
	pushScores("1.40x", "3.00x", "1.05x", "1.06x", "1.07x")
	pushScores("3.00x", "1.05x", "1.06x", "1.07x", "1.08x")
	pushScores("1.05x", "1.06x", "1.07x", "1.08x", "1.09x")
	waitState(strategy.StateBetting)

	// Next high round transitions betting -> waiting.
	pushScores("1.06x", "1.07x", "1.08x", "1.09x", "2.50x")
	waitState(strategy.StateWaiting)

	cancel()
	<-done

	mu.Lock()
	defer mu.Unlock()
	if bets != 1 {
		t.Fatalf("expected 1 bet placed, got %d", bets)
	}
	wantSeq := []strategy.ActivityState{
		strategy.StateCareful,
		strategy.StateWaiting,
		strategy.StateCareful,
		strategy.StateBetting,
		strategy.StateWaiting,
	}
	if len(transitions) != len(wantSeq) {
		t.Fatalf("transitions=%v want=%v (no redundant writes)", transitions, wantSeq)
	}
	for i := range wantSeq {
		if transitions[i] != wantSeq[i] {
			t.Fatalf("transitions[%d]=%q want=%q (all=%v)", i, transitions[i], wantSeq[i], transitions)
		}
	}
	wantNotices := []string{
		"strategy state waiting -> careful",
		"strategy state careful -> waiting",
		"strategy state waiting -> careful",
		"strategy state careful -> betting",
		"strategy state betting -> waiting",
	}
	// Note: "strategy bet placed" is also logged after betting transition.
	var stateNotices []string
	for _, n := range notices {
		if n != "strategy bet placed" {
			stateNotices = append(stateNotices, n)
		}
	}
	if len(stateNotices) != len(wantNotices) {
		t.Fatalf("stateNotices=%v want=%v", stateNotices, wantNotices)
	}
	for i := range wantNotices {
		if stateNotices[i] != wantNotices[i] {
			t.Fatalf("stateNotices[%d]=%q want=%q", i, stateNotices[i], wantNotices[i])
		}
	}
}

func TestRunStrategyNonLoopingAndFailureStates(t *testing.T) {
	// Non-looping single-block strategy transitions betting -> waiting on next round.
	prog, err := strategy.Parse("when newest below 2.00\nbet")
	if err != nil {
		t.Fatal(err)
	}
	b := &ScoresBinding{}
	b.BeginSessionRecording()
	var mu sync.Mutex
	var states []strategy.ActivityState
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		runStrategyWithDeps(ctx, prog, 2.35, 5, b, cancel, func(string) {}, strategyRunnerDeps{
			pollInterval: 5 * time.Millisecond,
			verify:       func(context.Context, float64, float64) error { return nil },
			placeBet:     func(context.Context) error { return nil },
			onState: func(st strategy.ActivityState) {
				mu.Lock()
				states = append(states, st)
				mu.Unlock()
			},
		})
	}()

	raw0, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": []string{"9.00x"}})
	b.Apply(string(raw0))
	raw1, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": []string{"9.00x", "1.50x"}})
	b.Apply(string(raw1))
	time.Sleep(30 * time.Millisecond)
	raw2, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": []string{"9.00x", "1.50x", "1.60x"}})
	b.Apply(string(raw2))
	time.Sleep(30 * time.Millisecond)
	cancel()
	<-done

	mu.Lock()
	gotStates := append([]strategy.ActivityState(nil), states...)
	mu.Unlock()
	if len(gotStates) != 2 || gotStates[0] != strategy.StateBetting || gotStates[1] != strategy.StateWaiting {
		t.Fatalf("non-looping states=%v want [betting waiting]", gotStates)
	}

	// Failed bet placement stops without emitting betting.
	bFail := &ScoresBinding{}
	bFail.BeginSessionRecording()
	var failStates []strategy.ActivityState
	ctx2, cancel2 := context.WithCancel(context.Background())
	stopped := false
	done2 := make(chan struct{})
	go func() {
		defer close(done2)
		runStrategyWithDeps(ctx2, prog, 2.35, 5, bFail, func() {
			stopped = true
			cancel2()
		}, func(string) {}, strategyRunnerDeps{
			pollInterval: 5 * time.Millisecond,
			verify:       func(context.Context, float64, float64) error { return nil },
			placeBet:     func(context.Context) error { return errors.New("bet_disabled") },
			onState: func(st strategy.ActivityState) {
				failStates = append(failStates, st)
			},
		})
	}()
	bFail.Apply(string(raw0))
	bFail.Apply(string(raw1))
	<-done2
	if !stopped {
		t.Fatal("expected stop on failed bet")
	}
	if len(failStates) != 0 {
		t.Fatalf("expected no betting state on failed bet, got %v", failStates)
	}

	// Pane drift stops without emitting betting.
	bDrift := &ScoresBinding{}
	bDrift.BeginSessionRecording()
	var driftStates []strategy.ActivityState
	ctx3, cancel3 := context.WithCancel(context.Background())
	driftStopped := false
	done3 := make(chan struct{})
	go func() {
		defer close(done3)
		runStrategyWithDeps(ctx3, prog, 2.35, 5, bDrift, func() {
			driftStopped = true
			cancel3()
		}, func(string) {}, strategyRunnerDeps{
			pollInterval: 5 * time.Millisecond,
			verify:       func(context.Context, float64, float64) error { return errors.New("strategy:pane_drift:value_mismatch") },
			placeBet:     func(context.Context) error { return nil },
			onState: func(st strategy.ActivityState) {
				driftStates = append(driftStates, st)
			},
		})
	}()
	bDrift.Apply(string(raw0))
	bDrift.Apply(string(raw1))
	<-done3
	if !driftStopped {
		t.Fatal("expected stop on pane drift")
	}
	if len(driftStates) != 0 {
		t.Fatalf("expected no betting state on pane drift, got %v", driftStates)
	}

	// Consecutive bets on a looping strategy remain in betting without dropping to waiting/null.
	loopProg, err := strategy.Parse("when newest below 2.00\nbet\nloop")
	if err != nil {
		t.Fatal(err)
	}
	bLoop := &ScoresBinding{}
	bLoop.BeginSessionRecording()
	var loopMu sync.Mutex
	var loopStates []strategy.ActivityState
	var loopBets int
	ctx4, cancel4 := context.WithCancel(context.Background())
	done4 := make(chan struct{})
	go func() {
		defer close(done4)
		runStrategyWithDeps(ctx4, loopProg, 2.35, 5, bLoop, cancel4, func(string) {}, strategyRunnerDeps{
			pollInterval: 5 * time.Millisecond,
			verify:       func(context.Context, float64, float64) error { return nil },
			placeBet: func(context.Context) error {
				loopMu.Lock()
				loopBets++
				loopMu.Unlock()
				return nil
			},
			onState: func(st strategy.ActivityState) {
				loopMu.Lock()
				loopStates = append(loopStates, st)
				loopMu.Unlock()
			},
		})
	}()
	bLoop.Apply(string(raw0))
	bLoop.Apply(string(raw1))
	time.Sleep(30 * time.Millisecond)
	bLoop.Apply(string(raw2))
	time.Sleep(30 * time.Millisecond)
	cancel4()
	<-done4

	loopMu.Lock()
	gotLoopBets := loopBets
	gotLoopStates := append([]strategy.ActivityState(nil), loopStates...)
	loopMu.Unlock()
	if gotLoopBets != 2 {
		t.Fatalf("expected 2 consecutive bets, got %d", gotLoopBets)
	}
	if len(gotLoopStates) != 1 || gotLoopStates[0] != strategy.StateBetting {
		t.Fatalf("expected single transition to betting across consecutive bets, got %v", gotLoopStates)
	}
}

func TestRunStrategyConcurrentMultiInstanceIsolation(t *testing.T) {
	prog, err := strategy.Load("fivelow")
	if err != nil {
		t.Fatal(err)
	}
	store := registry.Store{Path: filepath.Join(t.TempDir(), "registry.json")}
	if err := store.Update(func(doc *registry.Document) error {
		doc.Instances = []registry.Instance{
			{ID: "inst-a", State: registry.StateRunning, CreatedAt: time.Now().UTC(), ProfileDir: t.TempDir(), Casino: "onewin", Entry: "ready", Strategy: prog.Name, ActivityState: string(strategy.StateWaiting)},
			{ID: "inst-b", State: registry.StateRunning, CreatedAt: time.Now().UTC(), ProfileDir: t.TempDir(), Casino: "onewin", Entry: "ready", Strategy: prog.Name, ActivityState: string(strategy.StateWaiting)},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	makeUpdater := func(id string) func(strategy.ActivityState) {
		return func(st strategy.ActivityState) {
			_ = store.Update(func(doc *registry.Document) error {
				if i := doc.Find(id); i >= 0 {
					doc.Instances[i].ActivityState = string(st)
				}
				return nil
			})
		}
	}

	bA, bB := &ScoresBinding{}, &ScoresBinding{}
	bA.BeginSessionRecording()
	bB.BeginSessionRecording()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		runStrategyWithDeps(ctx, prog, 2.35, 5, bA, cancel, func(string) {}, strategyRunnerDeps{
			pollInterval: 5 * time.Millisecond,
			verify:       func(context.Context, float64, float64) error { return nil },
			placeBet:     func(context.Context) error { return nil },
			onState:      makeUpdater("inst-a"),
		})
	}()
	go func() {
		defer wg.Done()
		runStrategyWithDeps(ctx, prog, 2.35, 5, bB, cancel, func(string) {}, strategyRunnerDeps{
			pollInterval: 5 * time.Millisecond,
			verify:       func(context.Context, float64, float64) error { return nil },
			placeBet:     func(context.Context) error { return nil },
			onState:      makeUpdater("inst-b"),
		})
	}()

	push := func(b *ScoresBinding, scores ...string) {
		raw, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": scores})
		b.Apply(string(raw))
	}
	// Establish pre-load baselines, then advance A to careful and B to betting simultaneously.
	push(bA, "3.00x")
	push(bB, "3.00x")
	push(bA, "3.00x", "1.10x")
	push(bB, "3.00x", "1.10x")
	push(bB, "3.00x", "1.10x", "1.20x")
	push(bB, "3.00x", "1.10x", "1.20x", "1.30x")
	push(bB, "3.00x", "1.10x", "1.20x", "1.30x", "1.40x")
	push(bB, "3.00x", "1.10x", "1.20x", "1.30x", "1.40x", "1.50x")

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var stA, stB string
		_ = store.View(func(doc *registry.Document) error {
			if i := doc.Find("inst-a"); i >= 0 {
				stA = doc.Instances[i].ActivityState
			}
			if i := doc.Find("inst-b"); i >= 0 {
				stB = doc.Instances[i].ActivityState
			}
			return nil
		})
		if stA == string(strategy.StateCareful) && stB == string(strategy.StateBetting) {
			cancel()
			wg.Wait()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for independent concurrent states (A=careful, B=betting)")
}

func TestParseMultipliersSpanishCommaDecimal(t *testing.T) {
	got := strategy.ParseMultipliers([]string{"1,63x", "2,35", "10,00x", "1.25x"})
	want := []float64{1.63, 2.35, 10.00, 1.25}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("index %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestRunStrategyBrazinoAndOnewinIsolation(t *testing.T) {
	prog, err := strategy.Load("fivelow")
	if err != nil {
		t.Fatal(err)
	}
	store := registry.Store{Path: filepath.Join(t.TempDir(), "registry.json")}
	if err := store.Update(func(doc *registry.Document) error {
		doc.Instances = []registry.Instance{
			{ID: "braz-a", State: registry.StateRunning, CreatedAt: time.Now().UTC(), ProfileDir: t.TempDir(), Casino: "brazino", Entry: "ready", Strategy: prog.Name, ActivityState: string(strategy.StateWaiting)},
			{ID: "ow-b", State: registry.StateRunning, CreatedAt: time.Now().UTC(), ProfileDir: t.TempDir(), Casino: "onewin", Entry: "ready", Strategy: prog.Name, ActivityState: string(strategy.StateWaiting)},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	makeUpdater := func(id string) func(strategy.ActivityState) {
		return func(st strategy.ActivityState) {
			_ = store.Update(func(doc *registry.Document) error {
				if i := doc.Find(id); i >= 0 {
					doc.Instances[i].ActivityState = string(st)
				}
				return nil
			})
		}
	}

	bBraz, bOW := &ScoresBinding{}, &ScoresBinding{}
	bBraz.BeginSessionRecording()
	bOW.BeginSessionRecording()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		runStrategyWithDeps(ctx, prog, 2.35, 5, bBraz, cancel, func(string) {}, strategyRunnerDeps{
			pollInterval: 5 * time.Millisecond,
			verify:       func(context.Context, float64, float64) error { return nil },
			placeBet:     func(context.Context) error { return nil },
			onState:      makeUpdater("braz-a"),
		})
	}()
	go func() {
		defer wg.Done()
		runStrategyWithDeps(ctx, prog, 2.35, 5, bOW, cancel, func(string) {}, strategyRunnerDeps{
			pollInterval: 5 * time.Millisecond,
			verify:       func(context.Context, float64, float64) error { return nil },
			placeBet:     func(context.Context) error { return nil },
			onState:      makeUpdater("ow-b"),
		})
	}()

	push := func(b *ScoresBinding, scores ...string) {
		raw, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": scores})
		b.Apply(string(raw))
	}
	push(bBraz, "3,00x")
	push(bOW, "3.00x")
	push(bBraz, "3,00x", "1,10x")

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var stBraz, stOW string
		_ = store.View(func(doc *registry.Document) error {
			if i := doc.Find("braz-a"); i >= 0 {
				stBraz = doc.Instances[i].ActivityState
			}
			if i := doc.Find("ow-b"); i >= 0 {
				stOW = doc.Instances[i].ActivityState
			}
			return nil
		})
		if stBraz == string(strategy.StateCareful) && stOW == string(strategy.StateWaiting) {
			cancel()
			wg.Wait()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for isolated brazino=careful, onewin=waiting")
}

func TestRunStrategyFivelowSkipsConsecutiveBluesUntilNonBlue(t *testing.T) {
	prog, err := strategy.Load("fivelow")
	if err != nil {
		t.Fatal(err)
	}
	b := &ScoresBinding{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var betsMu sync.Mutex
	var bets int
	betCh := make(chan struct{}, 4)

	go runStrategyWithDeps(ctx, prog, 2.35, 5, b, cancel, func(string) {}, strategyRunnerDeps{
		pollInterval: 5 * time.Millisecond,
		verify:       func(context.Context, float64, float64) error { return nil },
		placeBet: func(context.Context) error {
			betsMu.Lock()
			bets++
			betsMu.Unlock()
			betCh <- struct{}{}
			return nil
		},
	})

	push := func(scores ...string) {
		raw, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": scores})
		b.Apply(string(raw))
	}

	// Pre-load baseline + 5 blues -> first bet.
	push("3.00x")
	push("3.00x", "1.10x")
	push("3.00x", "1.10x", "1.20x")
	push("3.00x", "1.10x", "1.20x", "1.30x")
	push("3.00x", "1.10x", "1.20x", "1.30x", "1.40x")
	push("3.00x", "1.10x", "1.20x", "1.30x", "1.40x", "1.50x")

	select {
	case <-betCh:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for first bet")
	}

	// Consecutive blues after bet must NOT place another bet.
	push("3.00x", "1.10x", "1.20x", "1.30x", "1.40x", "1.50x", "1.60x")
	push("3.00x", "1.10x", "1.20x", "1.30x", "1.40x", "1.50x", "1.60x", "1.70x")
	time.Sleep(40 * time.Millisecond)

	betsMu.Lock()
	gotBeforeNonBlue := bets
	betsMu.Unlock()
	if gotBeforeNonBlue != 1 {
		t.Fatalf("expected 1 bet while streak stayed blue, got %d", gotBeforeNonBlue)
	}

	// Non-blue resets; then 5 more blues trigger the second bet.
	push("3.00x", "1.10x", "1.20x", "1.30x", "1.40x", "1.50x", "1.60x", "1.70x", "2.00x")
	time.Sleep(20 * time.Millisecond)
	push("3.00x", "1.10x", "1.20x", "1.30x", "1.40x", "1.50x", "1.60x", "1.70x", "2.00x", "1.11x")
	push("3.00x", "1.10x", "1.20x", "1.30x", "1.40x", "1.50x", "1.60x", "1.70x", "2.00x", "1.11x", "1.12x")
	push("3.00x", "1.10x", "1.20x", "1.30x", "1.40x", "1.50x", "1.60x", "1.70x", "2.00x", "1.11x", "1.12x", "1.13x")
	push("3.00x", "1.10x", "1.20x", "1.30x", "1.40x", "1.50x", "1.60x", "1.70x", "2.00x", "1.11x", "1.12x", "1.13x", "1.14x")
	push("3.00x", "1.10x", "1.20x", "1.30x", "1.40x", "1.50x", "1.60x", "1.70x", "2.00x", "1.11x", "1.12x", "1.13x", "1.14x", "1.15x")

	select {
	case <-betCh:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for second bet after non-blue reset and 5 new blues")
	}
}

func TestRunStrategyStopsOnBetAmountDrift(t *testing.T) {
	prog, err := strategy.Parse("when newest below 2.00\nbet")
	if err != nil {
		t.Fatal(err)
	}
	b := &ScoresBinding{}
	b.BeginSessionRecording()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var stopped, betCalled bool
	var gotBetAmount float64
	done := make(chan struct{})
	go func() {
		defer close(done)
		runStrategyWithDeps(ctx, prog, 2.35, 12.5, b, func() {
			stopped = true
			cancel()
		}, func(string) {}, strategyRunnerDeps{
			pollInterval: 5 * time.Millisecond,
			verify: func(_ context.Context, _ float64, bet float64) error {
				gotBetAmount = bet
				return errors.New("strategy:pane_drift:bet_amount_mismatch")
			},
			placeBet: func(context.Context) error {
				betCalled = true
				return nil
			},
		})
	}()

	raw0, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": []string{"9.00x"}})
	b.Apply(string(raw0))
	raw1, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": []string{"9.00x", "1.50x"}})
	b.Apply(string(raw1))
	<-done

	if !stopped {
		t.Fatal("expected stop on bet amount drift")
	}
	if betCalled {
		t.Fatal("placeBet should not be called after bet amount drift")
	}
	if gotBetAmount != 12.5 {
		t.Fatalf("verify received betAmount=%v, want 12.5", gotBetAmount)
	}
}

func TestVerifyBetPaneExpr(t *testing.T) {
	expr := verifyBetPaneExpr(2.35, 12.5)
	for _, want := range []string{
		".cashout-spinner app-spinner .input input",
		"2.35",
		".spinner.big .input input",
		"12.5",
		"bet_amount_mismatch",
		"1e-6",
	} {
		if !strings.Contains(expr, want) {
			t.Fatalf("verifyBetPaneExpr missing %q", want)
		}
	}
}

func TestVerifyPaneStepRetryable(t *testing.T) {
	for _, step := range []string{"no_pane", "no_input", "no_bet_amount_input"} {
		if !verifyPaneStepRetryable(step) {
			t.Fatalf("%q should retry", step)
		}
	}
	for _, step := range []string{"value_mismatch", "switch_still_off", "automatic_off", "bet_amount_mismatch"} {
		if verifyPaneStepRetryable(step) {
			t.Fatalf("%q should not retry", step)
		}
	}
}

func TestRunStrategySingleClickPerCompletedRound(t *testing.T) {
	prog, err := strategy.Load("fivelow")
	if err != nil {
		t.Fatal(err)
	}
	b := NewScoresBinding("luckyjet")
	b.BeginSessionRecording()
	b.mergeVisibleIntoSession([]string{"2.00x"})

	var mu sync.Mutex
	var states []strategy.ActivityState
	var bets int
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		runStrategyWithDeps(ctx, prog, 2.0, 5.0, b, cancel, func(string) {}, strategyRunnerDeps{
			pollInterval: 10 * time.Millisecond,
			verify:       func(context.Context, float64, float64) error { return nil },
			placeBet: func(context.Context) error {
				mu.Lock()
				bets++
				mu.Unlock()
				return nil
			},
			onState: func(st strategy.ActivityState) {
				mu.Lock()
				states = append(states, st)
				mu.Unlock()
			},
		})
	}()

	// Complete 5 low live rounds -> fivelow fires bet once, transitions to betting.
	b.mergeVisibleIntoSession([]string{"2.00x", "1.50x"})
	b.mergeVisibleIntoSession([]string{"2.00x", "1.50x", "1.40x"})
	b.mergeVisibleIntoSession([]string{"2.00x", "1.50x", "1.40x", "1.30x"})
	b.mergeVisibleIntoSession([]string{"2.00x", "1.50x", "1.40x", "1.30x", "1.20x"})
	b.mergeVisibleIntoSession([]string{"2.00x", "1.50x", "1.40x", "1.30x", "1.20x", "1.10x"})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := bets
		mu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Let several poll ticks pass with no new round completed -> still only 1 bet.
	time.Sleep(60 * time.Millisecond)
	cancel()
	<-done

	mu.Lock()
	defer mu.Unlock()
	if bets != 1 {
		t.Fatalf("expected exactly 1 bet click for 1 completed round, got %d", bets)
	}
	if len(states) == 0 || states[len(states)-1] != strategy.StateBetting {
		t.Fatalf("expected betting state transition, got %v", states)
	}
}

func TestRunStrategyDisableBetting(t *testing.T) {
	t.Run("single_block_transitions_and_ignores_bet_error", func(t *testing.T) {
		prog, err := strategy.Load("fivelow")
		if err != nil {
			t.Fatal(err)
		}
		b := &ScoresBinding{}
		b.BeginSessionRecording()

		var mu sync.Mutex
		var transitions []strategy.ActivityState
		var notices []string
		var bets int
		stopped := false

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		stop := func() {
			mu.Lock()
			stopped = true
			mu.Unlock()
			cancel()
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			runStrategyWithDeps(ctx, prog, 2.35, 5, b, stop, func(msg string) {
				mu.Lock()
				notices = append(notices, msg)
				mu.Unlock()
			}, strategyRunnerDeps{
				pollInterval:   5 * time.Millisecond,
				disableBetting: true,
				verify:         func(context.Context, float64, float64) error { return nil },
				placeBet: func(context.Context) error {
					mu.Lock()
					bets++
					mu.Unlock()
					return errors.New("bet button disabled")
				},
				onState: func(st strategy.ActivityState) {
					mu.Lock()
					transitions = append(transitions, st)
					mu.Unlock()
				},
			})
		}()

		pushScores := func(scores ...string) {
			raw, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": scores})
			b.Apply(string(raw))
		}
		waitForNotice := func(want string) {
			t.Helper()
			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) {
				mu.Lock()
				for _, n := range notices {
					if n == want {
						mu.Unlock()
						return
					}
				}
				mu.Unlock()
				time.Sleep(10 * time.Millisecond)
			}
			mu.Lock()
			defer mu.Unlock()
			t.Fatalf("timed out waiting for notice %q; got %v", want, notices)
		}

		// Baseline round, then 5 low rounds -> careful -> betting + "strategy bet ignored".
		pushScores("3.00x")
		pushScores("3.00x", "1.10x")
		waitForNotice("strategy state waiting -> careful")
		pushScores("3.00x", "1.10x", "1.20x")
		pushScores("3.00x", "1.10x", "1.20x", "1.30x")
		pushScores("3.00x", "1.10x", "1.20x", "1.30x", "1.40x")
		pushScores("1.10x", "1.20x", "1.30x", "1.40x", "1.50x")
		waitForNotice("strategy bet ignored")

		// Next round completes non-looping program -> betting -> waiting.
		pushScores("1.20x", "1.30x", "1.40x", "1.50x", "2.50x")
		waitForNotice("strategy state betting -> waiting")

		cancel()
		<-done

		mu.Lock()
		defer mu.Unlock()
		if stopped {
			t.Fatal("instance stopped unexpectedly when disableBetting=true")
		}
		if bets != 0 {
			t.Fatalf("expected 0 placeBet calls, got %d", bets)
		}
		for _, n := range notices {
			if n == "strategy bet placed" {
				t.Fatalf("unexpected 'strategy bet placed' notice when disableBetting=true: %v", notices)
			}
		}
		wantSeq := []strategy.ActivityState{strategy.StateCareful, strategy.StateBetting, strategy.StateWaiting}
		if len(transitions) != len(wantSeq) {
			t.Fatalf("transitions=%v want=%v", transitions, wantSeq)
		}
		for i := range wantSeq {
			if transitions[i] != wantSeq[i] {
				t.Fatalf("transitions[%d]=%q want=%q", i, transitions[i], wantSeq[i])
			}
		}
	})

	t.Run("multiblock_loop_and_skip", func(t *testing.T) {
		prog, err := strategy.Parse("when newest below 2.00\nskip\nwhen newest below 2.00\nbet\nloop")
		if err != nil {
			t.Fatal(err)
		}
		b := &ScoresBinding{}
		b.BeginSessionRecording()

		var mu sync.Mutex
		var notices []string
		var bets int
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan struct{})
		go func() {
			defer close(done)
			runStrategyWithDeps(ctx, prog, 2.0, 5.0, b, cancel, func(msg string) {
				mu.Lock()
				notices = append(notices, msg)
				mu.Unlock()
			}, strategyRunnerDeps{
				pollInterval:   5 * time.Millisecond,
				disableBetting: true,
				verify:         func(context.Context, float64, float64) error { return nil },
				placeBet: func(context.Context) error {
					mu.Lock()
					bets++
					mu.Unlock()
					return nil
				},
			})
		}()

		pushScores := func(scores ...string) {
			raw, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": scores})
			b.Apply(string(raw))
		}
		countIgnored := func() int {
			mu.Lock()
			defer mu.Unlock()
			n := 0
			for _, msg := range notices {
				if msg == "strategy bet ignored" {
					n++
				}
			}
			return n
		}

		// Baseline round, then Round 1: skip block fires (must NOT emit "strategy bet ignored").
		pushScores("3.00x")
		pushScores("3.00x", "1.20x")
		time.Sleep(30 * time.Millisecond)
		if countIgnored() != 0 {
			t.Fatalf("skip emitted ignored notice: %v", notices)
		}
		// Round 2: bet block fires -> ignored #1, loop wraps to skip block.
		pushScores("3.00x", "1.20x", "1.30x")
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) && countIgnored() < 1 {
			time.Sleep(10 * time.Millisecond)
		}
		// Round 3: skip block fires again.
		pushScores("3.00x", "1.20x", "1.30x", "1.40x")
		time.Sleep(30 * time.Millisecond)
		// Round 4: bet block fires again -> ignored #2.
		pushScores("3.00x", "1.20x", "1.30x", "1.40x", "1.50x")
		deadline = time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) && countIgnored() < 2 {
			time.Sleep(10 * time.Millisecond)
		}

		cancel()
		<-done

		if bets != 0 {
			t.Fatalf("expected 0 placeBet calls, got %d", bets)
		}
		if got := countIgnored(); got != 2 {
			t.Fatalf("expected 2 'strategy bet ignored' notices across loop, got %d (%v)", got, notices)
		}
	})

	t.Run("drift_still_stops_when_disable_betting_true", func(t *testing.T) {
		prog, err := strategy.Load("fivelow")
		if err != nil {
			t.Fatal(err)
		}
		b := &ScoresBinding{}
		b.BeginSessionRecording()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		stopped := make(chan struct{})
		go runStrategyWithDeps(ctx, prog, 2.35, 5, b, func() {
			close(stopped)
			cancel()
		}, func(string) {}, strategyRunnerDeps{
			pollInterval:   5 * time.Millisecond,
			disableBetting: true,
			verify:         func(context.Context, float64, float64) error { return errors.New("strategy:pane_drift:bet_amount_mismatch") },
			placeBet:       func(context.Context) error { return nil },
		})

		base, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": []string{"3.00x"}})
		b.Apply(string(base))
		raw, _ := json.Marshal(map[string]any{"v": 1, "kind": "snapshot", "scores": []string{"3.00x", "1.10x"}})
		b.Apply(string(raw))

		select {
		case <-stopped:
		case <-time.After(2 * time.Second):
			t.Fatal("expected drift to stop instance even with disableBetting=true")
		}
	})
}
