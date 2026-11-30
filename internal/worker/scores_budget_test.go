package worker

import (
	"testing"
	"time"
)

func TestScoresObserverBudget(t *testing.T) {
	if scoresObserverBudget != 60*time.Second {
		t.Fatalf("scoresObserverBudget = %s, want 1m", scoresObserverBudget)
	}
}
