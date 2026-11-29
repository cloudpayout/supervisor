---
description: "Task list for Watch List and Stop Subcommands (021)"
---

# Tasks: Watch List and Stop Subcommands

**Input**: Design documents from `specs/021-watch-subcommands-stop-and-ls/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/cli.md](./contracts/cli.md), [contracts/watch-socket.md](./contracts/watch-socket.md), [quickstart.md](./quickstart.md)

**Tests**: Included. The constitution requires automated CLI coverage before behavior is complete, and the plan names `tests/unit/watch_admin_test.go` and `tests/integration/watch_ls_test.go` / `watch_stop_test.go`. Write a story's tests so they fail before that story's implementation tasks. Default tests must not open a live casino site.

**Organization**: By user story (US1 list, US2 stop one, US3 stop all, US4 help and preserved live watch).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no unfinished dependencies)
- **[Story]**: US1–US4

## Path Conventions

Single Go module at repository root: `internal/cli/`, `internal/worker/`, `tests/unit/`, `tests/integration/`, `cmd/supervisor/`. Feature directory `specs/021-watch-subcommands-stop-and-ls`. Branch `feature/watch-subcommands`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Lock operator and socket contracts before code changes

- [x] T001 Review `specs/021-watch-subcommands-stop-and-ls/contracts/cli.md`, `specs/021-watch-subcommands-stop-and-ls/contracts/watch-socket.md`, and `specs/021-watch-subcommands-stop-and-ls/research.md`: admin lines `WATCH_STATUS` and `WATCH_STOP`; responses `OK <url>`, `OK none`, `OK stopped`, `ERR`; list stdout `<instance-id>\t<url>` sorted; empty list stderr `No active watch streams.`; `watch stop all` summary `watch stop all: stopped N, skipped M (no active watch or unreachable)`; `instances.json` schema version stays **1**; live `watch <instance-id>` unchanged from 018

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Worker session registry and socket dispatch shared by every user story

**⚠️ CRITICAL**: No user story work begins until this phase is complete

- [x] T002 Extend `WatchGate` (or replace with `WatchSession` struct) in `internal/worker/watch.go` to store active flag, loopback `url` (`http://127.0.0.1:<port>/` format from data-model.md), and `cancelHolder func()` that closes the Unix client holding `WATCH <fps>`; `End()` must remain idempotent (research R8)
- [x] T003 In `internal/worker/watch.go` `RunWatchSession`, after successful `OK <url>\n` write, register `url` and holder cancel on the gate/session; ensure `WATCH_STOP` and holder EOF share the same teardown (HTTP `Close`, screencast stop, `gate.End`) without cancelling browser `taskCtx`
- [x] T004 Implement `ServeWatchStatus(conn, gate)` and `ServeWatchStop(conn, gate)` in `internal/worker/watch.go`: status returns `OK <url>\n` or `OK none\n`; stop closes holder when active then `OK stopped\n` else `OK none\n` (contracts/watch-socket.md)
- [x] T005 Update `serveSocketConn` in `internal/worker/capture.go` to match **exact** lines `WATCH_STATUS` and `WATCH_STOP` before `ParseWatchFPS`; unknown lines still `ERR bad request\n`; admin handlers do not take `captureMu` (research R3 dispatch order)
- [x] T006 [P] Add Chrome-free tests in `tests/unit/watch_admin_test.go`: in-process fake listener dispatches `WATCH_STATUS` → `OK none` when idle; start minimal fake active session → `OK http://…`; `WATCH_STOP` idle → `OK none`; `WATCH 1` still accepted when not `WATCH_STATUS` substring false positive (contracts/watch-socket.md)
- [x] T007 Refactor `newWatchCmd()` in `internal/cli/watch.go`: parent `Use` remains `watch <instance-id>`, add `cmd.AddCommand` for `ls` and `stop` children; parent `Long` mentions `watch ls`, `watch stop`, and `watch stop all` (plan.md Cobra layout)
- [x] T008 [P] Add shared admin dial helpers in `internal/cli/watch.go` (or new `internal/cli/watch_socket.go`): `dialWatchAdmin(ctx, socketPath, line string) (response string, error)` with per-call timeout **3s** for list, reuse `watchDialBudget` class for stop; parse `OK`/`ERR` lines via new `worker.ReadWatchAdminOK` in `internal/worker/watch.go` if needed

**Checkpoint**: `go test ./tests/unit/ -run WatchAdmin` passes. `supervisor watch ls` and `watch stop` exist but may no-op until story phases. Existing `018` `watch <id>` integration tests still pass.

---

## Phase 3: User Story 1 — List active watch streams (Priority: P1) 🎯 MVP

**Goal**: `supervisor watch ls` prints tab-separated active watches for running instances; empty inventory message on stderr (FR-001, FR-002).

**Independent Test**: Two active watches → two stdout lines; interrupt one → list shows one; no watches → `No active watch streams.` exit **0**.

### Tests for User Story 1

