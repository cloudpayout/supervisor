package integration

import (
	"bufio"
	"context"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWatchStopNotFound(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)
	cmd := execCommand(bin, env, "watch", "stop", "missing-id")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if exitCode(err) != 1 {
		t.Fatalf("exit %v stdout %q stderr %q", err, out, stderr.String())
	}
	if len(out) != 0 {
		t.Fatalf("stdout: %q", out)
	}
	if !strings.Contains(stderr.String(), "instance not found: missing-id") {
		t.Fatalf("stderr: %q", stderr.String())
	}
}

func TestWatchStopNotActive(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)
	id := startHeadless(t, bin, env)
	t.Cleanup(func() { stopID(t, bin, env, id) })

	cmd := execCommand(bin, env, "watch", "stop", id)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if exitCode(err) != 0 {
		t.Fatalf("exit %v stdout %q stderr %q", err, out, stderr.String())
	}
	if !strings.Contains(stderr.String(), "watch not active: "+id) {
		t.Fatalf("stderr: %q", stderr.String())
	}
}

func TestWatchStopRemote(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	id := startHeadless(t, bin, env)
	waitRunning(t, regPath, id)
	t.Cleanup(func() { stopID(t, bin, env, id) })

	watchCmd := execCommand(bin, env, "watch", id)
	stdout, err := watchCmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := watchCmd.Start(); err != nil {
		t.Fatal(err)
	}
	url, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	url = strings.TrimSpace(url)

	done := make(chan error, 1)
	go func() { done <- watchCmd.Wait() }()

	stopCmd := execCommand(bin, env, "watch", "stop", id)
	var stopErr strings.Builder
	stopCmd.Stderr = &stopErr
	if out, err := stopCmd.Output(); exitCode(err) != 0 {
		t.Fatalf("stop exit %v out %q stderr %q", err, out, stopErr.String())
	}
	if !strings.Contains(stopErr.String(), "stopped watch: "+id) {
		t.Fatalf("stderr: %q", stopErr.String())
	}
	status := runStatusOnce(t, bin, env)
	if !strings.Contains(status, id) || !strings.Contains(status, "running") {
		t.Fatalf("status after watch stop: %s", status)
	}

	select {
	case err := <-done:
		if exitCode(err) != 0 {
			t.Fatalf("watch exit %v", err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("watch did not exit within 5s")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if resp, err := http.DefaultClient.Do(req); err == nil {
		resp.Body.Close()
		t.Fatal("stream still up")
	}
}

func TestWatchStopUsage(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)
	cmd := execCommand(bin, env, "watch", "stop")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	_, err := cmd.Output()
	if exitCode(err) != 2 {
		t.Fatalf("exit %v stderr %q", err, stderr.String())
	}
}

func TestWatchStopAllTwo(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	id1 := startHeadless(t, bin, env)
	id2 := startHeadless(t, bin, env)
	waitRunning(t, regPath, id1)
	waitRunning(t, regPath, id2)
	t.Cleanup(func() {
		stopID(t, bin, env, id1)
		stopID(t, bin, env, id2)
	})

	w1 := execCommand(bin, env, "watch", id1)
	w1out, _ := w1.StdoutPipe()
	_ = w1.Start()
	w2 := execCommand(bin, env, "watch", id2)
	w2out, _ := w2.StdoutPipe()
	_ = w2.Start()
	t.Cleanup(func() {
		if w1.ProcessState == nil || !w1.ProcessState.Exited() {
			_ = w1.Process.Kill()
			_ = w1.Wait()
		}
		if w2.ProcessState == nil || !w2.ProcessState.Exited() {
			_ = w2.Process.Kill()
			_ = w2.Wait()
		}
	})
	_, _ = bufio.NewReader(w1out).ReadString('\n')
	_, _ = bufio.NewReader(w2out).ReadString('\n')

	cmd := execCommand(bin, env, "watch", "stop", "all")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if exitCode(err) != 0 {
		t.Fatalf("exit %v stdout %q stderr %q", err, out, stderr.String())
	}
	if !strings.Contains(stderr.String(), "watch stop all: stopped 2, skipped 0") {
		t.Fatalf("summary: %q", stderr.String())
	}
	waitWatchExit(t, w1)
	waitWatchExit(t, w2)
	ls := execCommand(bin, env, "watch", "ls")
	lsErr := &strings.Builder{}
	ls.Stderr = lsErr
	lsOut, err := ls.Output()
	if exitCode(err) != 0 || len(lsOut) != 0 {
		t.Fatalf("ls exit %v out %q err %q", err, lsOut, lsErr.String())
	}
	if !strings.Contains(lsErr.String(), "No active watch streams.") {
		t.Fatalf("ls stderr %q", lsErr.String())
	}
}

func TestWatchStopAllNoWatches(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	id1 := startHeadless(t, bin, env)
	id2 := startHeadless(t, bin, env)
	waitRunning(t, regPath, id1)
	waitRunning(t, regPath, id2)
	t.Cleanup(func() {
		stopID(t, bin, env, id1)
		stopID(t, bin, env, id2)
	})

	cmd := execCommand(bin, env, "watch", "stop", "all")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if exitCode(err) != 0 {
		t.Fatalf("exit %v stderr %q", err, stderr.String())
	}
	if !strings.Contains(stderr.String(), "stopped 0, skipped 2") {
		t.Fatalf("stderr: %q", stderr.String())
	}
	_ = out
}

func TestScreenshotAfterWatchStop(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	id := startHeadless(t, bin, env)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitRunning(t, regPath, id)
	_ = startWatchBackground(t, bin, env, id)

	stopCmd := execCommand(bin, env, "watch", "stop", id)
	if out, err := stopCmd.CombinedOutput(); exitCode(err) != 0 {
		t.Fatalf("stop: %v %s", err, out)
	}
	work := t.TempDir()
	name := runScreenshot(t, bin, env, work, id)
	assertPNG(t, filepath.Join(work, name))
}

func waitWatchExit(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if exitCode(err) != 0 {
			t.Fatalf("watch exit %v", err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("watch did not exit within 5s of stop all")
	}
}

func TestWatchStopAllNoRunning(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)
	cmd := execCommand(bin, env, "watch", "stop", "all")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	_, err := cmd.Output()
	if exitCode(err) != 0 {
		t.Fatalf("exit %v stderr %q", err, stderr.String())
	}
	if !strings.Contains(stderr.String(), "No instances are running.") {
		t.Fatalf("stderr: %q", stderr.String())
	}
}
