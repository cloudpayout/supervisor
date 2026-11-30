# Bug Assessment: Entry stays entering because ready waits on a binding snapshot

- **Slug**: historical-scores-error-4
- **Created**: 2026-11-30T06:24:00-06:00
- **Source**: pasted text
- **Verdict**: valid
- **Severity**: high

## Report (verbatim or summarized)

Live onewin Aviator never reaches `entry=ready`. The worker stays on `entry=entering` and then fails with `scores unavailable`.

Confirmed on the failing run:

- A CDP target exists whose URL matches `aviator-next.spribegaming*.click`.
- `div.payouts-block` appears in that game iframe in less than 60 seconds after the game starts.
- `.payout` children are added inside that block.
- The history strip is not on the 1win top document. It is inside the cross-origin Spribe iframe (`aviator-next`), nested under the Aviaport iframe.
- `--disable-web-security` is not set. Site isolation is already relaxed via `disable-features=IsolateOrigins,site-per-process` and `disable-site-isolation-trials`.

Already implemented and still failing:

- Poll up to 60 seconds for `.payouts-block`.
- In-page bootstrap `MutationObserver` that waits for the block, then observes `.payout` children.
- Long-lived chromedp context per Aviator target (`WithTargetID`, `WithDetachOnCancel`), `Runtime.addBinding("supervisorAviatorScores")` on that target, and `Listen` on that target for `Runtime.bindingCalled`.
- `entry=ready` is still gated on the first binding snapshot. No snapshot means `scores unavailable` and the registry never leaves `entering`.

Suspected gap: `Runtime.addBinding` applies to execution contexts created after the call. The game iframe already exists when Supervisor attaches, so `window.supervisorAviatorScores` may never be installed, and `bindingCalled` from that iframe never reaches Go.

Five approaches were requested. Preferred outcome: `entry` becomes `ready` once the game surface is up, and `game scores` prints the visible `.payout` texts from the Spribe document.

## Symptom

After a live `onewin` Aviator start, `status` stays `running` with `entry=entering`, then the worker logs `scores unavailable` and the instance never records `entry=ready`. The game iframe and `.payouts-block` are already present. Expected: `entry=ready` when Aviator entry finishes, and `game scores` prints the strip from the Spribe document.

## Reproduction

1. Start live `onewin` Aviator with a session file on the branch that includes bugs `historical-scores-error` through `-3`.
2. Confirm a CDP target for `aviator-next.spribegaming*.click` and a visible `.payouts-block` within 60 seconds.
3. `supervisor status` remains `entry=entering`.
4. Worker ends with `scores unavailable`. No `entry ready` notice.

## Suspected Code Paths

- `internal/worker/run.go:189-199` — `InstallAviatorScoresObserver` must return nil before `Entry` is set to `ready`. Failure stops the worker.
- `internal/worker/scores.go:224-255` — install returns success only when `hasScoresSnapshot` is set from a binding payload.
- `internal/worker/scores.go:149-156` — `gameContext` cancels the iframe session when `enableScoresBinding` (`Runtime.addBinding`) returns an error, so that target is skipped.
- `internal/worker/scores.go:107-124` — `AddBinding` is issued once against an already-created target. No `Runtime.executionContextCreated` handler re-adds the binding.
- `internal/worker/aviator.go` `EnterAviator` — 007 ready (game surface) already succeeded before this scores gate. Pre-022 `main` set `entry=ready` immediately after that.

## Root Cause Hypothesis

The startup gate treats “binding snapshot received” as the definition of `entry=ready`. On the live OOPIF, `Runtime.addBinding` does not install `supervisorAviatorScores` into the execution context that already exists, so the in-page observer never produces `bindingCalled`. Go waits out `scoresObserverBudget` and fails. The DOM itself is reachable by `Runtime.evaluate` on that same target; the missing piece is the event, not the element. Confidence: **high** for the gate and the missing event; **medium** that late `AddBinding` is the precise Chrome reason (consistent with CDP behavior, not yet traced on this run).

