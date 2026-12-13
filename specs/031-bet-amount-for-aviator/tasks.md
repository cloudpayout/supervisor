---

description: "Actionable, dependency-ordered implementation tasks for Aviator Bet Amount (data.bet_amount)"
---

# Tasks: Aviator Bet Amount (session data)

**Input**: Design documents from `/specs/031-bet-amount-for-aviator/`
**Prerequisites**: `plan.md`, `spec.md`, `research.md`, `data-model.md`, `contracts/aviator-session-file.md`, `contracts/bet-amount-script.md`, `quickstart.md`

**Tests**: Automated fast (`go test ./...`, zero browsers — Constitution v1.4.0 gate) and slow stand-in (`go test -tags slow ./tests/integration/`) tests are explicitly required by `spec.md` (FR-012, SC-001–SC-006) and included in each relevant user story phase.

**Organization**: Tasks are grouped by user story so each increment can be implemented and validated independently.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Maps the task to its user story (`[US1]`, `[US2]`, `[US3]`, `[US4]`)
- Exact repository-relative file paths are included in every task

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Establish a clean baseline before modifying session parsing, worker scripts, or tests

- [X] T001 Run baseline fast default suite (`go test ./...`) from repository root to verify existing unit and fast CLI tests pass with zero browser launches

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core session contract, shared OOPIF pane-eval helper, and shared stand-in stake control required by all user stories

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T002 Add `BetAmount float64` to `PlayPreferences` and enforce mandatory `data.bet_amount` (must be present and non-null; finite, strictly positive JSON number `> 0`; zero/negative/non-numeric/non-finite fail parse; unknown keys under `data` beyond `auto_cashout`, `strategy`, and `bet_amount` fail parse) for all casinos with `found.Game == "aviator"` (`onewin` and `brazino`) in `internal/session/file.go`
- [X] T003 [P] Extract reusable internal helper `evalPaneScript(ctx, expr, worldName, logTargets, isRetryable, debugLog)` in `internal/worker/autocashout.go` over the existing Spribe OOPIF probe (`pickFirstAviatorNextCDPTarget` → `Page.getFrameTree` isolated world) while keeping `SetAutoCashout` behavior and `internal/worker/autocashout_test.go` unchanged
- [X] T004 [P] Extend shared loopback stand-in (`standIn` and `betControlHTMLWithReject` / `/supervisor-pane-state`) in `tests/integration/onewin_helpers_test.go` with `<div class="spinner big"><div class="input"><input id="bet-in" value="1.00" /></div></div>`, configurable `betDefault`, `minBet`/`maxBet` clamping on `blur`, `rejectBetAmount`, `betCommaDecimal` Spanish comma formatting, `breakBetAmount` (`"break-bet"` drift simulation), and `bet-amount` event ping; and update `sessionData()` in `tests/integration/casino_helpers_test.go` to include `"bet_amount":5` for `onewin` and `brazino`

**Checkpoint**: Session parser enforces mandatory `data.bet_amount`, shared OOPIF probe accepts custom pane scripts, and shared stand-in models the first-pane bet amount spinner

---

## Phase 3: User Story 1 - Set a custom Aviator bet amount from session data (Priority: P1) 🎯 MVP

**Goal**: Automatically set and verify `data.bet_amount` on the first bet control pane (`.controls app-bet-control` → `.spinner.big .input input`) immediately after `SetAutoCashout` during post-ready entry across both `onewin` and `brazino`

**Independent Test**: Unit tests in `tests/unit/session_file_test.go` and `internal/worker/betamount_test.go` pass (`go test ./internal/session/... ./internal/worker/... ./tests/unit/...`), and starting a stand-in `onewin` or `brazino` instance with a custom `data.bet_amount` distinct from `"1.00"` applies that stake on the first pane before `entry=ready`

### Implementation & Tests for User Story 1

