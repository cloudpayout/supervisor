package integration

import (
	"bytes"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/registry"
)

var sessionDateLine = regexp.MustCompile(`^date: \d{4}-\d{2}-\d{2} \d{2}:\d{2}$`)

func TestSessionInfoBlankStart(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	requireHeadlessShell(t)
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)
	id := startHeadless(t, bin, env)
	t.Cleanup(func() { stopID(t, bin, env, id) })

	stdout, stderr, code := runSessionInfo(t, bin, env, id)
	if code != 0 {
		t.Fatalf("exit %d stderr %s stdout %s", code, stderr, stdout)
	}
	if stderr != "" {
		t.Fatalf("stderr %q", stderr)
	}
	assertSessionLines(t, stdout, "null", "null")
}

func TestSessionInfoCasinoStandIn(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	for _, tc := range []struct {
		casino string
		game   string
	}{
		{casino: "onewin", game: "aviator"},
		{casino: "brazino", game: "aviator"},
	} {
		t.Run(tc.casino, func(t *testing.T) {
			secret := tc.casino + "-info-secret"
			page := newCasinoStandIn(t, tc.casino, "session-id", secret)
			env, regPath := isolatedEnv(t)
			env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
			file := casinoSessionFileSecure(t, tc.casino, secret)
			id := startCasino(t, bin, env, file)
			t.Cleanup(func() { stopID(t, bin, env, id) })
			waitRunning(t, regPath, id)

			stdout, stderr, code := runSessionInfo(t, bin, env, id)
			if code != 0 || stderr != "" {
				t.Fatalf("exit %d stderr %q stdout %q", code, stderr, stdout)
			}
			assertSessionLines(t, stdout, tc.casino, tc.game)
		})
	}
}

