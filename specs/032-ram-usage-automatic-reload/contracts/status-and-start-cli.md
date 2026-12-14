# Contract: `start`, `status`, and `logs` Operator Interface Changes

**Feature**: `specs/032-ram-usage-automatic-reload`  
**Applies to**: `supervisor start`, `supervisor status`, `supervisor logs`

## 1. `supervisor start` (Flags & Help Text)

No new CLI flags are added. Existing `--memory-limit` and `--threshold` semantics are extended from warning-only (spec `013`) to automatic full reload (spec `032`):

- `--memory-limit <size>`: Binary MiB/GiB size (`M`/`MiB`, `G`/`GiB`; decimal `MB`/`GB` rejected). When set, enables unattended background RAM monitoring and automatic full reload when aggregated memory reaches `--threshold`% of `--memory-limit`.
- `--threshold <1-100>`: Percentage of `--memory-limit` at which automatic reload triggers (requires `--memory-limit`; omitted with `--memory-limit` defaults to `100`).
- Instances started without `--memory-limit` are never automatically reloaded.

### Required `supervisor start --help` Content

Help text MUST clearly state:
- `--memory-limit` and `--threshold` (1–100, default 100) trigger automatic full reload of the instance under the same instance ID when aggregated memory (in MiB) reaches the threshold.
- Automatic reload always defers while a strategy-backed instance is in `careful` or `betting` until it returns to `waiting` or `null`.
- A minimum 60-second cooldown applies between automatic reloads of the same instance.
- Existing `--memory-limit` unit rules (`M`/`MiB`, `G`/`GiB`; rejects `MB`/`GB`) and `--no-lightweight` documentation remain intact.

## 2. `supervisor status` (NOTE Column & Help Text)

Column layout (`ID`, `STATE`, `ENTRY`, `CPU%`, `MEMORY`, `NOTE`) and `MEMORY` formatting (`{current}` or `{current}/{limit}` in MiB) are unchanged.

### `NOTE` Column Values for `running` Instances with `--memory-limit`

| Condition | Exact `NOTE` Value |
| --------- | ------------------ |
| Metrics unavailable OR `rss < warningBytes` | `""` (empty) |
| `rss >= warningBytes` AND `activity_state` is `careful` or `betting` | `threshold exceeded (reload pending)` |
| `rss >= warningBytes` AND `activity_state` is `waiting` or empty (e.g., during 60s cooldown or immediately before reload teardown) | `threshold exceeded` |

For instances without `--memory-limit` or not in `running` state, `NOTE` is always `""`.

### Required `supervisor status --help` Content

Help text MUST document:
- `NOTE` is empty while aggregated memory is below the configured reload threshold.
- `NOTE` displays `threshold exceeded` when memory is at or above the threshold (for example during the 60-second cooldown window or before reload teardown begins).
- `NOTE` displays `threshold exceeded (reload pending)` when memory is at or above the threshold while automatic reload is deferred because the instance is in `careful` or `betting`.

## 3. `supervisor logs <instance-id>` (Automatic Reload Log Entries)

All entries use existing `logfmt` timestamped structured levels (`NOTICE` / `ERROR`) and secret redaction (zero cookie or credential values):

| Lifecycle Event | Level | Message Pattern |
| --------------- | ----- | --------------- |
| Deferred in `careful` / `betting` (logged once per deferral transition) | `NOTICE` | `auto-reload deferred: memory <X.X MiB> >= threshold <Y.Y MiB> (activity state <careful\|betting>)` |
| Deferral cleared (memory fell below threshold before safe state) | `NOTICE` | `auto-reload deferral cleared: memory <X.X MiB> < threshold <Y.Y MiB>` |
| Reload initiated by monitor | `NOTICE` | `auto-reload triggered: memory <X.X MiB> >= threshold <Y.Y MiB>` |
| Replacement worker starts | `NOTICE` | `instance reloaded` |
| Replacement worker reaches `running` | `NOTICE` | `auto-reload completed` |
| Aborted due to concurrent `stop` | `NOTICE` | `auto-reload aborted: instance stopped concurrently` |
| Pre-teardown failure (old instance kept running) | `ERROR` | `auto-reload failed before teardown: <reason>` |
| Post-teardown launch failure (rolled back, no ghost row) | `ERROR` | `auto-reload failed after teardown: <reason>` |
