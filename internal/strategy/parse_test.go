package strategy

import "testing"

func TestParseThreelow(t *testing.T) {
	prog, err := Load("fivelow")
	if err != nil {
		t.Fatal(err)
	}
	if len(prog.Blocks) != 2 || len(prog.Blocks[0].Conds) != 1 || len(prog.Blocks[1].Conds) != 1 {
		t.Fatalf("%+v", prog)
	}
	if prog.Blocks[0].Action != "bet" || prog.Blocks[1].Action != "skip" || !prog.Loop {
		t.Fatalf("%+v", prog)
	}
	cond := prog.Blocks[0].Conds[0]
	if cond.Kind != "last_below" || cond.K != 5 || cond.X != 2 {
		t.Fatalf("%+v", cond)
	}
	skipCond := prog.Blocks[1].Conds[0]
	if skipCond.Kind != "newest_atleast" || skipCond.X != 2 {
		t.Fatalf("%+v", skipCond)
	}
	if prog.Ready([]float64{1.1, 1.2, 1.3, 1.4}, 4) {
		t.Fatal("ready too early")
	}
	if !prog.Ready([]float64{1.1, 1.2, 1.4, 1.5, 1.6}, 5) {
		t.Fatal("expected ready")
	}
	if prog.Ready([]float64{1.1, 1.2, 1.4, 1.5, 3}, 5) {
		t.Fatal("high score should wait")
	}
}

func TestWaitRoundsThenBet(t *testing.T) {
	prog, err := Parse("wait rounds 2\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if prog.Ready(nil, 0) || prog.Ready([]float64{1.1}, 1) {
		t.Fatal("bet before wait elapsed")
	}
	if !prog.Ready([]float64{1.1, 4.2}, 2) {
		t.Fatal("wait elapsed")
	}
}

func TestThreelowNewestFirstDOM(t *testing.T) {
	prog, err := Load("fivelow")
	if err != nil {
		t.Fatal(err)
	}
	// Left/newest-first strip: five blues then a high older round.
	raw := []string{"1.05x", "1.20x", "1.10x", "1.30x", "1.40x", "9.00x"}
	if !prog.Ready(HistoryMultipliers(raw), 1) {
		t.Fatal("expected ready when five newest crashes are below 2.00")
	}
	if prog.Ready(HistoryMultipliers([]string{"2.10x", "1.05x", "1.10x", "1.20x", "1.30x"}), 1) {
		t.Fatal("newest above threshold should not fire")
	}
}

func TestNewestConditions(t *testing.T) {
	below, err := Parse("when newest below 1.50\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if below.Ready([]float64{1.5}, 1) || !below.Ready([]float64{1.49}, 1) || below.Ready(nil, 1) {
		t.Fatal("newest below")
	}
	above, err := Parse("when newest above 2\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if above.Ready([]float64{2}, 1) || !above.Ready([]float64{2.01}, 1) {
		t.Fatal("newest above")
	}
	eq, err := Parse("when newest equals 2.00\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if !eq.Ready([]float64{2.005}, 1) || eq.Ready([]float64{2.02}, 1) {
		t.Fatal("newest equals")
	}
}

func TestTwoBets(t *testing.T) {
	prog, err := Parse("when last 1 below 2\nbet\nwhen newest above 3\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if len(prog.Blocks) != 2 {
		t.Fatalf("blocks: %+v", prog.Blocks)
	}
	var cur Cursor
	cur.Rounds = 1
	if !prog.Fire(&cur, []float64{1.5}) {
		t.Fatal("first bet")
	}
	cur.Rounds = 1
	if prog.Fire(&cur, []float64{1.5}) {
		t.Fatal("second block not satisfied")
	}
	cur.Rounds = 1
	if !prog.Fire(&cur, []float64{1.5, 4}) {
		t.Fatal("second bet")
	}
	cur.Rounds = 1
	if prog.Fire(&cur, []float64{1.5, 4}) {
		t.Fatal("no further bet")
	}
}

