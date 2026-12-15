package integration

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/registry"
)

func TestStartGameSelectionRefusalsFast(t *testing.T) {
	bin := supervisorBin(t)
	secret := "luckyjet-parse-secret"

	cases := []struct {
		name    string
		body    string
		wantErr string
	}{
		{"missing_game", `{"casino":"onewin","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "game is required"},
		{"null_game", `{"casino":"onewin","game":null,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "game is required"},
		{"mixed_case_game", `{"casino":"onewin","game":"LuckyJet","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "lowercase ASCII"},
		{"hyphen_game", `{"casino":"onewin","game":"lucky-jet","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "lowercase ASCII"},
		{"brazino_luckyjet", `{"casino":"brazino","game":"luckyjet","disable_betting":false,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "not supported"},
		{"luckyjet_missing_data", `{"casino":"onewin","game":"luckyjet","disable_betting":false,"cookies":[{"name":"a","value":"` + secret + `"}]}`, "data is required"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env, regPath := isolatedEnv(t)
			file := writeSession(t, tc.body)
			cmd := exec.Command(bin, "start", "--headless", file)
			cmd.Env = env
			var outBuf, errBuf bytes.Buffer
			cmd.Stdout = &outBuf
			cmd.Stderr = &errBuf
			err := cmd.Run()
			if err == nil || exitCode(err) == 0 {
				t.Fatalf("expected failure, got stdout=%q stderr=%q", outBuf.String(), errBuf.String())
			}
			if outBuf.Len() != 0 {
				t.Fatalf("expected empty stdout, got %q", outBuf.String())
			}
			if !strings.Contains(errBuf.String(), tc.wantErr) {
				t.Fatalf("stderr=%q want %q", errBuf.String(), tc.wantErr)
			}
			if strings.Contains(errBuf.String(), secret) {
				t.Fatalf("stderr leaked secret: %q", errBuf.String())
			}
			if raw, err := os.ReadFile(regPath); err == nil && bytes.Contains(raw, []byte(`"id"`)) {
				t.Fatalf("registry contains unexpected instance: %s", raw)
			}
		})
	}
}

func TestLuckyJetSessionInfoAndGameScoresRefusalFast(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	pid := os.Getpid()
	writeRegistry(t, regPath, registry.Document{
		SchemaVersion: registry.SchemaVersionV2,
		Instances: []registry.Instance{
			{
				ID:         "lj-enter",
				State:      registry.StateRunning,
				CreatedAt:  time.Date(2026, 12, 13, 23, 0, 0, 0, time.UTC),
				ProfileDir: t.TempDir(),
				OwnerPID:   pid,
				BrowserPID: pid,
				Casino:     "onewin",
				Game:       "luckyjet",
				Entry:      "entering",
			},
			{
				ID:         "lj-ready",
				State:      registry.StateRunning,
				CreatedAt:  time.Date(2026, 12, 13, 23, 5, 0, 0, time.UTC),
				ProfileDir: t.TempDir(),
				OwnerPID:   pid,
				BrowserPID: pid,
				Casino:     "onewin",
				Game:       "luckyjet",
				Entry:      "ready",
				Strategy:   "threelow",
			},
		},
	})

	// Entering instance: game scores refuses with "luckyjet not ready", session info prints game: luckyjet + nulls.
	stdout, stderr, err := runGameScores(bin, env, "lj-enter")
	if exitCode(err) != 1 || stdout != "" || !strings.Contains(stderr, "luckyjet not ready") {
		t.Fatalf("entering game scores: err=%v stdout=%q stderr=%q", err, stdout, stderr)
	}
	infoOut, infoErr, code := runSupervisor(t, bin, env, "session", "info", "lj-enter")
	if code != 0 || infoErr != "" {
		t.Fatalf("entering session info: code=%d stderr=%q", code, infoErr)
	}
	wantEnter := "casino: onewin\ngame: luckyjet\nstrategy: null\ndate: 2026-12-13 23:00\nstate: null\nbalance: null\n"
	if infoOut != wantEnter {
		t.Fatalf("entering session info:\ngot:\n%s\nwant:\n%s", infoOut, wantEnter)
	}

	// Ready instance (no socket): session info still exits 0 with balance: null.
	infoOut2, infoErr2, code2 := runSupervisor(t, bin, env, "session", "info", "lj-ready")
	if code2 != 0 || infoErr2 != "" {
		t.Fatalf("ready session info: code=%d stderr=%q", code2, infoErr2)
	}
	wantReady := "casino: onewin\ngame: luckyjet\nstrategy: threelow\ndate: 2026-12-13 23:05\nstate: null\nbalance: null\n"
	if infoOut2 != wantReady {
		t.Fatalf("ready session info:\ngot:\n%s\nwant:\n%s", infoOut2, wantReady)
	}
}
