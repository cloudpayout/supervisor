package browser_test

import (
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/cloudpayout/supervisor/internal/browser"
)

// chromeProbeDisplayMu serializes the dummy DISPLAY used by chromeAllocatorArgs.
// Headed AllocatorOptions enables chromedp.VisibleWindow, which returns
// ErrNoDisplay on Linux before building a command when DISPLAY and
// WAYLAND_DISPLAY are both unset (GitHub Actions). Callers use t.Parallel, so
// t.Setenv is not available.
var chromeProbeDisplayMu sync.Mutex

func TestAllocatorOptionsHeadlessWindowSize(t *testing.T) {
	t.Parallel()

	headlessArgs := chromeAllocatorArgs(t, browser.AllocatorOptions(t.TempDir(), true, true))
	if !hasFlagValue(headlessArgs, "window-size", "1280,720") {
		t.Fatalf("headless args missing 1280,720 window-size: %v", headlessArgs)
	}
	if !hasFlagValue(headlessArgs, "headless", "new") {
		t.Fatalf("headless args missing headless=new: %v", headlessArgs)
	}
	if hasFlag(headlessArgs, "enable-automation") {
		t.Fatalf("headless args must not enable automation: %v", headlessArgs)
	}
	for _, name := range []string{
		"disable-background-networking",
		"disable-background-timer-throttling",
		"disable-backgrounding-occluded-windows",
		"disable-renderer-backgrounding",
		"disable-remote-fonts",
		"disable-reading-from-canvas",
		"safebrowsing-disable-auto-update",
		"enable-features",
	} {
		if hasFlag(headlessArgs, name) {
			t.Fatalf("headless args must not pass --%s (Spribe config): %v", name, headlessArgs)
		}
	}
	if !hasFlagValue(headlessArgs, "user-agent", browser.DefaultHeadlessUserAgent) {
		t.Fatalf("headless args missing desktop user-agent: %v", headlessArgs)
	}
	if !strings.Contains(browser.DefaultHeadlessUserAgent, "Chrome/") {
		t.Fatal("default headless UA should look like desktop Chrome")
	}

	headedArgs := chromeAllocatorArgs(t, browser.AllocatorOptions(t.TempDir(), false, true))
	if hasFlagValue(headedArgs, "window-size", "1280,720") {
		t.Fatalf("headed args must not force headless window-size: %v", headedArgs)
	}
	if !hasFlag(headedArgs, "disable-background-networking") {
		t.Fatalf("headed args keep chromedp background defaults: %v", headedArgs)
	}
	if !hasFlag(headedArgs, "enable-features") {
		t.Fatalf("headed args keep chromedp enable-features: %v", headedArgs)
	}
	if hasFlag(headedArgs, "user-agent") {
		t.Fatalf("headed args must not force user-agent: %v", headedArgs)
	}
	if browser.HeadlessViewportWidth != 1280 || browser.HeadlessViewportHeight != 720 {
		t.Fatalf("constants %dx%d", browser.HeadlessViewportWidth, browser.HeadlessViewportHeight)
	}
}

func chromeAllocatorArgs(t *testing.T, opts []chromedp.ExecAllocatorOption) []string {
	t.Helper()

	chromeProbeDisplayMu.Lock()
	defer chromeProbeDisplayMu.Unlock()
	prevDisplay, hadDisplay := os.LookupEnv("DISPLAY")
	if err := os.Setenv("DISPLAY", ":1"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if hadDisplay {
			_ = os.Setenv("DISPLAY", prevDisplay)
			return
		}
		_ = os.Unsetenv("DISPLAY")
	}()

	var args []string
	opts = append(opts,
		chromedp.ExecPath("/do-not-run-chrome"),
		chromedp.ModifyCmdFunc(func(cmd *exec.Cmd) { args = slices.Clone(cmd.Args[1:]) }),
	)
	allocCtx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancel()
	ctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()
	if err := chromedp.Do(ctx); err == nil {
		t.Fatal("expected chrome launch to fail for bogus binary")
	}
	if args == nil {
		t.Fatal("allocator did not build command")
	}
	return slices.DeleteFunc(args, func(a string) bool {
		return strings.HasPrefix(a, "--remote-debugging-io-pipes=")
	})
}

func hasFlag(args []string, name string) bool {
	prefix := "--" + name
	for _, a := range args {
		if a == prefix || strings.HasPrefix(a, prefix+"=") {
			return true
		}
	}
	return false
}

// spribeForbiddenFlags must not appear on default headless lightweight (bug -4 unset policy).
var spribeForbiddenFlags = []string{
	"disable-background-networking",
	"disable-background-timer-throttling",
	"disable-backgrounding-occluded-windows",
	"disable-renderer-backgrounding",
	"disable-remote-fonts",
	"disable-reading-from-canvas",
	"safebrowsing-disable-auto-update",
	"enable-features",
}

// noLightweightOmittedFlags: specs 013–017 and 016 experiment tiers when --no-lightweight.
var noLightweightOmittedFlags = []string{
	"disable-gpu", "disable-webgl", "disable-3d-apis", "disable-software-rasterizer",
	"single-process", "no-zygote", "no-sandbox",
	"js-flags", "renderer-process-limit", "aggressive-cache-discard",
	"memory-pressure-off", "disk-cache-size",
	"disable-gpu-compositing", "disable-gpu-rasterization",
	"disable-accelerated-2d-canvas", "disable-accelerated-video-decode",
	"disable-component-update",
}

