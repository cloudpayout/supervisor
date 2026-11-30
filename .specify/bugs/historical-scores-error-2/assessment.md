# Bug Assessment: Entry stays `entering` while game iframe is up; need in-page wait for `.payouts-block`

- **Slug**: historical-scores-error-2
- **Created**: 2026-11-29T20:10:00-06:00
- **Source**: pasted text
- **Verdict**: valid
- **Severity**: high

## Report (verbatim or summarized)

> Still the status doesn't update to `ready` even though the aviator iframe is already loaded. We should observe the `<div class='payouts-block>'` and the elements that will added inside of it.

### Relation to prior bug (`historical-scores-error`)

Bug **#1** extended Go polling to **60s** and prioritized the Spribe **CDP game target**. This report is a **follow-on**: the operator still sees the game iframe loaded (visually or via 007 probes) but registry **`entry` never becomes `ready`**. The reporter asks for **DOM observation** of `.payouts-block` and **dynamic `.payout` children**, not only repeated `querySelector` from Go.

## Symptom

After `start`, `status` may show **`running`** with **`entry` = `entering`** (or the worker exits without `entry=ready`) even though the Aviator **iframe / game shell appears loaded**. Expected: once the history strip container exists in the **game document**, the worker completes scores setup and flips **`entry` to `ready`** (per **022** / **007**).

Observed failure class remains **`scores unavailable`** on the worker path that gates `entry=ready` (`internal/worker/run.go`).

## Reproduction

1. Start `onewin` Aviator with a session file (live or stand-in that mimics late history UI).
2. Wait until the play page shows the game iframe / loader cleared (operator perception: “iframe loaded”).
3. Run `supervisor status` — **`entry` remains `entering`** for extended period, then worker may exit without **`entry ready`** log, or hang until scores budget elapses.
4. Contrast: **007 `EnterAviator`** can succeed earlier because **`waitReady`** treats signals such as `.main-loading`, `app-root`, or `canvas` in nested iframes as ready — **without** requiring `.payouts-block` (`aviatorReadyEvaluate` in `internal/worker/aviator.go`).

[NEEDS CLARIFICATION: exact worker log tail — `scores unavailable` vs `controls` vs timeout on `EnterAviator`.]

[NEEDS CLARIFICATION: is the deployed binary built from the `historical-scores-error` fix branch, or an older 10s budget build?]

## Suspected Code Paths

- `internal/worker/run.go:189-205` — **`InstallAviatorScoresObserver` failure is still fatal**; registry `entry=ready` is set only after it returns `nil`.
- `internal/worker/aviator.go:297-340` — **Aviator ready ≠ payouts strip ready**: `innerReady` accepts loader chrome and nested `app-root` before `.payouts-block` exists in the Spribe document (matches operator “iframe loaded” vs status stuck).
- `internal/worker/scores.go:128-158` — `installScoresObserverJS` returns **`"wait"`** when `.payouts-block` is missing; **no in-page observer** waits for the block to be **inserted**. Relies on Go re-evaluating every **100ms** up to **60s**.
- `internal/worker/scores.go:179-191` — After script returns **`"ok"`**, if **`waitSnapshot`** does not see a binding event within **~15s**, install **returns error immediately** and does **not** resume the outer poll loop (brittle on slow binding or wrong target binding).
- `internal/worker/scores.go:202-220` — Per-target probe uses **2s** timeout; game nested under Aviaport may need the **inner** CDP target (`aviator-next.spribegaming*.click`) — if only the wrapper target is probed while the block lives in a child frame, Go polling may spin until budget unless the inner target is listed.
- `internal/worker/scores.go:142-143` — After arm, **childList observer on `.payouts-block`** already watches **`.payout` insertions** — but only **after** the block exists; it does not satisfy the reporter’s need to **discover the block itself** via observation.

## Root Cause Hypothesis

Two coupled gaps explain “iframe loaded” but **`entry` not `ready`**:

1. **Milestone mismatch (high confidence)**: **007 ready** and “iframe loaded” fire when shell/loader/game root exist; **`entry=ready`** additionally requires scores observer install + snapshot, which needs **`.payouts-block` in the correct CDP target**. The strip can mount **later** than shell ready.

