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
		"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"threelow"},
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

	out, stderr, err := runGameScores(bin, env, id)
	if err != nil || strings.TrimSpace(out) != "2.00x" {
		t.Fatalf("scores %q stderr %q err %v", out, stderr, err)
	}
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
		"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"threelow"},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")

	shotDone := make(chan error, 1)
	go func() {
		cmd := exec.Command(bin, "screenshot", id)
		cmd.Env = env
		cmd.Dir = t.TempDir()
		_, err := cmd.CombinedOutput()
		shotDone <- err
	}()

	out, stderr, err := runGameScores(bin, env, id)
	if err != nil || strings.TrimSpace(out) != "4.20x" {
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