func TestLoopWrapsToFirstBlock(t *testing.T) {
	prog, err := Parse("wait rounds 1\nwhen last 2 below 2.00\nbet\nloop")
	if err != nil {
		t.Fatal(err)
	}
	if !prog.Loop {
		t.Fatal("expected Loop=true")
	}
	var cur Cursor
	cur.Rounds = 1
	if !prog.Fire(&cur, []float64{1.1, 1.2}) {
		t.Fatal("expected first bet")
	}
	if cur.Block != 0 || cur.Rounds != 0 {
		t.Fatalf("expected cursor reset to (0,0), got %+v", cur)
	}
	cur.Rounds = 1
	if !prog.Fire(&cur, []float64{1.1, 1.2, 1.3}) {
		t.Fatal("expected second looped bet")
	}
}

func TestParseRejects(t *testing.T) {
	for _, src := range []string{
		"wait rounds 0\nbet",
		"wait rounds 101\nbet",
		"when last 21 below 2\nbet",
		"when last 3 below 0\nbet",
		"nope",
		"when last 3 below 2",
		"when newest below 0\nbet",
		"when newest sideways 2\nbet",
		"bet\nwait rounds 1",
		"loop",
		"when last 1 below 2\nloop\nbet",
		"when last 1 below 2\nbet\nloop\nbet",
		"when last 1 below 2\nbet\nloop\nloop",
	} {
		if _, err := Parse(src); err == nil {
			t.Fatalf("accepted %q", src)
		}
	}
	if _, err := Load("nope"); err == nil {
		t.Fatal("unknown accepted")
	}
	if _, err := Load("Bad"); err == nil {
		t.Fatal("uppercase accepted")
	}
}

func TestActivityStateFivelow(t *testing.T) {
	prog, err := Load("fivelow")
	if err != nil {
		t.Fatal(err)
	}
	if got := prog.ActivityState(Cursor{}, nil); got != StateWaiting {
		t.Fatalf("initial fivelow: got %q want %q", got, StateWaiting)
	}
	if got := prog.ActivityState(Cursor{Rounds: 1}, []float64{2.50}); got != StateWaiting {
		t.Fatalf("high round: got %q want %q", got, StateWaiting)
	}
	// Careful activates on the 1st qualifying low round through 4th.
	for _, scores := range [][]float64{
		{1.50},
		{2.50, 1.50},
		{1.50, 1.60},
		{1.50, 1.60, 1.70},
		{1.50, 1.60, 1.70, 1.80},
	} {
		if got := prog.ActivityState(Cursor{Rounds: len(scores)}, scores); got != StateCareful {
			t.Fatalf("scores %v: got %q want %q", scores, got, StateCareful)
		}
	}
	// Broken streak returns to waiting.
	if got := prog.ActivityState(Cursor{Rounds: 4}, []float64{1.1, 1.2, 1.3, 2.00}); got != StateWaiting {
		t.Fatalf("broken streak: got %q want %q", got, StateWaiting)
	}
}

