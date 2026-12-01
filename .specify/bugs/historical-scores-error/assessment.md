# Bug Assessment: Worker fails when `.payouts-block` appears after Aviator ready

- **Slug**: historical-scores-error
- **Created**: 2026-11-29T19:32:00-06:00
- **Source**: pasted text
- **Verdict**: valid
- **Severity**: high
- **Status**: open
- **Updated**: 2026-12-01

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

## Loop 1 — 2026-11-29T20:10:00-06:00

- **Trigger**: new report
- **Formerly**: `historical-scores-error-2`
- **Source**: pasted text

### Bug Assessment: Entry stays `entering` while game iframe is up; need in-page wait for `.payouts-block`

#### Report (verbatim or summarized)

> Still the status doesn't update to `ready` even though the aviator iframe is already loaded. We should observe the `<div class='payouts-block>'` and the elements that will added inside of it.

##### Relation to prior bug (`historical-scores-error`)

Bug **#1** extended Go polling to **60s** and prioritized the Spribe **CDP game target**. This report is a **follow-on**: the operator still sees the game iframe loaded (visually or via 007 probes) but registry **`entry` never becomes `ready`**. The reporter asks for **DOM observation** of `.payouts-block` and **dynamic `.payout` children**, not only repeated `querySelector` from Go.

#### Symptom

After `start`, `status` may show **`running`** with **`entry` = `entering`** (or the worker exits without `entry=ready`) even though the Aviator **iframe / game shell appears loaded**. Expected: once the history strip container exists in the **game document**, the worker completes scores setup and flips **`entry` to `ready`** (per **022** / **007**).

Observed failure class remains **`scores unavailable`** on the worker path that gates `entry=ready` (`internal/worker/run.go`).

#### Reproduction

1. Start `onewin` Aviator with a session file (live or stand-in that mimics late history UI).
2. Wait until the play page shows the game iframe / loader cleared (operator perception: “iframe loaded”).
3. Run `supervisor status` — **`entry` remains `entering`** for extended period, then worker may exit without **`entry ready`** log, or hang until scores budget elapses.
4. Contrast: **007 `EnterAviator`** can succeed earlier because **`waitReady`** treats signals such as `.main-loading`, `app-root`, or `canvas` in nested iframes as ready — **without** requiring `.payouts-block` (`aviatorReadyEvaluate` in `internal/worker/aviator.go`).

[NEEDS CLARIFICATION: exact worker log tail — `scores unavailable` vs `controls` vs timeout on `EnterAviator`.]

[NEEDS CLARIFICATION: is the deployed binary built from the `historical-scores-error` fix branch, or an older 10s budget build?]

#### Suspected Code Paths

- `internal/worker/run.go:189-205` — **`InstallAviatorScoresObserver` failure is still fatal**; registry `entry=ready` is set only after it returns `nil`.
- `internal/worker/aviator.go:297-340` — **Aviator ready ≠ payouts strip ready**: `innerReady` accepts loader chrome and nested `app-root` before `.payouts-block` exists in the Spribe document (matches operator “iframe loaded” vs status stuck).
- `internal/worker/scores.go:128-158` — `installScoresObserverJS` returns **`"wait"`** when `.payouts-block` is missing; **no in-page observer** waits for the block to be **inserted**. Relies on Go re-evaluating every **100ms** up to **60s**.
- `internal/worker/scores.go:179-191` — After script returns **`"ok"`**, if **`waitSnapshot`** does not see a binding event within **~15s**, install **returns error immediately** and does **not** resume the outer poll loop (brittle on slow binding or wrong target binding).
- `internal/worker/scores.go:202-220` — Per-target probe uses **2s** timeout; game nested under Aviaport may need the **inner** CDP target (`aviator-next.spribegaming*.click`) — if only the wrapper target is probed while the block lives in a child frame, Go polling may spin until budget unless the inner target is listed.
- `internal/worker/scores.go:142-143` — After arm, **childList observer on `.payouts-block`** already watches **`.payout` insertions** — but only **after** the block exists; it does not satisfy the reporter’s need to **discover the block itself** via observation.

#### Root Cause Hypothesis

Two coupled gaps explain “iframe loaded” but **`entry` not `ready`**:

