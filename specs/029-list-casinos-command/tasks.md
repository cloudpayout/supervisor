---

description: "Task list for feature 029-list-casinos-command (List Supported Casinos and Games Command)"
---

# Tasks: List Supported Casinos and Games Command

**Input**: Design documents from `/specs/029-list-casinos-command/`  
**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [contracts/cli-casinos.md](contracts/cli-casinos.md)

**Tests**: Included per `spec.md` (`SC-001`–`SC-005`) and Constitution v1.4.0 (default fast suite `go test ./...`, strictly offline with zero browser launches).

**Organization**: Tasks are grouped by user story so each increment can be implemented and verified independently.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: User story label (`US1`, `US2`, `US3`) for user story phases only
- Exact repository-relative file paths included in every task

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm clean starting state on the default fast test suite before making edits.

- [X] T001 Run `go test ./...` from repository root to verify baseline fast test suite passes before edits in `go.mod` workspace

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Authoritative single-source-of-truth catalog listing and multi-game accessor in `internal/casino` shared by `supervisor casinos`, `start`, and `session info`.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [X] T002 Refactor `internal/casino/catalog.go` to store supported casinos in one authoritative package slice used by both `Lookup(id string)` and a new `List() []Casino` (returning an alphabetically sorted defensive copy), add optional `Games []string` on `Casino`, and add `(c Casino) AvailableGames() []string` returning sorted unique non-empty game identifiers (`FR-003`, `FR-004`, `FR-005`, `FR-006`, `FR-007`)
- [X] T003 Extend `tests/unit/catalog_test.go` to verify `casino.List()` matches `casino.Lookup()` for every supported casino, returns sorted defensive copies, enforces lowercase ASCII `a-z` casino and game identifiers, and covers `Casino.AvailableGames()` for zero games, single `Game`, multiple unsorted `Games`, and duplicate elimination (`FR-006`, `FR-007`)

**Checkpoint**: Foundation ready — `internal/casino` exposes one authoritative sorted catalog and multi-game accessor with full unit coverage.

---

## Phase 3: User Story 1 - List all supported casinos and their available games (Priority: P1) 🎯 MVP

**Goal**: Running `supervisor casinos` outputs a deterministic plain-text tree (`<casino>` followed by ` - <game>` child lines, with no child lines for casinos without runnable games) sorted alphabetically by casino and game identifier, and exits `0` with empty stderr.

**Independent Test**: Run `go test ./tests/unit -run TestFormatCasinos` and `go test ./tests/integration -run TestCasinosCommandList` to verify exact stdout tree (`brazino\nonewin\n - aviator\n`), multi-game sorting, empty-catalog fallback, determinism, and empty stderr.

### Implementation for User Story 1

- [X] T004 [US1] Implement `FormatCasinos(casinos []casino.Casino) string` (plain-text `<casino>` / ` - <game>` tree sorted ascending, no child lines for zero-game casinos, and `No casinos are supported.\n` when empty) and `newCasinosCmd()` (`cobra.NoArgs`, writing `FormatCasinos(casino.List())` to stdout) in `internal/cli/casinos.go` per `specs/029-list-casinos-command/contracts/cli-casinos.md` (`FR-001`–`FR-007`, `FR-011`, `FR-012`)
- [X] T005 [US1] Register `newCasinosCmd()` on the root Cobra command in `internal/cli/root.go` (`FR-001`, `FR-010`)

### Tests & Verification for User Story 1

- [X] T006 [P] [US1] Add unit tests for `cli.FormatCasinos` covering the current catalog (`brazino\nonewin\n - aviator\n`), unsorted multi-game casinos sorted alphabetically, zero-game casinos with no child lines, empty-catalog message (`No casinos are supported.\n`), determinism, and absence of ANSI escape sequences in `tests/unit/casinos_format_test.go` (`FR-002`–`FR-005`, `FR-011`, `FR-012`)
- [X] T007 [P] [US1] Add fast CLI integration tests in `tests/integration/casinos_test.go` verifying `supervisor casinos` exits `0`, prints exact `brazino\nonewin\n - aviator\n` on stdout with empty stderr, and produces byte-for-byte identical output across repeated invocations (`SC-001`, `SC-002`)

**Checkpoint**: User Story 1 (MVP) is complete and independently verifiable via unit and fast CLI integration tests.

---

## Phase 4: User Story 2 - Run offline without browsers, sessions, or prior state (Priority: P2)

**Goal**: `supervisor casinos` runs completely offline and read-only with no browser installed, no session files, and no state directory created, and leaves any existing `instances.json` registry completely untouched.

**Independent Test**: Run `go test ./tests/integration -run TestCasinosCommandOfflineAndReadOnly` to confirm success in an empty environment with no Chrome/PATH browser and zero filesystem writes, plus byte-for-byte preservation of an existing `instances.json`.

### Tests & Verification for User Story 2

