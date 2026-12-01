# CLI Contract: supervisor

**Version**: v1 (001-supervisor-cli)  
**Binary**: `supervisor`  
**Module**: `github.com/cloudpayout/supervisor`

## Commands (operator-facing)

### `supervisor start`

| Property | Value |
|----------|-------|
| Args | None |
| Flags | `--headed`, `--headless` (mutually exclusive; default **headed** when both omitted) |
| Success stdout | Instance `id` (single line or labeled line, stable for scripts) |
| Success exit | `0` |
| Usage error | Both `--headed` and `--headless` set → exit `2`; no registry entry (FR-001d) |
| Failure exit | Non-zero; **no stdout ID**; **no registry row** for synchronous failures (FR-011) |

Behavior: Validate flags; **preflight** Chrome/dirs (no registry write on failure); under flock append `starting`; detached `worker run` with display mode; if worker `Start` fails, **rollback** registry row and exit non-zero without printing ID; on successful `Start`, print ID and exit `0` without blocking (FR-001a). Async Chrome failure in worker removes the `starting` row in the worker process.

### `supervisor status`

| Property | Value |
|----------|-------|
| Args | None |
| Flags | None in v1 |
| Output | Table: `ID`, `STATE`, `CPU%`, `MEMORY`, optional `AGE` |
| States shown | `starting`, `running` (and reconciled-away rows per FR-004) |
| `starting` metrics | CPU and MEMORY columns show `unavailable` (FR-004b) |
| Refresh | ~2s until SIGINT (Ctrl+C); each cycle reads registry under lock (FR-005a) |
| Empty | Plain-language message: no instances (SC-005) |
| Exit | `0` after interrupt |

Metrics: For `running` rows, per instance owner + Chrome tree (FR-004a). Missing PIDs → `unavailable` and reconciliation.

### `supervisor stop`

| Property | Value |
|----------|-------|
| Args | None in v1 |
| Flags | None in v1 |
| Interaction | Prompt: instance ID (stdin) |
| Empty/cancel input | No termination; exit `0` (FR-006a) |
| Reconciliation | On non-empty ID, run registry reconcile (60s `starting`, FR-009a/b) under lock before lookup |
| Success (live stop) | Exit `0`; instance removed from registry (FR-007) |
| Unknown ID | Exit `0`; not-found message — distinct from already-stopped (FR-007b) |
| Already stopped | Exit `0`; already-stopped message; prune stale registry row (FR-007a) |

## Hidden command (implementer)

### `supervisor worker run`

Not listed in operator help (`Hidden: true` on Cobra command).

| Flag | Required | Description |
|------|----------|-------------|
| `--id` | yes | Instance ID from registry |

Optional internal flags (implementation): `--headed` / `--headless` as set by parent `start` (not operator-documented).

Behavior: Own chromedp session for `id`; update registry to `running` with PIDs; navigate `about:blank`; handle SIGTERM for graceful shutdown; remove or reconcile registry on exit; enforce profile-scoped Chrome teardown.

Invocation (internal only):

```text
supervisor worker run --id <instance_id> [--headed|--headless]
```

Detached spawn from `start` with new session / no controlling terminal.

## Exit codes (v1)

| Code | Meaning |
|------|---------|
| 0 | Success; stop abort; stop not-found; stop already-stopped |
| 1 | General error (start failure, registry/IO failure, stop failed on live instance) |
| 2 | Usage error (Cobra), including both `--headed` and `--headless` on `start` |

## Environment

| Variable | Effect |
|----------|--------|
| `XDG_STATE_HOME` | Registry and logs base |
| `XDG_DATA_HOME` | Chrome profiles base |
| `HOME` | Fallback when XDG unset |

## Platform

Official support: **Linux and WSL2** only (FR-014).

## Future compatibility

- Additional flags (`stop --id`, `status --once`) may be added without breaking positional behavior.
- `schema_version` in registry bumped on breaking JSON changes.

## Amendment — formerly `specs/002-status-stop-cli`

- **Formerly**: `specs/002-status-stop-cli`
- **Folded**: 2026-12-01

### CLI Contract: supervisor (002 amendment)

**Version**: v2 (001-supervisor-cli) — amends [001 v1](./contracts/cli.md)  
**Binary**: `supervisor`  
**Module**: `github.com/cloudpayout/supervisor`

#### Delta summary

