//go:build slow

package integration

import (
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestOnewinLuckyJetEntryAndControls(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)

	t.Run("default_prefs", func(t *testing.T) {
		secret := "lj-entry-secret"
		page := newStandIn(t, "session-id", secret)
		page.luckyJet = true
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := writeSession(t, `{
			"casino":"onewin",
			"game":"luckyjet","disable_betting":false,
			"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":12.5},
			"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
		}`)
		id := startCasino(t, bin, env, file)
		t.Cleanup(func() { stopID(t, bin, env, id) })
		inst := waitEntry(t, regPath, id, "ready")
		if inst.Game != "luckyjet" {
			t.Fatalf("expected inst.Game=luckyjet, got %+v", inst)
		}
		assertStatusRunning(t, bin, env, id)
		waitStandInEvent(t, page, "autocashout-pane", "automatic=1;switch=on;multiplier=2.35")
		waitStandInEvent(t, page, "bet-amount", "12.50")
		for _, ev := range page.eventsCopy() {
			if ev.kind == "slot1-touched" {
				t.Fatalf("second bet panel div[data-slot-id=1] was modified: %+v", ev)
			}
		}
		assertNoLiveForCasino(t, "onewin", inst.LogPath)
		for _, p := range page.pathsCopy() {
			if strings.Contains(p, "1win.com") || strings.Contains(p, "1play.gamedev-tech.cc") {
				t.Fatalf("live path leaked: %s", p)
			}
		}
	})

	t.Run("locale_currency_demo_idempotent_checkbox", func(t *testing.T) {
		secret := "lj-prefs-secret"
		page := newStandIn(t, "session-id", secret)
		page.luckyJet = true
		page.luckyJetChecked = true
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := writeSession(t, `{
			"casino":"onewin",
			"game":"luckyjet","disable_betting":false,
			"locale":"es-MX",
			"currency":"MXN",
			"demo":true,
			"data":{"auto_cashout":2.0,"strategy":"fivelow","bet_amount":5},
			"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
		}`)
		id := startCasino(t, bin, env, file)
		t.Cleanup(func() { stopID(t, bin, env, id) })
		waitEntry(t, regPath, id, "ready")
		waitStandInEvent(t, page, "currency", "MXN")
		waitStandInEvent(t, page, "demo", "")
		waitStandInEvent(t, page, "autocashout-pane", "automatic=1;switch=on;multiplier=2.00")
		sawLocale := false
		for _, p := range page.pathsCopy() {
			if strings.HasPrefix(p, "/es-MX/") {
				sawLocale = true
				break
			}
		}
		if !sawLocale {
			t.Fatalf("expected /es-MX/ path in %v", page.pathsCopy())
		}
	})
}

