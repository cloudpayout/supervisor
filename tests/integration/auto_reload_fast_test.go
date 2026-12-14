package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/proc"
	"github.com/cloudpayout/supervisor/internal/registry"
	"github.com/cloudpayout/supervisor/internal/session"
	"github.com/cloudpayout/supervisor/internal/worker"
)

func TestWorkerAutoReloadNoOpsAndRefusals(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	now := time.Now().UTC()

	// Unknown ID is a benign no-op (exit 0, empty stdout/stderr).
	cmd := execCommand(bin, env, "worker", "auto-reload", "--id", "missing", "--owner-pid", "12345")
	out, err := cmd.CombinedOutput()
	if err != nil || len(out) != 0 {
		t.Fatalf("missing ID auto-reload: err=%v out=%q", err, out)
	}

	live := exec.Command("sleep", "30")
	if err := live.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = live.Process.Kill(); _ = live.Wait() })
	livePID := live.Process.Pid

	recent := now.Add(-10 * time.Second)
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			{ID: "starting1", State: registry.StateStarting, CreatedAt: now, ProfileDir: t.TempDir(), MemoryLimitBytes: 1024, MemoryThresholdPercent: 100},
			{ID: "unlim1", State: registry.StateRunning, CreatedAt: now, OwnerPID: livePID, BrowserPID: livePID, ProfileDir: t.TempDir()},
			{ID: "careful1", State: registry.StateRunning, CreatedAt: now, OwnerPID: livePID, BrowserPID: livePID, ProfileDir: t.TempDir(), ActivityState: "careful", MemoryLimitBytes: 1024, MemoryThresholdPercent: 100},
			{ID: "betting1", State: registry.StateRunning, CreatedAt: now, OwnerPID: livePID, BrowserPID: livePID, ProfileDir: t.TempDir(), ActivityState: "betting", MemoryLimitBytes: 1024, MemoryThresholdPercent: 100},
			{ID: "cool1", State: registry.StateRunning, CreatedAt: now, LastAutoReloadAt: &recent, OwnerPID: livePID, BrowserPID: livePID, ProfileDir: t.TempDir(), MemoryLimitBytes: 1024, MemoryThresholdPercent: 100},
			{ID: "owner1", State: registry.StateRunning, CreatedAt: now, OwnerPID: livePID, BrowserPID: livePID, ProfileDir: t.TempDir(), MemoryLimitBytes: 1024, MemoryThresholdPercent: 100},
		},
	})

	cases := [][]string{
		{"worker", "auto-reload", "--id", "starting1", "--owner-pid", "0"},
		{"worker", "auto-reload", "--id", "unlim1", "--owner-pid", itoa(livePID)},
		{"worker", "auto-reload", "--id", "careful1", "--owner-pid", itoa(livePID)},
		{"worker", "auto-reload", "--id", "betting1", "--owner-pid", itoa(livePID)},
		{"worker", "auto-reload", "--id", "cool1", "--owner-pid", itoa(livePID)},
		{"worker", "auto-reload", "--id", "owner1", "--owner-pid", itoa(livePID + 1)},
	}
	for _, args := range cases {
		c := execCommand(bin, env, args...)
		out, err := c.CombinedOutput()
		if err != nil || len(out) != 0 {
			t.Fatalf("%v: expected benign no-op, got err=%v out=%q", args, err, out)
		}
	}
	if !proc.Alive(livePID) {
		t.Fatal("benign no-op cases must not terminate live process")
	}
}