- [X] T005 [P] [US1] Create embedded Spribe stake configuration script `internal/worker/scripts/setting-bet-amount.js` per `specs/031-bet-amount-for-aviator/contracts/bet-amount-script.md` and reference `setting-bet-amount.js`: validate finite `BET_AMOUNT > 0` (`invalid_bet_amount`), wait via `MutationObserver` up to `BET_AMOUNT_DOM_WAIT_MS` for `.controls app-bet-control` (`no_pane`), `.spinner.big` (`no_bet_amount_spinner`), spinner not `.disabled` (`bet_amount_spinner_disabled`), `.input input` (`no_bet_amount_input`), and `!input.disabled` (`bet_amount_input_disabled`), format ≤2 decimal places with `toFixed(2)` else `String(wantNum)`, focus and assign via native `HTMLInputElement.prototype` value setter, dispatch `keydown` → `keypress` → `input` → `change` → `keyup` → `blur`, settle `150ms`, and verify locale-aware `parseNumericAmount` within `1e-6` tolerance over `Math.min(BET_AMOUNT_DOM_WAIT_MS, 2000)` ms returning `{"ok":true,"bet_amount":"..."}` or `{"ok":false,"step":"bet_amount_mismatch"}`
- [X] T006 [US1] Implement `SetBetAmount(ctx context.Context, amount float64) error`, `buildBetAmountExpr`, `betAmountStepRetryable` (`no_pane`, `no_bet_amount_spinner`, `bet_amount_spinner_disabled`, `no_bet_amount_input` retryable; `invalid_bet_amount`, `bet_amount_input_disabled`, `bet_amount_mismatch` terminal), and `BindBetAmountDebug` (`SUPERVISOR_BETAMOUNT_DEBUG=1`) in `internal/worker/betamount.go` using `evalPaneScript` with isolated world `"supervisorBetAmount"` and embedding `scripts/setting-bet-amount.js` (depends on T003, T005)
- [X] T007 [US1] Wire `SetBetAmount(configCtx, prefs.BetAmount)` immediately after `SetAutoCashout(configCtx, prefs.AutoCashout)` inside a shared 90-second `autocashoutBudget` context in `internal/worker/run.go`, bind optional `BindBetAmountDebug` when `SUPERVISOR_BETAMOUNT_DEBUG=1` or `SUPERVISOR_AUTOCASHOUT_DEBUG=1`, and fail/teardown before `entry=ready` on error (depends on T002, T006)
- [X] T008 [P] [US1] Add unit tests covering retryable vs terminal `bet_amount` steps, `buildBetAmountExpr` injection of `BET_AMOUNT_DOM_WAIT_MS` and `BET_AMOUNT`, and embedded script markers in `internal/worker/betamount_test.go`
- [X] T009 [P] [US1] Update valid `onewin` and `brazino` session fixtures in `tests/unit/session_file_test.go` to include `bet_amount` and add unit tests asserting integer and decimal `data.bet_amount` values (`5`, `10.5`, `25.75`) populate `PlayPreferences.BetAmount` accurately

**Checkpoint**: User Story 1 delivers end-to-end custom `data.bet_amount` parsing and first-pane configuration during post-ready entry for both `onewin` and `brazino`

---

## Phase 4: User Story 2 - Refuse missing or invalid bet amounts and tear down if UI rejects the stake (Priority: P1)

**Goal**: Strictly refuse omitted/`null`/zero/negative/non-numeric/non-finite `data.bet_amount` and extra `data` keys at parse time with zero instances created and zero secret leakage, and keep all fast CLI refusal tests aligned with the amended `data` contract

**Independent Test**: `go test ./tests/unit/... ./tests/integration/...` (fast default suite, zero browsers) confirms `session.Parse` and `supervisor start` refuse every invalid `data.bet_amount` payload on both `onewin` and `brazino` with zero registry rows and zero cookie values in errors

### Tests & Fixture Alignment for User Story 2

- [X] T010 [P] [US2] Add parse-failure unit test cases for both `onewin` and `brazino` (omitted `bet_amount`, explicit `"bet_amount": null`, `0`, negative `-5`, string `"5"`, boolean `true`, object `{}`, and extra unknown key under `data`, plus verifying cookie secret never appears in errors) in `tests/unit/session_file_test.go`
- [X] T011 [P] [US2] Create fast CLI integration tests (zero browsers) in `tests/integration/aviator_bet_amount_test.go` verifying `supervisor start` refuses omitted `bet_amount`, `"bet_amount": null`, `0`, `-5`, `"5.00"`, and unknown `data` keys for both `onewin` and `brazino`, leaves the registry empty, and never prints cookie secrets in stderr/stdout
- [X] T012 [P] [US2] Update baseline Aviator session JSON payloads in existing fast integration tests to include `"bet_amount":5` while preserving each test's specific refusal/help assertion in `tests/integration/start_help_test.go`, `tests/integration/start_flags_test.go`, `tests/integration/casino_usage_test.go`, `tests/integration/strategy_refuse_test.go`, `tests/integration/game_scores_refuse_test.go`, and `tests/integration/onewin_aviator_autocashout_test.go`

