package worker

import (
	"strings"
	"testing"
)

func TestBetAmountStepRetryable(t *testing.T) {
	for _, step := range []string{
		"no_pane",
		"no_bet_amount_spinner",
		"bet_amount_spinner_disabled",
		"no_bet_amount_input",
	} {
		if !betAmountStepRetryable(step) {
			t.Fatalf("%q should retry", step)
		}
	}
	for _, step := range []string{
		"invalid_bet_amount",
		"bet_amount_input_disabled",
		"bet_amount_mismatch",
	} {
		if betAmountStepRetryable(step) {
			t.Fatalf("%q should not retry", step)
		}
	}
}

func TestBuildBetAmountExpr(t *testing.T) {
	expr := buildBetAmountExpr(12.5, 15000)
	for _, want := range []string{
		"const BET_AMOUNT_DOM_WAIT_MS = 15000;",
		"const BET_AMOUNT = 12.5;",
		".controls app-bet-control",
		".spinner.big",
		".input input",
		"bet_amount_mismatch",
		"parseNumericAmount",
	} {
		if !strings.Contains(expr, want) {
			t.Fatalf("expr missing %q", want)
		}
	}
}
