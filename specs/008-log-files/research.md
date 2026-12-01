# Research: Instance Log Files (008-log-files)

**Date**: 2026-11-21

## 1. Structured line format and parsing

**Decision**: Canonical on-disk line: `{time.RFC3339Nano in UTC} {LEVEL} {message}` with `LEVEL` ∈ `ERROR`, `NOTICE`, `INFO`; single ASCII space separators; message has no `\n`. Parser regex: leading timestamp token, then level token, remainder is message. `ParseLine` returns `(structured bool, entry)`.

**Rationale**: Matches spec clarifications; `RFC3339Nano` satisfies fractional seconds; uppercase levels align with `--level error|notice` flags.

**Alternatives considered**:

- JSON Lines — rejected (operator grep/readability).
- Lowercase levels — rejected (spec locked uppercase).

## 2. Raw stdout/stderr ingest (FR-002b)

**Decision**: Replace direct `worker.Stdout/Stderr = logf` with an `io.Writer` that line-buffers, skips empty lines, applies cookie/session redaction (reuse pattern from integration `assertNoSecret`: scan known secret substrings from session file at worker start if available, else byte passthrough), and writes each line as `INFO` via the structured formatter.

**Rationale**: Parent `start` holds the log file handle briefly; worker reopens log path append-only on run (existing pattern or add worker flag for log path). Structured ingest must live in the worker process for chromedp subprocess output captured inside worker.

**Alternatives considered**:

- Wrap only in `start` for worker binary stdout — insufficient for in-process chromedp logs.
- Leave raw forever — rejected (spec FR-002b).

## 3. Worker diagnostic lines

**Decision**: Add `internal/logfmt` (or `internal/supervisorlog`) used by `worker` and future CLI diagnostics: `Notice`, `Info`, `Error` methods writing to the instance log file (opened once at worker run). Emit `NOTICE` for entry phase transitions (`entering`, `ready`); `ERROR` before teardown on entry failure (message names cause, never cookie values per 007).

**Rationale**: Satisfies FR-003 and SC-006; keeps secrets policy aligned with aviator errors.

**Alternatives considered**:

- Log only via fmt to stderr — would double through ingest as INFO; explicit levels preferred for `--level` and `--recent`.

## 4. `logs` command implementation

**Decision**: New `internal/cli/logs.go` registered in `root.go`. Subcommands/modes:

- `logs <id>` — resolve path via FR-009 (registry `log_path` then canonical fallback); stream file to stdout; optional `--follow` polling every **500ms** (tighter than status 2s for SC-003); optional `--level error|notice` filtering structured lines only; stderr notice when instance not tracked.
- `logs --recent` — scan `layout.LogsDir()` glob `*.log`; build registry ID set; orphaned = file basename without `.log` not in set; sort by `ModTime` desc; cap 50; for each file read backwards or forward-scan for last `ERROR` message; tabwriter columns ID, UTC mtime, error summary (truncate display ~80 runes).

**Rationale**: No new dependencies; mirrors `status` follow + interrupt handling; 500ms poll meets SC-003 without fsnotify.

**Alternatives considered**:

- `fsnotify` — extra complexity and edge cases on WSL2.
- `tail -F` external command — not portable, violates single-binary CLI.

## 5. Log file retention on teardown

**Decision**: Audit `reconcile`, `stop`, `worker` exit paths; remove any `os.Remove` on log paths if present; document that only `browser.RemoveProfile` runs. No code change if already absent (verified: only profiles removed).

**Rationale**: FR-009b.

## 6. Testing strategy

**Decision**:

- **Unit**: `logfmt` parse/format/filter; ingest writer redaction; path resolution helper.
- **Integration**: `tests/integration/logs_test.go` with isolated `XDG_STATE_HOME`; start headless blank instance; assert structured lines in file; `logs <id>` snapshot; `--level error`; follow interrupt; stop/crash simulation removing registry while log remains; `logs --recent`; secrets test mirroring `onewin_secrets_test.go` on log viewer output.

**Rationale**: Constitution default tests without live casino; FR-012 coverage map.

## 7. CLI contract versioning

**Decision**: New contract file `contracts/cli.md` as **008 amendment** atop latest operator CLI doc chain (reference 002/006/007 deltas); document `logs` flags, exit codes, and stderr notice strings.

**Rationale**: Spec Kit contract pattern for this repo.

## Amendment — formerly `specs/010-logs-clear`

- **Formerly**: `specs/010-logs-clear`
- **Folded**: 2026-12-01

