# Implementation Plan: Supervisor CLI (start, status, stop)

**Branch**: `001-supervisor-cli` | **Date**: 2026-11-09 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/001-supervisor-cli/spec.md`  
**User planning constraints**: Go 1.27.1, `chromedp`, `cobra`, detached re-exec workers, JSON registry with file lock, `gopsutil` for metrics.

## Summary

Build the `supervisor` CLI with three Cobra commands (`start`, `status`, `stop`) that manage concurrent chromedp browser instances. `start` accepts mutually exclusive `--headed` (default when omitted) and `--headless`; both set → usage error, no registry write (FR-001d). Each successful `start` re-executes the same binary as a detached **worker** subprocess that owns one chromedp session (isolated Chrome user-data dir, `about:blank`). Instance metadata lives in a **JSON registry** on disk, updated under an **exclusive file lock** so parallel starts from multiple terminals stay safe. Rows in `starting` show CPU/RAM as `unavailable` until `running` (FR-004b). `status` refreshes every ~2s, reads the registry each cycle (FR-005a), and uses **gopsutil** to aggregate CPU/RAM for each instance's worker PID plus its Chrome process tree. `stop` prompts for an ID; unknown ID and already-stopped both exit `0` with distinct messages (FR-007a/b). Reconciliation prunes stale rows, enforces a **60s** failed-start timeout (FR-013), and terminates split-brain orphans (FR-009a/b).

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, constitution)  
**Primary Dependencies**: `github.com/spf13/cobra`, `github.com/chromedp/chromedp`, `github.com/shirou/gopsutil/v4` (process metrics)  
**Storage**: JSON instance registry file under XDG state dir (e.g. `$XDG_STATE_HOME/supervisor/instances.json`); per-instance Chrome profiles under `$XDG_DATA_HOME/supervisor/profiles/<id>/`  
**Testing**: `go test ./...`; integration tests with headless Chrome / chromedp; default suite avoids live casino sites (constitution)  
**Target Platform**: **Linux and WSL2 only** (FR-014); detach via `SysProcAttr` (`Setsid`). macOS and Windows are out of scope for v1  
**Project Type**: CLI binary (`cmd/supervisor`)  
**Performance Goals**: `start` returns within SC-001 (30s); `status` refresh ≥1 update/2s for 10 instances (SC-002); registry RMW under lock &lt;100ms typical  
**Constraints**: No v1 instance cap (FR-011); parallel `start` without global serialization (FR-012); secrets not in repo  
**Scale/Scope**: v1 — three commands, blank page only, interactive `stop` prompt; hidden `worker` subcommand for re-exec only

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec `001-supervisor-cli` + clarifications drive this plan |
| II. CLI as Operator Interface | Pass | All behavior via `supervisor` Cobra commands |
| III. Multiple Browser Instances (chromedp) | Pass | One worker + isolated profile per instance |
| IV. Supervisor Owns the Run | Pass | Workers are lifecycle children; `stop` tears down worker + Chrome |
| V. Named Casinos and Games Only | Pass (scoped) | FR-010: blank page only; no game/casino start in this slice — future spec extends |

**Post–Phase 1 re-check**: Pass. Design does not introduce non-CLI control planes or shared browser profiles.

## Project Structure

### Documentation (this feature)

```text
specs/001-supervisor-cli/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── cli.md
│   └── registry-schema.json
└── tasks.md             # /speckit-tasks (not created here)
```

### Source Code (repository root)

```text
cmd/
└── supervisor/
    └── main.go                 # Cobra root; dispatches start|status|stop|worker

internal/
├── cli/
│   ├── root.go
│   ├── start.go
│   ├── status.go
│   └── stop.go
├── registry/
│   ├── registry.go             # JSON load/save, flock
│   └── paths.go                # XDG paths
├── worker/
│   └── run.go                  # chromedp owner loop (worker subcommand)
├── browser/
│   └── chromedp.go             # allocator options, about:blank
├── metrics/
│   └── gopsutil.go             # tree CPU/RAM aggregate
└── instance/
    └── id.go                   # ID generation