1. **Milestone mismatch (high confidence)**: **007 ready** and “iframe loaded” fire when shell/loader/game root exist; **`entry=ready`** additionally requires scores observer install + snapshot, which needs **`.payouts-block` in the correct CDP target**. The strip can mount **later** than shell ready.

2. **Install strategy gap (medium–high confidence)**: The implementation uses **ephemeral** `Evaluate` polls (“is block there yet?”) instead of a **one-shot injected bootstrap** that uses a **`MutationObserver` on `document`** (or `documentElement`) to detect **`.payouts-block` insertion**, then attaches the existing block-level observer for **`.payout` children**. That matches the operator request and avoids missing mounts between ticks or failing permanently when `arm()` returns `ok` but the CDP binding snapshot is delayed.

Confidence: **high** for gating logic; **medium** for which of timeout vs snapshot-wait vs wrong target dominates in the user’s latest run without logs.

#### Proposed Remediation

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
- `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md` (document bootstrap + child observation)
- `tests/integration/onewin_helpers_test.go` (delayed block / delayed `.payout` children)
- `tests/integration/game_scores_delay_test.go` or new test file

**Tests to add or update**:

- Integration: **block appears after ready marker**, then **payout pills stream in** — `waitEntry(..., "ready")` succeeds, second `game scores` after append matches DOM.
- Unit: bootstrap returns `pending` vs `ok` (js test via evaluate in stand-in if feasible).

#### Risks & Considerations

- **Longer `entering` phase** (up to 60s) while bootstrap waits for strip — aligns with bug #1; operators should use `status` `entry` field, not iframe visibility alone.
- **Double observers** if bootstrap + block observers not idempotent — must guard with `__supervisorScoresObs` / `__supervisorScoresBootstrap`.
- **Empty strip**: first snapshot `[]` should still allow `entry=ready` once block exists (022 FR-006).
- **Constitution / spec**: document behavior in 022 contract; reference assessment slug in fix commit/tasks if needed.

#### Open Questions