### Research: Clear Instance Log Files (`logs clear`)

**Feature**: `008-log-files` | **Date**: 2026-11-22

#### R1: Command surface (subcommand vs root)

**Decision**: Implement `supervisor logs clear` as a **Cobra child** of the existing `logs` command (`cmd.AddCommand` on `newLogsCmd()`). **Remove** the mis-scoped top-level `supervisor clear` from `internal/cli/clear.go` and `root.go` (shipped under 009).

**Rationale**: Spec and clarifications require log cleanup under the logs operator surface; registry reset was the wrong product intent. Subcommands keep `logs --recent` and view flags separate from bulk delete (FR-009).

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Keep root `clear` and add `logs clear` | Conflicts with operator mental model and spec assumptions |
| `logs --clear` flag on parent | Collides with `--recent` / `--level`; FR-009 forbids |

#### R2: Eligibility (active lifecycle skip)

**Decision**: Before delete, `store.View` builds a set of instance IDs where `state ∈ {starting, running, stopping}`. Glob `{LogsDir}/*.log`; for each file, `id := strings.TrimSuffix(base, ".log")`; skip delete if `id` is in the protected set (FR-001a).

**Rationale**: Matches clarified spec; basename matches 008 canonical naming. Rows in other states or absent from registry are eligible (orphans).

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Delete all then recreate running logs | Violates FR-001a; races with workers |
| Protect only `running` | Contradicts clarification session 2026-11-22 |
| Parse `log_path` instead of basename | Orphans and canonical layout use `{id}.log` under `LogsDir` |

#### R3: Confirmation and non-TTY

**Decision**: Reuse the pattern from `internal/cli/clear.go` (009): TTY prompt with eligible/skipped counts; `confirmYes` for `y`/`yes`; `--yes` on the **clear subcommand** for non-TTY; usage error via `fmt.Errorf("… requires --yes when stdin is not a terminal")` and existing `isUsageError` in `root.go`.

**Rationale**: Consistent operator safety across destructive commands; SC-003 alignment.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| New flag name `--force` | Spec documents `--yes` |
| Shared package for confirm | Optional; may inline or move `confirmYes` to `internal/cli/confirm.go` when deleting `clear.go` |

#### R4: Enumeration and delete

**Decision**: `filepath.Glob(layout.LogsDir() + "/*.log")`. Missing directory: treat as zero candidates (spec edge case). Unreadable dir or `Glob` failure: exit `1` without deleting. On confirm, `os.Remove` each eligible path only; **no** `registry.Store.Update`.

**Rationale**: FR-002 forbids registry writes; 008 retention policy unchanged except operator-driven eligible deletes.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| `RemoveAll` on logs dir | Would remove non-`.log` files if added later |
| Truncate instead of unlink | Spec says delete files |

#### R5: Parent `logs` command routing

**Decision**: When `len(args)==1 && args[0]=="clear"`, parent `RunE` must not fire the "instance ID required" path. Prefer registering `clear` as a subcommand so Cobra dispatches `supervisor logs clear` to the child; parent `Use` remains `logs [instance-id]` for the default `RunE` only when no subcommand matches.

**Rationale**: Cobra dispatches subcommands before parent `RunE` when subcommand is registered (standard pattern).

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Special-case `clear` in parent `RunE` | Subcommand is idiomatic and helps `logs clear --help` |

#### R6: Retire 009 integration tests

**Decision**: Remove or replace `tests/integration/clear_test.go` and `internal/cli/clear_test.go` with `logs_clear` tests; remove `clear` from `TestRootHelpIncludesClear` / root help expectations.

**Rationale**: Top-level command removal; avoid false contract tests.

#### R7: Testing strategy

**Decision**:

| Test | Intent |
|------|--------|
| `TestLogsClearYesOrphanAndActive` | Seed orphan + registry row `running` with logs; `logs clear --yes`; orphan gone, active kept; registry unchanged |
| `TestLogsClearNonTTYRequiresYes` | Piped stdin, no flag → exit `2`, no deletes |
| `TestLogsClearDecline` | Unit `confirmYes` (move tests to `logs_clear_test.go` or shared `confirm_test.go`) |
| `TestLogsClearHelp` | Subcommand help lists active skip + `--yes` |
| `TestRootHelpNoClear` | Root help must **not** list top-level `clear` |

Use `isolatedEnv`, `supervisorBin`, fixture registry + log files under `XDG_STATE_HOME/supervisor/logs/`.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| PTY for interactive affirm | Same as 009; `--yes` + unit parser suffice in CI |
