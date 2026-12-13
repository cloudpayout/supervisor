//go:build slow

package integration

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestCasinoSecretStaysOffTheRecord(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)

	for _, tc := range []struct {
		casino              string
		waitAviator         bool
		checkBrowserCmdline bool
		checkLogsCommand    bool
		registryForbidden   []string
	}{
		{
			casino:              "onewin",
			waitAviator:         true,
			checkBrowserCmdline: true,
			checkLogsCommand:    true,
			registryForbidden:   []string{"session-file", "1win.com"},
		},
		{
			casino:            "brazino",
			waitAviator:       true,
			checkLogsCommand:  true,
			registryForbidden: []string{"brazino777"},
		},
	} {
		t.Run(tc.casino, func(t *testing.T) {
			secret := tc.casino + "-record-secret"
			page := newCasinoStandIn(t, tc.casino, "session-id", secret)
			env, regPath := isolatedEnv(t)
			env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
			file := casinoSessionFile(t, tc.casino, secret)
			startCmd := exec.Command(bin, "start", file, "--headless")
			startCmd.Env = env
			startOut, err := startCmd.CombinedOutput()
			if err != nil {
				t.Fatalf("start: %v %s", err, startOut)
			}
			assertNoSecret(t, secret, startOut, "operator start output")
			id := strings.TrimSpace(string(startOut))
			t.Cleanup(func() { stopID(t, bin, env, id) })
			inst := waitRunning(t, regPath, id)
			if tc.waitAviator {
				waitEntry(t, regPath, id, "ready")
			}

			workerArgv := cmdline(t, inst.OwnerPID)
			if !bytes.Contains(workerArgv, []byte("--session-file")) || !bytes.Contains(workerArgv, []byte(file)) {
				t.Fatalf("worker argv missing the session path: %q", workerArgv)
			}
			assertNoSecret(t, secret, workerArgv, "worker cmdline")
			if tc.checkBrowserCmdline {
				assertNoSecret(t, secret, cmdline(t, inst.BrowserPID), "browser cmdline")
			}
			log, _ := os.ReadFile(inst.LogPath)
			assertNoSecret(t, secret, log, "worker log")
			if tc.checkLogsCommand {
				logsCmd := exec.Command(bin, "logs", id)
				logsCmd.Env = env
				logsOut, logsErr := logsCmd.CombinedOutput()
				if logsErr != nil {
					t.Fatalf("logs: %v %s", logsErr, logsOut)
				}
				assertNoSecret(t, secret, logsOut, "logs command")
			}
			raw, err := os.ReadFile(regPath)
			if err != nil {
				t.Fatal(err)
			}
			assertNoSecret(t, secret, raw, "registry")
			if !bytes.Contains(raw, []byte(`"casino":"`+tc.casino+`"`)) && !bytes.Contains(raw, []byte(`"casino": "`+tc.casino+`"`)) {
				t.Fatalf("registry missing casino: %s", raw)
			}
			registryMustNotContain(t, raw, append(tc.registryForbidden, file)...)

			work := t.TempDir()
			cmd := exec.Command(bin, "screenshot", id)
			cmd.Env = env
			cmd.Dir = work
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			assertNoSecret(t, secret, cmdline(t, cmd.Process.Pid), "screenshot cmdline")
			out, err := io.ReadAll(stdout)
			if waitErr := cmd.Wait(); err != nil || waitErr != nil {
				t.Fatalf("screenshot: %v %v", err, waitErr)
			}
			name := strings.TrimSpace(string(out))
			if strings.Contains(name, secret) {
				t.Fatalf("filename contains the cookie value: %s", name)
			}
			if _, err := os.Stat(filepath.Join(work, name)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func cmdline(t *testing.T, pid int) []byte {
	t.Helper()
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func assertNoSecret(t *testing.T, secret string, raw []byte, where string) {
	t.Helper()
	if bytes.Contains(raw, []byte(secret)) {
		t.Fatalf("%s contains the cookie value", where)
	}
}
