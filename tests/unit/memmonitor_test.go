package unit

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/registry"
	"github.com/cloudpayout/supervisor/internal/worker"
)

func seedMonitorStore(t *testing.T, inst registry.Instance) registry.Store {
	t.Helper()
	store := registry.Store{Path: filepath.Join(t.TempDir(), "instances.json")}
	if err := store.Update(func(doc *registry.Document) error {
		doc.SchemaVersion = registry.SchemaVersionV2
		doc.Instances = append(doc.Instances, inst)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestMemoryMonitorCoreThresholdAndGuards(t *testing.T) {
	now := time.Now().UTC()
	const mib = 1024 * 1024
	base := registry.Instance{
		ID:                     "mon1",
		State:                  registry.StateRunning,
		CreatedAt:              now,
		OwnerPID:               101,
		BrowserPID:             102,
		ProfileDir:             "/tmp/p",
		MemoryLimitBytes:       100 * mib,
		MemoryThresholdPercent: 80, // warn = 80 MiB
	}

	t.Run("below_threshold_noop", func(t *testing.T) {
		store := seedMonitorStore(t, base)
		triggered := 0
		mon := &worker.MemoryMonitor{
			Store:    store,
			ID:       "mon1",
			OwnerPID: 101,
			Sample:   func() (uint64, bool) { return 79 * mib, true },
			Trigger:  func(context.Context) error { triggered++; return nil },
		}
		if !mon.Evaluate(context.Background()) {
			t.Fatal("expected monitor to continue")
		}
		if triggered != 0 {
			t.Fatalf("expected 0 triggers, got %d", triggered)
		}
	})

	t.Run("exact_and_above_threshold_triggers", func(t *testing.T) {
		for _, rss := range []uint64{80 * mib, 95 * mib} {
			store := seedMonitorStore(t, base)
			triggered := 0
			var notices []string
			mon := &worker.MemoryMonitor{
				Store:     store,
				ID:        "mon1",
				OwnerPID:  101,
				Cooldown:  registry.AutoReloadCooldown,
				Sample:    func() (uint64, bool) { return rss, true },
				Trigger:   func(context.Context) error { triggered++; return nil },
				Now:       func() time.Time { return now },
				LogNotice: func(msg string) { notices = append(notices, msg) },
			}
			if !mon.Evaluate(context.Background()) {
				t.Fatal("expected monitor to continue")
			}
			if triggered != 1 {
				t.Fatalf("rss=%d: expected 1 trigger, got %d", rss, triggered)
			}
			if len(notices) != 1 || !strings.Contains(notices[0], "auto-reload triggered:") {
				t.Fatalf("unexpected notices: %v", notices)
			}
		}
	})

	t.Run("unavailable_metrics_skipped", func(t *testing.T) {
		store := seedMonitorStore(t, base)
		triggered := 0
		mon := &worker.MemoryMonitor{
			Store:    store,
			ID:       "mon1",
			OwnerPID: 101,
			Sample:   func() (uint64, bool) { return 0, false },
			Trigger:  func(context.Context) error { triggered++; return nil },
		}
		if !mon.Evaluate(context.Background()) {
			t.Fatal("expected monitor to continue on unavailable metrics")
		}
		if triggered != 0 {
			t.Fatalf("expected 0 triggers, got %d", triggered)
		}
	})

	t.Run("unlimited_and_owner_mismatch_and_non_running_stop", func(t *testing.T) {
		unlim := base
		unlim.MemoryLimitBytes = 0
		storeUnlim := seedMonitorStore(t, unlim)
		monUnlim := &worker.MemoryMonitor{
			Store:    storeUnlim,
			ID:       "mon1",
			OwnerPID: 101,
			Sample:   func() (uint64, bool) { return 999 * mib, true },
		}
		if monUnlim.Evaluate(context.Background()) {
			t.Fatal("expected unlimited instance monitor to stop")
		}

		storeMismatch := seedMonitorStore(t, base)
		monMismatch := &worker.MemoryMonitor{
			Store:    storeMismatch,
			ID:       "mon1",
			OwnerPID: 999,
			Sample:   func() (uint64, bool) { return 999 * mib, true },
		}
		if monMismatch.Evaluate(context.Background()) {
			t.Fatal("expected owner mismatch monitor to stop")
		}

		stopping := base
		stopping.State = registry.StateStopping
		storeStop := seedMonitorStore(t, stopping)
		monStop := &worker.MemoryMonitor{
			Store:    storeStop,
			ID:       "mon1",
			OwnerPID: 101,
			Sample:   func() (uint64, bool) { return 999 * mib, true },
		}
		if monStop.Evaluate(context.Background()) {
			t.Fatal("expected non-running monitor to stop")
		}
	})
}

func TestMemoryMonitorDeferralWakeupAndCooldown(t *testing.T) {
	now := time.Now().UTC()
	const mib = 1024 * 1024
	inst := registry.Instance{
		ID:                     "mon2",
		State:                  registry.StateRunning,
		CreatedAt:              now,
		OwnerPID:               201,
		BrowserPID:             202,
		ProfileDir:             "/tmp/p2",
		MemoryLimitBytes:       100 * mib,
		MemoryThresholdPercent: 80,
		ActivityState:          "careful",
	}
	store := seedMonitorStore(t, inst)

	rss := uint64(200 * mib) // 200% of limit while careful/betting -> must still defer
	triggered := make(chan struct{}, 4)
	var notices []string
	stateCh := make(chan struct{}, 1)
	curTime := now

	mon := &worker.MemoryMonitor{
		Store:        store,
		ID:           "mon2",
		OwnerPID:     201,
		PollInterval: time.Hour, // rely on StateChanged for wakeup test
		Cooldown:     registry.AutoReloadCooldown,
		StateChanged: stateCh,
		Sample:       func() (uint64, bool) { return rss, true },
		Trigger:      func(context.Context) error { triggered <- struct{}{}; return nil },
		Now:          func() time.Time { return curTime },
		LogNotice:    func(msg string) { notices = append(notices, msg) },
	}

	// Repeated careful evaluations log deferral only once and never trigger.
	mon.Evaluate(context.Background())
	mon.Evaluate(context.Background())
	if len(triggered) != 0 {
		t.Fatal("must not trigger while careful")
	}
	if len(notices) != 1 || !strings.Contains(notices[0], "auto-reload deferred:") || !strings.Contains(notices[0], "careful") {
		t.Fatalf("unexpected careful notices: %v", notices)
	}

	// Transition to betting logs once for the new state and still does not trigger.
	_ = store.Update(func(doc *registry.Document) error {
		doc.Instances[0].ActivityState = "betting"
		return nil
	})
	mon.Evaluate(context.Background())
	if len(triggered) != 0 {
		t.Fatal("must not trigger while betting")
	}
	if len(notices) != 2 || !strings.Contains(notices[1], "betting") {
		t.Fatalf("expected betting deferral notice, got %v", notices)
	}

	// If RSS drops below threshold before returning to waiting, deferral clears without reload.
	rss = 50 * mib
	mon.Evaluate(context.Background())
	if len(triggered) != 0 {
		t.Fatal("must not trigger when RSS dropped below threshold")
	}
	if len(notices) != 3 || !strings.Contains(notices[2], "auto-reload deferral cleared:") {
		t.Fatalf("expected deferral cleared notice, got %v", notices)
	}

	// Drive back into careful over threshold, then wake via StateChanged on transition to waiting.
	rss = 90 * mib
	_ = store.Update(func(doc *registry.Document) error {
		doc.Instances[0].ActivityState = "careful"
		return nil
	})
	mon.Evaluate(context.Background())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		mon.Run(ctx)
	}()

	_ = store.Update(func(doc *registry.Document) error {
		doc.Instances[0].ActivityState = "waiting"
		return nil
	})
	stateCh <- struct{}{}

	select {
	case <-triggered:
	case <-time.After(2 * time.Second):
		t.Fatal("expected immediate auto-reload wakeup on transition to waiting")
	}
	cancel()
	<-done

	// Cooldown enforcement: LastAutoReloadAt = curTime -> no trigger for 59s, triggers at 60s.
	_ = store.Update(func(doc *registry.Document) error {
		ts := curTime
		doc.Instances[0].LastAutoReloadAt = &ts
		return nil
	})
	curTime = now.Add(59 * time.Second)
	mon.Evaluate(context.Background())
	if len(triggered) != 0 {
		t.Fatal("must not trigger inside 60s cooldown")
	}
	curTime = now.Add(60 * time.Second)
	mon.Evaluate(context.Background())
	if len(triggered) != 1 {
		t.Fatal("expected trigger once 60s cooldown elapsed")
	}
}

func TestMemoryMonitorTriggerBackoff(t *testing.T) {
	now := time.Now().UTC()
	const mib = 1024 * 1024
	store := seedMonitorStore(t, registry.Instance{
		ID:                     "bo1",
		State:                  registry.StateRunning,
		CreatedAt:              now,
		OwnerPID:               301,
		BrowserPID:             302,
		ProfileDir:             "/tmp/bo",
		MemoryLimitBytes:       100 * mib,
		MemoryThresholdPercent: 80,
	})

	curTime := now
	triggered := 0
	var notices []string
	mon := &worker.MemoryMonitor{
		Store:          store,
		ID:             "bo1",
		OwnerPID:       301,
		TriggerBackoff: 10 * time.Second,
		Sample:         func() (uint64, bool) { return 90 * mib, true },
		Trigger:        func(context.Context) error { triggered++; return nil },
		Now:            func() time.Time { return curTime },
		LogNotice:      func(msg string) { notices = append(notices, msg) },
	}

	mon.Evaluate(context.Background())
	curTime = now.Add(2 * time.Second)
	mon.Evaluate(context.Background())
	curTime = now.Add(9 * time.Second)
	mon.Evaluate(context.Background())
	if triggered != 1 || len(notices) != 1 {
		t.Fatalf("expected 1 trigger/notice during backoff, got triggered=%d notices=%d", triggered, len(notices))
	}

	// After backoff elapses (e.g., if pre-teardown failed leaving old worker alive), retry occurs.
	curTime = now.Add(10 * time.Second)
	mon.Evaluate(context.Background())
	if triggered != 2 || len(notices) != 2 {
		t.Fatalf("expected retry trigger after backoff elapsed, got triggered=%d notices=%d", triggered, len(notices))
	}
}
