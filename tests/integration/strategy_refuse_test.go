package integration

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestStartOnewinRejectsMissingStrategy(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	file := writeSession(t, `{"casino":"onewin","game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"bet_amount":5},"cookies":[{"name":"a","value":"hidden-cookie"}]}`)
	cmd := exec.Command(bin, "start", "--headless", file)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("accepted: %s", out)
	}
	if strings.Contains(string(out), "hidden-cookie") {
		t.Fatalf("secret in error: %s", out)
	}
	if raw, err := os.ReadFile(regPath); err == nil && strings.Contains(string(raw), `"id"`) {
		t.Fatalf("registry has an instance: %s", raw)
	}
}

func TestStartOnewinRejectsUnknownStrategy(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)
	for _, body := range []string{
		`{"casino":"onewin","game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"missing","bet_amount":5},"cookies":[{"name":"a","value":"hidden-cookie"}]}`,
		`{"casino":"onewin","game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"Nope","bet_amount":5},"cookies":[{"name":"a","value":"hidden-cookie"}]}`,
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
