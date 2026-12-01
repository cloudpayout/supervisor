---
description: "Task list for Instance Watch (018)"
---

# Tasks: Instance Watch (Local Live View)

**Input**: Design documents from `specs/018-instance-watch/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/cli.md](./contracts/cli.md), [contracts/watch-socket.md](./contracts/watch-socket.md), [quickstart.md](./quickstart.md)

**Tests**: Included. The constitution requires automated coverage of CLI behavior before it is complete, and the plan names test files under `tests/unit/` and `tests/integration/`. Default tests must not open a live casino and must not require a visible window. Write a story's tests so they fail before that story's implementation tasks.

**Organization**: By user story (US1 watch a running instance, US2 refuse watch, US3 control cadence, US4 screenshot while watching, US5 watch ends when the run ends).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no unfinished dependencies)
- **[Story]**: US1–US5

## Path Conventions

Single Go module at repository root: `internal/cli/`, `internal/worker/`, `internal/registry/`, `tests/unit/`, `tests/integration/`, `cmd/supervisor/`. Git branch `018-instance-watch`. Feature directory `specs/018-instance-watch`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Lock operator and socket contracts before editing capture code

- [x] T001 Review specs/018-instance-watch/contracts/cli.md, specs/018-instance-watch/contracts/watch-socket.md, and specs/018-instance-watch/research.md: `WATCH <fps>` on the existing capture socket; `CAPTURE` unchanged; loopback URL `http://127.0.0.1:<port>/`; fps **1–30** default **1**; one watch per instance; `instances.json` schema version stays **1**; interrupt or instance teardown exits **0** after a printed URL

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Command registration and socket dispatch shared by every story

**⚠️ CRITICAL**: No user story work begins until this phase is complete

- [x] T002 [P] Register `newWatchCmd()` from `internal/cli/root.go` and add `internal/cli/watch.go` with `Use: "watch <instance-id>"`, `Args: cobra.ExactArgs(1)`, trimmed-empty ID → `fmt.Errorf("instance ID required")` for `isUsageError` exit **2**, `--fps` flag default **1**, and validation that rejects non-integers and values outside **1–30** with `fmt.Errorf("usage: invalid --fps %q", …)` before any dial (FR-009; data-model.md cadence **1–30**)
- [x] T003 Refactor `internal/worker/capture.go` so the accept loop reads the first line and dispatches `CAPTURE` to the existing handler unchanged and `WATCH <fps>` to a new handler in `internal/worker/watch.go` (contracts/watch-socket.md; research R2). Any other first line → `ERR bad request\n`
- [x] T004 [P] Add loopback port selection in `internal/worker/watch.go` (or a small helper in the same package): try `127.0.0.1:8080`, then increment port up to **64** attempts; return the bound port (FR-014; research R3)

**Checkpoint**: `supervisor watch` with no ID exits **2**. `supervisor watch some-id --fps 0` exits **2**. `CAPTURE` behavior in unit tests still passes if present. User stories can start.

---

## Phase 3: User Story 1 — Watch a running instance in the local browser (Priority: P1) 🎯 MVP

**Goal**: `supervisor watch <instance-id>` prints `http://127.0.0.1:<port>/`, serves multipart JPEG at default **1** fps, and holds until interrupt; interrupt leaves the instance running (FR-001, FR-004, FR-005, FR-006, FR-011).

**Independent Test**: Start one headless instance, run `watch`, open the printed URL within 10 seconds, confirm multipart JPEG, interrupt with exit **0**, `status` still shows the same PIDs running.

### Tests for User Story 1

- [x] T005 [P] [US1] Add Chrome-free tests in `tests/unit/watch_socket_test.go`: fake worker handler accepts `WATCH 1\n` → `OK http://127.0.0.1:<port>/\n` then blocks; `GET /` returns `Content-Type: multipart/x-mixed-replace; boundary=frame` and at least one `image/jpeg` part; `CAPTURE\n` still returns PNG contract per `specs/003-screenshot-cli/contracts/capture-socket.md` on the same listener (watch-socket.md)
- [x] T006 [US1] Add `TestWatchHeadlessPrintsURL` in `tests/integration/watch_test.go` using `requireChrome`, `isolatedEnv`, and `supervisorBin`: `start --headless`, wait until `running`, record `owner_pid` and `browser_pid`, run `watch <id>` in a goroutine, read stdout URL within **10** seconds, `curl --no-buffer` the URL and assert multipart JPEG, send interrupt to watch, assert watch exits **0**, row still `running` with same PIDs (SC-001, SC-008; User Story 1)

