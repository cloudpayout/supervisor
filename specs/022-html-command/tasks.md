---
description: "Task list for HTML Page Save CLI (022)"
---

# Tasks: HTML Page Save CLI

**Input**: Design documents from `specs/022-html-command/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/cli.md](./contracts/cli.md), [contracts/capture-socket.md](./contracts/capture-socket.md), [quickstart.md](./quickstart.md)

**Tests**: Included. The constitution requires automated CLI coverage before behavior is complete. The plan names unit and integration tests. Default tests must not open a live casino. Write each story's tests so they fail before that story's implementation tasks.

**Organization**: By user story (US1 save bundle P1, US2 refuse save P1, US3 choose parent directory P2).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no unfinished dependencies)
- **[Story]**: US1, US2, or US3

## Path Conventions

Single Go module at repository root: `internal/cli/`, `internal/worker/`, `internal/registry/`, `tests/unit/`, `tests/integration/`, `cmd/supervisor/`. Git branch `022-html-command`. Feature directory `specs/022-html-command`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Lock operator and socket contracts before editing code

- [x] T001 Review specs/022-html-command/contracts/cli.md, specs/022-html-command/contracts/capture-socket.md, and specs/022-html-command/research.md: worker-owned bundle via `HTML_SAVE\n` tar (max 64 MiB); stdout prints bundle **directory** path; parent `-o` is not the host folder; usage exit 2; `instances.json` schema version stays 1; no overwrite of existing host directories; best-effort assets omit failures silently (FR-005a)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Command registration and socket dispatch hook shared by every story

**⚠️ CRITICAL**: No user story work begins until this phase is complete

- [x] T002 [P] Register `newHTMLCmd()` from `internal/cli/root.go` and add `internal/cli/html.go` with `Use: "html <instance-id>"`, `Args: cobra.ExactArgs(1)`, and trimmed-empty ID returning `fmt.Errorf("instance ID required")` for exit 2 via `isUsageError`. Do not read stdin (data-model.md: "Non-empty after trim"; FR-002)
- [x] T003 [P] Extend `serveSocketConn` in `internal/worker/capture.go` to recognize exact line `HTML_SAVE` (after trim) before watch/admin branches; unknown lines remain `ERR bad request\n`. Add `serveHTMLSaveConn` stub returning `ERR not implemented\n` until T009 (specs/022-html-command/contracts/capture-socket.md)

**Checkpoint**: `supervisor html` with no ID exits 2. `HTML_SAVE` dials do not break existing `CAPTURE` / `WATCH` behavior. User stories can start.

---

## Phase 3: User Story 1 — Save the current page source (Priority: P1) 🎯 MVP

**Goal**: `supervisor html <instance-id>` creates a host-named bundle directory under the cwd with `index.html`, `frames/`, `assets/`, and `manifest.json`, prints that directory on stdout within 15 seconds, and leaves the instance running (FR-001, FR-005, FR-006, FR-007, FR-012).

**Independent Test**: Start one headless instance, wait until `running`, run `html` with that ID, confirm exit 0, stdout is one directory path, bundle layout exists, same PIDs on `status`.

### Tests for User Story 1

- [x] T004 [P] [US1] Add Chrome-free socket tests in `tests/unit/html_socket_test.go`: fake handler serves tar on `HTML_SAVE\n`; success is `OK <nbytes>\n` plus tar bytes; payload over 64 MiB or wrong first line yields `ERR <reason>\n` with no body (contracts/capture-socket.md)
- [x] T005 [P] [US1] Add `TestHTMLDefaultBundle` in `tests/integration/html_test.go` using `requireChrome`, `isolatedEnv`, and `supervisorBin`: `start --headless`, wait for `running`, record PIDs, run `html <id>`, assert exit 0 within 15s, stdout path is a directory containing `index.html` and `manifest.json`, `frames/` and `assets/` exist, instance still `running` with same PIDs (SC-001, SC-003; User Story 1 scenario 1)
- [x] T006 [US1] Add `TestHTMLDisambiguatedFolder` in `tests/integration/html_test.go`: two consecutive `html` runs on the same instance assert two distinct sibling directories under cwd, first unchanged, both exit 0 (FR-008, SC-006; User Story 1 scenario 6)

### Implementation for User Story 1

- [x] T007 [US1] Implement `HTMLSave(ctx context.Context) ([]byte, error)` in `internal/worker/html_save.go`: outer HTML for main tab, depth-first accessible frames as `frames/NNN.html`, best-effort assets under `assets/`, `manifest.json` with `page_url`; enforce 64 MiB tar cap; 12s child of `taskCtx` (research R3, R4; FR-005, FR-005a)
- [x] T008 [US1] Wire `CaptureHandlers` in `internal/worker/run.go` so `HTMLSave` is passed to `ServeCapture` alongside existing `Capture` (no second listener)
- [x] T009 [US1] Implement `serveHTMLSaveConn` in `internal/worker/capture.go`: mutex with `CAPTURE`, call `HTMLSave`, write `OK <nbytes>\n` + tar or `ERR <one line>\n` (contracts/capture-socket.md)
- [x] T010 [US1] Add host directory naming and tar unpack in `internal/cli/html_bundle.go`: derive folder name from `manifest.page_url` (FR-006), disambiguate with `-YYYYMMDD-HHMMSS` local time then numeric suffix (FR-008), `MkdirTemp` under parent then `Rename` to final name; `RemoveAll` temp on failure (FR-011; research R5)
- [x] T011 [US1] In `internal/cli/html.go`, `View` registry, dial capture socket with 15s budget when `running`, read tar, call publish helper, print only bundle directory path on stdout (FR-004, FR-005, FR-012)
- [x] T012 [US1] Set `Short` and `Long` in `internal/cli/html.go` per FR-013 for ID, default parent cwd, bundle layout, disambiguation, best-effort assets (defer full `-o` wording to T020)

**Checkpoint**: `go test ./tests/integration/ -run 'TestHTMLDefaultBundle|TestHTMLDisambiguatedFolder'` passes with Chrome. Socket unit test passes without Chrome.

---

## Phase 4: User Story 2 — Refuse a save that cannot succeed (Priority: P1)

**Goal**: Bad invocation, unknown ID, non-running row, or failed save exits with correct code and creates no final host directory (FR-004, FR-010, FR-011).

**Independent Test**: `html` with no/extra args, `missing-id`, non-running row, and simulated worker failure each fail with no bundle directory at the host name.

### Tests for User Story 2

- [x] T013 [P] [US2] Add `tests/integration/html_refuse_test.go` without Chrome: arity and blank ID exit 2; `html missing-id` → `instance not found` exit 1; seeded non-`running` row → `instance not running` exit 1; no host directory created (contracts/cli.md; SC-002, SC-004)
- [x] T014 [P] [US2] Add Chrome-free `tests/unit/html_publish_test.go`: when tar invalid, rename fails, or dial errors, temp tree removed and no final host directory; existing directory bytes unchanged (FR-011; User Story 2 scenario 4)

### Implementation for User Story 2

- [x] T015 [US2] In `internal/cli/html.go`, before dial: no row → `instance not found: <id>` exit 1; `state != running` → `instance not running: <id>` exit 1; `View` only, no `Apply`, no bundle (research R6; FR-010)
- [x] T016 [US2] Map worker/socket/unpack/publish failures to `html failed: <id>: <reason>` exit 1; no stdout path; no partial host-named directory left as success (FR-011; contracts/cli.md)

**Checkpoint**: Refuse and publish unit tests pass without Chrome. Successful US1 still leaves instance running.

---

## Phase 5: User Story 3 — Choose where the bundle is saved (Priority: P2)

**Goal**: `-o` / `--output` sets parent directory; bundle only under that parent; invalid parent rejected; help documents flag (FR-003, FR-009, SC-005).

**Independent Test**: `html <id> -o captures` creates bundle only under `captures/`; cwd unchanged; bad parent fails before success.

### Tests for User Story 3

- [x] T017 [P] [US3] Add `tests/unit/html_output_test.go` for exported parent-dir helper in `internal/cli/html_bundle.go`: relative joins cwd; absolute unchanged; parent missing, not a directory, blank `-o` rejected with no bundle (data-model.md parent_dir rules; FR-009)
- [x] T018 [P] [US3] Add `TestHTMLOutputParent` in `tests/integration/html_output_test.go` with `requireChrome`: `-o ./captures` prints bundle path under `captures/`, no extra folder in cwd; disambiguation under `-o` leaves prior folder intact (SC-005; quickstart Scenario 2)

### Implementation for User Story 3

- [x] T019 [US3] Add `--output` / `-o` in `internal/cli/html.go`: blank flag usage error exit 2; validate parent before dial; default parent cwd when omitted (FR-003, FR-009)
- [x] T020 [US3] Extend `Long` help in `internal/cli/html.go` for `--output` / `-o` as parent directory relative or absolute (User Story 3 scenario 4; FR-013)

**Checkpoint**: Output unit and integration tests pass. Help covers ID, bundle layout, and `-o`.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Frames/assets integration smoke and full-suite gate

- [x] T021 [P] Add `TestHTMLFramesAndAssets` in `tests/integration/html_fixture_test.go` with `requireChrome`: navigate instance to a local/test fixture page with one readable iframe and one loadable asset (test helper only, no live casino); assert non-empty `frames/` and command exit 0 even when a broken asset URL is present (SC-007, SC-008; quickstart Scenario 4)
- [x] T022 [P] Walk `specs/022-html-command/quickstart.md` Scenarios 1–5 against implemented behavior; note gaps in tasks or code
- [x] T023 Run `go test ./...` from repository root and fix failures on html paths (constitution Delivery Workflow)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1** → **Phase 2** → user stories → **Polish**
- **US1**: T007–T009 worker before T011 dial; T010 before T011; T002–T003 before T011
- **US2**: T015–T016 after T011 on `internal/cli/html.go`
- **US3**: T019–T020 after T016
- **Polish** after US1–US3

### User Story Dependencies

| Story | Depends on | Independent test |
|-------|------------|------------------|
| US1 | T002, T003 | Headless `html <id>` creates bundle dir + `index.html`; instance stays running; second run disambiguates |
| US2 | T011 | Usage, not found, not running, failed publish: no host directory |
| US3 | T015 | `-o` parent only; bad parent refused |

### Parallel Opportunities

```text
After T001:
  T002 internal/cli/root.go + html.go
  T003 internal/worker/capture.go