func TestOnewinLuckyJetScoresStrategyBalanceScreenshotReload(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "lj-full-parity-secret"
	page := newStandIn(t, "session-id", secret)
	page.luckyJet = true
	page.history = []string{"?", "1.10x", "2.50x"}
	page.balance = "32.02"
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)

	file := writeSession(t, `{
		"casino":"onewin",
		"game":"luckyjet","disable_betting":false,
		"data":{"auto_cashout":2.0,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")

	// Pre-load history and "?" placeholder must yield empty game scores.
	stdout, stderr, err := runGameScores(bin, env, id)
	if err != nil || stderr != "" || stdout != "" {
		t.Fatalf("initial scores: err=%v stdout=%q stderr=%q", err, stdout, stderr)
	}

	// Verify live balance 32.02, then zero balance 0.00.
	infoOut, infoErr, code := runSupervisor(t, bin, env, "session", "info", id)
	if code != 0 || infoErr != "" || !strings.Contains(infoOut, "game: luckyjet\n") || !strings.Contains(infoOut, "balance: 32.02\n") {
		t.Fatalf("session info 32.02: code=%d err=%q out=%q", code, infoErr, infoOut)
	}
	resp, err := http.Get(page.url + "supervisor-balance-set?balance=0.00&currency=")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	time.Sleep(350 * time.Millisecond)
	infoZero, _, codeZero := runSupervisor(t, bin, env, "session", "info", id)
	if codeZero != 0 || !strings.Contains(infoZero, "balance: 0.00\n") {
		t.Fatalf("session info zero balance: code=%d out=%q", codeZero, infoZero)
	}

	// Advance 4 low rounds (with a "?" placeholder) -> fivelow enters careful, reload without --force refuses.
	page.appendHistory("?")
	page.appendHistory("1.20x")
	page.appendHistory("1.30x")
	page.appendHistory("1.40x")
	page.appendHistory("1.50x")
	deadlineCareful := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadlineCareful) {
		out, _, _ := runSupervisor(t, bin, env, "session", "info", id)
		if strings.Contains(out, "state: careful\n") {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	guardOut, guardErr, guardCode := runSupervisor(t, bin, env, "reload", id)
	if guardCode == 0 || guardOut != "" || !strings.Contains(guardErr, "activity state is careful") {
		t.Fatalf("expected reload refusal in careful state: code=%d out=%q err=%q", guardCode, guardOut, guardErr)
	}

	// Advance 5th low round -> fivelow places 1 bet.
	page.appendHistory("1.60x")
	waitStandInEvent(t, page, "bet", "1")
	time.Sleep(300 * time.Millisecond)
	betCount := 0
	for _, ev := range page.eventsCopy() {
		if ev.kind == "bet" {
			betCount++
		}
		if ev.kind == "slot1-touched" {
			t.Fatalf("second bet panel div[data-slot-id=1] was modified: %+v", ev)
		}
	}
	if betCount != 1 {
		t.Fatalf("expected exactly 1 bet click, got %d", betCount)
	}

	inst := waitEntry(t, regPath, id, "ready")
	logRaw, err := os.ReadFile(inst.LogPath)
	if err != nil {
		t.Fatal(err)
	}
	logText := string(logRaw)
	for _, wantLog := range []string{"strategy state waiting -> careful", "strategy state careful -> betting", "strategy bet placed"} {
		if !strings.Contains(logText, wantLog) {
			t.Fatalf("log missing %q:\n%s", wantLog, logText)
		}
	}

	scoresOut, scoresErr, err := runGameScores(bin, env, id)
	if err != nil || scoresErr != "" {
		t.Fatalf("scores after 5 rounds: err=%v stderr=%q", err, scoresErr)
	}
	for _, want := range []string{"1.20x", "1.30x", "1.40x", "1.50x", "1.60x"} {
		if !strings.Contains(scoresOut, want) {
			t.Fatalf("missing %s in scores %q", want, scoresOut)
		}
	}
	if strings.Contains(scoresOut, "?") || strings.Contains(scoresOut, "1.10x") {
		t.Fatalf("placeholder or baseline leaked into scores: %q", scoresOut)
	}

	// Screenshot succeeds within 15s and leaves instance running.
	shotCmd := exec.Command(bin, "screenshot", id)
	shotCmd.Env = env
	shotOut, err := shotCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("screenshot failed: %v %s", err, shotOut)
	}
	shotPath := strings.TrimSpace(string(shotOut))
	if strings.Contains(shotPath, secret) {
		t.Fatalf("screenshot path leaked secret: %s", shotPath)
	}
	if _, err := os.Stat(shotPath); err != nil {
		t.Fatalf("screenshot missing at %s: %v", shotPath, err)
	}

	// Delete original session file and reload under the same instance ID.
	_ = os.Remove(file)
	relOut, relErr, relCode := runSupervisor(t, bin, env, "reload", id, "--force")
	if relCode != 0 || relErr != "" || strings.TrimSpace(relOut) != id {
		t.Fatalf("reload failed: code=%d out=%q err=%q", relCode, relOut, relErr)
	}
	reloaded := waitEntry(t, regPath, id, "ready")
	if reloaded.Game != "luckyjet" {
		t.Fatalf("reloaded instance lost game=luckyjet: %+v", reloaded)
	}
}

func TestOnewinLuckyJetFailureAndDriftTeardown(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)

	t.Run("missing_currency_fails_fast", func(t *testing.T) {
		secret := "lj-curr-fail-secret"
		page := newStandIn(t, "session-id", secret)
		page.luckyJet = true
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := writeSession(t, `{
			"casino":"onewin",
			"game":"luckyjet","disable_betting":false,
			"currency":"EUR",
			"data":{"auto_cashout":2.0,"strategy":"fivelow","bet_amount":5},
			"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
		}`)
		id := startCasino(t, bin, env, file)
		waitGone(t, regPath, id)
		entries, _ := os.ReadDir(profilesDir(env))
		if len(entries) != 0 {
			t.Fatalf("profiles left behind: %d", len(entries))
		}
	})

	t.Run("ui_rejected_bet_amount_tears_down", func(t *testing.T) {
		secret := "lj-bet-reject-secret"
		page := newStandIn(t, "session-id", secret)
		page.luckyJet = true
		page.rejectBetAmount = true
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := writeSession(t, `{
			"casino":"onewin",
			"game":"luckyjet","disable_betting":false,
			"data":{"auto_cashout":2.0,"strategy":"fivelow","bet_amount":5},
			"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
		}`)
		id := startCasino(t, bin, env, file)
		waitGone(t, regPath, id)
	})

	t.Run("ui_rejected_auto_cashout_tears_down", func(t *testing.T) {
		secret := "lj-ac-reject-secret"
		page := newStandIn(t, "session-id", secret)
		page.luckyJet = true
		page.rejectAutoCashout = true
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := writeSession(t, `{
			"casino":"onewin",
			"game":"luckyjet","disable_betting":false,
			"data":{"auto_cashout":2.0,"strategy":"fivelow","bet_amount":5},
			"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
		}`)
		id := startCasino(t, bin, env, file)
		waitGone(t, regPath, id)
	})

	t.Run("post_ready_drift_stops_instance", func(t *testing.T) {
		secret := "lj-drift-secret"
		page := newStandIn(t, "session-id", secret)
		page.luckyJet = true
		page.history = []string{"2.00x"}
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := writeSession(t, `{
			"casino":"onewin",
			"game":"luckyjet","disable_betting":false,
			"data":{"auto_cashout":2.0,"strategy":"fivelow","bet_amount":5},
			"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
		}`)
		id := startCasino(t, bin, env, file)
		t.Cleanup(func() { stopID(t, bin, env, id) })
		waitEntry(t, regPath, id, "ready")
		page.mu.Lock()
		page.breakPane = true
		page.mu.Unlock()
		time.Sleep(400 * time.Millisecond)
		page.appendHistory("1.20x")
		waitGone(t, regPath, id)
	})

	t.Run("post_ready_bet_amount_drift_stops_instance", func(t *testing.T) {
		secret := "lj-bet-drift-secret"
		page := newStandIn(t, "session-id", secret)
		page.luckyJet = true
		page.history = []string{"2.00x"}
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := writeSession(t, `{
			"casino":"onewin",
			"game":"luckyjet","disable_betting":false,
			"data":{"auto_cashout":2.0,"strategy":"fivelow","bet_amount":5},
			"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
		}`)
		id := startCasino(t, bin, env, file)
		t.Cleanup(func() { stopID(t, bin, env, id) })
		waitEntry(t, regPath, id, "ready")
		page.mu.Lock()
		page.breakBetAmount = true
		page.mu.Unlock()
		time.Sleep(400 * time.Millisecond)
		page.appendHistory("1.20x")
		waitGone(t, regPath, id)
	})
}

func TestOnewinLuckyJetAndAviatorConcurrentIsolation(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	ljSecret := "concurrent-lj-secret"
	avSecret := "concurrent-av-secret"
	ljPage := newStandIn(t, "session-id", ljSecret)
	ljPage.luckyJet = true
	ljPage.balance = "11.11"
	avPage := newStandIn(t, "session-id", avSecret)
	avPage.liveReadyShell = true
	avPage.balance = "22.22"

	env, regPath := isolatedEnv(t)
	ljFile := writeSession(t, `{
		"casino":"onewin",
		"game":"luckyjet","disable_betting":false,
		"data":{"auto_cashout":2.0,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"`+ljSecret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	avFile := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator","disable_betting":false,
		"data":{"auto_cashout":2.0,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"`+avSecret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)

	ljEnv := append(append([]string(nil), env...), "SUPERVISOR_PAGE_URL="+ljPage.url)
	avEnv := append(append([]string(nil), env...), "SUPERVISOR_PAGE_URL="+avPage.url)
	ljID := startCasino(t, bin, ljEnv, ljFile)
	t.Cleanup(func() { stopID(t, bin, env, ljID) })
	avID := startCasino(t, bin, avEnv, avFile)
	t.Cleanup(func() { stopID(t, bin, env, avID) })

	ljInst := waitEntry(t, regPath, ljID, "ready")
	avInst := waitEntry(t, regPath, avID, "ready")
	if ljInst.Game != "luckyjet" || avInst.Game != "aviator" {
		t.Fatalf("game mismatch: lj=%+v av=%+v", ljInst, avInst)
	}
	rawReg, err := os.ReadFile(regPath)
	if err != nil {
		t.Fatal(err)
	}
	registryMustNotContain(t, rawReg, ljSecret, avSecret)
	for _, logPath := range []string{ljInst.LogPath, avInst.LogPath} {
		rawLog, err := os.ReadFile(logPath)
		if err == nil && (strings.Contains(string(rawLog), ljSecret) || strings.Contains(string(rawLog), avSecret)) {
			t.Fatalf("log %s leaked secret", logPath)
		}
	}
}
