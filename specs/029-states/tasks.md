---

description: "Task list for feature 029-states (Instance Activity States)"
---

# Tasks: Instance Activity States

**Input**: Design documents from `/specs/029-states/`

**Prerequisites**: `plan.md` (required), `spec.md` (required), `research.md`, `data-model.md`, `contracts/session-info.md`

**Tests**: Explicitly requested by `spec.md` (FR-015, SC-002–SC-005) and constitution fast-test rules. Default tests MUST run via `go test ./...` without launching browsers; browser stand-in tests MUST use `//go:build slow`.

**Organization**: Tasks are grouped by user story in priority order so each story can be implemented and verified independently.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: User story label (`[US1]`, `[US2]`, `[US3]`, `[US4]`) for story phases only
- Exact file paths included in every task

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm clean baseline before modifying registry, strategy, worker, and CLI packages

- [X] T001 Verify baseline fast test suite passes with `go test ./...` and review existing `internal/registry/types.go`, `internal/strategy/parse.go`, `internal/worker/strategy.go`, `internal/worker/run.go`, and `internal/cli/session_info.go`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core registry field and pure deterministic activity-state derivation required by all user stories

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T002 [P] Add `ActivityState string` field with tag `` `json:"activity_state,omitempty"` `` to `registry.Instance` in `internal/registry/types.go` enforcing data-model constraints: empty (`""`) for blank starts, non-strategy runs, `starting`, or `entering` rows (rendered as `state: null`); when non-empty MUST be `"waiting"`, `"careful"`, or `"betting"`; MUST NEVER store cookies, secrets, or DSL contents
- [X] T003 [P] Define `ActivityState` type and constants (`StateWaiting = "waiting"`, `StateCareful = "careful"`, `StateBetting = "betting"`) and implement pure `(p Program) ActivityState(c Cursor, scores []float64) ActivityState` in `internal/strategy/parse.go` implementing the deterministic rules in `specs/029-states/data-model.md` (including activating `careful` as soon as the first qualifying round of a `last k below X` streak with `k >= 2` is achieved, `>= 1` elapsed round on wait-only `wait rounds N`, `remainingWait <= 1` on single-round conditions or `wait rounds 1`, and `waiting` when no active blocks remain or no qualifying progress exists)
- [X] T004 Add exhaustive unit tests for `Program.ActivityState` in `internal/strategy/parse_test.go` covering `fivelow` (`0` -> `waiting`, `1`..`4` -> `careful`, broken streak -> `waiting`), multi-condition `last k below X` (broken equal/larger `k` vs smaller `k`), `wait rounds N` + `last k below X` remaining-wait window, wait-only `wait rounds N` (`0` -> `waiting`, `>=1` -> `careful`, `N=1` -> `careful`), single-round `when newest ...` / `when last 1 below X` (`remainingWait <= 1` -> `careful`, `> 1` -> `waiting`), bare `bet` -> `careful`, and completed non-looping strategy (`c.Block >= len(p.Blocks)` -> `waiting`)

**Checkpoint**: Foundation ready — `registry.Instance.ActivityState` and pure `Program.ActivityState` are implemented and verified by unit tests

---

## Phase 3: User Story 1 - View what a running instance is currently doing (Priority: P1) 🎯 MVP

**Goal**: Surface each tracked instance's activity state (`waiting`, `careful`, `betting`, or `null`) in `supervisor session info <instance-id>` and initialize it when strategy-backed `onewin` / `aviator` entry becomes ready

**Independent Test**: Run `go test ./tests/unit/... ./tests/integration -run TestSessionInfo` and confirm `FormatSessionInfo` and `supervisor session info <id>` print five lines (`casino`, `game`, `strategy`, `date`, `state`) accurately for `waiting`, `careful`, `betting`, and concurrent instances with different states

### Tests for User Story 1

