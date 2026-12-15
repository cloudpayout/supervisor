# Contract: Strategy Execution with `disable_betting` (`033-disable-betting`)

**Scope**: Worker strategy execution loop (`RunStrategy` / `RunStrategyForGame` / `runStrategyWithDeps`), instance log notices, activity state updates, and reload safety-guard interaction.

## 1. Execution Matrix

| Strategy Event | `disable_betting: false` (Enabled) | `disable_betting: true` (Disabled) |
|---|---|---|
| Per-round pane drift check (`VerifyBetPane` / `VerifyLuckyJetBetPane`) | Runs on every newly completed round; hard mismatch stops instance | Identical — runs on every newly completed round; hard mismatch stops instance |
| `wait` / `when` not yet satisfied | Emits `waiting` or `careful` state transition | Identical — emits `waiting` or `careful` state transition |
| `skip` directive fires | Advances block; emits `waiting` or `careful`; no bet click; no bet notice | Identical — advances block; emits `waiting` or `careful`; no bet click; no bet notice |
| `bet` directive fires (first time for current round length) | Calls `placeBet(ctx)` (stops instance on error); marks round bet; sets `state: betting`; emits `strategy bet placed` | **Does NOT call `placeBet(ctx)`** (never stops for bet-button errors); marks round bet; sets `state: betting`; emits **`strategy bet ignored`** |
| Same round length already had a bet fired | No-op (single-round dedup guard) | Identical — no-op (single-round dedup guard) |
| Next completed round after final non-looping block | Transitions `betting` → `waiting` | Identical — transitions `betting` → `waiting` |
| Looping strategy (`loop`) | Wraps to block 0 and continues evaluating subsequent rounds | Identical — wraps to block 0 and continues evaluating subsequent rounds |

## 2. Instance Log Notice Contract (`supervisor logs <id>`)

- When `disable_betting` is `true` and a `bet` directive fires:
  - State transition notice (when state changed): `strategy state <prev> -> betting`
  - Ignored bet notice: `strategy bet ignored`
  - MUST NOT emit `strategy bet placed`
  - MUST NOT include session cookie values or secrets
- When `disable_betting` is `false` and a `bet` directive succeeds:
  - State transition notice (when state changed): `strategy state <prev> -> betting`
  - Placed bet notice: `strategy bet placed` (unchanged)

## 3. Operator Command Parity

- `supervisor session info <id>`: Prints the existing 6 plain-text lines (`casino`, `game`, `strategy`, `date`, `state`, `balance`); `state` reflects `waiting`, `careful`, and `betting` identically for both `disable_betting: true` and `disable_betting: false`.
- `supervisor reload <id>`: Continues refusing reload when `state` is `careful` or `betting` unless `--force` is supplied, regardless of `disable_betting`.
- Automatic RAM reload: Continues deferring while `state` is `careful` or `betting` until returning to `waiting` or `null`, regardless of `disable_betting`.