2. **Install strategy gap (medium–high confidence)**: The implementation uses **ephemeral** `Evaluate` polls (“is block there yet?”) instead of a **one-shot injected bootstrap** that uses a **`MutationObserver` on `document`** (or `documentElement`) to detect **`.payouts-block` insertion**, then attaches the existing block-level observer for **`.payout` children**. That matches the operator request and avoids missing mounts between ticks or failing permanently when `arm()` returns `ok` but the CDP binding snapshot is delayed.

Confidence: **high** for gating logic; **medium** for which of timeout vs snapshot-wait vs wrong target dominates in the user’s latest run without logs.

## Proposed Remediation

**Preferred**: **In-page bootstrap observer** in the Spribe game CDP target (same as today), plus a more forgiving Go wait.

1. **Replace / extend `installScoresObserverJS`** with an idempotent bootstrap, e.g. `window.__supervisorScoresBootstrap`:
   - If `__supervisorScoresObs`, return `"ok"`.
   - If `.payouts-block` already present → **arm** block observer (current logic) → `"ok"`.
   - Else install **`MutationObserver` on `document.documentElement`** with `{ childList: true, subtree: true }` (and optionally `attributes` on `class`) until **`.payouts-block`** appears, then arm block observer, disconnect bootstrap observer, call `snapshot()` (including **`scores: []`** if no `.payout` yet).
   - Return **`"pending"`** on first inject so Go knows bootstrap is armed but snapshot may not have arrived yet.

2. **Go `InstallAviatorScoresObserver`**:
   - On `"pending"` or `"ok"`, **do not fail immediately** on missing snapshot; **`waitSnapshot` for remaining `scoresObserverBudget`** (or until cancel), not capped at **15s** only after `"ok"`.
   - If snapshot wait fails, **do not treat as terminal** unless budget exhausted (retry evaluate only if bootstrap not installed — bootstrap idempotent).

3. **Keep** `installScoresInTargets` first; ensure **all** matching targets get bootstrap (Aviaport wrapper vs inner game — inner is authoritative for `.payouts-block`).

4. **Tests**: Stand-in with **no `.payouts-block` on first paint**, append block via delayed script (existing `delayHistory`); add case where **empty block** mounts first and **`.payout` nodes appear 1–2s later** — assert `entry=ready` and `game scores` sees updated lines.

**Alternatives**:

- **Decouple `entry=ready` from scores install** (mark ready after 007 only; scores best-effort in background) — spec/022 change; lowers operator confusion but weakens “ready means scores readable”.
- **Tie ready to payouts-block in 007** — larger change to `waitReady`; duplicates strip semantics.

**Files likely to change**:

- `internal/worker/scores.go` (bootstrap JS, install loop, snapshot wait policy)
- `specs/022-historical-scores-for-aviator/contracts/aviator-scores-binding.md` (document bootstrap + child observation)
- `tests/integration/onewin_helpers_test.go` (delayed block / delayed `.payout` children)
- `tests/integration/game_scores_delay_test.go` or new test file

**Tests to add or update**:

- Integration: **block appears after ready marker**, then **payout pills stream in** — `waitEntry(..., "ready")` succeeds, second `game scores` after append matches DOM.
- Unit: bootstrap returns `pending` vs `ok` (js test via evaluate in stand-in if feasible).

## Risks & Considerations

- **Longer `entering` phase** (up to 60s) while bootstrap waits for strip — aligns with bug #1; operators should use `status` `entry` field, not iframe visibility alone.
- **Double observers** if bootstrap + block observers not idempotent — must guard with `__supervisorScoresObs` / `__supervisorScoresBootstrap`.
- **Empty strip**: first snapshot `[]` should still allow `entry=ready` once block exists (022 FR-006).
- **Constitution / spec**: document behavior in 022 contract; reference assessment slug in fix commit/tasks if needed.

## Open Questions

- [NEEDS CLARIFICATION: Does `status` stay `entering` with worker alive for ~60s, or does the instance stop quickly?]
- [NEEDS CLARIFICATION: On live, is `.payouts-block` in the **inner** `aviator-next.*` target only (per saved HTML from bug #1)?]
- [NEEDS CLARIFICATION: Should `entry=ready` require at least one `.payout`, or is an **empty** `.payouts-block` sufficient?]