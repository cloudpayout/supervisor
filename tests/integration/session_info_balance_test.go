package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/registry"
	"github.com/cloudpayout/supervisor/internal/worker"
)

func startMockBalanceSocket(t *testing.T, regPath, id string, handler func(context.Context) ([]byte, error)) *atomic.Int32 {
	t.Helper()
	sockPath := filepath.Join(filepath.Dir(regPath), "sockets", id+".sock")
	var calls atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- worker.ServeCapture(ctx, sockPath, worker.CaptureHandlers{
			Balance: func(c context.Context) ([]byte, error) {
				calls.Add(1)
				return handler(c)
			},
		})
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("unix", sockPath, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return &calls
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("mock socket %s did not listen", sockPath)
	return &calls
}

func TestSessionInfoBalanceLiveUpdatesAndZero(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	when := time.Now().UTC()
	pid := os.Getpid()
	const id = "ow-live"
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: 1,
		Instances: []registry.Instance{{
			ID:         id,
			State:      registry.StateRunning,
			CreatedAt:  when,
			ProfileDir: t.TempDir(),
			OwnerPID:   pid,
			BrowserPID: pid,
			Casino:     "onewin",
			Entry:      "ready",
			Strategy:   "threelow",
		}},
	})

	var current atomic.Value
	current.Store("150.25 USD")
	calls := startMockBalanceSocket(t, regPath, id, func(context.Context) ([]byte, error) {
		return json.Marshal(map[string]string{"balance": current.Load().(string)})
	})

	wantPrefix := "casino: onewin\ngame: aviator\nstrategy: threelow\ndate: " + when.Format("2006-01-02 15:04") + "\nstate: null\n"

	stdout, stderr, code := runSessionInfo(t, bin, env, id)
	if code != 0 || stderr != "" {
		t.Fatalf("first exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	if stdout != wantPrefix+"balance: 150.25 USD\n" {
		t.Fatalf("first stdout %q", stdout)
	}

	// Simulate balance change after completed rounds.
	current.Store("175.00 USD")
	stdout, stderr, code = runSessionInfo(t, bin, env, id)
	if code != 0 || stderr != "" {
		t.Fatalf("second exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	if stdout != wantPrefix+"balance: 175.00 USD\n" {
		t.Fatalf("second stdout %q", stdout)
	}

	// Zero balance must never be coerced to null (FR-007).
	current.Store("0.00 USD")
	stdout, stderr, code = runSessionInfo(t, bin, env, id)
	if code != 0 || stderr != "" {
		t.Fatalf("zero exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	if stdout != wantPrefix+"balance: 0.00 USD\n" {
		t.Fatalf("zero stdout %q", stdout)
	}

	if calls.Load() != 3 {
		t.Fatalf("expected 3 socket calls, got %d", calls.Load())
	}
}

func TestSessionInfoBalanceBrazinoReadyAndUpdates(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	when := time.Now().UTC()
	pid := os.Getpid()
	const id = "braz-live"
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: 1,
		Instances: []registry.Instance{{
			ID:            id,
			State:         registry.StateRunning,
			CreatedAt:     when,
			ProfileDir:    t.TempDir(),
			OwnerPID:      pid,
			BrowserPID:    pid,
			Casino:        "brazino",
			Entry:         "ready",
			Strategy:      "fivelow",
			ActivityState: "waiting",
		}},
	})

	var current atomic.Value
	current.Store("150.25 MXN")
	calls := startMockBalanceSocket(t, regPath, id, func(context.Context) ([]byte, error) {
		return json.Marshal(map[string]string{"balance": current.Load().(string)})
	})

	wantPrefix := "casino: brazino\ngame: aviator\nstrategy: fivelow\ndate: " + when.Format("2006-01-02 15:04") + "\nstate: waiting\n"

	stdout, stderr, code := runSessionInfo(t, bin, env, id)
	if code != 0 || stderr != "" || stdout != wantPrefix+"balance: 150.25 MXN\n" {
		t.Fatalf("first code=%d stderr=%q stdout=%q", code, stderr, stdout)
	}

	current.Store("0.00 MXN")
	stdout, stderr, code = runSessionInfo(t, bin, env, id)
	if code != 0 || stderr != "" || stdout != wantPrefix+"balance: 0.00 MXN\n" {
		t.Fatalf("zero code=%d stderr=%q stdout=%q", code, stderr, stdout)
	}

	if calls.Load() != 2 {
		t.Fatalf("expected 2 socket calls, got %d", calls.Load())
	}
}

