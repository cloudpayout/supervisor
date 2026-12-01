# Research: Supervisor CLI (001-supervisor-cli)

**Date**: 2026-11-09 (updated)

## 1. CLI framework

**Decision**: Use `github.com/spf13/cobra` for `start`, `status`, `stop`, and hidden `worker run`.

**Rationale**: Standard Go CLI pattern; subcommands map 1:1 to spec; easy to add flags later without breaking v1.

**Alternatives considered**:

- `urfave/cli` — viable but less common in Go CLIs at scale.
- `flag` only — too little structure for nested worker command.

## 2. Long-lived chromedp session without blocking `start`

**Decision**: Detached **re-exec** of the same `supervisor` binary as `supervisor worker run --id <id>`.

**Rationale**: Matches clarification: CLI exits immediately; one owner process per instance holds chromedp context (FR-001a/b). Re-exec avoids a separate worker binary and keeps deployment one artifact.

**Alternatives considered**:

- Long-lived supervisor **daemon** with in-process contexts — rejected in clarify (not chosen); more moving parts for v1.
- Foreground `start` blocking in shell — rejected; prevents convenient concurrent starts from one terminal.
- Raw Chrome only without Go owner — loses chromedp session ownership and clean metrics attribution.

## 3. Cross-invocation instance registry

**Decision**: JSON file registry with **OS file lock** (`flock`) on the registry file (or sibling `.lock`).

**Rationale**: Satisfies FR-003, FR-012; human-debuggable; no database; works across terminals on one host.

**Alternatives considered**:

- SQLite — heavier; unnecessary for v1 instance counts.
- In-memory only in daemon — requires daemon; user chose file registry.
- Global mutex via singleton daemon — serializes starts unnecessarily.

**Locking pattern**: Short critical sections: allocate ID + append `starting` record; spawn worker outside lock; worker updates `running` + PIDs under lock.

## 4. Browser isolation (concurrent instances)

**Decision**: chromedp `ExecAllocator` with per-instance `UserDataDir` under `$XDG_DATA_HOME/supervisor/profiles/<instance_id>/`.

**Rationale**: FR-001c; separate Chrome processes and profiles; no cookie/storage leakage.

**Alternatives considered**:

- Shared profile, multiple targets — violates spec.
- Remote browser allocator — out of scope for local supervisor v1.

## 5. Resource metrics

**Decision**: `github.com/shirou/gopsutil/v4/process` to walk from `owner_pid` and `browser_pid`, aggregate CPU % and RSS for each instance row.

**Rationale**: FR-004a; portable across Linux/WSL; no custom `/proc` parsing in application code.

**Alternatives considered**:

- `ps` subprocess parsing — brittle, slower.
- Chrome DevTools Protocol only — does not include Go worker RSS/CPU.

**Unavailable metrics**: If any expected PID is missing, show `unavailable` for that field and schedule registry prune on next locked write.

## 6. `status` live view

**Decision**: Ticker every **2 seconds**; redraw table to stdout (ANSI clear screen when TTY, else newline-separated snapshots).

**Rationale**: FR-005, SC-002; simple implementation without TUI framework in v1.

**Alternatives considered**:

- `bubbletea` TUI — nicer UX but extra dependency and scope.
- One-shot `status` — violates FR-005.

## 7. Instance IDs

**Decision**: Opaque URL-safe random IDs (e.g. UUID v4 or `crypto/rand` base32), 8–16 chars display optional suffix for readability in plan/tasks.

**Rationale**: FR-002; copy/paste at stop prompt; no leaking sequence information.

## 8. State directory layout

**Decision**:

| Path | Purpose |
|------|---------|
| `$XDG_STATE_HOME/supervisor/instances.json` | Registry |
| `$XDG_STATE_HOME/supervisor/logs/<id>.log` | Worker stdout/stderr |
| `$XDG_DATA_HOME/supervisor/profiles/<id>/` | Chrome user data |

Fallback when XDG unset: `~/.local/state` and `~/.local/share` per XDG defaults.

## 9. Testing without casino sites

**Decision**: Integration tests use headless Chrome via chromedp; unit tests mock registry JSON and metrics with fake PID trees where possible.

**Rationale**: Constitution delivery workflow; aligns with FR-010 blank page scope.

## 10. Platform detach semantics

**Decision**: **Linux and WSL2 only** for v1 (FR-014). Detach via `Setsid` and ignore SIGHUP in worker; no macOS/Windows implementation in this feature slice.

**Rationale**: Clarified platform scope; avoids partial cross-platform `SysProcAttr` behavior.

## 11. Headed vs headless on `start`

