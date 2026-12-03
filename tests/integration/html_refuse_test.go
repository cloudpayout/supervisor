package integration

import (
	"os/exec"
	"strings"
	"testing"
)

func TestHTMLHelp(t *testing.T) {
	bin := supervisorBin(t)
	cmd := exec.Command(bin, "html", "--help")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("help: %v %s", err, out)
	}
	text := string(out)
	for _, want := range []string{"instance", "index.html", "frames/", "assets/", "--output", "-o", "relative", "absolute"} {
		if !strings.Contains(text, want) {
			t.Fatalf("help missing %q\n%s", want, text)
		}
	}
}
