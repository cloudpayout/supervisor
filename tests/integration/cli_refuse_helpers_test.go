package integration

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/registry"
)

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	return -1
}

func runSupervisorCombined(t *testing.T, bin string, env []string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), exitCode(err)
}

func assertUsageExit2(t *testing.T, bin string, env []string, cases [][]string, check func(args []string, out string)) {
	t.Helper()
	for _, args := range cases {
		out, code := runSupervisorCombined(t, bin, env, args...)
		if code != 2 {
			t.Fatalf("%v exit %d output %s", args, code, out)
		}
		if check != nil {
			check(args, out)
		}
	}
}

func assertInstanceNotFound(t *testing.T, bin string, env []string, args ...string) {
	t.Helper()
	out, code := runSupervisorCombined(t, bin, env, args...)
	if code != 1 || !strings.Contains(out, "instance not found: missing-id") {
		t.Fatalf("%v not found exit %d output %s", args, code, out)
	}
}

func seedStartingAndStopped(t *testing.T, regPath string, tune func(*registry.Instance)) {
	t.Helper()
	now := time.Now().UTC()
	instances := []registry.Instance{
		{ID: "start1", State: registry.StateStarting, CreatedAt: now, ProfileDir: t.TempDir()},
		{ID: "stop1", State: registry.StateStopped, CreatedAt: now, ProfileDir: t.TempDir()},
	}
	if tune != nil {
		tune(&instances[0])
		tune(&instances[1])
	}
	writeRegistry(t, regPath, registry.Document{SchemaVersion: 1, Instances: instances})
}

func assertInstanceNotRunning(t *testing.T, bin string, env []string, command string, ids ...string) {
	t.Helper()
	for _, id := range ids {
		out, code := runSupervisorCombined(t, bin, env, command, id)
		if code != 1 || !strings.Contains(out, "instance not running: "+id) {
			t.Fatalf("%s %s exit %d output %s", command, id, code, out)
		}
	}
}