func TestActivityStateMultiConditionAndWait(t *testing.T) {
	// Multi-condition last_below: larger K broken on newest keeps state waiting.
	multi, err := Parse("when last 2 below 3.00\nwhen last 4 below 2.00\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if got := multi.ActivityState(Cursor{Rounds: 1}, []float64{2.50}); got != StateWaiting {
		t.Fatalf("broken larger k: got %q want %q", got, StateWaiting)
	}
	if got := multi.ActivityState(Cursor{Rounds: 1}, []float64{1.50}); got != StateCareful {
		t.Fatalf("both qualifying: got %q want %q", got, StateCareful)
	}

	// Multi-condition last_below: only a smaller K is broken -> still careful if larger K qualifies.
	multiSmallBroken, err := Parse("when last 4 below 3.00\nwhen last 2 below 2.00\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if got := multiSmallBroken.ActivityState(Cursor{Rounds: 1}, []float64{2.50}); got != StateCareful {
		t.Fatalf("only smaller k broken: got %q want %q", got, StateCareful)
	}

	// Single-round last 1 below X stays waiting while scanning (transitions directly to betting on match).
	lastOne, err := Parse("wait rounds 2\nwhen last 1 below 2.00\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if got := lastOne.ActivityState(Cursor{Rounds: 0}, nil); got != StateWaiting {
		t.Fatalf("last 1 wait remaining 2: got %q want %q", got, StateWaiting)
	}
	if got := lastOne.ActivityState(Cursor{Rounds: 1}, []float64{3.0}); got != StateWaiting {
		t.Fatalf("last 1 wait remaining 1: got %q want %q", got, StateWaiting)
	}

	// Wait + streak: careful only when remainingWait <= k-1.
	waitStreak, err := Parse("wait rounds 5\nwhen last 3 below 2.00\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if got := waitStreak.ActivityState(Cursor{Rounds: 2}, []float64{1.1, 1.2}); got != StateWaiting {
		t.Fatalf("wait remaining 3 > k-1 (2): got %q want %q", got, StateWaiting)
	}
	if got := waitStreak.ActivityState(Cursor{Rounds: 3}, []float64{1.1}); got != StateCareful {
		t.Fatalf("wait remaining 2 <= k-1 (2) with 1st low: got %q want %q", got, StateCareful)
	}

	// Wait-only blocks.
	waitOnly, err := Parse("wait rounds 3\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if got := waitOnly.ActivityState(Cursor{Rounds: 0}, nil); got != StateWaiting {
		t.Fatalf("wait-only 0 rounds: got %q want %q", got, StateWaiting)
	}
	if got := waitOnly.ActivityState(Cursor{Rounds: 1}, []float64{3.0}); got != StateCareful {
		t.Fatalf("wait-only 1 round: got %q want %q", got, StateCareful)
	}
	waitOne, err := Parse("wait rounds 1\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if got := waitOne.ActivityState(Cursor{Rounds: 0}, nil); got != StateCareful {
		t.Fatalf("wait-1 initial: got %q want %q", got, StateCareful)
	}

	// Single-round conditions stay waiting while scanning; bare bet is careful.
	single, err := Parse("wait rounds 2\nwhen newest below 2.00\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if got := single.ActivityState(Cursor{Rounds: 0}, nil); got != StateWaiting {
		t.Fatalf("single-round wait 2 remaining: got %q want %q", got, StateWaiting)
	}
	if got := single.ActivityState(Cursor{Rounds: 1}, []float64{3.0}); got != StateWaiting {
		t.Fatalf("single-round wait 1 remaining: got %q want %q", got, StateWaiting)
	}
	bare, err := Parse("bet")
	if err != nil {
		t.Fatal(err)
	}
	if got := bare.ActivityState(Cursor{}, nil); got != StateCareful {
		t.Fatalf("bare bet: got %q want %q", got, StateCareful)
	}

	// Completed non-looping strategy returns waiting.
	if got := bare.ActivityState(Cursor{Block: 1}, []float64{1.5}); got != StateWaiting {
		t.Fatalf("completed program: got %q want %q", got, StateWaiting)
	}
}

func TestFivelowWaitsForNonBlueBeforeRelooping(t *testing.T) {
	prog, err := Load("fivelow")
	if err != nil {
		t.Fatal(err)
	}
	var cur Cursor
	// 5 consecutive blues trigger bet.
	action, fired := prog.FireAction(&cur, []float64{1.10, 1.20, 1.30, 1.40, 1.50})
	if !fired || action != "bet" || cur.Block != 1 {
		t.Fatalf("expected bet and move to skip block, got action=%q fired=%v cur=%+v", action, fired, cur)
	}
	// Subsequent blues stay in skip block (waiting) and must not re-bet.
	for _, s := range [][]float64{
		{1.10, 1.20, 1.30, 1.40, 1.50, 1.60},
		{1.10, 1.20, 1.30, 1.40, 1.50, 1.60, 1.99},
	} {
		action, fired = prog.FireAction(&cur, s)
		if fired {
			t.Fatalf("expected no fire on blue %v, got action=%q", s, action)
		}
		if got := prog.ActivityState(cur, s); got != StateWaiting {
			t.Fatalf("expected waiting in skip block, got %q", got)
		}
	}
	// Exact 2.00x (non-blue) satisfies atleast 2.00 and skips back to block 0 without betting.
	action, fired = prog.FireAction(&cur, []float64{1.10, 1.20, 1.30, 1.40, 1.50, 1.60, 1.99, 2.00})
	if !fired || action != "skip" || cur.Block != 0 {
		t.Fatalf("expected skip and wrap to block 0, got action=%q fired=%v cur=%+v", action, fired, cur)
	}
	// 4 blues after 2.00x must not bet; 5th blue bets again.
	fourBlues := []float64{2.00, 1.10, 1.20, 1.30, 1.40}
	if _, fired := prog.FireAction(&cur, fourBlues); fired {
		t.Fatal("expected no bet after only 4 blues following 2.00x")
	}
	fiveBlues := []float64{2.00, 1.10, 1.20, 1.30, 1.40, 1.50}
	action, fired = prog.FireAction(&cur, fiveBlues)
	if !fired || action != "bet" || cur.Block != 1 {
		t.Fatalf("expected second bet after 5 new blues, got action=%q fired=%v cur=%+v", action, fired, cur)
	}
}

