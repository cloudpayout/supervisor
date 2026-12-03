package integration

import (
	"bytes"
	"os/exec"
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
		"casino":"onewin","data":{"auto_cashout":2.35},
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
	if strings.TrimRight(stdout, "\n") != "1.63x\n1.37x\n3.15x" {
		t.Fatalf("stdout %q", stdout)
	}
	assertStatusRunning(t, bin, env, id)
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
		"casino":"onewin","data":{"auto_cashout":2.35},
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
	if strings.TrimRight(stdout, "\n") != "1.10x\n2.20x" {
		t.Fatalf("stdout %q", stdout)
	}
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
		"casino":"onewin","data":{"auto_cashout":2.35},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")

	first, _, err := runGameScores(bin, env, id)
	if err != nil || first != "1.63x\n" {
		t.Fatalf("first %q err %v", first, err)
	}
	page.appendHistory("9.99x")
	deadline := time.Now().Add(5 * time.Second)
	var second string
	for time.Now().Before(deadline) {
		second, _, err = runGameScores(bin, env, id)
		if err == nil && second == "1.63x\n9.99x\n" {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("second %q err %v", second, err)
}

func runGameScores(bin string, env []string, id string) (stdout, stderr string, err error) {
	cmd := exec.Command(bin, "game", "scores", id)
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err = cmd.Run()
	return outBuf.String(), errBuf.String(), err
}
