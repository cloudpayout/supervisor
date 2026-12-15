package integration

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStartAviatorBetAmountRefusals(t *testing.T) {
	bin := supervisorBin(t)
	secret := "bet-amount-secret-cookie"

	for _, casino := range []string{"onewin", "brazino"} {
		t.Run(casino, func(t *testing.T) {
			env, regPath := isolatedEnv(t)
			cases := []struct {
				name    string
				data    string
				wantErr string
			}{
				{"missing", `{"auto_cashout":2.35,"strategy":"fivelow"}`, "bet_amount is required"},
				{"null", `{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":null}`, "bet_amount is required"},
				{"zero", `{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":0}`, "bet_amount must be a positive number"},
				{"negative", `{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":-5}`, "bet_amount must be a positive number"},
				{"string", `{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":"5.00"}`, "session file:"},
				{"unknown_key", `{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5,"pane":1}`, "unknown field"},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					file := writeSession(t, `{"casino":"`+casino+`","game":"aviator","disable_betting":false,"data":`+tc.data+`,"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/"}]}`)
					cmd := exec.Command(bin, "start", "--headless", file)
					cmd.Env = env
					var outBuf, errBuf bytes.Buffer
					cmd.Stdout = &outBuf
					cmd.Stderr = &errBuf
					err := cmd.Run()
					if err == nil || exitCode(err) == 0 {
						t.Fatalf("expected parse failure, got stdout=%q stderr=%q", outBuf.String(), errBuf.String())
					}
					if outBuf.Len() != 0 {
						t.Fatalf("expected empty stdout on failure, got %q", outBuf.String())
					}
					if !strings.Contains(errBuf.String(), tc.wantErr) {
						t.Fatalf("expected %q in stderr, got %q", tc.wantErr, errBuf.String())
					}
					if strings.Contains(errBuf.String(), secret) {
						t.Fatalf("stderr leaked secret cookie: %q", errBuf.String())
					}
				})
			}
			if raw, err := os.ReadFile(regPath); err == nil && bytes.Contains(raw, []byte(`"id"`)) {
				t.Fatalf("registry contains unexpected instance: %s", raw)
			}
		})
	}
}

func TestOnewinAviatorBetAmountConfigured(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	for _, tc := range []struct {
		name      string
		demo      bool
		betJSON   string
		wantEvent string
	}{
		{"real_int", false, "5", "5.00"},
		{"demo_decimal", true, "12.5", "12.50"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			secret := "bet-ow-" + tc.name
			page := newCasinoStandIn(t, "onewin", "session-id", secret)
			env, regPath := isolatedEnv(t)
			env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
			demoPart := ""
			if tc.demo {
				demoPart = `"demo":true,`
			}
			file := writeSession(t, `{
				"casino":"onewin",
		"game":"aviator","disable_betting":false,`+demoPart+`"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":`+tc.betJSON+`},
				"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
			}`)
			id := startCasino(t, bin, env, file)
			t.Cleanup(func() { stopID(t, bin, env, id) })
			inst := waitEntry(t, regPath, id, "ready")
			assertStatusRunning(t, bin, env, id)
			waitStandInEvent(t, page, "bet-amount", tc.wantEvent)

			shot := exec.Command(bin, "screenshot", id)
			shot.Env = env
			shotOut, err := shot.CombinedOutput()
			if err != nil {
				t.Fatalf("screenshot: %v %s", err, shotOut)
			}
			if strings.Contains(string(shotOut), secret) {
				t.Fatalf("screenshot output leaked secret")
			}
			assertNoLiveForCasino(t, "onewin", inst.LogPath)
			if raw, err := os.ReadFile(inst.LogPath); err == nil && strings.Contains(string(raw), secret) {
				t.Fatalf("worker log leaked secret cookie")
			}
			stopID(t, bin, env, id)
			waitGoneWithin(t, regPath, id, 15*time.Second)
		})
	}
}

func TestBrazinoAviatorBetAmountSpanishComma(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireHeadlessShell(t)
	bin := supervisorBin(t)
	secret := "bet-braz-comma"
	page := newCasinoStandIn(t, "brazino", "session-id", secret)
	page.betCommaDecimal = true
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
	file := writeSession(t, `{
		"casino":"brazino",
		"game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":12.5},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	inst := waitEntry(t, regPath, id, "ready")
	waitStandInEvent(t, page, "bet-amount", "12,50")
	assertNoLiveForCasino(t, "brazino", inst.LogPath)
	if raw, err := os.ReadFile(inst.LogPath); err == nil && strings.Contains(string(raw), secret) {
		t.Fatalf("worker log leaked secret cookie")
	}
	stopID(t, bin, env, id)
	waitGoneWithin(t, regPath, id, 15*time.Second)
}

func TestAviatorBetAmountClampAndRejectTeardown(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	for _, tc := range []struct {
		name      string
		casino    string
		betAmount string
		setup     func(*standIn)
	}{
		{"onewin_below_min", "onewin", "2", func(s *standIn) { s.minBet = 10 }},
		{"onewin_above_max", "onewin", "500", func(s *standIn) { s.maxBet = 100 }},
		{"brazino_rejected", "brazino", "5", func(s *standIn) { s.rejectBetAmount = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			secret := "bet-fail-" + tc.name
			page := newCasinoStandIn(t, tc.casino, "session-id", secret)
			tc.setup(page)
			env, regPath := isolatedEnv(t)
			env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
			file := writeSession(t, `{
				"casino":"`+tc.casino+`","game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":`+tc.betAmount+`},
				"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
			}`)
			id := startCasino(t, bin, env, file)
			waitGoneWithin(t, regPath, id, 30*time.Second)
			assertStatusGone(t, bin, env, id)
			if entries, _ := os.ReadDir(profilesDir(env)); len(entries) != 0 {
				t.Fatalf("profile remains after failed bet_amount: %d", len(entries))
			}
			logPath := filepath.Join(filepath.Dir(regPath), "logs", id+".log")
			assertNoLiveForCasino(t, tc.casino, logPath)
			if raw, err := os.ReadFile(logPath); err == nil && strings.Contains(string(raw), secret) {
				t.Fatalf("worker log leaked secret cookie")
			}
		})
	}
}

func TestAviatorBetAmountDriftStopsInstance(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireHeadlessShell(t)
	bin := supervisorBin(t)

	for _, casino := range []string{"onewin", "brazino"} {
		t.Run(casino, func(t *testing.T) {
			secret := "bet-drift-" + casino
			page := newCasinoStandIn(t, casino, "session-id", secret)
			page.setHistory([]string{"1.10x"})
			env, regPath := isolatedEnv(t)
			env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
			file := writeSession(t, `{
				"casino":"`+casino+`","game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
				"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
			}`)
			id := startCasino(t, bin, env, file)
			inst := waitEntry(t, regPath, id, "ready")

			page.mu.Lock()
			page.breakBetAmount = true
			page.mu.Unlock()
			time.Sleep(800 * time.Millisecond)
			page.appendHistory("1.20x")

			waitGoneWithin(t, regPath, id, 25*time.Second)
			if _, err := os.Stat(inst.ProfileDir); !os.IsNotExist(err) {
				t.Fatalf("profile remains after bet_amount drift: %v", err)
			}
			for _, ev := range page.eventsCopy() {
				if ev.kind == "bet-placed" {
					t.Fatalf("bet should not be placed after bet_amount drift")
				}
			}
			if raw, err := os.ReadFile(inst.LogPath); err == nil && strings.Contains(string(raw), secret) {
				t.Fatalf("worker log leaked secret cookie")
			}
		})
	}
}
