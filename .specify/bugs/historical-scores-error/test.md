# Bug Verification: Poll game iframe until `.payouts-block` (60s)

- **Slug**: historical-scores-error
- **Tested**: 2026-11-29T19:48:00-06:00
- **Assessment**: ./assessment.md
- **Fix**: ./fix.md
- **Result**: partial

## Summary

Automated checks show the stand-in no longer fails startup when `.payouts-block` appears a few seconds after Aviator ready inside the game frame, and all `GameScores` integration tests still pass. The original **live 1win → Aviaport → Spribe** repro was not run here, so full **verified** status depends on optional operator smoke on production.

## Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | `TestGameScoresDelayedPayoutsBlock` — 3s delayed mount in game `frame=1` | pass | Proxy for late strip after ready marker |
| New / updated tests | `go test ./internal/worker/ -run 'TestScoresObserverBudget\|TestAviatorTargetURL'` | pass | 60s budget + `spribegaming114` URL |
| Regression suite | `go test ./tests/integration/ -run GameScores` | pass | Includes delay + seeded + refuse + concurrent |
| Regression suite | `go test ./tests/unit/ -run 'GameScores\|ServeScores\|ScoresBinding'` | pass | CLI/socket/binding unchanged |
| Regression suite | `go test ./internal/worker/` | pass | Full worker package |
| Live casino repro | Manual on `1win.com` + slow payouts mount | skipped | No credentials / network gate in CI |
| Lint / type-check | `go test` compile pass | pass | No separate linter invoked |

## Output Excerpts

```
ok  	github.com/cloudpayout/supervisor/internal/worker	0.003s
ok  	github.com/cloudpayout/supervisor/tests/integration	13.826s
ok  	github.com/cloudpayout/supervisor/tests/unit	0.047s
```

`TestGameScoresDelayedPayoutsBlock` asserts `entry=ready` and stdout `2.50x` / `4.00x` after delayed strip — the failure mode in the assessment was instance abort before `ready` when the block was missing for ~10s.

## Residual Risks

- **Live timing**: Stand-in delay is 3s; production may need the full 60s window across nested CDP targets not fully mirrored by stand-in nesting.
- **Binding lag**: Fix still fails if observer arms but snapshot does not arrive within the post-install wait (up to 15s).
- **Fatal policy**: `run.go` still treats install failure as fatal; only the wait window grew.

## Recommendation

Treat the bug as **resolved for CI/default paths**: merge the fix and keep the delay test as regression guard. Run one **headed or headless live smoke** (`start` session → wait for `entry ready` → `game scores`) when an operator can reproduce the saved HTML timing; if that passes, upgrade this report’s result to **verified** without code changes. If live still fails, re-run `/speckit-bug-assess` with worker logs distinguishing DOM timeout vs snapshot wait vs wrong CDP target.