---
description: "Task list for Supervisor CLI (start, status, stop)"
---

# Tasks: Supervisor CLI (start, status, stop)

**Input**: Design documents from `specs/001-supervisor-cli/`  
**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md  
**Spec revision**: 2026-11-09 (plan refresh: headed/headless, reconciliation, stop exits, `headless` registry field)

**Tests**: Included per constitution delivery workflow (CLI start/status/stop lifecycle must have automated coverage before behavior is complete).

**Organization**: Tasks grouped by user story for independent implementation and validation.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: User story label (US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

Single Go module at repository root per plan.md: `cmd/supervisor/`, `internal/`, `tests/`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Module layout and dependencies

- [X] T001 Create directory tree per plan in `cmd/supervisor/`, `internal/cli/`, `internal/registry/`, `internal/worker/`, `internal/browser/`, `internal/metrics/`, `internal/instance/`, `tests/unit/`, `tests/integration/`
- [X] T002 Add module dependencies in `go.mod`: `github.com/spf13/cobra`, `github.com/chromedp/chromedp`, `github.com/shirou/gopsutil/v4` (Go 1.27.1)
- [X] T003 [P] Create Cobra root command and `main` entry in `cmd/supervisor/main.go` and `internal/cli/root.go` (binary name `supervisor`)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Registry, paths, IDs, browser helpers, hidden worker command shell — **blocks all user stories**

**⚠️ CRITICAL**: No user story work until this phase is complete

- [X] T004 Implement cryptographically random opaque instance ID generation in `internal/instance/id.go` (unique per FR-002; collision re-roll under lock per data-model)
- [X] T005 [P] Implement XDG path resolution (`XDG_STATE_HOME`, `XDG_DATA_HOME`, `HOME` fallback) in `internal/registry/paths.go` for registry, logs, and `profiles/<id>/`
- [X] T006 Implement `Instance` and registry document types in `internal/registry/types.go` matching `contracts/registry-schema.json` (`schema_version` const `1`; `state` enum `starting`|`running`|`stopping`|`stopped`; required fields `id`, `created_at`, `profile_dir`; `owner_pid`/`browser_pid` required when `running`; optional `headless` boolean when launched with `--headless`)
- [X] T007 Implement JSON registry load/save with `flock` exclusive/shared helpers in `internal/registry/registry.go` (short RMW for parallel `start` per FR-012)
- [X] T008 [P] Implement chromedp allocator helpers (isolated `UserDataDir`, `about:blank`, headed vs headless allocator option) and shared **Chrome preflight** (`CHROME_PATH`/discovery) used by `start` before registry write in `internal/browser/chromedp.go`
- [X] T009 Register hidden `worker run --id` command stub in `internal/cli/worker.go` and wire in `internal/cli/root.go` (`Hidden: true`)
- [X] T010 [P] Add unit tests for registry flock and JSON round-trip (including optional `headless` field) in `tests/unit/registry_test.go`

**Checkpoint**: Foundation ready — user story implementation can begin

---

## Phase 3: User Story 1 - Start a supervised browser instance (Priority: P1) 🎯 MVP

**Goal**: `supervisor start` registers an instance, spawns detached worker, prints ID, exits; worker holds chromedp on blank page with isolated profile (FR-001–FR-001d, FR-002, FR-003, FR-011, FR-012).

**Independent Test**: Run `supervisor start --headless` or default headed; receive ID; shell returns; instance appears as `starting` then `running` in registry; quickstart Scenario A.

### Tests for User Story 1

- [X] T011 [P] [US1] Add integration test for `start` registration and detached worker spawn in `tests/integration/start_worker_test.go` (temp `XDG_*` dirs; `--headless`; assert ID stdout and registry `starting`→`running`)
- [X] T034 [P] [US1] Add integration test that `start --headed --headless` exits with Cobra usage error (exit `2`) and leaves registry unchanged in `tests/integration/start_flags_test.go` (FR-001d)
- [X] T039 [P] [US1] Add integration test that `start` exits non-zero with a clear error, prints **no** ID on stdout, and leaves `instances.json` unchanged when preflight fails (e.g. invalid `CHROME_PATH` or missing binary) in `tests/integration/start_launch_failure_test.go` (FR-011, User Story 1 scenario 3; synchronous CLI failure per plan)

### Implementation for User Story 1

- [X] T012 [US1] Implement `start` in `internal/cli/start.go` with mutually exclusive `--headed` and `--headless` booleans per FR-001d (default **headed** when both omitted; both set → exit `2` without registry write; document in Cobra help)
- [X] T013 [US1] Implement start flow in `internal/cli/start.go` per plan **FR-011** ordering: preflight Chrome/dirs with **no** registry write on failure; then flock, allocate `id`, create `profile_dir`, append `starting` with `created_at` RFC3339 and `headless`; detached re-exec `worker run --id` with `Setsid` and log redirection; on worker `Start` failure, re-lock and **remove** the `starting` row (and empty profile dir), exit non-zero **without** printing ID; on successful `Start`, print ID and exit `0`
- [X] T014 [US1] Implement worker chromedp lifecycle in `internal/worker/run.go`: load record by `--id`, launch Chrome with profile and `headless` flag, navigate `about:blank`, flock update `owner_pid` and `browser_pid`, set `state` to `running`; on Chrome launch failure before `running`, flock-remove the `starting` row and exit non-zero (worker log per FR-008)
- [X] T015 [US1] Implement worker signal handling and registry cleanup on exit in `internal/worker/run.go` (SIGTERM tears down browser; remove or reconcile registry per FR-009)
- [X] T016 [US1] Implement reconciliation in `internal/registry/reconcile.go`: 60s `starting` timeout from `created_at` (FR-013); split-brain teardown per FR-009a (owner dead, Chrome alive → remove row, kill Chrome tree for profile) and FR-009b (Chrome dead, owner alive → remove row, kill owner)
- [X] T017 [US1] Print operator-readable start success (ID **only after** successful worker `Start`) and failure messages in `internal/cli/start.go` (FR-008, FR-011); synchronous failure → no ID on stdout and no durable registry row

**Checkpoint**: User Story 1 independently testable via `start` + registry inspection

---

## Phase 4: User Story 2 - Observe running instances and resource usage (Priority: P2)

**Goal**: `supervisor status` lists `starting` and `running` instances, refreshes ~2s, shows per-instance CPU/RAM or `unavailable`; reconciles orphans; reflects concurrent registry changes (FR-004–FR-005a).

**Independent Test**: With instances from US1, run `status`; see states, metrics, live refresh; empty message when none (SC-005); quickstart Scenarios B–C.

### Tests for User Story 2

- [X] T018 [P] [US2] Add unit tests for process-tree CPU/RSS aggregation with fake PIDs or fixtures in `tests/unit/metrics_test.go`
- [X] T019 [P] [US2] Add integration test for live `status` output fields and `starting`/`unavailable` metrics in `tests/integration/status_refresh_test.go`
- [X] T035 [P] [US2] Add integration test that `status` reflects concurrent `start`/`stop` within one refresh without duplicate/stale IDs in `tests/integration/status_concurrent_test.go` (FR-005a)
- [X] T038 [P] [US2] Add integration test that ten `--headless` instances each appear in `status` with CPU/RAM columns and at least one table refresh within 2s per row in `tests/integration/status_ten_instances_test.go` (SC-002; skip or shorten in CI if resource-constrained via build tag `slow`)

### Implementation for User Story 2

- [X] T020 [P] [US2] Implement owner + Chrome tree PID collection and CPU/RSS sum in `internal/metrics/gopsutil.go` (exclude other instances per FR-004a)
- [X] T021 [US2] Implement `status` command with 2s ticker table render in `internal/cli/status.go` (TTY clear vs plain output per research.md; locked registry read each refresh per FR-005a)
- [X] T022 [US2] List `starting` instances with CPU/RAM `unavailable` until `running` in `internal/cli/status.go` (FR-004b)
- [X] T023 [US2] Call `internal/registry/reconcile.go` on each refresh in `internal/cli/status.go` (dead PIDs, 60s timeout, FR-009a/b; visible within one refresh cycle)
- [X] T024 [US2] Implement empty-state plain-language message in `internal/cli/status.go` (SC-005, FR-008)

**Checkpoint**: User Stories 1 and 2 work independently

---

## Phase 5: User Story 3 - Stop a supervised instance (Priority: P3)

**Goal**: Interactive `stop` prompts for ID, terminates worker/Chrome tree, updates registry; distinct messages for not-found vs already-stopped; all non-abort outcomes exit `0` (FR-006–FR-008, FR-006a, FR-007a, FR-007b).

**Independent Test**: Start instance, `stop` with valid ID; instance gone from `status`; unknown ID exits `0` with not-found message; stale registry row exits `0` already-stopped; empty prompt exits `0`; quickstart Scenario D.

### Tests for User Story 3

- [X] T025 [P] [US3] Add integration test for stop success, not-found (exit `0`), already-stopped (exit `0`), empty-input abort (exit `0`), and that `stop` triggers global registry reconcile (stale `starting` >60s pruned) in `tests/integration/stop_lifecycle_test.go`

### Implementation for User Story 3

- [X] T026 [US3] Implement interactive ID prompt in `internal/cli/stop.go`; empty/cancel abort exits `0` with no termination (FR-006a, User Story 3 scenario 4)
- [X] T027 [US3] Implement stop by ID in `internal/cli/stop.go`: after prompt with non-empty ID, run `internal/registry/reconcile.go` under flock before lookup (FR-013, FR-009a/b; same entry points as plan); then flock lookup, SIGTERM process group for `owner_pid`/Chrome subtree, fallback SIGKILL timeout, registry removal (FR-006, FR-007, FR-009)
- [X] T028 [US3] Implement not-found (no registry row, exit `0`, distinct message) vs already-stopped (row exists, processes gone, exit `0`, prune row, distinct message) in `internal/cli/stop.go` (FR-007a, FR-007b)

**Checkpoint**: Full start → status → stop lifecycle complete

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Contract alignment, concurrency, docs, constitution test gate

- [X] T029 [P] Verify `specs/001-supervisor-cli/contracts/cli.md` and `contracts/registry-schema.json` match implemented behavior (`--headed`/`--headless`, exit codes, `headless` field); adjust docs only if drift found
- [X] T030 [P] Add parallel `start` registry safety integration test in `tests/integration/registry_concurrent_test.go` (FR-012, SC-007)
- [X] T031 Add end-to-end integration test covering start → status → stop in `tests/integration/start_status_stop_test.go` per constitution delivery workflow
- [X] T036 [P] Add integration test for FR-009a orphan teardown (dead owner, live Chrome) in `tests/integration/reconcile_orphans_test.go`
- [X] T037 [P] Add integration test for FR-009b (dead Chrome, live owner) in `tests/integration/reconcile_owner_orphan_test.go`
- [X] T032 [P] Confirm `specs/001-supervisor-cli/quickstart.md` Scenarios A–H and B2 (FR-011) match built CLI (flags, stop exits, timeout G, split-brain H)
- [ ] T033 Run quickstart Scenarios A–H manually or via scripted smoke against built `cmd/supervisor` binary on Linux/WSL2 (FR-014); include optional manual SC-002 check (10 running instances, `status` refresh ≥1/2s) when `status_ten_instances_test.go` is skipped in CI

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1** → **Phase 2** → **Phase 3 (US1)** → **Phase 4 (US2)** → **Phase 5 (US3)** → **Phase 6**
- US2/US3 depend on foundational registry/worker types; US2 benefits from US1 for realistic integration tests but metrics unit tests can proceed after Phase 2

### User Story Dependencies

- **US1 (P1)**: After Phase 2 — MVP
- **US2 (P2)**: After Phase 2; full integration needs US1 worker PIDs
- **US3 (P3)**: After Phase 2; full integration needs US1 running instances

### Parallel Opportunities

- Phase 1: T003 parallel with T002 after T001
- Phase 2: T005, T008, T010 parallel with T004/T006 after T001 layout
- US1: T011, T034, T039 parallel after T012 stub
- US2: T018, T020, T035, T038 parallel; T019 after T021–T023
- US3: T025 after T028 stub
- Phase 6: T029, T030, T032, T036, T037 parallel

### Parallel Example: User Story 1

```bash
# After T013–T014 land, in parallel:
# T011 start_worker_test.go
# T034 start_flags_test.go
# T016 reconcile.go (shared with US2)
```

---

## Implementation Strategy

### MVP First (User Story 1 only)

1. Complete Phase 1–2  
2. Complete Phase 3 (US1)  
3. **STOP and VALIDATE**: `go test ./tests/integration/... -run Start` and quickstart Scenario A  

### Incremental Delivery

1. Foundation → US1 (start/worker) → demo ID + background browser  
2. US2 (`status`) → demo monitoring  
3. US3 (`stop`) → full lifecycle  
4. Phase 6 polish and concurrent registry hardening  

### Suggested MVP Scope

**User Story 1 only** — `start` + hidden `worker` + registry + `reconcile.go` (FR-009a/b and 60s timeout in T016).

---

## Notes

- Platform v1: Linux and WSL2 only (FR-014); use `Setsid` detach on Linux  
- No v1 instance cap (FR-011)  
- Default operator mode: headed; CI prefers `--headless` (FR-010)  
- Task traceability: cite spec IDs in commit messages when completing tasks

## Amendment — formerly `specs/002-status-stop-cli`

- **Formerly**: `specs/002-status-stop-cli`
- **Folded**: 2026-12-01

---
description: "Task list for status/stop CLI behavior (002)"
---

### Tasks: Status and Stop CLI Behavior

**Input**: Design documents from `specs/001-supervisor-cli/`  
**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/cli.md](./contracts/cli.md)

