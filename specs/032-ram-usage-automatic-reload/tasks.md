# Tasks: Automatic RAM-Usage Reload

**Input**: Design documents from `/specs/032-ram-usage-automatic-reload/`
**Prerequisites**: `plan.md` (required), `spec.md` (required for user stories), `research.md`, `data-model.md`, `contracts/`

**Tests**: Automated fast unit/CLI integration tests (`go test ./...`) and live browser E2E tests (`//go:build slow`) are explicitly required by `spec.md` (FR-016) and the project Constitution.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (`US1`, `US2`, `US3`)
- Exact file paths are included in every task description.

## Path Conventions

- Single Go module at repository root: `internal/registry/`, `internal/worker/`, `internal/cli/`, `tests/unit/`, `tests/integration/`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm a clean fast-suite baseline before making changes.

- [X] T001 Verify the fast default test suite (`go test ./...`) passes cleanly on the current branch before editing any files in `go.mod` workspace

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Registry cooldown schema, race-free reload serialization (`StateStopping` reloader ownership), and the hidden internal `worker auto-reload` / `--auto-reloaded` plumbing required by all user stories.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [X] T002 Add `LastAutoReloadAt *time.Time` (`json:"last_auto_reload_at,omitempty"`), `AutoReloadCooldown = 60 * time.Second`, `NoteThresholdReloadPending = "threshold exceeded (reload pending)"`, and `InAutoReloadCooldown(now time.Time, cooldown time.Duration) bool` (`inst.LastAutoReloadAt != nil && cooldown > 0 && now.Sub(*inst.LastAutoReloadAt) < cooldown`) to `internal/registry/types.go`
- [X] T003 [P] Add unit tests for `LastAutoReloadAt` JSON round-trip (`omitempty` when `nil`, persisted when non-`nil`) and `InAutoReloadCooldown` boundary behavior (`nil`, zero cooldown, `< 60s`, exact `60s`, `> 60s`) in `tests/unit/registry_test.go`
- [X] T004 Refactor `runReload` into shared `executeReload(opts reloadOptions) error` in `internal/cli/reload.go`: claim `StateStopping` with `cur.OwnerPID = os.Getpid()` and `cur.BrowserPID = 0` (keeping `oldOwnerPID`/`oldBrowserPID` locally for teardown), verify `State == StateStopping && OwnerPID == os.Getpid()` in the second `store.Update` so concurrent `stop` aborts without resurrection (FR-008), preserve `LastAutoReloadAt` on manual reloads, and support `Auto` mode (`ExpectedOwnerPID` match, `MemoryLimitBytes > 0`, `InAutoReloadCooldown` check inside CAS, `careful`/`betting` refusal inside CAS, `LastAutoReloadAt = &now` on replacement `StateStarting` row, `--auto-reloaded` flag passed to `worker run`, no stdout output, and secret-redacted `logfmt` `NOTICE`/`ERROR` entries to `inst.LogPath` for concurrent-stop abort, pre-teardown failure, and post-teardown rollback failure per FR-012/FR-013/FR-014)
- [X] T005 Add hidden `worker auto-reload --id <id> --owner-pid <pid>` subcommand (reading `SUPERVISOR_AUTO_RELOAD_COOLDOWN`, default `registry.AutoReloadCooldown` = 60s) and hidden `--auto-reloaded` bool flag on `worker run` in `internal/cli/worker.go`

**Checkpoint**: Foundation ready — user story implementation can now proceed.

---

## Phase 3: User Story 1 - Automatically reload an instance when it reaches its configured RAM threshold (Priority: P1) 🎯 MVP

**Goal**: Continuously monitor every `running` instance started with `--memory-limit` in the background and automatically execute a full reload under the same `<instance-id>` whenever aggregated owner + Chrome RSS reaches `(threshold / 100) × memory-limit` in a safe activity state (`waiting` or `null`), leaving unlimited instances and siblings untouched.

