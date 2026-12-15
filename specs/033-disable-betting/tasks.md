---

description: "Actionable task list for 033-disable-betting implementation"
---

# Tasks: Disable Real-Money Betting

**Input**: Design documents from `/specs/033-disable-betting/`

**Prerequisites**: `plan.md` (required), `spec.md` (required for user stories), `data-model.md`, `contracts/session-file.md`, `contracts/strategy-execution.md`

**Tests**: Included per `spec.md` (FR-012, User Story 4) and Constitution v1.4.0 (default fast suite `go test ./...` with zero browser launches, plus `//go:build slow` browser stand-in tests).

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., `US1`, `US2`, `US3`, `US4`)
- Exact file paths are included in every task description

## Path Conventions

- Single Go CLI repository (`github.com/cloudpayout/supervisor`): `cmd/supervisor/`, `internal/`, `tests/unit/`, `tests/integration/`

---

## Phase 1: Setup (Shared Baseline)

**Purpose**: Verify a clean fast-suite baseline before amending the session contract and strategy runner.

- [X] T001 Run default fast test suite (`go test ./...`) from repository root to confirm a clean pre-change baseline across `internal/` and `tests/`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Amend the shared session file contract (`internal/session/file.go`) and update existing test session fixtures so all existing tests stay valid under mandatory top-level `"disable_betting"`.

**⚠️ CRITICAL**: No user story work can begin until `internal/session/file.go` parses mandatory `"disable_betting"` and existing fixtures include it.

- [X] T002 Add exported `DisableBetting bool` to `PlayPreferences` and enforce mandatory top-level JSON boolean `"disable_betting"` in `Parse` via `parseDisableBetting` in `internal/session/file.go` (omitted or `null` → `"disable_betting is required"`; any non-boolean such as string, number, array, or object → `"disable_betting must be a boolean"`; preserve `DisallowUnknownFields()`; never leak cookie values in errors)
- [X] T003 [P] Update existing valid casino session JSON fixtures in `tests/unit/session_file_test.go` to include `"disable_betting":false`
- [X] T004 [P] Update `casinoSessionFile` and `casinoSessionFileSecure` helpers in `tests/integration/casino_helpers_test.go` to include `"disable_betting":false`
- [X] T005 [P] Update hardcoded casino session JSON literals in existing fast-compiled integration test files (`tests/integration/aviator_bet_amount_test.go`, `tests/integration/casino_usage_test.go`, `tests/integration/game_scores_accumulated_test.go`, `tests/integration/game_scores_refuse_test.go`, `tests/integration/luckyjet_parse_fast_test.go`, `tests/integration/onewin_aviator_autocashout_test.go`, `tests/integration/session_info_balance_slow_test.go`, `tests/integration/session_info_help_test.go`, `tests/integration/start_flags_test.go`, `tests/integration/start_help_test.go`, `tests/integration/strategy_refuse_test.go`, `tests/integration/strategy_stop_test.go`, `tests/integration/strategy_threelow_test.go`) to include `"disable_betting":false`
- [X] T006 [P] Update hardcoded casino session JSON literals in existing `//go:build slow` integration test files (`tests/integration/auto_reload_slow_test.go`, `tests/integration/casino_screenshot_test.go`, `tests/integration/casino_secrets_test.go`, `tests/integration/casino_start_test.go`, `tests/integration/game_scores_concurrent_test.go`, `tests/integration/game_scores_delay_test.go`, `tests/integration/game_scores_empty_test.go`, `tests/integration/game_scores_test.go`, `tests/integration/onewin_aviator_confirmation_test.go`, `tests/integration/onewin_aviator_currency_fail_test.go`, `tests/integration/onewin_aviator_entering_test.go`, `tests/integration/onewin_aviator_game_config_test.go`, `tests/integration/onewin_aviator_live_frame_test.go`, `tests/integration/onewin_aviator_prefs_test.go`, `tests/integration/onewin_aviator_ready_test.go`, `tests/integration/onewin_aviator_slow_currency_test.go`, `tests/integration/onewin_luckyjet_test.go`, `tests/integration/onewin_start_test.go`, `tests/integration/reload_slow_test.go`, `tests/integration/strategy_states_test.go`) to include `"disable_betting":false`

**Checkpoint**: Foundation ready — mandatory `"disable_betting"` parses cleanly and all existing fixtures compile and pass.

---

