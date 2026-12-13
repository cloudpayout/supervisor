---

description: "Actionable task list for implementing supervisor reload <instance-id> [--force]"
---

# Tasks: Reload Instance Command

**Input**: Design documents from `/specs/031-reload-command/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/reload-cli.md](./contracts/reload-cli.md), [contracts/worker-session-config-socket.md](./contracts/worker-session-config-socket.md)

**Tests**: Automated tests are explicitly required by `spec.md` (`FR-017`, `SC-001`–`SC-008`) and the project Constitution (fast default suite `go test ./...` without launching Chrome; browser E2E tests gated behind `//go:build slow`).

**Organization**: Tasks are grouped by user story so each story can be implemented and tested independently.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (`[US1]`, `[US2]`, `[US3]`)
- Exact repository-relative file paths are included in every task

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm baseline repository health before modifying registry, session, worker, and CLI packages

- [X] T001 Verify baseline fast test suite passes via `go test ./...` from repository root `go.mod`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core registry, runtime session snapshot, worker Unix socket, and worker stdin-handoff primitives that MUST be complete before any user story can be implemented

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T002 [P] Add optional `ReloadedAt *time.Time` (`json:"reloaded_at,omitempty"`) field and `StartingSince() time.Time` helper (returns `*ReloadedAt` when non-nil, else `CreatedAt`) to `registry.Instance` in `internal/registry/types.go`
- [X] T003 Update `registry.Plan` in `internal/registry/reconcile.go` to compute `StateStarting` timeout age using `now.Sub(inst.StartingSince()) > StartingTimeout` (preserving `CreatedAt` for `session info` `date`) (depends on T002)
- [X] T004 [P] Add unit tests for `Instance.StartingSince()` and `registry.Plan` reloading timeout behavior (reloaded row older than 60s from `CreatedAt` but `< 60s` from `ReloadedAt` is not reaped; `> 60s` from `ReloadedAt` is reaped) in `tests/unit/registry_test.go` (depends on T003)
- [X] T005 [P] Create runtime-only `session.Snapshot` (`HasSession bool`, `Casino string`, `Cookies []Cookie`, `Prefs PlayPreferences`, `PageOverride string`), JSON encode/decode (capped at `4 MiB`), validation (`HasSession==true` requires valid `casino.Lookup(Casino)`, `>= 1` cookie with non-empty `Name` and `Value`), and `CookieSecrets()` redaction helper in `internal/session/snapshot.go`
- [X] T006 [P] Add unit tests for `session.Snapshot` round-trip encoding, validation errors (missing casino, unknown casino, empty cookies, empty cookie name/value, payload over `4 MiB`), and `CookieSecrets()` extraction without leaking values in error strings in `tests/unit/session_file_test.go` (depends on T005)
- [X] T007 [P] Add `SessionConfig func() ([]byte, error)` field to `CaptureHandlers`, serve `SESSION_CONFIG\n` (`OK <byte-length>\n<json>` with `1 <= byte-length <= 4 MiB`, `ERR session config unavailable`, `ERR session config failed`, 5s server deadline, no cookie values in errors), and add `ReadSessionConfigResponse(io.Reader)` in `internal/worker/capture.go`
- [X] T008 [P] Add unit tests for `SESSION_CONFIG` socket framing (`OK` valid snapshot, blank snapshot, missing handler `ERR session config unavailable`, handler error sanitization, payload `> 4 MiB` refusal, bad request) in `tests/unit/reload_socket_test.go` (depends on T007)
- [X] T009 Extend `internal/worker/run.go` with `RunOptions` / `RunWithOptions` supporting `SessionStdin bool` (read up to `4 MiB + 1` from `os.Stdin` and close stdin before `logfmt.Open`, mutual exclusion with `SessionFile`, validate `Snapshot.Casino == inst.Casino`, apply `PageOverride` or `SUPERVISOR_PAGE_URL`, register cookie values with `logfmt.Open`), `Reloaded bool` (emit `NOTICE: instance reloaded`), serving `SESSION_CONFIG` from active in-memory snapshot in `ServeCapture`, and PID-guarded `removeOwned(reg, id, os.Getpid())` in defer (delete only when `OwnerPID == 0 || OwnerPID == os.Getpid()`) (depends on T005, T007)
- [X] T010 Add hidden `--session-stdin` and `--reloaded` boolean flags to `supervisor worker run` (mutually exclusive `--session-file` and `--session-stdin`) and wire `worker.RunWithOptions` in `internal/cli/worker.go` (depends on T009)

**Checkpoint**: Foundation ready — `ReloadedAt` reconciliation, `session.Snapshot`, worker `SESSION_CONFIG` socket, and `--session-stdin` / `--reloaded` worker execution are in place and unit-tested.

---

