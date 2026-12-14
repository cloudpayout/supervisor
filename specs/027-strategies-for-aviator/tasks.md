---
description: "Task list for Aviator Wait-and-Bet Strategies (027)"
---

# Tasks: Aviator Wait-and-Bet Strategies

**Input**: Design documents from `specs/027-strategies-for-aviator/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/](./contracts/), [quickstart.md](./quickstart.md)

**Tests**: Included. Spec **FR-015**, **SC-001**–**SC-005** require default `go test` on the loopback stand-in. Write story tests so they fail before that story's implementation tasks.

**Organization**: By user story (US1 wait-and-bet, US2 session info, US3 refuse, US4 stop on failure).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no unfinished dependencies)
- **[Story]**: US1–US4

## Path Conventions

Go module at repo root: `internal/strategy/`, `internal/session/`, `internal/worker/`, `internal/registry/`, `internal/cli/`, `strategies/`, `tests/unit/`, `tests/integration/`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Lock contracts before code changes

- [X] T001 Review `specs/027-strategies-for-aviator/contracts/session-file.md`, `strategy-dsl.md`, `aviator-place-bet.md`, `cli-session-info.md`, `research.md`, and `plan.md`: `onewin` sessions require `data.auto_cashout` **and** `data.strategy` (`[a-z]+`); bundled file `strategies/<name>.strategy` (≤ **8 KiB**); DSL caps `wait rounds` **1–100**, `last k` **1–20**; runner after `entry=ready`; **PlaceBet** budget **8s**; hard stop on drift/missed bet; registry `strategy` for `session info`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Session parse, DSL loader, bundled example, registry field — shared by every user story

**⚠️ CRITICAL**: No user story work begins until this phase is complete

- [X] T002 Add `strategies/threelow.strategy` and `strategies/README.md` per `contracts/strategy-dsl.md` (operator-responsibility note per FR-017)
- [X] T003 Create `internal/strategy/parse.go` and `load.go`: load `strategies/<name>.strategy`, parse v1 DSL, enforce caps from research R2; return typed rule tree; errors `strategy:invalid` / `strategy:unknown`
- [X] T004 [P] Add `tests/unit/strategy_parse_test.go`: valid `threelow`; rejects oversize file, bad `wait rounds`, `k > 20`, unknown tokens, missing `bet`
- [X] T005 Extend `internal/session/file.go`: for `onewin`, require `data.strategy` non-empty `[a-z]+`; validate bundled file via `internal/strategy` at parse; extend `PlayPreferences` with `Strategy string`; `data` allows only `auto_cashout` and `strategy` (amends 024)
- [X] T006 [P] Extend `tests/unit/session_file_test.go`: `onewin` rejects missing `data.strategy`, invalid identifier, unknown strategy name; accepts `threelow` with `auto_cashout`
- [X] T007 Update `tests/integration/casino_helpers_test.go` and all `onewin` session writers in `tests/integration/onewin_helpers_test.go` (and related) to include `"strategy": "threelow"` in every `onewin` `data` object
- [X] T008 Add `Strategy string \`json:"strategy,omitempty"\`` to `registry.Instance` in `internal/registry/types.go` (lowercase name only)
- [X] T009 Pass `prefs.Strategy` through worker argv/context in `internal/worker/run.go` (same path as `AutoCashout`)

**Checkpoint**: `go test ./tests/unit/ -run 'SessionFile|Strategy'` passes. All integration session JSON includes `data.strategy`.

---

## Phase 3: User Story 1 — Run named wait-and-bet strategy (Priority: P1) 🎯 MVP

**Goal**: After `entry=ready`, worker waits on history per DSL then places bet on first pane (FR-007–FR-010, US1).

**Independent Test**: Stand-in advances rounds until `threelow` fires; at least one wait cycle then bet without operator clicks (SC-001).

### Tests for User Story 1

- [X] T010 [P] [US1] Add `tests/integration/strategy_threelow_test.go`: **`TestOnewinAviatorStrategyWaitThenBet`** — headless stand-in, `start` with `data.auto_cashout` + `strategy: threelow`, advance synthetic rounds until `bet-placed` ping; instance stays `running` until test `stop` (US1, SC-001)
- [X] T011 [P] [US1] Extend stand-in in `tests/integration/onewin_helpers_test.go`: append multipliers to `.payouts-block`, expose betting-phase flag for bet button, implement helper `advanceStandInRounds(t, page, n)` (research R8)