**Organization**: By user story (US1 one-shot status, US2 follow, US3 stop by ID). FR-009 requires integration test updates.

#### Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no unfinished dependencies)
- **[Story]**: US1, US2, or US3

#### Path Conventions

Single Go module at repository root: `internal/cli/`, `tests/integration/`, `cmd/supervisor/`.

---

#### Phase 1: Setup (Shared Infrastructure)

**Purpose**: Align implementer with v2 contract before code changes

- [x] T001 Review operator deltas in specs/001-supervisor-cli/contracts/cli.md and decisions in specs/001-supervisor-cli/research.md (exit `2` for stop usage; `renderStatus(clearScreen)` split)

---

#### Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared status rendering hook for US1 and US2

**⚠️ CRITICAL**: Complete before user story work on `status`

- [x] T002 Add `clearScreen bool` to `renderStatus` in internal/cli/status.go; emit ANSI full-screen clear only when `clearScreen && isTTY(os.Stdout)` per clarification 2026-11-09 and research R2

**Checkpoint**: US1 and US2 can proceed on `status.go`

---

#### Phase 3: User Story 1 — Snapshot instance status (Priority: P1) 🎯 MVP

**Goal**: Default `supervisor status` prints one reconciled table (or empty message) and exits without clearing the screen (FR-001, FR-003).

