# Bug Verification: OOPIF frame-tree scores read and SCORES socket reliability

- **Slug**: historical-scores-error-6
- **Tested**: 2026-11-30T07:22:00-06:00
- **Assessment**: ./assessment.md
- **Fix**: ./fix.md
- **Result**: partial

## Summary

Automated tests for deadlock-safe snapshots, on-demand refresh, and stand-in `game scores` all pass. Live onewin Aviator with OOPIF was not exercised in this verification run; prior manual confirmation (frame-tree read, no SCORES `i/o timeout`) is recorded in `fix.md` only.

## Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | Live: `start` → `entry=ready` → `game scores` on onewin Aviator | skipped | Requires live instance/session; not run in this agent session |
| New / updated tests | `go test ./internal/worker/ -count=1` | pass | Includes `TestSnapshotJSONDoesNotDeadlockWithDebug`, `TestRequestSnapshotReturnsWithoutBrowser` |
| New / updated tests | `go test ./tests/unit/ -count=1 -run 'GameScores\|Scores'` | pass | Socket handler fast ERR path (renamed from debug variant post-fix) |
| Regression suite | `go test ./tests/integration/ -count=1 -run 'TestGameScores'` | pass | Headless seeded, delay, refuse, help, etc. |
| Lint / type-check | `go vet ./internal/worker/...` | pass | |

## Output Excerpts

```
ok  	github.com/cloudpayout/supervisor/internal/worker	0.004s
ok  	github.com/cloudpayout/supervisor/tests/unit	0.069s
ok  	github.com/cloudpayout/supervisor/tests/integration	15.285s
```

## Residual Risks

- No CI stand-in for “`GetTargets` omits Spribe OOPIF but frame tree has `.payout`” (assessment open question).
- Live-only timing (Aviator ready, target attach) not covered by integration tests.
- Background scores observer may still log `scores unavailable` after 60s while CLI `game scores` succeeds (non-blocking).

## Recommendation

Treat error-6 as **resolved for merge** on automated evidence plus the live smoke already captured in `fix.md`. For **full verified** closure, rerun live `game scores` once after the next binary deploy on a known-good instance, or add an OOPIF frame-tree integration stand-in. No need to reopen unless live regression reproduces `no_aviator_targets` / SCORES timeout with current code.