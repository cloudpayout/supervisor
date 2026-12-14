package integration

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/proc"
	"github.com/cloudpayout/supervisor/internal/registry"
	"github.com/cloudpayout/supervisor/internal/session"
)

func TestReloadUsageErrors(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	cases := [][]string{
		{"reload"},
		{"reload", "   "},
		{"reload", "id1", "id2"},
		{"reload", "--unknown-flag", "id1"},
		{"reload", "--force"},
		{"reload", "--force", "   "},
	}
	assertUsageExit2(t, bin, env, cases, func(args []string, out string) {
		if !strings.Contains(strings.ToLower(out), "usage") && !strings.Contains(out, "required") && !strings.Contains(out, "accepts 1 arg") && !strings.Contains(out, "unknown flag") {
			t.Fatalf("%v: unexpected usage output: %s", args, out)
		}
	})

	// Also verify stdout is strictly empty on usage errors.
	for _, args := range cases {
		cmd := execCommand(bin, env, args...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		stdout, err := cmd.Output()
		if exitCode(err) != 2 {
			t.Fatalf("%v: want exit 2, got %v", args, err)
		}
		if len(stdout) != 0 {
			t.Fatalf("%v: want empty stdout, got %q", args, stdout)
		}
		if stderr.Len() == 0 {
			t.Fatalf("%v: expected stderr output", args)
		}
	}
	if _, err := os.Stat(regPath); err == nil {
		t.Fatalf("usage errors must not create registry %s", regPath)
	}
}

func TestReloadNotFoundAndNotRunning(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	// Missing ID and path-traversal ID
	for _, args := range [][]string{
		{"reload", "missing-id"},
		{"reload", "--force", "missing-id"},
		{"reload", "../escape"},
	} {
		cmd := execCommand(bin, env, args...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		stdout, err := cmd.Output()
		if exitCode(err) != 1 {
			t.Fatalf("%v: want exit 1, got %v (stderr %q)", args, err, stderr.String())
		}
		if len(stdout) != 0 {
			t.Fatalf("%v: want empty stdout, got %q", args, stdout)
		}
		if !strings.Contains(stderr.String(), "instance not found:") {
			t.Fatalf("%v: expected not found, got %q", args, stderr.String())
		}
	}

	// Seed starting, stopping, and stopped (dead PIDs -> pruned as not found) rows.
	now := time.Now().UTC()
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			{ID: "start1", State: registry.StateStarting, CreatedAt: now, ProfileDir: t.TempDir()},
			{ID: "stopg1", State: registry.StateStopping, CreatedAt: now, OwnerPID: os.Getpid(), ProfileDir: t.TempDir()},
			{ID: "dead1", State: registry.StateRunning, CreatedAt: now, OwnerPID: 999999, BrowserPID: 999998, ProfileDir: t.TempDir()},
		},
	})

	for _, tc := range []struct {
		id         string
		stderrWant string
	}{
		{"start1", "instance not running: start1"},
		{"stopg1", "instance not running: stopg1"},
		{"dead1", "instance not found: dead1"},
	} {
		for _, withForce := range []bool{false, true} {
			args := []string{"reload", tc.id}
			if withForce {
				args = []string{"reload", "--force", tc.id}
			}
			cmd := execCommand(bin, env, args...)
			var stderr strings.Builder
			cmd.Stderr = &stderr
			stdout, err := cmd.Output()
			if exitCode(err) != 1 {
				t.Fatalf("%v: want exit 1, got %v (stderr %q)", args, err, stderr.String())
			}
			if len(stdout) != 0 {
				t.Fatalf("%v: want empty stdout, got %q", args, stdout)
			}
			if !strings.Contains(stderr.String(), tc.stderrWant) {
				t.Fatalf("%v: stderr want %q, got %q", args, tc.stderrWant, stderr.String())
			}
		}
	}
}