**Independent Test**: `./supervisor status` returns within seconds with no Ctrl+C; output lists instances or `No instances are running.`

##### Tests for User Story 1 (FR-009)

- [x] T003 [P] [US1] Simplify `runStatusOnce` in tests/integration/status_refresh_test.go to run `status` without SIGINT/kill wait (one-shot should exit on its own)
- [x] T004 [P] [US1] Add `TestStatusOneShotExitsImmediately` in tests/integration/status_oneshot_test.go asserting `status` completes within 5s and exit code `0` (SC-001)

##### Implementation for User Story 1

- [x] T005 [US1] Change default `runStatus` path in internal/cli/status.go to call `renderStatus(store, false)` once and return `nil` (no ticker/signals on default path) (FR-001)
- [x] T006 [US1] Update status `Short` help in internal/cli/status.go to describe default snapshot behavior (FR-008)

**Checkpoint**: `go test ./tests/integration/... -run StatusEmptyAndStarting` passes with one-shot `status`; MVP shippable for scripting

---

#### Phase 4: User Story 2 — Live status monitoring (Priority: P2)

**Goal**: `supervisor status --follow` / `-f` preserves ~2s refresh loop with TTY clear between cycles (FR-002).

**Independent Test**: `./supervisor status -f` until Ctrl+C → exit `0`; table refreshes ~every 2s.

##### Tests for User Story 2 (FR-009)

- [x] T007 [US2] Update follow-loop coverage in tests/integration/status_refresh_test.go to invoke `status` with `-f` (or `--follow`) where SIGINT and refresh behavior is asserted

##### Implementation for User Story 2

- [x] T008 [US2] Register `BoolP("follow", "f", false, ...)` on the status command in internal/cli/status.go (FR-002, research R1)
- [x] T009 [US2] When follow is true, run existing signal+ticker loop in internal/cli/status.go calling `renderStatus(store, isTTY(os.Stdout))` each cycle (FR-002, FR-003)
- [x] T010 [P] [US2] Extend status `Long` help in internal/cli/status.go to document `--follow` / `-f` (FR-008)