## Phase 3: User Story 1 - Run a strategy safely with betting disabled (Priority: P1) 🎯 MVP

**Goal**: Ignore every triggered strategy `bet` directive when `"disable_betting": true` while preserving round evaluation, block advancement (`wait`, `when`, `skip`, multi-block, `loop`), single-round dedup, per-round drift safety stops, full `waiting` → `careful` → `betting` state transitions, and non-secret `"strategy bet ignored"` log notices.

**Independent Test**: Run `go test ./internal/worker/...` proving `disableBetting: true` invokes `placeBet` 0 times (even if `placeBet` returns an error), transitions `waiting` → `careful` → `betting` → `waiting`, logs `"strategy bet ignored"` (never `"strategy bet placed"`), advances cleanly through single-block, multi-block, `loop`, and `skip` programs, still stops immediately on per-round drift, and keeps `disableBetting: false` 100% unchanged.

### Implementation & Unit Tests for User Story 1

- [X] T007 [US1] Add `disableBetting bool` to `strategyRunnerDeps`, `RunStrategy`, and `RunStrategyForGame` in `internal/worker/strategy.go`; in `runStrategyWithDeps`, when `deps.disableBetting` is `true` and a `bet` directive passes the single-round dedup guard, skip `deps.placeBet(ctx)`, set `lastBetRoundLen = lastLen`, call `emitState(strategy.StateBetting)`, emit `"strategy bet ignored"` via `notice` (or `os.Stderr` fallback), never emit `"strategy bet placed"`, and continue looping
- [X] T008 [US1] Pass `prefs.DisableBetting` into `RunStrategyForGame` in `internal/worker/run.go` (depends on T007)
- [X] T009 [US1] Add unit tests in `internal/worker/strategy_test.go` covering `disableBetting: true` (single-block `waiting` → `careful` → `betting` → `waiting`, multi-block and `loop` advancement, `skip` directive emitting neither placed nor ignored notice, zero `placeBet` calls even when `placeBet` errors, single-round dedup guard, per-round pane drift still calling `stop()`) and `disableBetting: false` parity (depends on T007)

**Checkpoint**: User Story 1 (MVP) is complete and independently verifiable via `go test ./internal/worker/...`.

---

## Phase 4: User Story 2 - Require explicit betting selection and refuse missing or invalid values (Priority: P1)

**Goal**: Document mandatory `"disable_betting"` in `supervisor start --help` and prove strict parse validation across `onewin` and `brazino` (rejecting omitted, `null`, and non-boolean values with zero instances created and zero cookie secret leakage, while leaving blank starts unchanged).

**Independent Test**: Run `go test ./tests/unit/... ./tests/integration/...` proving `session.Parse` and `supervisor start` accept boolean `true`/`false`, reject omitted/`null`/string/number/array/object values with zero registry rows and zero secret leakage, keep blank starts unaffected, and document `"disable_betting"` in `supervisor start --help`.

### Implementation & Tests for User Story 2

- [X] T010 [P] [US2] Update `newStartCmd()` `Long` help text in `internal/cli/start.go` to document mandatory top-level `"disable_betting"` boolean (`true` ignores strategy `bet` directives; `false` executes strategy `bet` directives normally) with zero new CLI commands or flags
- [X] T011 [P] [US2] Add unit tests in `tests/unit/session_file_test.go` for `"disable_betting": true` and `"disable_betting": false` on `onewin` (`aviator`, `luckyjet`, including `"demo": true` + `"disable_betting": true`) and `brazino` (`aviator`), plus parse-failure cases for omitted `"disable_betting"`, `"disable_betting": null`, `"true"`, `"false"`, `0`, `1`, `[]`, and `{}` asserting exact error messages (`disable_betting is required` / `disable_betting must be a boolean`) and zero cookie secret leakage
- [X] T012 [P] [US2] Create fast CLI parse-refusal and help integration tests in `tests/integration/disable_betting_fast_test.go` verifying `supervisor start` refuses omitted, `null`, and non-boolean `"disable_betting"` on both `onewin` and `brazino` with zero registry rows created and zero cookie secrets leaked, blank `supervisor start` remains unaffected, and `supervisor start --help` mentions `"disable_betting"` (depends on T010 for help assertion)

**Checkpoint**: User Stories 1 and 2 are complete and independently verified via fast tests (`go test ./...`).

---

## Phase 5: User Story 3 - Preserve `disable_betting` across reloads, casinos, games, and display modes (Priority: P2)

