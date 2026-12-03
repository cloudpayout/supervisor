package integration

import (
	"os/exec"
	"strings"
	"testing"
)

func TestScreenshotHelp(t *testing.T) {
	bin := supervisorBin(t)
	cmd := exec.Command(bin, "screenshot", "--help")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("help: %v %s", err, out)
	}
	text := string(out)
	for _, want := range []string{"instance", "screenshot-", "--output", "-o", "relative", "absolute"} {
		if !strings.Contains(text, want) {
			t.Fatalf("help missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(strings.ToLower(text), "prompt") && strings.Contains(strings.ToLower(text), "type an id") {
		t.Fatalf("help describes a prompt:\n%s", text)
	}
}
