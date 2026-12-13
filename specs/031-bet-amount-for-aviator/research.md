# Phase 0 Research: Aviator Bet Amount (session data)

**Feature**: `031-bet-amount-for-aviator` | **Date**: 2026-12-13 | **Spec**: [spec.md](./spec.md)

## Reference Input Analyzed

Operator-supplied browser script `C:\Users\oscar\Downloads\setting-bet-amount.js` (read from `/mnt/c/Users/oscar/Downloads/setting-bet-amount.js`):

- Targets the first bet control pane via `document.querySelectorAll(".controls app-bet-control")[0]` (identical root selector to `internal/worker/scripts/setting-autocashout.js` and `internal/worker/scripts/place-bet.js`).
- Targets the stake input via `mainControl.querySelector('.spinner.big .input input')`.
- Focuses the input, assigns the formatted value (e.g. `'5.00'`), and dispatches `keydown` → `keypress` → `input` (`bubbles: true, composed: true`) → `change` (`bubbles: true`) → `keyup` → `blur` (`bubbles: true`) so Spribe's Angular bet-control component commits and validates the stake.

## Decision 1: Separate `setting-bet-amount.js` + `SetBetAmount` vs Folding into `setting-autocashout.js`

- **Decision**: Add a dedicated embedded script `internal/worker/scripts/setting-bet-amount.js` driven by `SetBetAmount(ctx, betAmount)` in `internal/worker/betamount.go`, executed immediately after `SetAutoCashout` inside a shared 90-second post-ready configuration budget (`autocashoutBudget`), reusing the shared Spribe OOPIF probe (`evalAutoCashout` / `spribe_probe.go`).
- **Rationale**:
  - Matches the repository's one-script-per-concern convention (`setting-autocashout.js`, `place-bet.js`, `read-balance.js`) and directly reflects the operator's `setting-bet-amount.js` reference.
  - Produces unambiguous failure steps and logs (`betamount:bet_amount_mismatch`, `betamount_timeout`) distinct from auto-cashout failures (`autocashout:value_mismatch`).
  - Reuses the exact proven `pickFirstAviatorNextCDPTarget` → `Page.getFrameTree` isolated-world (`supervisorAutoCashout` / `supervisorBetAmount`) probe order documented in `.agents/skills/aviator-oopif/SKILL.md`, with zero duplicated CDP target discovery code.
  - Sharing a single `context.WithTimeout(taskCtx, autocashoutBudget)` across `SetAutoCashout` + `SetBetAmount` guarantees both steps together stay within the existing 90s configuration budget (and well inside the 2-minute total configured-entry budget from FR-006 / SC-005).
- **Alternatives considered**:
  - *Extend `setting-autocashout.js` to accept both `AUTO_CASHOUT_MULTIPLIER` and `BET_AMOUNT`*: Fewer files, but conflates auto-cashout and stake failure diagnostics, complicates unit testing of each control independently, and risks retrying already-completed auto-cashout clicks if only the stake input is slow to enable.

## Decision 2: Input Assignment, Synthetic Keyboard/Blur Events, and Fast Clamp/Rejection Detection

- **Decision**: In `setting-bet-amount.js`:
  1. Wait for `.controls app-bet-control` (`no_pane`), `.spinner.big` (`no_bet_amount_spinner`, not `.disabled`), and `.spinner.big .input input` (`no_bet_amount_input`, not `input.disabled`) using `MutationObserver` up to `BET_AMOUNT_DOM_WAIT_MS`.
  2. Format `want`: use `wantNum.toFixed(2)` when `wantNum` is an integer or has at most 2 decimal places (matching `'5.00'` in the reference script), otherwise `String(wantNum)` so >2-decimal stakes (e.g. `0.005`) are not rounded away.
  3. Focus the input, assign `want` via `HTMLInputElement.prototype` value setter (fallback `input.value = want`) so Angular reactive forms reliably detect the mutation even from an isolated world, and dispatch `keydown`, `keypress`, `input`, `change`, `keyup`, `blur` (using a digit derived from `want` for the `KeyboardEvent` `key`/`code`, matching the reference script).
  4. Wait a short settle window (`150ms`) so any synchronous or async Angular `blur` validation/clamping completes, then verify numeric equivalence within a bounded verify window (`Math.min(DOM_WAIT_MS, 2000)` ms). If the resulting input value does not match `wantNum` within tolerance, return terminal non-retryable `{ ok: false, step: "bet_amount_mismatch", got }`.
- **Rationale**:
  - Waiting `150ms` after `blur` avoids false positives if Spribe clamps an out-of-range stake on the next Angular tick.
  - Capping the post-blur verification wait at `2000ms` (instead of the full `55000ms` DOM hydration wait) lets UI-rejected or clamped stakes fail fast and tear down the instance in ~2 seconds instead of stalling for nearly a minute.
  - Treating `no_pane`, `no_bet_amount_spinner`, `bet_amount_spinner_disabled`, and `no_bet_amount_input` as retryable (while DOM hydrates) and `invalid_bet_amount`, `bet_amount_input_disabled`, and `bet_amount_mismatch` as non-retryable matches `autocashout.go`'s state machine.
