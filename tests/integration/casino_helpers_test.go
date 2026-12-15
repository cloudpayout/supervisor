package integration

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func startCasino(t *testing.T, bin string, env []string, file string) string {
	t.Helper()
	cmd := exec.Command(bin, "start", file, "--headless")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("start: %v %s", err, out)
	}
	id := strings.TrimSpace(string(out))
	if id == "" {
		t.Fatal("missing id")
	}
	return id
}

func sawShown(page *standIn) bool {
	for _, hit := range page.hitsCopy() {
		if hit.shown {
			return true
		}
	}
	return false
}

func assertNoLiveForCasino(t *testing.T, casino, logPath string) {
	t.Helper()
	raw, err := os.ReadFile(logPath)
	if err != nil {
		return
	}
	text := string(raw)
	switch casino {
	case "onewin":
		if strings.Contains(text, "1win.com") {
			t.Fatalf("worker log mentions 1win.com: %s", raw)
		}
	case "brazino":
		if strings.Contains(text, "brazino777.mx") {
			t.Fatalf("worker log mentions live brazino host: %s", raw)
		}
	default:
		t.Fatalf("unknown casino %q", casino)
	}
}

func newCasinoStandIn(t *testing.T, casino, name, value string) *standIn {
	t.Helper()
	page := newStandIn(t, name, value)
	if casino == "brazino" {
		page.directLaunch = true
	}
	return page
}

func sessionData(casino string) string {
	if casino == "onewin" || casino == "brazino" {
		return `,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5}`
	}
	return ""
}

func casinoSessionFile(t *testing.T, casino, secret string) string {
	t.Helper()
	return writeSession(t, `{"casino":"`+casino+`","game":"aviator","disable_betting":false,"disable_betting":false`+sessionData(casino)+`,"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/"}]}`)
}

func casinoSessionFileSecure(t *testing.T, casino, secret string) string {
	t.Helper()
	return writeSession(t, `{
		"casino":"`+casino+`","game":"aviator","disable_betting":false,"disable_betting":false`+sessionData(casino)+`,
		"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1","path":"/","secure":false}]
	}`)
}

func registryMustNotContain(t *testing.T, raw []byte, forbidden ...string) {
	t.Helper()
	for _, s := range forbidden {
		if bytes.Contains(raw, []byte(s)) {
			t.Fatalf("registry contains forbidden %q: %s", s, raw)
		}
	}
}