**Decision**: Mutually exclusive Cobra bool flags `--headed` and `--headless`; **default headed** when neither is set; reject both set with usage exit `2` without registry write (FR-001d). Worker receives the mode and sets chromedp allocator `Headless` accordingly.

**Rationale**: Operator-visible control for manual vs automated runs; tests use `--headless` per constitution.

**Alternatives considered**:

- Headless-only default — rejected in clarification (default headed).
- Single `--headless` with default false — equivalent; two explicit flags chosen for clarity.

## 12. Stop and reconciliation semantics

**Decision**: `stop` unknown ID and already-stopped both exit `0` with distinct messages; empty prompt exit `0` (FR-006a, FR-007a/b). Reconciliation on status/stop: 60s `starting` timeout (FR-013); owner-dead/Chrome-alive → kill Chrome tree (FR-009a); Chrome-dead/owner-alive → kill owner (FR-009b).

**Rationale**: Operator-friendly CLI; clear scriptability without treating benign cases as errors.

## Amendment — formerly `specs/002-status-stop-cli`

- **Formerly**: `specs/002-status-stop-cli`
- **Folded**: 2026-12-01

### Research: Status and Stop CLI Behavior (002)

**Date**: 2026-11-09

#### R1 — Default status: one-shot vs follow flag

**Decision**: Add Cobra boolean flag `--follow` with shorthand `-f`, default `false`. When false, call `renderStatus` once and return. When true, run the existing ticker + signal loop.

**Rationale**: Matches FR-001/FR-002; minimal API surface (no `--once` redundant with default).

**Alternatives considered**:

- `status --once` with follow as default — rejected; spec explicitly inverts today’s default.
- Subcommand `status snapshot` — rejected; breaks muscle memory and scripts.

#### R2 — TTY screen clear split

**Decision**: Parameterize `renderStatus(store, clearScreen bool)`. `clearScreen` is `false` for one-shot. For follow, `clearScreen = isTTY(os.Stdout)` before each render (preserves non-TTY piped follow from 001).

**Rationale**: Encodes clarification session 2026-11-09 without duplicating table rendering.

**Alternatives considered**:

- Separate `renderStatusSnapshot` duplicate — rejected (DRY, FR-003 same columns/logic).

#### R3 — Stop positional argument validation

**Decision**: `cobra.ExactArgs(1)` on `stop`; ID from `args[0]` after `strings.TrimSpace`. Whitespace-only ID returns error from `RunE` (usage class).

**Rationale**: FR-004/FR-005/FR-006; Cobra handles arity; matches `start` stdout ID passthrough.

**Alternatives considered**:

- `stop --id` flag — deferred in 001 “future compatibility”; spec requires positional parameter.
- Optional ID with prompt fallback — rejected; FR-005 forbids stdin.

#### R4 — Missing stop ID exit code

**Decision**: Rely on Cobra for missing/extra args → exit `2` (same as `start` headed+headless). Document removal of exit `0` “stop aborted”.

**Rationale**: Assumption in spec aligns with [001 cli contract](./contracts/cli.md) usage-error class.

**Alternatives considered**: Custom exit `1` — rejected; inconsistent with existing CLI.

#### R5 — Integration test migration

**Decision**: `stopID` helper becomes `exec.Command(bin, "stop", id)`; `status_refresh_test` uses `status`, `-f`; add test that bare `status` exits without hang (timeout in test).

**Rationale**: FR-009; prevents regressions on SC-001 and SC-003.

**Alternatives considered**: Keep helper on stdin until phased removal — rejected; spec removes prompt entirely.

#### R6 — Registry / reconciliation on one-shot status

**Decision**: One-shot path still calls `store.Update` + `registry.Apply` inside `renderStatus` (unchanged).

**Rationale**: FR-003 requires same reconciliation logic as follow cycles; one apply per invocation is sufficient for snapshot.

**Alternatives considered**: Skip reconcile on one-shot — rejected; stale rows would diverge from follow view.

## Amendment — formerly `specs/005-start-command-syntax`

- **Formerly**: `specs/005-start-command-syntax`
- **Folded**: 2026-12-01

### Research: Start command syntax

**Feature**: `001-supervisor-cli`  
**Spec**: [spec.md](./spec.md)

#### CLI surface (Cobra)

**Decision**: Operator `start` accepts zero or one positional path and one optional boolean flag `--headless`. Remove `--headed`, `--casino`, and `--session-file` from the operator command. Unknown flags remain Cobra usage errors (exit `2`).

**Rationale**: Matches FR-001 and clarifications. Fewer flags reduce coupling between casino name and command text.

