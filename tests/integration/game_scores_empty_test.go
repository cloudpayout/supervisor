//go:build slow

package integration

import (
	"testing"
	"time"
)

func TestGameScoresEmptyHistory(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "scores-empty"
	page := newStandIn(t, "session-id", secret)
	page.setHistory(nil)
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

	stdout, stderr, err := runGameScores(bin, env, id)
	if err != nil {
		t.Fatalf("scores: %v stderr %s log %s", err, stderr, debugLog(t, regPath, id))
	}
	if stdout != "" || stderr != "" {
		t.Fatalf("stdout %q stderr %q", stdout, stderr)
	}

	// FR-007: genuinely empty initial strip still captures the very first live round.
	page.appendHistory("1.75x")
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		stdout, stderr, err = runGameScores(bin, env, id)
		if err == nil && stdout == "1.75x\n" {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("first live round after empty strip: stdout %q stderr %q err %v", stdout, stderr, err)
}