**Independent Test**: Start a limited headless stand-in instance, drive RAM to or above its threshold without running any manual CLI reload command, and verify Supervisor automatically terminates the old worker/Chrome, launches a fresh browser session under the same `<instance-id>` with preserved startup options, resets RAM near baseline, and leaves sibling/unlimited instances unaffected.

### Implementation for User Story 1

- [X] T006 [US1] Create `internal/worker/memmonitor.go` implementing `MemoryMonitor` (`MonitorConfig`, `Run(ctx context.Context)`, `Evaluate(ctx context.Context)`), `EffectivePollInterval()` (`SUPERVISOR_MEMORY_POLL_INTERVAL`, default `2s`), `EffectiveAutoReloadCooldown()` (`SUPERVISOR_AUTO_RELOAD_COOLDOWN`, default `60s`), and detached `worker auto-reload --id <id> --owner-pid <pid>` spawner (`Setsid: true`, `/dev/null` stdio) covering `StateRunning` + `OwnerPID` verification, `metrics.Aggregate` unavailable-sample skipping (FR-007), `WarningBytes()` threshold evaluation (FR-001/FR-002/FR-003), and secret-free `auto-reload triggered: memory <X.X MiB> >= threshold <Y.Y MiB>` log notice (FR-012)
- [X] T007 [US1] Wire `AutoReloaded bool` into `worker.RunOptions`, log `auto-reload completed` (`NOTICE`) after registering `StateRunning` when `opts.AutoReloaded` is true, and start the `MemoryMonitor` goroutine in `worker.RunWithOptions` in `internal/worker/run.go` whenever `inst.MemoryLimitBytes > 0 && inst.WarningBytes() > 0` (immediately after capture socket readiness for non-Aviator instances, and after `Entry = "ready"` and initial `ActivityState` persistence for Aviator instances)

### Tests for User Story 1

- [X] T008 [P] [US1] Create `tests/unit/memmonitor_test.go` with fast deterministic unit tests verifying below-threshold no-op, exact-threshold (`rss == warn`) trigger, above-threshold trigger, unavailable-metrics (`ok == false`) skip, unlimited-instance (`MemoryLimitBytes == 0`) no-op, and non-running or `OwnerPID`-mismatch monitor exit
- [X] T009 [P] [US1] Create `tests/integration/auto_reload_fast_test.go` with fast seeded CLI tests (no Chrome) verifying `worker auto-reload` benign no-op on unknown ID / non-running state / `OwnerPID` mismatch / unlimited row, concurrent `stop` row removal aborts cleanly without resurrecting the instance (FR-008), pre-teardown failure leaves the running instance untouched and appends a redacted `ERROR` line to `inst.LogPath` (FR-013), and post-teardown launch failure rolls back the registry row/profile and appends a redacted `ERROR` line (FR-013)

**Checkpoint**: User Story 1 is functional and independently testable via fast unit/CLI checks (MVP).

---

## Phase 4: User Story 2 - Protect active automation and preserve session continuity across automatic reloads (Priority: P1)

**Goal**: Always defer automatic reload while a strategy-backed instance is in `careful` or `betting` (regardless of how high RAM climbs), wake immediately when the strategy transitions back to `waiting` (triggering reload if still >= threshold, or clearing deferral if RAM fell below threshold), preserve active session configuration even after deleting the original session file, terminate attached `watch` streams within 5 seconds, and prevent any secret exposure.

**Independent Test**: Drive a strategy-backed stand-in instance into `careful` and `betting` while RAM exceeds threshold after deleting the original session file; verify bet placement is undisturbed and deferral is logged; transition to `waiting` and confirm automatic reload restores the active session under the same `<instance-id>` with `--memory-limit` / `--threshold` preserved and zero secrets in logs, output, or metadata.

### Implementation for User Story 2

