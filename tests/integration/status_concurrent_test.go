//go:build slow

package integration

import (
	"strings"
	"testing"
	"time"
)

func TestStatusReflectsConcurrentChanges(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	env, _ := isolatedEnv(t)
	id := startHeadless(t, bin, env)
	t.Cleanup(func() { stopID(t, bin, env, id) })

	done := make(chan string, 1)
	go func() {
		done <- runStatusOnce(t, bin, env)
	}()
	time.Sleep(500 * time.Millisecond)
	stopID(t, bin, env, id)
	out := <-done
	if strings.Contains(out, id) && strings.Count(out, id) > 4 {
		t.Fatalf("duplicate id rows: %s", out)
	}
}
