package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/cloudpayout/supervisor/internal/strategy"
)

const strategyPoll = 400 * time.Millisecond

// RunStrategy evaluates a bundled program against the scores cache until ctx ends.
// A failed bet or pane drift cancels stop, which tears the instance down.
func RunStrategy(ctx context.Context, prog strategy.Program, multiplier float64, scores *ScoresBinding, stop func(), notice func(string)) {
	debug := os.Getenv("SUPERVISOR_STRATEGY_DEBUG") == "1"
	var cur strategy.Cursor
	var lastLen int
	ticker := time.NewTicker(strategyPoll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		scores.Refresh(ctx)
		raw, err := scores.SnapshotJSON()
		if err != nil {
			continue
		}
		var msg struct {
			Scores []string `json:"scores"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil {
			continue
		}
		if len(msg.Scores) <= lastLen {
			continue
		}
		prevLen := lastLen
		lastLen = len(msg.Scores)
		if debug {
			fmt.Fprintf(os.Stderr, "strategy scores=%v\n", msg.Scores)
		}
		if err := VerifyAutoCashout(ctx, multiplier); err != nil {
			fmt.Fprintf(os.Stderr, "strategy drift %v\n", err)
			stop()
			return
		}
		if cur.Block >= len(prog.Blocks) {
			continue
		}
		if prevLen == 0 {
			cur.Rounds++
		} else {
			cur.Rounds += len(msg.Scores) - prevLen
		}
		values := strategy.ParseMultipliers(msg.Scores)
		if !prog.Fire(&cur, values) {
			continue
		}
		if err := PlaceBet(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "strategy bet err %v\n", err)
			stop()
			return
		}
		if notice != nil {
			notice("strategy bet placed")
		} else {
			fmt.Fprintf(os.Stderr, "strategy bet placed\n")
		}
	}
}

// VerifyAutoCashout checks the first pane still matches the session multiplier.
func VerifyAutoCashout(ctx context.Context, multiplier float64) error {
	expr := fmt.Sprintf(`(() => {
  const pane = document.querySelector('.controls app-bet-control');
  if (!pane) return JSON.stringify({ok:false, step:'no_pane'});
  const row = pane.querySelector('.second-row');
  if (!row || row.classList.contains('d-none')) return JSON.stringify({ok:false, step:'automatic_off'});
  const sw = pane.querySelector('.cash-out-switcher app-ui-switcher div');
  if (!sw || sw.classList.contains('off')) return JSON.stringify({ok:false, step:'switch_still_off'});
  const input = pane.querySelector('.cashout-spinner app-spinner .input input');
  if (!input) return JSON.stringify({ok:false, step:'no_input'});
  const got = parseFloat(input.value);
  if (!Number.isFinite(got) || Math.abs(got - %s) > 0.011) return JSON.stringify({ok:false, step:'value_mismatch'});
  return JSON.stringify({ok:true});
})()`, jsonNumber(multiplier))
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ok, step, _ := evalAutoCashout(deadline, expr, false)
	if ok {
		return nil
	}
	switch step {
	case "value_mismatch", "switch_still_off", "automatic_off":
		return fmt.Errorf("strategy:pane_drift:%s", step)
	default:
		return nil
	}
}
