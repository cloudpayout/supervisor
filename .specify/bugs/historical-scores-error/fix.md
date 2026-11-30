# Bug Fix: Poll the game iframe for `.payouts-block` for 60 seconds

- **Slug**: historical-scores-error
- **Fixed**: 2026-11-29T19:45:00-06:00
- **Assessment**: ./assessment.md
- **Status**: applied

## Summary

Aviator startup now keeps polling the Spribe game CDP target (then the current document for the same-origin stand-in) until `.payouts-block` appears, for up to 60 seconds, instead of failing the instance after about 10 seconds.

## Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/worker/scores.go` | modified | `scoresObserverBudget` 60s; game-target install first; snapshot wait up to 15s |
| `internal/worker/aviator.go` | modified | `aviatorTargetURL` matches any `spribegaming` host |
| `internal/worker/aviator_target_test.go` | modified | live `aviator-next.spribegaming114.click` URL |
| `internal/worker/scores_budget_test.go` | added | pins the 60s budget |
| `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md` | modified | 60s poll in the game frame, not the casino page |
| `tests/integration/onewin_helpers_test.go` | modified | `delayHistory` mounts `.payouts-block` late inside the game frame |
| `tests/integration/game_scores_delay_test.go` | added | entry reaches `ready` and scores match after a 3s delay |

## Diff Highlights (optional)

```go
deadline := time.Now().Add(scoresObserverBudget) // 60s
installed, err := installScoresInTargets(ctx)    // Spribe CDP target first
```

## Tests Added or Updated

- `internal/worker/scores_budget_test.go::TestScoresObserverBudget` — budget is 60s
- `internal/worker/aviator_target_test.go::TestAviatorTargetURL` — `spribegaming114` host
- `tests/integration/game_scores_delay_test.go::TestGameScoresDelayedPayoutsBlock` — late strip in the game iframe
- `tests/integration/game_scores_test.go::TestGameScoresHeadlessSeeded` — immediate strip still works

## Local Verification

- Commands run: `go test ./internal/worker/ -run 'TestScoresObserverBudget|TestAviatorTargetURL'` → pass
- Commands run: `go test ./tests/integration/ -run 'TestGameScoresDelayedPayoutsBlock|TestGameScoresHeadlessSeeded'` → pass
- Manual checks: none (live casino not exercised)

## Deviations from Assessment

- Successful arm (`"ok"`) still requires a binding snapshot, with the wait raised from 3s to at most 15s (capped by the remaining 60s budget). Returning on arm alone would mark `entry=ready` before `game scores` can read history.
- `internal/worker/run.go` was not changed; install failure is still fatal.
- Nested extra iframe beyond the existing stand-in game frame was not added. The delay is inside that game frame (`frame=1`), which is where `.payouts-block` lives on the stand-in and matches the live game document.

## Follow-ups

- `/speckit-bug-test slug=historical-scores-error`
- Optional live smoke: confirm `entry=ready` when the strip mounts several seconds after the Aviator ready marker.
