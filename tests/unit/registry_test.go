package unit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/registry"
)

func TestRegistryRoundTripAndFlock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "instances.json")
	store := registry.Store{Path: path}
	headless := true
	created := time.Now().UTC().Truncate(time.Second)

	err := store.Update(func(doc *registry.Document) error {
		doc.Instances = append(doc.Instances, registry.Instance{
			ID:         "abc",
			State:      registry.StateRunning,
			CreatedAt:  created,
			ProfileDir: "/tmp/p",
			OwnerPID:   11,
			BrowserPID: 22,
			Headless:   &headless,
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["schema_version"].(float64) != 1 {
		t.Fatalf("schema: %v", parsed["schema_version"])
	}
	if !json.Valid(raw) {
		t.Fatal("invalid json")
	}
	if !contains(string(raw), `"headless": true`) {
		t.Fatalf("missing headless: %s", raw)
	}

	var got registry.Instance
	if err := store.View(func(doc *registry.Document) error {
		if len(doc.Instances) != 1 {
			t.Fatalf("len %d", len(doc.Instances))
		}
		got = doc.Instances[0]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got.ID != "abc" || got.OwnerPID != 11 || got.Headless == nil || !*got.Headless {
		t.Fatalf("round trip %+v", got)
	}

	const n = 20
	var wg sync.WaitGroup
	var seq atomic.Int64
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			err := store.Update(func(doc *registry.Document) error {
				id := seq.Add(1)
				doc.Instances = append(doc.Instances, registry.Instance{
					ID:         fmt.Sprintf("id-%d", id),
					State:      registry.StateStarting,
					CreatedAt:  time.Now().UTC(),
					ProfileDir: "/tmp/x",
				})
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if err := store.View(func(doc *registry.Document) error {
		if len(doc.Instances) != n+1 {
			t.Fatalf("concurrent appends: got %d want %d", len(doc.Instances), n+1)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileStartingTimeoutAndSplitBrain(t *testing.T) {
	now := time.Now().UTC()
	old := now.Add(-61 * time.Second)
	doc := &registry.Document{SchemaVersion: 1, Instances: []registry.Instance{
		{ID: "stale", State: registry.StateStarting, CreatedAt: old, ProfileDir: "/p/stale"},
		{ID: "fresh", State: registry.StateStarting, CreatedAt: now, ProfileDir: "/p/fresh"},
		{ID: "chrome", State: registry.StateRunning, CreatedAt: old, ProfileDir: "/p/c", OwnerPID: 10, BrowserPID: 20},
		{ID: "owner", State: registry.StateRunning, CreatedAt: old, ProfileDir: "/p/o", OwnerPID: 30, BrowserPID: 40},
		{ID: "dead", State: registry.StateRunning, CreatedAt: old, ProfileDir: "/p/d", OwnerPID: 50, BrowserPID: 60},
	}}
	alive := func(pid int) bool {
		return pid == 20 || pid == 30
	}
	planned := registry.Plan(doc, now, alive)
	got := map[string]registry.Reap{}
	for _, r := range planned {
		got[r.ID] = r
	}
	if _, ok := got["fresh"]; ok {
		t.Fatal("fresh starting instance was reaped")
	}
	if _, ok := got["stale"]; !ok {
		t.Fatal("stale starting instance was kept")
	}
	if _, ok := got["chrome"]; !ok {
		t.Fatal("owner-dead chrome-alive instance was kept")
	}
	if _, ok := got["owner"]; !ok {
		t.Fatal("chrome-dead owner-alive instance was kept")
	}
	if r, ok := got["dead"]; !ok || !r.ProcessesGone {
		t.Fatal("both-dead instance was not marked processes gone")
	}
}

func TestReconcileReloadedAtStartingTimeout(t *testing.T) {
	now := time.Now().UTC()
	oldCreated := now.Add(-10 * time.Minute)
	freshReloaded := now.Add(-10 * time.Second)
	expiredReloaded := now.Add(-61 * time.Second)

	doc := &registry.Document{SchemaVersion: 2, Instances: []registry.Instance{
		{ID: "reloaded-fresh", State: registry.StateStarting, CreatedAt: oldCreated, ReloadedAt: &freshReloaded, ProfileDir: "/p/rf"},
		{ID: "reloaded-expired", State: registry.StateStarting, CreatedAt: oldCreated, ReloadedAt: &expiredReloaded, ProfileDir: "/p/re"},
	}}
	if !doc.Instances[0].StartingSince().Equal(freshReloaded) {
		t.Fatalf("StartingSince mismatch: got %v want %v", doc.Instances[0].StartingSince(), freshReloaded)
	}
	planned := registry.Plan(doc, now, func(int) bool { return false })
	if len(planned) != 1 || planned[0].ID != "reloaded-expired" {
		t.Fatalf("unexpected planned reaps: %+v", planned)
	}
}

func TestLastAutoReloadAtRoundTripAndCooldown(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "instances.json")
	store := registry.Store{Path: path}
	now := time.Now().UTC().Truncate(time.Second)

	if err := store.Update(func(doc *registry.Document) error {
		doc.SchemaVersion = registry.SchemaVersionV2
		doc.Instances = append(doc.Instances,
			registry.Instance{ID: "no-auto", State: registry.StateRunning, CreatedAt: now, ProfileDir: "/p/1"},
			registry.Instance{ID: "with-auto", State: registry.StateRunning, CreatedAt: now, LastAutoReloadAt: &now, ProfileDir: "/p/2"},
		)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(string(raw), `"last_auto_reload_at"`) {
		t.Fatalf("missing last_auto_reload_at in json: %s", raw)
	}

	var noAuto, withAuto registry.Instance
	if err := store.View(func(doc *registry.Document) error {
		noAuto = doc.Instances[0]
		withAuto = doc.Instances[1]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if noAuto.LastAutoReloadAt != nil {
		t.Fatalf("expected nil LastAutoReloadAt, got %v", noAuto.LastAutoReloadAt)
	}
	if withAuto.LastAutoReloadAt == nil || !withAuto.LastAutoReloadAt.Equal(now) {
		t.Fatalf("expected LastAutoReloadAt=%v, got %v", now, withAuto.LastAutoReloadAt)
	}

	if noAuto.InAutoReloadCooldown(now, registry.AutoReloadCooldown) {
		t.Fatal("nil LastAutoReloadAt must not be in cooldown")
	}
	if withAuto.InAutoReloadCooldown(now.Add(59*time.Second), 0) {
		t.Fatal("zero cooldown must return false")
	}
	if !withAuto.InAutoReloadCooldown(now.Add(59*time.Second), registry.AutoReloadCooldown) {
		t.Fatal("59s < 60s must be in cooldown")
	}
	if withAuto.InAutoReloadCooldown(now.Add(60*time.Second), registry.AutoReloadCooldown) {
		t.Fatal("exact 60s must have exited cooldown")
	}
	if withAuto.InAutoReloadCooldown(now.Add(61*time.Second), registry.AutoReloadCooldown) {
		t.Fatal("61s > 60s must not be in cooldown")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || (func() bool { return stringIndex(s, sub) >= 0 })())
}

func stringIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
