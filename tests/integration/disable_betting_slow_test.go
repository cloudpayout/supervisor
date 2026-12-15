//go:build slow

package integration

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestDisableBettingStandInParity(t *testing.T) {
	requireChrome(t)
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	cases := []struct {
		name     string
		casino   string
		game     string
		demo     bool
		luckyJet bool
	}{
		{"onewin_aviator_real", "onewin", "aviator", false, false},
		{"onewin_aviator_demo", "onewin", "aviator", true, false},
		{"onewin_luckyjet", "onewin", "luckyjet", false, true},
		{"brazino_aviator", "brazino", "aviator", false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			secret := "disable-bet-secret-" + tc.name
			page := newCasinoStandIn(t, tc.casino, "session-id", secret)
			page.luckyJet = tc.luckyJet
			// Even with noBet=true, disable_betting=true must not attempt clicks or stop.
			page.noBet = true
			page.setHistory([]string{"3.00x"})

			env, regPath := isolatedEnv(t)
			env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
			demoField := ""
			if tc.demo {
				demoField = `"demo":true,`
			}
			file := writeSession(t, `{
				"casino":"`+tc.casino+`",
				"game":"`+tc.game+`",
				"disable_betting":true,`+demoField+`
				"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
				"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
			}`)

			id := startCasino(t, bin, env, file)
			t.Cleanup(func() { stopID(t, bin, env, id) })
			inst := waitEntry(t, regPath, id, "ready")
			waitSessionState(t, bin, env, id, "waiting")

			// First low round activates careful; 4 more low rounds trigger bet (ignored).
			appendStandInScore(t, page, "1.10x")
			waitSessionState(t, bin, env, id, "careful")
			appendStandInScore(t, page, "1.20x")
			appendStandInScore(t, page, "1.30x")
			appendStandInScore(t, page, "1.40x")
			appendStandInScore(t, page, "1.50x")
			waitSessionState(t, bin, env, id, "betting")

			// Next round transitions non-looping strategy back to waiting.
			appendStandInScore(t, page, "4.00x")
			waitSessionState(t, bin, env, id, "waiting")

			assertStatusRunning(t, bin, env, id)
			if got := countStandInEvents(page, "bet-placed"); got != 0 {
				t.Fatalf("expected 0 bet-placed events, got %d", got)
			}

			logText := debugLog(t, regPath, id)
			if !strings.Contains(logText, "strategy bet ignored") {
				t.Fatalf("expected 'strategy bet ignored' in log:\n%s", logText)
			}
			if strings.Contains(logText, "strategy bet placed") {
				t.Fatalf("unexpected 'strategy bet placed' in log:\n%s", logText)
			}
			if strings.Contains(logText, secret) {
				t.Fatalf("log leaked secret cookie")
			}
			assertNoLiveForCasino(t, tc.casino, inst.LogPath)
		})
	}
}

func TestDisableBettingDriftStillStops(t *testing.T) {
	requireChrome(t)
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	secret := "disable-bet-drift-secret"
	page := newCasinoStandIn(t, "onewin", "session-id", secret)
	page.setHistory([]string{"1.10x"})
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)

	file := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator",
		"disable_betting":true,
		"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	inst := waitEntry(t, regPath, id, "ready")

	page.mu.Lock()
	page.breakPane = true
	page.mu.Unlock()
	time.Sleep(800 * time.Millisecond)
	appendStandInScore(t, page, "9.00x")

	waitGoneWithin(t, regPath, id, 25*time.Second)
	if _, err := os.Stat(inst.ProfileDir); !os.IsNotExist(err) {
		t.Fatalf("profile remains after drift stop: %v", err)
	}
}

func TestDisableBettingReloadPreservation(t *testing.T) {
	requireChrome(t)
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	secret := "disable-bet-reload-secret"
	page := newCasinoStandIn(t, "onewin", "session-id", secret)
	page.setHistory([]string{"3.00x"})
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)

	file := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator",
		"disable_betting":true,
		"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")
	waitSessionState(t, bin, env, id, "waiting")

	// Delete original session file before reload.
	if err := os.Remove(file); err != nil {
		t.Fatalf("remove session file: %v", err)
	}

	// Enter careful state and confirm reload refuses without --force.
	appendStandInScore(t, page, "1.10x")
	waitSessionState(t, bin, env, id, "careful")
	stdout, stderr, code := runSupervisor(t, bin, env, "reload", id)
	if code == 0 || stdout != "" || !strings.Contains(stderr, "--force") {
		t.Fatalf("expected reload refusal on careful without --force: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Reload with --force preserves disable_betting: true under the same ID.
	reloadCmd := exec.Command(bin, "reload", "--force", id)
	reloadCmd.Env = env
	if out, err := reloadCmd.CombinedOutput(); err != nil {
		t.Fatalf("reload --force: %v %s", err, out)
	}
	waitEntry(t, regPath, id, "ready")
	waitSessionState(t, bin, env, id, "waiting")

	// Trigger fivelow after reload and verify zero bets are placed.
	appendStandInScore(t, page, "1.15x")
	appendStandInScore(t, page, "1.25x")
	appendStandInScore(t, page, "1.35x")
	appendStandInScore(t, page, "1.45x")
	appendStandInScore(t, page, "1.55x")
	waitSessionState(t, bin, env, id, "betting")

	if got := countStandInEvents(page, "bet-placed"); got != 0 {
		t.Fatalf("expected 0 bet-placed events after reload, got %d", got)
	}
	logText := debugLog(t, regPath, id)
	if !strings.Contains(logText, "strategy bet ignored") {
		t.Fatalf("expected 'strategy bet ignored' in log after reload:\n%s", logText)
	}
	if strings.Contains(logText, "strategy bet placed") {
		t.Fatalf("unexpected 'strategy bet placed' after reload:\n%s", logText)
	}
}
