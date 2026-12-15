//go:build slow

package integration

import (
	"bufio"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestGameScoresDuringWatch(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "scores-watch"
	page := newStandIn(t, "session-id", secret)
	page.setHistory([]string{"2.00x"})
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

	watch := exec.Command(bin, "watch", id)
	watch.Env = env
	stdout, err := watch.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := watch.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if watch.Process != nil {
			_ = watch.Process.Kill()
			_, _ = watch.Process.Wait()
		}
	})
	line := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		if sc.Scan() {
			line <- sc.Text()
		}
	}()
	select {
	case got := <-line:
		if !strings.Contains(got, "http://127.0.0.1:") {
			t.Fatalf("watch line %q", got)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("watch did not print URL")
	}

	page.appendHistory("3.10x")
	deadline := time.Now().Add(8 * time.Second)
	var out, stderr string
	for time.Now().Before(deadline) {
		out, stderr, err = runGameScores(bin, env, id)
		if err == nil && strings.TrimSpace(out) == "3.10x" {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("scores %q stderr %q err %v", out, stderr, err)
}

func TestGameScoresDuringScreenshot(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "scores-shot"
	page := newStandIn(t, "session-id", secret)
	page.setHistory([]string{"4.20x"})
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

	page.appendHistory("5.50x")
	shotDone := make(chan error, 1)
	go func() {
		cmd := exec.Command(bin, "screenshot", id)
		cmd.Env = env
		cmd.Dir = t.TempDir()
		_, err := cmd.CombinedOutput()
		shotDone <- err
	}()

	deadline := time.Now().Add(8 * time.Second)
	var out, stderr string
	var err error
	for time.Now().Before(deadline) {
		out, stderr, err = runGameScores(bin, env, id)
		if err == nil && strings.TrimSpace(out) == "5.50x" {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if err != nil || strings.TrimSpace(out) != "5.50x" {
		t.Fatalf("scores %q stderr %q err %v", out, stderr, err)
	}
	select {
	case shotErr := <-shotDone:
		if shotErr != nil {
			t.Fatalf("screenshot: %v", shotErr)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("screenshot did not finish")
	}
}
