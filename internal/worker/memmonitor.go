package worker

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"github.com/cloudpayout/supervisor/internal/memlimit"
	"github.com/cloudpayout/supervisor/internal/registry"
)

const (
	defaultMemoryPollInterval = 2 * time.Second
	defaultTriggerBackoff     = 15 * time.Second
)

// EffectivePollInterval returns the background memory polling interval, honoring
// SUPERVISOR_MEMORY_POLL_INTERVAL for deterministic tests.
func EffectivePollInterval() time.Duration {
	if raw := os.Getenv("SUPERVISOR_MEMORY_POLL_INTERVAL"); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			return d
		}
	}
	return defaultMemoryPollInterval
}

// EffectiveAutoReloadCooldown returns the minimum cooldown between automatic reloads,
// honoring SUPERVISOR_AUTO_RELOAD_COOLDOWN for deterministic tests.
func EffectiveAutoReloadCooldown() time.Duration {
	if raw := os.Getenv("SUPERVISOR_AUTO_RELOAD_COOLDOWN"); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d >= 0 {
			return d
		}
	}
	return registry.AutoReloadCooldown
}

// MemoryMonitor periodically evaluates one running instance's aggregated RAM against
// its configured threshold and triggers a detached automatic reload when eligible.
type MemoryMonitor struct {
	Store          registry.Store
	ID             string
	OwnerPID       int
	PollInterval   time.Duration
	Cooldown       time.Duration
	TriggerBackoff time.Duration
	StateChanged   <-chan struct{}
	Sample         func() (uint64, bool)
	Trigger        func(context.Context) error
	Now            func() time.Time
	LogNotice      func(string)
	LogError       func(string)

	deferred      bool
	deferredState string
	lastTrigger   time.Time
}

// Run polls memory and wakes on StateChanged until ctx is canceled or the instance is no longer owned/running.
func (m *MemoryMonitor) Run(ctx context.Context) {
	ticker := time.NewTicker(m.pollInterval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !m.Evaluate(ctx) {
				return
			}
		case <-m.StateChanged:
			if !m.Evaluate(ctx) {
				return
			}
		}
	}
}

// Evaluate performs one monitoring cycle. It returns false when monitoring should stop.
func (m *MemoryMonitor) Evaluate(ctx context.Context) bool {
	if m.Store.Path == "" || m.ID == "" {
		return false
	}
	var inst registry.Instance
	var found bool
	if err := m.Store.View(func(doc *registry.Document) error {
		if i := doc.Find(m.ID); i >= 0 {
			inst = doc.Instances[i]
			found = true
		}
		return nil
	}); err != nil {
		return true
	}
	if !found || inst.State != registry.StateRunning {
		return false
	}
	if m.OwnerPID > 0 && inst.OwnerPID != m.OwnerPID {
		return false
	}
	warn := inst.WarningBytes()
	if inst.MemoryLimitBytes == 0 || warn == 0 {
		return false
	}
	if m.Sample == nil {
		return false
	}
	rss, ok := m.Sample()
	if !ok {
		return true
	}
	if rss < warn {
		if m.deferred {
			m.deferred = false
			m.deferredState = ""
			m.logNotice(fmt.Sprintf("auto-reload deferral cleared: memory %s < threshold %s",
				memlimit.FormatMiBOneDecimal(rss), memlimit.FormatMiBOneDecimal(warn)))
		}
		return true
	}

	if inst.ActivityState == "careful" || inst.ActivityState == "betting" {
		if !m.deferred || m.deferredState != inst.ActivityState {
			m.deferred = true
			m.deferredState = inst.ActivityState
			m.logNotice(fmt.Sprintf("auto-reload deferred: memory %s >= threshold %s (activity state %s)",
				memlimit.FormatMiBOneDecimal(rss), memlimit.FormatMiBOneDecimal(warn), inst.ActivityState))
		}
		return true
	}

	m.deferred = false
	m.deferredState = ""
	now := m.now()
	if inst.InAutoReloadCooldown(now, m.cooldown()) {
		return true
	}
	if !m.lastTrigger.IsZero() && now.Sub(m.lastTrigger) < m.triggerBackoff() {
		return true
	}

	m.logNotice(fmt.Sprintf("auto-reload triggered: memory %s >= threshold %s",
		memlimit.FormatMiBOneDecimal(rss), memlimit.FormatMiBOneDecimal(warn)))
	if err := m.trigger(ctx); err != nil {
		m.logError("auto-reload trigger failed: " + err.Error())
	} else {
		m.lastTrigger = now
	}
	return true
}

func (m *MemoryMonitor) triggerBackoff() time.Duration {
	if m.TriggerBackoff > 0 {
		return m.TriggerBackoff
	}
	return defaultTriggerBackoff
}

func (m *MemoryMonitor) pollInterval() time.Duration {
	if m.PollInterval > 0 {
		return m.PollInterval
	}
	return defaultMemoryPollInterval
}

func (m *MemoryMonitor) cooldown() time.Duration {
	if m.Cooldown > 0 {
		return m.Cooldown
	}
	return 0
}

func (m *MemoryMonitor) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now().UTC()
}

func (m *MemoryMonitor) trigger(ctx context.Context) error {
	if m.Trigger != nil {
		return m.Trigger(ctx)
	}
	return spawnAutoReload(m.ID, m.OwnerPID)
}

func (m *MemoryMonitor) logNotice(msg string) {
	if m.LogNotice != nil {
		m.LogNotice(msg)
	}
}

func (m *MemoryMonitor) logError(msg string) {
	if m.LogError != nil {
		m.LogError(msg)
	}
}

func spawnAutoReload(id string, ownerPID int) error {
	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer devnull.Close()

	cmd := exec.Command(os.Args[0], "worker", "auto-reload", "--id", id, "--owner-pid", strconv.Itoa(ownerPID))
	cmd.Stdout = devnull
	cmd.Stderr = devnull
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}