func TestReloadRefusesCarefulAndBettingWithoutForce(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	now := time.Now().UTC()

	// Use live process PIDs (sleep) so reconciliation keeps the rows alive and untouched.
	cmdCareful := exec.Command("sleep", "30")
	if err := cmdCareful.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmdCareful.Process.Kill(); _ = cmdCareful.Wait() })

	cmdBetting := exec.Command("sleep", "30")
	if err := cmdBetting.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmdBetting.Process.Kill(); _ = cmdBetting.Wait() })

	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			{
				ID:            "careful1",
				State:         registry.StateRunning,
				CreatedAt:     now,
				OwnerPID:      cmdCareful.Process.Pid,
				BrowserPID:    cmdCareful.Process.Pid,
				ProfileDir:    t.TempDir(),
				Casino:        "onewin",
				Strategy:      "threelow",
				ActivityState: "careful",
			},
			{
				ID:            "betting1",
				State:         registry.StateRunning,
				CreatedAt:     now,
				OwnerPID:      cmdBetting.Process.Pid,
				BrowserPID:    cmdBetting.Process.Pid,
				ProfileDir:    t.TempDir(),
				Casino:        "onewin",
				Strategy:      "threelow",
				ActivityState: "betting",
			},
		},
	})

	for _, tc := range []struct {
		id    string
		state string
	}{
		{"careful1", "careful"},
		{"betting1", "betting"},
	} {
		cmd := execCommand(bin, env, "reload", tc.id)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		stdout, err := cmd.Output()
		if exitCode(err) != 1 {
			t.Fatalf("%s: want exit 1, got %v (stderr %q)", tc.id, err, stderr.String())
		}
		if len(stdout) != 0 {
			t.Fatalf("%s: want empty stdout, got %q", tc.id, stdout)
		}
		msg := stderr.String()
		if !strings.Contains(msg, tc.state) || !strings.Contains(msg, "--force") {
			t.Fatalf("%s: expected state %q and --force in stderr, got %q", tc.id, tc.state, msg)
		}
	}

	// Verify both instances remain StateRunning with unchanged PIDs.
	doc := readDoc(t, regPath)
	if len(doc.Instances) != 2 {
		t.Fatalf("expected 2 instances untouched, got %+v", doc.Instances)
	}
	for _, inst := range doc.Instances {
		if inst.State != registry.StateRunning {
			t.Fatalf("instance %s state changed to %s", inst.ID, inst.State)
		}
	}
}

func TestReloadPreTeardownFailuresLeaveRunningInstanceUntouched(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	now := time.Now().UTC()

	// 1. Browser preflight failure (CHROME_PATH nonexistent for headed instance) leaves running instance untouched.
	sleeper := exec.Command("sleep", "30")
	if err := sleeper.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sleeper.Process.Kill(); _ = sleeper.Wait() })

	headed := false
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			{
				ID:         "headed1",
				State:      registry.StateRunning,
				CreatedAt:  now,
				OwnerPID:   sleeper.Process.Pid,
				BrowserPID: sleeper.Process.Pid,
				ProfileDir: t.TempDir(),
				Headless:   &headed,
			},
		},
	})

	badChromeEnv := append(append([]string(nil), env...), "CHROME_PATH=/nonexistent/chrome")
	cmd := execCommand(bin, badChromeEnv, "reload", "headed1")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if exitCode(err) != 1 || len(stdout) != 0 {
		t.Fatalf("headed preflight failure: code=%d stdout=%q stderr=%q", exitCode(err), stdout, stderr.String())
	}
	doc := readDoc(t, regPath)
	if len(doc.Instances) != 1 || doc.Instances[0].State != registry.StateRunning || doc.Instances[0].OwnerPID != sleeper.Process.Pid {
		t.Fatalf("running instance modified after preflight failure: %+v", doc.Instances)
	}

	// 2. Socket SESSION_CONFIG failure for session-backed instance leaves running instance untouched.
	// Use a short temp dir because Unix socket sun_path is capped at 108 bytes on Linux.
	headless := true
	shortState, err := os.MkdirTemp("", "sup-r")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(shortState) })
	shortEnv := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"XDG_STATE_HOME=" + shortState,
		"XDG_DATA_HOME=" + filepath.Join(shortState, "data"),
	}
	shortRegPath := filepath.Join(shortState, "supervisor", "instances.json")
	sockPath := filepath.Join(shortState, "supervisor", "sockets", "sess1.sock")
	if err := os.MkdirAll(filepath.Dir(sockPath), 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			_, _ = c.Write([]byte("ERR bad request\n"))
			_ = c.Close()
		}
	}()

	writeRegistry(t, shortRegPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			{
				ID:         "sess1",
				State:      registry.StateRunning,
				CreatedAt:  now,
				OwnerPID:   sleeper.Process.Pid,
				BrowserPID: sleeper.Process.Pid,
				ProfileDir: t.TempDir(),
				Headless:   &headless,
				Casino:     "onewin",
			},
		},
	})

	cmd2 := execCommand(bin, shortEnv, "reload", "sess1")
	stderr.Reset()
	cmd2.Stderr = &stderr
	stdout2, err2 := cmd2.Output()
	if exitCode(err2) != 1 || len(stdout2) != 0 {
		t.Fatalf("session config failure: code=%d stdout=%q stderr=%q", exitCode(err2), stdout2, stderr.String())
	}
	doc = readDoc(t, shortRegPath)
	if len(doc.Instances) != 1 || doc.Instances[0].State != registry.StateRunning || doc.Instances[0].OwnerPID != sleeper.Process.Pid {
		t.Fatalf("session instance modified after socket failure: %+v", doc.Instances)
	}
}

