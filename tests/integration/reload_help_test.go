package integration

import (
	"os"
	"strings"
	"testing"
)

func TestReloadHelp(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	for _, args := range [][]string{{"reload", "--help"}, {"reload", "-h"}} {
		cmd := execCommand(bin, env, args...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%v: %v (stderr %q)", args, err, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("%v: unexpected stderr %q", args, stderr.String())
		}
		text := string(out)
		for _, want := range []string{
			"reload <instance-id>",
			"--force",
			"same instance ID",
			"RAM",
			"careful",
			"betting",
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("%v: help missing %q:\n%s", args, want, text)
			}
		}
	}
	if _, err := os.Stat(regPath); err == nil {
		t.Fatalf("help should not create registry at %s", regPath)
	}
}