**Checkpoint**: Follow mode matches pre-change monitoring; one-shot default unchanged

---

#### Phase 5: User Story 3 — Stop by instance ID (Priority: P1)

**Goal**: `supervisor stop <instance-id>` only; no stdin; missing/extra args → usage exit `2` (FR-004–FR-006); preserve not-found/already-stopped/stop failure semantics (FR-007).

**Independent Test**: `stop <id>` tears down instance; `stop` alone exits `2`; unknown ID still exit `0` with not-found message.

##### Tests for User Story 3 (FR-009)

- [x] T011 [P] [US3] Change `stopID` in tests/integration/start_worker_test.go to `exec.Command(bin, "stop", id)` with no `Stdin`
- [x] T012 [US3] Update `TestStopLifecycleMessages` in tests/integration/stop_lifecycle_test.go: require argv ID, assert missing-arg exit `2`, remove empty-stdin/`stop aborted` cases; keep not-found and already-stopped cases with argv

##### Implementation for User Story 3

- [x] T013 [US3] Set `Use: "stop <instance-id>"`, `Args: cobra.ExactArgs(1)`, wire `id := strings.TrimSpace(args[0])` in internal/cli/stop.go; remove bufio stdin prompt and abort branches (FR-004, FR-005, research R3)
- [x] T014 [US3] Return usage-class error when trimmed ID is empty in internal/cli/stop.go (FR-006; data-model: exactly one non-blank `instance_id`)
- [x] T015 [US3] Update stop `Short`/`Long` help in internal/cli/stop.go for required positional ID; remove interactive prompting text (FR-008)

**Checkpoint**: `TestStartStatusStop` and `TestStopLifecycleMessages` pass; all cleanups use `stop <id>`

---

#### Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: FR-009 sweep and constitution test gate

- [x] T016 [P] Grep `tests/integration` for `exec.Command(bin, "stop")` without instance ID and update callers (e.g. tests/integration/status_concurrent_test.go, status_ten_instances_test.go via `stopID`)
- [x] T017 Run `go test ./...` from repository root and fix any remaining failures (constitution Delivery Workflow)
- [x] T018 [P] Walk through specs/001-supervisor-cli/quickstart.md scenarios and confirm outcomes match SC-001–SC-005

---

#### Dependencies & Execution Order

##### Phase Dependencies

- **Phase 1** → **Phase 2** → **US1 (Phase 3)** → **US2 (Phase 4)** requires T002 + US1 default path (T005) before follow flag (T008) is wired cleanly
- **US3 (Phase 5)** can start after Phase 2 in parallel with US1/US2 (different file: internal/cli/stop.go)
- **Polish** after US1–US3

##### User Story Dependencies

| Story | Depends on | Independent test |
|-------|------------|------------------|
| US1 | T002 | One-shot `status` |
| US2 | T002, T005–T009 | `status -f` + SIGINT |
| US3 | None (stop.go only) | `stop <id>` / usage error |

##### Parallel Opportunities

```bash
### After T002, parallel tracks:
### Track A: T005–T010 (status.go + status tests)
### Track B: T011–T015 (stop.go + stop tests)

### Within US1 after T005:
### T003 + T004 in parallel (different test files)
```

---

#### Parallel Example: User Story 3

```text
T011 stopID helper in tests/integration/start_worker_test.go
T012 stop_lifecycle_test.go (after T013 if tests run against new binary — implement T013–T014 first, then T011–T012)
```

Recommended order for US3: T013 → T014 → T015 → T011 → T012 (or T011 immediately after T013).

---

#### Implementation Strategy

##### MVP First (User Story 1)

1. T001 → T002 → T005–T006 → T003–T004  
2. Validate: `./supervisor status` snapshot + integration tests  
3. Optional early ship before follow/stop if only scripting status needed (not recommended — stop still prompts until US3)

##### Incremental Delivery

1. US1: scriptable status  
2. US2: operator monitoring  
3. US3: scriptable stop  
4. Polish: full suite green + quickstart

##### Suggested merge order

US1 + US3 (both P1) → US2 → Polish

---

#### Notes

- Cite spec IDs in commit messages (e.g. FR-001, User Story 1).
- Do not change registry schema, `start`, or `worker` (spec assumptions).
- Total tasks: **18** (Setup 1, Foundational 1, US1 4, US2 4, US3 5, Polish 3).

#### Phase 7: Convergence

- [x] T019 Update slow integration test in tests/integration/status_ten_instances_test.go to use `status --follow` and assert at least one full refresh within a 2s window with ten instances per SC-002 (partial)
- [x] T020 Set `Args: cobra.NoArgs` on the status command in internal/cli/status.go and extend integration or CLI tests so extra positional args yield usage exit `2`, per specs/001-supervisor-cli/data-model.md and contracts/cli.md (partial)

## Amendment — formerly `specs/005-start-command-syntax`

- **Formerly**: `specs/005-start-command-syntax`
- **Folded**: 2026-12-01

---
description: "Task list for start command syntax (positional session path, casino in file)"
---

### Tasks: Start command syntax

