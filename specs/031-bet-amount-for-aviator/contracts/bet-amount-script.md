# Contract: Bet Amount Configuration & Drift Verification Scripts

**Feature**: `031-bet-amount-for-aviator` | **Reference**: `C:\Users\oscar\Downloads\setting-bet-amount.js`

## 1. Post-Ready Configuration Script (`internal/worker/scripts/setting-bet-amount.js`)

Runs inside the Spribe Aviator game document via the shared OOPIF probe (`spribe_probe.go`: `pickFirstAviatorNextCDPTarget` → `Page.getFrameTree` `pickPreferredGameFrame` isolated world `supervisorBetAmount`).

### Inputs (Injected Constants)

- `BET_AMOUNT_DOM_WAIT_MS`: integer milliseconds (bounded by remaining post-ready config deadline, capped at `55000`).
- `BET_AMOUNT`: positive finite JSON number from `data.bet_amount`.

### DOM Contract (First Bet Control Pane Only)

- Pane root: `document.querySelectorAll(".controls app-bet-control")[0]`
- Spinner container: `mainControl.querySelector(".spinner.big")`
- Stake input: `mainControl.querySelector(".spinner.big .input input")`

### Interaction Sequence

1. Validate `BET_AMOUNT` is finite and `> 0`; otherwise return `{ ok: false, step: "invalid_bet_amount" }`.
2. Wait (via `MutationObserver`, up to `BET_AMOUNT_DOM_WAIT_MS`) for pane (`no_pane`), `.spinner.big` (`no_bet_amount_spinner`), spinner not `.disabled` (`bet_amount_spinner_disabled`), input (`no_bet_amount_input`), and `!input.disabled` (`bet_amount_input_disabled`).
3. Format target string `want`: `wantNum.toFixed(2)` when `wantNum` has ≤ 2 decimal places (e.g. `5` → `"5.00"`, `12.5` → `"12.50"`), else `String(wantNum)`.
4. Focus input, set value via `HTMLInputElement.prototype` value setter (fallback `input.value = want`), and dispatch:
   - `KeyboardEvent("keydown", { key, code, bubbles: true, cancelable: true })`
   - `KeyboardEvent("keypress", { key, code, bubbles: true, cancelable: true })`
   - `Event("input", { bubbles: true, composed: true })`
   - `Event("change", { bubbles: true })`
   - `KeyboardEvent("keyup", { key, code, bubbles: true, cancelable: true })`
   - `Event("blur", { bubbles: true })`
5. Pause `150ms` for Angular `blur` validation/clamping to settle, then verify numeric equivalence within `Math.min(BET_AMOUNT_DOM_WAIT_MS, 2000)` ms using locale-aware parsing (`parseNumericAmount`) and tolerance **`1e-6`**.

### JSON Return Contract

- Success: `{"ok":true,"bet_amount":"<trimmed input.value>"}`
- Failure: `{"ok":false,"step":"<step>"}`

| Step | Retryable by `SetBetAmount`? | Meaning |
|---|---|---|
| `no_pane` | Yes | `.controls app-bet-control` not yet mounted |
| `no_bet_amount_spinner` | Yes | `.spinner.big` not yet mounted |
| `bet_amount_spinner_disabled` | Yes | `.spinner.big` still has class `disabled` |
| `no_bet_amount_input` | Yes | `.spinner.big .input input` not yet mounted |
| `invalid_bet_amount` | No | Invalid injected numeric value |
| `bet_amount_input_disabled` | No | Input remained `disabled` through `DOM_WAIT_MS` |
| `bet_amount_mismatch` | No | UI rejected, cleared, or clamped value away from `BET_AMOUNT` (`|got - want| > 1e-6`) |

## 2. Per-Round Drift Verification (`VerifyBetPane` in `internal/worker/strategy.go`)

Executed once per newly completed round (5-second deadline) before strategy condition evaluation. Evaluates a single synchronous IIFE in the game frame checking **all** first-pane invariants:

1. `.controls app-bet-control` present (`no_pane` → transient, ignore)
2. `.second-row` present and not `.d-none` (`automatic_off` → **hard drift stop**)
3. `.cash-out-switcher app-ui-switcher div` present and not `.off` (`switch_still_off` → **hard drift stop**)
4. `.cashout-spinner app-spinner .input input` numeric value within `0.011` of `data.auto_cashout` (`value_mismatch` → **hard drift stop**)
5. `.spinner.big .input input` numeric value (locale-aware parsed) within **`1e-6`** of `data.bet_amount` (`bet_amount_mismatch` → **hard drift stop**; `no_bet_amount_input` → transient, ignore)

Any hard drift returns `strategy:pane_drift:<step>`, causing `RunStrategy` to invoke `stop()` (`taskCancel()`), terminate Chrome, delete the instance profile directory, and remove the registry row without placing further bets.
