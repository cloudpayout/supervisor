# Bug Fix: OOPIF frame-tree scores read and SCORES socket reliability

- **Slug**: historical-scores-error-6
- **Fixed**: 2026-11-30T07:19:00-06:00
- **Assessment**: ./assessment.md
- **Status**: applied

## Summary

Live `game scores` failed because the worker read the 1win tab while the strip lives in Spribe OOPIFs omitted from `GetTargets`, and debug logging could deadlock the SCORES handler. The worker now discovers targets, evaluates via frame-tree isolated worlds, avoids mutex deadlock on snapshot, and serves SCORES without the capture mutex.

## Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/worker/scores.go` | modified | `ListenBrowser`, `knownTargets`, `pollKnownTargets`, `readScoresFrameTree`, `RequestSnapshot`, ephemeral target eval, `SnapshotJSON` unlock before debug log |
| `internal/worker/run.go` | modified | `scores socket handler v2`, `pollKnownTargets` goroutine, `RequestSnapshot` in SCORES handler |
| `internal/worker/capture.go` | modified | `serveScoresConn` without capture mutex |
| `internal/worker/aviator.go` | modified | `aviatorTargetPriority` sort for reads |
| `internal/worker/scores_*.go` tests | added | Deadlock, debug, request snapshot |
| `tests/unit/game_scores_test.go` | modified | `TestServeScoresSocketDebugNoSnapshot` fast ERR path |
| `specs/023-…/contracts/aviator-scores-binding.md` | modified | Normative read order: targets → frame tree → root |
| `.cursor/skills/aviator-oopif-scores-read/` | added | Operational triage skill |

## Diff Highlights (optional)

Frame-tree read after target sweep:

```go
frameOK, _ := b.readScoresFrameTree(ctx, diagnose)
if frameOK { return true }
```

`SnapshotJSON` no longer calls `scoresDebug()` while holding `mu`.

## Tests Added or Updated

- `internal/worker/scores_snapshot_test.go::TestSnapshotJSONDoesNotDeadlockWithDebug`
- `internal/worker/scores_request_test.go::TestRequestSnapshotReturnsWithoutBrowser`
- `internal/worker/scores_debug_test.go` — env, truncate, miss reason
- `tests/unit/game_scores_test.go::TestServeScoresSocketDebugNoSnapshot`
- `tests/integration/game_scores_test.go::TestGameScoresHeadlessSeeded` — pass (stand-in regression)

## Local Verification

- Commands run: `go test ./internal/worker/ ./tests/unit/ -run 'Snapshot|RequestSnapshot|Scores|ServeScores'` → pass
- Commands run: `go test ./tests/integration/ -run TestGameScoresHeadlessSeeded` → pass
- Manual checks (live): user confirmed scores print after frame-tree path; logs showed `scores frame url=` with `spribegaming` and fast socket response (not `i/o timeout`)

## Deviations from Assessment

- Implementation landed incrementally during error-4/5 investigation before error-6 assessment; this fix report records the consolidated state rather than a single patch.
- No CI stand-in yet for “targets list empty but frame tree has Spribe” (left as follow-up per assessment open questions).
- Prior error-4/5 changes (ready timing, `SUPERVISOR_SCORES_DEBUG`) remain; error-6 does not revert them.

## Follow-ups

- `/speckit-bug-test slug=historical-scores-error-6`
- Optional: multi-frame stand-in integration test when `GetTargets` omits game URLs
- Live smoke checklist: log `scores socket handler v2`, same binary for `start` and `game scores`