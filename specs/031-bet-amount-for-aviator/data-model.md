# Phase 1 Data Model: Aviator Bet Amount (session data)

**Feature**: `031-bet-amount-for-aviator` | **Date**: 2026-12-13 | **Spec**: [spec.md](./spec.md)

## Entity Changes

### 1. Session `data` Block (Amended — `internal/session/file.go`)

Applies to every session file whose registered casino has `Game == "aviator"` (`onewin` and `brazino`). Non-Aviator casinos continue to reject `data`.

| Field | JSON Key | Type | Required | Validation Rules |
|---|---|---|---|---|
| Auto cashout multiplier | `auto_cashout` | JSON number (`float64`) | Yes | Finite, `>= 0` (unchanged from 024) |
| Bundled strategy | `strategy` | JSON string | Yes | Non-empty lowercase `a-z` identifier resolving to a bundled strategy via `strategy.Load` (unchanged from 027) |
| **Bet amount (new)** | **`bet_amount`** | **JSON number (`float64`)** | **Yes** | **Must be present and non-null; finite and strictly positive (`> 0`). Zero, negative, non-numeric, or non-finite values fail parse before instance creation.** |
| Any other key | *(disallowed)* | — | No | Fails parse (`DisallowUnknownFields`) |

### 2. `session.PlayPreferences` (Amended — `internal/session/file.go`)

In-memory runtime preferences parsed from the session file by both `supervisor start` (validation gate) and `worker.Run` (`openTarget`):

| Field | Type | Notes |
|---|---|---|
| `Currency` | `string` | Optional (`onewin` only; rejected for `brazino`) |
| `Demo` | `bool` | Optional (`onewin` only; rejected for `brazino`) |
| `Locale` | `string` | Optional (`onewin` only; rejected for `brazino`) |
| `AutoCashout` | `float64` | Mandatory for Aviator casinos (`>= 0`) |
| `Strategy` | `string` | Mandatory for Aviator casinos (bundled strategy name) |
| **`BetAmount`** | **`float64`** | **New. Mandatory for Aviator casinos (`> 0`). Never persisted to registry or printed on CLI success.** |

### 3. `registry.Instance` (Unchanged — `internal/registry/types.go`)

No new fields or schema migrations. `bet_amount` is loaded directly by the worker from the runtime session file (same lifecycle as `auto_cashout`) and is not surfaced in `supervisor status` or `supervisor session info`.

### 4. Configured Entry & Strategy Lifecycle State Machine (Amended — `internal/worker/run.go`, `internal/worker/strategy.go`)

```text
start (session.Parse validates data.auto_cashout, data.strategy, data.bet_amount)
  │
  ▼ (parse failure → non-zero exit, zero instances created)
entry = "entering"
  │
  ├── EnterAviatorForCasino (≤ 60s)
  ├── InstallDemoModeDismiss (when prefs.Demo)
  ├── Shared post-ready config budget (≤ 90s; total configured entry ≤ 120s):
  │     ├── SetAutoCashout(configCtx, prefs.AutoCashout)
  │     └── SetBetAmount(configCtx, prefs.BetAmount)   <-- NEW
  │           └── failure / clamp / mismatch / timeout → kill browser, delete profile, remove row
  ├── strategy.Load(prefs.Strategy)
  ├── scores.BeginSessionRecording() + baseline Refresh()
  │
  ▼
entry = "ready", strategy = <name>, activity_state = initialState
  │
  └── RunStrategy loop (on every new completed round):
        ├── VerifyBetPane(ctx, prefs.AutoCashout, prefs.BetAmount)  <-- AMENDED
        │     ├── automatic_off / switch_still_off / value_mismatch / bet_amount_mismatch
        │     │     → strategy:pane_drift:<step> → stop() → kill browser, delete profile, remove row
        │     └── ok → evaluate strategy conditions → PlaceBet when fired
        └── repeat until stop / context cancellation
```

### 5. Shared Local Aviator Stand-In State (Amended — `tests/integration/onewin_helpers_test.go`)

New test-only fields on `standIn` to model the first pane's stake control:

| Field | Type | Default | Purpose |
|---|---|---|---|
| `betDefault` | `string` | `"1.00"` | Initial displayed value of `.spinner.big .input input` |
| `minBet` | `float64` | `0` (unbounded) | If `> 0`, clamps lower inputs on `blur` to `minBet` |
| `maxBet` | `float64` | `0` (unbounded) | If `> 0`, clamps higher inputs on `blur` to `maxBet` |
| `rejectBetAmount` | `bool` | `false` | Clears/resets stake input on `input`/`blur` to simulate UI rejection |
| `betCommaDecimal` | `bool` | `false` | Formats stake with Spanish comma decimal (e.g. `"12,50"`) on `blur` |
| `breakBetAmount` | `bool` | `false` | Mid-run drift toggle polled via `/supervisor-pane-state` (`"break-bet"`), mutating `#bet-in` to simulate post-ready stake drift |
