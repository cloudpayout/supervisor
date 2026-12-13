//go:build slow

package integration

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestBrazinoAviatorFailuresAndSafetyStops(t *testing.T) {
	requireChrome(t)
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	t.Run("blocked_iframe_never_falsely_ready", func(t *testing.T) {
		secret := "brazino-block-secret"
		page := newCasinoStandIn(t, "brazino", "session-id", secret)
		page.blockReady = true
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := casinoSessionFile(t, "brazino", secret)
		id := startCasino(t, bin, env, file)
		t.Cleanup(func() { stopID(t, bin, env, id) })
		waitRunning(t, regPath, id)

		// Even with an outer .aviator-shell div, direct-launch readiness must stay entering
		// and game scores must refuse as not ready.
		time.Sleep(2 * time.Second)
		doc := readDoc(t, regPath)
		for _, inst := range doc.Instances {
			if inst.ID == id && inst.Entry == "ready" {
				t.Fatalf("brazino falsely reached ready without game iframe")
			}
		}
		stdout, stderr, err := runGameScores(bin, env, id)
		if exitCode(err) != 1 || stdout != "" || !strings.Contains(stderr, "aviator not ready") {
			t.Fatalf("expected aviator not ready, got err=%v stdout=%q stderr=%q", err, stdout, stderr)
		}

		stopID(t, bin, env, id)
		waitGoneWithin(t, regPath, id, 15*time.Second)
		if entries, _ := os.ReadDir(profilesDir(env)); len(entries) != 0 {
			t.Fatalf("profile left behind after stop: %d", len(entries))
		}
	})

	t.Run("rejected_autocashout_tears_down", func(t *testing.T) {
		secret := "brazino-reject-ac-secret"
		page := newCasinoStandIn(t, "brazino", "session-id", secret)
		page.rejectAutoCashout = true
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := casinoSessionFile(t, "brazino", secret)
		id := startCasino(t, bin, env, file)
		waitGoneWithin(t, regPath, id, 70*time.Second)
		if entries, _ := os.ReadDir(profilesDir(env)); len(entries) != 0 {
			t.Fatalf("profile remains after rejected auto-cashout: %d", len(entries))
		}
	})

	t.Run("bet_failure_stops_instance", func(t *testing.T) {
		secret := "brazino-nobet-secret"
		page := newCasinoStandIn(t, "brazino", "session-id", secret)
		page.noBet = true
		page.setHistory([]string{"1.10x", "1.20x", "1.30x", "1.40x", "1.50x"})
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := casinoSessionFile(t, "brazino", secret)
		id := startCasino(t, bin, env, file)
		inst := waitEntry(t, regPath, id, "ready")

		time.Sleep(1200 * time.Millisecond)
		assertStatusRunning(t, bin, env, id)
		advanceStandInRounds(t, page, 5)
		waitGoneWithin(t, regPath, id, 25*time.Second)
		if _, err := os.Stat(inst.ProfileDir); !os.IsNotExist(err) {
			t.Fatalf("profile remains after bet failure: %v", err)
		}
	})

	t.Run("pane_drift_stops_instance", func(t *testing.T) {
		secret := "brazino-drift-secret"
		page := newCasinoStandIn(t, "brazino", "session-id", secret)
		page.setHistory([]string{"1.10x"})
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := casinoSessionFile(t, "brazino", secret)
		id := startCasino(t, bin, env, file)
		inst := waitEntry(t, regPath, id, "ready")

		page.mu.Lock()
		page.breakPane = true
		page.mu.Unlock()
		time.Sleep(800 * time.Millisecond)
		page.appendHistory("9.00x")
		waitGoneWithin(t, regPath, id, 25*time.Second)
		if _, err := os.Stat(inst.ProfileDir); !os.IsNotExist(err) {
			t.Fatalf("profile remains after pane drift: %v", err)
		}
	})
}