### Implementation for User Story 1

- [X] T012 [P] [US1] Add `internal/worker/scripts/place-bet.js` per `contracts/aviator-place-bet.md` (MutationObserver pattern; `ping('bet-placed')` on stand-in)
- [X] T013 [US1] Add `internal/worker/placebet.go`: `//go:embed scripts/place-bet.js`, `PlaceBet(ctx) error` with **8s** budget, scores-aligned CDP probes (mirror `autocashout.go`)
- [X] T014 [US1] Add `internal/worker/strategy.go`: runner goroutine after scores observer start; subscribe to `ScoresBinding` updates; newest = last element oldest→newest; implement wait rounds + `when last k below` + `bet`; call `PlaceBet` once per fire; use `taskCtx` lifetime
- [X] T015 [US1] Wire runner in `internal/worker/run.go` after `entry=ready` and scores install; set `registry.Instance.Strategy` to `prefs.Strategy` when marking `ready`

**Checkpoint**: `go test ./tests/integration/ -run TestOnewinAviatorStrategyWaitThenBet -v` passes with Chrome.

---

## Phase 4: User Story 2 — See active strategy on session info (Priority: P1)

**Goal**: `session info` prints non-null `strategy` matching session (FR-013, US2).

**Independent Test**: After strategy-backed `start` reaches `ready`, `session info` shows `strategy: threelow` (SC-002).

### Tests for User Story 2

- [X] T016 [P] [US2] Update `tests/unit/session_info_format_test.go`: instance with `Strategy: threelow` → `strategy: threelow` line
- [X] T017 [P] [US2] Update `tests/integration/session_info_test.go` onewin stand-in path to expect `strategy: threelow` after `ready`
- [X] T018 [P] [US2] Extend `tests/integration/session_info_help_test.go` text expectations: strategy line may be non-null for strategy-backed runs (amends 019 help wording minimally)

### Implementation for User Story 2

- [X] T019 [US2] Update `FormatSessionInfo` in `internal/cli/session_info.go` to print registry `Strategy` or `null`; update command `Long` help per `contracts/cli-session-info.md`

**Checkpoint**: `go test ./tests/unit/ -run SessionInfo` and relevant integration session_info tests pass.

---

## Phase 5: User Story 3 — Refuse invalid or unknown strategies (Priority: P1)

**Goal**: Parse/resolution failures before ambiguous runs (FR-002–FR-005, US3, SC-003).

**Independent Test**: Missing `data.strategy`, unknown name, bad identifier → clear error, no running strategy-backed instance.

### Tests for User Story 3

- [X] T020 [P] [US3] Add `tests/integration/strategy_refuse_test.go`: **`TestStartOnewinRejectsMissingStrategy`**, **`TestStartOnewinRejectsUnknownStrategy`**, invalid `strategy` identifier → failure, no `ready` with betting (US3)
- [X] T021 [P] [US3] Extend `tests/unit/session_file_test.go` tables for unknown bundled name and uppercase `strategy` rejection

### Implementation for User Story 3

- [X] T022 [US3] Harden error strings in `internal/session/file.go` and `internal/strategy/load.go` for missing/unknown/invalid strategy without cookie values in messages (FR-016)

**Checkpoint**: US3 matrix passes in unit + integration; no secrets in stderr on failed `start`.

---

## Phase 6: User Story 4 — Stop on pane drift or missed bet (Priority: P2)

**Goal**: Re-verify auto-cashout pane after new rounds; stop on verify or `PlaceBet` failure (FR-011–FR-012, US4, SC-004).

**Independent Test**: Stand-in toggles pane off-spec or simulates bet failure → instance stopped, no further bets.

### Tests for User Story 4

- [X] T023 [P] [US4] Add `tests/integration/strategy_stop_test.go`: **`TestStrategyStopsOnPaneDrift`** (query breaks auto-cashout DOM), **`TestStrategyStopsOnBetFailure`** (stand-in disables betting phase) — instance removed or no longer `running` (US4)
- [X] T024 [P] [US4] Unit test in `tests/unit/strategy_parse_test.go` or `internal/worker/strategy_test.go` for runner state transitions (wait decrement on new multiplier) without Chrome if feasible

### Implementation for User Story 4

- [X] T025 [US4] Add `VerifyAutoCashout(ctx, multiplier) error` in `internal/worker/autocashout.go` (read-only check of automatic mode + switch on + multiplier within **0.011**); call from runner on each new completed round before betting
- [X] T026 [US4] On `VerifyAutoCashout` or `PlaceBet` error, tear down instance in `internal/worker/strategy.go` / `run.go` same as entry failure path

