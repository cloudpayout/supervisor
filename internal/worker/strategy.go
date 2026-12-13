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

type strategyRunnerDeps struct {
	pollInterval time.Duration
	verify       func(context.Context, float64) error
	placeBet     func(context.Context) error
	onState      func(strategy.ActivityState)
}

// RunStrategy evaluates a bundled program against the scores cache until ctx ends.
// A failed bet or pane drift cancels stop, which tears the instance down.
func RunStrategy(ctx context.Context, prog strategy.Program, multiplier float64, scores *ScoresBinding, stop func(), notice func(string), onState func(strategy.ActivityState)) {
	runStrategyWithDeps(ctx, prog, multiplier, scores, stop, notice, strategyRunnerDeps{
		pollInterval: strategyPoll,
		verify:       VerifyAutoCashout,
		placeBet:     PlaceBet,
		onState:      onState,
	})
}

func runStrategyWithDeps(ctx context.Context, prog strategy.Program, multiplier float64, scores *ScoresBinding, stop func(), notice func(string), deps strategyRunnerDeps) {
	debug := os.Getenv("SUPERVISOR_STRATEGY_DEBUG") == "1"
	pollInterval := deps.pollInterval
	if pollInterval <= 0 {
		pollInterval = strategyPoll
	}
	var cur strategy.Cursor
	var lastLen int
	lastState := prog.ActivityState(cur, nil)
	emitState := func(next strategy.ActivityState) {
		if next == lastState {
			return
		}
		prev := lastState
		lastState = next
		if deps.onState != nil {
			deps.onState(next)
		}
		if notice != nil {
			notice(fmt.Sprintf("strategy state %s -> %s", prev, next))
		} else {
			fmt.Fprintf(os.Stderr, "strategy state %s -> %s\n", prev, next)
		}
	}
	ticker := time.NewTicker(pollInterval)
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
		if err := deps.verify(ctx, multiplier); err != nil {
			fmt.Fprintf(os.Stderr, "strategy drift %v\n", err)
			stop()
			return
		}
		if cur.Block >= len(prog.Blocks) {
			emitState(strategy.StateWaiting)
			continue
		}
		cur.Rounds += len(msg.Scores) - prevLen
		values := strategy.ParseMultipliers(msg.Scores)
		action, fired := prog.FireAction(&cur, values)
		if !fired {
			emitState(prog.ActivityState(cur, values))
			continue
		}
		if action == "skip" {
			emitState(prog.ActivityState(cur, values))
			continue
		}
		if err := deps.placeBet(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "strategy bet err %v\n", err)
			stop()
			return
		}
		emitState(strategy.StateBetting)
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
  const got = parseFloat(String(input.value || '').trim().replace(',', '.'));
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