func TestWorkerAutoReloadPreTeardownFailureLogsAndPreservesInstance(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	now := time.Now().UTC()

	live := exec.Command("sleep", "30")
	if err := live.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = live.Process.Kill(); _ = live.Wait() })
	livePID := live.Process.Pid

	logPath := filepath.Join(t.TempDir(), "inst.log")
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			{
				ID:                     "pre1",
				State:                  registry.StateRunning,
				CreatedAt:              now,
				OwnerPID:               livePID,
				BrowserPID:             livePID,
				ProfileDir:             t.TempDir(),
				LogPath:                logPath,
				Casino:                 "onewin", // no capture socket exists -> SESSION_CONFIG fails pre-teardown
				MemoryLimitBytes:       1024,
				MemoryThresholdPercent: 100,
			},
		},
	})

	cmd := execCommand(bin, env, "worker", "auto-reload", "--id", "pre1", "--owner-pid", itoa(livePID))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err == nil {
		t.Fatal("expected pre-teardown failure")
	}
	if len(stdout) != 0 {
		t.Fatalf("expected empty stdout on error, got %q", stdout)
	}
	if !proc.Alive(livePID) {
		t.Fatal("pre-teardown failure must leave running instance alive")
	}
	doc := readDoc(t, regPath)
	if len(doc.Instances) != 1 || doc.Instances[0].State != registry.StateRunning {
		t.Fatalf("expected registry row untouched, got %+v", doc.Instances)
	}
	logRaw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("expected log file written: %v", err)
	}
	if !strings.Contains(string(logRaw), "auto-reload failed before teardown:") {
		t.Fatalf("unexpected log contents: %s", logRaw)
	}
}

func TestWorkerAutoReloadPostTeardownRollbackAndSecretHygiene(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	env = append(env, "CHROME_PATH=/bin/true")
	now := time.Now().UTC()
	headed := false

	// Use a dedicated child process as the old worker so teardown terminates it cleanly.
	oldProc := exec.Command("sleep", "30")
	if err := oldProc.Start(); err != nil {
		t.Fatal(err)
	}
	oldPID := oldProc.Process.Pid

	// Make ProfileDir a file-backed parent path that fails EnsureDirs (cannot mkdir under a regular file).
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	badProfile := filepath.Join(blocker, "profile")
	logPath := filepath.Join(t.TempDir(), "rollback.log")

	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			{
				ID:                     "post1",
				State:                  registry.StateRunning,
				CreatedAt:              now,
				OwnerPID:               oldPID,
				BrowserPID:             oldPID,
				ProfileDir:             badProfile,
				LogPath:                logPath,
				Headless:               &headed,
				MemoryLimitBytes:       1024,
				MemoryThresholdPercent: 100,
			},
		},
	})

	cmd := execCommand(bin, env, "worker", "auto-reload", "--id", "post1", "--owner-pid", itoa(oldPID))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	_ = oldProc.Wait()
	if err == nil {
		t.Fatal("expected post-teardown failure")
	}
	if len(stdout) != 0 {
		t.Fatalf("expected empty stdout, got %q", stdout)
	}
	doc := readDoc(t, regPath)
	if len(doc.Instances) != 0 {
		t.Fatalf("expected rollback to remove ghost row, got %+v", doc.Instances)
	}
	logRaw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(logRaw), "auto-reload failed after teardown:") {
		t.Fatalf("expected post-teardown error log, got %s", logRaw)
	}
}

func TestStatusNoteValuesForAutoReloadStates(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	now := time.Now().UTC()

	live := exec.Command("sleep", "30")
	if err := live.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = live.Process.Kill(); _ = live.Wait() })
	pid := live.Process.Pid

	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			// Below threshold: 1 GiB limit >> sleep RSS (~2 MiB) -> NOTE ""
			{ID: "under1", State: registry.StateRunning, CreatedAt: now, OwnerPID: pid, BrowserPID: pid, ProfileDir: t.TempDir(), MemoryLimitBytes: 1024 * 1024 * 1024, MemoryThresholdPercent: 100, ActivityState: "waiting"},
			// Over threshold in waiting (e.g. during 60s cooldown) -> NOTE "threshold exceeded"
			{ID: "cool1", State: registry.StateRunning, CreatedAt: now, OwnerPID: pid, BrowserPID: pid, ProfileDir: t.TempDir(), MemoryLimitBytes: 1024, MemoryThresholdPercent: 100, ActivityState: "waiting"},
			// Over threshold in careful -> NOTE "threshold exceeded (reload pending)"
			{ID: "careful1", State: registry.StateRunning, CreatedAt: now, OwnerPID: pid, BrowserPID: pid, ProfileDir: t.TempDir(), MemoryLimitBytes: 1024, MemoryThresholdPercent: 100, ActivityState: "careful"},
			// Over threshold in betting -> NOTE "threshold exceeded (reload pending)"
			{ID: "betting1", State: registry.StateRunning, CreatedAt: now, OwnerPID: pid, BrowserPID: pid, ProfileDir: t.TempDir(), MemoryLimitBytes: 1024, MemoryThresholdPercent: 100, ActivityState: "betting"},
		},
	})

	out := runStatusOnce(t, bin, env)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	byID := map[string]string{}
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) > 0 {
			byID[fields[0]] = line
		}
	}
	if strings.Contains(byID["under1"], "threshold exceeded") {
		t.Fatalf("under1 should have empty NOTE, got %q", byID["under1"])
	}
	if !strings.Contains(byID["cool1"], "threshold exceeded") || strings.Contains(byID["cool1"], "reload pending") {
		t.Fatalf("cool1 should show threshold exceeded only, got %q", byID["cool1"])
	}
	if !strings.Contains(byID["careful1"], "threshold exceeded (reload pending)") {
		t.Fatalf("careful1 should show reload pending, got %q", byID["careful1"])
	}
	if !strings.Contains(byID["betting1"], "threshold exceeded (reload pending)") {
		t.Fatalf("betting1 should show reload pending, got %q", byID["betting1"])
	}
}