- [X] T005 [P] [US1] Update unit tests in `tests/unit/session_info_format_test.go` to assert the amended 5-line plain-text contract (`casino`, `game`, `strategy`, `date`, `state`) in `specs/029-states/contracts/session-info.md` for `waiting`, `careful`, `betting`, and empty (`state: null`) instances
- [X] T006 [P] [US1] Update `TestSessionInfoSeededRows` and `assertSessionLines` in `tests/integration/session_info_test.go` to expect 5 lines (`casino`, `game`, `strategy`, `date`, `state`) and verify concurrent seeded instances independently report `state: waiting`, `state: careful`, and `state: betting`

### Implementation for User Story 1

- [X] T007 [US1] Update `FormatSessionInfo` in `internal/cli/session_info.go` to output the 5th line `state: <value>` after `date:` (using `inst.ActivityState` when non-empty and `"null"` when empty), preserving plain-text non-JSON output and trailing newline
- [X] T008 [US1] Update `internal/worker/run.go` to initialize `doc.Instances[i].ActivityState = string(prog.ActivityState(strategy.Cursor{}, nil))` in the same registry update that sets `Entry = "ready"` and `Strategy = prog.Name`, and wire a per-instance registry state-updater callback for `RunStrategy`

**Checkpoint**: User Story 1 is functional and independently testable via unit tests and seeded CLI integration tests

---

## Phase 4: User Story 2 - Observe activity state transitions across rounds (Priority: P1)

**Goal**: Keep `registry.Instance.ActivityState` synchronized across every round transition (`waiting` -> `careful` on 1st qualifying round -> `waiting` on broken streak or `betting` on bet placement -> next round re-evaluation), while keeping `careful` strictly observational and avoiding redundant registry writes

**Independent Test**: Run fast in-process worker runner tests (`go test ./internal/worker/...`) proving full `waiting` -> `careful` -> `waiting` -> `careful` -> `betting` -> `waiting` transitions against a real temporary registry store, plus slow browser stand-in verification (`go test -tags slow ./tests/integration -run TestStrategyActivityStates`)

### Implementation for User Story 2

- [X] T009 [US2] Refactor `RunStrategy` in `internal/worker/strategy.go` to accept a state-transition callback (delegating to an internal runner helper with injectable `verify`, `placeBet`, `onState`, and poll interval hooks for fast tests): write transitions only when state changes, set `strategy.StateBetting` immediately after `PlaceBet` succeeds (before `notice("strategy bet placed")`), set `prog.ActivityState(cur, values)` when `Fire` returns `false`, transition to `strategy.StateWaiting` when a completed round arrives after a non-looping strategy finishes (`cur.Block >= len(prog.Blocks)`), and preserve hard stop on `VerifyAutoCashout` or `PlaceBet` failure without emitting `betting` (FR-003, FR-004, FR-007)

### Tests for User Story 2

- [X] T010 [US2] Add fast in-process runner transition tests in `internal/worker/strategy_test.go` using `ScoresBinding` and a temporary `registry.Store` to verify: `waiting` -> `careful` on the 1st low round (`fivelow`) -> stays `careful` through rounds 2–4 -> `waiting` when a high round breaks the streak -> `careful` on next low round -> `betting` when the 5th low round fires (proving `careful` does not alter betting) -> transitions on next round; non-looping strategy `betting` -> `waiting` after final round; no redundant writes when state is unchanged; and pane-drift / bet-failure stops without false `betting`
- [X] T011 [US2] Add loopback stand-in browser integration test with `//go:build slow` in `tests/integration/strategy_states_test.go` verifying `supervisor session info <id>` transitions `waiting` -> `careful` (1st low round) -> `waiting` (high round) -> `careful` (1..4 low rounds) -> `betting` (5th low round + `bet-placed` event) -> `waiting` (subsequent high round), demo vs. real parity, and concurrent multi-instance isolation

**Checkpoint**: User Stories 1 and 2 deliver live end-to-end activity state tracking and transitions

---

## Phase 5: User Story 3 - Distinguish instances without active strategy evaluation (Priority: P2)