- [x] T009 [P] [US1] Add `tests/integration/watch_ls_test.go` with `requireChrome`: `TestWatchLsTwoActive` starts two headless instances, two background `watch` processes, `watch ls` stdout two lines matching `<id>\thttp://127.0.0.1:` pattern sorted by id; `TestWatchLsEmpty` with no watches stderr `No active watch streams.` exit **0**; unreachable socket on a running row omitted without failing whole command (SC-001, quickstart Scenarios 1)

### Implementation for User Story 1

- [x] T010 [US1] Create `internal/cli/watch_ls.go` with `newWatchLsCmd()`: `Use: "ls"`, `Args: cobra.NoArgs`, `runWatchLs` does `store.View`, collect `State == registry.StateRunning` IDs sorted lexicographically, dial `registry.Resolve().CaptureSocket(id)`, send `WATCH_STATUS\n`, print stdout line `id+"\t"+url` only when response is `OK http://…`; skip dial errors and `ERR` lines; if zero lines printed stderr `No active watch streams.` and exit **0** (contracts/cli.md)
- [x] T011 [US1] Register `newWatchLsCmd()` from `newWatchCmd()` in `internal/cli/watch.go`; ensure `ls` does not inherit or accept `--fps` on the subcommand

**Checkpoint**: `go test ./tests/integration/ -run TestWatchLs -v` passes when Chrome is installed.

---

## Phase 4: User Story 2 — Stop one watch HTTP server (Priority: P1)

**Goal**: `supervisor watch stop <instance-id>` ends stream only; blocking `watch` exits **0** within **5** s; instance stays running (FR-003–FR-005).

**Independent Test**: Background `watch`, remote `watch stop <id>`, URL dead, watch process **0**, `status` still running.

### Tests for User Story 2

- [x] T012 [P] [US2] Add `tests/integration/watch_stop_test.go` with `requireChrome`: `TestWatchStopRemote` background watch, `watch stop id`, watch process exits **0** within **5**s, curl to prior URL fails; `TestWatchStopNotActive` stderr `watch not active:` exit **0**; `TestWatchStopNotFound` missing id exit **1** `instance not found`; usage `watch stop` no args exit **2** (quickstart Scenarios 2–3, 6; SC-002)

### Implementation for User Story 2

- [x] T013 [US2] Create `internal/cli/watch_stop.go` with `newWatchStopCmd()`: `Use: "stop <instance-id|all>"`, `Args: cobra.ExactArgs(1)`; `runWatchStop` trims id, if `all` delegate to bulk (T016); else `store.View` — missing row stderr `instance not found: %s`, exit **1** empty stdout; dial `WATCH_STOP\n`; `OK stopped` → stderr `stopped watch: %s` exit **0**; `OK none` → stderr `watch not active: %s` exit **0**; else stderr `watch stop failed: %s: …` exit **1** (contracts/cli.md, data-model WatchStopOutcome)
- [x] T014 [US2] Wire `newWatchStopCmd()` from `newWatchCmd()` in `internal/cli/watch.go`; verify `internal/worker/watch.go` `ServeWatchStop` closes holder before writing `OK stopped` so CLI `watch <id>` unblocks with exit **0** (FR-003)

**Checkpoint**: `go test ./tests/integration/ -run 'TestWatchStop(Remote|NotActive|NotFound)' -v` passes when Chrome is installed.

---

## Phase 5: User Story 3 — Stop every active watch HTTP server (Priority: P1)

**Goal**: `supervisor watch stop all` stops every active watch; summary on stderr; instances keep running (FR-006, FR-007).

**Independent Test**: Two watches → summary `stopped 2`; no watches on running fleet → `stopped 0, skipped N`; zero running rows → `No instances are running.`

### Tests for User Story 3

- [x] T015 [P] [US3] In `tests/integration/watch_stop_test.go`: `TestWatchStopAllTwo` two watches, `watch stop all` exit **0**, summary contains `stopped 2, skipped 0`, both watch PIDs exit **0**, `watch ls` empty; `TestWatchStopAllNoWatches` two running instances no watch summary `stopped 0, skipped 2`; `TestWatchStopAllNoRunning` fresh state stderr `No instances are running.` exit **0** (quickstart Scenarios 4–5; SC-003)

### Implementation for User Story 3

- [x] T016 [US3] Implement `runWatchStopAll()` in `internal/cli/watch_stop.go`: one `store.View` snapshot of `running` IDs sorted; if `len==0` stderr `No instances are running.` return nil; loop calling single-id stop logic without re-checking not-found; increment `stopped` vs `skipped` per data-model.md (`not_active` and unreachable dial → skipped); operational `watch stop failed` → exit **1** after loop; print stderr summary `watch stop all: stopped %d, skipped %d (no active watch or unreachable)` (contracts/cli.md; research R7)
- [x] T017 [US3] Ensure literal token `all` on `watch stop` is not validated as instance ID via `singlePathSegment` before bulk branch (same pattern as `stopAllToken` in `internal/cli/stop.go`)

**Checkpoint**: `go test ./tests/integration/ -run TestWatchStopAll -v` passes when Chrome is installed.

