# Data Model: Disable Real-Money Betting

**Feature**: `033-disable-betting` | **Date**: 2026-12-14 | **Spec**: [spec.md](./spec.md)

## Entity Changes Overview

This feature amends the runtime session file contract, in-memory `PlayPreferences` (and therefore reload `Snapshot.Prefs`), and the strategy runner's `bet` directive execution path. **No instance registry (`registry.Document` / `registry.Instance`) fields are added or modified**; `disable_betting` stays strictly in runtime worker memory and in-memory reload snapshots.

---

## 1. Session File (Amended)

Runtime JSON file supplied to `supervisor start <path>` for any registered casino (`onewin`, `brazino`).

| Top-Level Field | Type | Required | Validation Rules | Notes |
|---|---|---|---|---|
| `casino` | string | Yes | Registered lowercase ASCII casino identifier (`onewin`, `brazino`) | Unchanged |
| `game` | string | Yes | Registered lowercase ASCII game identifier for `casino` (`aviator`, `luckyjet`) | Unchanged (`032`) |
| `disable_betting` | boolean | **Yes (New)** | Must be present, non-`null`, and a JSON boolean (`true` or `false`). Omitted or `null` → `"disable_betting is required"`. Any non-boolean (`"true"`, `"false"`, `0`, `1`, `[]`, `{}`) → `"disable_betting must be a boolean"`. | `true` ignores strategy `bet` directives; `false` executes strategy `bet` directives normally. Applies to all casinos/games regardless of `demo`. |
| `cookies` | array of Cookie | Yes | Non-empty array of valid cookie objects | Unchanged; values never logged or persisted |
| `currency` | string | Optional (`onewin` only) | 3 uppercase ASCII letters (`^[A-Z]{3}$`) | Unchanged |
| `demo` | boolean | Optional (`onewin` only) | JSON boolean (`false` default) | Unchanged; when `demo: true` and `disable_betting: true`, `bet` directives are still ignored uniformly |
| `locale` | string | Optional (`onewin` only) | Single non-empty path segment | Unchanged |
| `data` | object | Yes (`aviator`, `luckyjet`) | Strict object with mandatory `auto_cashout`, `strategy`, `bet_amount`; unknown keys rejected | Unchanged (`024`, `027`, `031`, `032`) |

Blank starts (`supervisor start` with no session path) bypass `session.Parse` and do not require `disable_betting`.

---

## 2. `session.PlayPreferences` (Amended)

In-memory struct parsed from the session file and carried inside `session.Snapshot.Prefs` for `supervisor reload`.

| Field | Go Type | Semantics |
|---|---|---|
| `Game` | `string` | Registered game identifier (`aviator` or `luckyjet`) |
| `DisableBetting` | `bool` **(New)** | `true` → ignore strategy `bet` directives; `false` → place bets normally |
| `Currency` | `string` | Optional `onewin` currency modal code |
| `Demo` | `bool` | Optional `onewin` demo mode flag |
| `Locale` | `string` | Optional `onewin` URL locale prefix |
| `AutoCashout` | `float64` | Mandatory `data.auto_cashout` multiplier |
| `Strategy` | `string` | Mandatory bundled `data.strategy` name |
| `BetAmount` | `float64` | Mandatory `data.bet_amount` stake |

### Reload `session.Snapshot` Compatibility
- `session.Snapshot` embeds `Prefs PlayPreferences` with JSON tag `json:"prefs,omitempty"`.
- Adding exported `DisableBetting bool` to `PlayPreferences` automatically serializes and deserializes it in `session.EncodeSnapshot` / `session.DecodeSnapshot` over the in-memory reload Unix socket and stdin pipe.
- No extra validation rule is needed on `Snapshot.Validate()` because `bool` has no invalid runtime values, and `Snapshot` is transferred strictly in-memory (never persisted to disk).
- Reloaded instances therefore preserve `DisableBetting` even if the original session file on disk is moved, edited, or deleted after `start`.

---

## 3. Strategy Execution State Transitions (Amended for `disable_betting: true`)

On each newly completed post-load round (`len(scores) > lastLen`):

1. **Pane Drift Re-verification (Unchanged)**:
   - `verify(ctx, multiplier, betAmount)` runs first regardless of `DisableBetting`.
   - On hard drift (`value_mismatch`, `switch_still_off`, `automatic_off`, `bet_amount_mismatch`) → log drift and call `stop()` immediately.
2. **Completed Non-Looping Strategy Check (Unchanged)**:
   - If `cur.Block >= len(prog.Blocks)` → transition state to `waiting` (`strategy state betting -> waiting` on the round after the final block).
3. **Rule Evaluation (`prog.FireAction(&cur, values)`) (Unchanged)**:
   - If `!fired` → emit `prog.ActivityState(cur, values)` (`waiting` or `careful`).
   - If `action == "skip"` → emit `prog.ActivityState(cur, values)` (`waiting` or `careful`); emit neither `strategy bet placed` nor `strategy bet ignored`.
   - If `lastLen <= lastBetRoundLen` (single-round dedup guard) → emit `prog.ActivityState(cur, values)` and continue.
4. **`bet` Directive Dispatch (Amended)**:
   - **When `DisableBetting == true`**:
     - Do **not** invoke `placeBet(ctx)` (zero wager clicks; unavailable/disabled bet button never causes a stop).
     - Record `lastBetRoundLen = lastLen`.
     - Transition activity state to `betting` (`emitState(strategy.StateBetting)` → updates `registry.Instance.ActivityState = "betting"` and logs `strategy state <prev> -> betting`).
     - Emit notice `"strategy bet ignored"` (non-secret; never emits `"strategy bet placed"`).
   - **When `DisableBetting == false`**:
     - Invoke `placeBet(ctx)`; on error, log and call `stop()`.
     - Record `lastBetRoundLen = lastLen`.
     - Transition activity state to `betting` (`emitState(strategy.StateBetting)`).
     - Emit notice `"strategy bet placed"`.

### Downstream Interaction with `session info` and `reload`
- `supervisor session info <id>`: Unchanged 6 plain-text lines (`casino`, `game`, `strategy`, `date`, `state`, `balance`). Shows `state: waiting`, `state: careful`, or `state: betting` faithfully when `disable_betting` is `true` or `false`.
- `supervisor reload <id>` and automatic RAM reload (`032-ram-usage-automatic-reload`): Unchanged; `careful` and `betting` continue to refuse manual reload without `--force` and defer automatic reload until returning to `waiting`/`null`.
