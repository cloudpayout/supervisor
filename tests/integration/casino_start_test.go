//go:build slow

package integration

import (
	"testing"
)

func TestCasinoStartAppliesCookie(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)

	for _, tc := range []struct {
		casino           string
		checkHeadlessRow bool
	}{
		{casino: "onewin", checkHeadlessRow: true},
		{casino: "brazino"},
	} {
		t.Run(tc.casino, func(t *testing.T) {
			secret := tc.casino + "-start-secret"
			page := newCasinoStandIn(t, tc.casino, "session-id", secret)
			env, regPath := isolatedEnv(t)
			env = append(env, "SUPERVISOR_PAGE_URL="+page.url)
			file := casinoSessionFileSecure(t, tc.casino, secret)
			id := startCasino(t, bin, env, file)
			t.Cleanup(func() { stopID(t, bin, env, id) })
			waitRunning(t, regPath, id)
			inst := waitRunning(t, regPath, id)
			if inst.Casino != tc.casino {
				t.Fatalf("casino %q", inst.Casino)
			}
			if tc.checkHeadlessRow {
				if inst.Headless == nil || !*inst.Headless {
					t.Fatalf("headless flag not recorded: %+v", inst.Headless)
				}
			}
			waitEntry(t, regPath, id, "ready")
			if !sawShown(page) {
				t.Fatalf("stand-in did not show balance: %+v", page.hitsCopy())
			}
			assertNoLiveForCasino(t, tc.casino, inst.LogPath)

			withheld := newCasinoStandIn(t, tc.casino, "session-id", "other-value")
			env2, reg2 := isolatedEnv(t)
			env2 = append(env2, "SUPERVISOR_PAGE_URL="+withheld.url)
			plain := writeSession(t, `{"casino":"`+tc.casino+`","game":"aviator","disable_betting":false`+sessionData(tc.casino)+`,"cookies":[{"name":"session-id","value":"different","domain":"127.0.0.1","path":"/"}]}`)
			id2 := startCasino(t, bin, env2, plain)
			t.Cleanup(func() { stopID(t, bin, env2, id2) })
			waitRunning(t, reg2, id2)
			waitEntry(t, reg2, id2, "ready")
			if sawShown(withheld) {
				t.Fatalf("withheld page showed balance: %+v", withheld.hitsCopy())
			}
		})
	}
}
