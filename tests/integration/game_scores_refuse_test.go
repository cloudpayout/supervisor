package integration

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/registry"
)

func TestGameScoresUsage(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)
	cmd := exec.Command(bin, "game", "scores")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if exitCode(err) != 2 {
		t.Fatalf("exit %d output %s", exitCode(err), out)
	}
	for _, args := range [][]string{
		{"game", "scores", "   "},
		{"game", "scores", "some-id", "extra"},
		{"game"},
		{"game", "bet"},
	} {
		stdout, stderr, code := runGameCLI(bin, env, args...)
		if code != 2 || stdout != "" {
			t.Fatalf("%v code %d stdout %q stderr %q", args, code, stdout, stderr)
		}
	}
}

func runGameCLI(bin string, env []string, args ...string) (stdout, stderr string, code int) {
	cmd := exec.Command(bin, args...)
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	return outBuf.String(), errBuf.String(), exitCode(err)
}

func TestGameScoresNotFound(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)
	stdout, stderr, err := runGameScores(bin, env, "missing-id")
	if exitCode(err) != 1 || stdout != "" || !strings.Contains(stderr, "instance not found: missing-id") {
		t.Fatalf("exit %v stdout %q stderr %q", err, stdout, stderr)
	}
}

func TestGameScoresNotRunning(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	seedStartingAndStopped(t, regPath, func(inst *registry.Instance) {
		inst.Casino = "onewin"
		if inst.ID == "start1" {
			inst.Entry = "entering"
		} else {
			inst.Entry = "ready"
		}
	})
	for _, id := range []string{"start1", "stop1"} {
		stdout, stderr, err := runGameScores(bin, env, id)
		if exitCode(err) != 1 || stdout != "" || !strings.Contains(stderr, "instance not running: "+id) {
			t.Fatalf("%s exit %v stdout %q stderr %q", id, err, stdout, stderr)
		}
	}
}

func TestGameScoresNotAviator(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	cmd := exec.Command(bin, "start", "--headless")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("blank start: %v %s", err, out)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitRunning(t, regPath, id)

	stdout, stderr, err := runGameScores(bin, env, id)
	if exitCode(err) != 1 || stdout != "" || !strings.Contains(stderr, "not a supported crash game") {
		t.Fatalf("exit %v stdout %q stderr %q", err, stdout, stderr)
	}
}

func TestGameScoresEntering(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "scores-entering"
	page := newStandIn(t, "session-id", secret)
	page.blockReady = true
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
	file := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	cmd := exec.Command(bin, "start", file, "--headless")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("start: %v %s", err, out)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitRunning(t, regPath, id)

	stdout, stderr, err := runGameScores(bin, env, id)
	if exitCode(err) != 1 || stdout != "" || !strings.Contains(stderr, "aviator not ready") {
		t.Fatalf("exit %v stdout %q stderr %q log %s", err, stdout, stderr, debugLog(t, regPath, id))
	}
}

func TestGameScoresBrazinoEnteringFast(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	pid := os.Getpid()
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: 1,
		Instances: []registry.Instance{{
			ID:         "braz-enter",
			State:      registry.StateRunning,
			CreatedAt:  time.Now().UTC(),
			ProfileDir: t.TempDir(),
			OwnerPID:   pid,
			BrowserPID: pid,
			Casino:     "brazino",
			Entry:      "entering",
		}},
	})
	stdout, stderr, err := runGameScores(bin, env, "braz-enter")
	if exitCode(err) != 1 || stdout != "" || !strings.Contains(stderr, "aviator not ready") {
		t.Fatalf("exit %v stdout %q stderr %q", err, stdout, stderr)
	}
}
