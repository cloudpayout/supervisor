# Implementation Plan: Aviator Bet Amount (session data)

**Branch**: `031-bet-amount-for-aviator` | **Date**: 2026-12-13 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/031-bet-amount-for-aviator/spec.md` and operator reference script `C:\Users\oscar\Downloads\setting-bet-amount.js` (`/mnt/c/Users/oscar/Downloads/setting-bet-amount.js`).

## Summary

Add mandatory **`data.bet_amount`** (finite, strictly positive JSON number) to the Aviator session contract for all Aviator-enabled casinos (`onewin` and `brazino`), automatically apply and verify it on the first bet control pane (`.controls app-bet-control` → `.spinner.big .input input`) immediately after `SetAutoCashout` during post-ready entry using a dedicated embedded script (`internal/worker/scripts/setting-bet-amount.js`, modeled on the operator's `setting-bet-amount.js` keyboard/input/change/blur sequence with locale-aware numeric verification at `1e-6` tolerance and fast post-blur clamp detection), and extend per-round strategy pane drift verification (`VerifyBetPane`) to verify both `data.auto_cashout` and `data.bet_amount` atomically on every completed round so stake drift stops the instance immediately and cleans up browser data.

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, module `github.com/cloudpayout/supervisor`)

**Primary Dependencies**: `github.com/chromedp/chromedp v0.23.0`, `github.com/chromedp/cdproto v0.159.0`, `github.com/spf13/cobra v1.10.2`, `github.com/shirou/gopsutil/v4 v4.26.10`

**Storage**: Existing local XDG JSON instance registry (`internal/registry`), per-instance ephemeral Chrome profiles (`$XDG_DATA_HOME/supervisor/profiles/<id>/`), per-instance Unix domain capture socket, and per-instance logs (`$XDG_STATE_HOME/supervisor/logs/<id>.log`). **No registry schema changes**; `bet_amount` is loaded by the worker directly from the runtime session file via `session.Parse`.

**Testing**: Go standard `testing` package split into fast default suite (`go test ./...`, zero browser launches — Constitution v1.4.0 gate) and explicit browser integration suite (`go test -tags slow -timeout 45m ./tests/integration/` using repo `bin/chrome-headless-shell` and the single shared loopback HTTP stand-in).

**Target Platform**: Linux and WSL2 CLI environments (headed Chrome and bundled `chrome-headless-shell`).

**Project Type**: CLI (`cmd/supervisor` + `internal/*` packages).

**Performance Goals**: `start` non-blocking after registration; `SetAutoCashout` + `SetBetAmount` share the 90s post-ready configuration budget so total configured entry stays within 2 minutes; rejected/clamped bet amounts fail fast (~2s post-blur verify cap instead of 55s); per-round `VerifyBetPane` adds zero extra CDP round-trips (single 5s eval checking both `auto_cashout` and `bet_amount`).

**Constraints**: Zero new top-level CLI commands or flags; strict runtime-only session cookies never exposed in argv, logs, errors, registry, screenshot filenames, or repo files; zero live casino network calls in automated tests; strict numeric equivalence (`1e-6` tolerance) with locale-aware comma/thousands parsing so even 1-cent UI clamps fail cleanly; zero modification to second bet control pane or blank-start flows.

**Scale/Scope**: Single-host multi-instance CLI supervising isolated `onewin` and `brazino` Aviator browser instances concurrently without cross-instance leakage.

## Constitution Check

*GATE: Evaluated before Phase 0 research and re-checked post-Phase 1 design.*

| Principle / Constraint | Pre-Design Status | Post-Design Status | Evidence |
|---|---|---|---|
| **I. Spec Before Implementation** | PASS | PASS | `specs/031-bet-amount-for-aviator/spec.md` clarified (3/3 operator answers recorded) and validated (16/16 checklist passed); all changes trace to FR-001–FR-012 and SC-001–SC-006. |
| **II. CLI as the Operator Interface** | PASS | PASS | Operators continue using `supervisor start <session-file>`, `status`, `stop`, `screenshot`, `session info`, `game scores`; zero new top-level commands or flags added. |
| **III. Multiple Browser Instances** | PASS | PASS | Each Aviator run executes `SetBetAmount` and `VerifyBetPane` inside its own isolated `chromedp` instance and profile directory. |
| **IV. Supervisor Owns the Run** | PASS | PASS | Worker owns bet amount setup, per-round drift detection, and teardown; UI clamp/rejection, timeout, or mid-run drift kills Chrome, deletes profile dir, and removes the registry row. |
| **V. Named Casinos and Games Only** | PASS | PASS | Scoped strictly to registered game `aviator` on registered lowercase casinos (`onewin`, `brazino`) via catalog `Game == "aviator"`. |
| **Technical Constraints** | PASS | PASS | Go 1.27.1, `github.com/cloudpayout/supervisor`, `chromedp`, sequential directory `031-bet-amount-for-aviator`, runtime-only cookies never logged or committed. |
| **Fast Default Tests (v1.4.0)** | PASS | PASS | `go test ./...` launches zero browsers and verifies session parsing, `betamount` step/numeric helpers, `RunStrategy` bet-amount drift stop, and CLI parse refusals. Browser stand-in tests remain gated by `//go:build slow` / `slowTestsEnabled()`. |
| **Plan Artifact Hygiene** | PASS | PASS | `research.md` (5 design decisions from reference script & codebase), `data-model.md` (amended `PlayPreferences`, `data` block, lifecycle, stand-in), `contracts/` (2 focused interface contracts), and `quickstart.md` (fast/slow/live operator validation) each meet constitution rules. |

## Project Structure

### Documentation (this feature)

```text
specs/031-bet-amount-for-aviator/
├── spec.md                              # Feature specification (clarified & validated)
├── plan.md                              # This file (/speckit-plan output)
├── research.md                          # Phase 0 design decisions
├── data-model.md                        # Phase 1 entity & lifecycle updates
├── quickstart.md                        # Phase 1 fast, slow, and manual live validation guide
├── contracts/
│   ├── aviator-session-file.md          # Amended Aviator session JSON contract (mandatory data.bet_amount)
│   └── bet-amount-script.md             # Embedded bet-amount setup & VerifyBetPane DOM/CDP contract
├── checklists/
│   └── requirements.md                  # Spec quality checklist (16/16 passed)
└── tasks.md                             # Phase 2 output (/speckit-tasks - not created here)
```

### Source Code (repository root)

```text
internal/
├── session/
│   └── file.go                          # Add BetAmount float64 to PlayPreferences; enforce mandatory positive finite data.bet_amount for Game=="aviator"
└── worker/
    ├── autocashout.go                   # Allow shared evalAutoCashout/evalPaneScript helper (configurable isolated world & retryable predicate) + retryable bet-amount hydration steps
    ├── betamount.go                     # New: SetBetAmount(ctx, betAmount), buildBetAmountExpr, betAmountStepRetryable, BindBetAmountDebug (SUPERVISOR_BETAMOUNT_DEBUG=1)
    ├── betamount_test.go                # New: unit tests for retryable vs terminal bet-amount steps, expression injection, numeric format helpers
    ├── run.go                           # Share 90s post-ready config context across SetAutoCashout and SetBetAmount; pass prefs.BetAmount to RunStrategy; bind optional bet-amount debug
    ├── strategy.go                      # Extend RunStrategy/runStrategyWithDeps to carry betAmount; replace VerifyAutoCashout with VerifyBetPane(ctx, multiplier, betAmount) checking both auto_cashout and bet_amount
    ├── strategy_test.go                 # Update runStrategyWithDeps call sites for betAmount; add unit test proving strategy:pane_drift:bet_amount_mismatch stops instance immediately without placing bet
    └── scripts/
        └── setting-bet-amount.js        # New: embedded Spribe first-pane stake configuration script (based on reference setting-bet-amount.js)

tests/
├── unit/
│   └── session_file_test.go             # Update existing Aviator fixtures with bet_amount; add tests for valid int/decimal bet_amount and parse failures (missing, null, 0, negative, string, unknown key) on onewin & brazino
└── integration/
    ├── onewin_helpers_test.go           # Extend standIn & betControlHTML with .spinner.big .input input (default 1.00), minBet/maxBet clamping, rejectBetAmount, betCommaDecimal, breakBetAmount drift polling, and bet-amount event ping
    ├── casino_helpers_test.go           # Update sessionData() to include "bet_amount":5 for onewin & brazino
    ├── aviator_bet_amount_test.go       # New: fast CLI parse-refusal tests (onewin & brazino missing/null/0/negative/string/extra key, secret hygiene) + slow stand-in tests (onewin real/demo, brazino Spanish comma decimal, min/max clamp & reject teardown, post-ready bet-amount drift stop)
    └── <existing Aviator test files>    # Update hardcoded session JSON literals in existing Aviator tests to include mandatory "bet_amount":5
```

**Structure Decision**: Single Go CLI repository using the existing `internal/{session,worker}` and `tests/{unit,integration}` layout. Follows the exact script-embedding and Spribe OOPIF probe pattern established by `024-cashout-for-aviator`, `027-strategies-for-aviator`, and `030-enter-aviator-brazino`.

## Architecture & Implementation Design

### 1. Session Parsing & Validation (`internal/session/file.go`)
- Add `BetAmount float64` to `PlayPreferences`.
- In `sessionData(found casino.Casino, raw json.RawMessage)`:
  - Extend the strict `DisallowUnknownFields()` anonymous struct with `BetAmount *float64` tagged `json:"bet_amount"`.
  - After validating `AutoCashout` and `Strategy`, validate `BetAmount`:
    - `if data.BetAmount == nil` → `fmt.Errorf("bet_amount is required")` (catches both omitted field and explicit `null`).
    - `b := *data.BetAmount`
    - `if math.IsNaN(b) || math.IsInf(b, 0) || b <= 0` → `fmt.Errorf("bet_amount must be a positive number")`.
  - Return `(autoCashout, strategy, betAmount, nil)` and assign `prefs.BetAmount = betAmount`.
- Non-Aviator casinos continue rejecting `data`; blank starts continue bypassing `session.Parse`.

### 2. Embedded Bet Amount Script (`internal/worker/scripts/setting-bet-amount.js`)
- Directly adopts the DOM selector and event dispatch from `C:\Users\oscar\Downloads\setting-bet-amount.js`, hardened for Spribe OOPIF timing, Angular reactive bindings, locale formatting, and clamp detection:
  1. Validate `BET_AMOUNT` is finite and `> 0` (`invalid_bet_amount`).
  2. `observeUntil` `.controls app-bet-control` exists (`no_pane`), then `mainControl = controls[0]`.
  3. `waitForQuery(mainControl, ".spinner.big", DOM_WAIT_MS)` (`no_bet_amount_spinner`), `observeUntil(() => !spinner.classList.contains("disabled"), DOM_WAIT_MS)` (`bet_amount_spinner_disabled`).
  4. `waitForQuery(spinner, ".input input", DOM_WAIT_MS)` (`no_bet_amount_input`), `observeUntil(() => !input.disabled, DOM_WAIT_MS)` (`bet_amount_input_disabled`).
  5. Format `want`: if integer or ≤ 2 decimal places (`Math.abs(wantNum*100 - Math.round(wantNum*100)) < 1e-9`), use `wantNum.toFixed(2)` (e.g., `"5.00"`, `"12.50"`); else `String(wantNum)`.
  6. Compute synthetic key/code from first digit of `want` (default `'5'` / `'Digit5'`), focus `input`, assign `want` via `HTMLInputElement.prototype` value setter (fallback `input.value = want`), and dispatch in order: `keydown`, `keypress`, `input` (`bubbles: true, composed: true`), `change` (`bubbles: true`), `keyup`, `blur` (`bubbles: true`).
  7. Wait `150ms` settle timer for Angular `blur` validation/clamping, then verify via `observeUntil` (bounded to `Math.min(DOM_WAIT_MS, 2000)` ms) that `parseNumericAmount(input.value, wantNum)` is finite and `Math.abs(got - wantNum) <= 1e-6`.
  8. On mismatch, return `{"ok":false,"step":"bet_amount_mismatch"}` (non-retryable); on match, return `{"ok":true,"bet_amount":String(input.value).trim()}`.

### 3. Worker Bet Amount Runner & Shared OOPIF Probe (`internal/worker/betamount.go`, `internal/worker/autocashout.go`, `internal/worker/run.go`)
- Refactor `evalAutoCashout` in `internal/worker/autocashout.go` to delegate to a small internal helper `evalPaneScript(ctx, expr, worldName, logTargets, isRetryable, debugLog)` so `SetAutoCashout`, `SetBetAmount`, and `VerifyBetPane` share the exact single CDP target / `Page.getFrameTree` isolated-world probe order with zero code duplication:
  - `SetAutoCashout`: world `"supervisorAutoCashout"`, `autoCashoutStepRetryable`.
  - `SetBetAmount`: world `"supervisorBetAmount"`, `betAmountStepRetryable` (`no_pane`, `no_bet_amount_spinner`, `bet_amount_spinner_disabled`, `no_bet_amount_input` retryable; `invalid_bet_amount`, `bet_amount_input_disabled`, `bet_amount_mismatch` terminal).
  - `VerifyBetPane`: world `"supervisorAutoCashout"`, `verifyPaneStepRetryable`.
- In `internal/worker/run.go`:
  - Optional debug binding: bind `BindBetAmountDebug` when `SUPERVISOR_BETAMOUNT_DEBUG == "1"` or `SUPERVISOR_AUTOCASHOUT_DEBUG == "1"` (and `defer BindBetAmountDebug(nil)`).
  - Wrap `SetAutoCashout` and `SetBetAmount` in a shared `configCtx, configCancel := context.WithTimeout(taskCtx, autocashoutBudget)` (defer `configCancel()`), calling `SetAutoCashout(configCtx, prefs.AutoCashout)` then `SetBetAmount(configCtx, prefs.BetAmount)`.
  - Any error from `SetBetAmount` logs the error (never containing cookie secrets), stops the capture socket, and returns `err` so `worker.Run`'s deferred cleanup kills Chrome, removes `inst.ProfileDir`, and deletes the registry row.
  - Pass `prefs.BetAmount` into `RunStrategy(taskCtx, prog, prefs.AutoCashout, prefs.BetAmount, scores, taskCancel, sink.Notice, onState)`.

### 4. Per-Round Drift Verification (`internal/worker/strategy.go`)
- Update `strategyRunnerDeps.verify` to `func(context.Context, float64, float64) error`.
- Update `RunStrategy` and `runStrategyWithDeps` to accept `betAmount float64` and call `deps.verify(ctx, multiplier, betAmount)` on every newly completed round before strategy condition evaluation.
- Replace `VerifyAutoCashout(ctx, multiplier)` with `VerifyBetPane(ctx, multiplier, betAmount)` (single 5-second CDP eval on the first `.controls app-bet-control` pane):
  - Keeps all existing checks (`automatic_off`, `switch_still_off`, `value_mismatch` with `0.011` tolerance).
  - Adds `.spinner.big .input input` check using the same locale-aware numeric parser with **`1e-6`** tolerance (`bet_amount_mismatch`).
  - Treats `"value_mismatch"`, `"switch_still_off"`, `"automatic_off"`, and `"bet_amount_mismatch"` as hard drift (`fmt.Errorf("strategy:pane_drift:%s", step)`), triggering `stop()` (`taskCancel()`).

### 5. Shared Stand-In & Automated Test Suite (`tests/`)
- **Shared Stand-In (`tests/integration/onewin_helpers_test.go`)**:
  - Render `<div class="spinner big"><div class="input"><input id="bet-in" value="<default>" /></div></div>` inside `<app-bet-control>` (default `"1.00"`).
  - Add `blur`/`change` handler supporting `minBet`/`maxBet` clamping, `rejectBetAmount` reset/clear, optional `betCommaDecimal` formatting (e.g. `"12,50"`), and `ping('bet-amount', this.value)` telemetry.
  - Extend `/supervisor-pane-state` to return `"break-bet"` when `s.breakBetAmount` is true, mutating `#bet-in` to `"999.00"` so tests prove stake drift independently of auto-cashout drift.
- **Fast default tests (`go test ./...`, zero browsers)**:
  - `tests/unit/session_file_test.go`: update valid fixtures with `bet_amount`; add unit cases for valid int/decimal `bet_amount` and parse refusals (missing, `null`, `0`, `-5`, `"5"`, extra key) on both `onewin` and `brazino`.
  - `internal/worker/betamount_test.go`: unit tests for retryable vs terminal steps, `buildBetAmountExpr`, `jsonNumber` injection, and Go-side contract verification.
  - `internal/worker/strategy_test.go`: update `runStrategyWithDeps` calls for `betAmount`; add unit test verifying `strategy:pane_drift:bet_amount_mismatch` stops the runner immediately before `placeBet` is ever called.
  - `tests/integration/aviator_bet_amount_test.go` (fast CLI parse tests, no browser): verify `supervisor start` refuses missing/`null`/zero/negative/string `data.bet_amount` and extra keys on both `onewin` and `brazino` with zero registry rows and zero secret leakage.
  - Update existing fast integration test session literals (`start_help_test.go`, `start_flags_test.go`, `casino_usage_test.go`, `strategy_refuse_test.go`, `game_scores_refuse_test.go`, `onewin_aviator_autocashout_test.go`, etc.) so valid Aviator test sessions include `"bet_amount":5` while refusal tests test the intended error.
- **Slow browser stand-in tests (`go test -tags slow -timeout 45m ./tests/integration/`)**:
  - Update `casino_helpers_test.go` (`sessionData`) and remaining slow Aviator test session fixtures to include `"bet_amount":5`.
  - In `tests/integration/aviator_bet_amount_test.go` (gated with `if !slowTestsEnabled()` / `requireHeadlessShell`):
    - `onewin` custom integer & decimal `data.bet_amount` (real & demo) configured on first pane (`bet-amount` stand-in event verified) + `screenshot` + `stop`.
    - `brazino` custom `data.bet_amount` with `betCommaDecimal: true` (Spanish `"12,50"` formatting) configured and verified.
    - UI clamping (`minBet: 10` with `bet_amount: 2`, `maxBet: 100` with `bet_amount: 500`) and `rejectBetAmount: true` fail fast, remove instance from `status`, and delete profile directory.
    - Post-ready bet amount drift (`breakBetAmount: true`) on both `onewin` and `brazino` stops the instance on the next completed round without placing bets and deletes profile directory.
    - Secret hygiene assertions on logs, CLI output, and registry.

## Complexity Tracking

No constitution violations — no complexity waivers required.