func TestSessionInfoBalanceIneligibleSkipsSocket(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	when := time.Now().UTC()
	pid := os.Getpid()

	instances := []registry.Instance{
		{ID: "blank-run", State: registry.StateRunning, CreatedAt: when, ProfileDir: t.TempDir(), OwnerPID: pid, BrowserPID: pid},
		{ID: "braz-start", State: registry.StateStarting, CreatedAt: when, ProfileDir: t.TempDir(), Casino: "brazino"},
		{ID: "braz-enter", State: registry.StateRunning, CreatedAt: when, ProfileDir: t.TempDir(), OwnerPID: pid, BrowserPID: pid, Casino: "brazino", Entry: "entering"},
		{ID: "ow-start", State: registry.StateStarting, CreatedAt: when, ProfileDir: t.TempDir(), Casino: "onewin"},
		{ID: "ow-enter", State: registry.StateRunning, CreatedAt: when, ProfileDir: t.TempDir(), OwnerPID: pid, BrowserPID: pid, Casino: "onewin", Entry: "entering"},
		{ID: "ow-stopping", State: registry.StateStopping, CreatedAt: when, ProfileDir: t.TempDir(), OwnerPID: pid, BrowserPID: pid, Casino: "onewin", Entry: "ready"},
		{ID: "ow-stopped", State: registry.StateStopped, CreatedAt: when, ProfileDir: t.TempDir(), OwnerPID: pid, BrowserPID: pid, Casino: "onewin", Entry: "ready"},
	}
	writeRegistry(t, regPath, registry.Document{SchemaVersion: 1, Instances: instances})

	var totalCalls atomic.Int32
	for _, inst := range instances {
		c := startMockBalanceSocket(t, regPath, inst.ID, func(context.Context) ([]byte, error) {
			totalCalls.Add(1)
			return []byte(`{"balance":"999.00 USD"}`), nil
		})
		_ = c
	}

	for _, inst := range instances {
		stdout, stderr, code := runSessionInfo(t, bin, env, inst.ID)
		if code != 0 || stderr != "" {
			t.Fatalf("%s exit %d stderr %q stdout %q", inst.ID, code, stderr, stdout)
		}
		if !strings.HasSuffix(stdout, "\nbalance: null\n") {
			t.Fatalf("%s expected balance: null, got %q", inst.ID, stdout)
		}
	}
	if totalCalls.Load() != 0 {
		t.Fatalf("ineligible states dialed socket %d times", totalCalls.Load())
	}
}

func TestSessionInfoBalanceFallback(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	when := time.Now().UTC()
	pid := os.Getpid()
	secretProfile := filepath.Join(t.TempDir(), "super-secret-profile-dir")

	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: 1,
		Instances: []registry.Instance{
			{ID: "ow-err", State: registry.StateRunning, CreatedAt: when, ProfileDir: secretProfile, OwnerPID: pid, BrowserPID: pid, Casino: "onewin", Entry: "ready"},
			{ID: "ow-empty", State: registry.StateRunning, CreatedAt: when, ProfileDir: secretProfile, OwnerPID: pid, BrowserPID: pid, Casino: "onewin", Entry: "ready"},
			{ID: "ow-badjson", State: registry.StateRunning, CreatedAt: when, ProfileDir: secretProfile, OwnerPID: pid, BrowserPID: pid, Casino: "onewin", Entry: "ready"},
			{ID: "ow-nosock", State: registry.StateRunning, CreatedAt: when, ProfileDir: secretProfile, OwnerPID: pid, BrowserPID: pid, Casino: "onewin", Entry: "ready"},
			{ID: "ow-timeout", State: registry.StateRunning, CreatedAt: when, ProfileDir: secretProfile, OwnerPID: pid, BrowserPID: pid, Casino: "onewin", Entry: "ready"},
		},
	})

	startMockBalanceSocket(t, regPath, "ow-err", func(context.Context) ([]byte, error) {
		return nil, fmt.Errorf("balance unavailable")
	})
	startMockBalanceSocket(t, regPath, "ow-empty", func(context.Context) ([]byte, error) {
		return []byte(`{"balance":"   "}`), nil
	})
	startMockBalanceSocket(t, regPath, "ow-badjson", func(context.Context) ([]byte, error) {
		return []byte(`{not-json`), nil
	})
	startMockBalanceSocket(t, regPath, "ow-timeout", func(ctx context.Context) ([]byte, error) {
		select {
		case <-ctx.Done():
		case <-time.After(13 * time.Second):
		}
		return nil, fmt.Errorf("timeout")
	})

	for _, id := range []string{"ow-err", "ow-empty", "ow-badjson", "ow-nosock"} {
		stdout, stderr, code := runSessionInfo(t, bin, env, id)
		if code != 0 || stderr != "" {
			t.Fatalf("%s exit %d stderr %q stdout %q", id, code, stderr, stdout)
		}
		if !strings.HasSuffix(stdout, "\nbalance: null\n") {
			t.Fatalf("%s expected balance: null, got %q", id, stdout)
		}
		if strings.Contains(stdout, secretProfile) || strings.Contains(stderr, secretProfile) {
			t.Fatalf("%s leaked profile path", id)
		}
	}

	start := time.Now()
	stdout, stderr, code := runSessionInfo(t, bin, env, "ow-timeout")
	elapsed := time.Since(start)
	if code != 0 || stderr != "" {
		t.Fatalf("ow-timeout exit %d stderr %q stdout %q", code, stderr, stdout)
	}
	if !strings.HasSuffix(stdout, "\nbalance: null\n") {
		t.Fatalf("ow-timeout expected balance: null, got %q", stdout)
	}
	if elapsed > 15*time.Second {
		t.Fatalf("ow-timeout exceeded 15s bound: %v", elapsed)
	}

	// Refusal and secret redaction regression checks (FR-011, FR-012).
	for _, args := range [][]string{
		{"session", "info"},
		{"session", "info", "ow-err", "extra"},
		{"session", "info", "   "},
	} {
		out, errb, rc := runSupervisor(t, bin, env, args...)
		if rc != 2 || out != "" || errb == "" {
			t.Fatalf("usage %v rc=%d out=%q err=%q", args, rc, out, errb)
		}
		if strings.Contains(out, secretProfile) || strings.Contains(errb, secretProfile) {
			t.Fatalf("usage %v leaked profile path", args)
		}
	}
	out, errb, rc := runSupervisor(t, bin, env, "session", "info", "unknown-balance-id")
	if rc != 1 || out != "" || !strings.Contains(errb, "instance not found: unknown-balance-id") {
		t.Fatalf("unknown rc=%d out=%q err=%q", rc, out, errb)
	}
}