**Alternatives considered**: Keep `--session-file` as hidden alias — rejected in clarification. Keep `--casino` when file lacks `casino` — rejected; casino is only in the file.

#### Positional path and arity

**Decision**: `cobra.MaximumNArgs(1)` on `start`. Session path is `args[0]` when `len(args)==1`. Omitted path is a blank start. More than one positional argument is a usage error.

**Rationale**: Spec allows `start --headless <path>` with a single positional; Cobra parses flags before args.

**Alternatives considered**: Optional flag for path only — rejected in clarification.

#### Display mode

**Decision**: Drop `--headed`. Default is headed (`useHeadless := headless` where `headless` defaults false). Only `--headless` selects windowless mode.

**Rationale**: FR-006; visible window is default without a redundant flag.

**Alternatives considered**: Mutual exclusion of headed/headless — withdrawn with `--headed`.

#### Help: `--help` vs `-h`

**Decision**: On the `start` command only, clear the shorthand on the default help flag so `-h` is not accepted. `supervisor start --help` uses Cobra help and must not run `RunE` (no instance). `supervisor start -h` fails as an unknown shorthand flag (usage error, exit `2`).

**Rationale**: Clarification session 2026-11-16. Matches FR-007 and SC-003.

**Alternatives considered**: Accept both `-h` and `--help` — rejected. Route all help to `supervisor --help` — rejected.

#### Session file document shape

**Decision**: Extend `internal/session` parsing with required top-level `casino` (string) beside `cookies`. `Parse` (or `ParseFile`) returns casino identifier and cookies. Unknown JSON fields stay errors (`DisallowUnknownFields`). Cookie rules unchanged from feature 004.

**Rationale**: FR-003, FR-005. Casino validation uses existing `casino.Lookup`.

**Alternatives considered**: Keep casino only on CLI — rejected. Infer casino from cookie domain — rejected (constitution: identifier not URL).

#### Start pipeline

**Decision**:

1. If unknown/extra flags (including `--session-file`, `--casino`, `--headed`, `-h`): usage error before preflight.
2. If `len(args)==0`: blank start (no parse, no `casino` on registry row).
3. If `len(args)==1`: `os.Stat` or read via parse; missing path fails before registry (no id, no profile).
4. Parse file; `casino.Lookup`; preflight; registry append with `casino` set from file; spawn worker with hidden `--session-file <path>` unchanged.

**Rationale**: Reuses 004 worker spawn. Operator path may appear on `start` argv; JSON never does (FR-009).

**Alternatives considered**: Pass casino id to worker as a new flag — unnecessary; registry row already has `casino`.

#### Worker

**Decision**: Hidden `supervisor worker run` keeps `--session-file` for the path. Worker continues to read cookies from the file and page from registry `casino` (set by `start`). Remove worker default that forces `onewin` when registry casino is empty but a file is present — casino must come from parse in `start` before registry write.

**Rationale**: Internal contract unchanged for worker argv; operator contract changes only on `start`.

**Alternatives considered**: Positional path on worker — out of scope; not operator-facing.

#### Tests migration

**Decision**: Update `tests/integration/onewin_*` and related usage tests to use `start <path> --headless` and new rejection table (`--session-file`, `--casino`, `--headed`, `-h`). Blank start tests keep `start` and `start --headless` with no args.

**Rationale**: FR-011 ordinary confirmation command line change.

**Alternatives considered**: Dual support in tests for old flags — rejected; old flags must fail per spec.

## Amendment — formerly `specs/011-stop-all-command`

- **Formerly**: `specs/011-stop-all-command`
- **Folded**: 2026-12-01

### Research: Stop All Instances Command

**Feature**: `001-supervisor-cli` | **Date**: 2026-11-22

#### R1: Operator surface (keyword vs subcommand)

**Decision**: Keep `stop` as a single Cobra command with `cobra.ExactArgs(1)`. When the trimmed argument equals the reserved token `all` (case-sensitive), dispatch to bulk teardown; otherwise run existing single-ID stop (FR-008, FR-009).

**Rationale**: Matches operator wording `supervisor stop all` without restructuring the command tree. `logs clear` uses a subcommand because the parent accepts optional instance IDs; `stop` always requires exactly one token, so `all` fits the same arity as an opaque ID.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| `stop` parent + `all` subcommand + `stop <id>` sibling | Forces Cobra reshaping; `stop <id>` today is the default `RunE`, not a child |
| Separate top-level `stop-all` command | Violates spec invocation and splits help |
| Case-insensitive `all` | Spec FR-009 reserves exact `all`; inconsistent with strict ID matching elsewhere |

#### R2: Shared per-instance stop logic

