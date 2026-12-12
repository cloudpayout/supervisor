---

description: "Task list for feature 028-timing-in-scores (Exclude Initial Iframe Score History)"
---

# Tasks: Exclude Initial Iframe Score History (Timing in Scores)

**Input**: Design documents from `/specs/028-timing-in-scores/`  
**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [contracts/aviator-scores-baseline.md](contracts/aviator-scores-baseline.md)

**Tests**: Included per `spec.md` (`FR-012`, `SC-001`–`SC-005`) and Constitution v1.4.0 (fast suite `go test ./...` as default gate; slow browser stand-in suite `go test -tags slow ...` run explicitly).

**Organization**: Tasks are grouped by user story so each increment can be implemented and tested independently.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: User story label (`US1`, `US2`, `US3`) for user story phases only
- Exact repository-relative file paths included in every task

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm clean starting state on the default fast test suite before making changes.

- [X] T001 Run `go test ./...` from repository root to verify baseline fast test suite passes before edits in `go.mod` workspace

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core `ScoresBinding` initial-history baseline state machine and pre-`entry=ready` synchronous baseline seed shared by both `game scores` (US1) and strategy evaluation (US2).

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [X] T002 Implement initial-history baseline state machine (`baselineReady`, `sawEmptyInitial`) in `ScoresBinding`, reset both in `BeginSessionRecording()`, remove the `len(b.session) == 0` blind-append path after baseline, preserve consecutive identical live rounds by skipping `trimAlreadyRecorded` on `visibleDelta` output, and guard single-pill fallback when `len(b.session) == 0` in `internal/worker/scores.go` per `specs/028-timing-in-scores/contracts/aviator-scores-baseline.md`
- [X] T003 Update `pullPreferredVisible` and `refreshLocked` to distinguish a mounted empty `.payouts-block` (`[]`, `ok == true`) from a missing block (`""`, `ok == false`) while ensuring non-empty candidates always beat empty candidates in `internal/worker/scores.go`
- [X] T004 Add `scoresBaselineSeedBudget = 2 * time.Second` and invoke a bounded synchronous `scores.Refresh(seedCtx)` immediately after `scores.BeginSessionRecording()` and before writing `Entry = "ready"` to the registry in `internal/worker/run.go`

**Checkpoint**: Foundation ready — `ScoresBinding` now excludes initial pre-load history and captures baseline synchronously before `entry=ready`.

---

## Phase 3: User Story 1 - Exclude pre-existing history from `game scores` on initial iframe load (Priority: P1) 🎯 MVP

**Goal**: `supervisor game scores <instance-id>` returns empty stdout immediately after initial iframe load when pre-existing history is visible, and records only live rounds completed after initial load (including matching values, consecutive identical rounds, rolling strips, empty initial strips, and delayed initial batches).

**Independent Test**: Run `go test ./internal/worker ./tests/unit` to verify all baseline/merge unit tests, and run `go test -tags slow -v -run TestGameScores ./tests/integration/` on the loopback stand-in to verify end-to-end `game scores` output.

### Tests & Verification for User Story 1

- [X] T005 [P] [US1] Update existing merge tests for initial-baseline semantics and add unit tests covering pre-load exclusion, repeated identical baseline reads, live round matching newest baseline value (`FR-006`), consecutive identical live rounds, empty initial strip capturing first live round (`FR-007`), delayed multi-pill initial batch exclusion (`FR-008`), and `BeginSessionRecording()` reset in `internal/worker/scores_merge_test.go`
- [X] T006 [P] [US1] Update `TestScoresBindingApply`, `TestSnapshotJSONNoByteCap`, and `TestScoresBindingApplyCDPArgs` for initial-baseline exclusion (baseline snapshot yields empty session; subsequent live rounds appear in `SnapshotJSON`) in `tests/unit/game_scores_test.go`
- [X] T007 [P] [US1] Update `TestGameScoresHeadlessSeeded`, `TestGameScoresDemoSession`, and `TestGameScoresSecondInvocation` to assert empty stdout on pre-seeded initial history and verify only subsequent live rounds (including a live round matching a pre-load value) appear in `tests/integration/game_scores_test.go`
- [X] T008 [P] [US1] Extend `TestGameScoresEmptyHistory` to confirm empty stdout on empty initial strip and that appending the first live round records that single round (`FR-007`) in `tests/integration/game_scores_empty_test.go`
- [X] T009 [P] [US1] Update `TestGameScoresAccumulatedRollingStrip` to confirm pre-load history is excluded and that 3 live rounds on a `visibleCap=2` rolling strip all appear in chronological order with zero pre-load leakage in `tests/integration/game_scores_accumulated_test.go`
- [X] T010 [P] [US1] Update `TestGameScoresDuringWatch` and `TestGameScoresDuringScreenshot` to append a live round after `entry=ready` before asserting `game scores` output in `tests/integration/game_scores_concurrent_test.go`
- [X] T011 [P] [US1] Update `TestGameScoresDelayedPayoutsBlock` and `TestGameScoresDelayedPayoutChildren` to verify delayed initial block and delayed multi-pill batch (`["2.50x", "4.00x"]`) are excluded as baseline and only subsequent live rounds are printed (`FR-008`) in `tests/integration/game_scores_delay_test.go`

