# CLI Contract: supervisor watch (018)

**Version**: v1 (018-instance-watch) — adds a command. Does not change [003](../../003-screenshot-cli/contracts/cli.md) `screenshot` or earlier `start`, `status`, `stop`, `logs`.

**Internal peer**: [watch-socket.md](./watch-socket.md)

## Command set delta

| Command | Before | After |
|---------|--------|-------|
| `watch` | Absent | **New**. Required `<instance-id>`. Optional `--fps` |

## `supervisor watch`

| Rule | Behavior |
|------|----------|
| ID | Exactly one positional argument. No prompt. Blank or extra arguments are a usage error (exit 2): `instance ID required` |
| `--fps` | Optional integer. Default `1`. Allowed `1`–`30`. Anything else is a usage error (exit 2): `invalid --fps` |
| Lookup | `View` only. No row → stderr `instance not found: <id>`, exit 1. Row not `running` → stderr `instance not running: <id>`, exit 1 |
| Success start | Stdout is one line: `http://127.0.0.1:<port>/`. Exit stays open |
| Success end | Operator interrupt, or the instance is no longer running: exit `0`. No extra stdout |
| In progress failure | After dial, worker `ERR` or no `OK` line: stderr `watch failed: <id>: <reason>`, exit 1. No URL line |
| Second watch | Same ID while one watch is active: `watch failed: <id>: already watching`, exit 1. The first watch continues |
| Side effects | Does not stop, navigate, resize, or replace the instance. Does not write a file |
| Concurrent screenshot | Allowed. Screenshot contract is unchanged |

**Help** (`watch --help`) must describe the required ID, `--fps` and its default and maximum, that the printed URL is loopback-only, and that interrupting the command ends the watch.

**Root help** must list `watch` with a short description of a live local view.

## Examples

```text
supervisor watch <instance-id>
supervisor watch <instance-id> --fps 1
supervisor watch <instance-id> --fps 30
```

## Exit codes

| Code | When |
|------|------|
| 0 | URL was printed, then the operator interrupted watch or the instance ended |
| 1 | Not found, not running, watch failed, or a second watch |
| 2 | Usage: arguments, flags, invalid `--fps` |

## Compatibility

- Workers started before this feature have no `WATCH` handler. `watch` fails with `watch failed` if the row is `running` but the worker rejects the verb. Operators restart those instances. New `start` invocations listen for both `CAPTURE` and `WATCH`.
- Platforms other than Linux and WSL2 are out of scope.

## Amendment — formerly `specs/021-watch-subcommands-stop-and-ls`

- **Formerly**: `specs/021-watch-subcommands-stop-and-ls`
- **Folded**: 2026-12-01

### CLI Contract: supervisor watch (021 amendment)

**Version**: v21 (018-instance-watch) — amends [018 watch](./contracts/cli.md)  
**Binary**: `supervisor`  
**Module**: `github.com/cloudpayout/supervisor`

#### Delta summary

| Item | Prior (018) | v21 (021) |
|------|-------------|-----------|
| `supervisor watch <instance-id>` | Live view + `--fps` | **Unchanged** when first arg is not a subcommand name |
| `supervisor watch ls` | N/A | **New** — list active watch URLs |
| `supervisor watch stop <instance-id>` | N/A | **New** — end watch HTTP only |
| `supervisor watch stop all` | N/A | **New** — bulk watch teardown |
| Reserved token | — | `all` on `watch stop` only (case-sensitive) |

#### `supervisor watch` (live view — unchanged from 018)

All rules in [018 contracts/cli.md](./contracts/cli.md) apply when the invocation is `watch <instance-id>` with optional `--fps`. Subcommands `ls` and `stop` do not accept `--fps`.

#### `supervisor watch ls`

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

#### `supervisor watch stop` (single ID)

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

#### `supervisor watch stop all`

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

#### Help (FR-009, FR-010)

- `watch --help` lists `ls` and `stop` subcommands and documents `watch stop all`.
- `watch ls --help` and `watch stop --help` describe stdout/stderr and that instances keep running.
- Root help `watch` short text mentions live view plus list/stop.

#### Exit codes (v21 delta)

| Code | When |
|------|------|
| 0 | `ls` success; `stop` stopped or not active; `stop all` success |
| 1 | `stop` not found or stop failed; `stop all` any operational failure |
| 2 | Usage: wrong args, `watch stop` with no arg, extra positionals |

018 exit codes for `watch <instance-id>` unchanged.

#### Examples

```text
supervisor watch ls
supervisor watch stop my-instance-1
supervisor watch stop all
```

#### Compatibility

- Workers without `WATCH_STATUS` / `WATCH_STOP` handlers respond `ERR bad request`; CLI reports stop failure or omits from list. Restart instance after binary upgrade (same class as 018 missing `WATCH`).
