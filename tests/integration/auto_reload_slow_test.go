//go:build slow

package integration

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/metrics"
	"github.com/cloudpayout/supervisor/internal/proc"
	"github.com/cloudpayout/supervisor/internal/registry"
)

func waitForAutoReloadRunning(t *testing.T, regPath, id string, within time.Duration) registry.Instance {
	t.Helper()
	deadline := time.Now().Add(within)
	var lastDoc registry.Document
	for time.Now().Before(deadline) {
		doc := readDoc(t, regPath)
		lastDoc = doc
		for _, inst := range doc.Instances {
			if inst.ID == id && inst.State == registry.StateRunning && inst.OwnerPID > 0 && inst.BrowserPID > 0 {
				return inst
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	logPath := filepath.Join(filepath.Dir(regPath), "logs", id+".log")
	logRaw, _ := os.ReadFile(logPath)
	t.Fatalf("instance %s did not reach running within %s; instances=%+v; log=%s", id, within, lastDoc.Instances, string(logRaw))
	return registry.Instance{}
}

func waitForAutoReloadEntryReady(t *testing.T, regPath, id string, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		doc := readDoc(t, regPath)
		for _, inst := range doc.Instances {
			if inst.ID == id && inst.Entry == "ready" {
				return
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	logPath := filepath.Join(filepath.Dir(regPath), "logs", id+".log")
	logRaw, _ := os.ReadFile(logPath)
	t.Fatalf("instance %s did not reach entry=ready within %s; log=%s", id, within, string(logRaw))
}

func waitForOwnerChange(t *testing.T, regPath, id string, prevOwnerPID int, within time.Duration) registry.Instance {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		doc := readDoc(t, regPath)
		for _, inst := range doc.Instances {
			if inst.ID == id && inst.State == registry.StateRunning && inst.OwnerPID > 0 && inst.BrowserPID > 0 && inst.OwnerPID != prevOwnerPID {
				return inst
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("instance %s did not auto-reload (owner still %d) within %s", id, prevOwnerPID, within)
	return registry.Instance{}
}

func TestAutoReloadBlankCooldown(t *testing.T) {
	requireHeadlessShell(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	// Start an unlimited sibling instance first; it must never be auto-reloaded.
	sibOut, err := execCommand(bin, env, "start", "--headless").Output()
	if err != nil {
		t.Fatalf("start sibling: %v", err)
	}
	sibID := strings.TrimSpace(string(sibOut))
	t.Cleanup(func() { _ = execCommand(bin, env, "stop", sibID).Run() })
	sibBefore := waitForAutoReloadRunning(t, regPath, sibID, 25*time.Second)

	// Start a limited instance with a short test poll/cooldown to verify both hold-off and retry.
	envAuto := append(append([]string(nil), env...),
		"SUPERVISOR_MEMORY_POLL_INTERVAL=500ms",
		"SUPERVISOR_AUTO_RELOAD_COOLDOWN=5s",
	)
	out, err := execCommand(bin, envAuto, "start", "--headless", "--memory-limit", "1M", "--threshold", "50").Output()
	if err != nil {
		t.Fatalf("start limited: %v", err)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = execCommand(bin, env, "stop", id).Run() })

	first := waitForAutoReloadRunning(t, regPath, id, 25*time.Second)
	second := waitForOwnerChange(t, regPath, id, first.OwnerPID, 25*time.Second)
	if second.LastAutoReloadAt == nil || second.ReloadedAt == nil {
		t.Fatalf("expected LastAutoReloadAt and ReloadedAt set after auto-reload: %+v", second)
	}

	// Old processes must exit completely.
	deadline := time.Now().Add(10 * time.Second)
	for (proc.Alive(first.OwnerPID) || proc.Alive(first.BrowserPID)) && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if proc.Alive(first.OwnerPID) || proc.Alive(first.BrowserPID) {
		t.Fatalf("old processes still alive after auto-reload: owner=%d browser=%d", first.OwnerPID, first.BrowserPID)
	}

	// During cooldown, status must show threshold exceeded and no third reload occurs yet.
	statusOut := runStatusOnce(t, bin, env)
	if !strings.Contains(statusOut, id) || !strings.Contains(statusOut, "threshold exceeded") {
		t.Fatalf("expected threshold exceeded in status during cooldown:\n%s", statusOut)
	}
	time.Sleep(1500 * time.Millisecond)
	stillSecond := waitForRunningInstance(t, regPath, id, 5*time.Second)
	if stillSecond.OwnerPID != second.OwnerPID {
		t.Fatalf("unexpected reload during cooldown window")
	}

	// After 5s cooldown expires, Supervisor retries automatically.
	third := waitForOwnerChange(t, regPath, id, second.OwnerPID, 15*time.Second)
	if third.OwnerPID == second.OwnerPID {
		t.Fatalf("expected post-cooldown retry reload")
	}

	// Sibling unlimited instance must remain completely untouched.
	sibAfter := waitForRunningInstance(t, regPath, sibID, 5*time.Second)
	if sibAfter.OwnerPID != sibBefore.OwnerPID || sibAfter.BrowserPID != sibBefore.BrowserPID {
		t.Fatalf("sibling instance restarted unexpectedly: before=(%d,%d) after=(%d,%d)",
			sibBefore.OwnerPID, sibBefore.BrowserPID, sibAfter.OwnerPID, sibAfter.BrowserPID)
	}

	logsOut, err := execCommand(bin, env, "logs", id).Output()
	if err != nil {
		t.Fatalf("logs: %v", err)
	}
	for _, want := range []string{"auto-reload triggered:", "instance reloaded", "auto-reload completed"} {
		if !strings.Contains(string(logsOut), want) {
			t.Fatalf("logs missing %q:\n%s", want, logsOut)
		}
	}
}

func TestAutoReloadSessionAndWatch(t *testing.T) {
	requireHeadlessShell(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	secret := "auto-reload-secret-xyz987654"
	page := newStandIn(t, "sid", secret)
	page.setHistory([]string{"1.50x", "2.10x"})

	sessPath := filepath.Join(t.TempDir(), "session.json")
	if err := os.WriteFile(sessPath, []byte(fmt.Sprintf(
		`{"casino":"onewin","game":"aviator","disable_betting":false,"demo":true,"data":{"auto_cashout":2.0,"bet_amount":5,"strategy":"fivelow"},"cookies":[{"name":"sid","value":%q,"domain":"127.0.0.1","path":"/"}]}`,
		secret,
	)), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Measure fresh-start baseline RSS for the stand-in session.
	envBase := append(append([]string(nil), env...), "SUPERVISOR_PAGE_URL="+page.url)
	baseOut, err := execCommand(bin, envBase, "start", "--headless", sessPath).Output()
	if err != nil {
		t.Fatalf("baseline start: %v", err)
	}
	baseID := strings.TrimSpace(string(baseOut))
	baseInst := waitForRunningInstance(t, regPath, baseID, 30*time.Second)
	waitForEntryReady(t, regPath, baseID, 30*time.Second)
	time.Sleep(1 * time.Second)
	baseSnap := metrics.Aggregate(baseInst.OwnerPID, baseInst.BrowserPID)
	_ = execCommand(bin, env, "stop", baseID).Run()
	if !baseSnap.OK || baseSnap.MemoryRSS == 0 {
		t.Fatalf("baseline metrics unavailable")
	}

	// Set memory limit slightly above baseline (115% of baseline, rounded up in MiB) so
	// normal startup stays below limit, and delayed 140 MiB JS allocation crosses it.
	baseMiB := int(baseSnap.MemoryRSS/(1024*1024)) + 1
	limitMiB := (baseMiB * 115 / 100) + 10

	var rootHits atomic.Int32
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := httptest.NewRecorder()
		page.serve(rec, r)
		for k, vv := range rec.Header() {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
		body := rec.Body.String()
		if r.URL.Path == "/" && r.URL.RawQuery == "" && rootHits.Add(1) == 1 {
			leak := `<script>setTimeout(function(){window.__leak=[];for(let i=0;i<70;i++){const b=new Uint8Array(2*1024*1024);b.fill(i+1);window.__leak.push(b);}},2500);</script>`
			body = strings.Replace(body, "</body>", leak+"</body>", 1)
		}
		w.WriteHeader(rec.Code)
		_, _ = io.WriteString(w, body)
	})}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	envStart := append(append([]string(nil), env...),
		"SUPERVISOR_PAGE_URL=http://"+ln.Addr().String()+"/",
		"SUPERVISOR_MEMORY_POLL_INTERVAL=500ms",
		"SUPERVISOR_AUTO_RELOAD_COOLDOWN=60s",
	)
	out, err := execCommand(bin, envStart, "start", "--headless", "--memory-limit", fmt.Sprintf("%dM", limitMiB), "--threshold", "100", sessPath).Output()
	if err != nil {
		t.Fatalf("start limited session: %v", err)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = execCommand(bin, env, "stop", id).Run() })

	before := waitForRunningInstance(t, regPath, id, 30*time.Second)
	waitForAutoReloadEntryReady(t, regPath, id, 30*time.Second)

	// Delete the original session file on disk before automatic reload triggers.
	if err := os.Remove(sessPath); err != nil {
		t.Fatal(err)
	}

	// Attach watch stream before the delayed memory spike triggers automatic reload.
	watchCmd := execCommand(bin, env, "watch", id)
	watchStdout, err := watchCmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := watchCmd.Start(); err != nil {
		t.Fatalf("watch start: %v", err)
	}
	watchDone := make(chan error, 1)
	go func() { watchDone <- watchCmd.Wait() }()
	br := bufio.NewReader(watchStdout)
	line, err := br.ReadString('\n')
	if err != nil || !strings.HasPrefix(strings.TrimSpace(line), "http://127.0.0.1:") {
		t.Fatalf("expected watch URL, got %q err=%v", line, err)
	}
	go func() { _, _ = io.Copy(io.Discard, br) }()

	// Wait for unattended automatic reload to replace the instance.
	after := waitForOwnerChange(t, regPath, id, before.OwnerPID, 45*time.Second)
	waitForAutoReloadEntryReady(t, regPath, id, 30*time.Second)

	// Attached watch must exit cleanly within 5s of reload.
	select {
	case <-watchDone:
	case <-time.After(6 * time.Second):
		_ = watchCmd.Process.Kill()
		t.Fatal("watch did not exit within 5s of automatic reload")
	}

	if after.MemoryLimitBytes != before.MemoryLimitBytes || after.MemoryThresholdPercent != 100 {
		t.Fatalf("memory policy not preserved: before=%+v after=%+v", before, after)
	}
	infoOut, err := execCommand(bin, env, "session", "info", id).Output()
	if err != nil {
		t.Fatalf("session info: %v", err)
	}
	for _, want := range []string{"casino: onewin", "game: aviator", "strategy: fivelow"} {
		if !strings.Contains(string(infoOut), want) {
			t.Fatalf("session info missing %q:\n%s", want, infoOut)
		}
	}

	time.Sleep(1 * time.Second)
	reloadedSnap := metrics.Aggregate(after.OwnerPID, after.BrowserPID)
	if !reloadedSnap.OK {
		t.Fatalf("reloaded metrics unavailable")
	}
	maxAllowed := baseSnap.MemoryRSS * 120 / 100
	if reloadedSnap.MemoryRSS > maxAllowed {
		t.Fatalf("reloaded RSS (%d) exceeded 120%% of baseline (%d, max %d)", reloadedSnap.MemoryRSS, baseSnap.MemoryRSS, maxAllowed)
	}

	// Verify zero cookie secret leakage across all state files.
	stateRoot := filepath.Dir(filepath.Dir(regPath))
	_ = filepath.WalkDir(stateRoot, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil || d.IsDir() {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr == nil && strings.Contains(string(raw), secret) {
			t.Fatalf("state file %s leaked cookie secret", path)
		}
		return nil
	})
}

func TestAutoReloadCarefulDefer(t *testing.T) {
	requireHeadlessShell(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	page := newStandIn(t, "sid", "tok")
	page.setHistory([]string{"3.00x"})

	sessPath := filepath.Join(t.TempDir(), "strat.json")
	if err := os.WriteFile(sessPath, []byte(`{"casino":"onewin","game":"aviator","disable_betting":false,"demo":true,"data":{"auto_cashout":2.0,"bet_amount":5,"strategy":"fivelow"},"cookies":[{"name":"sid","value":"tok","domain":"127.0.0.1","path":"/"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	envStart := append(append([]string(nil), env...),
		"SUPERVISOR_PAGE_URL="+page.url,
		"SUPERVISOR_MEMORY_POLL_INTERVAL=500ms",
		"SUPERVISOR_AUTO_RELOAD_COOLDOWN=6s",
	)
	out, err := execCommand(bin, envStart, "start", "--headless", "--memory-limit", "1M", "--threshold", "50", sessPath).Output()
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = execCommand(bin, env, "stop", id).Run() })

	// Wait for initial auto-reload so the replacement instance enters its 6s cooldown window.
	first := waitForAutoReloadRunning(t, regPath, id, 30*time.Second)
	second := waitForOwnerChange(t, regPath, id, first.OwnerPID, 30*time.Second)
	waitForAutoReloadEntryReady(t, regPath, id, 30*time.Second)

	// Push 1 low round during cooldown so strategy enters careful before cooldown expires.
	page.appendHistory("1.20x")
	waitForActivityState(t, regPath, id, "careful", 15*time.Second)

	// Wait past the 6s cooldown window; auto-reload MUST still defer while in careful state.
	time.Sleep(7 * time.Second)
	still := waitForAutoReloadRunning(t, regPath, id, 5*time.Second)
	if still.OwnerPID != second.OwnerPID {
		t.Fatalf("auto-reload must defer while in careful state")
	}
	statusOut := runStatusOnce(t, bin, env)
	if !strings.Contains(statusOut, "threshold exceeded (reload pending)") {
		t.Fatalf("expected reload pending NOTE in status:\n%s", statusOut)
	}

	logsBefore, err := execCommand(bin, env, "logs", id).Output()
	if err != nil {
		t.Fatalf("logs: %v", err)
	}
	if !strings.Contains(string(logsBefore), "auto-reload deferred:") {
		t.Fatalf("expected deferral log entry:\n%s", logsBefore)
	}

	// Break the streak with a high multiplier so strategy returns to waiting -> reload must fire promptly.
	page.appendHistory("5.00x")
	after := waitForOwnerChange(t, regPath, id, second.OwnerPID, 20*time.Second)
	if after.OwnerPID == second.OwnerPID {
		t.Fatal("expected automatic reload after returning to waiting")
	}
}

func TestAutoReloadBettingDefer(t *testing.T) {
	requireHeadlessShell(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	page := newStandIn(t, "sid", "tok")
	page.setHistory([]string{"3.00x"})

	sessPath := filepath.Join(t.TempDir(), "betting.json")
	if err := os.WriteFile(sessPath, []byte(`{"casino":"onewin","game":"aviator","disable_betting":false,"demo":true,"data":{"auto_cashout":2.0,"bet_amount":5,"strategy":"fivelow"},"cookies":[{"name":"sid","value":"tok","domain":"127.0.0.1","path":"/"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	envStart := append(append([]string(nil), env...),
		"SUPERVISOR_PAGE_URL="+page.url,
		"SUPERVISOR_MEMORY_POLL_INTERVAL=500ms",
		"SUPERVISOR_AUTO_RELOAD_COOLDOWN=6s",
	)
	out, err := execCommand(bin, envStart, "start", "--headless", "--memory-limit", "1M", "--threshold", "50", sessPath).Output()
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = execCommand(bin, env, "stop", id).Run() })

	// Wait for initial auto-reload so the replacement instance enters its 6s cooldown window.
	first := waitForAutoReloadRunning(t, regPath, id, 30*time.Second)
	second := waitForOwnerChange(t, regPath, id, first.OwnerPID, 30*time.Second)
	waitForAutoReloadEntryReady(t, regPath, id, 30*time.Second)

	// Push 5 low rounds on fivelow during cooldown to fire a bet and enter betting state.
	for _, s := range []string{"1.10x", "1.20x", "1.30x", "1.40x", "1.50x"} {
		page.appendHistory(s)
		time.Sleep(150 * time.Millisecond)
	}
	waitForActivityState(t, regPath, id, "betting", 20*time.Second)

	// Wait past the 6s cooldown window; auto-reload MUST still defer while in betting state.
	time.Sleep(7 * time.Second)
	still := waitForAutoReloadRunning(t, regPath, id, 5*time.Second)
	if still.OwnerPID != second.OwnerPID {
		t.Fatal("auto-reload must defer while in betting state")
	}
	statusOut := runStatusOnce(t, bin, env)
	if !strings.Contains(statusOut, "threshold exceeded (reload pending)") {
		t.Fatalf("expected reload pending NOTE while betting:\n%s", statusOut)
	}

	// Transition back to waiting -> automatic reload triggers; then invoke `stop` and verify clean termination without resurrection.
	page.appendHistory("5.00x")
	_ = waitForOwnerChange(t, regPath, id, second.OwnerPID, 20*time.Second)
	if sout, serr := execCommand(bin, env, "stop", id).CombinedOutput(); serr != nil {
		t.Fatalf("concurrent stop failed: %v %s", serr, sout)
	}
	doc := readDoc(t, regPath)
	for _, inst := range doc.Instances {
		if inst.ID == id {
			t.Fatalf("stopped instance %s remained in registry: %+v", id, inst)
		}
	}
}
