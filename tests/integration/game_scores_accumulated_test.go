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
		"casino":"onewin",
		"game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")

	first, _, err := runGameScores(bin, env, id)
	if err != nil || first != "" {
		t.Fatalf("expected empty stdout on initial pre-load history, got %q err %v log %s", first, err, debugLog(t, regPath, id))
	}

	var want []string
	var second string
	for _, next := range []string{"4.00x", "5.00x", "6.00x"} {
		page.appendHistory(next)
		want = append(want, next)
		wantOut := strings.Join(want, "\n") + "\n"
		deadline := time.Now().Add(8 * time.Second)
		synced := false
		for time.Now().Before(deadline) {
			second, _, err = runGameScores(bin, env, id)
			if err == nil && second == wantOut {
				synced = true
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		if !synced {
			t.Fatalf("accumulated stdout %q want %q err %v", second, wantOut, err)
		}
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
	if strings.Contains(visible, "4.00x") || !strings.Contains(visible, "5.00x") || !strings.Contains(visible, "6.00x") {
		t.Fatalf("visible strip %s", visible)
	}
	if strings.Count(strings.TrimRight(second, "\n"), "\n")+1 != 3 {
		t.Fatalf("expected 3 live rounds retained: %q", second)
	}
	assertStatusRunning(t, bin, env, id)
}
