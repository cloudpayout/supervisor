//go:build slow

package integration

import (
	"strings"
	"testing"
	"time"
)

func TestGameScoresHeadlessSeeded(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "scores-secret"
	page := newStandIn(t, "session-id", secret)
	page.setHistory([]string{"1.63x", "1.37x", "3.15x"})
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
		t.Fatalf("scores: %v stderr %s stdout %s log %s", err, stderr, stdout, debugLog(t, regPath, id))
	}
	if stderr != "" {
		t.Fatalf("stderr %q", stderr)
	}
	if stdout != "" {
		t.Fatalf("expected empty stdout on initial pre-load history, got %q", stdout)
	}
	// Live round matching newest pre-load value (FR-006) plus another live round.
	page.appendHistory("3.15x")
	page.appendHistory("4.20x")
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		stdout, stderr, err = runGameScores(bin, env, id)
		if err == nil && strings.TrimRight(stdout, "\n") == "3.15x\n4.20x" {
			assertStatusRunning(t, bin, env, id)
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("live scores mismatch: stdout %q stderr %q err %v log %s", stdout, stderr, err, debugLog(t, regPath, id))
}

func TestGameScoresDemoSession(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "scores-demo"
	page := newStandIn(t, "session-id", secret)
	page.setHistory([]string{"1.10x", "2.20x"})
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
	file := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
		"demo":true,
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")

	stdout, stderr, err := runGameScores(bin, env, id)
	if err != nil {
		t.Fatalf("scores: %v stderr %s log %s", err, stderr, debugLog(t, regPath, id))
	}
	if stdout != "" {
		t.Fatalf("expected empty stdout on initial pre-load history, got %q", stdout)
	}
	page.appendHistory("5.00x")
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		stdout, stderr, err = runGameScores(bin, env, id)
		if err == nil && strings.TrimRight(stdout, "\n") == "5.00x" {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("stdout %q stderr %q err %v", stdout, stderr, err)
}

func TestGameScoresSecondInvocation(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "scores-second"
	page := newStandIn(t, "session-id", secret)
	page.setHistory([]string{"1.63x"})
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

	first, _, err := runGameScores(bin, env, id)
	if err != nil || first != "" {
		t.Fatalf("first %q err %v", first, err)
	}
	page.appendHistory("9.99x")
	deadline := time.Now().Add(5 * time.Second)
	var second string
	for time.Now().Before(deadline) {
		second, _, err = runGameScores(bin, env, id)
		if err == nil && second == "9.99x\n" {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if second != "9.99x\n" {
		t.Fatalf("second %q err %v", second, err)
	}
	page.appendHistory("2.50x")
	deadline = time.Now().Add(5 * time.Second)
	var third string
	for time.Now().Before(deadline) {
		third, _, err = runGameScores(bin, env, id)
		if err == nil && third == "9.99x\n2.50x\n" {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("third %q err %v", third, err)
}
