# Bug Fix: CI default-checks missing chrome-headless-shell

- **Slug**: optimizing-browsers-error
- **Fixed**: 2026-11-25T00:15:00Z
- **Assessment**: ./assessment.md
- **Status**: applied

## Summary

Default-checks now runs `scripts/fetch-chrome-headless-shell.sh` before `go test` so headless integration tests find `bin/chrome-headless-shell`. Full Chrome install is unchanged for headed tests.

## Changes

| File | Change | Notes |
|------|--------|-------|
| `.github/workflows/default-checks.yml` | modified | New step after Install Chrome |

## Diff Highlights (optional)

```yaml
      - name: Provision chrome-headless-shell
        run: |
          sudo apt-get install -y unzip curl
          chmod +x scripts/fetch-chrome-headless-shell.sh
          ./scripts/fetch-chrome-headless-shell.sh
          test -x bin/chrome-headless-shell
          ./bin/chrome-headless-shell --version
```

## Tests Added or Updated

- None. Assessment: no new product tests; the workflow step is the regression lock.

## Local Verification

- Commands run: workflow YAML edit only. Did not re-run the full integration suite (needs a fresh CI runner and a network fetch of Chrome for Testing).
- Manual checks: `scripts/fetch-chrome-headless-shell.sh` exists and is the same script the new step invokes. Local `bin/chrome-headless-shell` was already provisioned earlier in this worktree.

## Deviations from Assessment

None. Preferred remediation applied. Full `google-chrome-stable` install kept for headed tests (open question in the assessment).

## Follow-ups

- Push and confirm the next `default-checks` run on `017-optimizing-browsers-4` is green.
- If tests still fail after the shell is present, triage allocator flags (`single-process`, `no-sandbox`) separately.

## Loop 1 — 2026-11-25T00:15:00Z

- **Trigger**: hypothesis changed
- **Formerly**: `optimizing-browsers-error-2`

### Bug Fix: headed argv tests fail without a display

#### Summary

`chromeAllocatorArgs` now sets `DISPLAY=:1` for the duration of each chromedp probe so headed `VisibleWindow` allocation builds a command on headless Linux CI. The bogus `ExecPath` still prevents a real browser launch.

#### Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/browser/chromedp_test.go` | modified | Dummy `DISPLAY` under a mutex around argv capture |

#### Diff Highlights (optional)

```go
chromeProbeDisplayMu.Lock()
defer chromeProbeDisplayMu.Unlock()
prevDisplay, hadDisplay := os.LookupEnv("DISPLAY")
if err := os.Setenv("DISPLAY", ":1"); err != nil {
    t.Fatal(err)
}
defer func() { /* restore or Unsetenv */ }()
```

#### Tests Added or Updated

- No new test. Existing `internal/browser` argv tests now pass when `DISPLAY` and `WAYLAND_DISPLAY` are unset.

#### Local Verification

- Commands run: `env -u DISPLAY -u WAYLAND_DISPLAY go test ./internal/browser/ -count=1` → pass
- Commands run: `go test ./internal/browser/ -count=1` → pass (host display left intact)

#### Deviations from Assessment

- Did not use `t.Setenv("DISPLAY", ":1")`. Every caller of `chromeAllocatorArgs` calls `t.Parallel()`, and `testing.T.Setenv` panics in parallel tests. A process-wide `os.Setenv` guarded by `chromeProbeDisplayMu` gives the same checkDisplay behavior and restores the previous value.

#### Follow-ups

- Push and confirm `default-checks` on PR #16 is green.
- `/speckit-bug-test slug=optimizing-browsers-error`

