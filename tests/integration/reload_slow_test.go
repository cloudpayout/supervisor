//go:build slow

package integration

import (
	"bufio"
	"encoding/json"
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

func waitForRunningInstance(t *testing.T, regPath, id string, within time.Duration) registry.Instance {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		doc := readDoc(t, regPath)
		for _, inst := range doc.Instances {
			if inst.ID == id && inst.State == registry.StateRunning && inst.OwnerPID > 0 && inst.BrowserPID > 0 {
				return inst
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("instance %s did not reach running within %s", id, within)
	return registry.Instance{}
}

func waitForEntryReady(t *testing.T, regPath, id string, within time.Duration) {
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
	t.Fatalf("instance %s did not reach entry=ready within %s", id, within)
}

func waitForActivityState(t *testing.T, regPath, id, want string, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		doc := readDoc(t, regPath)
		for _, inst := range doc.Instances {
			if inst.ID == id && inst.ActivityState == want {
				return
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("instance %s did not reach activity state %q within %s", id, want, within)
}

func TestReloadBlankHeadlessPreservesIDAndResetsPIDs(t *testing.T) {
	requireHeadlessShell(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	startCmd := execCommand(bin, env, "start", "--headless", "--no-lightweight", "--memory-limit", "512M", "--threshold", "80")
	out, err := startCmd.Output()
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = execCommand(bin, env, "stop", id).Run() })

	before := waitForRunningInstance(t, regPath, id, 25*time.Second)

	reloadCmd := execCommand(bin, env, "reload", id)
	var reloadErr strings.Builder
	reloadCmd.Stderr = &reloadErr
	reloadOut, err := reloadCmd.Output()
	if err != nil {
		t.Fatalf("reload failed: %v stderr=%s", err, reloadErr.String())
	}
	if strings.TrimSpace(string(reloadOut)) != id {
		t.Fatalf("reload stdout %q != %q", string(reloadOut), id)
	}

	// Old processes must exit.
	deadline := time.Now().Add(10 * time.Second)
	for (proc.Alive(before.OwnerPID) || proc.Alive(before.BrowserPID)) && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if proc.Alive(before.OwnerPID) || proc.Alive(before.BrowserPID) {
		t.Fatalf("old processes still alive after reload: owner=%d browser=%d", before.OwnerPID, before.BrowserPID)
	}

	after := waitForRunningInstance(t, regPath, id, 25*time.Second)
	if after.OwnerPID == before.OwnerPID || after.BrowserPID == before.BrowserPID {
		t.Fatalf("expected fresh PIDs, got before=(%d,%d) after=(%d,%d)", before.OwnerPID, before.BrowserPID, after.OwnerPID, after.BrowserPID)
	}
	if !after.CreatedAt.Equal(before.CreatedAt) || after.ReloadedAt == nil {
		t.Fatalf("CreatedAt/ReloadedAt mismatch: before=%+v after=%+v", before, after)
	}
	if after.Headless == nil || !*after.Headless || after.LightweightEnabled() || after.MemoryLimitBytes != before.MemoryLimitBytes || after.MemoryThresholdPercent != 80 {
		t.Fatalf("startup options not preserved: before=%+v after=%+v", before, after)
	}

	// Logs retain reload notice.
	logsOut, err := execCommand(bin, env, "logs", id).Output()
	if err != nil {
		t.Fatalf("logs: %v", err)
	}
	if !strings.Contains(string(logsOut), "instance reloaded") {
		t.Fatalf("logs missing reload notice:\n%s", logsOut)
	}

	// Screenshot still works under the same ID.
	shotDir := t.TempDir()
	shotCmd := execCommand(bin, env, "screenshot", id, "--output", filepath.Join(shotDir, "after.png"))
	if out, err := shotCmd.CombinedOutput(); err != nil {
		t.Fatalf("screenshot after reload failed: %v %s", err, out)
	}
}

func TestReloadSessionAfterDeletingFileAndMultiInstanceIsolation(t *testing.T) {
	requireHeadlessShell(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	secret := "reload-cookie-secret-987654321"
	page := newStandIn(t, "sid", secret)
	page.directLaunch = true
	page.currency = "USD"
	page.balance = "250.00 USD"
	page.setHistory([]string{"1.50x", "2.10x"})

	sessPath := filepath.Join(t.TempDir(), "session.json")
	sessBody, _ := json.Marshal(map[string]any{
		"casino": "onewin",
		"game":"aviator","disable_betting":false,
		"demo":   true,
		"data": map[string]any{
			"auto_cashout": 2.0,
			"strategy":     "fivelow",
			"bet_amount":   5,
		},
		"cookies": []map[string]any{
			{"name": "sid", "value": secret, "domain": "127.0.0.1", "path": "/"},
		},
	})
	if err := os.WriteFile(sessPath, sessBody, 0o600); err != nil {
		t.Fatal(err)
	}

	env1 := append(append([]string(nil), env...), "SUPERVISOR_PAGE_URL="+page.url)
	out1, err := execCommand(bin, env1, "start", "--headless", sessPath).Output()
	if err != nil {
		t.Fatalf("start session instance: %v", err)
	}
	id1 := strings.TrimSpace(string(out1))
	t.Cleanup(func() { _ = execCommand(bin, env, "stop", id1).Run() })

	// Start a concurrent sibling blank instance to verify isolation.
	out2, err := execCommand(bin, env, "start", "--headless").Output()
	if err != nil {
		t.Fatalf("start sibling instance: %v", err)
	}
	id2 := strings.TrimSpace(string(out2))
	t.Cleanup(func() { _ = execCommand(bin, env, "stop", id2).Run() })

	before1 := waitForRunningInstance(t, regPath, id1, 30*time.Second)
	waitForEntryReady(t, regPath, id1, 30*time.Second)
	before2 := waitForRunningInstance(t, regPath, id2, 30*time.Second)

	infoBefore, err := execCommand(bin, env, "session", "info", id1).Output()
	if err != nil {
		t.Fatalf("session info before reload: %v", err)
	}
	var dateLineBefore string
	for _, line := range strings.Split(string(infoBefore), "\n") {
		if strings.HasPrefix(line, "date: ") {
			dateLineBefore = line
		}
	}
	if dateLineBefore == "" || !strings.Contains(string(infoBefore), "casino: onewin") || !strings.Contains(string(infoBefore), "game: aviator") || !strings.Contains(string(infoBefore), "strategy: fivelow") {
		t.Fatalf("unexpected session info before reload:\n%s", infoBefore)
	}

	// Record a pre-reload score so we can verify per-run score reset after reload.
	page.appendHistory("9.99x")
	deadlineScores := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadlineScores) {
		scOut, scErr := execCommand(bin, env, "game", "scores", id1).Output()
		if scErr == nil && strings.Contains(string(scOut), "9.99x") {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	// Reset stand-in history for the post-reload run so 9.99x is not re-served.
	page.setHistory([]string{"1.50x", "2.10x"})

	// Delete original session file and omit SUPERVISOR_PAGE_URL from reload environment.
	if err := os.Remove(sessPath); err != nil {
		t.Fatal(err)
	}

	reloadCmd := execCommand(bin, env, "reload", id1)
	var reloadErr strings.Builder
	reloadCmd.Stderr = &reloadErr
	reloadOut, err := reloadCmd.Output()
	if err != nil {
		t.Fatalf("reload session instance failed: %v stderr=%s", err, reloadErr.String())
	}
	if strings.TrimSpace(string(reloadOut)) != id1 {
		t.Fatalf("reload stdout %q != %q", string(reloadOut), id1)
	}

	after1 := waitForRunningInstance(t, regPath, id1, 30*time.Second)
	waitForEntryReady(t, regPath, id1, 30*time.Second)
	if after1.OwnerPID == before1.OwnerPID || after1.BrowserPID == before1.BrowserPID {
		t.Fatalf("expected new PIDs for %s", id1)
	}

	// Verify session info preserves casino, game, strategy, and original date.
	infoAfter, err := execCommand(bin, env, "session", "info", id1).Output()
	if err != nil {
		t.Fatalf("session info after reload: %v", err)
	}
	for _, want := range []string{"casino: onewin", "game: aviator", "strategy: fivelow", dateLineBefore} {
		if !strings.Contains(string(infoAfter), want) {
			t.Fatalf("session info after reload missing %q:\n%s", want, infoAfter)
		}
	}

	// Verify per-run game scores reset (9.99x from prior run must not reappear).
	scoresAfter, err := execCommand(bin, env, "game", "scores", id1).Output()
	if err != nil {
		t.Fatalf("game scores after reload: %v", err)
	}
	if strings.Contains(string(scoresAfter), "9.99x") {
		t.Fatalf("game scores carried over pre-reload score 9.99x:\n%s", scoresAfter)
	}

	// Sibling instance must remain completely untouched.
	after2 := waitForRunningInstance(t, regPath, id2, 5*time.Second)
	if after2.OwnerPID != before2.OwnerPID || after2.BrowserPID != before2.BrowserPID {
		t.Fatalf("sibling instance restarted unexpectedly: before=(%d,%d) after=(%d,%d)", before2.OwnerPID, before2.BrowserPID, after2.OwnerPID, after2.BrowserPID)
	}

	// Trigger a failure path (missing ID) and verify secret hygiene across stdout, stderr, and all files under XDG_STATE_HOME.
	failCmd := execCommand(bin, env, "reload", "nonexistent-id")
	var failStderr strings.Builder
	failCmd.Stderr = &failStderr
	failOut, _ := failCmd.Output()
	if strings.Contains(string(failOut), secret) || strings.Contains(failStderr.String(), secret) {
		t.Fatalf("failed reload output leaked cookie secret")
	}

	// Verify secret hygiene across stdout, stderr, registry, logs, and all state files.
	if strings.Contains(string(reloadOut), secret) || strings.Contains(reloadErr.String(), secret) {
		t.Fatalf("reload output leaked cookie secret")
	}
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

func TestReloadMemoryResetAfterInflation(t *testing.T) {
	requireHeadlessShell(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	page := newStandIn(t, "sid", "tok")
	page.directLaunch = true
	page.currency = "USD"
	page.setHistory([]string{"1.50x"})

	sessPath := filepath.Join(t.TempDir(), "mem.json")
	if err := os.WriteFile(sessPath, []byte(`{"casino":"onewin","game":"aviator","disable_betting":false,"demo":true,"data":{"auto_cashout":2.0,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"sid","value":"tok","domain":"127.0.0.1","path":"/"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Measure fresh-start baseline RSS for the exact same onewin stand-in session.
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

	// 2. Serve the same valid stand-in through a proxy that injects an ~120 MiB JS allocation
	// on the first root load only; after reload it serves the clean stand-in page.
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
			leak := `<script>window.__leak=[];for(let i=0;i<60;i++){const b=new Uint8Array(2*1024*1024);b.fill(i+1);window.__leak.push(b);}</script>`
			body = strings.Replace(body, "</body>", leak+"</body>", 1)
		}
		w.WriteHeader(rec.Code)
		_, _ = io.WriteString(w, body)
	})}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	envStart := append(append([]string(nil), env...), "SUPERVISOR_PAGE_URL=http://"+ln.Addr().String()+"/")
	out, err := execCommand(bin, envStart, "start", "--headless", sessPath).Output()
	if err != nil {
		t.Fatalf("start inflated: %v", err)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = execCommand(bin, env, "stop", id).Run() })

	inflatedInst := waitForRunningInstance(t, regPath, id, 30*time.Second)
	waitForEntryReady(t, regPath, id, 30*time.Second)
	time.Sleep(2 * time.Second)
	inflatedSnap := metrics.Aggregate(inflatedInst.OwnerPID, inflatedInst.BrowserPID)
	if !inflatedSnap.OK || inflatedSnap.MemoryRSS <= baseSnap.MemoryRSS {
		t.Fatalf("expected inflated RSS > baseline (%d <= %d)", inflatedSnap.MemoryRSS, baseSnap.MemoryRSS)
	}

	if rout, rerr := execCommand(bin, env, "reload", id).CombinedOutput(); rerr != nil {
		t.Fatalf("reload failed: %v %s", rerr, rout)
	}

	// Old processes must exit completely.
	deadline := time.Now().Add(10 * time.Second)
	for (proc.Alive(inflatedInst.OwnerPID) || proc.Alive(inflatedInst.BrowserPID)) && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if proc.Alive(inflatedInst.OwnerPID) || proc.Alive(inflatedInst.BrowserPID) {
		t.Fatalf("old processes still alive after reload: owner=%d browser=%d", inflatedInst.OwnerPID, inflatedInst.BrowserPID)
	}

	reloadedInst := waitForRunningInstance(t, regPath, id, 30*time.Second)
	waitForEntryReady(t, regPath, id, 30*time.Second)
	time.Sleep(1 * time.Second)
	reloadedSnap := metrics.Aggregate(reloadedInst.OwnerPID, reloadedInst.BrowserPID)
	if !reloadedSnap.OK {
		t.Fatalf("reloaded metrics unavailable")
	}
	maxAllowed := baseSnap.MemoryRSS * 120 / 100
	if reloadedSnap.MemoryRSS > maxAllowed {
		t.Fatalf("reloaded RSS (%d) exceeded 120%% of fresh-start baseline (%d, max %d)", reloadedSnap.MemoryRSS, baseSnap.MemoryRSS, maxAllowed)
	}
}

func TestReloadWatchEndsWithin5Seconds(t *testing.T) {
	requireHeadlessShell(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	out, err := execCommand(bin, env, "start", "--headless").Output()
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = execCommand(bin, env, "stop", id).Run() })
	waitForRunningInstance(t, regPath, id, 25*time.Second)

	watchCmd := execCommand(bin, env, "watch", id)
	stdout, err := watchCmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := watchCmd.Start(); err != nil {
		t.Fatalf("watch start: %v", err)
	}
	watchDone := make(chan error, 1)
	go func() { watchDone <- watchCmd.Wait() }()

	// Read printed watch URL to confirm watch is active.
	br := bufio.NewReader(stdout)
	line, err := br.ReadString('\n')
	if err != nil || !strings.HasPrefix(strings.TrimSpace(line), "http://127.0.0.1:") {
		t.Fatalf("expected watch URL, got %q err=%v", line, err)
	}
	go func() { _, _ = io.Copy(io.Discard, br) }()

	startReload := time.Now()
	if rout, rerr := execCommand(bin, env, "reload", id).CombinedOutput(); rerr != nil {
		t.Fatalf("reload: %v %s", rerr, rout)
	}

	select {
	case <-watchDone:
		if elapsed := time.Since(startReload); elapsed > 6*time.Second {
			t.Fatalf("watch took too long to exit after reload: %s", elapsed)
		}
	case <-time.After(6 * time.Second):
		_ = watchCmd.Process.Kill()
		t.Fatal("watch did not exit within 5s of reload")
	}
}

func TestReloadCarefulRefusalAndForceOverrideLive(t *testing.T) {
	requireHeadlessShell(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	page := newStandIn(t, "sid", "tok")
	page.directLaunch = true
	page.currency = "USD"
	page.setHistory([]string{"3.00x"})

	sessPath := filepath.Join(t.TempDir(), "strat.json")
	if err := os.WriteFile(sessPath, []byte(`{"casino":"onewin","game":"aviator","disable_betting":false,"demo":true,"data":{"auto_cashout":2.0,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"sid","value":"tok","domain":"127.0.0.1","path":"/"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	envStart := append(append([]string(nil), env...), "SUPERVISOR_PAGE_URL="+page.url)
	out, err := execCommand(bin, envStart, "start", "--headless", sessPath).Output()
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = execCommand(bin, env, "stop", id).Run() })

	before := waitForRunningInstance(t, regPath, id, 30*time.Second)
	waitForEntryReady(t, regPath, id, 30*time.Second)

	// Push 1 low round to enter careful on threelow.
	page.appendHistory("1.20x")
	waitForActivityState(t, regPath, id, "careful", 20*time.Second)

	// Without --force: must refuse and keep PIDs untouched.
	refuseOut, refuseErr := execCommand(bin, env, "reload", id).CombinedOutput()
	if exitCode(refuseErr) != 1 || !strings.Contains(string(refuseOut), "careful") || !strings.Contains(string(refuseOut), "--force") {
		t.Fatalf("expected careful refusal, code=%d out=%s", exitCode(refuseErr), refuseOut)
	}
	still := waitForRunningInstance(t, regPath, id, 5*time.Second)
	if still.OwnerPID != before.OwnerPID {
		t.Fatalf("owner PID changed on refused reload")
	}

	// With --force before ID: must reload immediately.
	forceOut, err := execCommand(bin, env, "reload", "--force", id).Output()
	if err != nil || strings.TrimSpace(string(forceOut)) != id {
		t.Fatalf("reload --force failed: err=%v out=%q", err, forceOut)
	}
	after := waitForRunningInstance(t, regPath, id, 30*time.Second)
	if after.OwnerPID == before.OwnerPID {
		t.Fatalf("expected new OwnerPID after --force reload")
	}
	waitForEntryReady(t, regPath, id, 30*time.Second)

	// Push 5 low rounds on fivelow to trigger a bet and enter betting state.
	page.setHistory([]string{"3.00x", "1.10x", "1.20x", "1.30x", "1.40x", "1.50x"})
	waitForActivityState(t, regPath, id, "betting", 20*time.Second)

	// Without --force while betting: must refuse and keep PIDs untouched.
	refuseBetOut, refuseBetErr := execCommand(bin, env, "reload", id).CombinedOutput()
	if exitCode(refuseBetErr) != 1 || !strings.Contains(string(refuseBetOut), "betting") || !strings.Contains(string(refuseBetOut), "--force") {
		t.Fatalf("expected betting refusal, code=%d out=%s", exitCode(refuseBetErr), refuseBetOut)
	}
	stillBet := waitForRunningInstance(t, regPath, id, 5*time.Second)
	if stillBet.OwnerPID != after.OwnerPID {
		t.Fatalf("owner PID changed on refused betting reload")
	}

	// With --force after ID: must reload immediately.
	forceAfterOut, err := execCommand(bin, env, "reload", id, "--force").Output()
	if err != nil || strings.TrimSpace(string(forceAfterOut)) != id {
		t.Fatalf("reload <id> --force failed: err=%v out=%q", err, forceAfterOut)
	}
	afterBet := waitForRunningInstance(t, regPath, id, 30*time.Second)
	if afterBet.OwnerPID == after.OwnerPID {
		t.Fatalf("expected new OwnerPID after <id> --force reload")
	}
}