---

## Phase 6: User Story 4 — Discover subcommands and preserve live watch (Priority: P2)

**Goal**: Help documents ls/stop/all; root help updated; `watch <id>` behavior unchanged from 018 (FR-008–FR-010).

**Independent Test**: `watch --help` lists subcommands; `watch <id>` still prints URL; `root help` mentions management.

### Tests for User Story 4

- [x] T018 [P] [US4] Extend `tests/integration/watch_help_test.go`: `watch --help` contains `ls`, `stop`, `stop all`, `--fps`; `watch ls --help` and `watch stop --help` non-empty; `tests/integration/root_help_test.go` `watch` line mentions list or stop (FR-009, SC-005)

### Implementation for User Story 4

- [x] T019 [US4] Set `Short`/`Long` on `internal/cli/watch_ls.go` and `internal/cli/watch_stop.go` per `specs/021-watch-subcommands-stop-and-ls/contracts/cli.md` (instances keep running, `all` keyword)
- [x] T020 [US4] Update parent `Short` on `internal/cli/watch.go` and root listing in `tests/integration/root_help_test.go` expected strings if `internal/cli/root.go` does not auto-derive Short (FR-010)

**Checkpoint**: Help tests pass. Full `go test ./tests/integration/ -run Watch -v` green with Chrome.

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Regression and manual validation

- [x] T021 Run `go test ./tests/unit/...` and `go test ./tests/integration/ -run 'Watch|RootHelp' -v`; fix any regressions in `tests/integration/watch_test.go`, `watch_refuse_test.go`, `watch_screenshot_test.go` from Cobra routing (`watch <id>` must not match subcommand names)
- [x] T022 Walk `specs/021-watch-subcommands-stop-and-ls/quickstart.md` scenarios 1–7; note gaps in plan or contract if automated tests do not yet cover scenario 5 empty-running snapshot wording

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1** → **Phase 2** (foundation blocks all stories)
- **Phase 3 (US1)** after Phase 2 — MVP list only needs admin status path
- **Phase 4 (US2)** after Phase 2 — needs `WATCH_STOP` + holder registry
- **Phase 5 (US3)** after T013–T014 (reuses single-id stop)
- **Phase 6 (US4)** can parallelize with late US3 once commands exist
- **Phase 7** after desired stories complete

### User Story Dependencies

| Story | Depends on |
|-------|------------|
| US1 | Phase 2 only |
| US2 | Phase 2 only |
| US3 | US2 single-id stop helper |
| US4 | US1–US3 commands registered (help text only) |

### Parallel Opportunities

- **T006** and **T008** parallel after T002–T005 design is clear
- **T009**, **T012**, **T015**, **T018** integration test files parallel before implementation
- **US1** and **US2** implementation parallel if two developers (different CLI files) after Phase 2

### Parallel Example: After Phase 2

```bash
# Tests in parallel:
go test -c ./tests/integration/   # while writing watch_ls_test.go and watch_stop_test.go

# Stories in parallel:
# Dev A: T010–T011 (watch_ls.go)
# Dev B: T013–T014 (watch_stop.go single-id)
```

---

## Implementation Strategy

### MVP First (User Story 1 only)

1. Complete Phase 1–2
2. Complete Phase 3 (US1)
3. **STOP and VALIDATE**: `watch ls` with one active watch

### Incremental Delivery

1. Foundation → **US1** list → **US2** remote stop → **US3** bulk → **US4** help → Polish

### Suggested MVP scope

**User Story 1** (`watch ls`) — smallest operator-visible slice after foundation.

---

## Notes

- Cite spec scenario or FR in commit messages (constitution I)
- Do not bump registry `schema_version`
- Workers built before this feature return `ERR bad request` for admin lines until instance restart (contracts compatibility)
- Task count: **22** total — Setup **1**, Foundational **7**, US1 **3**, US2 **3**, US3 **3**, US4 **3**, Polish **2**

## Phase 8: Convergence

- [x] T023 Add `TestWatchStopRemoteStillRunning` assertion in `tests/integration/watch_stop_test.go`: after `watch stop`, run one-shot `status` and confirm instance ID still `running` per SC-002 and User Story 2 acceptance scenario 1 (partial)
- [x] T024 Extend `tests/integration/watch_help_test.go` with non-empty `watch ls --help` and `watch stop --help` checks (content includes tab-separated list and `all` token); extend `tests/integration/root_help_test.go` to assert root `watch` short text mentions list and stop per FR-009, FR-010, and completed T018 claim (partial)
- [x] T025 Add `TestScreenshotAfterWatchStop` in `tests/integration/watch_stop_test.go` with `requireChrome`: start watch, `watch stop`, then `screenshot <id>` exits 0 with PNG stdout per FR-011 (partial)
- [x] T026 In `TestWatchStopAllTwo` in `tests/integration/watch_stop_test.go`, wait for both background `watch` processes to exit 0 within 5s after `watch stop all` per User Story 3 acceptance scenario 1 (partial)