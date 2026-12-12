package strategy

import "testing"

func TestParseThreelow(t *testing.T) {
	prog, err := Load("fivelow")
	if err != nil {
		t.Fatal(err)
	}
	if len(prog.Blocks) != 1 || len(prog.Blocks[0].Conds) != 1 {
		t.Fatalf("%+v", prog)
	}
	cond := prog.Blocks[0].Conds[0]
	if cond.Kind != "last_below" || cond.K != 5 || cond.X != 2 {
		t.Fatalf("%+v", cond)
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