## Phase 3: User Story 1 - Completely restart a running instance to reset memory usage (Priority: P1) 🎯 MVP

**Goal**: Enable operators to run `supervisor reload <instance-id>` to completely tear down a running blank or session-backed browser instance and start a fresh isolated browser session under the exact same `<instance-id>` with preserved startup options, preserved active session configuration (even if the original session file was deleted), and fresh-start RAM baseline.

**Independent Test**: Start a blank headless instance and a stand-in casino/Aviator session instance, inflate browser RAM above startup baseline, delete the original session file, run `supervisor reload <instance-id>`, and verify old owner/Chrome PIDs exit, same `<instance-id>` returns to `running` with preserved options and active session, RAM drops to within 20% of baseline, and a sibling instance remains completely untouched.

### Implementation for User Story 1

- [X] T011 [US1] Implement core reload orchestration in `internal/cli/reload.go`: `newReloadCmd()`, registry reconciliation, browser preflight (`PreflightHeadless` / `Preflight` + `CHROME_PATH` notice), `SESSION_CONFIG` dial with 5s retry budget (retrying only `ENOENT`/`ECONNREFUSED`), atomic `StateStopping` CAS check (verifying `StateRunning` and unchanged `OwnerPID`), full teardown (`proc.Terminate` on `OwnerPID` & `BrowserPID`, `proc.KillByProfile`, `browser.RemoveProfile`, socket unlink), fresh `StateStarting` row registration under same `ID` (`CreatedAt` preserved, `ReloadedAt = &now`, `OwnerPID=0`, `BrowserPID=0`, `LastSeenAt=nil`, `Entry=""`, `Strategy=""`, `ActivityState=""`, all startup options preserved, `browser.EnsureDirs` inside `store.Update`), detached worker launch (`setsid`, `--reloaded`, plus anonymous `os.Pipe()` stdin transfer for `--session-stdin` when `HasSession`), rollback cleanup (`remove` row + `RemoveProfile`) on spawn/pipe error, and printing `<id>\n` to stdout on success
- [X] T012 [US1] Register `newReloadCmd()` on root command in `internal/cli/root.go` (depends on T011)

### Tests for User Story 1

- [X] T013 [P] [US1] Add `//go:build slow` browser E2E tests in `tests/integration/reload_slow_test.go` covering: (a) blank headless instance reload preserves `<id>` and replaces owner/browser PIDs; (b) stand-in casino/Aviator session reload works after deleting the original session file and re-enters Aviator with same cookies/strategy; (c) inflated browser memory drops to within 20% of fresh-start baseline with zero leftover processes from the prior run (`SC-002`); (d) multi-instance isolation where reloading one instance leaves a sibling instance running with unchanged PIDs and zero cross-instance cookie leakage (`SC-006`) (depends on T012)

**Checkpoint**: User Story 1 (MVP) is functional and independently testable — operators can reload blank and session instances under the same ID to reset RAM.

---

## Phase 4: User Story 2 - Protect active automation and handle invalid reload targets safely (Priority: P1)

**Goal**: Ensure `supervisor reload` validates arguments non-interactively, refuses unknown/stopped/non-running targets, refuses strategy-backed instances in `careful` or `betting` activity states by default without disturbing the running instance, supports `--force` override (before or after `<instance-id>`), and serializes concurrent reloads cleanly with empty stdout on all failures.

**Independent Test**: Run `supervisor reload` with missing/blank/extra arguments, unknown/stopped IDs, `starting`/`stopping` rows, `careful`/`betting` rows (with and without `--force`), and concurrent reload attempts; verify exact exit codes (2 for usage, 1 for refusals), empty stdout on every failure, clear stderr messages, and unchanged running instances on every pre-teardown failure.

### Implementation for User Story 2

- [X] T014 [US2] Add `--force` boolean flag (valid before or after `<instance-id>`), strict positional argument validation (exact 1 non-empty trimmed ID, no stdin prompt, `singlePathSegment` guard), `not found` / `not running` refusals, and `careful`/`betting` activity-state guard (checked both pre-flight and atomically inside `StateStopping` CAS with message `cannot reload instance <id>: activity state is <state> (use --force to reload anyway)`) in `internal/cli/reload.go` (depends on T011)

### Tests for User Story 2

