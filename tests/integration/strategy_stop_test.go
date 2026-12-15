package integration

import (
	"testing"
	"time"
)

func TestStrategyStopsOnBetFailure(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "strategy-nobet"
	page := newStandIn(t, "session-id", secret)
	page.noBet = true
	page.setHistory([]string{"1.10x", "1.20x", "1.30x", "1.40x", "1.50x"})
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
	file := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	waitEntry(t, regPath, id, "ready")
	// Pre-load low scores alone must not trigger a bet or stop; 5 live low rounds must.
	time.Sleep(1500 * time.Millisecond)
	assertStatusRunning(t, bin, env, id)
	advanceStandInRounds(t, page, 5)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		doc := readDoc(t, regPath)
		gone := true
		for _, inst := range doc.Instances {
			if inst.ID == id {
				gone = false
			}
		}
		if gone {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("instance still running\nlog:\n%s", debugLog(t, regPath, id))
}

func TestStrategyStopsOnPaneDrift(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "strategy-drift"
	page := newStandIn(t, "session-id", secret)
	page.setHistory([]string{"1.10x"})
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
	file := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	waitEntry(t, regPath, id, "ready")
	page.mu.Lock()
	page.breakPane = true
	page.mu.Unlock()
	// The stand-in applies the break on its 300ms pane poll. Wait until that
	// lands, then publish a new round so verification observes the drift.
	time.Sleep(800 * time.Millisecond)
	page.appendHistory("9.00x")
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		doc := readDoc(t, regPath)
		gone := true
		for _, inst := range doc.Instances {
			if inst.ID == id {
				gone = false
			}
		}
		if gone {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("instance still running after drift\nlog:\n%s", debugLog(t, regPath, id))
}
