package integration

import (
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
	page.setHistory([]string{"1.10x", "1.20x", "1.30x", "1.40x"})
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
	demoField := ""
	if demo {
		demoField = `"demo":true,`
	}
	file := writeSession(t, `{
		"casino":"onewin",`+demoField+`"data":{"auto_cashout":2.35,"strategy":"fivelow"},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")
	time.Sleep(2 * time.Second)
	if countStandInEvents(page, "bet-placed") != 0 {
		t.Fatal("bet before third low score")
	}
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
		"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"fivelow"},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")
	time.Sleep(2 * time.Second)
	if countStandInEvents(page, "bet-placed") != 0 {
		t.Fatal("bet before three low scores")
	}
	// Advance 3 low rounds (1.01x, 1.02x, 1.03x). Visible strip only shows [1.02x, 1.03x],
	// but accumulated session history has [3.00x, 1.10x, 1.20x, 1.01x, 1.02x, 1.03x], so fivelow fires.
	advanceStandInRounds(t, page, 3)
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
