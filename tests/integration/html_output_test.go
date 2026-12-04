//go:build slow

package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTMLOutputParent(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	id := startHeadless(t, bin, env)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	waitRunning(t, regPath, id)
	work := t.TempDir()
	captures := filepath.Join(work, "captures")
	if err := os.Mkdir(captures, 0o755); err != nil {
		t.Fatal(err)
	}
	printed := runHTML(t, bin, env, work, id, "-o", "captures")
	if !strings.HasPrefix(printed, "captures"+string(os.PathSeparator)) && printed != filepath.Join("captures", "document") {
		t.Fatalf("printed %q", printed)
	}
	assertBundle(t, filepath.Join(work, printed))
	entries, err := os.ReadDir(work)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() && e.Name() != "captures" && !strings.HasPrefix(e.Name(), ".") {
			t.Fatalf("unexpected cwd entry %s", e.Name())
		}
	}
}