After Phase 2, tests in parallel (separate files):
  T004 tests/unit/html_socket_test.go
  T005, T006, T018 tests/integration/html_test.go / html_output_test.go
  T013 tests/integration/html_refuse_test.go
  T014 tests/unit/html_publish_test.go
  T017 tests/unit/html_output_test.go
  T021 tests/integration/html_fixture_test.go

Worker sequential: T007 → T008 → T009
CLI sequential: T010 → T011 → T015 → T016 → T019 → T020
```

---

## Parallel Example: User Story 1

```text
T004 socket contract in tests/unit/html_socket_test.go
T005 default bundle in tests/integration/html_test.go
```

Then T007 → T008 → T009 (worker), then T010 → T011 → T012 (CLI).

---

## Implementation Strategy

### MVP First (User Story 1)

1. T001 → T002 and T003
2. T004–T006 (failing tests), then T007 → T012
3. Validate quickstart Scenario 1
4. Stop: default-path page bundle

### Incremental Delivery

1. US1: bundle in cwd + disambiguation
2. US2: refuse paths and no partial directory
3. US3: `-o` parent directory
4. Polish: fixture test, quickstart, `go test ./...`

### Suggested order

US1 (P1 MVP) → US2 (P1) → US3 (P2) → Polish

---

## Notes

- Cite spec IDs in commits (FR-001, User Story 1, etc.).
- Do not change `start`, `status`, `stop`, `screenshot` behavior, Chrome allocator, or `schema_version`.
- `html` not-found is exit 1 (like `screenshot`). Operational prefix is `html failed:` not `screenshot failed:`.
- Total tasks: **23** (Setup 1, Foundational 2, US1 9, US2 4, US3 4, Polish 3).