### Implementation for User Story 1

- [x] T007 [US1] Implement watch serving in `internal/worker/watch.go`: on `WATCH <fps>`, if already watching return `ERR already watching\n`; bind loopback HTTP; `page.StartScreencast` JPEG on `taskCtx`; ack each `screencastFrame` in a **separate goroutine** (research R4, chromedp #920); emit at most `<fps>` JPEG parts per second via `multipart/x-mixed-replace; boundary=frame`; write `OK http://127.0.0.1:<port>/\n` then hold the Unix connection until client hang-up; on hang-up call `StopScreencast`, close HTTP listener, clear watching flag; do **not** cancel `taskCtx` (FR-005, FR-006)
- [x] T008 [US1] Wire `internal/worker/run.go` so `ServeCapture` passes the screencast closure into the dispatch from T003; on `taskCtx` done, ensure watch listener and HTTP server stop before `remove(reg, id)` (plan.md worker shutdown)
- [x] T009 [US1] In `internal/cli/watch.go`, `Store.View` only: not found / not running before dial (same rules as screenshot). Dial `Layout.CaptureSocket`, send `WATCH <fps>\n`, read `OK` line, print URL trimmed on stdout, block until connection closes or interrupt (reuse signal pattern from `internal/cli/logs.go` if applicable), exit **0** on interrupt while instance still running (research R6; FR-004, FR-011)
- [x] T010 [US1] Set `Short` and `Long` help on `internal/cli/watch.go` for required ID, `--fps` default **1** max **30**, loopback URL, interrupt ends watch (FR-015 partial; User Story 1 scenario 5)

**Checkpoint**: `go test ./tests/integration/ -run TestWatchHeadlessPrintsURL` passes when Chrome is installed. Socket unit test passes without Chrome. MVP is default-fps watch on headless blank page.

---

## Phase 4: User Story 2 — Refuse watch that cannot succeed (Priority: P1)

**Goal**: Missing/extra/blank ID, unknown ID, non-running row, bad worker response, and second concurrent watch fail clearly without a success URL (FR-002, FR-003, FR-007, FR-008, FR-013).

**Independent Test**: `watch` with no ID, `missing-id`, `starting` row, and a second `watch` on an active session; each fails per contracts/cli.md.

### Tests for User Story 2

- [x] T011 [P] [US2] Add tests in `tests/integration/watch_refuse_test.go` without `requireChrome`: no args, blank ID, extra arg → exit **2** no URL; `missing-id` → exit **1** `instance not found`; seeded non-`running` states → exit **1** `instance not running`; while one watch runs, second `watch` same id → exit **1** `already watching`, first watch continues (SC-004, SC-005; User Story 2)

### Implementation for User Story 2

- [x] T012 [US2] Ensure `internal/cli/watch.go` lookup and messages match `specs/018-instance-watch/contracts/cli.md` before dial: `watch failed: <id>: <reason>` exit **1** for worker `ERR`, short read, or dial failure; never print URL unless `OK` line parsed (FR-008; research R6)
- [x] T013 [US2] Enforce single watch in `internal/worker/watch.go`: global per-worker `watching` flag; second `WATCH` returns `ERR already watching\n` without starting HTTP (FR-013; data-model.md exclusivity)

**Checkpoint**: Refuse tests pass without Chrome. US1 watch still works.

---

## Phase 5: User Story 5 — Watch ends when the run ends (Priority: P1)

**Goal**: When the instance stops or worker shuts down, `watch` exits within **5** seconds and the HTTP stream stops (FR-010).

**Independent Test**: Start watch, `stop` the instance from another terminal; watch exits **0** within 5s and URL stops serving.

### Tests for User Story 5

- [x] T014 [US5] Add `TestWatchEndsWhenInstanceStops` in `tests/integration/watch_test.go` with `requireChrome`: start watch, `stop <id>` from test flow, assert watch process exits within **5** seconds with code **0**, subsequent curl to URL fails (SC-003; quickstart Scenario 4)

### Implementation for User Story 5

- [x] T015 [US5] In `internal/worker/watch.go` and `internal/worker/run.go`, close the Unix watch connection from the worker when `taskCtx` ends (stop, crash, entry teardown) so the CLI unblocks without requiring operator interrupt; tear down HTTP and screencast in that path (FR-010; User Story 5 scenarios 1–2)

**Checkpoint**: `TestWatchEndsWhenInstanceStops` passes when Chrome is installed.

---

## Phase 6: User Story 3 — Control update cadence (Priority: P2)

**Goal**: `--fps` **1–30** is passed to worker and throttles HTTP parts; static headless page may emit fewer parts without failure (FR-009; SC-006).

**Independent Test**: Default and `--fps 10` on a changing stand-in page (integration or `slow` tag); invalid fps usage errors.

### Tests for User Story 3

- [x] T016 [P] [US3] Add tests in `tests/unit/watch_fps_test.go` for CLI parsing: default **1**, **30** accepted, **0** and **31** and non-numeric rejected before dial (FR-009)
- [x] T017 [P] [US3] Add `TestWatchCadence` in `tests/integration/watch_test.go` with `//go:build slow` or stand-in page that animates: over **60** seconds average **0.8–1.2** parts/s at default and **8–12** at `--fps 10` (SC-006). Skip in default `go test ./...` if tagged `slow` (quickstart Scenario 2)

### Implementation for User Story 3

- [x] T018 [US3] Pass validated `--fps` from `internal/cli/watch.go` in the `WATCH <fps>\n` line; extend `Long` help with max **30** (FR-009, FR-015)
- [x] T019 [US3] In `internal/worker/watch.go`, throttle outbound multipart parts to `<fps>` per wall-clock second (keep-latest JPEG, drop older); do not treat sparse CDP events as failure on static pages (research R4; User Story 3 scenario 4)

**Checkpoint**: Unit fps tests pass. Slow cadence test passes when `-tags slow` and Chrome present.

---

## Phase 7: User Story 4 — Still capture while watching (Priority: P2)

**Goal**: `screenshot` succeeds while watch is active; watch continues; screenshot mutex does not block screencast loop indefinitely (FR-012; SC-007).

**Independent Test**: watch + screenshot same id; both succeed; watch still serves until interrupt.

### Tests for User Story 4

- [x] T020 [US4] Add `TestScreenshotWhileWatching` in `tests/integration/watch_screenshot_test.go` with `requireChrome`: active watch, run `screenshot <id>`, assert PNG exit **0**, watch still serving, interrupt watch exit **0**, instance still running until `stop` (SC-007; quickstart Scenario 5)

### Implementation for User Story 4

- [x] T021 [US4] In `internal/worker/watch.go` and `internal/worker/capture.go`, keep `CAPTURE` on the existing mutex and **10** second child context; ensure screencast handling does **not** hold that mutex across frame delivery (research R5; FR-012)

**Checkpoint**: `TestScreenshotWhileWatching` passes when Chrome is installed. Spec 003 screenshot tests still pass.

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Root help, quickstart gate, full suite

- [x] T022 [P] Add `watch` to `internal/cli/root.go` root `Short`/`Long` sibling list and extend `tests/integration/root_help_test.go` want list with `watch` (FR-016)
- [x] T023 [P] Walk `specs/018-instance-watch/quickstart.md` Scenarios 1–6 against implemented behavior; headed watch stays manual
- [x] T024 Run `go test ./...` from repository root and fix failures in watch paths (constitution Delivery Workflow)
- [x] T025 CRITICAL: Cite spec FR/task IDs in comments on new behavior in `internal/cli/watch.go`, `internal/worker/watch.go`, and touched lines in `internal/worker/capture.go` / `internal/worker/run.go`, matching existing FR-comment style (Constitution I)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1** → **Phase 2** → user stories → **Polish**
- **US1** after T002–T004. T007 before T008. T008 before T009.
- **US2** after T009 (same `watch.go`)
- **US5** after US1 worker paths (T007, T008)
- **US3** after US1 (fps on working stream)
- **US4** after US1 and stable `CAPTURE` mutex (T007, T021)

### User Story Dependencies

| Story | Depends on | Independent test |
|-------|------------|------------------|
| US1 | Phase 2 | Headless watch prints URL, JPEG stream, interrupt leaves PIDs |
| US2 | US1 CLI dial | Usage, not found, not running, second watch refused |
| US5 | US1 worker | `stop` ends watch within 5s |
| US3 | US1 | `--fps` validation and throttled parts |
| US4 | US1 | Screenshot during watch |

US2/US5/US3/US4 tests in different files can be written in parallel after Phase 2 where marked `[P]`.

### Parallel Opportunities

```text
After T001:
  T002 internal/cli/watch.go + root.go
  T004 port helper (same package as T007; start T004 before T007)

After Phase 2, tests in parallel:
  T005 tests/unit/watch_socket_test.go
  T011 tests/integration/watch_refuse_test.go
  T016 tests/unit/watch_fps_test.go

Implementation sequence:
  T003 → T007 → T008 → T009 → T010 (US1)
  T012, T013 (US2)
  T015 (US5)
  T018, T019 (US3)
  T021 (US4)
```

---

## Parallel Example: User Story 1

```text
T005 socket + MJPEG contract in tests/unit/watch_socket_test.go
T006 TestWatchHeadlessPrintsURL in tests/integration/watch_test.go
```

Write tests first so they fail. Then T007 → T008 → T009 → T010.

---

## Implementation Strategy

### MVP First (User Story 1)

1. T001 → T002, T003, T004
2. T005, T006, then T007 → T008 → T009 → T010
3. Validate quickstart Scenario 1
4. Stop here to demo local watch

### Incremental Delivery

1. US1: loopback watch at default fps (MVP)
2. US2: refuse paths and exclusivity
3. US5: watch follows instance teardown
4. US3: `--fps` up to 30
5. US4: screenshot while watching
6. Polish: root help, `go test ./...`, FR comments

### Suggested order

US1 (P1 MVP) → US2 (P1) → US5 (P1) → US3 (P2) → US4 (P2) → Polish

---

## Notes

- Do not change `start`, `status`, `stop`, `screenshot` contract except shared worker mutex behavior required for FR-012.
- Do not bump `schema_version`. Do not bind `0.0.0.0`.
- Total tasks: **25** (Setup 1, Foundational 3, US1 6, US2 3, US5 2, US3 4, US4 2, Polish 4).

## Phase 9: Convergence

- [x] T026 Add `TestWatchCadence` in `tests/integration/watch_cadence_test.go` with `//go:build slow`: changing stand-in page, assert **0.8–1.2** parts/s over **60** s at default fps and **8–12** at `--fps 10` per SC-006 and quickstart Scenario 2 (missing)
- [x] T027 Add `tests/integration/watch_help_test.go` asserting `watch --help` documents instance ID, `--fps` default **1** and max **30**, loopback URL, and interrupt behavior per FR-015 and quickstart Scenario 6 (partial)
- [x] T028 Treat non-integer `--fps` (e.g. `abc`) as a usage error with exit **2** and `invalid --fps` messaging per FR-009 and `contracts/cli.md`; add integration coverage alongside unit validation (partial)

## Amendment — formerly `specs/021-watch-subcommands-stop-and-ls`

- **Formerly**: `specs/021-watch-subcommands-stop-and-ls`
- **Folded**: 2026-12-01

---
description: "Task list for Watch List and Stop Subcommands (021)"
---

### Tasks: Watch List and Stop Subcommands

**Input**: Design documents from `specs/018-instance-watch/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/cli.md](./contracts/cli.md), [contracts/watch-socket.md](./contracts/watch-socket.md), [quickstart.md](./quickstart.md)

**Tests**: Included. The constitution requires automated CLI coverage before behavior is complete, and the plan names `tests/unit/watch_admin_test.go` and `tests/integration/watch_ls_test.go` / `watch_stop_test.go`. Write a story's tests so they fail before that story's implementation tasks. Default tests must not open a live casino site.

**Organization**: By user story (US1 list, US2 stop one, US3 stop all, US4 help and preserved live watch).

#### Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no unfinished dependencies)
- **[Story]**: US1–US4

#### Path Conventions

Single Go module at repository root: `internal/cli/`, `internal/worker/`, `tests/unit/`, `tests/integration/`, `cmd/supervisor/`. Feature directory `specs/018-instance-watch`. Branch `feature/watch-subcommands`.

---

#### Phase 1: Setup (Shared Infrastructure)

**Purpose**: Lock operator and socket contracts before code changes

- [x] T001 Review `specs/018-instance-watch/contracts/cli.md`, `specs/018-instance-watch/contracts/watch-socket.md`, and `specs/018-instance-watch/research.md`: admin lines `WATCH_STATUS` and `WATCH_STOP`; responses `OK <url>`, `OK none`, `OK stopped`, `ERR`; list stdout `<instance-id>\t<url>` sorted; empty list stderr `No active watch streams.`; `watch stop all` summary `watch stop all: stopped N, skipped M (no active watch or unreachable)`; `instances.json` schema version stays **1**; live `watch <instance-id>` unchanged from 018

---

#### Phase 2: Foundational (Blocking Prerequisites)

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

#### Phase 3: User Story 1 — List active watch streams (Priority: P1) 🎯 MVP

**Goal**: `supervisor watch ls` prints tab-separated active watches for running instances; empty inventory message on stderr (FR-001, FR-002).

**Independent Test**: Two active watches → two stdout lines; interrupt one → list shows one; no watches → `No active watch streams.` exit **0**.

##### Tests for User Story 1

- [x] T009 [P] [US1] Add `tests/integration/watch_ls_test.go` with `requireChrome`: `TestWatchLsTwoActive` starts two headless instances, two background `watch` processes, `watch ls` stdout two lines matching `<id>\thttp://127.0.0.1:` pattern sorted by id; `TestWatchLsEmpty` with no watches stderr `No active watch streams.` exit **0**; unreachable socket on a running row omitted without failing whole command (SC-001, quickstart Scenarios 1)

##### Implementation for User Story 1

- [x] T010 [US1] Create `internal/cli/watch_ls.go` with `newWatchLsCmd()`: `Use: "ls"`, `Args: cobra.NoArgs`, `runWatchLs` does `store.View`, collect `State == registry.StateRunning` IDs sorted lexicographically, dial `registry.Resolve().CaptureSocket(id)`, send `WATCH_STATUS\n`, print stdout line `id+"\t"+url` only when response is `OK http://…`; skip dial errors and `ERR` lines; if zero lines printed stderr `No active watch streams.` and exit **0** (contracts/cli.md)
- [x] T011 [US1] Register `newWatchLsCmd()` from `newWatchCmd()` in `internal/cli/watch.go`; ensure `ls` does not inherit or accept `--fps` on the subcommand

**Checkpoint**: `go test ./tests/integration/ -run TestWatchLs -v` passes when Chrome is installed.

---

#### Phase 4: User Story 2 — Stop one watch HTTP server (Priority: P1)

**Goal**: `supervisor watch stop <instance-id>` ends stream only; blocking `watch` exits **0** within **5** s; instance stays running (FR-003–FR-005).

**Independent Test**: Background `watch`, remote `watch stop <id>`, URL dead, watch process **0**, `status` still running.

##### Tests for User Story 2

- [x] T012 [P] [US2] Add `tests/integration/watch_stop_test.go` with `requireChrome`: `TestWatchStopRemote` background watch, `watch stop id`, watch process exits **0** within **5**s, curl to prior URL fails; `TestWatchStopNotActive` stderr `watch not active:` exit **0**; `TestWatchStopNotFound` missing id exit **1** `instance not found`; usage `watch stop` no args exit **2** (quickstart Scenarios 2–3, 6; SC-002)

##### Implementation for User Story 2

- [x] T013 [US2] Create `internal/cli/watch_stop.go` with `newWatchStopCmd()`: `Use: "stop <instance-id|all>"`, `Args: cobra.ExactArgs(1)`; `runWatchStop` trims id, if `all` delegate to bulk (T016); else `store.View` — missing row stderr `instance not found: %s`, exit **1** empty stdout; dial `WATCH_STOP\n`; `OK stopped` → stderr `stopped watch: %s` exit **0**; `OK none` → stderr `watch not active: %s` exit **0**; else stderr `watch stop failed: %s: …` exit **1** (contracts/cli.md, data-model WatchStopOutcome)
- [x] T014 [US2] Wire `newWatchStopCmd()` from `newWatchCmd()` in `internal/cli/watch.go`; verify `internal/worker/watch.go` `ServeWatchStop` closes holder before writing `OK stopped` so CLI `watch <id>` unblocks with exit **0** (FR-003)

**Checkpoint**: `go test ./tests/integration/ -run 'TestWatchStop(Remote|NotActive|NotFound)' -v` passes when Chrome is installed.

---

#### Phase 5: User Story 3 — Stop every active watch HTTP server (Priority: P1)

**Goal**: `supervisor watch stop all` stops every active watch; summary on stderr; instances keep running (FR-006, FR-007).

**Independent Test**: Two watches → summary `stopped 2`; no watches on running fleet → `stopped 0, skipped N`; zero running rows → `No instances are running.`

##### Tests for User Story 3

- [x] T015 [P] [US3] In `tests/integration/watch_stop_test.go`: `TestWatchStopAllTwo` two watches, `watch stop all` exit **0**, summary contains `stopped 2, skipped 0`, both watch PIDs exit **0**, `watch ls` empty; `TestWatchStopAllNoWatches` two running instances no watch summary `stopped 0, skipped 2`; `TestWatchStopAllNoRunning` fresh state stderr `No instances are running.` exit **0** (quickstart Scenarios 4–5; SC-003)

##### Implementation for User Story 3

- [x] T016 [US3] Implement `runWatchStopAll()` in `internal/cli/watch_stop.go`: one `store.View` snapshot of `running` IDs sorted; if `len==0` stderr `No instances are running.` return nil; loop calling single-id stop logic without re-checking not-found; increment `stopped` vs `skipped` per data-model.md (`not_active` and unreachable dial → skipped); operational `watch stop failed` → exit **1** after loop; print stderr summary `watch stop all: stopped %d, skipped %d (no active watch or unreachable)` (contracts/cli.md; research R7)
- [x] T017 [US3] Ensure literal token `all` on `watch stop` is not validated as instance ID via `singlePathSegment` before bulk branch (same pattern as `stopAllToken` in `internal/cli/stop.go`)

**Checkpoint**: `go test ./tests/integration/ -run TestWatchStopAll -v` passes when Chrome is installed.

---

#### Phase 6: User Story 4 — Discover subcommands and preserve live watch (Priority: P2)

**Goal**: Help documents ls/stop/all; root help updated; `watch <id>` behavior unchanged from 018 (FR-008–FR-010).

**Independent Test**: `watch --help` lists subcommands; `watch <id>` still prints URL; `root help` mentions management.

##### Tests for User Story 4

- [x] T018 [P] [US4] Extend `tests/integration/watch_help_test.go`: `watch --help` contains `ls`, `stop`, `stop all`, `--fps`; `watch ls --help` and `watch stop --help` non-empty; `tests/integration/root_help_test.go` `watch` line mentions list or stop (FR-009, SC-005)

##### Implementation for User Story 4

- [x] T019 [US4] Set `Short`/`Long` on `internal/cli/watch_ls.go` and `internal/cli/watch_stop.go` per `specs/018-instance-watch/contracts/cli.md` (instances keep running, `all` keyword)
- [x] T020 [US4] Update parent `Short` on `internal/cli/watch.go` and root listing in `tests/integration/root_help_test.go` expected strings if `internal/cli/root.go` does not auto-derive Short (FR-010)

**Checkpoint**: Help tests pass. Full `go test ./tests/integration/ -run Watch -v` green with Chrome.

---

#### Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Regression and manual validation

- [x] T021 Run `go test ./tests/unit/...` and `go test ./tests/integration/ -run 'Watch|RootHelp' -v`; fix any regressions in `tests/integration/watch_test.go`, `watch_refuse_test.go`, `watch_screenshot_test.go` from Cobra routing (`watch <id>` must not match subcommand names)
- [x] T022 Walk `specs/018-instance-watch/quickstart.md` scenarios 1–7; note gaps in plan or contract if automated tests do not yet cover scenario 5 empty-running snapshot wording

---

#### Dependencies & Execution Order

##### Phase Dependencies

- **Phase 1** → **Phase 2** (foundation blocks all stories)
- **Phase 3 (US1)** after Phase 2 — MVP list only needs admin status path
- **Phase 4 (US2)** after Phase 2 — needs `WATCH_STOP` + holder registry
- **Phase 5 (US3)** after T013–T014 (reuses single-id stop)
- **Phase 6 (US4)** can parallelize with late US3 once commands exist
- **Phase 7** after desired stories complete

##### User Story Dependencies

| Story | Depends on |
|-------|------------|
| US1 | Phase 2 only |
| US2 | Phase 2 only |
| US3 | US2 single-id stop helper |
| US4 | US1–US3 commands registered (help text only) |

##### Parallel Opportunities

- **T006** and **T008** parallel after T002–T005 design is clear
- **T009**, **T012**, **T015**, **T018** integration test files parallel before implementation
- **US1** and **US2** implementation parallel if two developers (different CLI files) after Phase 2

##### Parallel Example: After Phase 2

```bash
### Tests in parallel:
go test -c ./tests/integration/   # while writing watch_ls_test.go and watch_stop_test.go

### Stories in parallel:
### Dev A: T010–T011 (watch_ls.go)
### Dev B: T013–T014 (watch_stop.go single-id)
```

---

#### Implementation Strategy

##### MVP First (User Story 1 only)

1. Complete Phase 1–2
2. Complete Phase 3 (US1)
3. **STOP and VALIDATE**: `watch ls` with one active watch

##### Incremental Delivery

1. Foundation → **US1** list → **US2** remote stop → **US3** bulk → **US4** help → Polish

##### Suggested MVP scope

**User Story 1** (`watch ls`) — smallest operator-visible slice after foundation.

---

#### Notes

- Cite spec scenario or FR in commit messages (constitution I)
- Do not bump registry `schema_version`
- Workers built before this feature return `ERR bad request` for admin lines until instance restart (contracts compatibility)
- Task count: **22** total — Setup **1**, Foundational **7**, US1 **3**, US2 **3**, US3 **3**, US4 **3**, Polish **2**

#### Phase 8: Convergence

- [x] T023 Add `TestWatchStopRemoteStillRunning` assertion in `tests/integration/watch_stop_test.go`: after `watch stop`, run one-shot `status` and confirm instance ID still `running` per SC-002 and User Story 2 acceptance scenario 1 (partial)
- [x] T024 Extend `tests/integration/watch_help_test.go` with non-empty `watch ls --help` and `watch stop --help` checks (content includes tab-separated list and `all` token); extend `tests/integration/root_help_test.go` to assert root `watch` short text mentions list and stop per FR-009, FR-010, and completed T018 claim (partial)
- [x] T025 Add `TestScreenshotAfterWatchStop` in `tests/integration/watch_stop_test.go` with `requireChrome`: start watch, `watch stop`, then `screenshot <id>` exits 0 with PNG stdout per FR-011 (partial)
- [x] T026 In `TestWatchStopAllTwo` in `tests/integration/watch_stop_test.go`, wait for both background `watch` processes to exit 0 within 5s after `watch stop all` per User Story 3 acceptance scenario 1 (partial)