tests/
├── integration/
│   ├── start_status_stop_test.go
│   └── registry_concurrent_test.go
└── unit/
    ├── registry_test.go
    └── metrics_test.go
```

**Structure Decision**: Single Go module `github.com/cloudpayout/supervisor` with `cmd/supervisor` entrypoint and `internal/*` packages. Hidden `supervisor worker run` is not documented in operator quickstart but is specified in contracts for implementers.

## Architecture

### Process model

```mermaid
sequenceDiagram
    participant Op as Operator shell
    participant CLI as supervisor CLI
    participant Reg as instances.json
    participant W as supervisor worker
    participant Chr as Chrome

    Op->>CLI: start
    CLI->>Reg: flock, append instance (starting)
    CLI->>W: re-exec detached worker run --id
    CLI-->>Op: print ID, exit
    W->>Chr: chromedp ExecAllocator + UserDataDir
    W->>Reg: flock, set running PIDs
    Op->>CLI: status
    loop every 2s
        CLI->>Reg: flock shared read
        CLI->>CLI: gopsutil per instance tree
    end
    Op->>CLI: stop (prompt ID)
    CLI->>W: SIGTERM process group
    CLI->>Reg: flock, remove instance
```

### Registry locking

- **Exclusive lock** (`LOCK_EX`) for create, update, delete, and reconciliation writes.
- **Shared lock** (`LOCK_SH`) optional for `status` read-only passes (if writer starvation is acceptable); otherwise short exclusive read is acceptable for v1.
- Lock granularity: single lock file adjacent to registry (e.g. `instances.lock`) or flock directly on `instances.json` FD.
- **Parallel `start`**: hold exclusive lock only for ID allocation + append; release before spawning worker; worker re-acquires to publish PIDs (FR-012).

### `start` failure vs `starting` (FR-011)

1. **Preflight** (no registry write): validate flags, resolve Chrome/discovery (e.g. `CHROME_PATH` / chromedp default), create `profile_dir`; any error → non-zero exit, no stdout ID.
2. **Under flock**: allocate `id`, append `starting` record.
3. **Detached worker**: `exec.Start` worker; if **Start fails** → re-lock, **remove** the `starting` row (and profile dir if empty), non-zero exit, **no** stdout ID.
4. **Success path**: print ID, exit `0` (FR-001a); row remains `starting` until worker sets `running`.
5. **Worker Chrome failure** after parent exited: worker removes registry row and exits; reconcile/60s timeout is backstop (not a substitute for worker cleanup).

### Worker (detached re-exec)

- Parent: `exec.Command(os.Args[0], "worker", "run", "--id", id)` with `Stdout`/`Stderr` redirected to log file under state dir, `SysProcAttr`: `Setsid: true`, parent does not wait after successful `Start` (FR-001a/b).
- Child: run chromedp with dedicated `UserDataDir`, navigate `about:blank`, block until SIGTERM or browser disconnect; on exit, flock + remove instance or mark `stopped` and reconcile orphans.
- Store `owner_pid` = worker PID; after Chrome launch store `browser_pid` (root browser process from chromedp/allocator) for metrics walking.

### Metrics (`status`)

- For each `running` instance: collect PIDs = `{owner_pid} ∪ descendants(browser_pid)` via `gopsutil` `Children` recursion.
- For `starting` instances: display CPU/RAM as `unavailable` (FR-004b); still list ID and state.
- Sum `CPUPercent()` and RSS memory across set when `running`; show `unavailable` if process gone → trigger registry reconciliation (FR-004a, edge cases).
- Each refresh: locked registry read; list matches adds/removals from concurrent `start`/`stop` within one cycle (FR-005a).

### Reconciliation

- **Failed start**: remove registry row if `starting` for > **60s** from `created_at`; tear down owner/Chrome where possible (FR-013).
- **Owner dead, Chrome alive**: remove row; terminate orphan Chrome tree for that profile (FR-009a).
- **Chrome dead, owner alive**: remove row; terminate owner (FR-009b).
- Runs on `status` refresh, `stop`, and worker exit paths.

### Stop

- Prompt instance ID (`fmt.Scanln` or similar); empty/cancel → exit `0`, no termination (FR-006a).
- On non-empty ID: **run shared reconciliation** under flock (`reconcile.go`: 60s `starting` timeout, FR-009a/b) **before** ID lookup, matching `status` refresh and worker exit paths.
- Unknown ID (no registry row after reconcile) → exit `0`, not-found message (FR-007b).
- Row exists but processes gone → exit `0`, already-stopped message, prune row (FR-007a).
- Live stop: lookup under lock; `SIGTERM` to worker process **group** (kill Chrome subtree); fallback `SIGKILL` on timeout; remove registry entry (FR-006–FR-009).

### `start` flags

- `--headed` and `--headless` are mutually exclusive booleans; default **headed** when neither is passed (FR-001d).
- Both flags on one invocation: Cobra usage error (exit `2`); no instance registered.
- Pass chosen mode to worker (chromedp `Headless` allocator option).

## Complexity Tracking

> No constitution violations requiring justification.

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| — | — | — |

## Phase Artifacts

| Phase | Output | Path |
|-------|--------|------|
| 0 | Research decisions | [research.md](./research.md) |
| 1 | Data model | [data-model.md](./data-model.md) |
| 1 | CLI + registry contracts | [contracts/](./contracts/) |
| 1 | Validation guide | [quickstart.md](./quickstart.md) |

## Amendment — formerly `specs/002-status-stop-cli`

- **Formerly**: `specs/002-status-stop-cli`
- **Folded**: 2026-12-01

### Implementation Plan: Status and Stop CLI Behavior

**Branch**: `001-supervisor-cli` | **Date**: 2026-11-09 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/001-supervisor-cli/spec.md`

#### Summary

Change default `supervisor status` to a **one-shot** snapshot (reconcile + print table or empty message, exit `0`) and move the today’s ~2s refresh loop behind `--follow` / `-f`, keeping TTY full-screen clear only in follow mode (FR-001, FR-002, clarification 2026-11-09). Change `supervisor stop` to require a **positional instance ID** (`cobra.ExactArgs(1)`), remove stdin prompting and “stop aborted” paths (FR-004–FR-006), and preserve reconciliation and not-found / already-stopped semantics (FR-007). Touch `internal/cli/status.go`, `internal/cli/stop.go`, operator help strings, [cli contract](./contracts/cli.md), and integration tests under `tests/integration/` (FR-009). No registry schema or `start` / `worker` changes.

#### Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, constitution)  
**Primary Dependencies**: `github.com/spf13/cobra` (flags, args validation, usage exit `2`)  
**Storage**: Unchanged — JSON registry via `internal/registry` (001)  
**Testing**: `go test ./...`; update `tests/integration/status_refresh_test.go`, `stop_lifecycle_test.go`, `start_worker_test.go` helper `stopID`, and any test that assumes default status loops or stop stdin  
**Target Platform**: Linux and WSL2 (unchanged)  
**Project Type**: CLI binary `cmd/supervisor`  
**Performance Goals**: One-shot status meets SC-001 (&lt;5s); follow mode meets SC-002 (≥1 refresh / 2s)  
**Constraints**: Minimize diff — refactor `renderStatus` rather than duplicating table logic; breaking CLI change for stop is intentional per spec assumptions  
**Scale/Scope**: Two commands only; ~200 LOC delta including tests

#### Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec `001-supervisor-cli` + clarifications drive this plan |
| II. CLI as Operator Interface | Pass | Behavior remains on `status` and `stop` only |
| III. Multiple Browser Instances | Pass | No change to chromedp / worker model |
| IV. Supervisor Owns the Run | Pass | Stop still terminates worker + Chrome via existing `proc` paths |
| V. Named Casinos and Games Only | Pass | Out of scope |

**Post–Phase 1 re-check**: Pass. Contracts document operator deltas only; registry unchanged.

#### Project Structure

##### Documentation (this feature)

```text
specs/001-supervisor-cli/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── cli.md
└── tasks.md             # /speckit-tasks (not created here)
```

##### Source Code (repository root)

```text
internal/cli/
├── status.go     # --follow / -f; one-shot vs loop; renderStatus(clearScreen)
└── stop.go       # Args: id; remove stdin prompt

tests/integration/
├── status_refresh_test.go   # use status -f for SIGINT loop
├── stop_lifecycle_test.go   # stop <id>; missing-arg usage error
├── start_worker_test.go     # stopID helper: stop + id arg
└── ...                        # audit grep for Command(bin, "stop") without args
```

**Structure Decision**: Continue single-module layout from 001; no new packages.

#### Design

##### `status` control flow

```mermaid
flowchart TD
    A[status invoked] --> B{--follow or -f?}
    B -->|no| C[renderStatus clearScreen=false]
    C --> D[exit 0]
    B -->|yes| E[loop: renderStatus clearScreen=isTTY stdout]
    E --> F{SIGINT or tick 2s}
    F --> E
    F -->|SIGINT| G[exit 0]
```

- Reuse existing `renderStatus` + `registry.Apply` path; add `clearScreen bool` so FR-001 never emits `\033[H\033[2J` on one-shot (FR-003).
- Follow branch: extract current `runStatus` loop; register `BoolP("follow", "f", false, ...)` on command.

##### `stop` control flow

- `Use: "stop <instance-id>"`, `Args: cobra.ExactArgs(1)` — zero or multiple args → Cobra usage, exit `2` (FR-006).
- In `RunE`: `id := strings.TrimSpace(args[0])`; if empty, return `fmt.Errorf` or `errors.New` so Cobra surfaces usage (whitespace-only ID).
- Delete `bufio` stdin read and “stop aborted” branches; keep `store.Update` + `registry.Apply` + `proc.Terminate` body unchanged (FR-007).

##### Exit codes (delta)

| Change | Code |
|--------|------|
| `stop` with no ID (was abort `0`) | `2` usage |
| `stop` with extra args | `2` usage |
| All other stop outcomes | Unchanged from 001 contract |

Remove exit `0` meaning “stop abort” from operator docs (001 FR-006a superseded for 002).

#### Phase 0 / Phase 1 Artifacts

| Artifact | Path |
|----------|------|
| Research decisions | [research.md](./research.md) |
| Data model (CLI view) | [data-model.md](./data-model.md) |
| CLI contract v2 | [contracts/cli.md](./contracts/cli.md) |
| Validation guide | [quickstart.md](./quickstart.md) |

#### Complexity Tracking

> No constitution violations — table omitted.

## Amendment — formerly `specs/005-start-command-syntax`

- **Formerly**: `specs/005-start-command-syntax`
- **Folded**: 2026-12-01

### Implementation Plan: Start command syntax

**Branch**: `001-supervisor-cli` | **Date**: 2026-11-16 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/001-supervisor-cli/spec.md`

#### Summary

Operator `start` takes an optional positional session file path and optional `--headless`. Casino comes from the file's `casino` field. Without a path, behavior stays a blank page. Remove `--headed`, `--casino`, and `--session-file` from operator help and argv. `--help` shows help without launching; `-h` is a usage error. Session parsing gains required `casino`. Hidden worker keeps `--session-file <path>` on spawn.

#### Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, constitution)

**Primary Dependencies**: `github.com/spf13/cobra`, chromedp stack (unchanged from 004)

**Storage**: JSON registry v1 with optional `casino`; profile dirs unchanged

**Testing**: `go test ./...` on Linux/WSL2 with Chrome; migrate 004 onewin tests to positional `start <path> --headless`; add usage cases for removed flags and `-h`. Visible window (SC-003): manual [quickstart.md](./quickstart.md#headed-default-manual-not-in-default-go-test) validation (T017); default test run uses registry `headless` as the automated proxy (T004, T008), not window visibility in CI.

**Target Platform**: Linux and WSL2 only

**Project Type**: CLI (`cmd/supervisor`)

**Performance Goals**: No change from 001/004

**Constraints**: Cookie values never in registry, logs, or errors; operator path may appear on argv; default tests avoid live casino

**Scale/Scope**: CLI syntax and session parse shape only; no new casinos or games

#### Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec and clarifications in `001-supervisor-cli` |
| II. CLI as Operator Interface | Pass | Change is operator `start` only |
| III. Multiple Browser Instances | Pass | Unchanged isolation |
| IV. Supervisor Owns the Run | Pass | Lifecycle unchanged |
| V. Named Casinos and Games Only | Pass | `casino` in file validated via `casino.Lookup` |
| Technical: Go, chromedp, secrets | Pass | Module path unchanged |
| Delivery: tests before complete | Pass | quickstart updates integration and usage tests |

**Gate result**: Pass.

**Post–Phase 1 re-check**: Pass. Contracts and data model keep casino out of argv; worker internal flag does not expand operator surface.

#### Project Structure

##### Documentation (this feature)

```text
specs/001-supervisor-cli/
├── plan.md
├── spec.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── cli.md
│   └── session-file.md
├── checklists/
│   └── requirements.md
└── tasks.md             # /speckit-tasks
```

##### Source Code (repository root)

```text
internal/cli/start.go       # positional path, --headless only, help/-h behavior
internal/session/file.go    # required casino field; return casino + cookies
internal/worker/run.go      # drop onewin default when file present; use registry casino
tests/integration/          # onewin_* and start_* tests updated for new syntax
```

**Structure Decision**: Single Go module; no new packages.

#### Design

##### Start (`internal/cli/start.go`)

1. `Args`: at most one positional path.
2. Flags: `--headless` only among display flags. No `--headed`, `--casino`, `--session-file`.
3. Help: disable `-h` shorthand on this command; `--help` must not start Chrome.
4. `len(args)==0`: blank start (existing flow); `useHeadless := headless`.
5. `len(args)==1`: parse session file (casino + cookies + file on disk); `casino.Lookup`; set `inst.Casino`; spawn worker with `--session-file` path.
6. Reject legacy flags via Cobra (unknown flag → exit `2`).
7. Rollback and profile removal unchanged on failure after row creation.

##### Session (`internal/session/file.go`)

1. JSON requires `casino` and `cookies` when parsing for a casino start.
2. Export struct or return pair `(casinoID string, cookies []Cookie, err error)`.
3. Update unit tests for missing `casino` and invalid identifier messaging without leaking cookie values.

##### Worker (`internal/worker/run.go`)

1. When `sessionFile` non-empty, use `inst.Casino` from registry (set by start). Remove implicit `onewin` if registry casino empty (should not happen after start fix).
2. Cookie load still from file via extended parse or cookies-only re-read consistent with registry casino.

##### Tests

1. Replace `start --casino onewin --session-file` with `start <path>` in integration tests.
2. Session JSON fixtures add `"casino":"onewin"`.
3. `onewin_usage_test.go`: assert `--session-file`, `--casino`, `--headed`, `-h` exit `2`.
4. `start_worker_test.go`: blank `start` and `start --headless` unchanged.
5. Optional: `start --help` does not create registry row.

#### Complexity Tracking

> No constitution violations requiring justification.

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| — | — | — |

#### Phase Artifacts

| Phase | Output | Path |
|-------|--------|------|
| 0 | Research decisions | [research.md](./research.md) |
| 1 | Data model | [data-model.md](./data-model.md) |
| 1 | CLI and session-file contracts | [contracts/](./contracts/) |
| 1 | Validation guide | [quickstart.md](./quickstart.md) |

## Amendment — formerly `specs/011-stop-all-command`

- **Formerly**: `specs/011-stop-all-command`
- **Folded**: 2026-12-01

### Implementation Plan: Stop All Instances Command

**Branch**: `001-supervisor-cli` | **Date**: 2026-11-22 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/001-supervisor-cli/spec.md`

#### Summary

Add **`supervisor stop all`**: when the sole positional argument is the reserved token `all`, snapshot instance IDs after one reconciliation, stop each with the same logic as `stop <id>`, print per-ID stderr lines plus one summary, and aggregate exit code on failures or SIGINT. Refactor `internal/cli/stop.go` to share per-instance stop code; update help and integration tests. No registry schema, `start`, or `worker` changes.

#### Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, constitution)

**Primary Dependencies**: `github.com/spf13/cobra`; stdlib `fmt`, `os`, `os/signal`, `strings`, `syscall`, `time`

**Storage**: JSON registry via `internal/registry` (unchanged)

**Testing**: `go test ./...`; add `tests/integration/stop_all_test.go`; extend stop help assertions; quickstart grep updates (FR-011)

**Target Platform**: Linux and WSL2 only

**Project Type**: CLI (`cmd/supervisor`)

**Performance Goals**: SC-001 five instances within 60s; SC-002 empty bulk under 3s

**Constraints**: Single-ID stop behavior frozen (002 contract); reserved `all` case-sensitive; default tests without live casino

**Scale/Scope**: ~120–180 LOC in `stop.go` including refactor; one integration test file

#### Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec `001-supervisor-cli` drives plan |
| II. CLI as Operator Interface | Pass | Bulk teardown on `stop` |
| III. Multiple Browser Instances | Pass | Stops each isolated instance via existing `proc` paths |
| IV. Supervisor Owns the Run | Pass | Terminates worker + Chrome per instance |
| V. Named Casinos and Games Only | Pass | No catalog change |
| Technical: Go, chromedp, secrets | Pass | No new secrets |
| Delivery: CLI stop tests | Pass | Integration tests in research R7 |

**Gate result**: Pass.

**Post–Phase 1 re-check**: Pass. Contract v11 documents delta only; registry schema unchanged.

#### Project Structure

##### Documentation (this feature)

```text
specs/001-supervisor-cli/
├── plan.md
├── spec.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── cli.md
└── tasks.md             # /speckit-tasks
```

##### Source Code (repository root)

```text
internal/cli/stop.go       # stopAllToken; stopInstance; runStopAll; runStop dispatch; help text
tests/integration/stop_all_test.go
tests/integration/stop_lifecycle_test.go   # unchanged expectations for single ID
specs/001-supervisor-cli/quickstart.md       # FR-011 wording
specs/001-supervisor-cli/quickstart.md      # FR-011 wording
```

**Structure Decision**: Single Go module; bulk logic colocated with stop (no new package).

#### Design

##### Control flow

```mermaid
flowchart TD
    A[stop invoked, 1 arg] --> B{trim arg == all?}
    B -->|no| C[stopInstance id]
    C --> D[exit per 002]
    B -->|yes| E[store.Update Apply snapshot IDs]
    E --> F{len IDs == 0?}
    F -->|yes| G[stderr: No instances are running.]
    G --> H[exit 0]
    F -->|no| I[register SIGINT]
    I --> J{for each id in snapshot}
    J --> K{interrupted?}
    K -->|yes| L[interrupted summary exit 1]
    K -->|no| M[stopInstance id]
    M --> J
    J -->|done| N[print stop all summary]
    N --> O{any failed?}
    O -->|yes| P[exit 1]
    O -->|no| Q[exit 0]
```

##### `stop.go` changes

1. Constant `stopAllToken = "all"`.
2. `runStop(id string)`: if `id == stopAllToken` return `runStopAll()`; else delegate to `stopInstance`.
3. `stopInstance(id string)`: extract current `runStop` logic; return typed outcome + `error` for operational failures (research R8, FR-005).
4. `runStopAll()`: snapshot → if empty, stderr `No instances are running.` and return (FR-003) → loop with interrupt → summary → aggregate error.
5. Update `Use` to `stop <instance-id|all>` and `Long`/`Short` per FR-010.

##### Outcomes and messaging

See [data-model.md](./data-model.md) and [contracts/cli.md](./contracts/cli.md) for counter rules and exact strings.

##### Exit codes

No change to Cobra usage (`2`). Bulk operational failure or interrupt returns `RunE` error → `1`. Successful bulk including empty → `0`.

#### Complexity Tracking

No constitution violations requiring justification.

#### Phase 0 / Phase 1 Artifacts

| Artifact | Path | Status |
|----------|------|--------|
| Research | [research.md](./research.md) | Complete |
| Data model | [data-model.md](./data-model.md) | Complete |
| CLI contract | [contracts/cli.md](./contracts/cli.md) | Complete |
| Quickstart | [quickstart.md](./quickstart.md) | Complete |

**Next**: `/speckit-tasks` to generate `tasks.md` and implement.
