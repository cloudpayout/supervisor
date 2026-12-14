package integration

import (
	"strings"
	"testing"
)

func TestSessionInfoHelp(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)
	stdout, stderr, code := runSupervisor(t, bin, env, "session", "info", "--help")
	if code != 0 {
		t.Fatalf("exit %d stderr %s stdout %s", code, stderr, stdout)
	}
	for _, want := range []string{"instance", "casino", "game", "strategy", "date", "state", "waiting", "careful", "betting", "balance", "null", "casino: onewin", "balance: ", "luckyjet"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("help missing %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "onewin instance") {
		t.Fatalf("help still restricts balance to onewin: %s", stdout)
	}
	if strings.Contains(stdout, "{") && strings.Contains(stdout, "\"casino\"") {
		t.Fatalf("help looks like JSON: %s", stdout)
	}
}