func TestBrazinoAviatorFullParityStandIn(t *testing.T) {
	requireChrome(t)
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	t.Run("scores_strategy_states_balance_and_screenshot", func(t *testing.T) {
		secret := "brazino-full-secret"
		page := newCasinoStandIn(t, "brazino", "session-id", secret)
		page.aviaportFrame = true
		page.balance = "150.25"
		page.currency = "MXN"
		page.setVisibleCap(3)
		// Pre-load history satisfies fivelow; must be excluded from game scores and strategy.
		page.setHistory([]string{"1.10x", "1.20x", "1.30x", "1.40x", "1.50x"})

		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := casinoSessionFile(t, "brazino", secret)
		id := startCasino(t, bin, env, file)
		t.Cleanup(func() { stopID(t, bin, env, id) })
		inst := waitEntry(t, regPath, id, "ready")
		assertNoLiveForCasino(t, "brazino", inst.LogPath)
		waitStandInEvent(t, page, "autocashout-pane", "automatic=1;switch=on;multiplier=2.35")

		// Initial game scores must be empty (028-timing-in-scores).
		stdout, stderr, err := runGameScores(bin, env, id)
		if err != nil || stdout != "" {
			t.Fatalf("initial scores err=%v stdout=%q stderr=%q", err, stdout, stderr)
		}

		// Session info shows waiting + live MXN balance.
		infoOut, infoErr, infoCode := runSessionInfo(t, bin, env, id)
		if infoCode != 0 || infoErr != "" {
			t.Fatalf("session info code=%d stderr=%q", infoCode, infoErr)
		}
		for _, want := range []string{"casino: brazino", "game: aviator", "strategy: fivelow", "state: waiting", "balance: 150.25 MXN"} {
			if !strings.Contains(infoOut, want) {
				t.Fatalf("session info missing %q:\n%s", want, infoOut)
			}
		}

		// Update balance to 0.00 MXN and verify zero balance is preserved.
		resp, err := http.Get(page.url + "supervisor-balance-set?balance=" + url.QueryEscape("0.00") + "&currency=MXN")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		time.Sleep(350 * time.Millisecond)
		infoOut, infoErr, infoCode = runSessionInfo(t, bin, env, id)
		if infoCode != 0 || infoErr != "" || !strings.Contains(infoOut, "balance: 0.00 MXN") {
			t.Fatalf("zero balance session info code=%d stderr=%q stdout=%q", infoCode, infoErr, infoOut)
		}

		// 1st live low round -> careful state, no bet yet.
		page.appendHistory("1.11x")
		deadline := time.Now().Add(15 * time.Second)
		gotCareful := false
		for time.Now().Before(deadline) {
			out, _, c := runSessionInfo(t, bin, env, id)
			if c == 0 && strings.Contains(out, "state: careful") {
				gotCareful = true
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if !gotCareful {
			t.Fatalf("expected state: careful\nlog:\n%s", debugLog(t, regPath, id))
		}
		if countStandInEvents(page, "bet-placed") != 0 {
			t.Fatal("bet placed too early after 1 live low round")
		}

		// 4 more live low rounds -> rolls off visibleCap=3, accumulates all 5, triggers bet + betting state.
		for i := 2; i <= 5; i++ {
			page.appendHistory(fmt.Sprintf("1.%02dx", 10+i))
			time.Sleep(600 * time.Millisecond)
		}
		betDeadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(betDeadline) {
			if countStandInEvents(page, "bet-placed") > 0 {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if countStandInEvents(page, "bet-placed") == 0 {
			t.Fatalf("expected bet placement after 5 live low rounds\nlog:\n%s", debugLog(t, regPath, id))
		}

		// Verify state: betting in session info and strategy state transition NOTICE logs.
		betInfoOut, betInfoErr, betInfoCode := runSessionInfo(t, bin, env, id)
		if betInfoCode != 0 || betInfoErr != "" || !strings.Contains(betInfoOut, "state: betting") {
			t.Fatalf("expected state: betting, code=%d stderr=%q stdout=%q", betInfoCode, betInfoErr, betInfoOut)
		}
		logsCmd := exec.Command(bin, "logs", id)
		logsCmd.Env = env
		logsOut, logsErr := logsCmd.CombinedOutput()
		if logsErr != nil {
			t.Fatalf("logs: %v %s", logsErr, logsOut)
		}
		logsText := string(logsOut)
		for _, want := range []string{"strategy state waiting -> careful", "strategy state careful -> betting"} {
			if !strings.Contains(logsText, want) {
				t.Fatalf("logs missing %q:\n%s", want, logsText)
			}
		}
		if strings.Contains(logsText, secret) {
			t.Fatalf("logs leaked secret")
		}

		scoresOut, scoresErr, sErr := runGameScores(bin, env, id)
		if sErr != nil {
			t.Fatalf("scores err=%v stderr=%q", sErr, scoresErr)
		}
		lines := strings.Split(strings.TrimSpace(scoresOut), "\n")
		if len(lines) != 5 {
			t.Fatalf("expected 5 accumulated live rounds, got %d: %q", len(lines), scoresOut)
		}

		work := t.TempDir()
		name := screenshotOnce(t, bin, env, work, id)
		if strings.Contains(name, secret) {
			t.Fatalf("screenshot filename leaked secret: %s", name)
		}
		assertStatusRunning(t, bin, env, id)

		stopID(t, bin, env, id)
		waitGoneWithin(t, regPath, id, 15*time.Second)
		if _, err := os.Stat(inst.ProfileDir); !os.IsNotExist(err) {
			t.Fatalf("profile remains after stop: %v", err)
		}
	})

	t.Run("direct_frame_balance_without_aviaport", func(t *testing.T) {
		secret := "brazino-direct-bal-secret"
		page := newCasinoStandIn(t, "brazino", "session-id", secret)
		page.liveReadyShell = true
		page.aviaportFrame = false
		page.balance = "88.50"
		page.currency = "MXN"
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := casinoSessionFile(t, "brazino", secret)
		id := startCasino(t, bin, env, file)
		t.Cleanup(func() { stopID(t, bin, env, id) })
		waitEntry(t, regPath, id, "ready")

		infoOut, infoErr, infoCode := runSessionInfo(t, bin, env, id)
		if infoCode != 0 || infoErr != "" || !strings.Contains(infoOut, "balance: 88.50 MXN") {
			t.Fatalf("direct frame balance code=%d stderr=%q stdout=%q", infoCode, infoErr, infoOut)
		}
	})

	t.Run("concurrent_onewin_and_brazino_isolation", func(t *testing.T) {
		brazPage := newCasinoStandIn(t, "brazino", "session-id", "braz-iso-secret")
		owPage := newCasinoStandIn(t, "onewin", "session-id", "ow-iso-secret")
		brazPage.aviaportFrame = true
		owPage.aviaportFrame = true
		brazPage.balance = "300.00"
		brazPage.currency = "MXN"
		owPage.balance = "90.00"
		owPage.currency = "USD"

		env, regPath := isolatedEnv(t)
		brazFile := casinoSessionFile(t, "brazino", "braz-iso-secret")
		owFile := casinoSessionFile(t, "onewin", "ow-iso-secret")

		brazID := startCasino(t, bin, append(append([]string(nil), env...), "SUPERVISOR_PAGE_URL="+brazPage.url), brazFile)
		t.Cleanup(func() { stopID(t, bin, env, brazID) })
		owID := startCasino(t, bin, append(append([]string(nil), env...), "SUPERVISOR_PAGE_URL="+owPage.url), owFile)
		t.Cleanup(func() { stopID(t, bin, env, owID) })

		brazInst := waitEntry(t, regPath, brazID, "ready")
		owInst := waitEntry(t, regPath, owID, "ready")
		if brazInst.ProfileDir == owInst.ProfileDir {
			t.Fatalf("shared profile dir: %s", brazInst.ProfileDir)
		}
		assertNoLiveForCasino(t, "brazino", brazInst.LogPath)
		assertNoLiveForCasino(t, "onewin", owInst.LogPath)

		bOut, bErr, bCode := runSessionInfo(t, bin, env, brazID)
		oOut, oErr, oCode := runSessionInfo(t, bin, env, owID)
		if bCode != 0 || bErr != "" || !strings.Contains(bOut, "casino: brazino") || !strings.Contains(bOut, "balance: 300.00 MXN") {
			t.Fatalf("brazino session info code=%d stderr=%q stdout=%q", bCode, bErr, bOut)
		}
		if oCode != 0 || oErr != "" || !strings.Contains(oOut, "casino: onewin") || !strings.Contains(oOut, "balance: 90.00 USD") {
			t.Fatalf("onewin session info code=%d stderr=%q stdout=%q", oCode, oErr, oOut)
		}
	})
}
