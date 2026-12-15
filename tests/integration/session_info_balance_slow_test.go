package integration

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSessionInfoBalanceAviaportStandIn(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	page := newStandIn(t, "session-id", "bal-secret")
	page.aviaportFrame = true
	page.balance = "150.25"
	page.currency = "USD"
	page.history = []string{"1.20x", "2.50x"}

	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
	file := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator","disable_betting":false,"data":{"auto_cashout":2.0,"strategy":"threelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"bal-secret","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")

	stdout, stderr, code := runSessionInfo(t, bin, env, id)
	if code != 0 || stderr != "" {
		t.Fatalf("first exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	if !strings.HasSuffix(stdout, "\nbalance: 150.25 USD\n") {
		t.Fatalf("expected 150.25 USD, got %q", stdout)
	}

	// Update stand-in balance and verify subsequent call reflects it.
	resp, err := http.Get(page.url + "supervisor-balance-set?balance=" + url.QueryEscape("210.50") + "&currency=USD")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	time.Sleep(350 * time.Millisecond)

	stdout, stderr, code = runSessionInfo(t, bin, env, id)
	if code != 0 || stderr != "" {
		t.Fatalf("updated exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	if !strings.HasSuffix(stdout, "\nbalance: 210.50 USD\n") {
		t.Fatalf("expected 210.50 USD, got %q", stdout)
	}

	// Zero balance must be displayed as 0.00 USD, not null.
	resp, err = http.Get(page.url + "supervisor-balance-set?balance=" + url.QueryEscape("0.00") + "&currency=USD")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	time.Sleep(350 * time.Millisecond)

	stdout, stderr, code = runSessionInfo(t, bin, env, id)
	if code != 0 || stderr != "" {
		t.Fatalf("zero exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	if !strings.HasSuffix(stdout, "\nbalance: 0.00 USD\n") {
		t.Fatalf("expected 0.00 USD, got %q", stdout)
	}

	// Empty balance header falls back to balance: null with exit 0.
	resp, err = http.Get(page.url + "supervisor-balance-set?balance=&currency=")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	time.Sleep(350 * time.Millisecond)

	stdout, stderr, code = runSessionInfo(t, bin, env, id)
	if code != 0 || stderr != "" {
		t.Fatalf("empty exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	if !strings.HasSuffix(stdout, "\nbalance: null\n") {
		t.Fatalf("expected balance: null, got %q", stdout)
	}

	// Concurrent game scores + session info must not disrupt instance or place bets.
	scoresOut, scoresErr, scoresCode := runSupervisor(t, bin, env, "game", "scores", id)
	if scoresCode != 0 || scoresErr != "" || !strings.Contains(scoresOut, "1.20x") {
		t.Fatalf("game scores exit %d err %q out %q", scoresCode, scoresErr, scoresOut)
	}
	for _, ev := range page.eventsCopy() {
		if ev.kind == "bet-placed" {
			t.Fatalf("unexpected bet placed during read-only session info")
		}
	}
	if strings.Contains(stdout, "bal-secret") || strings.Contains(stdout, file) {
		t.Fatalf("leaked cookie secret or session file path in stdout: %q", stdout)
	}
}

func TestSessionInfoBalanceDemoAndEnteringSlow(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	// Demo play parity (FR-008).
	demoPage := newStandIn(t, "session-id", "demo-secret")
	demoPage.aviaportFrame = true
	demoPage.balance = "500.00"
	demoPage.currency = "USD"
	demoEnv, demoReg := isolatedEnv(t)
	demoEnv = append(demoEnv, "SUPERVISOR_PAGE_URL="+demoPage.url)
	demoFile := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator","disable_betting":false,"demo":true,"data":{"auto_cashout":2.0,"strategy":"threelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"demo-secret","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	demoID := startCasino(t, bin, demoEnv, demoFile)
	t.Cleanup(func() { stopID(t, bin, demoEnv, demoID) })
	waitEntry(t, demoReg, demoID, "ready")

	stdout, stderr, code := runSessionInfo(t, bin, demoEnv, demoID)
	if code != 0 || stderr != "" {
		t.Fatalf("demo exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	if !strings.HasSuffix(stdout, "\nbalance: 500.00 USD\n") {
		t.Fatalf("demo expected 500.00 USD, got %q", stdout)
	}
	if strings.Contains(stdout, "demo-secret") || strings.Contains(stdout, demoFile) {
		t.Fatalf("demo leaked secret or path: %q", stdout)
	}

	// Entering (not yet ready) falls back to balance: null (FR-006).
	enterPage := newStandIn(t, "session-id", "enter-secret")
	enterPage.blockReady = true
	enterEnv, enterReg := isolatedEnv(t)
	enterEnv = append(enterEnv, "SUPERVISOR_PAGE_URL="+enterPage.url)
	enterFile := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator","disable_betting":false,"data":{"auto_cashout":2.0,"strategy":"threelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"enter-secret","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	enterID := startCasino(t, bin, enterEnv, enterFile)
	t.Cleanup(func() { stopID(t, bin, enterEnv, enterID) })
	waitRunning(t, enterReg, enterID)

	stdout, stderr, code = runSessionInfo(t, bin, enterEnv, enterID)
	if code != 0 || stderr != "" {
		t.Fatalf("entering exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	if !strings.HasSuffix(stdout, "\nbalance: null\n") {
		t.Fatalf("entering expected balance: null, got %q", stdout)
	}
	if strings.Contains(stdout, "enter-secret") || strings.Contains(stdout, enterFile) {
		t.Fatalf("entering leaked secret or path: %q", stdout)
	}
}
