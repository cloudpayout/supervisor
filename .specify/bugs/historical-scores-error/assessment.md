# Bug Assessment: Worker fails when `.payouts-block` appears after Aviator ready

- **Slug**: historical-scores-error
- **Created**: 2026-11-29T19:32:00-06:00
- **Source**: pasted text
- **Verdict**: valid
- **Severity**: high

## Report (verbatim or summarized)

> Last instance crashed because it couldn't find the scores. It's important to note that the `div` that contains the payouts can take some time to appear, the whole implementation should poll until the element appears. A timeout of 1 minute is okay. Here's some documents: `C:\Users\oscar\Downloads\aviator-history-scores_files\saved_resource.html`

### Referenced documents (reviewed via WSL)

| File | Saved from | Role |
|------|------------|------|
| `aviator-history-scores.html` | `1win.com/.../v_spribe:aviator` | **Casino shell** — embeds game in `<iframe src=".../aviator.html">`; **no** `.payouts-block` on this document |
| `aviator-history-scores_files/aviator.html` | `aviaport.spribegaming114.click/aviator` | **Aviaport wrapper** — loading chrome; game UI (including history) is not the top document here |
| `aviator-history-scores_files/saved_resource.html` | `aviator-next.spribegaming114.click` | **Spribe game iframe** — history strip lives here: `div.payouts-block` > `div.payout.ng-star-inserted` (e.g. multiplier text + `appcoloredmultiplier`) |

Operator paths on Windows map to `/mnt/c/Users/oscar/Downloads/...` for local review.

**DOM excerpt (game iframe, confirmed):**

```html
<div class="payouts-wrapper">
  <div class="payouts-block">
    <div class="payout ng-star-inserted" style="color: rgb(52, 180, 255);">…</div>
```

The saved game iframe still includes a **loading spinner** block at the top of the document; the payout strip can appear **after** Aviaport/007-ready signals even when the game target is already attached.

## Symptom

On live (or slow) Aviator loads, the supervised instance **fails during worker startup** with a scores-related error after game entry, instead of reaching registry `entry=ready`. The operator expected Supervisor to **keep polling** until the history strip container (`.payouts-block`) appears, with a budget on the order of **one minute**. The worker gives up much sooner and **terminates the run**, which looks like a crash from the operator’s perspective.

## Reproduction

1. Start a supervised `onewin` Aviator session against a **live** (or otherwise slow) shell where the registered Aviator **ready marker** appears **before** `.payouts-block` is in the DOM.
2. Let `EnterAviator` complete (`waitReady` succeeds within its 60s budget).
3. Observe worker execution hit `InstallAviatorScoresObserver` in `internal/worker/run.go`.
4. If `.payouts-block` is still missing when the observer install budget elapses (~10s), the worker logs `scores unavailable`, tears down capture, and returns an error — instance never transitions to `entry=ready`.

**Stand-in note**: Local integration tests seed `.payouts-block` in the stand-in HTML immediately (`tests/integration/onewin_helpers_test.go`), so this timing gap is **not exercised in default CI**.

[NEEDS CLARIFICATION: exact stderr/log line and instance id from the failed run, if available.]

## Suspected Code Paths

### Iframe targeting (must match **007**)

- `internal/worker/scores.go:126-156` — `installScoresObserverJS` first walks **child `iframe` `contentDocument`** from the **current** execution context, then falls back to the current document. On the **1win top page**, cross-origin access to the Spribe game document **throws** (caught); `querySelector(".payouts-block")` on the casino page always returns **absent** → `"wait"`.
- `internal/worker/scores.go:194-220` — **`installScoresInTargets`** is the live path: `chromedp.Targets` + `aviatorTargetURL` (same idea as `gameReadyInAviatorTargets` in `aviator.go`) and `Evaluate` **inside** the Spribe/Aviaport CDP target where `.payouts-block` actually exists.
- `internal/worker/aviator.go:566-579` — `aviatorTargetURL` matches `aviaport.*`, `spribegaming.com`, and URLs containing `spribe` + `/aviator` (note: hostnames like `aviator-next.spribegaming114.click` match via the `spribe` substring rule, not only `spribegaming.com`).
- `internal/worker/scores.go:204-209` — Per-target probe uses a **2s** context timeout; slow frames may need several poll iterations under the global budget.

### Timeout and fatal startup

- `internal/worker/scores.go:159-191` — `InstallAviatorScoresObserver` polls every 100ms but only for **`10 * time.Second`**; returns `fmt.Errorf("scores unavailable")` when `.payouts-block` never yields `"ok"` in that window (JS returns `"wait"` while block is missing **in the game target**).
- `internal/worker/scores.go:126-156` — In-page script does not long-poll; Go must re-run evaluate on the **game target** until the block exists or budget expires.
- `internal/worker/scores.go:169-174` — After `"ok"`, requires `waitSnapshot` within **3 seconds** or fails with `scores unavailable` (secondary failure if binding/snapshot path is slow).
- `internal/worker/run.go:189-193` — **Fatal**: any `InstallAviatorScoresObserver` error stops capture and **returns from `Run`**, so the instance does not reach `entry=ready`.
- `internal/worker/aviator.go:15-17` — Contrast: `EnterAviator` / `waitReady` use **`aviatorEntryBudget = 60 * time.Second`**, so game “ready” and payouts DOM can diverge in time by design.