func TestWorkerAutoReloadConcurrentStopAbortsWithoutResurrection(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	env = append(env, "CHROME_PATH=/bin/true")
	now := time.Now().UTC()
	headed := false

	// Old process delays exit briefly on SIGTERM so the test can simulate concurrent `supervisor stop`
	// removing the StateStopping registry row while teardown is in progress.
	oldProc := exec.Command("sh", "-c", `trap "sleep 0.3; exit 0" TERM; while :; do sleep 0.1; done`)
	if err := oldProc.Start(); err != nil {
		t.Fatal(err)
	}
	oldPID := oldProc.Process.Pid
	t.Cleanup(func() { _ = oldProc.Process.Kill(); _ = oldProc.Wait() })

	logPath := filepath.Join(t.TempDir(), "abort.log")
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			{
				ID:                     "abort1",
				State:                  registry.StateRunning,
				CreatedAt:              now,
				OwnerPID:               oldPID,
				BrowserPID:             oldPID,
				ProfileDir:             t.TempDir(),
				LogPath:                logPath,
				Headless:               &headed,
				MemoryLimitBytes:       1024,
				MemoryThresholdPercent: 100,
			},
		},
	})

	stopDone := make(chan struct{})
	go func() {
		defer close(stopDone)
		store := registry.Store{Path: regPath}
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			removed := false
			_ = store.Update(func(doc *registry.Document) error {
				if i := doc.Find("abort1"); i >= 0 && doc.Instances[i].State == registry.StateStopping {
					doc.Instances = append(doc.Instances[:i], doc.Instances[i+1:]...)
					removed = true
				}
				return nil
			})
			if removed {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	cmd := execCommand(bin, env, "worker", "auto-reload", "--id", "abort1", "--owner-pid", itoa(oldPID))
	out, err := cmd.CombinedOutput()
	<-stopDone
	if err != nil || len(out) != 0 {
		t.Fatalf("expected clean concurrent-stop abort (exit 0, empty output), got err=%v out=%q", err, out)
	}
	doc := readDoc(t, regPath)
	if len(doc.Instances) != 0 {
		t.Fatalf("concurrently stopped instance was resurrected: %+v", doc.Instances)
	}
	logRaw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(logRaw), "auto-reload aborted: instance stopped concurrently") {
		t.Fatalf("expected concurrent-stop abort notice in log, got %s", logRaw)
	}
}