**Goal**: Prove `PlayPreferences.DisableBetting` serializes and round-trips faithfully inside in-memory `session.Snapshot` payloads over the reload Unix socket and stdin pipe so `supervisor reload` preserves `"disable_betting": true` even after the original session file is deleted.

**Independent Test**: Run `go test ./tests/unit/...` verifying `session.EncodeSnapshot`/`DecodeSnapshot` and the reload Unix socket round-trip preserve `Prefs.DisableBetting: true` (and `false`) across `onewin` and `brazino` without leaking cookie secrets.

### Tests for User Story 3

- [X] T013 [P] [US3] Add snapshot serialization unit tests in `tests/unit/session_file_test.go` verifying `session.EncodeSnapshot` and `session.DecodeSnapshot` preserve `Prefs.DisableBetting: true` and `false` across `onewin` (`aviator`, `luckyjet`) and `brazino` (`aviator`)
- [X] T014 [P] [US3] Extend reload socket unit test in `tests/unit/reload_socket_test.go` to verify `Prefs.DisableBetting: true` round-trips cleanly over the in-memory reload Unix socket

**Checkpoint**: Snapshot and reload-socket persistence of `DisableBetting` is verified offline without browsers.

---

## Phase 6: User Story 4 - Verify `disable_betting` offline without live casino requests (Priority: P2)

**Goal**: Provide full end-to-end `//go:build slow` browser stand-in tests across `onewin` `aviator` (real & demo), `onewin` `luckyjet`, and `brazino` `aviator` proving zero wager clicks, `waiting` → `careful` → `betting` visibility, `"strategy bet ignored"` logging, panel drift safety stops, reload `careful`/`betting` guard, and post-reload `"disable_betting": true` preservation after deleting the session file—all with zero live casino traffic and zero secret leakage.

**Independent Test**: Compile and run `go test -tags slow -run TestDisableBetting ./tests/integration/` (when `bin/chrome-headless-shell` is available) confirming zero stand-in `bet-placed` events, `"strategy bet ignored"` in logs, zero live host references, and full reload preservation.

### Browser Stand-In Tests for User Story 4

- [X] T015 [US4] Create `//go:build slow` end-to-end stand-in integration tests in `tests/integration/disable_betting_slow_test.go` covering: (a) `onewin` `aviator` (real and `"demo": true`), `onewin` `luckyjet`, and `brazino` `aviator` with `"disable_betting": true` reaching `ready`, transitioning `waiting` → `careful` → `betting` in `supervisor session info`, placing zero `bet-placed` stand-in clicks (including when bet button is disabled), emitting `"strategy bet ignored"` without `"strategy bet placed"` and without cookie secrets or live casino hosts; (b) per-round panel drift with `"disable_betting": true` stopping the instance immediately and removing its profile directory; (c) `supervisor reload <id>` after deleting the original session file refusing `careful`/`betting` without `--force`, succeeding with `--force` (or while `waiting`), preserving `"disable_betting": true` under the same instance ID, and placing zero wagers on subsequent triggered rounds

**Checkpoint**: Full fast + slow offline test coverage is in place for all 4 user stories.

---

## Phase 7: Polish & Cross-Cutting Verification

**Purpose**: Confirm fast-suite green gate, slow-suite compilation, secret hygiene, and full traceability to `spec.md`.

- [X] T016 Run full default fast verification suite (`go test ./...`) from repository root and confirm all unit and fast integration packages pass with zero browser launches and zero regressions
- [X] T017 Verify slow browser integration tests compile cleanly (`go test -tags slow -c ./tests/integration/ -o /dev/null`) and audit changed files (`internal/session/file.go`, `internal/worker/strategy.go`, `internal/worker/run.go`, `internal/cli/start.go`, `tests/`) for zero leaked secrets and 100% traceability to FR-001–FR-012 and SC-001–SC-005

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — starts immediately.
- **Foundational (Phase 2)**: Depends on Phase 1 — **BLOCKS** all user stories (T002 must land first or alongside T003–T006 fixture updates so `go test ./...` passes).
- **User Story 1 (Phase 3 - P1 🎯 MVP)**: Depends on Foundational (Phase 2). Within US1: T007 → T008 & T009.
- **User Story 2 (Phase 4 - P1)**: Depends on Foundational (Phase 2). Can run in parallel with US1; within US2: T010 and T011 are parallel, and T012 depends on T010 for the `--help` assertion.
- **User Story 3 (Phase 5 - P2)**: Depends on Foundational (Phase 2). T013 and T014 can run in parallel (note: T013 touches `tests/unit/session_file_test.go`, so sequence with T011 if editing sequentially).
- **User Story 4 (Phase 6 - P2)**: Depends on US1 (T007–T008), US2 (T010), and Foundational fixture updates (T004–T006).
- **Polish (Phase 7)**: Depends on all desired user stories (Phases 3–6) completing.

