package integration

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestOnewinAviatorAutoCashoutConfigured(t *testing.T) {
	if !slowTestsEnabled() {
		t.Skip("browser test; go test -tags slow ./tests/integration/")
	}
	requireChrome(t)
	bin := supervisorBin(t)
	secret := "cashout-secret-value"
	page := newStandIn(t, "session-id", secret)
	env, regPath := isolatedEnv(t)
	env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
	file := writeSession(t, `{
		"casino":"onewin","game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
	id := startCasino(t, bin, env, file)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitEntry(t, regPath, id, "ready")
	assertStatusRunning(t, bin, env, id)
	waitStandInEvent(t, page, "autocashout-pane", "automatic=1;switch=on;multiplier=2.35")
	assertNoLiveForCasino(t, "onewin", waitEntry(t, regPath, id, "ready").LogPath)
	for _, p := range page.pathsCopy() {
		if strings.Contains(p, "1win.com") {
			t.Fatalf("live path %s", p)
		}
	}
}

func TestStartOnewinRejectsMissingData(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	file := writeSession(t, `{"casino":"onewin","game":"aviator","disable_betting":false,"cookies":[{"name":"a","value":"hidden-cookie"}]}`)
	cmd := exec.Command(bin, "start", "--headless", file)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("start accepted missing data: %s", out)
	}
	text := string(out)
	if !strings.Contains(text, "data is required") {
		t.Fatalf("error: %s", text)
	}
	if strings.Contains(text, "hidden-cookie") {
		t.Fatal("error contains cookie value")
	}
	if raw, err := os.ReadFile(regPath); err == nil && bytes.Contains(raw, []byte(`"id"`)) {
		t.Fatalf("registry has an instance: %s", raw)
	}
}

func TestStartOnewinRejectsBadAutoCashout(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)
	for _, body := range []string{
		`{"casino":"onewin","game":"aviator","disable_betting":false,"data":{},"cookies":[{"name":"a","value":"hidden-cookie"}]}`,
		`{"casino":"onewin","game":"aviator","disable_betting":false,"data":{"auto_cashout":-1,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"hidden-cookie"}]}`,
		`{"casino":"onewin","game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5,"pane":1},"cookies":[{"name":"a","value":"hidden-cookie"}]}`,
	} {
		file := writeSession(t, body)
		cmd := exec.Command(bin, "start", "--headless", file)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("accepted %s: %s", body, out)
		}
		if strings.Contains(string(out), "hidden-cookie") {
			t.Fatalf("secret in error: %s", out)
		}
	}
}
