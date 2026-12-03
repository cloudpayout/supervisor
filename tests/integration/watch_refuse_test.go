package integration

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/registry"
)

func TestWatchUsageAndLookup(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	assertUsageExit2(t, bin, env, [][]string{
		{"watch"},
		{"watch", "   "},
		{"watch", "some-id", "extra"},
		{"watch", "id", "--fps", "0"},
		{"watch", "id", "--fps", "31"},
		{"watch", "id", "--fps", "abc"},
	}, func(args []string, out string) {
		if strings.Contains(strings.Join(args, " "), "--fps") && !strings.Contains(out, "invalid --fps") {
			t.Fatalf("%v missing invalid --fps: %s", args, out)
		}
		if strings.Contains(out, "http://127.0.0.1:") {
			t.Fatalf("%v printed url: %s", args, out)
		}
	})

	assertInstanceNotFound(t, bin, env, "watch", "missing-id")

	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: 1,
		Instances: []registry.Instance{
			{ID: "w1", State: registry.StateStarting, CreatedAt: time.Now().UTC(), ProfileDir: t.TempDir()},
		},
	})
	assertInstanceNotRunning(t, bin, env, "watch", "w1")
}

func TestWatchSecondSessionRefused(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	id := startHeadless(t, bin, env)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitRunning(t, regPath, id)

	first := execCommand(bin, env, "watch", id)
	stdout, err := first.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := bufioReadLine(stdout); err != nil {
		t.Fatal(err)
	}

	second := exec.Command(bin, "watch", id)
	second.Env = env
	out, err := second.CombinedOutput()
	if exitCode(err) != 1 || !strings.Contains(string(out), "already watching") {
		t.Fatalf("second watch exit %d %s", exitCode(err), out)
	}

	_ = first.Process.Kill()
	_ = first.Wait()
}

func bufioReadLine(r interface{ Read([]byte) (int, error) }) (string, error) {
	buf := make([]byte, 0, 128)
	b := make([]byte, 1)
	for {
		n, err := r.Read(b)
		if n > 0 {
			buf = append(buf, b[0])
			if b[0] == '\n' {
				return strings.TrimSpace(string(buf)), nil
			}
		}
		if err != nil {
			return "", err
		}
	}
}
