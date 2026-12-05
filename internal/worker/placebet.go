package worker

import (
	"context"
	_ "embed"
	"fmt"
	"time"
)

//go:embed scripts/place-bet.js
var placeBetJS string

const placeBetBudget = 8 * time.Second

// PlaceBet clicks the first-pane bet control. bet_disabled is terminal; missing controls retry until 8s.
func PlaceBet(ctx context.Context) error {
	deadline, cancel := context.WithTimeout(ctx, placeBetBudget)
	defer cancel()
	var last string
	for {
		if deadline.Err() != nil {
			return fmt.Errorf("strategy:bet_failed")
		}
		ok, step, _ := evalAutoCashout(deadline, placeBetJS, false)
		if ok {
			return nil
		}
		if step == "bet_disabled" || step == "click_failed" {
			return fmt.Errorf("strategy:bet_failed")
		}
		if step != "" {
			last = step
		}
		select {
		case <-deadline.Done():
			if last == "" {
				return fmt.Errorf("strategy:bet_failed")
			}
			return fmt.Errorf("strategy:bet_failed")
		case <-time.After(250 * time.Millisecond):
		}
	}
}