func TestReloadCASExclusionAndTOCTOU(t *testing.T) {
	bin := supervisorBin(t)
	now := time.Now().UTC()

	snap := session.Snapshot{
		HasSession: true,
		Casino:     "onewin",
		Game:       "aviator",
		Cookies:    []session.Cookie{{Name: "sid", Value: "secret-cas-token", Domain: "127.0.0.1", Path: "/"}},
		Prefs:      session.PlayPreferences{Game: "aviator", AutoCashout: 2.0, Strategy: "fivelow", BetAmount: 5},
	}
	encoded, err := session.EncodeSnapshot(snap)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name       string
		mutate     func(doc *registry.Document)
		stderrWant string
	}{
		{
			name: "toctou_betting",
			mutate: func(doc *registry.Document) {
				doc.Instances[0].ActivityState = "betting"
			},
			stderrWant: "activity state is betting",
		},
		{
			name: "concurrent_owner_changed",
			mutate: func(doc *registry.Document) {
				doc.Instances[0].OwnerPID = os.Getpid()
			},
			stderrWant: "instance changed while reloading",
		},
		{
			name: "concurrent_stopping",
			mutate: func(doc *registry.Document) {
				doc.Instances[0].State = registry.StateStopping
			},
			stderrWant: "instance not running:",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sleeper := exec.Command("sleep", "30")
			if err := sleeper.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = sleeper.Process.Kill(); _ = sleeper.Wait() })

			shortState, err := os.MkdirTemp("", "sup-cas")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(shortState) })
			shortEnv := []string{
				"PATH=" + os.Getenv("PATH"),
				"HOME=" + os.Getenv("HOME"),
				"XDG_STATE_HOME=" + shortState,
				"XDG_DATA_HOME=" + filepath.Join(shortState, "data"),
				"CHROME_PATH=/bin/true",
			}
			regPath := filepath.Join(shortState, "supervisor", "instances.json")
			sockPath := filepath.Join(shortState, "supervisor", "sockets", "cas1.sock")
			if err := os.MkdirAll(filepath.Dir(sockPath), 0o700); err != nil {
				t.Fatal(err)
			}
			headed := false
			writeRegistry(t, regPath, registry.Document{
				SchemaVersion: registry.SchemaVersionV2,
				Instances: []registry.Instance{
					{
						ID:            "cas1",
						State:         registry.StateRunning,
						CreatedAt:     now,
						OwnerPID:      sleeper.Process.Pid,
						BrowserPID:    sleeper.Process.Pid,
						ProfileDir:    t.TempDir(),
						Headless:      &headed,
						Casino:        "onewin",
						Strategy:      "fivelow",
						ActivityState: "waiting",
					},
				},
			})

			ln, err := net.Listen("unix", sockPath)
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			go func() {
				c, aerr := ln.Accept()
				if aerr != nil {
					return
				}
				defer c.Close()
				buf := make([]byte, 64)
				_, _ = c.Read(buf)
				store := registry.Store{Path: regPath}
				_ = store.Update(func(doc *registry.Document) error {
					tc.mutate(doc)
					return nil
				})
				_, _ = fmt.Fprintf(c, "OK %d\n", len(encoded))
				_, _ = c.Write(encoded)
			}()

			cmd := execCommand(bin, shortEnv, "reload", "cas1")
			var stderr strings.Builder
			cmd.Stderr = &stderr
			stdout, err := cmd.Output()
			if exitCode(err) != 1 || len(stdout) != 0 {
				t.Fatalf("%s: code=%d stdout=%q stderr=%q", tc.name, exitCode(err), stdout, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.stderrWant) {
				t.Fatalf("%s: stderr want %q, got %q", tc.name, tc.stderrWant, stderr.String())
			}
			if !proc.Alive(sleeper.Process.Pid) {
				t.Fatalf("%s: sleeper process was killed despite CAS refusal", tc.name)
			}
		})
	}
}

func TestReloadPostTeardownRollbackCleanup(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	env = append(env, "CHROME_PATH=/bin/true")
	now := time.Now().UTC()

	sleeper := exec.Command("sleep", "30")
	if err := sleeper.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sleeper.Process.Kill(); _ = sleeper.Wait() })

	profileDir := filepath.Join(t.TempDir(), "prof")
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Point LogPath at an existing directory so browser.LogFile(logPath) fails after teardown.
	badLogDir := t.TempDir()
	headed := false
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			{
				ID:         "rb1",
				State:      registry.StateRunning,
				CreatedAt:  now,
				OwnerPID:   sleeper.Process.Pid,
				BrowserPID: sleeper.Process.Pid,
				ProfileDir: profileDir,
				LogPath:    badLogDir,
				Headless:   &headed,
			},
		},
	})

	cmd := execCommand(bin, env, "reload", "rb1")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if exitCode(err) != 1 {
		t.Fatalf("expected exit 1, got %v (stderr=%q)", err, stderr.String())
	}
	if len(stdout) != 0 {
		t.Fatalf("expected empty stdout, got %q", stdout)
	}
	if !strings.Contains(stderr.String(), "reload failed: rb1") {
		t.Fatalf("expected reload failed message, got %q", stderr.String())
	}
	doc := readDoc(t, regPath)
	if len(doc.Instances) != 0 {
		t.Fatalf("expected rolled-back empty registry, got %+v", doc.Instances)
	}
	if _, statErr := os.Stat(profileDir); !os.IsNotExist(statErr) {
		t.Fatalf("expected profile dir %s to be cleaned up, statErr=%v", profileDir, statErr)
	}
}