func TestSessionInfoSeededRows(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	// starting + fresh CreatedAt survives registry.Apply without live PIDs (StartingTimeout).
	when := time.Now().UTC()
	doc := registry.Document{
		SchemaVersion: 1,
		Instances: []registry.Instance{
			{ID: "blank1", State: registry.StateStarting, CreatedAt: when, ProfileDir: t.TempDir()},
			{ID: "braz1", State: registry.StateStarting, CreatedAt: when, ProfileDir: t.TempDir(), Casino: "brazino"},
			{ID: "ow1", State: registry.StateStarting, CreatedAt: when, ProfileDir: t.TempDir(), Casino: "onewin"},
			{ID: "ow-enter", State: registry.StateStarting, CreatedAt: when, ProfileDir: t.TempDir(), Casino: "onewin", Entry: "entering"},
			{ID: "ow-wait", State: registry.StateStarting, CreatedAt: when, ProfileDir: t.TempDir(), Casino: "onewin", Entry: "ready", Strategy: "fivelow", ActivityState: "waiting"},
			{ID: "ow-care", State: registry.StateStarting, CreatedAt: when, ProfileDir: t.TempDir(), Casino: "onewin", Entry: "ready", Strategy: "fivelow", ActivityState: "careful"},
			{ID: "ow-bet", State: registry.StateStarting, CreatedAt: when, ProfileDir: t.TempDir(), Casino: "onewin", Entry: "ready", Strategy: "fivelow", ActivityState: "betting"},
		},
	}
	writeRegistry(t, regPath, doc)
	wantDate := "date: " + when.Format("2006-01-02 15:04")

	stdout, stderr, code := runSessionInfo(t, bin, env, "blank1")
	if code != 0 || stderr != "" {
		t.Fatalf("blank exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	if stdout != "casino: null\ngame: null\nstrategy: null\n"+wantDate+"\nstate: null\nbalance: null\n" {
		t.Fatalf("blank stdout %q", stdout)
	}

	stdout, stderr, code = runSessionInfo(t, bin, env, "braz1")
	if code != 0 || stderr != "" {
		t.Fatalf("brazino exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	if stdout != "casino: brazino\ngame: aviator\nstrategy: null\n"+wantDate+"\nstate: null\nbalance: null\n" {
		t.Fatalf("brazino stdout %q", stdout)
	}

	for _, id := range []string{"ow1", "ow-enter"} {
		stdout, stderr, code = runSessionInfo(t, bin, env, id)
		if code != 0 || stderr != "" {
			t.Fatalf("%s exit %d stderr %q stdout %q", id, code, stderr, stdout)
		}
		if stdout != "casino: onewin\ngame: aviator\nstrategy: null\n"+wantDate+"\nstate: null\nbalance: null\n" {
			t.Fatalf("%s stdout %q", id, stdout)
		}
	}

	for _, tc := range []struct {
		id    string
		state string
	}{
		{"ow-wait", "waiting"},
		{"ow-care", "careful"},
		{"ow-bet", "betting"},
	} {
		stdout, stderr, code = runSessionInfo(t, bin, env, tc.id)
		if code != 0 || stderr != "" {
			t.Fatalf("%s exit %d stderr %q stdout %q", tc.id, code, stderr, stdout)
		}
		want := "casino: onewin\ngame: aviator\nstrategy: fivelow\n" + wantDate + "\nstate: " + tc.state + "\nbalance: null\n"
		if stdout != want {
			t.Fatalf("%s stdout %q want %q", tc.id, stdout, want)
		}
	}
}

func TestSessionInfoRefuse(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)

	for _, args := range [][]string{
		{"session", "info"},
		{"session", "info", "id", "extra"},
		{"session", "info", "   "},
	} {
		stdout, stderr, code := runSupervisor(t, bin, env, args...)
		if code != 2 {
			t.Fatalf("%v exit %d stdout %q stderr %q", args, code, stdout, stderr)
		}
		if stdout != "" {
			t.Fatalf("%v stdout %q", args, stdout)
		}
		if stderr == "" {
			t.Fatalf("%v empty stderr", args)
		}
	}

	stdout, stderr, code := runSupervisor(t, bin, env, "session", "info", "missing-id")
	if code != 1 {
		t.Fatalf("not found exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	if stdout != "" {
		t.Fatalf("not found stdout %q", stdout)
	}
	if !strings.Contains(stderr, "instance not found: missing-id") {
		t.Fatalf("stderr %q", stderr)
	}
}

func TestStatusColumnsUnchanged(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	when := time.Now().UTC()
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: 1,
		Instances: []registry.Instance{
			{ID: "ow-care", State: registry.StateStarting, CreatedAt: when, ProfileDir: t.TempDir(), Casino: "onewin", Entry: "entering", Strategy: "fivelow", ActivityState: "careful"},
		},
	})
	stdout, stderr, code := runSupervisor(t, bin, env, "status")
	if code != 0 || stderr != "" {
		t.Fatalf("status exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if len(lines) < 2 {
		t.Fatalf("status lines: %q", stdout)
	}
	fields := strings.Fields(lines[0])
	wantHeader := []string{"ID", "STATE", "ENTRY", "CPU%", "MEMORY", "NOTE"}
	if strings.Join(fields, " ") != strings.Join(wantHeader, " ") {
		t.Fatalf("status header=%v want=%v", fields, wantHeader)
	}
}

func runSessionInfo(t *testing.T, bin string, env []string, id string) (stdout, stderr string, code int) {
	t.Helper()
	return runSupervisor(t, bin, env, "session", "info", id)
}

func runSupervisor(t *testing.T, bin string, env []string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = env
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	return out.String(), errb.String(), exitCode(err)
}

func assertSessionLines(t *testing.T, stdout, casino, game string) {
	t.Helper()
	if strings.Contains(stdout, "{") {
		t.Fatalf("json in stdout: %s", stdout)
	}
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if len(lines) != 6 {
		t.Fatalf("lines %d: %q", len(lines), stdout)
	}
	wantStrategy := "strategy: null"
	if casino == "onewin" && lines[2] == "strategy: fivelow" {
		wantStrategy = lines[2]
	}
	if lines[0] != "casino: "+casino || lines[1] != "game: "+game || lines[2] != wantStrategy {
		t.Fatalf("fields: %q", stdout)
	}
	if !sessionDateLine.MatchString(lines[3]) {
		t.Fatalf("date line: %q", lines[3])
	}
	wantState := "state: null"
	if casino == "onewin" && wantStrategy != "strategy: null" {
		if lines[4] != "state: waiting" && lines[4] != "state: careful" && lines[4] != "state: betting" {
			t.Fatalf("state line: %q", lines[4])
		}
		wantState = lines[4]
	}
	if lines[4] != wantState {
		t.Fatalf("state line: %q want %q", lines[4], wantState)
	}
	if !strings.HasPrefix(lines[5], "balance: ") || len(strings.TrimPrefix(lines[5], "balance: ")) == 0 {
		t.Fatalf("balance line: %q", lines[5])
	}
}