- [X] T008 [US2] Add fast CLI integration tests in `tests/integration/casinos_test.go` verifying `supervisor casinos` succeeds with empty `PATH` and unset `CHROME_PATH`, no session files, and non-existent `XDG_STATE_HOME` / `XDG_DATA_HOME` directories (asserting zero directories or files are created), and verifying a pre-existing `instances.json` registry remains byte-for-byte unchanged (`FR-008`, `SC-003`)

**Checkpoint**: User Stories 1 and 2 are both complete and independently verifiable.

---

## Phase 5: User Story 3 - Discover usage via help and handle invalid invocations clearly (Priority: P3)

**Goal**: Operators discover `casinos` from root help, understand the tree format and zero-game behavior from `supervisor casinos --help`, and receive Supervisor's standard exit-`2` usage error with empty stdout on unexpected arguments or unknown flags.

**Independent Test**: Run `go test ./tests/integration -run 'TestRootHelpNoCompletion|TestCasinosCommandHelp|TestCasinosCommandUsageErrors'` to verify root help, command help wording, and exit-`2` usage refusals.

### Implementation for User Story 3

- [X] T009 [US3] Refine `Short` and `Long` help text on `newCasinosCmd()` in `internal/cli/casinos.go` so `supervisor casinos --help` explicitly documents purpose, `<casino>` / ` - <game>` tree layout, no child lines for casinos with zero available games, offline/read-only behavior, and that no positional arguments are accepted (`FR-010`, `SC-005`)

### Tests & Verification for User Story 3

- [X] T010 [P] [US3] Update `TestRootHelpNoCompletion` to assert `casinos` appears in root help (`supervisor`, `supervisor help`, `supervisor --help`) in `tests/integration/root_help_test.go` (`FR-010`)
- [X] T011 [P] [US3] Add fast CLI integration tests in `tests/integration/casinos_test.go` covering `supervisor casinos --help`, `supervisor help casinos`, unexpected positional arguments (`supervisor casinos onewin`, `supervisor casinos a b`), and unknown flags (`supervisor casinos --unknown`, `supervisor casinos -x`) asserting exit `2`, 0-byte stdout, and actionable stderr (`FR-009`, `FR-010`, `SC-004`, `SC-005`)

**Checkpoint**: All three user stories are complete and independently verifiable.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Final full-suite verification against Constitution v1.4.0 fast test gate.

- [X] T012 Run full default fast verification suite (`go test ./...`) from repository root and confirm 100% pass with zero browser launches in `go.mod` workspace

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately (`T001`).
- **Foundational (Phase 2)**: Depends on Phase 1 (`T001`). `T002` → `T003`. **BLOCKS** Phase 3+.
- **User Story 1 (Phase 3)**: Depends on Phase 2 (`T002`, `T003`). `T004` → `T005`, then `T006` and `T007` can run in parallel.
- **User Story 2 (Phase 4)**: Depends on Phase 3 (`T004`, `T005`, `T007` since `T008` extends `tests/integration/casinos_test.go`).
- **User Story 3 (Phase 5)**: Depends on Phase 3 (`T004`, `T005`). `T009` runs first, then `T010` and `T011` can run in parallel (after `T008` if editing `tests/integration/casinos_test.go` sequentially).
- **Polish (Phase 6)**: Depends on Phases 3, 4, and 5 (`T012`).

### Parallel Opportunities

- **Within US1 (Phase 3)**: After `T004` and `T005`, `T006` (`tests/unit/casinos_format_test.go`) and `T007` (`tests/integration/casinos_test.go`) touch distinct files and can run in parallel.
- **Within US3 (Phase 5)**: After `T009`, `T010` (`tests/integration/root_help_test.go`) and `T011` (`tests/integration/casinos_test.go`) touch distinct files and can run in parallel.

---

## Parallel Example: User Story 1

```text
# After T004 (internal/cli/casinos.go) and T005 (internal/cli/root.go) complete, run US1 tests in parallel:
- T006 [US1] tests/unit/casinos_format_test.go
- T007 [US1] tests/integration/casinos_test.go
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 (`T001`) + Phase 2 (`T002`–`T003`).
2. Complete Phase 3 (`T004`–`T007`).
3. **STOP and VALIDATE**: Run `go test ./tests/unit ./tests/integration -run 'TestCatalog|TestFormatCasinos|TestCasinosCommandList'`.

### Incremental Delivery

1. Phase 1 + Phase 2 → Single authoritative catalog with `List()` and `AvailableGames()`.
2. Phase 3 (US1) → Working `supervisor casinos` tree command and core unit/CLI tests (MVP).
3. Phase 4 (US2) → Offline/no-browser/no-filesystem-write and registry-preservation tests verified.
4. Phase 5 (US3) → Help wording refined and root help + usage-error CLI tests verified.
5. Phase 6 (Polish) → Full `go test ./...` fast suite verified green.

---

## Notes

- All tasks follow strict Spec Kit checklist format (`- [ ] T### [P?] [US#?] Description with file path`).
- Default verification gate is `go test ./...` (fast suite, no browsers); no `-tags slow` browser tests are needed for this offline command.
- Do not commit session files, live screenshots, or secrets.
