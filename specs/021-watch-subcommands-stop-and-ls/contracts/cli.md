# CLI Contract: supervisor watch (021 amendment)

**Version**: v21 (021-watch-subcommands-stop-and-ls) — amends [018 watch](../018-instance-watch/contracts/cli.md)  
**Binary**: `supervisor`  
**Module**: `github.com/cloudpayout/supervisor`

## Delta summary

| Item | Prior (018) | v21 (021) |
|------|-------------|-----------|
| `supervisor watch <instance-id>` | Live view + `--fps` | **Unchanged** when first arg is not a subcommand name |
| `supervisor watch ls` | N/A | **New** — list active watch URLs |
| `supervisor watch stop <instance-id>` | N/A | **New** — end watch HTTP only |
| `supervisor watch stop all` | N/A | **New** — bulk watch teardown |
| Reserved token | — | `all` on `watch stop` only (case-sensitive) |

## `supervisor watch` (live view — unchanged from 018)

All rules in [018 contracts/cli.md](../018-instance-watch/contracts/cli.md) apply when the invocation is `watch <instance-id>` with optional `--fps`. Subcommands `ls` and `stop` do not accept `--fps`.

## `supervisor watch ls`

| Property | Value |
|----------|-------|
| Args | None |
| Flags | None |
| Interaction | None |
| Registry | `View` only; consider `State == running` rows |
| Per instance | Dial capture socket; send `WATCH_STATUS` (internal) |
| Stdout | Zero or more lines: `<instance-id>\t<url>\n` sorted by ID |
| Stdout empty | When no active watches |
| Stderr | `No active watch streams.` when zero lines would be printed |
| Unreachable socket / `ERR` on status | Omit that ID (do not fail whole command) |
| Success | Exit `0` |

**Invocation**:

```text
supervisor watch ls
```

## `supervisor watch stop` (single ID)

| Property | Value |
|----------|-------|
| Args | Exactly one: `<instance-id>` where ID ≠ `all` |
| Flags | None |
| Interaction | None |
| Lookup | `View` registry; missing row → exit `1`, stderr `instance not found: <id>`, stdout empty |
| Action | Dial socket; `WATCH_STOP` (internal) |
| Stderr stopped | `stopped watch: <id>` |
| Stderr not active | `watch not active: <id>` |
| Stderr failure | `watch stop failed: <id>: <reason>` |
| Stdout | Empty on all paths |
| Success | Exit `0` for stopped or not active |
| Failure | Exit `1` for not found or operational failure |

**Invocation**:

```text
supervisor watch stop <instance-id>
```

## `supervisor watch stop all`

| Property | Value |
|----------|-------|
| Args | Exactly one: literal `all` |
| Flags | None |
| Interaction | None (stdin ignored) |
| Snapshot | `View` all `running` instance IDs; sort lexicographically |
| Empty snapshot | Stderr `No instances are running.` exit `0` |
| Per ID | Same socket stop as single ID (row known from snapshot) |
| Stderr (per ID) | Same lines as single stop when stopped / not active / failed |
| Stderr (summary) | `watch stop all: stopped N, skipped M (no active watch or unreachable)` |
| Success | Exit `0` when no operational failures |
| Partial failure | Continue loop; exit `1` if any ID returned `watch stop failed` class |
| Side effects | No instance stop; no registry writes |

**Invocation**:

```text
supervisor watch stop all
```

## Help (FR-009, FR-010)

- `watch --help` lists `ls` and `stop` subcommands and documents `watch stop all`.
- `watch ls --help` and `watch stop --help` describe stdout/stderr and that instances keep running.
- Root help `watch` short text mentions live view plus list/stop.

## Exit codes (v21 delta)

| Code | When |
|------|------|
| 0 | `ls` success; `stop` stopped or not active; `stop all` success |
| 1 | `stop` not found or stop failed; `stop all` any operational failure |
| 2 | Usage: wrong args, `watch stop` with no arg, extra positionals |

018 exit codes for `watch <instance-id>` unchanged.

## Examples

```text
supervisor watch ls
supervisor watch stop my-instance-1
supervisor watch stop all
```

## Compatibility

- Workers without `WATCH_STATUS` / `WATCH_STOP` handlers respond `ERR bad request`; CLI reports stop failure or omits from list. Restart instance after binary upgrade (same class as 018 missing `WATCH`).