| Command | v1 (001) | v2 (002) |
|---------|----------|----------|
| `status` | Loop ~2s until SIGINT | **Default**: one snapshot, exit `0`. **`--follow` / `-f`**: v1 loop behavior |
| `status` TTY | Clear screen each refresh | Clear **only** in follow mode on TTY |
| `stop` | Prompt on stdin | **Required arg**: `<instance-id>`; no stdin |
| `stop` empty input | Exit `0` abort | **Removed** — missing arg → usage exit `2` |

Commands not listed here (`start`, hidden `worker`) remain as 001.

#### Commands (operator-facing)

##### `supervisor status`

| Property | Value |
|----------|-------|
| Args | None |
| Flags | `--follow`, `-f` (boolean; default **false**) |
| Default output | Single table: `ID`, `STATE`, `CPU%`, `MEMORY` |
| Default TTY | No ANSI screen clear (FR-001, clarification 2026-11-09) |
| Follow output | Same columns; ~2s refresh until SIGINT |
| Follow TTY | Full-screen clear between refreshes when stdout is a TTY |
| States / metrics | Same as 001 (`starting` → `unavailable` metrics) |
| Reconcile | Each render (once for default; per cycle for follow) |
| Empty | `No instances are running.` then exit `0` |
| Default exit | `0` immediately after print |
| Follow exit | `0` after interrupt |
| Registry I/O error | Non-zero (general error class) |

##### `supervisor stop`

| Property | Value |
|----------|-------|
| Args | **Exactly one**: `<instance-id>` |
| Flags | None |
| Interaction | None (stdin ignored) |
| Missing / extra args | Usage error; exit `2`; no registry change (FR-006) |
| Whitespace-only ID | Usage error; exit `2` |
| Reconciliation | Same as 001 before lookup |
| Success (live stop) | Exit `0`; row removed |
| Unknown ID | Exit `0`; `instance not found: <id>` |
| Already stopped | Exit `0`; `instance already stopped: <id>` |
| Live stop failure | Exit `1` |

**Invocation**:

```text
supervisor stop <instance-id>
```

#### Exit codes (v2 delta)

| Code | Meaning |
|------|---------|
| 0 | Unchanged success paths (including stop not-found / already-stopped) |
| 1 | Unchanged general errors |
| 2 | Usage: Cobra validation, including **stop without ID**, extra stop args, invalid start flags |

**Removed**: exit `0` for interactive “stop aborted” / empty stdin (001 FR-006a).

#### Environment / platform

Unchanged from 001 (`XDG_*`, Linux and WSL2).

#### Compatibility

- Scripts should use `supervisor status` for snapshots and `supervisor status -f` for monitoring.
- Scripts must use `supervisor stop "$id"` instead of piping stdin.
- 001 contract remains historical reference for `start` and registry.

## Amendment — formerly `specs/005-start-command-syntax`

- **Formerly**: `specs/005-start-command-syntax`
- **Folded**: 2026-12-01

### CLI Contract: start command syntax (005 amendment)

**Version**: v5 (001-supervisor-cli)  
**Amends**: [001 v1](.././contracts/cli.md), [004 onewin](../../004-open-onewin-page/contracts/cli.md)  
**Binary**: `supervisor`  
**Module**: `github.com/cloudpayout/supervisor`

#### Delta summary

| Area | Feature 004 | Feature 005 |
|------|-------------|-------------|
| Session path | `--session-file <path>` | Single optional positional `<path>` |
| Casino | `--casino onewin` with file | `casino` field in session file only |
| Display | `--headed` / `--headless`, default headed | `--headless` only, default headed |
| Blank start | `start` with no casino flags | `start` or `start --headless` with no positional |
| Help | (Cobra default) | `--help` only; `-h` is usage error |

`status`, `stop`, and `screenshot` are unchanged (002/003).

#### `supervisor start`

| Property | Value |
|----------|-------|
| Args | Zero or one positional: path to [session file](./session-file.md). More than one → exit `2`, no row. |
| Flags kept | `--headless` (boolean; default false) |
| Flags removed (usage error if passed) | `--headed`, `--casino`, `--session-file` (any spelling) |
| Help | `--help` prints help, exit `0`, no instance. `-h` → exit `2`, no instance. |
| No positional | Blank page (`about:blank`). Exit `0`, prints instance id. |
| With positional | Parse file; apply cookies; open registered page for file's `casino`. Exit `0`, prints id. |
| Missing path on disk | Non-zero, no stdout id, no row, no profile left behind. |
| Bad session file | Non-zero, no id, no row, no profile (same as 004 parse rules plus `casino`). |
| Success stdout | Instance `id` (one line) |
| Usage exit | `2` for Cobra usage (unknown flags, `-h`, extra args, removed flags) |