## Approach comparison

| # | Approach | Meets “ready when the game is up” | Meets “game scores prints the strip” | Note |
|---|----------|--------------------------------------|----------------------------------------|------|
| 1 | `Runtime.evaluate` return value is the snapshot; ignore `bindingCalled`; do not skip the target if `AddBinding` fails | Only if evaluate succeeds before the 60s budget | Yes, if evaluate runs in the game target | Still blocks `entry=ready` on the read |
| 2 | Set `ready` after `EnterAviator`; a missed strip must not stop the worker | Yes | No, while `game scores` still reads only the binding cache | Restores 007 status; scores stay broken |
| 3 | Both: ready after Aviator entry, and `game scores` evaluates the game target at call time | Yes | Yes | Binding and observer become optional |
| 4 | `DOM.getDocument` pierce, or evaluate that walks open shadow roots | Same as 1 if it stays a startup gate | Yes, if the node is only in an open shadow root | Saved shell HTML showed `.payouts-block` in light DOM. Extra machinery until a light-DOM evaluate fails |
| 5 | Re-`AddBinding` on every `executionContextCreated` | No, while ready still waits on the event | Only if the binding then fires | Keeps the fragile channel as the gate |

## Proposed Remediation

**Preferred: approach 3.**

1. In `internal/worker/run.go`, set `entry=ready` and log `entry ready` immediately after `EnterAviator` (and demo dismiss when that session is demo), matching pre-022. Do not return from `Run` when scores setup fails.
2. In `internal/worker/scores.go`, add a read that `Runtime.evaluate`s in each Aviator CDP target and returns JSON of `.payout` texts, or `""` when `.payouts-block` is absent. An empty array is a successful empty strip.
3. `game scores` (the capture `Scores` handler) runs that read against the stored game-target contexts and uses the command result. It must not require `bindingCalled`.
4. `gameContext` must keep the target when `AddBinding` fails. Binding and the bootstrap observer may still be installed, but they are not the startup gate and not the read path.
5. Background install may keep running after `ready`. Its error is logged. It does not clear `entry` and does not stop the worker.

**Alternatives**:

- Approach 1 only — scores can work, but `entering` remains until the evaluate succeeds. Rejected because the stated outcome is ready when the game surface is up.
- Approach 5 only — worth a later patch if a live observer is still wanted. It does not fix status by itself.
- Approach 4 — add only if a live evaluate of `.payouts-block` on the `aviator-next` target returns empty while the element is visible in that document.

**Files likely to change**:

- `internal/worker/run.go`
- `internal/worker/scores.go`
- `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md` (ready is 007 entry; scores read is evaluate-at-call)
- `tests/integration/game_scores_delay_test.go`

**Tests to add or update**:

- `TestGameScoresDelayedPayoutsBlock`: `entry=ready` is reached while `.payouts-block` is still absent (stand-in `delayHistory`), and a later `game scores` returns `2.50x` / `4.00x` once the block is in the game frame.
- `TestGameScoresHeadlessSeeded` and `TestGameScoresEmptyHistory` stay green: the strip is already in the frame when `game scores` runs.
- `TestGameScoresEntering` still refuses while `entry` is `entering` during `EnterAviator`.

## Risks & Considerations

- `game scores` during the brief window before the strip mounts returns the not-ready / unavailable error even though `status` says `entry=ready`. That matches “read what is visible now,” not “ready means the strip exists.”
- Each `game scores` pays for a CDP evaluate on the game target. That is one round trip, inside the existing 15-second command budget.
- Keeping `AddBinding` without using it does no harm. Do not close the iframe context (`WithDetachOnCancel` stays).
- Spec 022 currently describes ready as after the scores observer. The contract note above is the trace for this behavior change.

## Open Questions

- [NEEDS CLARIFICATION: none for the preferred approach. A live evaluate trace is needed only if approach 3 still prints no scores after `entry=ready`.]