**Input**: Design documents from `specs/001-supervisor-cli/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/](./contracts/), [quickstart.md](./quickstart.md)

**Tests**: The specification requires the ordinary confirmation in the default test run (`start <path> --headless`, then `status`, `screenshot`, `stop` against a local stand-in). Per [plan.md](./plan.md) Testing: SC-003 visible window is validated manually in quickstart (T017); default `go test` uses registry `headless` as the automated proxy (T004, T008). Test tasks below are written first and are expected to fail until the implementation task for that story is done.

**Organization**: Tasks are grouped by user story so each story can be implemented and tested on its own.

#### Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)
- Include exact file paths in descriptions

#### Path Conventions

- Product code: `cmd/supervisor/`, `internal/cli/`, `internal/worker/`, `internal/session/`, `internal/registry/`, `internal/casino/`
- Tests: `tests/unit/`, `tests/integration/` using `supervisorBin`, `isolatedEnv`, `requireChrome`, and `writeSession` from `tests/integration/`

#### Phase 1: Setup (Shared Infrastructure)

**Purpose**: No new dependencies. Confirm the module is unchanged.

- [X] T001 Leave `go.mod` on module `github.com/cloudpayout/supervisor` and Go 1.27.1 with no new requirement.

---

#### Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Session file shape with required `casino`. No user story starts until parse rules are decided and unit-tested.

- [X] T002 [P] Extend `tests/unit/session_file_test.go` for `internal/session/file.go`. Top-level `casino` is required when parsing a file for `start`. `cookies` length is at least 1. Missing, empty, or unknown `casino` values fail. `Onewin` and `1win.com` fail. Cookie rules from feature 004 stay unchanged. Unknown top-level fields fail. `value` is never echoed in errors.

**Checkpoint**: Unit tests describe the parser contract before `start` changes.

---

#### Phase 3: User Story 1 - Start from a session file that names the casino (Priority: P1) 🎯 MVP

**Goal**: `start <path>` applies cookies and opens the registered page for the file's `casino`. `start` with no path stays a blank page. Removed flags `--session-file`, `--casino`, and `--headed` are usage errors.

**Independent Test**: Stand-in on `127.0.0.1` shows `balance` when the file has `"casino": "onewin"` and the expected cookie. `start <path> --headless` succeeds. Files without the cookie withhold `balance`. No live casino.

##### Tests for User Story 1

- [X] T003 [P] [US1] Rewrite `tests/integration/onewin_usage_test.go` without Chrome. `start --session-file <file>`, `start --session-file=<file>`, `start --casino onewin <file>`, `start --casino Onewin <file>`, `start --headed <file>`, `start <file> extra`, and `start --casino onewin` exit `2` with no instance id. `start <missing>` exits non-zero with no id and no profile. `start <file>` with no `casino` field or bad `casino` exits non-zero with no id. Cookie value never appears in output.
- [X] T004 [P] [US1] Update `tests/integration/onewin_start_test.go` before `internal/cli/start.go` changes. Session fixtures include `"casino": "onewin"`. Use `start <temp> --headless` instead of `--casino` and `--session-file`. Expect balance shown and withheld cases, two-cookie case, blank `start` and `start --headless` with no path unchanged. Run the stand-in twice for the same file: `start <temp> --headless` and `start --headless <temp>` must each show `balance` (FR-001 flag order). After `start <temp>` without `--headless`, read the registry and assert `headless` is unset or false on that row (headed default). Registry row has `casino` `onewin` when a path was passed and omits `casino` on blank start. Update `tests/integration/onewin_helpers_test.go` `writeSession` default body to include `"casino": "onewin"` when callers rely on it.

##### Implementation for User Story 1

- [X] T005 [US1] Implement `internal/session/file.go` to satisfy `tests/unit/session_file_test.go`. Export parse result with casino identifier and cookies. Validate `casino` through `internal/casino.Lookup`. Do not log or store cookie `value`.
- [X] T006 [US1] In `internal/cli/start.go`, implement the full operator `start` surface in one pass (includes US2 help and display behavior; do not defer). Zero or one positional path. Remove flags `--casino`, `--session-file`, and `--headed`; keep `--headless` only; `useHeadless := headless`. Clear the shorthand `h` on the default help flag so `start -h` is an unknown shorthand usage error. Set `Short`, `Long`, and flag usage per `specs/001-supervisor-cli/contracts/cli.md`. On path present: parse file before preflight, set registry `casino` from file, spawn `worker run --id <id> [--headless] --session-file <path>`. On no path: blank start unchanged. Extra positionals exit `2` with no row. Legacy flags absent from Cobra → unknown-flag usage errors.
- [X] T007 [US1] In `internal/worker/run.go` `openTarget`, when `sessionFile` is non-empty, require `casinoID` from the registry instance only. Remove the fallback that sets `casinoID` to `onewin` when empty. Keep `about:blank` when `sessionFile` is empty.

**Checkpoint**: `start <path> --headless` opens the stand-in. Blank `start` still works. Legacy flags fail.

---

#### Phase 4: User Story 2 - Open a visible window unless headless is requested (Priority: P2)

**Goal**: Default headed when `--headless` is omitted. `--headed` and `--session-file` are refused. `start --headless <path>` matches `start <path> --headless`. `--help` prints help without starting; `-h` is usage error.

**Independent Test**: In `go test`, registry `headless` is unset or false for `start` and `start <path>` without `--headless`, and true when `--headless` is passed (T004, T008). A visible Chrome window for headed starts is validated manually in quickstart [Headed default](./quickstart.md#headed-default-manual-not-in-default-go-test) (T017), not gated on CI. `start --session-file <path>`, `start --headed <path>`, and `start -h` exit `2` with no id. `start --help` exits `0` with no instance.

##### Tests for User Story 2

- [X] T008 [P] [US2] Update `tests/integration/start_flags_test.go`. Remove mutual `--headed`/`--headless` test. Add `start --headed <file>` exit `2`. With Chrome: `start` with no args leaves registry `headless` unset or false; `start --headless` with no args sets `headless` true on the row (extends `tests/integration/start_worker_test.go` patterns). With a minimal valid session file (includes `"casino": "onewin"` and one cookie), `start <file>` without `--headless` leaves `headless` unset or false; `start <file> --headless` sets `headless` true (SC-003 automated proxy for visible window). Actual window visibility is manual per quickstart, not asserted in this test.
- [X] T009 [P] [US2] Add `tests/integration/start_help_test.go` without Chrome. `start --help` and `start <file> --help` exit `0`, print help, and create no registry row. `start -h` exits `2` with no id. Help text does not contain `--session-file`, `--headed`, or `--casino`, and mentions positional path and blank start.

##### Implementation for User Story 2

- [X] T010 [US2] No separate code task: `internal/cli/start.go` behavior for FR-006 and FR-007 is delivered in T006. Run `go test` for `start_flags_test.go` and `start_help_test.go` after T006; fix only if those tests fail.

**Checkpoint**: Display mode and help match FR-006 and FR-007.

---

#### Phase 5: User Story 3 - Keep the rest of the run (Priority: P3)

**Goal**: After positional `start`, `status`, `screenshot`, and `stop` behave as in features 002–004. Cookie secrets stay out of logs and registry. Session path may appear on `start` argv as the positional argument.

**Independent Test**: After `start <path> --headless`, run `status`, `screenshot`, `stop`; profile removed. Secrets test passes with updated command line.

##### Tests for User Story 3

- [X] T011 [P] [US3] Update `tests/integration/onewin_stop_test.go` to use `start <path> --headless` instead of `--casino` and `--session-file`.
- [X] T012 [P] [US3] Update `tests/integration/onewin_secrets_test.go` to use `start <path> --headless`. Expect the positional path may appear on the `start` process command line but not `--session-file` on operator `start`. Generated cookie value still absent from worker log, registry, and screenshot name.
- [X] T013 [P] [US3] Update `tests/integration/onewin_screenshot_test.go` if it invokes `start` with legacy flags; use `start <path> --headless`.

##### Implementation for User Story 3

- [X] T014 [US3] In `internal/cli/start.go` and `internal/worker/run.go`, confirm errors for bad files and failed cookie set still omit cookie `value`. No change to `internal/cli/screenshot.go`, `internal/cli/stop.go`, or `internal/cli/status.go` unless a test proves a regression. Re-run `tests/integration/onewin_stop_test.go` (covers `status` after positional `start`) to confirm FR-010 list/capture/stop path still passes.

**Checkpoint**: Full ordinary confirmation in `go test ./...` passes per [quickstart.md](./quickstart.md).

---

#### Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Spec trace, docs in code, default test run.

- [X] T015 [P] Add spec citations in `internal/cli/start.go` and `internal/session/file.go` comments referencing `specs/001-supervisor-cli` scenarios (constitution I).
- [X] T016 Run `go test ./...` from the repository root and fix any remaining tests that still call `start` with `--casino` or `--session-file` (for example `tests/integration/onewin_start_test.go` blank-start section, `tests/integration/registry_concurrent_test.go`, `tests/integration/status_concurrent_test.go`).
- [X] T017 Validate [quickstart.md](./quickstart.md) manually: usage table, blank start, help, ordinary confirmation, and [Headed default](./quickstart.md#headed-default-manual-not-in-default-go-test)—confirm a visible Chrome window for `supervisor start <session-file>` (no `--headless`) against the stand-in or a throwaway file; confirm `start <path> --headless` does not show a window (FR-006 / SC-003).

---

#### Dependencies & Execution Order

##### Phase Dependencies

- **Phase 1**: Start immediately.
- **Phase 2**: After Phase 1; blocks all user stories.
- **Phase 3 (US1)**: After Phase 2; MVP.
- **Phase 4 (US2)**: After T006 (`start.go` includes FR-006/FR-007); T010 is test verification only.
- **Phase 5 (US3)**: After US1; test updates can run in parallel once US1 passes.
- **Phase 6**: After US1–US3.

##### User Story Dependencies

- **US1 (P1)**: Depends on Phase 2 parser tests and T005.
- **US2 (P2)**: Depends on US1 `start.go` rework.
- **US3 (P3)**: Depends on US1 command shape; no new product code except verification.

##### Parallel Opportunities

- T002 with T001.
- T003, T004 in parallel after T002.
- T008, T009 parallel after T006.
- T011, T012, T013 parallel after US1.
- T015 parallel with T016.

##### Parallel Example: User Story 1

```bash
### Tests first (expect fail):
tests/integration/onewin_usage_test.go
tests/integration/onewin_start_test.go

