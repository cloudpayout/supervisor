# Bug Assessment: `bindingCalled` from Spribe iframe not received on root tab listener

- **Slug**: historical-scores-error-3
- **Created**: 2026-11-30T05:34:00-06:00
- **Source**: pasted text (+ operator confirmation from same incident thread)
- **Verdict**: valid
- **Severity**: high

## Report (verbatim or summarized)

> The binding event that allows a communication between Go and the browser may be placed at the root document, and not in the cross-origin iframe, that's why may be, the iframe is calling the binding event and it is not reaching to Go. Same error, scores unavailable.

**Operator confirmation (same incident, not URL-fetched):**

- A CDP target exists for **`aviator-next.spribegaming*.click`**.
- **`.payouts-block`** appears within **60 seconds** of game start.
- Registry **`entry`** still does not reach **`ready`**; worker ends with **`scores unavailable`**.

## Symptom

The in-page observer (bootstrap + `.payouts-block` / `.payout` `MutationObserver`) can run in the **Spribe game frame**, but Go never records the first snapshot (`ScoresBinding.hasSnapshot` stays false). `InstallAviatorScoresObserver` exhausts **`scoresObserverBudget`** and `run.go` fails before setting **`entry=ready`**, even though the history strip is visible in the game target.

**Expected:** `supervisorAviatorScores` calls in the game document produce `Runtime.bindingCalled` events that update `ScoresBinding` and complete install.

**Observed:** `scores unavailable` on live; stand-in CI paths often pass (same-origin / single-target evaluate).

## Reproduction

1. Live `onewin` Aviator `start` with session file (branch including 022 + error-2 fixes).
2. Confirm in DevTools / target list: **`aviator-next.spribegaming*.click`** target attached; **`.payouts-block`** visible in that document before 60s.
3. `supervisor status` — **`entry`** stays **`entering`**, then instance stops or logs error; no **`entry ready`**.
4. Worker log shows **`scores unavailable`** (or equivalent) without a successful scores snapshot.

[NEEDS CLARIFICATION: explicit log line from operator binary for this run.]

## Suspected Code Paths

- `internal/worker/scores.go:107-124` — **`RegisterScoresBinding`** runs once before navigate: `chromedp.Listen(ctx, …)` and `runtime.AddBinding` on **`ctx`’s target** (top-level tab).
- **chromedp `Listen` semantics** (v0.23.0): *“calls fn for each event of **the target of the context**”* — not every OOPIF / child target. **`ListenBrowser`** exists for browser-wide / target-domain events; it is **not** used for scores.
- `specs/023-historical-scores-for-aviator/tasks.md` T003 names **`chromedp.ListenTarget`**; no such symbol exists in this chromedp version — implementation uses **`Listen` on root `taskCtx` only** (spec/implementation drift).
- `internal/worker/scores.go:232-246` — `installScoresInTargets` adds **`AddBinding` + `Evaluate`** on each **Spribe CDP target** inside a **2s** child context, then **cancels** that context each iteration. Page script may call `publish()` from the **game `window`**, but **`bindingCalled` may be delivered only on that target’s CDP session**.
- `internal/worker/scores.go:182-213` — `InstallAviatorScoresObserver` succeeds only when **`hasScoresSnapshot(b)`**; observer arm (`ok`/`pending`) is insufficient. No snapshot ⇒ fatal.
- `internal/worker/run.go:189-193` — failure remains **fatal** before **`entry=ready`**.

## Root Cause Hypothesis

**Dual mis-attachment of the CDP bridge on live cross-origin OOPIFs:**

1. **`AddBinding("supervisorAviatorScores")`** on the **root tab** does not expose a callable in the **Spribe execution context** (or exposes it only on the root, while `publish()` uses the **game** `window`). Re-adding binding on the game target in short-lived probes may register in the page for that poll, but …
2. **`chromedp.Listen(taskCtx, …)`** subscribes to **root target events only**, so **`Runtime.EventBindingCalled`** fired from the **game target session** is **never delivered** to `ScoresBinding.Apply`.

The page can appear healthy (target present, strip visible, observer armed) while Go waits forever for a snapshot that **already fired on a session we do not listen to**. This matches operator evidence better than DOM timeout or wrong selector.

**Confidence:** **high** for listener scope mismatch on live OOPIF; **medium** that `AddBinding` must also be pinned on the game target for the instance lifetime (not only per 2s probe).

## Proposed Remediation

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

## Risks & Considerations

- **`ListenBrowser` handler must be fast** (chromedp contract); keep `Apply` lightweight.
- **Multiple Spribe targets** (Aviaport wrapper vs inner game) — listen on all `aviatorTargetURL` matches or only innermost game host.
- **Security / complexity:** Browser-wide listeners increase event volume; filter strictly on `bindingCalled` name **`supervisorAviatorScores`**.
- Fixes **#1** (timeout) and **#2** (bootstrap DOM) are necessary but **not sufficient** if events still do not reach Go.

## Open Questions

- [NEEDS CLARIFICATION: Does `typeof supervisorAviatorScores` in the game target console return `"function"` on live when failure happens?]
- [NEEDS CLARIFICATION: Any `bindingCalled` in raw CDP trace when reproducing?]
- [NEEDS CLARIFICATION: Should root tab `AddBinding` remain for stand-in, with game-target registration additive only?]