**Checkpoint**: User Story 1 is complete and independently verifiable via unit tests and `TestGameScores*` stand-in tests.

---

## Phase 4: User Story 2 - Prevent strategies from evaluating or betting on initial iframe history (Priority: P1)

**Goal**: Active Aviator strategies start with zero observed rounds at initial iframe load, never trigger or advance `wait rounds` counters on pre-load history, and never blend pre-load multipliers with live multipliers for `when last k` rules.

**Independent Test**: Run `go test ./internal/worker -run TestStrategy` to verify strategy unit tests, and run `go test -tags slow -v -run 'TestOnewinAviatorStrategy|TestStrategyStops' ./tests/integration/` on the loopback stand-in.

### Implementation for User Story 2

- [X] T012 [US2] Simplify `RunStrategy` round counting from `if prevLen == 0 { cur.Rounds++ }` to `cur.Rounds += len(msg.Scores) - prevLen` so every live round completed after initial load is counted accurately in `internal/worker/strategy.go`

### Tests & Verification for User Story 2

- [X] T013 [P] [US2] Update `TestStrategyUsesAccumulatedSessionOrder` for baseline semantics and add unit tests proving strategies do not fire on pre-load history satisfying `fivelow`/`when newest`, do not blend pre-load multipliers with fewer than `k` live rounds (`FR-005`), and wait a full `N` live rounds for `wait rounds N` in `internal/worker/strategy_test.go`
- [X] T014 [P] [US2] Update `TestOnewinAviatorStrategyWaitThenBet` and `TestOnewinAviatorStrategyAccumulatedRollingStrip` to seed 5 pre-load low multipliers, verify zero bets before live rounds and after fewer than 5 live low rounds (no blending), and verify bet placement after 5 live low rounds in `tests/integration/strategy_threelow_test.go`
- [X] T015 [P] [US2] Update `TestStrategyStopsOnBetFailure` to confirm pre-load low multipliers do not trigger premature bet failure and that 5 live low rounds trigger stop, and verify `TestStrategyStopsOnPaneDrift` still stops on the first live round in `tests/integration/strategy_stop_test.go`

**Checkpoint**: User Stories 1 and 2 are both complete and independently verifiable.

---

## Phase 5: User Story 3 - Communicate live-only session boundary clearly to operators (Priority: P3)

**Goal**: `supervisor game scores --help` clearly states that recorded scores start with live rounds completed after the game loads for the current run and exclude prior history shown on initial load.

**Independent Test**: Run `go test ./tests/integration -run TestGameScoresHelp` and verify help text contains all required keywords without exposing internal worker commands.

### Implementation for User Story 3

