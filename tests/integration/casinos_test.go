package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCasinosCommandList(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)

	want := "brazino\n - aviator\nonewin\n - aviator\n - luckyjet\n"
	var first string
	for i := 0; i < 3; i++ {
		cmd := execCommand(bin, env, "casinos")
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("run %d: %v (stderr %q)", i+1, err, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("run %d: expected empty stderr, got %q", i+1, stderr.String())
		}
		if string(out) != want {
			t.Fatalf("run %d: want %q, got %q", i+1, want, string(out))
		}
		if i == 0 {
			first = string(out)
		} else if string(out) != first {
			t.Fatalf("run %d: output not deterministic: %q != %q", i+1, string(out), first)
		}
	}
}

func TestCasinosCommandOfflineAndReadOnly(t *testing.T) {
	bin := supervisorBin(t)

	// Case 1: No PATH browsers, no CHROME_PATH, non-existent XDG_STATE_HOME / XDG_DATA_HOME.
	root := t.TempDir()
	stateHome := filepath.Join(root, "nonexistent-state")
	dataHome := filepath.Join(root, "nonexistent-data")
	env := []string{
		"PATH=",
		"HOME=" + root,
		"XDG_STATE_HOME=" + stateHome,
		"XDG_DATA_HOME=" + dataHome,
	}
	cmd := execCommand(bin, env, "casinos")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("offline run failed: %v (stderr %q)", err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr, got %q", stderr.String())
	}
	want := "brazino\n - aviator\nonewin\n - aviator\n - luckyjet\n"
	if string(out) != want {
		t.Fatalf("want %q, got %q", want, string(out))
	}
	if _, err := os.Stat(stateHome); !os.IsNotExist(err) {
		t.Fatalf("expected state dir %s not to be created, stat err=%v", stateHome, err)
	}
	if _, err := os.Stat(dataHome); !os.IsNotExist(err) {
		t.Fatalf("expected data dir %s not to be created, stat err=%v", dataHome, err)
	}

	// Case 2: Existing instances.json registry remains byte-for-byte unchanged.
	env2, regPath := isolatedEnv(t)
	if err := os.MkdirAll(filepath.Dir(regPath), 0o755); err != nil {
		t.Fatal(err)
	}
	seed := []byte(`{"schema_version":2,"instances":[{"id":"abc123","state":"running"}]}` + "\n")
	if err := os.WriteFile(regPath, seed, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd2 := execCommand(bin, env2, "casinos")
	var stderr2 strings.Builder
	cmd2.Stderr = &stderr2
	out2, err := cmd2.Output()
	if err != nil {
		t.Fatalf("with existing registry: %v (stderr %q)", err, stderr2.String())
	}
	if string(out2) != want {
		t.Fatalf("want %q, got %q", want, string(out2))
	}
	after, err := os.ReadFile(regPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(seed) {
		t.Fatalf("registry modified: got %q, want %q", string(after), string(seed))
	}
}

func TestCasinosCommandHelp(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)

	for _, args := range [][]string{{"casinos", "--help"}, {"help", "casinos"}} {
		cmd := execCommand(bin, env, args...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%v: %v (stderr %q)", args, err, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("%v: expected empty stderr, got %q", args, stderr.String())
		}
		text := string(out)
		for _, want := range []string{"tree", " - <game>", "no child lines", "no positional arguments", "offline"} {
			if !strings.Contains(strings.ToLower(text), strings.ToLower(want)) {
				t.Fatalf("%v: help missing %q:\n%s", args, want, text)
			}
		}
	}
}

func TestCasinosCommandUsageErrors(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)

	cases := []struct {
		args       []string
		stderrNeed string
	}{
		{[]string{"casinos", "onewin"}, "unknown command"},
		{[]string{"casinos", "a", "b"}, "unknown command"},
		{[]string{"casinos", "--unknown"}, "unknown flag"},
		{[]string{"casinos", "-x"}, "unknown shorthand flag"},
	}
	for _, tc := range cases {
		cmd := execCommand(bin, env, tc.args...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if exitCode(err) != 2 {
			t.Fatalf("%v: want exit 2, got %v (stdout %q stderr %q)", tc.args, err, string(out), stderr.String())
		}
		if len(out) != 0 {
			t.Fatalf("%v: want empty stdout, got %q", tc.args, string(out))
		}
		if !strings.Contains(stderr.String(), tc.stderrNeed) {
			t.Fatalf("%v: stderr want %q, got %q", tc.args, tc.stderrNeed, stderr.String())
		}
	}
}
