package integration

import (
	"os/exec"
	"strings"
	"testing"
)

func TestWatchHelp(t *testing.T) {
	bin := supervisorBin(t)
	cmd := exec.Command(bin, "watch", "--help")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("help: %v %s", err, out)
	}
	text := string(out)
	for _, want := range []string{
		"instance-id",
		"--fps",
		"1 frame per second",
		"30",
		"URL",
		"Interrupt",
		"ls",
		"stop",
		"stop all",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("help missing %q:\n%s", want, text)
		}
	}
}

func TestWatchSubcommandHelp(t *testing.T) {
	bin := supervisorBin(t)
	ls := exec.Command(bin, "watch", "ls", "--help")
	lsOut, err := ls.CombinedOutput()
	if err != nil || len(lsOut) == 0 || !strings.Contains(string(lsOut), "tab") {
		t.Fatalf("watch ls --help: %v %s", err, lsOut)
	}
	stop := exec.Command(bin, "watch", "stop", "--help")
	stopOut, err := stop.CombinedOutput()
	if err != nil || len(stopOut) == 0 || !strings.Contains(string(stopOut), "all") {
		t.Fatalf("watch stop --help: %v %s", err, stopOut)
	}
}