- [X] T016 [US3] Update `newGameScoresCmd()` `Long` help text to document that recorded scores begin with live rounds completed after the game loads for the current run and exclude prior history displayed on initial load (`FR-011`), retaining all **023**/**025** keywords in `internal/cli/game_scores.go`

### Tests & Verification for User Story 3

- [X] T017 [US3] Update `TestGameScoresHelp` to assert the help output documents exclusion of initial/pre-load history while keeping existing keyword checks in `tests/integration/game_scores_help_test.go`

**Checkpoint**: All three user stories are complete and independently testable.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Final verification against constitution gates and cleanliness check.

- [X] T018 Run full default fast verification suite (`go test ./...`) from repository root and confirm 100% pass with zero browser launches
- [ ] T019 Run targeted slow browser stand-in verification (`go test -tags slow -v -run 'TestGameScores|TestOnewinAviatorStrategy|TestStrategyStops' ./tests/integration/`) when Chrome / `bin/chrome-headless-shell` is available and confirm all stand-in tests pass *(not run here: no Chrome or `bin/chrome-headless-shell` installed in this environment)*

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately.
- **Foundational (Phase 2)**: Depends on Phase 1 (`T001`). `T002` → `T003` (same file `internal/worker/scores.go`) → `T004` (`internal/worker/run.go`). **BLOCKS** Phases 3 and 4.
- **User Story 1 (Phase 3)**: Depends on Phase 2 completion. All test tasks (`T005`–`T011`) operate on separate files and can run in parallel.
- **User Story 2 (Phase 4)**: Depends on Phase 2 completion (independent of Phase 3). `T012` runs first, then `T013`–`T015` can run in parallel.
- **User Story 3 (Phase 5)**: Independent of Phases 2–4; `T016` → `T017`.
- **Polish (Phase 6)**: Depends on Phases 3, 4, and 5 completion (`T018` first as fast gate, then `T019`).

### Parallel Opportunities

- **Within US1 (Phase 3)**: `T005`, `T006`, `T007`, `T008`, `T009`, `T010`, `T011` all touch distinct test files and can run in parallel.
- **Within US2 (Phase 4)**: After `T012`, `T013`, `T014`, `T015` touch distinct test files and can run in parallel.
- **Across Stories**: Once Phase 2 finishes, Phases 3, 4, and 5 can proceed in parallel.

---

## Parallel Example: User Story 1

```text
# After Phase 2 (T002–T004) completes, run US1 test updates in parallel:
- T005 [US1] internal/worker/scores_merge_test.go
- T006 [US1] tests/unit/game_scores_test.go
- T007 [US1] tests/integration/game_scores_test.go
- T008 [US1] tests/integration/game_scores_empty_test.go
- T009 [US1] tests/integration/game_scores_accumulated_test.go
- T010 [US1] tests/integration/game_scores_concurrent_test.go
- T011 [US1] tests/integration/game_scores_delay_test.go
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 (Setup) + Phase 2 (Foundational `ScoresBinding` baseline & pre-ready seed).
2. Complete Phase 3 (User Story 1 unit + stand-in tests).
3. **STOP and VALIDATE**: Run `go test ./...` and `TestGameScores*` stand-in tests.

### Incremental Delivery

1. Phase 1 + Phase 2 → Foundation ready (baseline exclusion active for both `game scores` and strategies).
2. Phase 3 (US1) → `game scores` verified end-to-end (MVP).
3. Phase 4 (US2) → `RunStrategy` live-only round counting & strategy tests verified.
4. Phase 5 (US3) → Operator `--help` documentation updated and verified.
5. Phase 6 (Polish) → Full fast suite + targeted slow browser stand-in suite pass.

---

## Notes

- All tasks follow strict Spec Kit checklist format (`- [ ] T### [P?] [US#?] Description with file path`).
- Default verification gate is `go test ./...` (fast suite, no browsers); slow stand-in tests require `-tags slow` and `bin/chrome-headless-shell`.
- Do not commit session files, live screenshots, or secrets.

---

## Phase 7: Convergence

- [X] T020 Advance live rounds one at a time (waiting for each rolling window to sync) in `tests/integration/game_scores_accumulated_test.go` (`TestGameScoresAccumulatedRollingStrip`) and `tests/integration/strategy_threelow_test.go` (`TestOnewinAviatorStrategyAccumulatedRollingStrip`) so `visibleCap=2` strips render every transition instead of jumping with zero overlap per US1/AC3, FR-003, T009, T014 (contradicts)
- [X] T021 Gate `supervisorSyncHistory` until initial delayed pills hydrate (and avoid double-appending via `appendChild`) in `payoutsHTML` in `tests/integration/onewin_helpers_test.go` so `TestGameScoresDelayedPayoutChildren` genuinely hydrates a single delayed multi-pill batch per FR-008, T011 (contradicts)
- [X] T022 Add unit tests covering `when newest` pre-load history exclusion and strategy evaluation when a live round repeats a pre-existing baseline multiplier value in `internal/worker/strategy_test.go` per US2/AC1, FR-006, SC-004, T013 (partial)
- [X] T023 Remove unused `trimAlreadyRecorded` and `sessionEndsWith` dead helper functions from `internal/worker/scores.go` per plan: internal/worker/scores.go, T002 (unrequested)

---

## Phase 8: Convergence

- [X] T024 Replace `advanceStandInRounds(t, page, 1)` inside the 5-round loop of `TestOnewinAviatorStrategyAccumulatedRollingStrip` in `tests/integration/strategy_threelow_test.go` with distinct low multipliers (`page.appendHistory(fmt.Sprintf("1.%02dx", i+1))`) so a `visibleCap=2` rolling strip does not freeze on identical `["1.01x", "1.01x"]` windows after round 2 per US2/AC3, FR-003, T014, T020 (contradicts)