**Checkpoint**: All parse refusals and fast CLI tests pass with zero browsers and zero secret leakage

---

## Phase 5: User Story 3 - Stop safely if the bet amount drifts during strategy execution (Priority: P2)

**Goal**: Re-verify both `data.auto_cashout` and `data.bet_amount` atomically on the first bet control pane before evaluating strategy conditions on every newly completed round, stopping the instance and cleaning up browser data immediately on `bet_amount_mismatch`

**Independent Test**: `go test ./internal/worker/...` proves `RunStrategy` stops immediately without invoking `placeBet` when `VerifyBetPane` returns `strategy:pane_drift:bet_amount_mismatch`, and `VerifyBetPane` checks both `auto_cashout` (`0.011`) and `bet_amount` (`1e-6`, locale-aware) in a single CDP evaluation

### Implementation & Tests for User Story 3

- [X] T013 [US3] Update `strategyRunnerDeps.verify`, `RunStrategy`, and `runStrategyWithDeps` in `internal/worker/strategy.go` to accept `betAmount float64`, and replace `VerifyAutoCashout(ctx, multiplier)` with unified single-eval `VerifyBetPane(ctx, multiplier, betAmount)` checking `.controls app-bet-control` → `.second-row`, `.cash-out-switcher app-ui-switcher div`, `.cashout-spinner app-spinner .input input` (`0.011` tolerance), and `.spinner.big .input input` (locale-aware numeric parsing, `1e-6` tolerance) so `"value_mismatch"`, `"switch_still_off"`, `"automatic_off"`, and `"bet_amount_mismatch"` all return `strategy:pane_drift:<step>` while transient misses (`no_pane`, `no_input`, `no_bet_amount_input`) return `nil`
- [X] T014 [US3] Pass `prefs.BetAmount` to `RunStrategy(taskCtx, prog, prefs.AutoCashout, prefs.BetAmount, scores, taskCancel, sink.Notice, onState)` in `internal/worker/run.go` (depends on T007, T013)
- [X] T015 [P] [US3] Update existing `runStrategyWithDeps` test calls to pass `betAmount` and add unit tests verifying `strategy:pane_drift:bet_amount_mismatch` stops the runner immediately without calling `placeBet` (and verifying `VerifyBetPane` expression includes both auto-cashout and `.spinner.big .input input` checks) in `internal/worker/strategy_test.go`

**Checkpoint**: Per-round drift protection enforces both `data.auto_cashout` and `data.bet_amount` atomically with zero extra CDP round-trips

---

## Phase 6: User Story 4 - Verify bet amount behavior on the local stand-in without live casino calls (Priority: P2)

**Goal**: Confirm end-to-end custom bet amount setup (`onewin` real/demo and `brazino` Spanish comma decimal), UI min/max clamping & rejection teardown, post-ready bet amount drift stops, secret hygiene, and zero regressions across all existing slow stand-in integration tests

**Independent Test**: `go test -tags slow -timeout 45m ./tests/integration/` passes with zero requests to live casino hosts (`1win.com` / `brazino777.mx`), complete profile cleanup on every failure/stop, and zero secrets in logs or registry

### Stand-In Tests & Slow Fixture Alignment for User Story 4

