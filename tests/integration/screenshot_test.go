//go:build slow

package integration

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestScreenshotDefaultWritesPNG(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	id := startHeadless(t, bin, env)
	t.Cleanup(func() { stopID(t, bin, env, id) })
	before := waitRunning(t, regPath, id)

	work := t.TempDir()
	first := runScreenshot(t, bin, env, work, id)
	assertPNG(t, filepath.Join(work, first))
	after := waitRunning(t, regPath, id)
	if after.OwnerPID != before.OwnerPID || after.BrowserPID != before.BrowserPID {
		t.Fatalf("pids changed: before %+v after %+v", before, after)
	}

	second := runScreenshot(t, bin, env, work, id)
	if second == first {
		t.Fatalf("second capture reused %s", first)
	}
	firstBytes, err := os.ReadFile(filepath.Join(work, first))
	if err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(filepath.Join(work, first))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstBytes, again) {
		t.Fatal("first png changed")
	}
	assertPNG(t, filepath.Join(work, second))
	still := waitRunning(t, regPath, id)
	if still.OwnerPID != before.OwnerPID || still.BrowserPID != before.BrowserPID {
		t.Fatalf("pids changed after second capture: %+v", still)
	}
}

func TestScreenshotTwoHeadlessInstances(t *testing.T) {
	requireChrome(t)
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)
	a := startHeadless(t, bin, env)
	b := startHeadless(t, bin, env)
	t.Cleanup(func() {
		stopID(t, bin, env, a)
		stopID(t, bin, env, b)
	})
	beforeA := waitRunning(t, regPath, a)
	beforeB := waitRunning(t, regPath, b)
	work := t.TempDir()
	fileA := runScreenshot(t, bin, env, work, a)
	fileB := runScreenshot(t, bin, env, work, b)
	assertPNG(t, filepath.Join(work, fileA))
	assertPNG(t, filepath.Join(work, fileB))
	afterA := waitRunning(t, regPath, a)
	afterB := waitRunning(t, regPath, b)
	if afterA.OwnerPID != beforeA.OwnerPID || afterA.BrowserPID != beforeA.BrowserPID {
		t.Fatalf("instance a pids changed")
	}
	if afterB.OwnerPID != beforeB.OwnerPID || afterB.BrowserPID != beforeB.BrowserPID {
		t.Fatalf("instance b pids changed")
	}
}
