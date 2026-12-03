//go:build slow

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHTMLDefaultBundle(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	id := startHeadless(t, bin, env)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	before := waitRunning(t, regPath, id)
	work := t.TempDir()
	dir := runHTML(t, bin, env, work, id)
	assertBundle(t, filepath.Join(work, dir))
	after := waitRunning(t, regPath, id)
	if after.OwnerPID != before.OwnerPID || after.BrowserPID != before.BrowserPID {
		t.Fatalf("pids changed: before %+v after %+v", before, after)
	}
}

func TestHTMLDisambiguatedFolder(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	id := startHeadless(t, bin, env)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitRunning(t, regPath, id)
	work := t.TempDir()
	first := runHTML(t, bin, env, work, id)
	second := runHTML(t, bin, env, work, id)
	if first == second {
		t.Fatalf("second save reused %s", first)
	}
	assertBundle(t, filepath.Join(work, first))
	assertBundle(t, filepath.Join(work, second))
}

func runHTML(t *testing.T, bin string, env []string, dir, id string, extra ...string) string {
	t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	var last string
	args := append([]string{"html", id}, extra...)
	for time.Now().Before(deadline) {
		cmd := exec.Command(bin, args...)
		cmd.Env = env
		cmd.Dir = dir
		out, err := cmd.Output()
		if err == nil {
			name := strings.TrimSpace(string(out))
			if strings.Contains(name, "\n") {
				t.Fatalf("stdout %q", name)
			}
			return name
		}
		if ee, ok := err.(*exec.ExitError); ok {
			last = string(ee.Stderr)
		} else {
			last = err.Error()
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("html %s: %s", id, last)
	return ""
}

func assertBundle(t *testing.T, dir string) {
	t.Helper()
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		t.Fatalf("bundle dir: %v", err)
	}
	for _, name := range []string{"index.html", "manifest.json"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || len(b) == 0 {
			t.Fatalf("%s: %v len %d", name, err, len(b))
		}
	}
	for _, name := range []string{"frames", "assets"} {
		st, err := os.Stat(filepath.Join(dir, name))
		if err != nil || !st.IsDir() {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
