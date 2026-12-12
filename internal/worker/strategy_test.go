package worker

import (
	"encoding/json"
	"testing"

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
