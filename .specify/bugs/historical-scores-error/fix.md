# Bug Fix: Poll the game iframe for `.payouts-block` for 60 seconds

- **Slug**: historical-scores-error
- **Fixed**: 2026-11-30T07:19:00-06:00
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

## Loop 1 — 2026-11-29T20:12:00-06:00

- **Trigger**: hypothesis changed
- **Formerly**: `historical-scores-error-2`

### Bug Fix: Bootstrap MutationObserver for late `.payouts-block`

#### Summary

The scores installer now leaves a page-side `MutationObserver` in the game document that waits for `.payouts-block` to be inserted, then watches `.payout` children. `entry=ready` waits for the first binding snapshot for the full 60-second budget instead of failing a few seconds after a one-shot evaluate.

#### Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/worker/scores.go` | modified | Bootstrap observer returns `pending`; install loop waits until snapshot or 60s |
| `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md` | modified | Documents bootstrap and child observation |
| `internal/worker/scores_budget_test.go` | modified | Dropped unused 15s snapshot-wait assertion |
| `tests/integration/onewin_helpers_test.go` | modified | `delayPills` mounts an empty block, then adds `.payout` nodes |
| `tests/integration/game_scores_delay_test.go` | modified | `TestGameScoresDelayedPayoutChildren` |

#### Diff Highlights (optional)

```javascript
if (win.__supervisorScoresBootstrap) return "pending";
const boot = new MutationObserver(() => {
  const found = doc.querySelector(".payouts-block");
  if (!found) return;
  boot.disconnect();
  armBlock(doc, win, found);
});
boot.observe(root, {childList: true, subtree: true});
```

#### Tests Added or Updated

- `tests/integration/game_scores_delay_test.go::TestGameScoresDelayedPayoutsBlock` — block appears 3s late, then `entry=ready` and scores match
- `tests/integration/game_scores_delay_test.go::TestGameScoresDelayedPayoutChildren` — empty block, then a `.payout` is added; scores catch up
- `tests/integration/game_scores_test.go::TestGameScoresHeadlessSeeded` — immediate strip still works
- `internal/worker/scores_budget_test.go::TestScoresObserverBudget` — 60s budget remains

#### Local Verification

- Commands run: `go test ./internal/worker/ -run 'TestScoresObserverBudget|TestAviatorTargetURL'` → pass
- Commands run: `go test ./tests/integration/ -run 'TestGameScoresDelayed|TestGameScoresHeadlessSeeded'` → pass
- Manual checks: none

#### Deviations from Assessment

- No separate unit test that evaluates the script and asserts the string `pending`. The stand-in delay tests cover the same behavior in Chrome.
- `entry=ready` still requires the first binding snapshot (including an empty `[]` once the block exists). It does not flip to ready on iframe load alone.

#### Follow-ups

- `/speckit-bug-test slug=historical-scores-error`
- Live smoke: confirm `status` reaches `entry ready` after the history strip mounts inside the Spribe iframe.


## Loop 2 — 2026-11-30T05:34:00-06:00

- **Trigger**: hypothesis changed
- **Formerly**: `historical-scores-error-3`

### Bug Fix: Listen for scores bindings on the Spribe target

#### Summary

`Runtime.bindingCalled` from the Aviator game iframe is now received on a long-lived CDP context for that target. The root-tab listener remains for same-origin stand-in pages, but it is no longer the only path.

#### Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/worker/scores.go` | modified | `gameContext` keeps `WithTargetID` + `WithDetachOnCancel`, `Listen`, and `AddBinding` for the instance lifetime |
| `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md` | modified | Game-target session is required for cross-origin iframes |

#### Diff Highlights (optional)

```go
ctx, cancel := chromedp.NewContext(parent, chromedp.WithTargetID(id), chromedp.WithDetachOnCancel())
chromedp.Listen(ctx, b.onBinding)
enableScoresBinding(ctx)
```

Cancelling that context detaches the debugger session and does not `CloseTarget` the game iframe. The old loop cancelled a context after every 2s probe, which both dropped the listener and could close the iframe.

#### Tests Added or Updated

