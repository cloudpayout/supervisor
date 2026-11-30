# CLI Contract: supervisor game scores (023)

**Version**: v23 (023-historical-scores-for-aviator) — adds `game` / `game scores`; does not change [002](../../002-status-stop-cli/contracts/cli.md), [003](../../003-screenshot-cli/contracts/cli.md), [018](../../018-instance-watch/contracts/cli.md), [019](../../019-session-data/contracts/cli.md), [021](../../021-watch-subcommands-stop-and-ls/contracts/cli.md), or [022](../../022-html-command/contracts/cli.md).

**Binary**: `supervisor`

**Module**: `github.com/cloudpayout/supervisor`

**Internal peer**: [scores-socket.md](./scores-socket.md)

## Delta summary

| Command | Before | v23 |
|---------|--------|-----|
| `game` | Absent | **New** parent command group |
| `game scores` | Absent | **New** subcommand. Required `<instance-id>` |
| Other operator commands | — | Unchanged unless help lists `game` |

## `supervisor game scores`

| Property | Value |
|----------|-------|
| Args | Exactly one: `<instance-id>` |
| Flags | None for v1 |
| Interaction | None. Standard input is ignored |
| Success stdout | Zero or more lines: one visible multiplier per line, oldest→newest, trimmed outer whitespace only |
| Success stderr | Empty |
| Success exit | `0` |
| Missing / extra args | Usage error; exit `2`; stdout empty |
| Blank ID | Usage error `instance ID required`; exit `2` |
| Unknown ID | stderr `instance not found: <id>`; exit `1`; stdout empty |
| State other than `running` | stderr `instance not running: <id>`; exit `1` |
| Casino game ≠ `aviator` | stderr `game scores failed: <id>: not aviator`; exit `1` |
| `entry` not `ready` (including `entering`) | stderr `game scores failed: <id>: aviator not ready`; exit `1` |
| Socket / worker failure | stderr `game scores failed: <id>: <reason>`; exit `1` |
| Registry read | `View` only. No reconcile, no row write |
| Side effect on instance | None. No navigate, stop, or restart |
| Deadline | Process exits within **15** seconds |
| Headless / headed | No extra flag; both supported when eligible |
| Demo / real / stand-in / live | Same eligibility rules when **Aviator ready** |

**Invocation**:

```text
supervisor game scores <instance-id>
```

**Help** (`game --help`, `game scores --help`) must list invocation, Aviator-only scope, one-shot stdout snapshot, `running` + `entry ready` for `onewin`, headed/headless parity, and that live and stand-in share rules.

## `supervisor game` parent

| Property | Value |
|----------|-------|
| Subcommands | `scores` (v1) |
| No subcommand | Usage error consistent with other groups |
| Unknown subcommand | Unknown-command or usage error |

Root `supervisor help` lists `game` with a short description of game-specific operator actions.

## Exit codes (v23 delta)

| Code | Meaning |
|------|---------|
| 0 | Snapshot printed (possibly zero lines) |
| 1 | Not found, not running, not aviator, not ready, or worker/socket failure |
| 2 | Usage: arity, blank ID, unknown flag |

## Environment / platform

Unchanged from 001. Capture/scores socket under XDG state dir (see [scores-socket.md](./scores-socket.md)).

## Compatibility

- `screenshot`, `watch`, `session info` behavior unchanged.
- Instances whose worker predates scores support: `game scores failed` with worker error if socket lacks `SCORES` handler (treat as operational failure).