**Checkpoint**: `go test ./tests/integration/ -run StrategyStop` passes.

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Docs, default suite, debug

- [X] T027 [P] Add optional `SUPERVISOR_STRATEGY_DEBUG=1` notice lines in `internal/worker/strategy.go` (no secrets)
- [X] T028 Run `go test ./...` per `specs/027-strategies-for-aviator/quickstart.md` and fix regressions on all `onewin` tests needing `data.strategy`
- [X] T029 [P] Cross-link `specs/027-strategies-for-aviator` from `strategies/README.md` and mention operator responsibility (FR-017)
- [X] T030 Update `.grok/skills/aviator-oopif/SKILL.md` one paragraph: place-bet + strategy runner (docs-only)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1** → **Phase 2** (blocks all stories)
- **Phase 3 (US1)** MVP after Phase 2
- **US2** depends on T015 (registry strategy) — can parallelize T019 after T015
- **US3** mostly Phase 2 parse; integration tests after T005
- **US4** depends on US1 runner + T025 verify

### User Story Dependencies

| Story | Depends on |
|-------|------------|
| US1 | Phase 2 |
| US2 | T008, T015, T019 |
| US3 | Phase 2 (T005–T006) |
| US4 | US1 (T014–T026) |

### Parallel Opportunities

- T004 + T006 (unit tests) while T003 in progress after interface stub
- T010 + T011 + T012 in US1 (different files) before T014 integration
- T016 + T017 + T018 (US2 tests) in parallel
- T020 + T021 (US3 tests)

---

## Parallel Example: User Story 1

```bash
# Tests/fixtures first (fail):
# strategy_threelow_test.go + onewin_helpers stand-in rounds

# Then parallel:
# place-bet.js (T012) | strategy runner design in strategy.go stub (T014 partial)

# Serialize: T014 runner + T015 wire after T012–T013
```

---

## Implementation Strategy

### MVP First (User Story 1)

1. Phase 1 + Phase 2
2. Phase 3 (US1) through **Checkpoint**
3. Validate `TestOnewinAviatorStrategyWaitThenBet` before US2–US4

### Incremental Delivery

1. Foundation → US1 (bet timing) → US2 (visibility) → US3 (refusals) → US4 (safety stops) → Polish

---

## Notes

- Amends **024**: every `onewin` session must add `data.strategy`; update **024** unit tests if they break parse
- Do not store DSL body or cookies in registry — only strategy **name**
- Spec **FR-018**: in-round bet only via bundled strategy after `ready`

## Phase 8: Convergence

- [X] T031 Add `when newest below`, `when newest above`, and `when newest equals` parsing and evaluation in `internal/strategy/parse.go` and `Program.Ready` (or runner state) per FR-007 and research R2 (partial)
- [X] T032 Implement `advanceStandInRounds(t, page, n)` in `tests/integration/onewin_helpers_test.go` and adopt it in strategy integration tests per plan.md R8 (partial)
- [X] T033 Update `internal/worker/scripts/place-bet.js` and `PlaceBet` retry path to use MutationObserver-style DOM wait aligned with `setting-autocashout.js` per research R5 and `contracts/aviator-place-bet.md` (partial)
- [X] T034 Support multiple `bet` statements in v1 DSL files with documented block semantics per `contracts/strategy-dsl.md` (contradicts)
- [X] T035 Add stand-in integration coverage that strategy-backed runs behave the same with `demo: true` and `demo: false` per FR-014 and US1/AC4 (partial)
- [X] T036 Add `when newest atleast <x>` and `skip` block action in `internal/strategy/parse.go` and `internal/worker/strategy.go`, and update `internal/strategy/bundled/fivelow.strategy` to wait for `when newest atleast 2.00` before looping after a bet
- [X] T037 Add `when last <k> above|atleast|atmost <x>` and `when newest atmost <x>` support (including `ActivityState` multi-round streak tracking) in `internal/strategy/parse.go` and add bundled `internal/strategy/bundled/twopurple.strategy` (2 consecutive rounds in `[2.00x, 4.00x]` -> bet -> wait 5 rounds -> loop)
- [X] T038 Add bundled `internal/strategy/bundled/onepurple.strategy` (1 round in `[2.00x, 3.00x]` -> bet -> wait 10 rounds -> loop) with lifecycle unit test