- [X] T010 [US2] Extend `MemoryMonitor` in `internal/worker/memmonitor.go` with `careful`/`betting` deferral logic (never triggering while `ActivityState` is `"careful"` or `"betting"` even above 100% of `--memory-limit`, de-duplicated `auto-reload deferred: memory <X.X MiB> >= threshold <Y.Y MiB> (activity state <careful|betting>)` notice per state transition, `auto-reload deferral cleared: memory <X.X MiB> < threshold <Y.Y MiB>` notice if RAM drops below threshold before safe state) and `StateChanged <-chan struct{}` select wakeup (FR-005, FR-012)
- [X] T011 [US2] Wire a buffered `stateChanged := make(chan struct{}, 1)` channel from `RunStrategy`'s `onState` callback in `internal/worker/run.go` so transitions to `waiting` perform a non-blocking send to wake `MemoryMonitor` immediately (FR-005)

### Tests for User Story 2

- [X] T012 [P] [US2] Add unit tests in `tests/unit/memmonitor_test.go` covering `careful` and `betting` deferral (including RSS at 200% of `--memory-limit`), de-duplicated deferral logging across repeated ticks, immediate reload trigger upon `StateChanged` transition to `waiting`, and deferral clearance without reload when RSS drops strictly below threshold before `waiting`
- [X] T013 [P] [US2] Add fast seeded CLI tests in `tests/integration/auto_reload_fast_test.go` verifying `worker auto-reload` CAS refuses `careful` and `betting` as benign no-ops without disturbing the running instance and verifying zero test cookie/credential values leak into stdout, stderr, instance logs, or registry across error and abort paths (FR-005, FR-014)

**Checkpoint**: User Stories 1 and 2 both work independently with full activity-state protection and secret hygiene.

---

## Phase 5: User Story 3 - Enforce reload cooldown and provide clear operator observability and help (Priority: P2)

**Goal**: Enforce the persisted minimum 60-second cooldown between automatic reloads per `<instance-id>` with continued retries across subsequent cooldown intervals, render exact `supervisor status` NOTE values (`""`, `"threshold exceeded"`, `"threshold exceeded (reload pending)"`), and document automatic reload, `careful`/`betting` deferral, 60-second cooldown, and NOTE text in `start --help` and `status --help`.

**Independent Test**: Confirm zero second automatic reload occurs during the 60-second cooldown while `status` displays `threshold exceeded`, confirm retry triggers once cooldown expires, confirm `status` displays `threshold exceeded (reload pending)` during `careful`/`betting`, and confirm `start --help` and `status --help` document all behavior accurately.

### Implementation for User Story 3

- [X] T014 [P] [US3] Update `noteFor()` in `internal/cli/status.go` to return `registry.NoteThresholdReloadPending` (`"threshold exceeded (reload pending)"`) when `inst.State == registry.StateRunning && metricsOK && inst.MemoryLimitBytes > 0 && warn > 0 && rss >= warn` and `inst.ActivityState` is `"careful"` or `"betting"`, returning `registry.NoteThresholdExceeded` (`"threshold exceeded"`) otherwise when `rss >= warn`, and update `newStatusCmd()` `Long` help text to document both NOTE values (FR-011, FR-015)
- [X] T015 [P] [US3] Update `newStartCmd()` `Long` help text and `--memory-limit` / `--threshold` flag descriptions in `internal/cli/start.go` to document automatic full reload on `--memory-limit` / `--threshold` (1–100, default `100`), `careful`/`betting` deferral, and minimum 60-second cooldown while retaining existing binary unit rules (`M`/`MiB`, `G`/`GiB`, rejecting `MB`/`GB`) and `--no-lightweight` documentation (FR-015)
- [X] T016 [US3] Finalize cooldown hold-off and retry handling in `MemoryMonitor` (`internal/worker/memmonitor.go`) so ticks inside `inst.InAutoReloadCooldown(now, cooldown)` hold off without triggering or spamming logs and the first evaluation at or after cooldown expiry triggers another automatic reload automatically (FR-006)

### Tests for User Story 3

