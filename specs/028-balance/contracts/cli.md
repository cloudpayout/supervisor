# CLI Contract: supervisor session info (028 amendment)

**Version**: v28 (028-balance) — amends [019 cli.md](../../019-session-data/contracts/cli.md) and complements [027-strategies-for-aviator](../../027-strategies-for-aviator/spec.md). Prior commands (`start`, `status`, `stop`, `game scores`, `screenshot`, `html`, `watch`, `logs`) are unchanged.

**Binary**: `supervisor`  
**Module**: `github.com/cloudpayout/supervisor`

## `supervisor session info`

| Property | Value |
| --- | --- |
| Invocation | `supervisor session info <instance-id>` |
| Args | Exactly one `<instance-id>`. Zero or >1 → usage error (exit `2`). Blank after trim → usage error `instance ID required` (exit `2`). |
| Flags | None |
| stdin | Ignored |
| Lookup | `store.Update` + `registry.Apply`, then `Find`. No row → stderr `instance not found: <id>`, exit `1`, stdout empty. |
| States | Any tracked state after reconciliation succeeds (exit `0`). |
| Live balance gate | Socket queried **only** when `state == running`, `casino == onewin`, catalog `game == aviator`, and `entry == ready`. All other states skip socket dial and emit `balance: null`. |
| Timeout | Bounded to `12s` CLI budget (≤ `15s` spec ceiling). Timeout or read failure falls back to `balance: null` with exit `0`. |

### Success stdout

Exactly **five** lines, in fixed order, then one trailing newline:

```text
casino: onewin
game: aviator
strategy: threelow
date: 2026-12-12 18:30
balance: 150.25 USD
```

| Line | Label | Value |
| --- | --- | --- |
| 1 | `casino` | Registry `casino` or literal `null` |
| 2 | `game` | Registered game for that casino (catalog) or literal `null` |
| 3 | `strategy` | Bundled strategy name for strategy-backed runs or literal `null` |
| 4 | `date` | `created_at` in UTC formatted as `YYYY-MM-DD HH:MM` |
| 5 | `balance` | Normalized UI balance + currency (e.g. `150.25 USD`, `0.00 USD`) for an eligible running ready `onewin` Aviator instance when readable; literal `null` otherwise |

Rules:
- Stdout MUST NOT be JSON (must not start with `{` or `[`).
- Stderr MUST be empty on exit `0`.
- Zero balance (e.g. `0.00 USD`) MUST be emitted verbatim, never as `null`.
- No cookies, credentials, session file paths, or profile directories may appear on stdout or stderr.

### Failure stdout/stderr

Unchanged from 019:

| Condition | stdout | stderr | Exit |
| --- | --- | --- | --- |
| Usage (0 args, >1 args, whitespace ID) | (empty) | Usage / `instance ID required` | `2` |
| Not found (after reconciliation) | (empty) | `instance not found: <id>` | `1` |
| Registry I/O error | (empty) | `supervisor: …` | `1` |

Live balance unavailability (socket absent, worker `ERR`, timeout, empty text, ineligible state) is **not** a CLI failure: the command exits `0` with `balance: null` and empty stderr.

### Help

`supervisor session info --help` MUST:
- Document the required `<instance-id>` argument.
- Document all five output lines (`casino`, `game`, `strategy`, `date`, `balance`).
- State that `balance` displays the current account balance for a running, Aviator-ready `onewin` instance, or `null` when unavailable.
- Include a five-line plain-text example (not JSON).

### Exit codes

| Code | When |
| --- | --- |
| `0` | Tracked row found; five lines printed (with live balance or `balance: null`) |
| `1` | Instance not found or registry I/O failure |
| `2` | Usage error (arguments) |
