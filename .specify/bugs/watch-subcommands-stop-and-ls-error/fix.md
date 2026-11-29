# Bug Fix: CI watch ls/stop tests race on starting instances

- **Slug**: watch-subcommands-stop-and-ls-error
- **Fixed**: 2026-11-29T05:17:00-06:00
- **Assessment**: ./assessment.md
- **Status**: applied

## Summary

The four failing integration tests now wait until each headless instance is `running` in the registry before they start a watch or call `watch stop all`. That removes the race where CI still saw `starting` rows and the CLI either printed no URL or reported that no instances were running.

## Changes

| File | Change | Notes |
|------|--------|-------|
| `tests/integration/watch_ls_test.go` | modified | `TestWatchLsTwoActive` calls `waitRunning` for both IDs before background watches |
| `tests/integration/watch_stop_test.go` | modified | `TestWatchStopRemote`, `TestWatchStopAllTwo`, and `TestWatchStopAllNoWatches` call `waitRunning` before watch or stop-all |

## Diff Highlights (optional)

```go
env, regPath := isolatedEnv(t)
id1 := startHeadless(t, bin, env)
id2 := startHeadless(t, bin, env)
waitRunning(t, regPath, id1)
waitRunning(t, regPath, id2)
```

## Tests Added or Updated

- `tests/integration/watch_ls_test.go` `TestWatchLsTwoActive` — list runs only after both instances are running
- `tests/integration/watch_stop_test.go` `TestWatchStopRemote` — remote stop starts only after the instance is running
- `tests/integration/watch_stop_test.go` `TestWatchStopAllTwo` — bulk stop sees both running instances
- `tests/integration/watch_stop_test.go` `TestWatchStopAllNoWatches` — empty-watch summary sees both running instances

## Local Verification

- Commands run: `go test ./tests/integration/ -count=1 -timeout 300s -run 'Watch'` → pass (`ok github.com/cloudpayout/supervisor/tests/integration 7.747s`)
- Manual checks: none

## Deviations from Assessment

- `TestWatchStopAllNoWatches` also stops both instances in `t.Cleanup`. The assessment did not require teardown; the IDs were already needed for `waitRunning`, and cleanup matches the other two-instance tests.
- `startWatchBackground` was not changed. Callers wait before invoking it, which is the preferred remediation. Centralizing the wait inside the helper was optional.

## Follow-ups

- Re-run GitHub Actions default-checks on PR #24 after this change is pushed.
- `/speckit-bug-test slug=watch-subcommands-stop-and-ls-error`