- [X] T017 [P] [US3] Add unit tests in `tests/unit/memmonitor_test.go` verifying zero reload triggers while inside the 60-second cooldown window (`InAutoReloadCooldown == true`) and automatic retry once the clock advances to/past 60 seconds
- [X] T018 [P] [US3] Add fast seeded CLI integration tests in `tests/integration/auto_reload_fast_test.go` verifying `worker auto-reload` skips cleanly inside cooldown and verifying `supervisor status` NOTE output renders `""` below threshold, `threshold exceeded` when over threshold in `waiting`/`null`, and `threshold exceeded (reload pending)` when over threshold in `careful` or `betting` (FR-006, FR-011)
- [X] T019 [P] [US3] Update `tests/integration/start_help_test.go` to assert `supervisor start --help` documents automatic reload, `careful`/`betting` deferral, and 60-second cooldown, and `supervisor status --help` documents both `threshold exceeded` and `threshold exceeded (reload pending)` (FR-015)

**Checkpoint**: All three user stories are complete and verified by the fast default test suite.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Live headless browser end-to-end verification (`//go:build slow`) and full suite validation across all user stories and existing features.

- [X] T020 Create `tests/integration/auto_reload_slow_test.go` (`//go:build slow`) with live headless stand-in E2E tests verifying SC-001 through SC-008: unattended RAM-threshold automatic reload & RAM drop to within 20% of fresh-start baseline with old worker/Chrome PIDs exited; session-backed automatic reload after deleting the original session file preserving `<instance-id>`, `--memory-limit`, `--threshold`, and zero secret leakage; strategy-backed `careful`/`betting` deferral (`status` shows `threshold exceeded (reload pending)`, deferral logged, zero bet disruption) followed by automatic reload upon `waiting`; cooldown enforcement (no second reload during cooldown, `status` shows `threshold exceeded`) and post-cooldown retry; multi-instance isolation with an unlimited sibling instance; attached `watch` stream termination within 5 seconds; and concurrent `stop` during automatic reload
- [X] T021 Run the fast default verification gate (`go test ./...`) across the entire repository and ensure 100% pass with zero regressions in `013`, `029`, and `031` tests
- [ ] T022 Run targeted browser E2E verification (`go test -tags slow -timeout 15m -run 'TestAutoReload|TestNoteThresholdExceeded|TestStartSucceedsWhilePeerInMemoryWarning' ./tests/integration/`) with `bin/chrome-headless-shell` available to confirm live E2E outcomes and compatibility with existing `013` threshold-warning tests (compiled cleanly; runtime skipped in this worktree because `bin/chrome-headless-shell` and `chrome` are not installed)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup)**: Starts immediately (`T001`).
- **Phase 2 (Foundational)**: Depends on `T001` — BLOCKS all user stories (`T002` → `T004` → `T005`; `T003` runs in parallel with `T004` once `T002` finishes).
- **Phase 3 (US1 — P1 MVP)**: Depends on Phase 2 (`T006` → `T007`; `T008` and `T009` in parallel once their targets compile).
- **Phase 4 (US2 — P1)**: Depends on US1's `MemoryMonitor` (`T006`, `T007`) — (`T010` → `T011`; `T012` and `T013` in parallel).
- **Phase 5 (US3 — P2)**: `T014` (`status.go`) and `T015` (`start.go`) depend only on Phase 2 (`T002`) and can run in parallel with US1/US2; `T016` builds on `T006`; `T017`, `T018`, `T019` run in parallel.
- **Phase 6 (Polish)**: Depends on Phases 3–5 (`T020` → `T021` → `T022`).

### User Story Dependencies

- **User Story 1 (P1)**: Independent after Phase 2 — delivers core unattended automatic RAM-usage reload (MVP).
- **User Story 2 (P1)**: Extends US1's `MemoryMonitor` and `worker.RunWithOptions` with `careful`/`betting` deferral and immediate `stateChanged` wakeup.
- **User Story 3 (P2)**: CLI help and `status` NOTE (`T014`, `T015`, `T019`) depend only on Phase 2; cooldown monitor verification (`T016`, `T017`, `T018`) extends US1's `MemoryMonitor`.