**Goal**: Guarantee non-strategy, blank-start, `starting`, and `entering` instances always display `state: null` and stopped/removed instances fail cleanly with not-found

**Independent Test**: Run `go test ./tests/integration -run TestSessionInfo` verifying `state: null` for blank start, `brazino` (no strategy), `starting`, and `entering` `onewin` rows, and verifying not-found refusal for removed instances

### Tests & Verification for User Story 3

- [X] T012 [P] [US3] Extend `TestSessionInfoSeededRows` in `tests/integration/session_info_test.go` to cover a `brazino` row, a `starting` `onewin` row, and a `running` `onewin` row with `Entry: "entering"` and empty `ActivityState`, confirming all output `state: null` and removed/unknown IDs exit `1` with empty stdout
- [X] T013 [P] [US3] Audit `internal/worker/run.go` to ensure `ActivityState` remains empty (`""`) during blank start, non-strategy casino startup, and `onewin` `starting`/`entering` phases until `entry=ready` succeeds

**Checkpoint**: Non-applicable instances never falsely display `waiting`, `careful`, or `betting`

---

## Phase 6: User Story 4 - Keep output script-friendly, documented, and safe (Priority: P2)

**Goal**: Keep `supervisor session info --help` accurate for the 5-line output and `state` values, preserve empty stdout on errors, avoid secret leakage, and keep `supervisor status` unchanged

**Independent Test**: Run `go test ./tests/integration -run TestSessionInfo` verifying `--help` documents all five lines and state labels, error exits leave stdout empty, and `supervisor status` output is untouched

### Implementation & Tests for User Story 4

- [X] T014 [P] [US4] Update `Short` and `Long` help text of `newSessionInfoCmd` in `internal/cli/session_info.go` to list all five lines (`casino`, `game`, `strategy`, `date`, `state`) with an example and document `waiting`, `careful`, `betting`, and `null` per `specs/029-states/contracts/session-info.md` (FR-013)
- [X] T015 [P] [US4] Add fast CLI tests in `tests/integration/session_info_test.go` verifying `supervisor session info --help` mentions all five labels and `waiting`/`careful`/`betting`/`null`, verifying error paths leave stdout completely empty with no secret exposure, and verifying `supervisor status` columns remain `ID STATE ENTRY CPU% MEMORY NOTE` (FR-011, FR-012, FR-014)

**Checkpoint**: All four user stories are implemented, documented, and verified

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Final fast-suite gate and constitution/contract compliance check

- [X] T016 Run the default fast verification suite `go test ./...` from the repository root and confirm 100% pass with zero browser launches and zero regressions across `internal/strategy`, `internal/registry`, `internal/worker`, `internal/cli`, `tests/unit`, and `tests/integration`
- [X] T017 Review all modified and added files against `specs/029-states/spec.md`, `specs/029-states/contracts/session-info.md`, and `.specify/memory/constitution.md` (confirm `//go:build slow` on `tests/integration/strategy_states_test.go`, no committed secrets, no live casino requests, and unchanged `supervisor status` output)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup)**: Starts immediately (`T001`).
- **Phase 2 (Foundational)**: Depends on Phase 1; `T002` and `T003` run in parallel, followed by `T004`. BLOCKS Phases 3–6.
- **Phase 3 (US1 - MVP)**: Depends on Phase 2. `T005` and `T006` can run in parallel; `T007` and `T008` wire CLI display and initial `entry=ready` state.
- **Phase 4 (US2)**: Depends on Phase 2 and `T008` (for `RunStrategy` callback signature in `internal/worker/run.go`). `T009` -> `T010` and `T011`.
- **Phase 5 (US3)**: Depends on Phase 3 (`T007`, `T008`). `T012` and `T013` can run in parallel.
- **Phase 6 (US4)**: Depends on Phase 3 (`T007`). `T014` and `T015` can run in parallel.
- **Phase 7 (Polish)**: Depends on all desired stories completing (`T016`, `T017`).

### User Story Dependencies