- Existing `TestGameScoresDelayedPayoutsBlock`, `TestGameScoresDelayedPayoutChildren`, and `TestGameScoresHeadlessSeeded` still pass.
- No new Chrome-free unit test: the failure is session routing inside chromedp, not payload parsing.

#### Local Verification

- Commands run: `go test ./internal/worker/` → pass
- Commands run: `go test ./tests/integration/ -run 'TestGameScoresDelayed|TestGameScoresHeadlessSeeded'` → pass
- Manual checks: none (live 1win not run here)

#### Deviations from Assessment

- Did not use `ListenBrowser`. `bindingCalled` is a target-session event; a per-target `Listen` matches chromedp’s own iframe example.
- Did not add a NOTICE log on the first event.

#### Follow-ups

- `/speckit-bug-test slug=historical-scores-error`
- Rebuild and live-smoke: `entry ready` after `.payouts-block` appears on `aviator-next.spribegaming*.click`.


## Loop 3 — 2026-11-30T06:25:00-06:00

- **Trigger**: hypothesis changed
- **Formerly**: `historical-scores-error-4`

### Bug Fix: Ready follows Aviator entry; scores are read by evaluate

#### Summary

`entry=ready` is set when Aviator entry finishes. `game scores` reads `.payouts-block` with `Runtime.evaluate` in the Spribe target at call time. A missing binding snapshot no longer keeps the instance on `entering` or stops the worker.

#### Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/worker/run.go` | modified | `ready` after entry and demo dismiss; scores observer runs in the background and only logs on failure |
| `internal/worker/scores.go` | modified | `Refresh` evaluates the game target; `AddBinding` failure keeps the session |
| `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md` | modified | Ready is 007 entry; scores read is evaluate-at-call |
| `tests/integration/game_scores_delay_test.go` | modified | After `ready`, poll until the delayed strip is returned |

#### Diff Highlights (optional)

```go
doc.Instances[i].Entry = "ready"
sink.Notice("entry ready")
go func() {
    if err := InstallAviatorScoresObserver(taskCtx, scores); err != nil {
        sink.Error(err.Error())
    }
}()
```

`game scores` calls `scores.Refresh` before returning the cached snapshot. `Refresh` uses the evaluate return value, including `[]` for an empty strip.

#### Tests Added or Updated

- `tests/integration/game_scores_delay_test.go::TestGameScoresDelayedPayoutsBlock` — `ready` is not blocked on the strip; a later `game scores` returns `2.50x` and `4.00x`
- `TestGameScoresDelayedPayoutChildren`, `TestGameScoresHeadlessSeeded`, `TestGameScoresEmptyHistory`, `TestGameScoresEntering` — pass

#### Local Verification

- Commands run: `go test ./internal/worker/` → pass
- Commands run: `go test ./tests/integration/ -run 'TestGameScoresDelayed|TestGameScoresHeadlessSeeded|TestGameScoresEmpty|TestGameScoresEntering'` → pass
- Manual checks: none

#### Deviations from Assessment

- The delay test polls for the strip after `ready` instead of asserting the first read happens while the block is still absent. Entry time on the stand-in varies, so a fixed "block still missing" assertion would flake. The old gate would still pass this poll; the behavior change is that a scores failure no longer prevents `ready`.

#### Follow-ups

- `/speckit-bug-test slug=historical-scores-error`
- Rebuild and live-check: `status` shows `entry ready` when the game is up, then `game scores` prints the strip.


## Loop 4 — 2026-11-30T06:36:00-06:00

- **Trigger**: hypothesis changed
- **Formerly**: `historical-scores-error-5`

### Bug Fix: Scores read path diagnostics

#### Summary

When `SUPERVISOR_SCORES_DEBUG=1`, each `game scores` socket read logs CDP targets, attach results, evaluate raw output, refresh miss reasons, and `scores snapshot none` when no snapshot exists. DOM and ready behavior are unchanged.

#### Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/worker/scores.go` | modified | `Refresh(ctx, diagnose)`, instrumented `readScores`, debug helpers |
| `internal/worker/run.go` | modified | Bind debug sink from env; diagnose only on `SCORES` handler |
| `internal/worker/scores_debug_test.go` | added | Env, truncate, miss reason, bind logger |
| `tests/integration/game_scores_debug_test.go` | added | Stand-in with debug env asserts log lines |