### Parallel Execution Examples

```bash
# Phase 2 parallel opportunity (after T002):
Task T003: "Add unit tests for LastAutoReloadAt and InAutoReloadCooldown in tests/unit/registry_test.go"
Task T004: "Refactor runReload into shared executeReload in internal/cli/reload.go"

# Phase 3 parallel tests (after T006/T007):
Task T008: "Unit tests for MemoryMonitor core behavior in tests/unit/memmonitor_test.go"
Task T009: "Fast seeded CLI integration tests for worker auto-reload in tests/integration/auto_reload_fast_test.go"

# Phase 5 parallel CLI updates:
Task T014: "Update noteFor() and status --help in internal/cli/status.go"
Task T015: "Update start --help in internal/cli/start.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 (`T001`) and Phase 2 (`T002`–`T005`).
2. Complete Phase 3 (`T006`–`T009`).
3. **STOP and VALIDATE**: Run `go test ./...` to confirm core unattended RAM-usage reload foundation and tests pass.

### Incremental Delivery

1. Foundation (`T002`–`T005`) → Registry cooldown schema + race-free shared `executeReload` + hidden `worker auto-reload`.
2. User Story 1 (`T006`–`T009`) → Unattended background monitoring and full automatic reload under same `<instance-id>` (MVP).
3. User Story 2 (`T010`–`T013`) → `careful`/`betting` deferral, immediate `waiting` wakeup, and secret-hygiene verification.
4. User Story 3 (`T014`–`T019`) → `status` NOTE (`threshold exceeded (reload pending)`), `start`/`status` help updates, and cooldown retry verification.
5. Polish (`T020`–`T022`) → Live headless browser E2E suite (`//go:build slow`) and full fast + slow verification gates.


---

## Phase 7: Convergence

- [X] T023 Defer `SIGTERM`/`SIGINT` around teardown in `executeReload` (`internal/cli/reload.go`) after setting `OwnerPID = reloaderPID` so concurrent `supervisor stop` finishes terminating `oldOwnerPID`/`oldBrowserPID`/profile and aborts without re-registering or leaving orphan processes per FR-008 / research.md Decision 2 (partial)
- [X] T024 Add fast seeded CLI integration test in `tests/integration/auto_reload_fast_test.go` verifying concurrent `stop` removing the `StateStopping` row aborts `worker auto-reload` cleanly without resurrecting the instance and appends `auto-reload aborted: instance stopped concurrently` to the log per FR-008 / T009 (missing)
- [X] T025 Add fast seeded CLI integration test in `tests/integration/auto_reload_fast_test.go` serving a mock `SESSION_CONFIG` Unix socket containing a known test cookie secret through session-mismatch and post-teardown rollback paths and asserting zero secret leakage across stdout, stderr, instance logs, and registry per FR-014 / T013 (partial)
- [X] T026 Resolve `registry.Resolve()` and default `logPath = layout.LogPath(id)` before browser preflight in `executeReload` (`internal/cli/reload.go`) so preflight failures on rows with empty `LogPath` still record `auto-reload failed before teardown:` in the instance log per FR-012 / FR-013 (partial)
- [X] T027 Add an in-flight trigger backoff guard in `MemoryMonitor` (`internal/worker/memmonitor.go`) so slow `worker auto-reload` preflight/dial does not emit duplicate `auto-reload triggered:` notices or redundant helper spawns on consecutive poll ticks while still retrying on later cycles after pre-teardown failure, with unit test coverage in `tests/unit/memmonitor_test.go` per FR-012 / Edge Cases (partial)
- [X] T028 Extend `tests/integration/auto_reload_slow_test.go` (`//go:build slow`) to cover live `betting` activity-state deferral (`status` showing `threshold exceeded (reload pending)`, zero bet disruption, automatic reload on `waiting`) and concurrent `stop` during automatic reload per SC-003 / T020 (partial)