- **Alternatives considered**:
  - *Assign `input.value` without `KeyboardEvent`s*: Works on simple HTML inputs, but risks missing Spribe Angular key/validation handlers that the user's reference script explicitly triggers.
  - *Wait full `DOM_WAIT_MS` (55s) on value mismatch*: Causes unnecessarily slow failure teardown when a stake is clamped to min/max.

## Decision 3: Locale-Aware Numeric Parsing and Currency Equivalence Tolerance (`1e-6`)

- **Decision**:
  - Parse displayed numeric values with a shared locale-aware helper `parseNumericAmount(raw, wantNum)` that strips all ASCII/Unicode whitespace (including NBSP thousands separators like `"1 000,00"`), handles mixed `,` and `.` (the last separator is decimal, the other is thousands, e.g. `"1,234.50"` and `"1.234,50"`), and handles single-comma strings (`"5,00"`, `"12,50"`, or thousands `"1,000"` when `wantNum >= 1000`).
  - Compare bet amounts using tolerance **`1e-6`** (`Math.abs(got - want) <= 1e-6`), while keeping the existing **`0.011`** tolerance for `auto_cashout` multipliers unchanged.
- **Rationale**:
  - `0.011` is unsafe for real-money stakes: a `0.01` clamp (e.g., `0.09` clamped to minimum `0.10`, or `10.00` drifting to `10.01`) must be caught as a mismatch.
  - `1e-6` absorbs IEEE-754 floating-point noise while detecting any real monetary difference down to micro-units, and cleanly handles integer (`5` vs `"5.00"`), decimal (`12.5` vs `"12.50"`), Spanish comma (`12.5` vs `"12,50"`), and thousands-formatted (`1250` vs `"1,250.00"` / `"1.250,00"`) UI values.
- **Alternatives considered**:
  - *Reuse `0.011` tolerance from `auto_cashout`*: Rejected because it silently accepts 1-cent stake clamps/drift.
  - *Raw string comparison*: Rejected by spec Edge Cases because the game UI reformats `"5"` → `"5.00"` or `"5,00"`.

## Decision 4: Unified Per-Round Pane Drift Verification (`VerifyBetPane`)

- **Decision**: Extend per-round pane verification in `internal/worker/strategy.go` (`VerifyBetPane(ctx, multiplier, betAmount)`, replacing `VerifyAutoCashout(ctx, multiplier)`) to check **both** auto-cashout state (`automatic_off`, `switch_still_off`, `value_mismatch`) **and** bet amount (`.spinner.big .input input` → `bet_amount_mismatch`) inside a single 5-second CDP evaluation on each newly completed round.
- **Rationale**:
  - Adds **zero extra CDP round-trips** per completed round.
  - Evaluates the exact same `.controls app-bet-control` pane atomically before strategy conditions fire.
  - Adding `"bet_amount_mismatch"` to the hard-drift switch in `VerifyBetPane` triggers the existing `strategy:pane_drift:bet_amount_mismatch` stop path (`taskCancel()` → Chrome kill → profile removal → registry removal), fulfilling FR-007 and SC-004 cleanly.
  - Transient probe misses (`no_pane`, `no_input`, `no_bet_amount_input`) continue to return `nil` so brief DOM/CDP hiccups do not spuriously terminate healthy runs.
- **Alternatives considered**:
  - *Two sequential CDP calls per round (`VerifyAutoCashout` then `VerifyBetAmount`)*: Doubles CDP latency on every completed round and splits pane inspection across two separate frames/ticks.

## Decision 5: Mandatory `data.bet_amount` Validation & Registry/CLI Impact

- **Decision**:
  - Extend `session.PlayPreferences` with `BetAmount float64`.
  - In `internal/session/file.go` (`sessionData`), add `BetAmount *float64` (`json:"bet_amount"`) alongside `AutoCashout` and `Strategy` for all casinos with `found.Game == "aviator"` (`onewin` and `brazino`). Require `BetAmount != nil`, finite, and `*BetAmount > 0`. Reject omitted key, `null`, `0`, negative, non-numeric, and unknown keys under `data`.
  - Keep `internal/registry` schema, `session info` 6-line output, `start` CLI flags, and worker argv completely unchanged (`worker.Run` already parses `sessionFile` via `openTarget` to obtain `prefs`).
- **Rationale**:
  - Strictly enforces FR-001, FR-002, FR-003, FR-010, and FR-011 with zero unnecessary state duplication or CLI surface expansion.
  - Automatically applies to both `onewin` and `brazino` because `sessionData` already dispatches on `found.Game == "aviator"`.
- **Alternatives considered**:
  - *Store `BetAmount` on `registry.Instance` or pass via worker CLI flag*: Unnecessary because `worker.Run` already loads `PlayPreferences` from `sessionFile` and `session info` does not display `bet_amount`.
