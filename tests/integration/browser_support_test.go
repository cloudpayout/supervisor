package integration

import (
	"bytes"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/registry"
)

func startHeadless(t *testing.T, bin string, env []string) string {
	t.Helper()
	requireChrome(t)
	cmd := execCommand(bin, env, "start", "--headless")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("start: %v %s", err, out)
	}
	return strings.TrimSpace(string(out))
}

func stopID(t *testing.T, bin string, env []string, id string) {
	t.Helper()
	cmd := exec.Command(bin, "stop", id)
	cmd.Env = env
	_, _ = cmd.CombinedOutput()
}

func waitRunning(t *testing.T, regPath, id string) registry.Instance {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		doc := readDoc(t, regPath)
		for _, inst := range doc.Instances {
			if inst.ID == id && inst.State == registry.StateRunning && inst.OwnerPID > 0 && inst.BrowserPID > 0 {
				return inst
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("instance %s did not reach running", id)
	return registry.Instance{}
}

func waitPresent(t *testing.T, regPath, id string) registry.Instance {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(regPath); err == nil {
			doc := readDoc(t, regPath)
			for _, inst := range doc.Instances {
				if inst.ID == id {
					return inst
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("instance %s not in registry", id)
	return registry.Instance{}
}

func runScreenshot(t *testing.T, bin string, env []string, dir, id string) string {
	t.Helper()
	namePattern := regexp.MustCompile(`^screenshot-` + regexp.QuoteMeta(id) + `-\d{8}-\d{6}(-\d+)?\.png$`)
	deadline := time.Now().Add(20 * time.Second)
	var last string
	for time.Now().Before(deadline) {
		cmd := exec.Command(bin, "screenshot", id)
		cmd.Env = env
		cmd.Dir = dir
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		last = stderr.String()
		if err == nil {
			name := strings.TrimSpace(stdout.String())
			if strings.Contains(name, "\n") {
				t.Fatalf("stdout has more than one line: %q", name)
			}
			if !namePattern.MatchString(name) {
				t.Fatalf("stdout %q", name)
			}
			return name
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("screenshot %s: %s", id, last)
	return ""
}

func assertPNG(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 8 || !bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("%s is not a PNG (%d bytes)", path, len(data))
	}
}

func runGameScores(bin string, env []string, id string) (stdout, stderr string, err error) {
	cmd := exec.Command(bin, "game", "scores", id)
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err = cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

func waitStandInEvent(t *testing.T, page *standIn, kind, value string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, ev := range page.eventsCopy() {
			if ev.kind == kind && (value == "" || ev.value == value) {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("stand-in missing %s %q: %+v", kind, value, page.eventsCopy())
}

func countStandInEvents(page *standIn, kind string) int {
	n := 0
	for _, ev := range page.eventsCopy() {
		if ev.kind == kind {
			n++
		}
	}
	return n
}

func waitStandInEventCount(t *testing.T, page *standIn, kind string, want int) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if countStandInEvents(page, kind) >= want {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("stand-in %s count %d, want >= %d: %+v", kind, countStandInEvents(page, kind), want, page.eventsCopy())
}
