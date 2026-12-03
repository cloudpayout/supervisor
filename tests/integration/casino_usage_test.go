package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCasinoStartUsage(t *testing.T) {
	bin := supervisorBin(t)

	specs := []struct {
		casino      string
		badSessions []string
	}{
		{
			casino: "onewin",
			badSessions: []string{
				`{"cookies":[{"name":"session-id","value":"SECRET"}]}`,
				`{"casino":"Onewin","cookies":[{"name":"session-id","value":"SECRET"}]}`,
			},
		},
		{
			casino: "brazino",
			badSessions: []string{
				`{"casino":"Brazino","cookies":[{"name":"session-id","value":"SECRET"}]}`,
				`{"casino":"brazino777","cookies":[{"name":"session-id","value":"SECRET"}]}`,
			},
		},
	}

	for _, spec := range specs {
		t.Run(spec.casino, func(t *testing.T) {
			env, regPath := isolatedEnv(t)
			secret := spec.casino + "-usage-secret"
			file := writeSession(t, `{"casino":"`+spec.casino+`"`+sessionData(spec.casino)+`,"cookies":[{"name":"session-id","value":"`+secret+`","domain":"127.0.0.1"}]}`)

			cases := [][]string{
				{"start", "--session-file", file},
				{"start", "--session-file=" + file},
				{"start", "--casino", spec.casino, file},
			}
			if spec.casino == "onewin" {
				cases = append(cases,
					[]string{"start", "--casino", "Onewin", file},
					[]string{"start", "--headed", file},
					[]string{"start", file, "extra"},
					[]string{"start", "--casino", "onewin"},
				)
			} else {
				cases = append(cases, []string{"start", file, "extra"})
			}
			for _, args := range cases {
				cmd := exec.Command(bin, args...)
				cmd.Env = env
				out, err := cmd.CombinedOutput()
				if exitCode(err) != 2 {
					t.Fatalf("%v exit %d output %s", args, exitCode(err), out)
				}
				if strings.Contains(string(out), secret) {
					t.Fatalf("%v leaked the cookie value: %s", args, out)
				}
			}

			missingPath := filepath.Join(t.TempDir(), "missing.json")
			missing := exec.Command(bin, "start", missingPath)
			missing.Env = env
			out, err := missing.CombinedOutput()
			if err == nil || exitCode(err) == 0 {
				t.Fatalf("missing file exit %d output %s", exitCode(err), out)
			}
			if strings.Contains(string(out), secret) {
				t.Fatalf("missing file leaked the cookie value: %s", out)
			}

			for _, bodyTemplate := range spec.badSessions {
				body := strings.Replace(bodyTemplate, "SECRET", secret, 1)
				path := writeSession(t, body)
				cmd := exec.Command(bin, "start", path)
				cmd.Env = env
				out, err = cmd.CombinedOutput()
				if err == nil || exitCode(err) == 0 {
					t.Fatalf("%s started: %s", path, out)
				}
				if strings.Contains(string(out), secret) {
					t.Fatalf("bad file leaked the cookie value: %s", out)
				}
			}

			if _, err := os.Stat(regPath); err == nil {
				doc := readDoc(t, regPath)
				if len(doc.Instances) != 0 {
					t.Fatalf("registry has %+v", doc.Instances)
				}
			}
			entries, _ := os.ReadDir(profilesDir(env))
			if len(entries) != 0 {
				t.Fatalf("profiles left behind: %d", len(entries))
			}
		})
	}
}