func TestParseSkipValidation(t *testing.T) {
	if _, err := Parse("when newest atleast 2.00\nskip"); err == nil {
		t.Fatal("expected skip-only strategy without bet to fail")
	}
	p, err := Parse("when newest atleast 2.00\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if p.Ready([]float64{1.99}, 1) {
		t.Fatal("1.99 should not satisfy atleast 2.00")
	}
	if !p.Ready([]float64{2.00}, 1) {
		t.Fatal("2.00 should satisfy atleast 2.00")
	}
}

func TestLastAndNewestAtmostOperators(t *testing.T) {
	p, err := Parse("when last 2 above 2.00\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if p.Ready([]float64{2.00, 2.50}, 2) || !p.Ready([]float64{2.01, 2.50}, 2) {
		t.Fatal("last above failed")
	}
	atmost, err := Parse("when newest atmost 4.00\nbet")
	if err != nil {
		t.Fatal(err)
	}
	if !atmost.Ready([]float64{4.00}, 1) || atmost.Ready([]float64{4.01}, 1) {
		t.Fatal("newest atmost failed")
	}
	if _, err := Parse("when last 2 sideways 2.00\nbet"); err == nil {
		t.Fatal("expected unknown last operator to fail")
	}
}

func TestTwopurpleLifecycle(t *testing.T) {
	prog, err := Load("twopurple")
	if err != nil {
		t.Fatal(err)
	}
	if len(prog.Blocks) != 2 || prog.Blocks[0].Action != "bet" || prog.Blocks[1].Action != "skip" || !prog.Loop {
		t.Fatalf("unexpected twopurple program: %+v", prog)
	}
	var cur Cursor
	var scores []float64
	step := func(v float64) (string, bool, ActivityState) {
		scores = append(scores, v)
		cur.Rounds++
		action, fired := prog.FireAction(&cur, scores)
		return action, fired, prog.ActivityState(cur, scores)
	}

	// Initial state is waiting.
	if got := prog.ActivityState(cur, scores); got != StateWaiting {
		t.Fatalf("initial state: got %q want %q", got, StateWaiting)
	}

	// Out-of-range rounds (< 2.00 and > 4.00) keep state waiting and do not fire.
	for _, v := range []float64{1.99, 4.01} {
		if _, fired, st := step(v); fired || st != StateWaiting {
			t.Fatalf("out-of-range %.2f: fired=%v state=%q", v, fired, st)
		}
	}

	// Single qualifying round enters careful, broken by > 4.00 returns to waiting.
	if _, fired, st := step(2.00); fired || st != StateCareful {
		t.Fatalf("first qualifying 2.00: fired=%v state=%q", fired, st)
	}
	if _, fired, st := step(4.01); fired || st != StateWaiting {
		t.Fatalf("broken by 4.01: fired=%v state=%q", fired, st)
	}

	// Two consecutive rounds in [2.00, 4.00] (exact boundaries) fire bet and move to 5-round cooldown.
	if _, fired, st := step(2.00); fired || st != StateCareful {
		t.Fatalf("streak start 2.00: fired=%v state=%q", fired, st)
	}
	action, fired, _ := step(4.00)
	if !fired || action != "bet" || cur.Block != 1 || cur.Rounds != 0 {
		t.Fatalf("expected bet on [2.00, 4.00], got action=%q fired=%v cur=%+v", action, fired, cur)
	}

	// First 4 cooldown rounds do not fire even if all are in [2.00, 4.00].
	for i := 1; i <= 4; i++ {
		if _, fired, st := step(3.00); fired || st != StateWaiting {
			t.Fatalf("cooldown round %d: fired=%v state=%q", i, fired, st)
		}
	}

	// 5th cooldown round fires skip, wraps to block 0, and stays waiting (must not treat round 5 as streak start).
	action, fired, st := step(3.00)
	if !fired || action != "skip" || cur.Block != 0 || cur.Rounds != 0 || st != StateWaiting {
		t.Fatalf("cooldown round 5: action=%q fired=%v cur=%+v state=%q", action, fired, cur, st)
	}

	// 1st round after cooldown (2.50) must NOT combine with cooldown round 5 (3.00) to bet immediately.
	if _, fired, st := step(2.50); fired || st != StateCareful {
		t.Fatalf("post-cooldown round 1: fired=%v state=%q", fired, st)
	}

	// 2nd consecutive qualifying round after cooldown fires bet again.
	action, fired, _ = step(3.50)
	if !fired || action != "bet" || cur.Block != 1 {
		t.Fatalf("post-cooldown round 2: action=%q fired=%v cur=%+v", action, fired, cur)
	}
}

