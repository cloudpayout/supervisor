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
		"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"threelow"},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")

	deadline := time.Now().Add(8 * time.Second)
	var stdout, stderr string
	var err error
	for time.Now().Before(deadline) {
		stdout, stderr, err = runGameScores(bin, env, id)
		if err == nil && strings.TrimRight(stdout, "\n") == "2.50x\n4.00x" {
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
	page.setHistory([]string{"8.00x"})
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
	file := writeSession(t, `{
		"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"threelow"},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")

	deadline := time.Now().Add(8 * time.Second)
	var stdout string
	var err error
	for time.Now().Before(deadline) {
		stdout, _, err = runGameScores(bin, env, id)
		if err == nil && strings.TrimRight(stdout, "\n") == "8.00x" {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("stdout %q err %v log %s", stdout, err, debugLog(t, regPath, id))
}
