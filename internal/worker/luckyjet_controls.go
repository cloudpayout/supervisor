package worker

import (
	"context"
	_ "embed"
	"fmt"
	"time"
)

//go:embed scripts/luckyjet-autocashout.js
var luckyJetAutoCashoutJS string

//go:embed scripts/luckyjet-bet-amount.js
var luckyJetBetAmountJS string

//go:embed scripts/luckyjet-place-bet.js
var luckyJetPlaceBetJS string

var retryableLuckyJetAutoCashoutSteps = map[string]bool{
	"no_pane":           true,
	"no_cashout_switch": true,
	"no_input":          true,
	"input_disabled":    true,
}

var retryableLuckyJetBetAmountSteps = map[string]bool{
	"no_pane":                 true,
	"no_bet_amount_input":     true,
	"bet_amount_input_disabled": true,
}

// SetLuckyJetAutoCashout configures the first Lucky Jet bet panel's autoCashOut
// checkbox and multiplier input inside 1play.gamedev-tech.cc.
func SetLuckyJetAutoCashout(ctx context.Context, multiplier float64) error {
	deadline := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		deadline, cancel = context.WithTimeout(ctx, autocashoutBudget)
		defer cancel()
	}
	autocashoutDebug("luckyjet begin multiplier=%s", jsonNumber(multiplier))
	last := "no_pane"
	var poll int
	for {
		poll++
		if deadline.Err() != nil {
			return fmt.Errorf("autocashout_timeout")
		}
		domWait := domWaitMS(deadline)
		expr := fmt.Sprintf(
			"const AUTO_CASHOUT_DOM_WAIT_MS = %d;\nconst AUTO_CASHOUT_MULTIPLIER = %s;\n%s",
			domWait,
			jsonNumber(multiplier),
			luckyJetAutoCashoutJS,
		)
		autocashoutDebug("luckyjet poll %d dom_wait_ms=%d", poll, domWait)
		ok, step, sawGame := evalLuckyJetPaneScript(
			deadline,
			expr,
			"supervisorAutoCashout",
			poll == 1,
			func(s string) bool { return retryableLuckyJetAutoCashoutSteps[s] },
			autocashoutDebug,
		)
		if ok {
			autocashoutDebug("luckyjet done ok")
			return nil
		}
		if step != "" {
			autocashoutDebug("luckyjet poll %d saw_game=%v step=%s", poll, sawGame, step)
			last = step
		}
		if sawGame && step != "" && !retryableLuckyJetAutoCashoutSteps[step] {
			return fmt.Errorf("autocashout:%s", step)
		}
		select {
		case <-deadline.Done():
			autocashoutDebug("luckyjet timeout last=%s polls=%d saw_game=%v", last, poll, sawGame)
			if last == "no_pane" || last == "" {
				return fmt.Errorf("autocashout_timeout")
			}
			return fmt.Errorf("autocashout:%s", last)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// SetLuckyJetBetAmount configures the first Lucky Jet bet panel's stake input
// inside 1play.gamedev-tech.cc and verifies numeric equivalence.
func SetLuckyJetBetAmount(ctx context.Context, amount float64) error {
	deadline := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		deadline, cancel = context.WithTimeout(ctx, autocashoutBudget)
		defer cancel()
	}
	betAmountDebug("luckyjet begin bet_amount=%s", jsonNumber(amount))
	last := "no_pane"
	var poll int
	for {
		poll++
		if deadline.Err() != nil {
			return fmt.Errorf("betamount_timeout")
		}
		domWait := domWaitMS(deadline)
		expr := fmt.Sprintf(
			"const BET_AMOUNT_DOM_WAIT_MS = %d;\nconst BET_AMOUNT = %s;\n%s",
			domWait,
			jsonNumber(amount),
			luckyJetBetAmountJS,
		)
		betAmountDebug("luckyjet poll %d dom_wait_ms=%d", poll, domWait)
		ok, step, sawGame := evalLuckyJetPaneScript(
			deadline,
			expr,
			"supervisorBetAmount",
			poll == 1,
			func(s string) bool { return retryableLuckyJetBetAmountSteps[s] },
			betAmountDebug,
		)
		if ok {
			betAmountDebug("luckyjet done ok")
			return nil
		}
		if step != "" {
			betAmountDebug("luckyjet poll %d saw_game=%v step=%s", poll, sawGame, step)
			last = step
		}
		if sawGame && step != "" && !retryableLuckyJetBetAmountSteps[step] {
			return fmt.Errorf("betamount:%s", step)
		}
		select {
		case <-deadline.Done():
			betAmountDebug("luckyjet timeout last=%s polls=%d saw_game=%v", last, poll, sawGame)
			if last == "no_pane" || last == "" {
				return fmt.Errorf("betamount_timeout")
			}
			return fmt.Errorf("betamount:%s", last)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func verifyLuckyJetBetPaneExpr(multiplier, betAmount float64) string {
	return fmt.Sprintf(`(() => {
  const control = document.querySelector('div[data-slot-id="0"]');
  if (!control) return JSON.stringify({ok:false, step:'no_pane'});
  const sw = control.querySelector('label[data-bet-toggle="autoCashOut"] input');
  if (!sw) return JSON.stringify({ok:false, step:'no_cashout_switch'});
  if (!sw.checked) return JSON.stringify({ok:false, step:'switch_still_off'});
  const input = control.querySelector('div[data-bet-auto-cash-out] input');
  if (!input) return JSON.stringify({ok:false, step:'no_input'});
  const got = parseFloat(String(input.value || '').trim().replace(',', '.'));
  if (!Number.isFinite(got) || Math.abs(got - %s) > 0.011) return JSON.stringify({ok:false, step:'value_mismatch'});
  const betInput = control.querySelector('div[data-bet-amount-controller] div[data-bet-amount] input');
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

var retryableLuckyJetVerifySteps = map[string]bool{
	"no_pane":             true,
	"no_cashout_switch":   true,
	"no_input":            true,
	"no_bet_amount_input": true,
}

// VerifyLuckyJetBetPane checks the first Lucky Jet bet panel still matches session auto_cashout and bet_amount.
func VerifyLuckyJetBetPane(ctx context.Context, multiplier, betAmount float64) error {
	expr := verifyLuckyJetBetPaneExpr(multiplier, betAmount)
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ok, step, _ := evalLuckyJetPaneScript(
		deadline,
		expr,
		"supervisorAutoCashout",
		false,
		func(s string) bool { return retryableLuckyJetVerifySteps[s] },
		autocashoutDebug,
	)
	if ok {
		return nil
	}
	switch step {
	case "value_mismatch", "switch_still_off", "bet_amount_mismatch":
		return fmt.Errorf("strategy:pane_drift:%s", step)
	default:
		return nil
	}
}

var retryableLuckyJetPlaceBetSteps = map[string]bool{
	"no_pane":       true,
	"no_bet_button": true,
}

// PlaceLuckyJetBet clicks button[data-bet-button] inside div[data-slot-id="0"].
func PlaceLuckyJetBet(ctx context.Context) error {
	deadline, cancel := context.WithTimeout(ctx, placeBetBudget)
	defer cancel()
	for {
		if deadline.Err() != nil {
			return fmt.Errorf("strategy:bet_failed")
		}
		ok, step, _ := evalLuckyJetPaneScript(
			deadline,
			luckyJetPlaceBetJS,
			"supervisorAutoCashout",
			false,
			func(s string) bool { return retryableLuckyJetPlaceBetSteps[s] },
			autocashoutDebug,
		)
		if ok {
			return nil
		}
		if step == "click_failed" {
			return fmt.Errorf("strategy:bet_failed")
		}
		select {
		case <-deadline.Done():
			return fmt.Errorf("strategy:bet_failed")
		case <-time.After(250 * time.Millisecond):
		}
	}
}
