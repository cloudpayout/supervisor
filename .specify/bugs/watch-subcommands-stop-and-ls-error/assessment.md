# Bug Assessment: CI watch ls/stop integration tests fail on PR #24

- **Slug**: watch-subcommands-stop-and-ls-error
- **Created**: 2026-11-29T11:13:00-06:00
- **Source**: https://github.com/cloudpayout/supervisor/actions/runs/46255206170/job/141322149533?pr=24 (allowlisted host: `github.com`, fetched via `gh run view --log-failed`)
- **Verdict**: valid
- **Severity**: medium

## Report (verbatim or summarized)

GitHub Actions run **46255206170** on branch `feature/watch-stop-and-ls-subcommands` (PR #24: *feat(cli): watch ls and watch stop subcommands (spec 021)*) failed the **default-checks** job during `go test -json ./...`.

Four integration tests in `tests/integration` failed:

| Test | Failure |
|------|---------|
| `TestWatchLsTwoActive` | `watch_ls_test.go:42: timeout waiting for watch url` (12.64s) |
| `TestWatchStopRemote` | `watch_stop_test.go:68: EOF` (0.22s) |
| `TestWatchStopAllTwo` | `watch_stop_test.go:157: summary: "No instances are running.\n"` (0.55s) |
| `TestWatchStopAllNoWatches` | `watch_stop_test.go:188: stderr: "No instances are running.\n"` (0.01s) |

Other watch-related integration tests on the same run **passed**, including `TestWatchHeadlessPrintsURL`, `TestWatchSecondSessionRefused`, `TestScreenshotAfterWatchStop`, `TestWatchStopNotActive`, and `TestWatchStopNotFound`. Unit tests `TestWatchAdminGateStatusAndStop` and `TestWatchAdminSocketDispatch` also passed.

## Symptom

On CI, new spec-021 integration tests for `watch ls` and `watch stop` fail even though the underlying watch feature works in tests that synchronize on registry state. Locally checked-off subsets in the PR description pass; the full `./tests/integration/ -run Watch` suite fails in GitHub Actions.

## Reproduction

1. Check out PR #24 (`feature/watch-stop-and-ls-subcommands`).
2. Ensure headless Chrome is available (as in CI: `bin/chrome-headless-shell` or `CHROME_PATH`).
3. Run: `go test ./tests/integration/ -run 'TestWatchLsTwoActive|TestWatchStopRemote|TestWatchStopAllTwo|TestWatchStopAllNoWatches' -count=1`
4. On a host where `start --headless` takes longer to reach `running` in `instances.json`, the four tests fail with the errors above. Tests that call `waitRunning` after `startHeadless` continue to pass.

## Suspected Code Paths

- `tests/integration/watch_ls_test.go` — `TestWatchLsTwoActive`, `startWatchBackground` (no `waitRunning` after `startHeadless`)
- `tests/integration/watch_stop_test.go` — `TestWatchStopRemote`, `TestWatchStopAllTwo`, `TestWatchStopAllNoWatches` (same omission)
- `tests/integration/screenshot_test.go:81` — `waitRunning` helper used correctly by passing watch tests (e.g. `TestWatchHeadlessPrintsURL`, `TestWatchSecondSessionRefused`)
- `internal/cli/watch.go:124-126` — `runWatch` rejects non-`running` instances (`instance not running`)
- `internal/cli/watch_stop.go:98-116` — `runWatchStopAll` only enumerates `registry.StateRunning`; empty list prints `No instances are running.`
- `internal/cli/watch_ls.go:34-38` — `runWatchLs` only dials instances in `running` state

## Root Cause Hypothesis

**Confidence: high**

The new integration tests start headless instances with `startHeadless` and immediately invoke `watch` or `watch stop all` without waiting for the registry row to reach `StateRunning`. On fast dev machines the instance often flips to `running` quickly enough that tests appear green; on CI the race loses more often.

Evidence from the same CI run:

- `TestWatchStopNotActive` passes without `waitRunning` because `stopWatchOne` only requires the instance **row to exist** (`doc.Find(id) >= 0`), not `StateRunning`.
- `TestWatchStopRemote` and `TestWatchLsTwoActive` call `runWatch`, which **requires** `StateRunning`; when still `starting`, the CLI exits with an error on stderr and prints nothing to stdout → parent test sees **EOF** or **12s timeout** waiting for the URL line.
- `TestWatchStopAllTwo` / `TestWatchStopAllNoWatches` call `runWatchStopAll`, which snapshots only `StateRunning` IDs; while instances are still `starting`, `len(ids)==0` → stderr `No instances are running.`, contradicting test expectations of `stopped 0, skipped 2` or bulk stop of active watches.

This is a **test harness timing gap**, not a fundamental defect in `watch ls` / `watch stop` CLI logic (corroborated by passing E2E tests that already use `waitRunning`).

## Proposed Remediation

**Preferred**: Align new integration tests with existing watch E2E patterns. After each `startHeadless`, capture `regPath` from `isolatedEnv` and call `waitRunning(t, regPath, id)` before starting `watch`, `watch ls`, or `watch stop all`. For two-instance tests, wait for both IDs. Optionally centralize this in `startWatchBackground` so callers cannot forget.

**Alternatives**:

- Increase sleeps/timeouts only — reduces flakiness but does not fix the semantic mismatch; not recommended.
- Broaden `runWatchStopAll` to include `starting` instances — violates spec 021 (“snapshot all `running` instance IDs”) and would mis-report “no instances” vs “not ready”; not recommended.

**Files likely to change**:

- `tests/integration/watch_ls_test.go`
- `tests/integration/watch_stop_test.go`

**Tests to add or update**:

- Re-run full `go test ./tests/integration/ -run Watch` on CI after adding `waitRunning`.
- No new unit tests required unless a helper is extracted; existing contract tests already cover admin socket behavior.

## Risks & Considerations

- Fixing tests only unblocks CI; no operator-facing CLI behavior change.
- If failures persist after `waitRunning`, investigate secondary issues (e.g. two concurrent `watch` sessions on different instances under load) — current CI symptoms match the startup race first.

## Open Questions

- None blocking remediation.