### Then implementation:
internal/session/file.go
internal/cli/start.go
internal/worker/run.go
```

---

#### Implementation Strategy

##### MVP First (User Story 1)

1. Complete Phase 1–2.
2. T003–T004 (failing tests).
3. T005–T007.
4. Stop and run stand-in start tests only if needed.

##### Incremental Delivery

1. US1 → positional casino start + blank start.
2. US2 → headless default and help.
3. US3 → full lifecycle and secrets tests updated.
4. Polish → full `go test ./...`.

---

#### Notes

- Hidden worker keeps `--session-file`; only operator `start` changes.
- Feature 004 contracts are amended by `specs/001-supervisor-cli/contracts/`; do not edit 004 task files.
- Do not commit real session files or live-casino screenshots.

---

#### Phase 7: Convergence

- [X] T018 Extend `tests/integration/start_help_test.go` to run `start --headless --help` and `start <file> --headless --help`; each must exit `0`, print help, and leave no registry row per FR-007 (partial)
- [X] T019 Extend `tests/integration/onewin_secrets_test.go` to capture the operator `start` argv (positional session path allowed, no `--session-file` on operator `start`) per FR-009 and T012 (partial)

## Amendment — formerly `specs/011-stop-all-command`

- **Formerly**: `specs/011-stop-all-command`
- **Folded**: 2026-12-01

---
description: "Task list for stop all CLI command"
---

### Tasks: Stop All Instances Command

**Input**: Design documents from `specs/001-supervisor-cli/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/cli.md](./contracts/cli.md), [quickstart.md](./quickstart.md)