## Root Cause Hypothesis

On live **1win → Aviaport iframe → Spribe game iframe** stacks, `.payouts-block` exists **only in the innermost game document**. Supervisor already has a CDP-target path (`installScoresInTargets`) for that frame, aligned with **007** ready probing — the failure mode is not “looking on the wrong page forever” but **giving up too soon** while the game iframe is attached but Angular has not yet mounted the payouts wrapper (operator HTML shows loader UI coexisting with eventual `payouts-block`).

The observer **does poll**, but its **DOM-wait budget (10s)** is much shorter than Aviator entry polling (**60s**) and shorter than live strip mount latency. `run.go` treats observer installation as a **hard gate before `entry=ready`**, so a late `.payouts-block` becomes a fatal startup failure. Confidence: **high** for timeout + iframe timing; **low** that selectors are wrong on the saved shell (`payouts-block` / `payout` match the 022 contract).

## Proposed Remediation

**Preferred**: Align scores DOM polling with operator expectation and existing entry budgets.

1. Introduce a dedicated constant (e.g. `scoresObserverBudget = 60 * time.Second`) used by `InstallAviatorScoresObserver` instead of the hard-coded 10s deadline. Reuse `aviatorPollInterval` (100ms) or document the interval in `contracts/aviator-scores-binding.md`.
2. Keep the Go-side poll loop but treat **`installScoresInTargets` as primary on live** (evaluate in each `aviatorTargetURL` CDP target). The top-document `chromedp.Evaluate` path is fine for same-origin stand-in; do not assume iframe `contentDocument` traversal works on 1win. Re-poll until `"ok"` in the **game target** or budget exhaustion; keep idempotent `__supervisorScoresObs`.
3. Ensure `Runtime.addBinding` is registered on the **same target** where the observer runs (already done in `installScoresInTargets` per-target probe).
4. Revisit the post-install **`waitSnapshot` 3s** requirement: once the observer arms, the injected script calls `snapshot()` immediately; empty history should succeed without an extra wait. Prefer treating successful arm (`"ok"`) as sufficient when the initial snapshot is empty, or extend snapshot wait to a fraction of the same 60s budget (only if binding delivery can lag).
5. Update `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md` to state **60s** payouts-block wait and explicitly that polling runs in the **Spribe game frame** (CDP target), not the casino top document.
6. Optional hardening: extend `aviatorTargetURL` with an explicit `spribegaming` hostname prefix rule if future hosts drop the `/aviator` path segment (today `aviator-next.spribegaming114.click` matches via `spribe`).

**Alternatives**:

- **Background installer**: Mark `entry=ready` after `EnterAviator`, install scores observer asynchronously; refuse `game scores` until `scores.installed`. Reduces startup blast radius but changes the meaning of “ready” relative to 023 unless spec is amended.
- **In-page poll only**: Long `setInterval` in injected JS instead of Go loop — harder to cancel on worker shutdown and duplicates logic; Go loop is already correct shape.

**Files likely to change**:

- `internal/worker/scores.go` (budget, optional `waitSnapshot` tuning)
- `internal/worker/run.go` (only if error handling policy changes — not required for timeout fix)
- `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md`
- `tests/integration/onewin_helpers_test.go` (stand-in delay hook for late `.payouts-block`)
- `tests/integration/onewin_start_test.go` or new `scores_observer_delay_test.go`

**Tests to add or update**:

- Stand-in test: **delay injection** of `.payouts-block` (e.g. append block after N seconds via `/supervisor-history` or a query flag) and assert instance still reaches `entry=ready` within 60s.
- Unit test: `InstallAviatorScoresObserver` respects new budget constant (table-driven with fake clock if feasible, or document via integration only).
- Regression: existing `TestGameScoresHeadlessSeeded` remains green when block is present immediately.

## Risks & Considerations

- **Startup latency**: Worst-case 60s wait before `entry=ready` on instances where the strip never appears (misconfiguration or DOM change) — same order as existing Aviator entry budget.
- **Spec/traceability**: Constitution principle I requires spec/task citation for behavior change; document budget in 022 contract.
- **Live DOM drift**: Operator save confirms `.payouts-block` / `.payout`; longer polling addresses late mount, not wrong frame.
- **Stand-in fidelity**: Stand-in should nest payouts in a **child frame** (or delay mount there) so tests mirror live iframe depth, not only top-document `frame=live`.
- **No API change** for `game scores` CLI; worker lifecycle timing changes only.

## Open Questions

- [NEEDS CLARIFICATION: Did failure happen on **live casino** only, or also stand-in?]
- [NEEDS CLARIFICATION: Was `.payouts-block` absent entirely, or present but no snapshot (binding/frame issue)? Worker logs would distinguish 10s poll timeout vs 3s snapshot wait.]
- [NEEDS CLARIFICATION: Should `entry=ready` remain blocked until scores observer arms, or should entry succeed and scores install best-effort in background?]