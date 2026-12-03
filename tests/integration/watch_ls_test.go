package integration

import (
	"bufio"
	"os"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestWatchLsEmpty(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)

	cmd := execCommand(bin, env, "watch", "ls")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if exitCode(err) != 0 {
		t.Fatalf("exit %v out %q stderr %q", err, out, stderr.String())
	}
	if len(out) != 0 {
		t.Fatalf("stdout: %q", out)
	}
	if !strings.Contains(stderr.String(), "No active watch streams.") {
		t.Fatalf("stderr: %q", stderr.String())
	}
}

func TestWatchLsTwoActive(t *testing.T) {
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

	url1 := startWatchBackground(t, bin, env, id1)
	url2 := startWatchBackground(t, bin, env, id2)

	cmd := execCommand(bin, env, "watch", "ls")
	out, err := cmd.Output()
	if exitCode(err) != 0 {
		t.Fatalf("exit %v %s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines %q", out)
	}
	want := []string{id1 + "\t" + url1, id2 + "\t" + url2}
	sort.Strings(want)
	sort.Strings(lines)
	if lines[0] != want[0] || lines[1] != want[1] {
		t.Fatalf("got %q want %q", lines, want)
	}
}

func startWatchBackground(t *testing.T, bin string, env []string, id string) string {
	t.Helper()
	cmd := execCommand(bin, env, "watch", id)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Signal(os.Interrupt)
		_ = cmd.Wait()
	})
	br := bufio.NewReader(stdout)
	lineCh := make(chan string, 1)
	go func() {
		line, err := br.ReadString('\n')
		if err != nil {
			return
		}
		lineCh <- strings.TrimSpace(line)
	}()
	select {
	case url := <-lineCh:
		if !strings.HasPrefix(url, "http://127.0.0.1:") {
			t.Fatalf("url %q", url)
		}
		return url
	case <-time.After(12 * time.Second):
		t.Fatal("timeout waiting for watch url")
		return ""
	}
}