#### Diff Highlights (optional)

```go
if scoresDebugEnabled() {
    scores.BindScoresDebug(sink.Notice, cookieSecrets(sessionFile))
}
// ...
scores.Refresh(taskCtx, scoresDebugEnabled())
```

Instance log lines include `scores refresh begin target_count=N`, `target url=… type=… aviator_match=…`, `scores attach …`, `scores evaluate raw=…`, and `scores refresh miss reason=…`.

#### Tests Added or Updated

- `internal/worker/scores_debug_test.go` — env gate, truncation, miss-reason mapping, debug bind
- `tests/integration/game_scores_debug_test.go::TestGameScoresDebugLog` — successful read still emits debug lines

#### Local Verification

- Commands run: `go test ./internal/worker/ -count=1` → pass
- Commands run: `go test ./tests/integration/ -count=1 -run 'TestGameScoresDebug|TestGameScoresHeadlessSeeded'` → pass
- Manual checks: none (live run with `SUPERVISOR_SCORES_DEBUG=1` required to classify failure mode)

#### Deviations from Assessment

None. Redaction runs through existing `FileLog.Notice` / `logfmt.Redact` on the worker sink. Background `InstallAviatorScoresObserver` does not call `Refresh` with `diagnose=true`.

#### Follow-ups

- `/speckit-bug-test slug=historical-scores-error`
- Live: export `SUPERVISOR_SCORES_DEBUG=1` on the worker (same env as the instance), reproduce `game scores`, paste instance log for the next functional fix.


## Loop 5 — 2026-11-30T07:19:00-06:00

- **Trigger**: hypothesis changed
- **Formerly**: `historical-scores-error-6`

### Bug Fix: OOPIF frame-tree scores read and SCORES socket reliability

#### Summary

Live `game scores` failed because the worker read the 1win tab while the strip lives in Spribe OOPIFs omitted from `GetTargets`, and debug logging could deadlock the SCORES handler. The worker now discovers targets, evaluates via frame-tree isolated worlds, avoids mutex deadlock on snapshot, and serves SCORES without the capture mutex.

#### Changes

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

#### Diff Highlights (optional)

Frame-tree read after target sweep:

```go
frameOK, _ := b.readScoresFrameTree(ctx, diagnose)
if frameOK { return true }
```

`SnapshotJSON` no longer calls `scoresDebug()` while holding `mu`.

#### Tests Added or Updated

- `internal/worker/scores_snapshot_test.go::TestSnapshotJSONDoesNotDeadlockWithDebug`
- `internal/worker/scores_request_test.go::TestRequestSnapshotReturnsWithoutBrowser`
- `internal/worker/scores_debug_test.go` — env, truncate, miss reason
- `tests/unit/game_scores_test.go::TestServeScoresSocketDebugNoSnapshot`
- `tests/integration/game_scores_test.go::TestGameScoresHeadlessSeeded` — pass (stand-in regression)

#### Local Verification

- Commands run: `go test ./internal/worker/ ./tests/unit/ -run 'Snapshot|RequestSnapshot|Scores|ServeScores'` → pass
- Commands run: `go test ./tests/integration/ -run TestGameScoresHeadlessSeeded` → pass
- Manual checks (live): user confirmed scores print after frame-tree path; logs showed `scores frame url=` with `spribegaming` and fast socket response (not `i/o timeout`)

#### Deviations from Assessment

- Implementation landed incrementally during error-4/5 investigation before error-6 assessment; this fix report records the consolidated state rather than a single patch.
- No CI stand-in yet for “targets list empty but frame tree has Spribe” (left as follow-up per assessment open questions).
- Prior error-4/5 changes (ready timing, `SUPERVISOR_SCORES_DEBUG`) remain; error-6 does not revert them.

#### Follow-ups

- `/speckit-bug-test slug=historical-scores-error`
- Optional: multi-frame stand-in integration test when `GetTargets` omits game URLs
- Live smoke checklist: log `scores socket handler v2`, same binary for `start` and `game scores`