- [X] T015 [P] [US2] Add fast seeded CLI integration tests (no Chrome launches) in `tests/integration/reload_refuse_test.go` covering: missing ID, whitespace-only ID, extra positional arg, unknown flag (all exit `2`, empty stdout, stderr usage); unknown ID, path-traversal ID, already-stopped stale row (exit `1`, `instance not found`, empty stdout); `starting` and `stopping` rows (exit `1`, `instance not running`, empty stdout); `careful` and `betting` rows refused without `--force` with exact error message, empty stdout, and registry/process untouched; `--force` rejected for missing/unknown/not-running IDs; pre-teardown browser preflight failure leaving running row untouched; concurrent reload CAS exclusion; and rollback cleanup on launch failure (depends on T014)
- [X] T016 [US2] Add `//go:build slow` E2E tests in `tests/integration/reload_slow_test.go` verifying live strategy-backed stand-in instance in `careful` and `betting` states refuses reload without `--force` (keeping original PIDs alive) and succeeds immediately with both `supervisor reload <id> --force` and `supervisor reload --force <id>` (`SC-004`) (depends on T013, T014)

**Checkpoint**: User Stories 1 and 2 are both complete and verified — reload is safe for scripts, cron jobs, and active betting runs.

---

## Phase 5: User Story 3 - Preserve clean operator workflow, side-channel hygiene, and discoverability (Priority: P2)

**Goal**: Ensure `supervisor --help` and `supervisor reload --help` accurately document `reload` and `--force`, attached `supervisor watch` streams terminate within 5 seconds on reload, all original startup options and instance inspection commands (`status`, `logs`, `session info`, `screenshot`, `game scores`, `stop`) work seamlessly under the same `<instance-id>`, and zero cookie/credential secrets leak anywhere.

**Independent Test**: Inspect `supervisor --help` and `supervisor reload --help`; start an instance with `--headless --no-lightweight --memory-limit 512M --threshold 80` and attach `supervisor watch <id>`; run `supervisor reload <id>` and confirm watch ends within 5 seconds, startup options and `session info` `date` are preserved, `logs <id>` contains a reload notice, `screenshot`/`game scores`/`stop` work on the same `<id>`, and zero test cookie values appear in stdout, stderr, logs, registry, or disk.

### Implementation for User Story 3

- [X] T017 [US3] Finalize operator-facing `Short` and `Long` help text in `internal/cli/reload.go` documenting required `<instance-id>`, non-interactive execution, same-ID preservation, full-restart RAM reset, preserved startup options and active session configuration, default refusal on `careful`/`betting` states, and `--force` flag (matching `contracts/reload-cli.md`) (depends on T014)

### Tests for User Story 3

- [X] T018 [P] [US3] Add fast help tests in `tests/integration/reload_help_test.go` asserting `supervisor reload --help` exits `0`, does not modify instances, and documents `<instance-id>`, same-ID preservation, RAM reset, `careful`/`betting` refusal, and `--force` (depends on T017)
- [X] T019 [P] [US3] Update `tests/integration/root_help_test.go` to verify `supervisor --help` lists `reload` alongside existing operator commands (depends on T012, T017)
- [X] T020 [US3] Add `//go:build slow` E2E tests in `tests/integration/reload_slow_test.go` covering: (a) active `supervisor watch <id>` exits within 5 seconds when `reload` runs (`SC-007`); (b) preserved `--headless`, `--no-lightweight`, `--memory-limit`, `--threshold`, and `session info` `date` across reload, plus `logs <id>` reload NOTICE, `screenshot <id>`, fresh per-run `game scores <id>`, and `stop <id>` under the same `<id>`; (c) zero known test cookie values in stdout, stderr, `<id>.log`, `instances.json`, and state/data directories across both success and failure reload paths (`SC-008`) (depends on T016, T017)

**Checkpoint**: All three user stories are complete, documented, and independently verifiable.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Final verification, static analysis, and Constitution compliance checks across the whole repository

- [X] T021 Run full fast default test suite `go test ./...` and confirm 100% pass with zero browser launches and zero regressions across existing CLI commands (`go.mod`)
- [X] T022 [P] Run `go vet ./...` and check formatting with `gofmt -l internal/ tests/` across all modified Go files
- [X] T023 Verify slow browser integration tests compile cleanly via `go test -tags slow -c -o /dev/null ./tests/integration/` (ensuring `tests/integration/reload_slow_test.go` builds cleanly before explicit slow-suite runs)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup)**: Starts immediately (`T001`).
- **Phase 2 (Foundational)**: Depends on Phase 1 — **BLOCKS** all user stories (`T002`–`T010`).
- **Phase 3 (User Story 1 — P1 MVP)**: Depends on Phase 2 (`T011`–`T013`).
- **Phase 4 (User Story 2 — P1)**: Depends on Phase 3 core command `T011` (`T014`–`T016`).
- **Phase 5 (User Story 3 — P2)**: Depends on Phase 4 `T014` (`T017`–`T020`).
- **Phase 6 (Polish)**: Depends on all desired user stories (`T021`–`T023`).

### User Story Dependencies