func TestOnepurpleLifecycle(t *testing.T) {
	prog, err := Load("onepurple")
	if err != nil {
		t.Fatal(err)
	}
	if len(prog.Blocks) != 2 || prog.Blocks[0].Action != "bet" || prog.Blocks[1].Action != "skip" || !prog.Loop {
		t.Fatalf("unexpected onepurple program: %+v", prog)
	}
	var cur Cursor
	var scores []float64
	step := func(v float64) (string, bool, ActivityState) {
		scores = append(scores, v)
		cur.Rounds++
		action, fired := prog.FireAction(&cur, scores)
		return action, fired, prog.ActivityState(cur, scores)
	}

	// Initial state is waiting.
	if got := prog.ActivityState(cur, scores); got != StateWaiting {
		t.Fatalf("initial state: got %q want %q", got, StateWaiting)
	}

	// Out-of-range rounds (< 2.00 and > 3.00) stay waiting and do not fire.
	for _, v := range []float64{1.99, 3.01} {
		if _, fired, st := step(v); fired || st != StateWaiting {
			t.Fatalf("out-of-range %.2f: fired=%v state=%q", v, fired, st)
		}
	}

	// A single round in [2.00, 3.00] fires bet and enters 10-round cooldown.
	action, fired, _ := step(2.00)
	if !fired || action != "bet" || cur.Block != 1 || cur.Rounds != 0 {
		t.Fatalf("expected bet on 2.00, got action=%q fired=%v cur=%+v", action, fired, cur)
	}

	// First 9 cooldown rounds stay waiting and do not fire even if in [2.00, 3.00].
	for i := 1; i <= 9; i++ {
		if _, fired, st := step(2.50); fired || st != StateWaiting {
			t.Fatalf("cooldown round %d: fired=%v state=%q", i, fired, st)
		}
	}

	// 10th cooldown round fires skip, loops back to block 0, and stays waiting.
	action, fired, st := step(2.50)
	if !fired || action != "skip" || cur.Block != 0 || cur.Rounds != 0 || st != StateWaiting {
		t.Fatalf("cooldown round 10: action=%q fired=%v cur=%+v state=%q", action, fired, cur, st)
	}

	// Next qualifying round (exact upper bound 3.00) fires bet again.
	action, fired, _ = step(3.00)
	if !fired || action != "bet" || cur.Block != 1 {
		t.Fatalf("post-cooldown bet on 3.00: action=%q fired=%v cur=%+v", action, fired, cur)
	}
}
