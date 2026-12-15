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
	pollInterval   time.Duration
	disableBetting bool
	verify         func(context.Context, float64, float64) error
	placeBet       func(context.Context) error
	onState        func(strategy.ActivityState)
}

// RunStrategy evaluates a bundled program against the Aviator scores cache until ctx ends.
// A failed bet or pane drift cancels stop, which tears the instance down.
func RunStrategy(ctx context.Context, prog strategy.Program, multiplier, betAmount float64, disableBetting bool, scores *ScoresBinding, stop func(), notice func(string), onState func(strategy.ActivityState)) {
	RunStrategyForGame(ctx, "aviator", prog, multiplier, betAmount, disableBetting, scores, stop, notice, onState)
}

// RunStrategyForGame evaluates a bundled program for the given crash game ("aviator" or "luckyjet").
func RunStrategyForGame(ctx context.Context, gameID string, prog strategy.Program, multiplier, betAmount float64, disableBetting bool, scores *ScoresBinding, stop func(), notice func(string), onState func(strategy.ActivityState)) {
	verify := VerifyBetPane
	placeBet := PlaceBet
	if gameID == "luckyjet" {
		verify = VerifyLuckyJetBetPane
		placeBet = PlaceLuckyJetBet
	}
	runStrategyWithDeps(ctx, prog, multiplier, betAmount, scores, stop, notice, strategyRunnerDeps{
		pollInterval:   strategyPoll,
		disableBetting: disableBetting,
		verify:         verify,
		placeBet:       placeBet,
		onState:        onState,
	})
}

func runStrategyWithDeps(ctx context.Context, prog strategy.Program, multiplier, betAmount float64, scores *ScoresBinding, stop func(), notice func(string), deps strategyRunnerDeps) {
	debug := os.Getenv("SUPERVISOR_STRATEGY_DEBUG") == "1"
	pollInterval := deps.pollInterval
	if pollInterval <= 0 {
		pollInterval = strategyPoll
	}
	var cur strategy.Cursor
	var lastLen int
	var lastBetRoundLen int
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
		if err := deps.verify(ctx, multiplier, betAmount); err != nil {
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
		if lastLen <= lastBetRoundLen {
			emitState(prog.ActivityState(cur, values))
			continue
		}
		if deps.disableBetting {
			lastBetRoundLen = lastLen
			emitState(strategy.StateBetting)
			if notice != nil {
				notice("strategy bet ignored")
			} else {
				fmt.Fprintf(os.Stderr, "strategy bet ignored\n")
			}
			continue
		}
		if err := deps.placeBet(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "strategy bet err %v\n", err)
			stop()
			return
		}
		lastBetRoundLen = lastLen
		emitState(strategy.StateBetting)
		if notice != nil {
			notice("strategy bet placed")
		} else {
			fmt.Fprintf(os.Stderr, "strategy bet placed\n")
		}
	}
}

func verifyBetPaneExpr(multiplier, betAmount float64) string {
	return fmt.Sprintf(`(() => {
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
  const betInput = pane.querySelector('.spinner.big .input input');
  if (!betInput) return JSON.stringify({ok:false, step:'no_bet_amount_input'});
  const wantBet = %s;
  let bs = String(betInput.value || '').replace(/\s+/g, '');
  let gotBet = NaN;
  if (bs) {
    const lc = bs.lastIndexOf(',');
    const ld = bs.lastIndexOf('.');
    if (lc !== -1 && ld !== -1) {
      bs = lc > ld ? bs.replace(/\./g, '').replace(',', '.') : bs.replace(/,/g, '');
    } else if (lc !== -1) {
      const fc = bs.indexOf(',');
      const dec = bs.length - lc - 1;
      bs = (fc !== lc || (dec === 3 && wantBet >= 1000)) ? bs.replace(/,/g, '') : bs.replace(/,/g, '.');
    } else if (ld !== -1) {
      const fd = bs.indexOf('.');
      const dec = bs.length - ld - 1;
      if (fd !== ld || (dec === 3 && wantBet >= 1000)) {
        bs = bs.replace(/\./g, '');
      }
    }
    gotBet = parseFloat(bs);
  }
  if (!Number.isFinite(gotBet) || Math.abs(gotBet - wantBet) > 1e-6) return JSON.stringify({ok:false, step:'bet_amount_mismatch'});
  return JSON.stringify({ok:true});
})()`, jsonNumber(multiplier), jsonNumber(betAmount))
}

var retryableVerifyPaneSteps = map[string]bool{
	"no_pane":             true,
	"no_input":            true,
	"no_bet_amount_input": true,
}

func verifyPaneStepRetryable(step string) bool {
	return retryableVerifyPaneSteps[step]
}

// VerifyBetPane checks the first pane still matches session auto-cashout and bet_amount.
func VerifyBetPane(ctx context.Context, multiplier, betAmount float64) error {
	expr := verifyBetPaneExpr(multiplier, betAmount)
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ok, step, _ := evalPaneScript(deadline, expr, "supervisorAutoCashout", false, verifyPaneStepRetryable, autocashoutDebug)
	if ok {
		return nil
	}
	switch step {
	case "value_mismatch", "switch_still_off", "automatic_off", "bet_amount_mismatch":
		return fmt.Errorf("strategy:pane_drift:%s", step)
	default:
		return nil
	}
}