- **User Story 1 (P1)**: Independent once Foundational Phase 2 completes (`T002`–`T010`). Delivers full working `supervisor reload <id>` MVP.
- **User Story 2 (P1)**: Layers safety refusals (`careful`/`betting`), `--force`, strict argument/state validation, and fast seeded refusal tests onto `internal/cli/reload.go`.
- **User Story 3 (P2)**: Completes help text, root help discovery, watch teardown verification, preserved-option/command continuity checks, and secret-hygiene verification.

### Parallel Opportunities

- **Within Phase 2**: `T002` (`internal/registry/types.go`), `T005` (`internal/session/snapshot.go`), and `T007` (`internal/worker/capture.go`) touch distinct packages and can run in parallel; similarly their unit test files `T004`, `T006`, and `T008` can run in parallel once their respective implementations complete.
- **Within Phase 4**: `T015` (`reload_refuse_test.go`) can run in parallel with `T016` (`reload_slow_test.go`) once `T014` completes.
- **Within Phase 5**: `T018` (`reload_help_test.go`) and `T019` (`root_help_test.go`) can run in parallel once `T017` completes.
- **Within Phase 6**: `T022` (`go vet`/`gofmt`) can run alongside `T023` (slow test compile check).

---

## Parallel Example: Foundational Phase 2

```bash
# Implement independent foundational building blocks in parallel:
Task T002: "Add ReloadedAt + StartingSince() in internal/registry/types.go"
Task T005: "Add session.Snapshot + validation in internal/session/snapshot.go"
Task T007: "Add SESSION_CONFIG socket handler in internal/worker/capture.go"

# Then run independent unit tests in parallel:
Task T004: "Registry ReloadedAt tests in tests/unit/registry_test.go"
Task T006: "Session Snapshot tests in tests/unit/session_file_test.go"
Task T008: "SESSION_CONFIG socket tests in tests/unit/reload_socket_test.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 (Setup) and Phase 2 (Foundational: `ReloadedAt`, `session.Snapshot`, `SESSION_CONFIG` socket, `--session-stdin` worker).
2. Complete Phase 3 (User Story 1: core `supervisor reload <instance-id>`).
3. **STOP and VALIDATE**: Confirm blank and session reload work under the same `<instance-id>` and reset RAM.

### Incremental Delivery

1. Setup + Foundational (`T001`–`T010`) → verified with `go test ./tests/unit/... ./internal/...`
2. User Story 1 (`T011`–`T013`) → core reload MVP
3. User Story 2 (`T014`–`T016`) → `careful`/`betting` safety guard, `--force`, full refusal test suite (`go test ./...`)
4. User Story 3 (`T017`–`T020`) → CLI help, watch teardown, option continuity, secret hygiene
5. Polish (`T021`–`T023`) → full fast verification (`go test ./...`), `go vet`, slow test build check (and explicit `go test -tags slow -timeout 45m ./tests/integration/ -run TestReload` when Chrome/headless-shell is available)

---

## Notes

- Every task obeys the Constitution's fast-default test rule: `go test ./...` MUST NOT launch browsers; all live Chrome E2E reload tests reside in `tests/integration/reload_slow_test.go` with `//go:build slow`.
- Commit conventions: use conventional commits with scopes (e.g., `feat(cli):`, `feat(worker):`, `test(reload):`) only when requested by the user.
- Do not persist cookies or `session.Snapshot` JSON to disk in any task.

---

## Phase 7: Convergence

- [X] T024 Fix `TestReloadMemoryResetAfterInflation` in `tests/integration/reload_slow_test.go` so the stand-in page stays valid through Aviator entry, inflates RAM only on the initial load (serving a clean baseline page on reload), asserts reloaded RSS returns within 20% of fresh-start baseline, and verifies zero processes from the prior browser run remain alive per SC-002 (contradicts)
- [X] T025 Extend `tests/integration/reload_slow_test.go` and `tests/integration/reload_refuse_test.go` to verify live `betting` activity-state refusal without `--force` and both `supervisor reload <id> --force` and `supervisor reload --force <id>` flag orderings per FR-006a, SC-004 (partial)
- [X] T026 Add `session info` `date`/metadata preservation checks, fresh per-run `game scores` reset verification, and failure-path plus `XDG_STATE_HOME` secret-hygiene assertions in `tests/integration/reload_slow_test.go` per FR-003, FR-015, SC-008 (partial)
- [X] T027 Add fast seeded integration tests in `tests/integration/reload_refuse_test.go` covering concurrent reload CAS exclusion (`OwnerPID` change / `StateStopping` race and TOCTOU activity-state transition during socket fetch) and post-teardown rollback cleanup on worker launch failure per FR-014, T015 (partial)
- [X] T028 Validate non-empty loadable `Prefs.Strategy` via `strategy.Load` for Aviator casinos in `Snapshot.Validate()` in `internal/session/snapshot.go` and add corresponding unit tests in `tests/unit/session_file_test.go` per FR-013 (partial)
