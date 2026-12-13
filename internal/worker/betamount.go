package worker

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"time"
)

//go:embed scripts/setting-bet-amount.js
var settingBetAmountJS string

var betAmountLog func(string)

// BindBetAmountDebug routes bet-amount diagnostics to log when set.
func BindBetAmountDebug(log func(string)) {
	betAmountLog = log
}

var retryableBetAmountSteps = map[string]bool{
	"no_pane":                     true,
	"no_bet_amount_spinner":       true,
	"bet_amount_spinner_disabled": true,
	"no_bet_amount_input":         true,
}

func betAmountStepRetryable(step string) bool {
	return retryableBetAmountSteps[step]
}

// SetBetAmount runs setting-bet-amount.js through the shared Spribe OOPIF probe.
// The caller should pass a context bounded by the post-ready configuration deadline.
func SetBetAmount(ctx context.Context, amount float64) error {
	deadline := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		deadline, cancel = context.WithTimeout(ctx, autocashoutBudget)
		defer cancel()
	}
	betAmountDebug("begin bet_amount=%s", jsonNumber(amount))
	last := "no_pane"
	var poll int
	for {
		poll++
		if deadline.Err() != nil {
			return fmt.Errorf("betamount_timeout")
		}
		domWait := domWaitMS(deadline)
		expr := buildBetAmountExpr(amount, domWait)
		betAmountDebug("poll %d dom_wait_ms=%d", poll, domWait)
		ok, step, sawGame := evalPaneScript(
			deadline,
			expr,
			"supervisorBetAmount",
			poll == 1,
			betAmountStepRetryable,
			betAmountDebug,
		)
		if ok {
			betAmountDebug("done ok")
			return nil
		}
		if step != "" {
			betAmountDebug("poll %d saw_game=%v step=%s", poll, sawGame, step)
			last = step
		}
		if sawGame && step != "" && !betAmountStepRetryable(step) {
			return fmt.Errorf("betamount:%s", step)
		}
		select {
		case <-deadline.Done():
			betAmountDebug("timeout last=%s polls=%d saw_game=%v", last, poll, sawGame)
			if last == "no_pane" || last == "" {
				return fmt.Errorf("betamount_timeout")
			}
			return fmt.Errorf("betamount:%s", last)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func buildBetAmountExpr(amount float64, domWaitMS int) string {
	return fmt.Sprintf(
		"const BET_AMOUNT_DOM_WAIT_MS = %d;\nconst BET_AMOUNT = %s;\n%s",
		domWaitMS,
		jsonNumber(amount),
		settingBetAmountJS,
	)
}

func betAmountDebug(format string, args ...any) {
	if betAmountLog == nil && os.Getenv("SUPERVISOR_BETAMOUNT_DEBUG") != "1" {
		return
	}
	line := fmt.Sprintf(format, args...)
	if betAmountLog != nil {
		betAmountLog(line)
		return
	}
	fmt.Fprintf(os.Stderr, "betamount: %s\n", line)
}