- [X] T016 [P] [US4] Update hardcoded Aviator session JSON literals to include `"bet_amount":5` across existing slow entry/prefs/screenshot/balance stand-in tests in `tests/integration/onewin_aviator_ready_test.go`, `tests/integration/onewin_aviator_entering_test.go`, `tests/integration/onewin_aviator_prefs_test.go`, `tests/integration/onewin_aviator_currency_fail_test.go`, `tests/integration/onewin_aviator_game_config_test.go`, `tests/integration/onewin_aviator_slow_currency_test.go`, `tests/integration/onewin_aviator_live_frame_test.go`, `tests/integration/onewin_aviator_confirmation_test.go`, `tests/integration/onewin_start_test.go`, `tests/integration/casino_screenshot_test.go`, and `tests/integration/session_info_balance_slow_test.go`
- [X] T017 [P] [US4] Update hardcoded Aviator session JSON literals to include `"bet_amount":5` across existing slow scores and strategy stand-in tests in `tests/integration/game_scores_test.go`, `tests/integration/game_scores_empty_test.go`, `tests/integration/game_scores_concurrent_test.go`, `tests/integration/game_scores_delay_test.go`, `tests/integration/game_scores_accumulated_test.go`, `tests/integration/strategy_threelow_test.go`, `tests/integration/strategy_states_test.go`, and `tests/integration/strategy_stop_test.go`
- [X] T018 [US4] Add slow stand-in integration tests (`slowTestsEnabled()` / `requireHeadlessShell`) in `tests/integration/aviator_bet_amount_test.go` proving: (1) `onewin` integer & decimal `data.bet_amount` (real and demo) configured on first pane (`bet-amount` event verified) + `screenshot` + `stop`, (2) `brazino` custom `data.bet_amount` with `betCommaDecimal: true` (`"12,50"`) configured and verified, (3) UI clamping (`minBet: 10` with `bet_amount: 2`, `maxBet: 100` with `bet_amount: 500`) and `rejectBetAmount: true` fail fast, remove instance from `status`, and delete profile directory, (4) post-ready `breakBetAmount: true` stops `onewin` and `brazino` instances on the next completed round without placing bets and deletes profile directory, and (5) zero live casino requests and zero cookie secrets in logs/registry/output (depends on T004, T011, T014)

**Checkpoint**: All fast and slow stand-in confirmations prove every acceptance scenario and edge case across `onewin` and `brazino` with zero live traffic

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Documentation alignment and final verification gates

- [X] T019 [P] Update `.agents/skills/aviator-oopif/SKILL.md` to document `internal/worker/scripts/setting-bet-amount.js` (`.spinner.big .input input`), `SetBetAmount`, unified `VerifyBetPane`, and `SUPERVISOR_BETAMOUNT_DEBUG=1`
- [X] T020 Run full fast default verification suite (`go test ./...`) from repository root and confirm 100% pass with zero browser launches
- [ ] T021 Run targeted and full slow browser integration suite per `specs/031-bet-amount-for-aviator/quickstart.md` (`go test -tags slow -timeout 45m ./tests/integration/`) when `bin/chrome-headless-shell` is available, verifying zero live casino traffic and clean profile teardown

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup)**: No dependencies — runs immediately (`T001`).
- **Phase 2 (Foundational)**: Depends on Phase 1 — **BLOCKS** all user stories (`T002`, `T003`, `T004`).
- **Phase 3 (US1 - P1 MVP)**: Depends on Phase 2 (`T005`–`T009`).
- **Phase 4 (US2 - P1)**: Depends on `T002` (Phase 2); can run in parallel with US1 after Phase 2 (`T010`–`T012`).
- **Phase 5 (US3 - P2)**: Depends on `T003` (Phase 2) and `T007` (US1 `run.go` wiring) for `T014` (`T013` and `T015` can start right after Phase 2).
- **Phase 6 (US4 - P2)**: `T016` and `T017` depend only on `T002`/`T004`; `T018` depends on `T004`, `T011`, and `T014`.
- **Phase 7 (Polish)**: Depends on all desired stories completing (`T019`–`T021`).

### User Story Dependencies

- **US1 (P1)**: Core `setting-bet-amount.js`, `SetBetAmount`, `run.go` wiring, and unit tests.
- **US2 (P1)**: Parse-refusal unit tests, fast CLI refusal tests, and fast test fixture updates (independent of US1 browser runner).
- **US3 (P2)**: Per-round `VerifyBetPane` drift check + `RunStrategy` wiring + strategy unit tests.
- **US4 (P2)**: End-to-end slow stand-in suite and slow test fixture alignment proving US1 + US2 + US3 against loopback Chrome.

### Parallel Opportunities

