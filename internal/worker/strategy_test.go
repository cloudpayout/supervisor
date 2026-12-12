package worker

import (
	"encoding/json"
	"testing"

	"github.com/cloudpayout/supervisor/internal/strategy"
)

func TestStrategyUsesAccumulatedSessionOrder(t *testing.T) {
	prog, err := strategy.Load("threelow")
	if err != nil {
		t.Fatal(err)
	}
	b := &ScoresBinding{}
	// Visible strip capped at 2 pills; session accumulates all 4 oldest->newest.
	b.mergeVisibleIntoSession([]string{"3.00x", "1.10x"})
	b.mergeVisibleIntoSession([]string{"1.10x", "1.20x"})
	b.mergeVisibleIntoSession([]string{"1.20x", "1.30x"})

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
	if len(msg.Scores) != 4 {
		t.Fatalf("expected 4 accumulated scores, got %v", msg.Scores)
	}
	values := strategy.ParseMultipliers(msg.Scores)
	var cur strategy.Cursor
	cur.Rounds = 3
	if !prog.Fire(&cur, values) {
		t.Fatalf("expected threelow to fire on trailing 3 of %v", values)
	}

	// Trailing high score must prevent firing even if earlier 3 were low.
	b2 := &ScoresBinding{}
	b2.mergeVisibleIntoSession([]string{"1.10x", "1.20x"})
	b2.mergeVisibleIntoSession([]string{"1.20x", "1.30x"})
	b2.mergeVisibleIntoSession([]string{"1.30x", "3.00x"})
	raw2, err := b2.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	msg.Scores = nil
	if err := json.Unmarshal(raw2, &msg); err != nil {
		t.Fatal(err)
	}
	cur2 := strategy.Cursor{Rounds: 3}
	if prog.Fire(&cur2, strategy.ParseMultipliers(msg.Scores)) {
		t.Fatalf("expected threelow not to fire when newest is 3.00 in %v", msg.Scores)
	}
}
