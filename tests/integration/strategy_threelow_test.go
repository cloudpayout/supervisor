package integration

import (
	"fmt"
	"testing"
	"time"
)

func TestOnewinAviatorStrategyWaitThenBet(t *testing.T) {
	requireChrome(t)
	for _, demo := range []bool{false, true} {
		demo := demo
		name := "real"
		if demo {
			name = "demo"
		}
		t.Run(name, func(t *testing.T) {
			runWaitThenBet(t, demo)
		})
	}
}

func runWaitThenBet(t *testing.T, demo bool) {
	t.Helper()
	bin := supervisorBin(t)
	secret := "strategy-secret"
	page := newStandIn(t, "session-id", secret)
	// Pre-load history already has 5 low scores; strategy must ignore them and not bet.
	page.setHistory([]string{"1.10x", "1.20x", "1.30x", "1.40x", "1.50x"})
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
	demoField := ""
	if demo {
		demoField = `"demo":true,`
	}
	file := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator","disable_betting":false,`+demoField+`"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")
	time.Sleep(2 * time.Second)
	if countStandInEvents(page, "bet-placed") != 0 {
		t.Fatal("bet placed on pre-load history")
	}
	// Fewer than 5 live low rounds must not blend with pre-load history (FR-005).
	advanceStandInRounds(t, page, 4)
	time.Sleep(2 * time.Second)
	if countStandInEvents(page, "bet-placed") != 0 {
		t.Fatal("bet placed after fewer than 5 live low rounds")
	}
	// 5th live low round satisfies fivelow.
	advanceStandInRounds(t, page, 1)
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		if countStandInEvents(page, "bet-placed") > 0 {
			assertStatusRunning(t, bin, env, id)
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("bet not placed\nlog:\n%s", debugLog(t, regPath, id))
}

func TestOnewinAviatorStrategyAccumulatedRollingStrip(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "strategy-accum"
	page := newStandIn(t, "session-id", secret)
	// Visible strip holds only 2 pills, so the 5th low score rolls earlier pills off-screen.
	page.setVisibleCap(2)
	page.setHistory([]string{"3.00x", "1.10x", "1.20x"})
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
	file := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")
	time.Sleep(2 * time.Second)
	if countStandInEvents(page, "bet-placed") != 0 {
		t.Fatal("bet before three low scores")
	}
	// Advance 5 distinct low rounds one at a time so each visibleCap=2 rolling window renders
	// and is observed before the next round arrives (FR-003).
	for i := 0; i < 5; i++ {
		page.appendHistory(fmt.Sprintf("1.%02dx", i+1))
		time.Sleep(600 * time.Millisecond)
	}
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		if countStandInEvents(page, "bet-placed") > 0 {
			assertStatusRunning(t, bin, env, id)
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("bet not placed with rolling strip\nlog:\n%s", debugLog(t, regPath, id))
}
