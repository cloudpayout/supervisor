# Bug Verification: Poll game iframe until `.payouts-block` (60s)

- **Slug**: historical-scores-error
- **Tested**: 2026-11-30T07:22:00-06:00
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

## Loop 1 — 2026-11-29T20:20:00-06:00

- **Trigger**: new report
- **Formerly**: `historical-scores-error-2`

### Bug Verification: Bootstrap observer for `.payouts-block` and late `.payout` children

#### Summary

Automated stand-in tests show instances reach `entry=ready` when `.payouts-block` appears late or when `.payout` children are added after an empty block—the symptom addressed by the assessment. Full **GameScores** integration and worker packages pass. Live “iframe loaded but `entry` stuck” was not re-run on production 1win.

#### Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | `TestGameScoresDelayedPayoutsBlock` | pass | Block mounts 3s after game frame load; `waitEntry(..., "ready")` |
| Reproduction (post-fix) | `TestGameScoresDelayedPayoutChildren` | pass | Empty block, then pills; scores read succeeds after bootstrap arms |
| New / updated tests | `go test ./internal/worker/` | pass | Includes `TestScoresObserverBudget` |
| Regression suite | `go test ./tests/integration/ -run GameScores` | pass | All delayed, refuse, concurrent, demo paths |
| Regression suite | `go test ./tests/unit/ -run 'GameScores\|ServeScores\|ScoresBinding'` | pass | |
| Live iframe / status | Manual on live casino | skipped | Requires operator session + network |
| Lint / type-check | compile via `go test` | pass | No separate linter run |

#### Output Excerpts

```
ok  	github.com/cloudpayout/supervisor/internal/worker	0.004s
ok  	github.com/cloudpayout/supervisor/tests/integration	15.210s
ok  	github.com/cloudpayout/supervisor/tests/unit	0.050s
```

#### Residual Risks

- **Nested live CDP targets**: Stand-in uses `frame=1` game document; production may still differ if bootstrap runs on Aviaport shell while block lives only on a nested target that appears later (fix still relies on `installScoresInTargets`).
- **`entry=ready` still waits for first snapshot**, not “iframe visible”; operators may see ~60s `entering` on slow strips.
- **Bug #1 + #2 together** not validated on the same live instance in this run.

#### Recommendation

Accept the fix for **CI and stand-in**: bootstrap + child observation regressions pass. Before closing operator-facing reports, run one live check: `start` → confirm `status` shows `entry ready` after the history strip appears → `game scores`. If that passes, treat as **verified**; if `entering` persists past ~60s with a visible strip in the game iframe, capture worker log lines and re-run `/speckit-bug-assess` with target URLs from `chromedp.Targets`.


## Loop 5 — 2026-11-30T07:22:00-06:00

- **Trigger**: new report
- **Formerly**: `historical-scores-error-6`

### Bug Verification: OOPIF frame-tree scores read and SCORES socket reliability

#### Summary

Automated tests for deadlock-safe snapshots, on-demand refresh, and stand-in `game scores` all pass. Live onewin Aviator with OOPIF was not exercised in this verification run; prior manual confirmation (frame-tree read, no SCORES `i/o timeout`) is recorded in `fix.md` only.

#### Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | Live: `start` → `entry=ready` → `game scores` on onewin Aviator | skipped | Requires live instance/session; not run in this agent session |
| New / updated tests | `go test ./internal/worker/ -count=1` | pass | Includes `TestSnapshotJSONDoesNotDeadlockWithDebug`, `TestRequestSnapshotReturnsWithoutBrowser` |
| New / updated tests | `go test ./tests/unit/ -count=1 -run 'GameScores\|Scores'` | pass | Socket handler fast ERR path (renamed from debug variant post-fix) |
| Regression suite | `go test ./tests/integration/ -count=1 -run 'TestGameScores'` | pass | Headless seeded, delay, refuse, help, etc. |
| Lint / type-check | `go vet ./internal/worker/...` | pass | |

#### Output Excerpts

```
ok  	github.com/cloudpayout/supervisor/internal/worker	0.004s
ok  	github.com/cloudpayout/supervisor/tests/unit	0.069s
ok  	github.com/cloudpayout/supervisor/tests/integration	15.285s
```

#### Residual Risks

- No CI stand-in for “`GetTargets` omits Spribe OOPIF but frame tree has `.payout`” (assessment open question).
- Live-only timing (Aviator ready, target attach) not covered by integration tests.
- Background scores observer may still log `scores unavailable` after 60s while CLI `game scores` succeeds (non-blocking).

#### Recommendation

Treat error-6 as **resolved for merge** on automated evidence plus the live smoke already captured in `fix.md`. For **full verified** closure, rerun live `game scores` once after the next binary deploy on a known-good instance, or add an OOPIF frame-tree integration stand-in. No need to reopen unless live regression reproduces `no_aviator_targets` / SCORES timeout with current code.

