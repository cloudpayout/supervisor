package integration

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestStartDisableBettingRefusalsFast(t *testing.T) {
	bin := supervisorBin(t)
	secret := "disable-betting-secret-cookie"

	for _, casino := range []string{"onewin", "brazino"} {
		t.Run(casino, func(t *testing.T) {
			env, regPath := isolatedEnv(t)
			cases := []struct {
				name    string
				body    string
				wantErr string
			}{
				{
					"missing",
					`{"casino":"` + casino + `","game":"aviator","data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"session-id","value":"` + secret + `","domain":"127.0.0.1","path":"/"}]}`,
					"disable_betting is required",
				},
				{
					"null",
					`{"casino":"` + casino + `","game":"aviator","disable_betting":null,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"session-id","value":"` + secret + `","domain":"127.0.0.1","path":"/"}]}`,
					"disable_betting is required",
				},
				{
					"string_true",
					`{"casino":"` + casino + `","game":"aviator","disable_betting":"true","data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"session-id","value":"` + secret + `","domain":"127.0.0.1","path":"/"}]}`,
					"disable_betting must be a boolean",
				},
				{
					"string_false",
					`{"casino":"` + casino + `","game":"aviator","disable_betting":"false","data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"session-id","value":"` + secret + `","domain":"127.0.0.1","path":"/"}]}`,
					"disable_betting must be a boolean",
				},
				{
					"number_zero",
					`{"casino":"` + casino + `","game":"aviator","disable_betting":0,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"session-id","value":"` + secret + `","domain":"127.0.0.1","path":"/"}]}`,
					"disable_betting must be a boolean",
				},
				{
					"number_one",
					`{"casino":"` + casino + `","game":"aviator","disable_betting":1,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"session-id","value":"` + secret + `","domain":"127.0.0.1","path":"/"}]}`,
					"disable_betting must be a boolean",
				},
				{
					"array",
					`{"casino":"` + casino + `","game":"aviator","disable_betting":[],"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"session-id","value":"` + secret + `","domain":"127.0.0.1","path":"/"}]}`,
					"disable_betting must be a boolean",
				},
				{
					"object",
					`{"casino":"` + casino + `","game":"aviator","disable_betting":{},"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"session-id","value":"` + secret + `","domain":"127.0.0.1","path":"/"}]}`,
					"disable_betting must be a boolean",
				},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					file := writeSession(t, tc.body)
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

func TestStartHelpDocumentsDisableBettingFast(t *testing.T) {
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)
	cmd := exec.Command(bin, "start", "--help")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("start --help: %v %s", err, out)
	}
	text := string(out)
	if !strings.Contains(text, "disable_betting") {
		t.Fatalf("start --help missing disable_betting documentation: %s", text)
	}
}
