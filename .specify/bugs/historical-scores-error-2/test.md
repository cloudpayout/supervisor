# Bug Verification: Bootstrap observer for `.payouts-block` and late `.payout` children

- **Slug**: historical-scores-error-2
- **Tested**: 2026-11-29T20:20:00-06:00
- **Assessment**: ./assessment.md
- **Fix**: ./fix.md
- **Result**: partial

## Summary

Automated stand-in tests show instances reach `entry=ready` when `.payouts-block` appears late or when `.payout` children are added after an empty block—the symptom addressed by the assessment. Full **GameScores** integration and worker packages pass. Live “iframe loaded but `entry` stuck” was not re-run on production 1win.

## Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | `TestGameScoresDelayedPayoutsBlock` | pass | Block mounts 3s after game frame load; `waitEntry(..., "ready")` |
| Reproduction (post-fix) | `TestGameScoresDelayedPayoutChildren` | pass | Empty block, then pills; scores read succeeds after bootstrap arms |
| New / updated tests | `go test ./internal/worker/` | pass | Includes `TestScoresObserverBudget` |
| Regression suite | `go test ./tests/integration/ -run GameScores` | pass | All delayed, refuse, concurrent, demo paths |
| Regression suite | `go test ./tests/unit/ -run 'GameScores\|ServeScores\|ScoresBinding'` | pass | |
| Live iframe / status | Manual on live casino | skipped | Requires operator session + network |
| Lint / type-check | compile via `go test` | pass | No separate linter run |

## Output Excerpts

```
ok  	github.com/cloudpayout/supervisor/internal/worker	0.004s
ok  	github.com/cloudpayout/supervisor/tests/integration	15.210s
ok  	github.com/cloudpayout/supervisor/tests/unit	0.050s
```

## Residual Risks

- **Nested live CDP targets**: Stand-in uses `frame=1` game document; production may still differ if bootstrap runs on Aviaport shell while block lives only on a nested target that appears later (fix still relies on `installScoresInTargets`).
- **`entry=ready` still waits for first snapshot**, not “iframe visible”; operators may see ~60s `entering` on slow strips.
- **Bug #1 + #2 together** not validated on the same live instance in this run.

## Recommendation

Accept the fix for **CI and stand-in**: bootstrap + child observation regressions pass. Before closing operator-facing reports, run one live check: `start` → confirm `status` shows `entry ready` after the history strip appears → `game scores`. If that passes, treat as **verified**; if `entering` persists past ~60s with a visible strip in the game iframe, capture worker log lines and re-run `/speckit-bug-assess` with target URLs from `chromedp.Targets`.