**Decision**: Extract the body of `runStop` into an unexported helper (e.g. `stopInstance(id string) (outcome stopOutcome, err error)`) in `internal/cli/stop.go`. `runStop` branches on `id == stopAllToken` → `runStopAll`, else `stopInstance`. Bulk loop calls `stopInstance` only for IDs in the snapshot.

**Rationale**: FR-001/FR-004 require identical termination, profile removal, registry updates, and stderr lines per ID. Duplicating `store.Update` + `proc.Terminate` blocks would drift from 002/004 behavior.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Shell out to `supervisor stop <id>` N times | Breaks tests, slow, loses shared store |
| Move logic to `internal/registry` | Stop is operator lifecycle; stays in `cli` per 001 layout |

#### R3: Stop target snapshot

**Decision**: First step of `runStopAll`: one `store.Update` that runs `registry.Apply`, then copies `doc.Instances` IDs into a `[]string` snapshot before releasing the lock. Iterate the snapshot in registry sort order (document order). Do not add IDs that appear in the registry only after the snapshot (concurrent `start`).

**Rationale**: Spec entity “Stop target set” and edge case on concurrent CLI. Each `stopInstance` still reconciles on its own `Update` as today.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Re-read full ID list each iteration | Could double-stop or miss spec snapshot rule |
| Stop only `running` | Spec includes `starting` (and live `stopping` if present) |

#### R4: Empty registry messaging

**Decision**: When the snapshot length is zero after the initial `Apply`, print `No instances are running.` on **stderr** and return `nil` (exit `0`). Wording matches `status` one-shot empty (FR-003); stream differs because all other `stop` outcomes use stderr.

**Rationale**: Status prints empty to stdout for table UX; stop family already uses stderr for operational messages (`stopped instance`, `instance not found`, etc.).

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Print to stdout | Inconsistent with single-ID stop |
| Silent success | Fails FR-003 and SC-003 |

#### R5: Bulk summary and exit aggregation

**Decision**: After the loop, always print one summary line on stderr:

```text
stop all: stopped N, skipped M (already stopped or not found)
```

Increment **stopped** on successful live termination; **skipped** on not-found and already-stopped outcomes for snapshot IDs. If any `stopInstance` returns operational `err`, continue the loop, record failed IDs, set `failed` flag; final return `err` (exit `1`) if any failed (FR-005, FR-006). Success when no failures (including all skipped).

**Rationale**: FR-007; mirrors per-ID stderr lines plus aggregate for scripts.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| JSON summary | Out of scope; no spec requirement |
| Exit non-zero when any skipped | Contradicts FR-006 / already-stopped success semantics |

#### R6: Interrupt during bulk stop

**Decision**: Register `signal.Notify` on `os.Interrupt` for the bulk loop only. On first SIGINT: set `interrupted`, break out without starting the next ID; allow in-flight `stopInstance` to finish; print `stop all interrupted: completed K of L` on stderr; return `errors.New(...)` so Cobra exits `1` (general error class). Registry state for completed IDs remains consistent (FR edge case).

**Rationale**: Spec edge case; align with general error for incomplete work; do not cancel `proc.Terminate` mid-flight without a separate spec.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Exit `0` on Ctrl+C (like status follow) | Bulk stop is destructive partial work; spec requires non-zero |
| Immediate `os.Exit` | Can skip registry row removal for in-progress ID |

#### R7: Testing and docs

**Decision**: Add `tests/integration/stop_all_test.go` (empty registry, two instances, help mentions `all`). Grep-update quickstarts that say “stop all” informally to `supervisor stop all` (FR-011): `specs/001-supervisor-cli/quickstart.md`, `specs/001-supervisor-cli/quickstart.md`, and any integration helpers that stop multiple instances sequentially where bulk is intended.

**Rationale**: Constitution Delivery Workflow requires CLI stop coverage; SC-004.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Only unit tests | Lifecycle needs real registry + processes pattern from `stop_lifecycle_test.go` |
| Slow test with 5 instances | Optional tag; quickstart covers manual SC-001 |

#### R8: Operational failure (FR-005)

**Decision**: Bulk stop treats an **operational failure** as non-nil `error` from `stopInstance` (registry I/O after live terminate, or any path single-ID `stop` exits `1`). Not-found and already-stopped return nil error; bulk increments `skipped` only. Loop continues; `RunE` returns error at end if any operational failure occurred.

**Rationale**: Aligns spec FR-005 with testable behavior without inventing new terminate failure modes in this feature.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Exit `1` on first failure | Violates FR-005 continue rule |
| Treat already-stopped as failure | Contradicts FR-004 / 002 exit `0` |