func TestWorkerAutoReloadSecretHygieneWithSessionSocket(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	env = append(env, "CHROME_PATH=/bin/true")
	now := time.Now().UTC()
	headed := false

	const secret = "super-secret-auto-reload-cookie-999"

	// 1. Session mismatch pre-teardown path: socket returns brazino while instance is onewin.
	live := exec.Command("sleep", "30")
	if err := live.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = live.Process.Kill(); _ = live.Wait() })
	livePID := live.Process.Pid

	sock1 := filepath.Join(filepath.Dir(regPath), "sockets", "sec1.sock")
	ctx1, cancel1 := context.WithCancel(context.Background())
	defer cancel1()
	go func() {
		_ = worker.ServeCapture(ctx1, sock1, worker.CaptureHandlers{
			SessionConfig: func() ([]byte, error) {
				return session.EncodeSnapshot(session.Snapshot{
					HasSession: true,
					Casino:     "brazino",
					Cookies:    []session.Cookie{{Name: "sid", Value: secret, Domain: "127.0.0.1", Path: "/"}},
				})
			},
		})
	}()
	for i := 0; i < 50; i++ {
		if _, err := os.Stat(sock1); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	logPath1 := filepath.Join(t.TempDir(), "sec1.log")
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			{
				ID:                     "sec1",
				State:                  registry.StateRunning,
				CreatedAt:              now,
				OwnerPID:               livePID,
				BrowserPID:             livePID,
				ProfileDir:             t.TempDir(),
				LogPath:                logPath1,
				Headless:               &headed,
				Casino:                 "onewin",
				MemoryLimitBytes:       1024,
				MemoryThresholdPercent: 100,
			},
		},
	})

	cmd1 := execCommand(bin, env, "worker", "auto-reload", "--id", "sec1", "--owner-pid", itoa(livePID))
	var stderr1 strings.Builder
	cmd1.Stderr = &stderr1
	stdout1, err1 := cmd1.Output()
	cancel1()
	if err1 == nil || len(stdout1) != 0 {
		t.Fatalf("expected session mismatch failure with empty stdout, got err=%v out=%q", err1, stdout1)
	}

	// 2. Post-teardown rollback path with valid onewin snapshot containing cookie secret.
	oldProc := exec.Command("sleep", "30")
	if err := oldProc.Start(); err != nil {
		t.Fatal(err)
	}
	oldPID := oldProc.Process.Pid

	sock2 := filepath.Join(filepath.Dir(regPath), "sockets", "sec2.sock")
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	go func() {
		_ = worker.ServeCapture(ctx2, sock2, worker.CaptureHandlers{
			SessionConfig: func() ([]byte, error) {
				return session.EncodeSnapshot(session.Snapshot{
					HasSession: true,
					Casino:     "onewin",
					Cookies:    []session.Cookie{{Name: "sid", Value: secret, Domain: "127.0.0.1", Path: "/"}},
				})
			},
		})
	}()
	for i := 0; i < 50; i++ {
		if _, err := os.Stat(sock2); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	logPath2 := filepath.Join(t.TempDir(), "sec2.log")
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			{
				ID:                     "sec2",
				State:                  registry.StateRunning,
				CreatedAt:              now,
				OwnerPID:               oldPID,
				BrowserPID:             oldPID,
				ProfileDir:             filepath.Join(blocker, "profile"),
				LogPath:                logPath2,
				Headless:               &headed,
				Casino:                 "onewin",
				MemoryLimitBytes:       1024,
				MemoryThresholdPercent: 100,
			},
		},
	})

	cmd2 := execCommand(bin, env, "worker", "auto-reload", "--id", "sec2", "--owner-pid", itoa(oldPID))
	var stderr2 strings.Builder
	cmd2.Stderr = &stderr2
	stdout2, err2 := cmd2.Output()
	_ = oldProc.Wait()
	cancel2()
	if err2 == nil || len(stdout2) != 0 {
		t.Fatalf("expected post-teardown failure with empty stdout, got err=%v out=%q", err2, stdout2)
	}

	for name, blob := range map[string]string{
		"stdout1": string(stdout1),
		"stderr1": stderr1.String(),
		"stdout2": string(stdout2),
		"stderr2": stderr2.String(),
	} {
		if strings.Contains(blob, secret) {
			t.Fatalf("%s leaked cookie secret", name)
		}
	}
	for _, p := range []string{logPath1, logPath2, regPath} {
		raw, rerr := os.ReadFile(p)
		if rerr == nil && strings.Contains(string(raw), secret) {
			t.Fatalf("file %s leaked cookie secret", p)
		}
	}
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