**Tests**: Constitution delivery requires CLI `stop` coverage. Integration tests in `tests/integration/stop_all_test.go` are written in Phase 2 and must fail until `internal/cli/stop.go` implements bulk mode (research R7).

**Organization**: Tasks grouped by user story; Phase 2 adds red integration tests before implementation.

#### Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no unfinished dependencies)
- **[Story]**: US1, US2, US3
- Include exact file paths in descriptions

#### Path Conventions

- Product code: `internal/cli/stop.go`
- Tests: `tests/integration/stop_all_test.go`, `internal/cli/stop_test.go` (unit), `tests/integration/stop_lifecycle_test.go`
- Reserved bulk token: exactly `all` (case-sensitive; FR-009; data-model validation table)

---

#### Phase 1: Setup (Shared Infrastructure)

**Purpose**: Align implementer with v11 contract before code changes.

- [X] T001 Confirm branch `001-supervisor-cli`, feature dir `specs/001-supervisor-cli/`, and review operator deltas in [contracts/cli.md](./contracts/cli.md) and [research.md](./research.md) (keyword dispatch, snapshot, empty branch in `runStopAll`, summary line, SIGINT exit `1`, operational failure R8).

---

#### Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Red integration tests for bulk stop. Do not ship implementation until these exist and fail for missing `stop all` behavior.

- [X] T002 [P] [US1] Add `tests/integration/stop_all_test.go` with `TestStopAllTwoInstances`: start two `--headless` instances in isolated env; run `supervisor stop all` with stdin from `os.DevNull` or pipe (no hang, FR-002); assert exit `0`, stderr contains both `stopped instance <id>` lines, summary `stop all: stopped 2, skipped 0 (already stopped or not found)`, and one-shot `status` shows `No instances are running.` (FR-001, FR-002, FR-004, FR-007; SC-001 proxy with two instances).

- [X] T003 [P] [US2] In `tests/integration/stop_all_test.go`, add `TestStopAllEmptyRegistry`: fresh state; `stop all` exits `0` within 3 seconds; stderr contains `No instances are running.` (FR-003, SC-002).

- [X] T004 [P] [US2] In `tests/integration/stop_all_test.go`, add `TestStopAllEmptyRegistryRepeated`: run `stop all` ten consecutive times on empty state; every run exits `0` with `No instances are running.` and identical registry JSON (SC-003).

- [X] T005 [P] [US2] In `tests/integration/stop_all_test.go`, add `TestStopAllAllStaleRows`: seed registry with dead-PID rows per pattern in `tests/integration/stop_lifecycle_test.go`; run `stop all`; exit `0`; stderr contains `instance already stopped:` lines; summary shows `skipped` ≥1 and `stopped` 0; one-shot `status` empty (User Story 2 scenario 2, FR-004).

- [X] T006 [P] [US3] In `tests/integration/stop_all_test.go`, add `TestStopHelpDocumentsAll`: `supervisor stop --help` mentions `all` and `<instance-id>`; does not mention interactive prompt (FR-010, SC-005).

- [X] T007 [P] [US1] In `tests/integration/stop_all_test.go`, add `TestStopAllUsageErrors`: `supervisor stop` (no args) exit `2`; `supervisor stop all extra` exit `2` (Cobra `ExactArgs(1)` receives `all` and `extra`); reserved token `All` → `instance not found: All` when no such row (FR-009, [contracts/cli.md](./contracts/cli.md) extra positionals).

- [X] T008 [P] [US3] Ensure `go test ./tests/integration/... -run StopLifecycle -count=1` passes before refactor; re-run after T013 and T019 to confirm single-ID contract (FR-008).

- [X] T009 [P] [US1] In `tests/integration/stop_all_test.go`, add `TestStopAllFiveInstances` with build tag `slow`: start five `--headless` instances; one `stop all`; assert all removed from status within 60s (SC-001). Default `go test ./...` excludes `slow`; quickstart Scenario 5 covers manual path.

- [X] T010 [P] [US1] In `tests/integration/stop_all_test.go`, add `TestStopAllOperationalFailureContinues`: start two `--headless` instances; implement bulk so `stopInstance` returns error when post-terminate `store.Update` fails; test uses read-only registry file or injected fault after first ID succeeds—second ID attempted, exit `1`, first ID remains removed from registry (FR-005, research R8). If injection is impractical in integration, add `internal/cli/stop_test.go` `TestRunStopAllAggregatesStopInstanceErrors` that drives `runStopAll` via a test hook or documents same loop semantics.

- [X] T011 [P] [US1] In `tests/integration/stop_all_test.go`, add `TestStopAllSIGINT`: start two `--headless` instances; run `stop all` and send `SIGINT` while command runs; assert exit `1`, interrupted summary on stderr, at least one instance fully stopped in registry (spec interrupt edge case; must not `t.Skip` in default integration run).

**Checkpoint**: `go test ./tests/integration/... -run 'StopAll' -v` fails on missing bulk implementation; `StopLifecycle` still passes.

---

#### Phase 3: User Story 1 - Tear down every tracked instance (Priority: P1) 🎯 MVP

**Goal**: `supervisor stop all` stops every snapshotted registry ID using shared per-instance logic; summary and per-ID stderr; continue on operational failure (FR-001, FR-004–FR-007).

**Independent Test**: T002, T007 pass; T010 passes after error plumbing.

##### Implementation for User Story 1