- **US1 (P1)**: Independent after Foundational (Phase 2).
- **US2 (P1)**: Builds on US1's `RunStrategy` registry callback wiring (`T008`).
- **US3 (P2)**: Independent verification & hardening of non-strategy/pre-ready paths after US1.
- **US4 (P2)**: Independent help text, error contract, and non-regression verification after US1.

### Parallel Opportunities

- **Phase 2**: `T002` (`internal/registry/types.go`) and `T003` (`internal/strategy/parse.go`) in parallel.
- **Phase 3 (US1)**: `T005` (`tests/unit/session_info_format_test.go`) and `T006` (`tests/integration/session_info_test.go`) in parallel.
- **Phase 5 (US3)**: `T012` (`tests/integration/session_info_test.go`) and `T013` (`internal/worker/run.go`) in parallel.
- **Phase 6 (US4)**: `T014` (`internal/cli/session_info.go`) and `T015` (`tests/integration/session_info_test.go`) in parallel.

### Parallel Example: Phase 2 (Foundational)

```text
Parallel batch:
- T002: Add ActivityState field to internal/registry/types.go
- T003: Implement ActivityState constants and Program.ActivityState in internal/strategy/parse.go

Then:
- T004: Add exhaustive unit tests in internal/strategy/parse_test.go
```

---

## Implementation Strategy

### MVP First (Phase 1 + Phase 2 + Phase 3 = US1)

1. Complete Phase 1 (`T001`) and Phase 2 (`T002`–`T004`).
2. Complete Phase 3 (`T005`–`T008`) to expose the 5th `state:` line in `supervisor session info <id>` and initialize activity state on `entry=ready`.
3. **STOP and VALIDATE**: Run `go test ./internal/strategy/... ./tests/unit/... ./tests/integration -run TestSessionInfo`.

### Incremental Delivery

1. Add Phase 4 (`T009`–`T011`) for live round-by-round transitions (`waiting` <-> `careful` <-> `betting`).
2. Add Phase 5 (`T012`–`T013`) and Phase 6 (`T014`–`T015`) for non-strategy/pre-ready edge cases, updated `--help`, and safety/non-regression checks.
3. Close with Phase 7 (`T016`–`T017`) fast-suite gate (`go test ./...`) and optional explicit browser check (`go test -tags slow -timeout 45m ./tests/integration -run TestStrategyActivityStates`).

---

## Phase 8: Convergence

- [X] T018 CRITICAL: Trace the operator-visible state-change notice log (`strategy state <prev> -> <next>`) in `specs/029-states/spec.md` (and plan/contracts if needed) or remove the unrequested log emission in `internal/worker/strategy.go` and its assertion in `internal/worker/strategy_test.go` per Constitution I (unrequested)
- [X] T019 Assert `countStandInEvents(page, "bet-placed") > 0` on the betting transition and add concurrent multi-instance isolation tests (two instances running concurrently in different activity states with zero cross-instance leakage) in `tests/integration/strategy_states_test.go` and `internal/worker/strategy_test.go` per US1/AC4, SC-004, T011 (partial)
- [X] T020 Add fast in-process tests in `internal/worker/strategy_test.go` verifying pane-drift (`verify` returning an error) stops the runner without emitting `betting` and verifying consecutive bets on a looping strategy remain in `betting` per T010, FR-015 (partial)
- [X] T021 Add unit tests in `internal/strategy/parse_test.go` for multi-condition `last k below X` where only a smaller `k` is broken (`careful`) and for `when last 1 below X` (`remainingWait <= 1` -> `careful`, `> 1` -> `waiting`) per T004, FR-003 (partial)
- [X] T022 Update `Program.ActivityState` in `internal/strategy/parse.go` and unit tests in `internal/strategy/parse_test.go` so single-round condition blocks (`when newest ...` / `when last 1 ...` with no multi-round `last k` streak) report `waiting` while scanning instead of `careful`, transitioning directly to `betting` when triggered
