//go:build slow

package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cloudpayout/supervisor/internal/registry"
)

func TestCasinoScreenshotShowsBalance(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)

	t.Run("onewin", func(t *testing.T) {
		secret := "shot-secret-value"
		page := newStandIn(t, "session-id", secret)
		env, regPath := isolatedEnv(t)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := casinoSessionFile(t, "onewin", secret)
		id := startCasino(t, bin, env, file)
		t.Cleanup(func() { stopID(t, bin, env, id) })
		before := waitRunning(t, regPath, id)
		waitEntry(t, regPath, id, "ready")
		assertStatusRunning(t, bin, env, id)
		assertScreenshotBalance(t, bin, env, regPath, before, id, secret, 255, 0, 0)
		if !sawShown(page) {
			t.Fatal("shown page did not include balance")
		}
		stopID(t, bin, env, id)
		assertStatusGone(t, bin, env, id)

		withheld := newStandIn(t, "session-id", "not-this")
		env2, reg2 := isolatedEnv(t)
		env2 = append(env2, "SUPERVISOR_PAGE_URL="+withheld.url)
		plain := writeSession(t, `{"casino":"onewin","game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"session-id","value":"different","domain":"127.0.0.1","path":"/"}]}`)
		id2 := startCasino(t, bin, env2, plain)
		t.Cleanup(func() { stopID(t, bin, env2, id2) })
		waitRunning(t, reg2, id2)
		waitEntry(t, reg2, id2, "ready")
		assertStatusRunning(t, bin, env2, id2)
		before2 := waitRunning(t, reg2, id2)
		assertScreenshotBalance(t, bin, env2, reg2, before2, id2, "", 0, 0, 255)
		if sawShown(withheld) {
			t.Fatal("withheld page included balance")
		}
		stopID(t, bin, env2, id2)
		assertStatusGone(t, bin, env2, id2)
	})

	t.Run("brazino", func(t *testing.T) {
		secret := "brazino-shot-secret"
		env, regPath := isolatedEnv(t)
		page := newCasinoStandIn(t, "brazino", "session-id", secret)
		env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
		file := casinoSessionFile(t, "brazino", secret)
		id := startCasino(t, bin, env, file)
		t.Cleanup(func() { stopID(t, bin, env, id) })
		before := waitRunning(t, regPath, id)
		waitEntry(t, regPath, id, "ready")
		assertStatusRunning(t, bin, env, id)
		assertScreenshotBalance(t, bin, env, regPath, before, id, secret, 255, 0, 0)
	})
}

func assertScreenshotBalance(t *testing.T, bin string, env []string, regPath string, before registry.Instance, id, secret string, r, g, b uint32) {
	t.Helper()
	work := t.TempDir()
	name := screenshotOnce(t, bin, env, work, id)
	if secret != "" && strings.Contains(name, secret) {
		t.Fatalf("filename contains the cookie value: %s", name)
	}
	if !pixelIs(t, filepath.Join(work, name), r, g, b) {
		t.Fatal("unexpected balance pixel color")
	}
	after := waitRunning(t, regPath, id)
	if after.OwnerPID != before.OwnerPID || after.BrowserPID != before.BrowserPID {
		t.Fatal("screenshot stopped the instance")
	}
	if _, err := os.Stat(before.ProfileDir); err != nil {
		t.Fatal("profile was removed by screenshot")
	}
	assertStatusRunning(t, bin, env, id)
}
