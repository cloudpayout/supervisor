//go:build slow

package integration

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestStrategyActivityStates(t *testing.T) {
	requireChrome(t)
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	for _, demo := range []bool{false, true} {
		demo := demo
		name := "real"
		if demo {
			name = "demo"
		}
		t.Run(name, func(t *testing.T) {
			secret := "states-" + name
			page := newStandIn(t, "session-id", secret)
			page.setHistory([]string{"3.00x"})
			env, regPath := isolatedEnv(t)
			env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
			demoField := ""
			if demo {
				demoField = `"demo":true,`
			}
			file := writeSession(t, `{
				"casino":"onewin",
		"game":"aviator","disable_betting":false,`+demoField+`"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
				"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
			}`)
			id := startCasino(t, bin, env, file)
			t.Cleanup(func() { stopID(t, bin, env, id) })
			waitEntry(t, regPath, id, "ready")

			waitSessionState(t, bin, env, id, "waiting")

			// First low round activates careful.
			appendStandInScore(t, page, "1.10x")
			waitSessionState(t, bin, env, id, "careful")

			// High round breaks streak -> waiting.
			appendStandInScore(t, page, "3.20x")
			waitSessionState(t, bin, env, id, "waiting")

			// 1..4 low rounds stay careful, 5th triggers betting.
			appendStandInScore(t, page, "1.05x")
			waitSessionState(t, bin, env, id, "careful")
			appendStandInScore(t, page, "1.15x")
			appendStandInScore(t, page, "1.25x")
			appendStandInScore(t, page, "1.35x")
			waitSessionState(t, bin, env, id, "careful")
			appendStandInScore(t, page, "1.45x")
			waitSessionState(t, bin, env, id, "betting")
			if countStandInEvents(page, "bet-placed") == 0 {
				t.Fatal("expected bet-placed event when entering betting state")
			}

			// Subsequent high round transitions back to waiting.
			appendStandInScore(t, page, "4.00x")
			waitSessionState(t, bin, env, id, "waiting")
		})
	}
}

func TestStrategyActivityStatesConcurrentIsolation(t *testing.T) {
	requireChrome(t)
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	pageA := newStandIn(t, "session-id", "secret-a")
	pageA.setHistory([]string{"3.00x"})
	pageB := newStandIn(t, "session-id", "secret-b")
	pageB.setHistory([]string{"3.00x"})

	env, regPath := isolatedEnv(t)
	envA := append(append([]string(nil), env...), "SUPERVISOR_PAGE_URL="+pageA.url)
	envB := append(append([]string(nil), env...), "SUPERVISOR_PAGE_URL="+pageB.url)

	fileA := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"secret-a","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	fileB := writeSession(t, `{
		"casino":"onewin",
		"game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"secret-b","domain":"127.0.0.1","path":"/","secure":false}]
	}`)

	idA := startCasino(t, bin, envA, fileA)
	t.Cleanup(func() { stopID(t, bin, env, idA) })
	idB := startCasino(t, bin, envB, fileB)
	t.Cleanup(func() { stopID(t, bin, env, idB) })

	waitEntry(t, regPath, idA, "ready")
	waitEntry(t, regPath, idB, "ready")

	waitSessionState(t, bin, env, idA, "waiting")
	waitSessionState(t, bin, env, idB, "waiting")

	// Advance A to careful while B stays waiting.
	appendStandInScore(t, pageA, "1.10x")
	waitSessionState(t, bin, env, idA, "careful")
	waitSessionState(t, bin, env, idB, "waiting")

	// Advance A to betting while B stays waiting.
	appendStandInScore(t, pageA, "1.20x")
	appendStandInScore(t, pageA, "1.30x")
	appendStandInScore(t, pageA, "1.40x")
	appendStandInScore(t, pageA, "1.50x")
	waitSessionState(t, bin, env, idA, "betting")
	waitSessionState(t, bin, env, idB, "waiting")
}

func waitSessionState(t *testing.T, bin string, env []string, id, want string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	var lastOut string
	for time.Now().Before(deadline) {
		stdout, stderr, code := runSessionInfo(t, bin, env, id)
		if code == 0 && stderr == "" {
			lastOut = stdout
			if strings.Contains(stdout, "\nstate: "+want+"\n") {
				return
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("instance %s did not reach state %q; last output:\n%s", id, want, lastOut)
}

func appendStandInScore(t *testing.T, page *standIn, score string) {
	t.Helper()
	resp, err := http.Get(page.url + "supervisor-history-append?value=" + url.QueryEscape(score))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
}
