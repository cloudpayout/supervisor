# Contract: Operator CLI Surface for Brazino Aviator (`030-enter-aviator-brazino`)

**Amends**: `020-open-brazino-page`, `023/025/028-timing-in-scores`, `028-balance`, `029-list-casinos-command`, `029-states`

No new top-level commands or flags are added. Existing CLI commands reflect `brazino`'s registered `aviator` game identically to `onewin`.

## 1. `supervisor casinos`

Authoritative catalog tree output (exit `0`, empty stderr):

```text
brazino
 - aviator
onewin
 - aviator
```

## 2. `supervisor start <brazino-session-file> [--headless]`

- Parses and validates the Brazino session file (see [brazino-session-file.md](./brazino-session-file.md)).
- Spawns an isolated browser worker, applies all cookies, and opens `https://www.brazino777.mx/game/aviator` (or loopback stand-in when overridden in tests).
- Returns immediately with the opaque instance ID on stdout while entry runs in the background (`entry=entering` → direct Spribe **Aviator ready** → first-pane auto-cashout setup → baseline score seed → `entry=ready` → live scores + strategy evaluation).
- Entry failure or timeout removes the instance from `status` and deletes its browser profile directory.

## 3. `supervisor session info <instance-id>`

Always prints exactly six plain-text `label: value` lines on stdout (exit `0`, empty stderr) for any tracked instance:

### Ready `brazino` Aviator instance
```text
casino: brazino
game: aviator
strategy: fivelow
date: 2026-12-13 00:05
state: waiting
balance: 150.25 MXN
```

### Pre-ready (`starting` or `running` with `entry=entering`) `brazino` instance
```text
casino: brazino
game: aviator
strategy: null
date: 2026-12-13 00:05
state: null
balance: null
```

- Live `balance` is queried over the worker capture socket (`BALANCE\n`) when `State == running`, catalog `Game == "aviator"`, and `Entry == "ready"` (both `onewin` and `brazino`).
- Zero balances (e.g. `0.00 MXN`) are printed verbatim, never coerced to `null`.
- Unreachable socket, worker error, empty reading, timeout, or non-ready/stopped state falls back to `balance: null` with exit `0` and empty stderr.
- `--help` documents live balance eligibility for running, Aviator-ready instances without restricting wording to `onewin` only.

## 4. `supervisor game scores <instance-id>`

- Eligible when `State == running`, catalog `Game == "aviator"` (both `onewin` and `brazino`), and `Entry == "ready"`.
- Outputs cumulative live post-load round multipliers (excluding initial pre-load iframe history), one per line, oldest to newest, within 15 seconds. Empty stdout + exit `0` when zero live rounds have completed since load.
- Refuses while `Entry != "ready"` (`game scores failed: <id>: aviator not ready`), when not running, or when unknown/blank ID — zero bytes on stdout, diagnostic on stderr.
- `--help` documents Aviator readiness for supported Aviator casinos without limiting readiness notes to `onewin` only.

## 5. `supervisor screenshot <instance-id>`, `supervisor status`, `supervisor stop <instance-id>`, `supervisor logs <instance-id>`

- Unchanged CLI syntax and behavior.
- `screenshot` captures the active Aviator page within 15 seconds while leaving the instance and strategy uninterrupted.
- `logs` records `entry entering`, `entry ready`, `strategy state <prev> -> <next>`, and `strategy bet placed` NOTICE lines without exposing cookie secrets.
- `stop` (or safety stop on pane drift / missed bet window) ends the browser, removes the instance from `status`, and removes the isolated profile directory.
