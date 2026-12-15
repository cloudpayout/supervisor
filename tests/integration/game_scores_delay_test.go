//go:build slow

package integration

import (
	"strings"
	"testing"
	"time"
)

func TestGameScoresDelayedPayoutsBlock(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "scores-delay"
	page := newStandIn(t, "session-id", secret)
	page.delayHistory = 3 * time.Second
	page.setHistory([]string{"2.50x", "4.00x"})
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

	// Wait past the 3s delayed block hydration, confirm pre-load batch is excluded,
	// then append a live round and confirm only the live round is recorded.
	time.Sleep(3500 * time.Millisecond)
	stdout, stderr, err := runGameScores(bin, env, id)
	if err != nil || stdout != "" {
		t.Fatalf("expected empty stdout after delayed initial block, got %q stderr %q err %v log %s", stdout, stderr, err, debugLog(t, regPath, id))
	}
	page.appendHistory("6.00x")
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		stdout, stderr, err = runGameScores(bin, env, id)
		if err == nil && strings.TrimRight(stdout, "\n") == "6.00x" {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("stdout %q stderr %q err %v log %s", stdout, stderr, err, debugLog(t, regPath, id))
}

func TestGameScoresDelayedPayoutChildren(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "scores-pills"
	page := newStandIn(t, "session-id", secret)
	page.delayHistory = 400 * time.Millisecond
	page.delayPills = 1500 * time.Millisecond
	page.setHistory([]string{"2.50x", "4.00x"})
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

	// Wait past blockDelay + pillDelay (1.9s) so the delayed multi-pill initial batch arrives,
	// verify it is excluded as baseline (FR-008), then append a live round.
	time.Sleep(2400 * time.Millisecond)
	stdout, stderr, err := runGameScores(bin, env, id)
	if err != nil || stdout != "" {
		t.Fatalf("expected empty stdout after delayed initial pills, got %q stderr %q err %v log %s", stdout, stderr, err, debugLog(t, regPath, id))
	}
	page.appendHistory("8.00x")
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		stdout, _, err = runGameScores(bin, env, id)
		if err == nil && strings.TrimRight(stdout, "\n") == "8.00x" {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("stdout %q err %v log %s", stdout, err, debugLog(t, regPath, id))
}
