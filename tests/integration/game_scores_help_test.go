package integration

import (
	"os/exec"
	"strings"
	"testing"
)

func TestGameScoresHelp(t *testing.T) {
	bin := supervisorBin(t)
	root := exec.Command(bin, "help")
	out, err := root.CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "game ") && !strings.Contains(string(out), "\ngame") && !strings.Contains(string(out), "  game ") {
		if !strings.Contains(string(out), "game") {
			t.Fatalf("root help missing game: %s", out)
		}
	}
	game := exec.Command(bin, "game", "--help")
	gout, err := game.CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gout), "scores") || !strings.Contains(strings.ToLower(string(gout)), "aviator") {
		t.Fatalf("game help: %s", gout)
	}
	scores := exec.Command(bin, "game", "scores", "--help")
	sout, err := scores.CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	text := string(sout)
	for _, want := range []string{"instance", "ready", "headless", "Aviator", "luckyjet", "cumulative", "no longer shown", "initial", "excluded"} {
		if !strings.Contains(text, want) && !strings.Contains(strings.ToLower(text), strings.ToLower(want)) {
			t.Fatalf("scores help missing %q: %s", want, text)
		}
	}
	if strings.Contains(text, "for onewin,") {
		t.Fatalf("help still restricts readiness to onewin: %s", text)
	}
	if strings.Contains(text, "worker run") {
		t.Fatalf("help exposes worker: %s", text)
	}
}