- **Phase 2**: `T002`, `T003`, and `T004` touch separate files (`internal/session/file.go`, `internal/worker/autocashout.go`, `tests/integration/{onewin,casino}_helpers_test.go`) and can run in parallel.
- **Phase 3 (US1)**: `T005`, `T008`, and `T009` can run in parallel; `T006` follows `T005`, and `T007` follows `T006`.
- **Phase 4 (US2)**: `T010`, `T011`, and `T012` touch disjoint test files and can run in parallel.
- **Phase 5 (US3)**: `T013` → `T014`; `T015` can be written alongside `T013`.
- **Phase 6 (US4)**: `T016` and `T017` touch disjoint test files and can run in parallel while `T018` adds the new slow stand-in tests.

---

## Parallel Example: User Story 1

```text
# Parallel batch after Phase 2 completes:
T005 [P] [US1] Create internal/worker/scripts/setting-bet-amount.js
T008 [P] [US1] Add unit tests in internal/worker/betamount_test.go
T009 [P] [US1] Update valid bet_amount unit tests in tests/unit/session_file_test.go

# Sequential integration in internal/worker/:
T006 [US1] Implement SetBetAmount in internal/worker/betamount.go (after T003, T005)
T007 [US1] Wire SetBetAmount into internal/worker/run.go (after T002, T006)
```

---

## Implementation Strategy

### MVP First (User Story 1 + User Story 2)

1. Complete Phase 1 (Setup) + Phase 2 (Foundational).
2. Complete Phase 3 (US1) and Phase 4 (US2) — delivers mandatory `data.bet_amount` parsing, strict refusals, and automatic first-pane stake configuration with fast default tests passing (`go test ./...`).
3. Validate fast suite before adding per-round drift and full slow stand-in coverage.

### Full Feature Delivery

1. Complete Phase 5 (US3) for atomic per-round `VerifyBetPane` drift stops.
2. Complete Phase 6 (US4) for slow stand-in integration coverage across `onewin` and `brazino` (clamping, rejection, comma decimals, drift stops, zero regressions).
3. Complete Phase 7 (Polish) updating `aviator-oopif` skill docs and running `go test ./...` (and `go test -tags slow -timeout 45m ./tests/integration/`).

---

## Notes

- Constitution v1.4.0: Always run `go test ./...` as the fast default verification gate; never run browser tests by default without `-tags slow`.
- Never commit session files, cookies, or live screenshots.
- Every task cites exact repository paths and traces to `specs/031-bet-amount-for-aviator/spec.md` FR-001–FR-012 and SC-001–SC-006.

---

## Phase 8: Convergence

- [X] T022 Update `VerifyBetPane` in `internal/worker/strategy.go` to call `evalPaneScript` with a `verifyPaneStepRetryable` predicate (including `no_pane`, `no_input`, and `no_bet_amount_input`) so a `no_bet_amount_input` on a CDP target falls back to `Page.getFrameTree` isolated-world probing instead of terminating early, and add unit tests for `verifyPaneStepRetryable` in `internal/worker/strategy_test.go` per FR-007 / plan: Architecture §3 (partial)
- [X] T023 Harden locale-aware thousands parsing in `parseNumericAmount` (`internal/worker/scripts/setting-bet-amount.js`) and `verifyBetPaneExpr` (`internal/worker/strategy.go`) to strip repeated commas/dots (`"1,000,000"`, `"1.000.000"`) and single dot-thousands (`"1.000"` when `want >= 1000`) per FR-004 / FR-008 / spec: Edge Cases (partial)
- [X] T024 Pass `debugFn` into `evalAutoCashoutFrameTree` in `internal/worker/autocashout.go` instead of calling `autocashoutDebug` directly so `SUPERVISOR_BETAMOUNT_DEBUG=1` logs `frame_tree` diagnostics without requiring `SUPERVISOR_AUTOCASHOUT_DEBUG=1` per plan: Architecture §3 / T003 (partial)
- [X] T025 Add `assertStatusGone` and worker-log cookie-secret absence assertions to `TestAviatorBetAmountClampAndRejectTeardown` (and worker-log secret absence assertions to `TestOnewinAviatorBetAmountConfigured` and `TestBrazinoAviatorBetAmountSpanishComma`) in `tests/integration/aviator_bet_amount_test.go` per US4/AC3 / FR-011 (partial)
