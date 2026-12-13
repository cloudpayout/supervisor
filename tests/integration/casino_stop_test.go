//go:build slow

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/registry"
)

func TestCasinoStopRemovesProfile(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)

	for _, tc := range []struct {
		casino      string
		waitAviator bool
	}{
		{casino: "onewin", waitAviator: true},
		{casino: "brazino", waitAviator: true},
	} {
		t.Run(tc.casino, func(t *testing.T) {
			secret := tc.casino + "-stop-secret"
			page := newCasinoStandIn(t, tc.casino, "session-id", secret)
			env, regPath := isolatedEnv(t)
			env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
			file := casinoSessionFile(t, tc.casino, secret)
			id := startCasino(t, bin, env, file)
			waitRunning(t, regPath, id)
			var inst registry.Instance
			if tc.waitAviator {
				inst = waitEntry(t, regPath, id, "ready")
				assertStatusRunning(t, bin, env, id)
				work := t.TempDir()
				screenshotOnce(t, bin, env, work, id)
				if still := waitRunning(t, regPath, id); still.ID != id {
					t.Fatal("screenshot removed the instance")
				}
				assertStatusRunning(t, bin, env, id)
			} else {
				inst = waitRunning(t, regPath, id)
				assertStatusRunning(t, bin, env, id)
				work := t.TempDir()
				screenshotOnce(t, bin, env, work, id)
				assertStatusRunning(t, bin, env, id)
			}

			stopID(t, bin, env, id)
			assertStatusGone(t, bin, env, id)
			doc := readDoc(t, regPath)
			for _, row := range doc.Instances {
				if row.ID == id {
					t.Fatal("instance still registered")
				}
			}
			if _, err := os.Stat(inst.ProfileDir); !os.IsNotExist(err) {
				t.Fatalf("profile remains: %v", err)
			}
		})
	}
}

func TestCasinoFailedStartRemovesProfile(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)

	for _, casino := range []string{"onewin", "brazino"} {
		t.Run(casino, func(t *testing.T) {
			env, regPath := isolatedEnv(t)
			script := filepath.Join(t.TempDir(), "chrome")
			if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			env = append(env, "CHROME_PATH="+script)
			file := casinoSessionFile(t, casino, "unused")
			cmd := exec.Command(bin, "start", file, "--headless")
			cmd.Env = env
			out, err := cmd.CombinedOutput()
			if strings.Contains(string(out), "unused") {
				t.Fatalf("error includes the cookie value: %s", out)
			}
			if err == nil {
				lines := strings.Split(strings.TrimSpace(string(out)), "\n")
				id := lines[len(lines)-1]
				stopID(t, bin, env, id)
			}
			deadline := time.Now().Add(20 * time.Second)
			for {
				left := 0
				if _, statErr := os.Stat(regPath); statErr == nil {
					left = len(readDoc(t, regPath).Instances)
				}
				entries, _ := os.ReadDir(profilesDir(env))
				if left == 0 && len(entries) == 0 {
					return
				}
				if time.Now().After(deadline) {
					t.Fatalf("failed start left %d rows and %d profiles; start err=%v output=%s", left, len(entries), err, out)
				}
				time.Sleep(200 * time.Millisecond)
			}
		})
	}
}
