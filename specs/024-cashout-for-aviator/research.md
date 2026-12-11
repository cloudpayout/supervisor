# Research: Aviator Auto Cashout (024)

**Feature**: `specs/024-cashout-for-aviator`  
**Date**: 2026-12-02  
**Planning input**: Auto-cashout UI automation MUST use `internal/worker/scripts/setting-autocashout.js`.

## R1: Configuration script location

**Decision**: Ship and run exactly `internal/worker/scripts/setting-autocashout.js`; load with `//go:embed` from `internal/worker` (new `autocashout.go` or extended `aviator.go`).

**Rationale**: User directive; file already encodes live Spribe DOM (`.controls app-bet-control`, automatic tab, `app-ui-switcher`, `cashout-spinner`). Header documents injection via `AUTO_CASHOUT_MULTIPLIER` and chromedp `Evaluate`.

**Alternatives considered**: Inline Go string (rejected — duplicates maintained script). Separate repo script (rejected).

## R2: When configuration runs in the worker

**Decision**: After `EnterAviator` returns ( **Aviator ready** per 007) and after optional `InstallDemoModeDismiss`, call `SetAutoCashout(ctx, multiplier)`; only then set registry `entry=ready` and start scores observer goroutines.

**Rationale**: Spec FR-004; operators must not see `ready` until pane is configured. Matches today’s `run.go` ordering except scores install moves after cashout.

**Alternatives considered**: Set `ready` before cashout (rejected — violates spec). Separate background goroutine (rejected — silent failure window).

## R3: Frame / evaluation target

**Decision (revised 2026-12-04)**: Evaluate through **`internal/worker/spribe_probe.go`**, the same helpers as `scores.Refresh`: **`pickFirstAviatorNextCDPTarget`** on URLs matching `^https?://aviator-next\.spribegaming(?:\d+\.click|\.com)`, then `listPageFrames` (`Page.getFrameTree`) + **`pickPreferredGameFrame`** with `autocashoutGameFrameURL` (regex or stand-in `frame=1` / `frame=live`) + `evaluateInIsolatedWorld` (world `supervisorAutoCashout`, `AwaitPromise`). At most one CDP page target and one frame per poll. Use **`chromedp.WithDetachOnCancel`** on target sessions. See [plan.md](./plan.md) § `SetAutoCashout` and [contracts/aviator-autocashout.md](./contracts/aviator-autocashout.md).

**Rationale**: Script comment: “Run inside the Spribe game frame (not the casino top document).” Live OOPIF often omits Spribe from `GetTargets` until `aviator-next` mounts; **aviaport** lacks bet panes and must not be a CDP evaluate target.

**Alternatives considered**: Top-document evaluate only (rejected). Probe every `aviatorTargetURL` CDP target with priority sort (rejected 2026-12-04 — noisy, attaches to loader). Single one-shot evaluate with **60s** budget only (rejected after live `no_pane`).

## R4: Multiplier injection

**Decision**: Wrap embedded JS as:

```text
const AUTO_CASHOUT_MULTIPLIER = <json-marshaled float>;
<embedded script body without outer IIFE parens if needed>
```

or replace the placeholder constant line the file documents. Pass `session.Data.AutoCashout` from parse.

**Rationale**: Avoids string formatting float edge cases; JSON number is valid JS literal.

**Alternatives considered**: `fmt.Sprintf("%g", v)` only (acceptable backup; JSON preferred).

## R5: Script result contract

**Decision**: Script returns a JSON string: success `{"ok":true,"multiplier":"<input value>"}`; failure `{"ok":false,"step":"<token>"}`. Go maps `step` to stable worker errors (`autocashout:<step>`) without cookie content.

**Rationale**: Already implemented in `setting-autocashout.js`; enables stand-in assertions and unit tests on mapping.

**Alternatives considered**: Boolean-only return (rejected — weak diagnostics).

## R6: Session file parsing

**Decision**: For registered casino `onewin`, `Parse` requires top-level `data` object with exactly `auto_cashout` (JSON number, finite, `>= 0`). Reject negative, NaN, infinity, non-number. Unknown keys inside `data` fail parse. Other casinos unchanged (no `data` requirement).

**Rationale**: Spec clarifications 2026-12-02; breaking amendment to 007 session contract scoped to `onewin` Aviator path.

**Alternatives considered**: Optional `data` with runtime skip (rejected — user made mandatory).

## R7: Time budgets

**Decision (revised 2026-12-03)**: Keep `aviatorEntryBudget` = 60s for 007 steps. **`autocashoutBudget` = 90s** outer poll; inject per-eval **`AUTO_CASHOUT_DOM_WAIT_MS`** up to **55s**; **250ms** between retryable polls. Stand-in combined wall clock to `entry=ready` target remains **≤ 120s** (spec SC / FR-007). Live runs may use the longer autocashout budget.

**Rationale**: Spec two-minute bound on CI stand-in; live Spribe loader needs Observer-based DOM wait without spamming CDP.

**Alternatives considered**: **60s** autocashout only (rejected on live). **6m** Go budget experiment (reverted). Single shared 60s for entry + cashout (rejected).

## R8: Stand-in DOM

**Decision**: Extend loopback stand-in game frame HTML (`frame=live` and legacy `frame=1`) with a minimal subtree matching `setting-autocashout.js` selectors: one `app-bet-control`, automatic tab that reveals second row, cashout switch (`div.off` → click → on), enabled spinner input accepting numeric entry.

**Rationale**: Default `go test` must prove configuration without live casino. Existing stand-in only had `game-logo` / `app-game` header.

**Alternatives considered**: Live-only tests (rejected — constitution). Separate stand-in URL (rejected — extra operator seam).

## R9: Testing strategy

**Decision**: Unit tests for session `data` parse (required, negative, extra keys, non-onewin omit). Integration: extend `onewin_aviator_confirmation_test.go` or new `onewin_aviator_autocashout_test.go` with `data.auto_cashout`, assert registry `ready` and optional stand-in event or post-config DOM read via small probe script. Update all `onewin` integration session JSON builders (`casinoSessionFile*`) to include `data`.

**Rationale**: Breaking parse change touches many tests; central helpers minimize churn.

**Alternatives considered**: Only new test file without helper updates (rejected — would fail entire suite).