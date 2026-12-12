package integration

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestGameScoresAccumulatedRollingStrip(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "scores-roll"
	page := newStandIn(t, "session-id", secret)
	page.setVisibleCap(2)
	page.setHistory([]string{"1.10x", "2.50x"})
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
	file := writeSession(t, `{
		"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"threelow"},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")

	deadline := time.Now().Add(8 * time.Second)
	var first string
	var err error
	for time.Now().Before(deadline) {
		first, _, err = runGameScores(bin, env, id)
		if err == nil && first == "1.10x\n2.50x\n" {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if first != "1.10x\n2.50x\n" {
		t.Fatalf("seed stdout %q err %v log %s", first, err, debugLog(t, regPath, id))
	}

	page.appendHistory("4.00x")
	deadline = time.Now().Add(8 * time.Second)
	var second string
	for time.Now().Before(deadline) {
		second, _, err = runGameScores(bin, env, id)
		if err == nil && second == "1.10x\n2.50x\n4.00x\n" {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if second != "1.10x\n2.50x\n4.00x\n" {
		t.Fatalf("accumulated stdout %q err %v", second, err)
	}

	resp, err := http.Get(page.url + "supervisor-history")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	visible := string(raw)
	if strings.Contains(visible, "1.10x") || !strings.Contains(visible, "2.50x") || !strings.Contains(visible, "4.00x") {
		t.Fatalf("visible strip %s", visible)
	}
	if strings.Count(strings.TrimRight(second, "\n"), "\n")+1 < 3 {
		t.Fatalf("expected dropped pill retained: %q", second)
	}
	assertStatusRunning(t, bin, env, id)
}