### User Story Dependencies

- **US1 (P1)**: Independent after Foundational — delivers the core bet-ignoring strategy execution (MVP).
- **US2 (P1)**: Independent after Foundational — delivers CLI help documentation and parse/CLI refusal verification.
- **US3 (P2)**: Independent after Foundational — proves reload snapshot and socket preservation.
- **US4 (P2)**: Integrates US1 + US2 + US3 in end-to-end `//go:build slow` browser stand-in tests.

### Parallel Opportunities

- **Foundational**: T003, T004, T005, and T006 all touch disjoint test files and can run in parallel after T002.
- **US1 + US2**: T007/T008/T009 (worker strategy) and T010/T011/T012 (CLI help + session parse tests) touch completely disjoint files and can run in parallel.
- **US3**: T013 (`tests/unit/session_file_test.go`) and T014 (`tests/unit/reload_socket_test.go`) touch disjoint files and can run in parallel.

---

## Parallel Example: Foundational Fixtures & User Stories 1–2

```bash
# After T002 completes, update all disjoint test fixture groups in parallel:
Task: "T003 Update tests/unit/session_file_test.go fixtures with disable_betting:false"
Task: "T004 Update tests/integration/casino_helpers_test.go helpers with disable_betting:false"
Task: "T005 Update fast integration test fixtures with disable_betting:false"
Task: "T006 Update slow integration test fixtures with disable_betting:false"

# Run US1 core worker changes in parallel with US2 CLI help + parse tests:
Task: "T007 [US1] Implement disableBetting bet-ignoring path in internal/worker/strategy.go"
Task: "T010 [US2] Update supervisor start --help in internal/cli/start.go"
Task: "T011 [US2] Add mandatory disable_betting parse tests in tests/unit/session_file_test.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 (Setup) + Phase 2 (Foundational: T002–T006).
2. Complete Phase 3 (User Story 1: T007–T009).
3. **STOP and VALIDATE**: Run `go test ./internal/session/... ./internal/worker/...` to prove mandatory `"disable_betting"` parsing and zero-wager strategy execution end-to-end.

### Incremental Delivery

1. Setup + Foundational → Mandatory `"disable_betting"` parsed and all existing fixtures green.
2. Add User Story 1 → Core bet-ignoring strategy execution with `waiting` → `careful` → `betting` and `"strategy bet ignored"` verified (MVP!).
3. Add User Story 2 → CLI help text + unit & CLI parse-refusal tests verified.
4. Add User Story 3 → Reload snapshot & Unix socket persistence verified.
5. Add User Story 4 → Full `//go:build slow` multi-casino/multi-game browser stand-in & reload tests added.
6. Polish → Full `go test ./...` gate + slow test compile check + secret/traceability audit.

---

## Notes

- `[P]` tasks operate on disjoint files with no dependency on incomplete tasks.
- Every task cites exact repository-relative file paths and exact error strings/notices from `data-model.md` and `contracts/`.
- Default verification MUST use `go test ./...` (zero browsers launched, per Constitution v1.4.0); never substitute slow browser runs as the routine gate.
- Do not commit or push unless explicitly asked by the user.

---

## Phase 8: Convergence

- [X] T018 Update the remaining six session JSON literals in `tests/integration/aviator_bet_amount_test.go` (lines 168–171 and 201–204), `tests/integration/casino_start_test.go` (line 47), and `tests/integration/auto_reload_slow_test.go` (lines 164–166, 313, and 374) to include mandatory `"disable_betting":false` (and `"game":"aviator"`) so slow browser suites pass without session parse regressions per SC-005 (partial)
- [X] T019 Extend `TestSessionSnapshotRoundTripAndValidation` in `tests/unit/session_file_test.go` to verify `session.EncodeSnapshot` and `session.DecodeSnapshot` preserve `Prefs.DisableBetting` for both `true` and `false` across `onewin` (`aviator`, `luckyjet`) and `brazino` (`aviator`) per FR-008 (partial)