- [NEEDS CLARIFICATION: Does `status` stay `entering` with worker alive for ~60s, or does the instance stop quickly?]
- [NEEDS CLARIFICATION: On live, is `.payouts-block` in the **inner** `aviator-next.*` target only (per saved HTML from bug #1)?]
- [NEEDS CLARIFICATION: Should `entry=ready` require at least one `.payout`, or is an **empty** `.payouts-block` sufficient?]


## Loop 2 — 2026-11-30T05:34:00-06:00

- **Trigger**: new report
- **Formerly**: `historical-scores-error-3`
- **Source**: pasted text (+ operator confirmation from same incident thread)

### Bug Assessment: `bindingCalled` from Spribe iframe not received on root tab listener

#### Report (verbatim or summarized)

> The binding event that allows a communication between Go and the browser may be placed at the root document, and not in the cross-origin iframe, that's why may be, the iframe is calling the binding event and it is not reaching to Go. Same error, scores unavailable.

**Operator confirmation (same incident, not URL-fetched):**

- A CDP target exists for **`aviator-next.spribegaming*.click`**.
- **`.payouts-block`** appears within **60 seconds** of game start.
- Registry **`entry`** still does not reach **`ready`**; worker ends with **`scores unavailable`**.

#### Symptom

The in-page observer (bootstrap + `.payouts-block` / `.payout` `MutationObserver`) can run in the **Spribe game frame**, but Go never records the first snapshot (`ScoresBinding.hasSnapshot` stays false). `InstallAviatorScoresObserver` exhausts **`scoresObserverBudget`** and `run.go` fails before setting **`entry=ready`**, even though the history strip is visible in the game target.

**Expected:** `supervisorAviatorScores` calls in the game document produce `Runtime.bindingCalled` events that update `ScoresBinding` and complete install.

**Observed:** `scores unavailable` on live; stand-in CI paths often pass (same-origin / single-target evaluate).

#### Reproduction

1. Live `onewin` Aviator `start` with session file (branch including 022 + error-2 fixes).
2. Confirm in DevTools / target list: **`aviator-next.spribegaming*.click`** target attached; **`.payouts-block`** visible in that document before 60s.
3. `supervisor status` — **`entry`** stays **`entering`**, then instance stops or logs error; no **`entry ready`**.
4. Worker log shows **`scores unavailable`** (or equivalent) without a successful scores snapshot.

[NEEDS CLARIFICATION: explicit log line from operator binary for this run.]

#### Suspected Code Paths

- `internal/worker/scores.go:107-124` — **`RegisterScoresBinding`** runs once before navigate: `chromedp.Listen(ctx, …)` and `runtime.AddBinding` on **`ctx`’s target** (top-level tab).
- **chromedp `Listen` semantics** (v0.23.0): *“calls fn for each event of **the target of the context**”* — not every OOPIF / child target. **`ListenBrowser`** exists for browser-wide / target-domain events; it is **not** used for scores.
- `specs/023-historical-scores-for-aviator/tasks.md` T003 names **`chromedp.ListenTarget`**; no such symbol exists in this chromedp version — implementation uses **`Listen` on root `taskCtx` only** (spec/implementation drift).
- `internal/worker/scores.go:232-246` — `installScoresInTargets` adds **`AddBinding` + `Evaluate`** on each **Spribe CDP target** inside a **2s** child context, then **cancels** that context each iteration. Page script may call `publish()` from the **game `window`**, but **`bindingCalled` may be delivered only on that target’s CDP session**.
- `internal/worker/scores.go:182-213` — `InstallAviatorScoresObserver` succeeds only when **`hasScoresSnapshot(b)`**; observer arm (`ok`/`pending`) is insufficient. No snapshot ⇒ fatal.
- `internal/worker/run.go:189-193` — failure remains **fatal** before **`entry=ready`**.

#### Root Cause Hypothesis

**Dual mis-attachment of the CDP bridge on live cross-origin OOPIFs:**

1. **`AddBinding("supervisorAviatorScores")`** on the **root tab** does not expose a callable in the **Spribe execution context** (or exposes it only on the root, while `publish()` uses the **game** `window`). Re-adding binding on the game target in short-lived probes may register in the page for that poll, but …
2. **`chromedp.Listen(taskCtx, …)`** subscribes to **root target events only**, so **`Runtime.EventBindingCalled`** fired from the **game target session** is **never delivered** to `ScoresBinding.Apply`.

The page can appear healthy (target present, strip visible, observer armed) while Go waits forever for a snapshot that **already fired on a session we do not listen to**. This matches operator evidence better than DOM timeout or wrong selector.

**Confidence:** **high** for listener scope mismatch on live OOPIF; **medium** that `AddBinding` must also be pinned on the game target for the instance lifetime (not only per 2s probe).

#### Proposed Remediation

**Preferred:** Treat the Spribe game CDP target as the **authoritative scores session**.

1. **`RegisterScoresBinding` (or successor):**
   - Use **`chromedp.ListenBrowser`** on the browser context **or** attach a dedicated **`Listen`** on each **aviator game target context** created with `chromedp.NewContext(ctx, chromedp.WithTargetID(id))`, all fanning into one `ScoresBinding.Apply`.
   - Ensure **`Runtime.enable`** + **`Runtime.addBinding`** on the **game target** once that target appears (not only inside cancelled 2s probes). Keep idempotent registration across polls.

2. **`installScoresInTargets`:**
   - After first successful bootstrap (`pending`/`ok`) on a game URL, **retain** a long-lived child context for that target (or register listeners at browser level) instead of canceling immediately after each evaluate.
   - Optional: stop re-injecting bootstrap if `__supervisorScoresBootstrap` already set (page state persists).

3. **Verification logging (temporary or debug):**
   - NOTICE when first `bindingCalled` arrives (target URL hash only, no payload secrets).
   - Distinguish “observer pending” vs “snapshot received” in logs for live triage.

4. **Docs:** Update `contracts/aviator-scores-binding.md` — binding + event listener must be bound to **game execution context**; root tab registration alone is insufficient for cross-origin embeds.

**Alternatives:**

- **Poll fallback:** If no binding event within N ms after `ok`, `Evaluate` a read-only snapshot JSON in the game target (violates streaming-only design but unblocks `entry=ready`) — higher complexity, spec amendment.
- **Decouple `entry=ready` from snapshot** — spec change; does not fix `game scores`.

**Files likely to change**:

- `internal/worker/scores.go` — `RegisterScoresBinding`, `installScoresInTargets`, possibly new `attachScoresTarget(ctx, targetID, *ScoresBinding)`
- `internal/worker/run.go` — if registration splits into pre-navigate + post-target discovery
- `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md`
- `tests/unit/game_scores_test.go` — listener registration behavior if testable without Chrome
- Integration: may require **cross-origin stand-in** or target URL assert in existing tests

**Tests to add or update**:

- Document **why** stand-in passes (often single target); add test or comment asserting **`ListenBrowser`** / per-target listener is wired (table test or integration with two logical targets if feasible).
- Regression: existing `TestGameScoresDelayed*` must stay green.

#### Risks & Considerations

- **`ListenBrowser` handler must be fast** (chromedp contract); keep `Apply` lightweight.
- **Multiple Spribe targets** (Aviaport wrapper vs inner game) — listen on all `aviatorTargetURL` matches or only innermost game host.
- **Security / complexity:** Browser-wide listeners increase event volume; filter strictly on `bindingCalled` name **`supervisorAviatorScores`**.
- Fixes **#1** (timeout) and **#2** (bootstrap DOM) are necessary but **not sufficient** if events still do not reach Go.

#### Open Questions

- [NEEDS CLARIFICATION: Does `typeof supervisorAviatorScores` in the game target console return `"function"` on live when failure happens?]
- [NEEDS CLARIFICATION: Any `bindingCalled` in raw CDP trace when reproducing?]
- [NEEDS CLARIFICATION: Should root tab `AddBinding` remain for stand-in, with game-target registration additive only?]


## Loop 3 — 2026-11-30T06:24:00-06:00

- **Trigger**: new report
- **Formerly**: `historical-scores-error-4`
- **Source**: pasted text

### Bug Assessment: Entry stays entering because ready waits on a binding snapshot

#### Report (verbatim or summarized)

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

#### Symptom

After a live `onewin` Aviator start, `status` stays `running` with `entry=entering`, then the worker logs `scores unavailable` and the instance never records `entry=ready`. The game iframe and `.payouts-block` are already present. Expected: `entry=ready` when Aviator entry finishes, and `game scores` prints the strip from the Spribe document.

#### Reproduction

1. Start live `onewin` Aviator with a session file on the branch that includes `historical-scores-error` through Loop 2.
2. Confirm a CDP target for `aviator-next.spribegaming*.click` and a visible `.payouts-block` within 60 seconds.
3. `supervisor status` remains `entry=entering`.
4. Worker ends with `scores unavailable`. No `entry ready` notice.

#### Suspected Code Paths

- `internal/worker/run.go:189-199` — `InstallAviatorScoresObserver` must return nil before `Entry` is set to `ready`. Failure stops the worker.
- `internal/worker/scores.go:224-255` — install returns success only when `hasScoresSnapshot` is set from a binding payload.
- `internal/worker/scores.go:149-156` — `gameContext` cancels the iframe session when `enableScoresBinding` (`Runtime.addBinding`) returns an error, so that target is skipped.
- `internal/worker/scores.go:107-124` — `AddBinding` is issued once against an already-created target. No `Runtime.executionContextCreated` handler re-adds the binding.
- `internal/worker/aviator.go` `EnterAviator` — 007 ready (game surface) already succeeded before this scores gate. Pre-022 `main` set `entry=ready` immediately after that.

#### Root Cause Hypothesis

The startup gate treats “binding snapshot received” as the definition of `entry=ready`. On the live OOPIF, `Runtime.addBinding` does not install `supervisorAviatorScores` into the execution context that already exists, so the in-page observer never produces `bindingCalled`. Go waits out `scoresObserverBudget` and fails. The DOM itself is reachable by `Runtime.evaluate` on that same target; the missing piece is the event, not the element. Confidence: **high** for the gate and the missing event; **medium** that late `AddBinding` is the precise Chrome reason (consistent with CDP behavior, not yet traced on this run).

#### Approach comparison

| # | Approach | Meets “ready when the game is up” | Meets “game scores prints the strip” | Note |
|---|----------|--------------------------------------|----------------------------------------|------|
| 1 | `Runtime.evaluate` return value is the snapshot; ignore `bindingCalled`; do not skip the target if `AddBinding` fails | Only if evaluate succeeds before the 60s budget | Yes, if evaluate runs in the game target | Still blocks `entry=ready` on the read |
| 2 | Set `ready` after `EnterAviator`; a missed strip must not stop the worker | Yes | No, while `game scores` still reads only the binding cache | Restores 007 status; scores stay broken |
| 3 | Both: ready after Aviator entry, and `game scores` evaluates the game target at call time | Yes | Yes | Binding and observer become optional |
| 4 | `DOM.getDocument` pierce, or evaluate that walks open shadow roots | Same as 1 if it stays a startup gate | Yes, if the node is only in an open shadow root | Saved shell HTML showed `.payouts-block` in light DOM. Extra machinery until a light-DOM evaluate fails |
| 5 | Re-`AddBinding` on every `executionContextCreated` | No, while ready still waits on the event | Only if the binding then fires | Keeps the fragile channel as the gate |

#### Proposed Remediation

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

#### Risks & Considerations

- `game scores` during the brief window before the strip mounts returns the not-ready / unavailable error even though `status` says `entry=ready`. That matches “read what is visible now,” not “ready means the strip exists.”
- Each `game scores` pays for a CDP evaluate on the game target. That is one round trip, inside the existing 15-second command budget.
- Keeping `AddBinding` without using it does no harm. Do not close the iframe context (`WithDetachOnCancel` stays).
- Spec 022 currently describes ready as after the scores observer. The contract note above is the trace for this behavior change.

#### Open Questions

- [NEEDS CLARIFICATION: none for the preferred approach. A live evaluate trace is needed only if approach 3 still prints no scores after `entry=ready`.]


## Loop 4 — 2026-11-30T06:33:00-06:00

- **Trigger**: new report
- **Formerly**: `historical-scores-error-5`
- **Source**: pasted text ("Option 1")

### Bug Assessment: Live scores still fail with no visibility into the read path

#### Report (verbatim or summarized)

**Option 1** from the post–Loop 3 follow-up: instrument the live `game scores` read path before attempting another functional fix. After Loop 3 (approach 3: `entry=ready` after Aviator entry; `Refresh` uses `Runtime.evaluate` on Aviator CDP targets), live onewin Aviator still reports **scores unavailable** (or equivalent refusal) while the operator can confirm `.payouts-block` and `.payout` children in the `aviator-next.spribegaming*.click` document.

The proposed next step is **diagnostic logging**, not another DOM reader variant yet:

1. On each scores read, list **every** Chrome target URL (not only those that pass `aviatorTargetURL`).
2. For each target considered for a read, log **attach** outcome (`gameContext` success vs error).
3. Log the **raw** `Runtime.evaluate` return string and any evaluate error.
4. Log why `hasSnapshot` remains false after `Refresh` (no targets, attach failures, empty evaluate, JSON parse failure, etc.).

Branch decisions from that log:

| Observation | Next fix direction |
|---------------|-------------------|
| No `aviator-next` target listed | Frame-tree / target discovery (approach 3 in follow-up list) |
| Target listed but attach error | CDP session / context attach |
| Attach OK, evaluate `""` while pills visible | DOM pierce / shadow walk (error-4 approach 4) or wrong execution context |
| Valid JSON array but CLI still errors | Socket / `SnapshotJSON` gate |

#### Symptom

Live Aviator instance reaches `entry=ready` (after error-4), but `game scores <id>` still fails. The operator sees the history strip in DevTools on the Spribe iframe. Expected: either printed multipliers or **actionable** instance-log detail explaining which step failed. Actual: opaque `scores unavailable` / `aviator not ready` with no per-target read trace.

#### Reproduction

1. Build supervisor with the Loop 3 fix applied.
2. `supervisor start` with a live onewin Aviator session (not `SUPERVISOR_PAGE_URL`).
3. Wait until `status` shows `entry=ready`.
4. Run `supervisor game scores <instance-id>`.
5. Observe failure; inspect instance log — no structured breakdown of targets, attach, or evaluate results.

[NEEDS CLARIFICATION: exact CLI error string on the failing live run after error-4 — `aviator not ready` vs `scores unavailable`.]

#### Suspected Code Paths

- `internal/worker/scores.go:244-263` — `Refresh` iterates `chromedp.Targets`, filters with `aviatorTargetURL`, calls `gameContext` and `readScores`; failures are silent (`continue`).
- `internal/worker/scores.go:266-282` — `readScores` returns `false` on evaluate error, empty string, or JSON unmarshal failure; no logging.
- `internal/worker/scores.go:78-86` — `SnapshotJSON` returns `aviator not ready` when `!hasSnapshot` after a failed `Refresh`.
- `internal/worker/run.go:158-161` — capture `Scores` handler calls `scores.Refresh(taskCtx)` then `SnapshotJSON()`.
- `internal/worker/scores.go:566-579` (`aviator.go`) — `aviatorTargetURL` filter may skip relevant targets if URL shape differs from live.
- `internal/worker/capture.go:126-138` — socket surfaces worker error as `ERR <message>` to CLI.
- `internal/cli/game_scores.go:89-94` — CLI wraps socket errors as `game scores failed`.

#### Root Cause Hypothesis

The functional read path may be failing for several distinct reasons (wrong target set, failed attach, evaluate on empty/wrong document, or snapshot gate). The implementation **discards** that evidence: `Refresh` and `readScores` use early `continue` / `return false` without writing to the instance log. Operators and developers cannot distinguish “no Spribe target” from “evaluate returned empty on the correct target” without attaching a debugger. Confidence: **high** for the observability gap; **low** for which live failure mode applies until instrumentation is run once.

#### Proposed Remediation

**Preferred**: Add **opt-in** scores read diagnostics controlled by environment variable `SUPERVISOR_SCORES_DEBUG=1` (worker process only, consistent with `SUPERVISOR_PAGE_URL` test overrides). When set, on each `Refresh` invoked from the capture `Scores` handler:

1. Log `scores refresh begin` once per request (include target count from `chromedp.Targets`).
2. For **all** targets: log `target url=<url> type=<type> aviator_match=<bool>`.
3. For each target with `aviator_match=true`: log `scores attach target_id=…` and `ok` or `err=<one line>`.
4. For each attach that proceeds: log `scores evaluate raw=<truncated>` or `scores evaluate err=<one line>`; cap raw length (e.g. 256 bytes) to avoid log blow-up; redact secrets via existing `logfmt.Redact`.
5. If `Refresh` returns false: log `scores refresh miss reason=<summary>` (e.g. `no_aviator_targets`, `all_evaluate_empty`, `json_parse_failed`).
6. If `SnapshotJSON` fails with `!hasSnapshot`: log `scores snapshot none` at notice level when debug is on.

Thread the instance `*logfmt.FileLog` (or a narrow `func(string)` debug hook) into `ScoresBinding` at construction in `Run`, so lines land in the same instance log as `entry ready` and are visible via existing test `debugLog` helpers.

Do **not** change DOM logic, ready timing, or binding behavior in this fix — diagnostics only.

**Alternatives**:

- **Always-on notice logs** for failed reads — simpler but noisy in production; prefer env gate.
- **CLI-side debug** — insufficient; attach and evaluate run only in the worker.
- **One-shot `supervisor game scores --debug`** — would require socket protocol extension; env on worker is smaller scope.

**Files likely to change**:

- `internal/worker/scores.go` — debug logging in `Refresh` / `readScores`; optional `SetScoresDebug` or constructor field on `ScoresBinding`
- `internal/worker/run.go` — pass sink into scores binding when `SUPERVISOR_SCORES_DEBUG` is set
- `tests/unit/` or `internal/worker/` — unit test that mock/log capture records target lines when env set (no Chrome required if hook is injectable)

**Tests to add or update**:

- Unit test: with a fake log sink and stubbed target list / evaluate outcomes, assert log lines contain URL, attach error, and evaluate raw snippet.
- Integration: optional — run stand-in with `SUPERVISOR_SCORES_DEBUG=1`, `game scores`, assert instance log contains `scores refresh` and at least one `target url=` line (does not assert live URLs).

#### Risks & Considerations

- Log volume if debug left on in long-running instances — mitigate with per-request logging only on `SCORES` socket calls, not on background observer poll.
- Target URLs may contain session query parameters — rely on `logfmt.Redact` and cookie secret list.
- Diagnostics do not fix live scores; they unblock choosing among DOM pierce, frame tree, or target URL filter changes.
- No change to operator-facing success path when debug is off.

#### Open Questions

- [NEEDS CLARIFICATION: After error-4, does live `status` show `entry=ready` while only `game scores` fails, or does entry regress?]
- [NEEDS CLARIFICATION: Does the live CDP target list include multiple `spribegaming` frames (aviaport vs aviator-next) and which URL does evaluate currently hit?]


## Loop 5 — 2026-11-30T07:18:00-06:00

- **Trigger**: new report
- **Formerly**: `historical-scores-error-6`
- **Source**: pasted text (retrospective; live incident + fix on branch `historical-scores`)

### Bug Assessment: Live game scores need OOPIF frame-tree read when GetTargets omits Spribe

#### Report (verbatim or summarized)

After Loop 3 (decouple `entry=ready` from binding; evaluate-at-call on CDP targets) and Loop 4 (diagnostics + socket reliability work), **live onewin Aviator** still failed `supervisor game scores <id>` while DevTools showed `.payouts-block` / `.payout` in `aviator-next.spribegaming*.click`.

Observed during the incident:

1. **Client** sometimes reported `read unix …sock: i/o timeout` even though instance logs already contained a full `scores refresh` in the same second (handler hung before replying on the socket).
2. **Client** sometimes responded quickly with `aviator not ready` after socket fixes.
3. **`SUPERVISOR_SCORES_DEBUG=1`** on the worker logged:
   - `target_count=2` — only 1win play tab + a **service worker**
   - `aviator_match=false` on the 1win play URL (expected)
   - `scores evaluate label=root raw=`
   - `scores refresh miss reason=no_aviator_targets`
   - `scores snapshot none`
4. **Success path** after implementation: frame-tree logging shows `spribegaming` URLs; isolated-world or target evaluate returns JSON multipliers; `game scores` prints lines on stdout.

Project skill capturing reason (3): `.cursor/skills/aviator-oopif-scores-read/`.

#### Symptom

**Expected:** With `entry=ready`, `game scores` prints visible historical multipliers from the Spribe document.

**Actual (before fix):** Socket hang (`i/o timeout`) or fast `aviator not ready` with logs proving **no Spribe CDP target** in `GetTargets` and **empty root evaluate**, despite pills visible in the OOPIF.

#### Reproduction

1. Build supervisor from `historical-scores` worktree; `SUPERVISOR_SCORES_DEBUG=1 ./supervisor start` with live onewin Aviator session (not stand-in).
2. Wait for `entry ready` in registry / logs (`scores socket handler v2` in log after worker start).
3. `./supervisor game scores <id>` using the **same binary** used for `start`.
4. **Before fix:** i/o timeout and/or `aviator not ready`; log shows `no_aviator_targets`.
5. **After fix:** scores on stdout or clear `scores frame url=` + `scores refresh hit source=frame` in log.

#### Suspected Code Paths

| Location | Role |
|----------|------|
| `internal/worker/scores.go` — `Refresh`, `readScores`, `readScoresFrameTree`, `mergeScoreTargets`, `noteTarget` | Scores read path; frame tree + target merge |
| `internal/worker/scores.go` — `SnapshotJSON`, `scoresDebug()` | Deadlock when logging under mutex → socket hang |
| `internal/worker/scores.go` — `RegisterScoresBinding` + `ListenBrowser` | Discover Spribe targets when `GetTargets` lags |
| `internal/worker/run.go` — `pollKnownTargets`, `RequestSnapshot`, worker notice `scores socket handler v2` | Target poll + bounded SCORES handler |
| `internal/worker/capture.go` — `serveScoresConn` | SCORES no longer shares capture mutex |
| `internal/worker/aviator.go` — `aviatorTargetURL`, `aviatorTargetPriority` | Which URLs/frames qualify |
| `internal/browser/chromedp.go` | Site-isolation flags; does not remove OOPIF as separate documents |

#### Root Cause Hypothesis

**Layer A — socket (confidence: high):** With debug enabled, `SnapshotJSON` held `ScoresBinding.mu` and called `scoresDebug()`, which re-locked `mu` → handler goroutine blocked forever → no `ERR`/`OK` line → CLI `i/o timeout`. Separately, SCORES behind the capture mutex could stall behind screenshot work.

**Layer B — wrong document (confidence: high):** Live history lives in **OOPIF** `aviator-next` (and/or `aviaport`), not the 1win tab. `chromedp.Targets` / `target.GetTargets` on the incident often returned **only two targets** (top page + service worker). `readScoresJS` on the root tab cannot read cross-origin iframe DOM via `contentDocument`. Hence `no_aviator_targets` and empty `raw=` even when DevTools shows the strip.

**Layer C — discovery (confidence: medium):** Spribe targets may appear in `Page.getFrameTree` and via `target.EventTargetCreated` before or without stable listing in `GetTargets`. Without `ListenBrowser`, periodic target poll, and **frame-tree isolated-world evaluate**, the worker never attached reads to the game document.

#### Proposed Remediation

**Preferred (implemented on branch; encode as regression contract for error-6 fix/test):**

1. **Never deadlock on SCORES:** `SnapshotJSON` copies `hasSnapshot`, `debug`, and `latest` under lock, unlocks, then logs `scores snapshot none`. Add `TestSnapshotJSONDoesNotDeadlockWithDebug`.
2. **Socket responsiveness:** `serveScoresConn` does not take the capture mutex (CAPTURE only). `RequestSnapshot` runs bounded `Refresh` + `SnapshotJSON` synchronously within `scoresRefreshHandler` / `ScoresSocketBudget`.
3. **Target discovery:** `chromedp.ListenBrowser` on `EventTargetCreated` / `EventTargetInfoChanged` → `noteTarget` for `aviatorTargetURL` matches; background `pollKnownTargets` merges into `knownTargets` via `mergeScoreTargets`.
4. **OOPIF read:** After target iteration, `readScoresFrameTree`: `Page.getFrameTree` on root, log `scores frame url=`, for matching frames run `Page.createIsolatedWorld` + `Runtime.evaluate` with `readScoresJS`; store snapshot on non-empty JSON array. Keep ephemeral `WithTargetID` evaluate per listed target (priority `aviator-next` first).
5. **Operability:** Log `scores socket handler v2` at worker start; require **stop → start** with rebuilt binary (`start` spawns `os.Args[0] worker run`).
6. **Docs:** Project skill `.cursor/skills/aviator-oopif-scores-read/SKILL.md` for future triage.

**Alternatives not chosen:**

- `--disable-web-security` — rejected (out of scope, unsafe).
- Binding-only / observer-only read — insufficient when `addBinding` misses existing iframe context (errors 1–3).
- DOM pierce on root only — fails when game is strictly OOPIF and targets are absent from `GetTargets`.

**Files likely to change** (already touched in incident branch; formalize in fix.md):

- `internal/worker/scores.go`
- `internal/worker/run.go`
- `internal/worker/capture.go`
- `internal/worker/scores_snapshot_test.go`, `scores_request_test.go`, `scores_debug_test.go`
- `tests/unit/game_scores_test.go` (socket no-snapshot fast path)
- Optional: `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md` (read path: targets + frame tree)
- `.cursor/skills/aviator-oopif-scores-read/` (operational knowledge)

**Tests to add or update:**

- Keep existing unit deadlock + socket tests green.
- Integration: stand-in still passes `TestGameScoresHeadlessSeeded` (target/frame path must not regress loopback).
- **Gap (live-only):** no CI proof of OOPIF frame read — document manual check: log must show `scores frame url=…spribegaming…` and stdout multipliers after `game scores`.

#### Risks & Considerations

- **Isolated world** may not see all game DOM in every Chrome build; retain `WithTargetID` path when targets appear in `GetTargets`.
- **Log volume** with `SUPERVISOR_SCORES_DEBUG=1`; keep env-gated.
- **Worker binary drift:** operator must use one rebuilt `supervisor` for `start` and `game scores`.
- Background `InstallAviatorScoresObserver` may still log `scores unavailable` after 60s without affecting successful frame/target read.

#### Open Questions

- [NEEDS CLARIFICATION: Whether CI should add a multi-frame stand-in that simulates OOPIF-only scores without a Spribe target URL in `GetTargets`.]
- [NEEDS CLARIFICATION: Contract update for 022 — frame-tree read as normative for live vs optional fallback.]