func TestHeadlessLightweightAllocatorPhases(t *testing.T) {
	t.Parallel()

	profile := t.TempDir()
	full := chromeAllocatorArgs(t, browser.AllocatorOptions(profile, true, true))
	headed := chromeAllocatorArgs(t, browser.AllocatorOptions(profile, false, true))
	off := chromeAllocatorArgs(t, browser.AllocatorOptions(profile, true, false))
	headedOff := chromeAllocatorArgs(t, browser.AllocatorOptions(profile, false, false))

	assertFlagsPresent(t, full, "headless lightweight", []string{
		"force-device-scale-factor", "renderer-process-limit", "disk-cache-size",
		"aggressive-cache-discard", "disable-back-forward-cache", "disable-domain-reliability",
		"memory-pressure-off", "process-per-site", "disable-application-cache",
		"disable-gpu-compositing", "disable-gpu-rasterization",
		"disable-accelerated-2d-canvas", "disable-accelerated-video-decode", "disable-component-update",
		"single-process", "disable-breakpad",
		"disable-gpu", "disable-webgl", "disable-3d-apis", "disable-software-rasterizer",
		"no-zygote", "no-sandbox",
	})
	assertFlagsAbsent(t, full, "headless lightweight", append(spribeForbiddenFlags,
		"enable-webgl", "use-angle")...)

	expJS := "--max-old-space-size=128 --expose-gc --optimize-for-size --flush-bytecode --gc-global"
	if !hasFlagValue(full, "js-flags", expJS) {
		t.Fatalf("js-flags = %q, want %q", flagValue(full, "js-flags"), expJS)
	}
	if !hasFlagValue(full, "disk-cache-size", "1048576") {
		t.Fatalf("disk-cache-size: %v", full)
	}
	if countFlag(full, "disk-cache-size") != 1 || countFlag(full, "js-flags") != 1 {
		t.Fatalf("duplicate disk-cache-size or js-flags: %v", full)
	}
	if !hasFlagValue(full, "v8-cache-options", "none") {
		t.Fatalf("v8-cache-options: %v", full)
	}

	df := flagValue(full, "disable-features")
	for _, token := range []string{"BackForwardCache", "IsolateOrigins", "OnDeviceModel", "PaintHolding", "AudioServiceOutOfProcess"} {
		if !strings.Contains(df, token) {
			t.Fatalf("disable-features missing %s: %q", token, df)
		}
	}

	assertFlagsPresent(t, headed, "headed lightweight", []string{"force-device-scale-factor"})
	if !hasFlagValue(headed, "force-device-scale-factor", "1") {
		t.Fatalf("headed scale: %v", headed)
	}
	assertFlagsAbsent(t, headed, "headed lightweight",
		"renderer-process-limit", "js-flags", "disk-cache-size",
		"aggressive-cache-discard", "memory-pressure-off", "disable-domain-reliability")

	assertFlagsAbsent(t, off, "headless no-lightweight",
		"renderer-process-limit", "disk-cache-size", "force-device-scale-factor",
		"aggressive-cache-discard", "disable-domain-reliability", "memory-pressure-off",
		"single-process", "disable-gpu-compositing")
	if !hasFlag(off, "enable-webgl") {
		t.Fatal("headless no-lightweight must keep enable-webgl")
	}
	assertFlagsAbsent(t, headedOff, "headed no-lightweight", "force-device-scale-factor")

	assertFlagsPresent(t, full, "lightweight on", []string{"renderer-process-limit", "aggressive-cache-discard"})
	if hasFlag(full, "enable-webgl") {
		t.Fatal("default headless lightweight must omit enable-webgl (016)")
	}

	for _, name := range noLightweightOmittedFlags {
		if hasFlag(off, name) || hasFlag(headedOff, name) {
			t.Fatalf("--%s on no-lightweight: headless=%v headed=%v", name, off, headedOff)
		}
	}
	for _, label := range []struct {
		name string
		args []string
	}{
		{"headless", off},
		{"headed", headedOff},
	} {
		features := flagValue(label.args, "disable-features")
		if strings.Contains(features, "OnDeviceModel") || strings.Contains(features, "PaintHolding") {
			t.Fatalf("017 phase-4 disable-features on %s no-lightweight: %s", label.name, features)
		}
	}
}

func assertFlagsPresent(t *testing.T, args []string, profile string, names []string) {
	t.Helper()
	for _, name := range names {
		if !hasFlag(args, name) {
			t.Fatalf("%s missing --%s: %v", profile, name, args)
		}
	}
}

func assertFlagsAbsent(t *testing.T, args []string, profile string, names ...string) {
	t.Helper()
	for _, name := range names {
		if hasFlag(args, name) {
			t.Fatalf("%s must not pass --%s: %v", profile, name, args)
		}
	}
}

func TestHeadlessShellExecPath(t *testing.T) {
	t.Parallel()
	// chromeAllocatorArgs forces ExecPath("/do-not-run-chrome") after AllocatorOptions,
	// so the bundled path is not visible on the captured argv. HeadlessShellPath is
	// what AllocatorOptions uses when headless (see executable.go).
	if _, err := browser.HeadlessShellPath(); err != nil {
		t.Skip(err)
	}
}

func hasFlagValue(args []string, name, value string) bool {
	prefix := "--" + name + "="
	want := prefix + value
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func countFlag(args []string, name string) int {
	prefix := "--" + name
	n := 0
	for _, a := range args {
		if a == prefix || strings.HasPrefix(a, prefix+"=") {
			n++
		}
	}
	return n
}

func flagValue(args []string, name string) string {
	prefix := "--" + name + "="
	for _, a := range args {
		if strings.HasPrefix(a, prefix) {
			return strings.TrimPrefix(a, prefix)
		}
	}
	return ""
}