- [X] T012 [US1] Refactor `internal/cli/stop.go`: extract `stopInstance(id string) (outcome stopOutcome, err error)` with the same `store.Update` → `registry.Apply` → terminate → `browser.RemoveProfile` → row removal and stderr lines as today; return non-nil `err` on paths where single-ID `stop` would exit `1` (research R2, R8, FR-004).

- [X] T013 [US1] Add `const stopAllToken = "all"` and route in `newStopCmd` `RunE`: when `strings.TrimSpace(args[0]) == stopAllToken`, call `runStopAll()`; otherwise call `stopInstance` and map outcome to existing exit behavior (research R1, FR-008).

- [X] T014 [US1] Implement `runStopAll()` in `internal/cli/stop.go`: one `store.Update` with `registry.Apply`, snapshot instance IDs; **if `len(snapshot)==0`**, print `No instances are running.` on stderr and return `nil` (FR-003, merges former T011); else loop `stopInstance` for each ID; increment counters per [data-model.md](./data-model.md); print summary on stderr after loop (FR-007).

- [X] T015 [US1] In `runStopAll`, on non-nil `err` from `stopInstance`, record failure, continue remaining snapshot IDs, return aggregated error at end so exit is `1` (FR-005). On all outcomes skipped or stopped with no errors, return `nil` (FR-006).

**Checkpoint**: T002, T005, T007, T014 path pass. MVP bulk stop + empty + stale complete (T003–T005).

---

#### Phase 4: User Story 3 - Discover the command and preserve single-ID stop (Priority: P2)

**Goal**: Help documents bulk form; single-ID path unchanged.

**Independent Test**: T006, T008 pass.

##### Implementation for User Story 3

- [X] T016 [US3] Update `Use`, `Short`, and `Long` on `newStopCmd()` in `internal/cli/stop.go` to document `stop <instance-id|all>`, reserved token `all`, non-interactive behavior (FR-010).

- [X] T017 [US3] Verify `stopInstance` for IDs other than `all` preserves 002 exit codes and stderr; no stdin (FR-008); run T008 (`StopLifecycle`).

**Checkpoint**: Phase 2 tests green except T009 (`slow`), T010 (until error plumbing), T011 (until SIGINT).

---

#### Phase 5: Polish & Cross-Cutting Concerns

**Purpose**: Interrupt handling, docs, full suite.

- [X] T018 In `runStopAll()` in `internal/cli/stop.go`, register `signal.Notify` on `os.Interrupt`; on SIGINT stop scheduling further IDs, finish current `stopInstance`, print `stop all interrupted: completed K of L` on stderr, return error for exit `1` (research R6).

- [X] T019 [P] Update informal “stop all” wording to `supervisor stop all` in `specs/001-supervisor-cli/quickstart.md` and `specs/001-supervisor-cli/quickstart.md` (FR-011).

- [X] T020 Run `go test ./...` from repository root; full suite green without `-tags=slow` (constitution delivery).

- [X] T021 Run manual scenarios in [quickstart.md](./quickstart.md) including Scenario 5 (`slow` or manual) and Scenario 6 (interrupt).

---

#### Dependencies & Execution Order

##### Phase Dependencies

- **Phase 1**: Start immediately.
- **Phase 2**: After T001; blocks Phases 3–4.
- **Phase 3**: After Phase 2 checkpoint.
- **Phase 4**: Can start after T013 (help) in parallel with T014–T015 tail.
- **Phase 5**: After T014–T017; T011 depends on T018 for SIGINT handling.

##### User Story Dependencies

- **US1 (P1)**: T012–T015.
- **US2 (P2)**: Empty and stale covered in T014 + tests T003–T005 (no separate implementation phase).
- **US3 (P2)**: T016–T017.

##### Parallel Opportunities

- T002–T011 in Phase 2 (same file — apply in order or one PR).
- T009 (`slow`) and T019 in Phase 5.

---

#### Parallel Example: User Story 1

```bash
go test ./tests/integration/... -run TestStopAllTwoInstances -v
go test ./tests/integration/... -tags=slow -run TestStopAllFiveInstances -v
```

---

#### Implementation Strategy

##### MVP First (User Story 1 + US2 behavior)

1. Complete Phase 1–2 (red tests).
2. Complete Phase 3 (T012–T015).
3. **STOP and VALIDATE**: T002, T003, T004, T005, T007 pass.
4. Phase 4–5 for help, SIGINT (T018), T011, T010, docs, suite.

##### Task Count Summary

| Phase | Tasks | Story focus |
|-------|-------|-------------|
| 1 Setup | 1 | — |
| 2 Foundational | 10 | US1–US3 tests |
| 3 US1 | 4 | P1 MVP + empty in T014 |
| 4 US3 | 2 | Help / regression |
| 5 Polish | 4 | SIGINT, docs, suite |
| **Total** | **21** | |

**MVP scope**: Phases 1–3 through **T015** (empty branch in **T014**, not a later phase).

---

#### Notes

- Do not change registry schema, `start`, `worker`, or `logs clear`.
- Log files remain on disk after stop (008 FR-009b).
- Contract reference: [contracts/cli.md](./contracts/cli.md) v11.
- Operational failure definition: [data-model.md](./data-model.md) and research R8.

#### Phase 6: Convergence

- [X] T022 Update `specs/001-supervisor-cli/quickstart.md` Scenario 2 step 1 to say `./supervisor stop all` instead of informal `stop all` per FR-011 (partial)
- [X] T023 Align bulk operational-failure stderr in `internal/cli/stop.go` with [contracts/cli.md](./contracts/cli.md) (per-ID failures must match single-ID stop; remove extra `stop failed:` line or emit only what `stop <id>` would) per FR-005 / data-model operational failure row (partial)