Successful operator invocations:

```text
supervisor start
supervisor start --headless
supervisor start <path>
supervisor start <path> --headless
supervisor start --headless <path>
supervisor start --help
```

Internal worker spawn (unchanged):

```text
supervisor worker run --id <id> [--headless] --session-file <path>
```

`--session-file` on the worker is internal only. It is not an operator flag after this amendment.

#### Hidden worker

No operator-facing change. Worker still receives `--session-file` from detached `start` when the instance has a session path. Registry row `casino` is set from the parsed file before spawn.

#### Registry

When a positional path is used, row includes `casino` from the file (e.g. `onewin`). Blank start omits `casino`. Schema version stays `1`. No cookie values or JSON body on the row.

#### Exit codes

Unchanged from 001: `0` success; `2` usage; `1` other failures with no id on synchronous `start` failure.

## Amendment — formerly `specs/011-stop-all-command`

- **Formerly**: `specs/011-stop-all-command`
- **Folded**: 2026-12-01

### CLI Contract: supervisor (011 amendment)

**Version**: v11 (001-supervisor-cli) — amends [010](../008-log-files/contracts/cli.md) / [002 stop](./contracts/cli.md)  
**Binary**: `supervisor`  
**Module**: `github.com/cloudpayout/supervisor`

#### Delta summary

| Item | Prior (002/010) | v11 (011) |
|------|-----------------|-----------|
| `supervisor stop <instance-id>` | Required single ID | **Unchanged** when arg ≠ `all` |
| `supervisor stop all` | N/A (informal teardown only) | **New** — bulk stop all snapshotted registry IDs |
| Reserved token | — | `all` (case-sensitive) triggers bulk, not ID lookup |

#### Commands (operator-facing)

##### `supervisor stop` (single ID — unchanged from 002)

| Property | Value |
|----------|-------|
| Args | Exactly one: `<instance-id>` where ID ≠ `all` |
| Flags | None |
| Interaction | None |
| Outcomes | Same as [002 contract](./contracts/cli.md) |

##### `supervisor stop all`

| Property | Value |
|----------|-------|
| Args | Exactly one: literal `all` |
| Flags | None |
| Interaction | None (stdin ignored) |
| Snapshot | After one `registry.Apply`, copy all instance IDs; iterate snapshot only |
| Per ID | Same terminate / profile / registry removal as single stop |
| Stderr (per ID) | Same lines as single stop (`stopped instance`, `instance not found`, `instance already stopped`, failures) |
| Stderr (summary) | `stop all: stopped N, skipped M (already stopped or not found)` after loop |
| Empty snapshot | `No instances are running.` then exit `0` |
| Extra positionals | `stop` accepts exactly one arg: `supervisor stop all` is valid; `supervisor stop all extra` or `supervisor stop id1 id2` → usage exit `2`, no stops |
| Success | Exit `0` when no operational failures (including empty and all-skipped) and no SIGINT |
| Partial failure | Continue remaining snapshot IDs; exit `1` if any `stopInstance` returned operational error (same class as single-ID stop failure) |
| Interrupt (SIGINT) | Stop scheduling further IDs; complete current stop; `stop all interrupted: completed K of L`; exit `1` |
| Registry lock | Same `store.Update` / flock rules as single stop |

**Invocation**:

```text
supervisor stop all
```

#### Exit codes (v11 delta)

| Code | Meaning |
|------|---------|
| 0 | Unchanged; bulk success including empty registry and all skipped |
| 1 | Unchanged general errors; **adds** bulk incomplete (any operational `stopInstance` error or SIGINT before full snapshot processed) |
| 2 | Unchanged usage (missing arg, extra args, invalid flags) |

#### Help

- `supervisor stop --help` MUST document both `<instance-id>` and `all`.
- MUST NOT describe interactive prompting.

#### Environment / platform

Unchanged from 001 (Linux, WSL2, `XDG_*`).

#### Compatibility

- Scripts: prefer `supervisor stop all` over parsing `status` for N× `stop <id>`.
- `supervisor stop all` is distinct from `supervisor logs clear` (log files only, no registry stop).
