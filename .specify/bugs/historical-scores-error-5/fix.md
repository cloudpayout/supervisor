# Bug Fix: Scores read path diagnostics

- **Slug**: historical-scores-error-5
- **Fixed**: 2026-11-30T06:36:00-06:00
- **Assessment**: ./assessment.md
- **Status**: applied

## Summary

When `SUPERVISOR_SCORES_DEBUG=1`, each `game scores` socket read logs CDP targets, attach results, evaluate raw output, refresh miss reasons, and `scores snapshot none` when no snapshot exists. DOM and ready behavior are unchanged.

## Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/worker/scores.go` | modified | `Refresh(ctx, diagnose)`, instrumented `readScores`, debug helpers |
| `internal/worker/run.go` | modified | Bind debug sink from env; diagnose only on `SCORES` handler |
| `internal/worker/scores_debug_test.go` | added | Env, truncate, miss reason, bind logger |
| `tests/integration/game_scores_debug_test.go` | added | Stand-in with debug env asserts log lines |

## Diff Highlights (optional)

```go
if scoresDebugEnabled() {
    scores.BindScoresDebug(sink.Notice, cookieSecrets(sessionFile))
}
// ...
scores.Refresh(taskCtx, scoresDebugEnabled())
```

Instance log lines include `scores refresh begin target_count=N`, `target url=… type=… aviator_match=…`, `scores attach …`, `scores evaluate raw=…`, and `scores refresh miss reason=…`.

## Tests Added or Updated

- `internal/worker/scores_debug_test.go` — env gate, truncation, miss-reason mapping, debug bind
- `tests/integration/game_scores_debug_test.go::TestGameScoresDebugLog` — successful read still emits debug lines

## Local Verification

- Commands run: `go test ./internal/worker/ -count=1` → pass
- Commands run: `go test ./tests/integration/ -count=1 -run 'TestGameScoresDebug|TestGameScoresHeadlessSeeded'` → pass
- Manual checks: none (live run with `SUPERVISOR_SCORES_DEBUG=1` required to classify failure mode)

## Deviations from Assessment

None. Redaction runs through existing `FileLog.Notice` / `logfmt.Redact` on the worker sink. Background `InstallAviatorScoresObserver` does not call `Refresh` with `diagnose=true`.

## Follow-ups

- `/speckit-bug-test slug=historical-scores-error-5`
- Live: export `SUPERVISOR_SCORES_DEBUG=1` on the worker (same env as the instance), reproduce `game scores`, paste instance log for the next functional fix.