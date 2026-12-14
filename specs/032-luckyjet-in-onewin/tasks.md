---

description: "Actionable task list for Lucky Jet on Onewin (full Aviator parity)"
---

# Tasks: Lucky Jet on Onewin

**Input**: Design documents from `/specs/032-luckyjet-in-onewin/`
**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md), [contracts/session-file.md](contracts/session-file.md), [contracts/luckyjet-surface.md](contracts/luckyjet-surface.md), [quickstart.md](quickstart.md)

**Tests**: Explicitly requested by `spec.md` (FR-019, SC-001–SC-006) and the project Constitution (fast offline default suite `go test ./...` with zero browsers and zero live casino traffic; browser stand-in integration tests gated behind `//go:build slow`).

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (`US1`, `US2`, `US3`, `US4`)
- Include exact repository-relative file paths in every description

## Path Conventions

- Go CLI application packages under `internal/` (`casino`, `registry`, `session`, `cli`, `worker`, `worker/scripts`)
- Fast unit tests under `internal/*/*_test.go` and `tests/unit/*_test.go`
- Fast and `//go:build slow` CLI/stand-in integration tests under `tests/integration/*_test.go`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Verify a clean baseline and establish the Lucky Jet single-context CDP probe primitives shared across all Lucky Jet stories.

- [X] T001 Run baseline fast suite (`go test ./...`) to confirm clean starting state before modifying multi-game contracts
- [X] T002 Create Lucky Jet single-context (`1play.gamedev-tech.cc` + loopback `?frame=luckyjet`/`live`/`1`) CDP target/frame matcher and evaluation helpers reusing `listPageFrames`, `evaluateInIsolatedWorld`, and `matchTargetForFrameURL` in `internal/worker/luckyjet_probe.go`
- [X] T003 [P] Add fast unit tests for `luckyJetCDPTargetURL`, `luckyJetGameFrameURL`, `pickFirstLuckyJetCDPTarget`, `pickPreferredLuckyJetFrame`, and outer `1win.com/.../v_1wingames:luckyjet` exclusion in `internal/worker/luckyjet_probe_test.go`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core multi-game catalog, registry `Game` persistence, mandatory top-level `"game"` session/snapshot validation, and existing Aviator test fixture updates that MUST complete before user story work.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [X] T004 Refactor `internal/casino/catalog.go` to add `GameSpec` (`ID` matching `^[a-z]+$`, `PlayPath`, `PlayPage`), register `aviator` (`casino/play/v_spribe:aviator`) and `luckyjet` (`casino/play/v_1wingames:luckyjet`) under `onewin` and `aviator` (`https://www.brazino777.mx/game/aviator`) under `brazino`, and add `IsValidGameID`, `(Casino).SupportsGame`, `(Casino).GameSpec`, and `StartURLForGame(casinoID, gameID, locale)`
- [X] T005 Add `Game string` (`json:"game,omitempty"`) and `(Instance).ResolvedGame() string` (returning `inst.Game` or legacy single-game fallback for pre-032 rows without `game`) to `internal/registry/types.go`
- [X] T006 Update `internal/session/file.go` to require mandatory top-level `"game"` (`json.RawMessage`: non-null, non-empty JSON string matching `^[a-z]+$` and registered on `casino`) on every casino session file (`onewin` and `brazino`), store it in `PlayPreferences.Game`, and enforce mandatory `data` (`auto_cashout` finite `>= 0`, valid bundled `strategy`, `bet_amount` finite `> 0`, `DisallowUnknownFields`) for both `aviator` and `luckyjet`
- [X] T007 [P] Update `internal/session/snapshot.go` to add `Game string` (`json:"game,omitempty"`), require valid registered `Game` when `HasSession` is true in `Snapshot.Validate()`, and validate `Prefs.BetAmount > 0` alongside `AutoCashout >= 0` and `Strategy` for both `aviator` and `luckyjet`
- [X] T008 Update `internal/cli/start.go` to capture `prefs.Game` from `session.Parse` and persist `inst.Game = prefs.Game` when writing the `registry.Instance` row
- [X] T009 Update `internal/worker/run.go` (`openTarget`, `openTargetFromSnapshot`, `activeSnap`, and crash-game dispatch predicate) to resolve `gameID` from `inst.ResolvedGame()` / `prefs.Game` / `snap.Game`, validate session/snapshot game match against `inst.Game`, and call `casino.StartURLForGame(inst.Casino, gameID, prefs.Locale)`
- [X] T010 [P] Update existing Aviator session JSON fixtures in `tests/unit/session_file_test.go`, `tests/unit/catalog_test.go`, `tests/unit/casinos_format_test.go`, `tests/unit/reload_socket_test.go`, and `tests/unit/registry_test.go` to include mandatory `"game": "aviator"` and reflect `onewin` listing `aviator` and `luckyjet`
- [X] T011 [P] Update existing Aviator session JSON fixtures in `tests/integration/casinos_test.go`, `tests/integration/casino_helpers_test.go`, `tests/integration/aviator_bet_amount_test.go`, `tests/integration/casino_screenshot_test.go`, `tests/integration/casino_secrets_test.go`, `tests/integration/casino_start_test.go`, `tests/integration/casino_usage_test.go`, `tests/integration/game_scores_accumulated_test.go`, `tests/integration/game_scores_concurrent_test.go`, `tests/integration/game_scores_delay_test.go`, `tests/integration/game_scores_empty_test.go`, `tests/integration/game_scores_refuse_test.go`, `tests/integration/game_scores_test.go`, `tests/integration/onewin_aviator_autocashout_test.go`, `tests/integration/onewin_aviator_confirmation_test.go`, `tests/integration/onewin_aviator_currency_fail_test.go`, `tests/integration/onewin_aviator_entering_test.go`, `tests/integration/onewin_aviator_game_config_test.go`, `tests/integration/onewin_aviator_live_frame_test.go`, `tests/integration/onewin_aviator_prefs_test.go`, `tests/integration/onewin_aviator_ready_test.go`, `tests/integration/onewin_aviator_slow_currency_test.go`, `tests/integration/onewin_start_test.go`, `tests/integration/reload_slow_test.go`, `tests/integration/session_info_balance_slow_test.go`, `tests/integration/start_flags_test.go`, `tests/integration/strategy_refuse_test.go`, `tests/integration/strategy_states_test.go`, `tests/integration/strategy_stop_test.go`, and `tests/integration/strategy_threelow_test.go` to include mandatory `"game": "aviator"`
- [X] T012 Verify foundational checkpoint with `go test ./...` (all existing Aviator and catalog fast tests green with mandatory `"game"`)

**Checkpoint**: Foundation ready — multi-game catalog, registry `Game`, mandatory `"game"` session/snapshot parsing, and updated Aviator fixtures all pass `go test ./...`.

---

## Phase 3: User Story 1 - Discover `luckyjet` and reach configured Lucky Jet ready on Onewin (Priority: P1) 🎯 MVP

**Goal**: Enable operators to discover `luckyjet` via `supervisor casinos`, start a `onewin` `luckyjet` session (with optional `locale`, `currency`, `demo`), automatically complete `onewin`'s outer-page currency modal and Play/Demo flow, reach **Lucky Jet ready** inside `1play.gamedev-tech.cc` within 60s, and configure + verify first-panel `data.auto_cashout` and `data.bet_amount` within the 2-minute configured-entry budget while leaving the second panel untouched.

**Independent Test**: `supervisor casinos` prints `brazino` (` - aviator`) and `onewin` (` - aviator`, ` - luckyjet`). Against the local loopback Lucky Jet stand-in (`?frame=luckyjet`), `supervisor start` with `"casino": "onewin"`, `"game": "luckyjet"`, and valid `data` completes modal/Play/Demo, reaches **Lucky Jet ready**, enables `autoCashOut` at `data.auto_cashout`, sets `bet_amount` to `data.bet_amount` on `div[data-slot-id="0"]`, leaves `div[data-slot-id="1"]` untouched, lists the instance in `status`, and makes zero live requests.

### Implementation for User Story 1

- [X] T013 [P] [US1] Create embedded Lucky Jet auto-cashout script in `internal/worker/scripts/luckyjet-autocashout.js` targeting `div[data-slot-id="0"]`, idempotently clicking `label[data-bet-toggle="autoCashOut"] input` only when `!checkbox.checked`, setting `div[data-bet-auto-cash-out] input` via native setter + `keydown`/`keypress`/`input`/`change`/`keyup`/`blur`, and verifying `checkbox.checked === true` and numeric match within `0.011`
- [X] T014 [P] [US1] Create embedded Lucky Jet bet-amount script in `internal/worker/scripts/luckyjet-bet-amount.js` targeting `div[data-slot-id="0"]` → `div[data-bet-amount-controller] div[data-bet-amount] input`, setting value via native setter + `keydown`/`keypress`/`input`/`change`/`keyup`/`blur`, waiting ~150ms for UI clamping, and verifying locale-aware numeric equivalence within `1e-6`
- [X] T015 [US1] Implement `EnterLuckyJet(ctx, prefs)` in `internal/worker/luckyjet.go` reusing `onewin`'s outer-page modal helpers (`playCardShowsCurrency`, `openCurrency`, `chooseCurrency`, `activatePlay`) and waiting up to 60s for **Lucky Jet ready** (`div[data-slot-id="0"]` visible with width/height > 8 plus `button[data-bet-button]`, `div[data-history-strip]`, or `span[data-balance]`) across same-origin iframe, `Page.getFrameTree` isolated world `supervisorLuckyJetReady`, and `1play.gamedev-tech.cc` CDP target
- [X] T016 [US1] Implement `SetLuckyJetAutoCashout(ctx, multiplier)` and `SetLuckyJetBetAmount(ctx, amount)` using `luckyjet_probe.go` and the embedded scripts (with `SUPERVISOR_AUTOCASHOUT_DEBUG` / `SUPERVISOR_BETAMOUNT_DEBUG` logging and non-retryable fail-fast on `value_mismatch`, `switch_still_off`, `bet_amount_mismatch`) in `internal/worker/luckyjet_controls.go`
- [X] T017 [US1] Wire `gameID == "luckyjet"` entry (`EnterLuckyJet`), optional `InstallDemoModeDismiss`, and first-panel setup (`SetLuckyJetAutoCashout` + `SetLuckyJetBetAmount`) inside `internal/worker/run.go` preserving `entry=entering` → `entry=ready` transitions and teardown on error/timeout
- [X] T018 [P] [US1] Extend `standIn` in `tests/integration/onewin_helpers_test.go` with `luckyJet bool` mode serving `onewin`'s outer currency/Play/Demo modal plus `?frame=luckyjet` containing `div[data-slot-id="0"]` (autoCashOut checkbox, autoCashOut input, bet amount input with min/max clamping & drift polling, `button[data-bet-button]`), untouched `div[data-slot-id="1"]`, `div[data-history-strip]` (with optional `"?"` placeholders), and `span[data-balance]` (3 child spans)
- [X] T019 [US1] Add `//go:build slow` stand-in integration tests for `onewin` `luckyjet` discovery, default & explicit `locale`/`currency`/`demo` entry, first-panel `auto_cashout` + `bet_amount` setup, second-panel untouched, and headed/`--headless` parity in `tests/integration/onewin_luckyjet_test.go`

**Checkpoint**: User Story 1 is complete and independently testable — `onewin` `luckyjet` reaches configured `ready` with auto-cashout and bet amount applied.

---

## Phase 4: User Story 2 - Run strategies and inspect live Lucky Jet scores, state, balance, screenshots, and reloads (Priority: P1)

**Goal**: Deliver full post-ready crash-game parity for `onewin` `luckyjet`: cumulative post-load `game scores` (ignoring pre-load history and `"?"` placeholders), bundled wait-and-bet `data.strategy` with `waiting`/`careful`/`betting` activity states and single-click-per-round bet placement on never-disabled `button[data-bet-button]`, per-round `VerifyLuckyJetBetPane`, live `session info` `balance` from `span[data-balance]`, `screenshot`, and `reload` preserving `game: luckyjet`.

**Independent Test**: On the Lucky Jet stand-in with pre-existing initial history, `"?"` placeholders, advancing synthetic rounds, and updating balance, confirm `game scores` starts empty and accumulates every live round chronologically, confirm bundled strategy transitions `waiting` → `careful` → `betting` and clicks `button[data-bet-button]` once per triggered round, confirm `session info` prints all 6 lines including live `balance` (and `0.00` zero balance / `null` while entering), confirm `screenshot` succeeds within 15s, and confirm `reload` preserves `game: luckyjet` (and enforces `careful`/`betting` guard without `--force`).

### Implementation for User Story 2

- [X] T020 [P] [US2] Create embedded Lucky Jet bet placement script in `internal/worker/scripts/luckyjet-place-bet.js` targeting `div[data-slot-id="0"]` → `button[data-bet-button]` (wait up to 800ms, click inside `try/catch`, no disabled-attribute rejection)
- [X] T021 [P] [US2] Create embedded Lucky Jet balance script in `internal/worker/scripts/luckyjet-read-balance.js` reading `span[data-balance]` via `children[0].textContent.trim() + '.' + children[2].textContent.trim()` (plus optional `children[3+]` currency text, falling back to normalized `textContent` if `< 3` children)
- [X] T022 [US2] Add `VerifyLuckyJetBetPane(ctx, multiplier, betAmount)` (checking `autoCashOut` `.checked === true`, auto-cashout multiplier within `0.011`, and bet amount within `1e-6`, returning `strategy:pane_drift:<step>` on hard mismatch) and `PlaceLuckyJetBet(ctx)` (8s budget) to `internal/worker/luckyjet_controls.go`
- [X] T023 [US2] Make `ScoresBinding` game-aware (`NewScoresBinding(game string)`) in `internal/worker/scores.go`: for `"luckyjet"`, use `luckyJetCDPTargetURL` in `noteTarget` and `luckyjet_probe.go` in `pullPreferredVisible`, add `installLuckyJetScoresObserverJS` (`MutationObserver` on `div[data-history-strip]` `{ childList: true }` ignoring `"?"` and publishing filtered snapshot) and `readLuckyJetScoresJS` (`[...history.children]` filtering out `""` and `"?"`), and expose `InstallScoresObserverForGame(ctx, scores)` while keeping Aviator behavior unchanged
- [X] T024 [P] [US2] Add fast unit tests for Lucky Jet `"?"` filtering, pre-load exclusion, chronological append/prepend merge, and push+poll deduplication in `internal/worker/scores_merge_test.go`
- [X] T025 [US2] Add `ReadLuckyJetBalance(ctx)` and `ReadBalanceForGame(ctx, gameID)` in `internal/worker/balance.go` probing the single `1play.gamedev-tech.cc` context (CDP target → `Page.getFrameTree` isolated world `supervisorBalance` → loopback root fallback) and reusing `NormalizeBalance` + `encodeBalancePayload`
- [X] T026 [P] [US2] Add fast unit tests for `ReadLuckyJetBalance` target/frame matching and zero-balance (`0.00`) / `null` normalization in `internal/worker/balance_test.go`
- [X] T027 [US2] Update `internal/worker/strategy.go` to add `RunStrategyForGame(ctx, gameID, prog, multiplier, betAmount, scores, stop, notice, onState)` dispatching `VerifyLuckyJetBetPane` + `PlaceLuckyJetBet` for `"luckyjet"` and enforcing an explicit `lastBetRoundLen` invariant so `placeBet` can execute at most once per newly completed round (`len(msg.Scores) > lastBetRoundLen`)
- [X] T028 [P] [US2] Add fast unit tests in `internal/worker/strategy_test.go` verifying the single-click-per-round `lastBetRoundLen` guard and `waiting` → `careful` → `betting` transitions
- [X] T029 [US2] Wire `NewScoresBinding(gameID)`, `ReadBalanceForGame(balCtx, gameID)`, `InstallScoresObserverForGame`, and `RunStrategyForGame` in `internal/worker/run.go` (returning game-aware `"luckyjet not ready"` / `"aviator not ready"` errors while entering)
- [X] T030 [P] [US2] Update `internal/cli/session_info.go` (`FormatSessionInfo` and `sessionBalanceEligible`) to use `inst.ResolvedGame()` so `game: luckyjet` is printed and both `aviator` and `luckyjet` running+ready instances query live balance
- [X] T031 [P] [US2] Update `internal/cli/game_scores.go` to allow `inst.ResolvedGame()` in `{"aviator", "luckyjet"}`, return game-specific `<game> not ready` while `entering`, and refuse unsupported/blank instances with empty stdout
- [X] T032 [P] [US2] Update `internal/cli/reload.go` to validate `snap.Game == inst.ResolvedGame()` before teardown and copy `Game: inst.Game` into the replacement `registry.Instance` row
- [X] T033 [US2] Add `//go:build slow` stand-in tests for `onewin` `luckyjet` cumulative post-load `game scores` (with `"?"` filtering and pre-load exclusion), bundled `threelow` strategy execution with `waiting`/`careful`/`betting` state logs and single bet click per round, live `session info` `balance` (including `0.00` zero balance and `null` while entering), `screenshot`, and `reload` (including deleted session file + `careful`/`betting` guard and `--force`) in `tests/integration/onewin_luckyjet_test.go`

**Checkpoint**: User Story 2 is complete — `onewin` `luckyjet` achieves full functional parity with `onewin` `aviator`.

---

## Phase 5: User Story 3 - Require explicit game selection and enforce fail-closed validation, drift stops, and teardown (Priority: P2)

**Goal**: Ensure every invalid game selection, missing `"game"` field, casino/game mismatch, invalid `data`, missing currency, UI-clamped/rejected control value, entry timeout, or mid-run bet-panel drift fails clearly and tears down cleanly with complete browser-data cleanup, and ensure CLI help text accurately reflects multi-game support.

**Independent Test**: Fast parse-refusal tests prove zero instances created for missing/null/invalid `"game"`, `"brazino"` + `"luckyjet"`, and missing/invalid `data`; stand-in tests prove immediate teardown and browser-data removal on missing currency, entry timeout, UI-clamped auto-cashout or bet amount, mid-run auto-cashout or bet-amount drift, missing bet button, and `supervisor stop`.

### Implementation for User Story 3

- [X] T034 [P] [US3] Expand fast session parse tests in `tests/unit/session_file_test.go` covering missing `"game"`, `"game": null`, empty/non-string `"game"`, non-lowercase/punctuated/URL identifiers (`LuckyJet`, `lucky-jet`, `lucky_jet`, `luckyjet1`), `"casino": "brazino"` + `"game": "luckyjet"`, unknown game on `onewin`, and missing/invalid `data` (`auto_cashout`, `strategy`, `bet_amount`, unknown keys) on `luckyjet`
- [X] T035 [P] [US3] Add fast CLI integration tests (no browsers) in `tests/integration/luckyjet_parse_fast_test.go` covering `supervisor start` refusal for missing/invalid `"game"` and `brazino` + `luckyjet`, `supervisor casinos` alphabetical output (`onewin` → ` - aviator`, ` - luckyjet`), `supervisor session info` formatting for seeded `luckyjet` rows (`entering` vs `ready`), and `supervisor game scores` refusal for `luckyjet` `entering` and blank instances
- [X] T036 [P] [US3] Update CLI `--help` text in `internal/cli/start.go`, `internal/cli/session_info.go`, and `internal/cli/game_scores.go` to document mandatory `"game"` selection and multi-game support (`aviator` and `luckyjet`), and update help assertions in `tests/integration/start_help_test.go`, `tests/integration/session_info_help_test.go`, and `tests/integration/game_scores_help_test.go`
- [X] T037 [US3] Add `//go:build slow` stand-in failure & teardown tests in `tests/integration/onewin_luckyjet_test.go` covering missing requested `currency` fail-fast, entry timeout, UI-clamped/rejected `auto_cashout` and `bet_amount`, mid-run auto-cashout checkbox unchecked / multiplier drift / bet-amount drift stops, missing bet button stop, and `supervisor stop` profile deletion

**Checkpoint**: User Story 3 is complete — all parse refusals, safety stops, teardown rules, and help docs are verified.

---

## Phase 6: User Story 4 - Verify Lucky Jet offline on local stand-in with zero secret leakage and multi-game isolation (Priority: P3)

**Goal**: Prove strict multi-instance isolation between concurrent `onewin` `luckyjet` and `onewin` `aviator` runs, zero session secret leakage across all outputs/logs/errors/files, zero live casino/game host requests in automated tests, and zero regressions across `onewin` `aviator`, `brazino` `aviator`, and blank starts.

**Independent Test**: Automated tests run concurrent `onewin` `luckyjet` and `onewin` `aviator` stand-in instances verifying isolated profiles/logs/scores/states/balances, assert zero known cookie secret occurrences across stdout/stderr/logs/registry/filenames, and verify all fast unit tests and slow regression tests pass with zero live requests.

### Implementation for User Story 4

- [X] T038 [P] [US4] Update fast unit tests in `tests/unit/session_info_format_test.go`, `tests/unit/game_scores_test.go`, and `tests/integration/game_scores_refuse_test.go` to cover `luckyjet` formatting, legacy row fallback, and updated multi-game refusal messages
- [X] T039 [US4] Add `//go:build slow` concurrent `onewin` `luckyjet` + `onewin` `aviator` isolation test and end-to-end secret-hygiene assertions (checking stdout, stderr, instance logs, registry JSON, and screenshot filenames on both success and failure/reload paths) in `tests/integration/onewin_luckyjet_test.go`

**Checkpoint**: All four user stories are independently implemented and verified.

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Final static analysis, full fast-suite gate verification, and quickstart validation across all stories.

- [X] T040 Run `go vet ./...` and full default fast test suite (`go test ./...`) confirming 100% pass with zero browsers launched and zero live casino requests
- [ ] T041 Run `//go:build slow` Lucky Jet + Aviator regression tests (`go test -tags slow -v -timeout 15m ./tests/integration/ -run 'TestOnewinLuckyJet|TestCasinos|TestSessionInfo|TestGameScores|TestBrazino|TestReload'`) per `specs/032-luckyjet-in-onewin/quickstart.md` (when Chrome and `bin/chrome-headless-shell` are available in the environment)
- [X] T042 Review all modified files against `specs/032-luckyjet-in-onewin/spec.md` FR-001–FR-020 and `specs/032-luckyjet-in-onewin/contracts/` ensuring zero secret leakage and no stray temporary files

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup)**: No dependencies — starts immediately.
- **Phase 2 (Foundational)**: Depends on Phase 1 — **BLOCKS** all user stories (`US1`, `US2`, `US3`, `US4`).
- **Phase 3 (US1 — P1 MVP)**: Depends on Phase 2. Delivers catalog discovery, `onewin` `luckyjet` entry, and first-panel `auto_cashout` + `bet_amount` setup.
- **Phase 4 (US2 — P1)**: Depends on Phase 2 and builds on US1's worker dispatch (`T017`) and stand-in (`T018`) to add scores, strategies, drift verification, bet placement, live balance, `session info`, `game scores`, and `reload`.
- **Phase 5 (US3 — P2)**: Fast parse tests (`T034`, `T035`) and help updates (`T036`) can run immediately after Phase 2; stand-in drift/failure tests (`T037`) depend on US1 + US2.
- **Phase 6 (US4 — P3)**: Fast unit updates (`T038`) can run after US2; concurrent isolation + secret hygiene stand-in tests (`T039`) depend on US1 + US2.
- **Phase 7 (Polish)**: Depends on all desired stories completing.

### Parallel Opportunities

- **Phase 1**: `T003` can run alongside `T002` once probe signatures are finalized.
- **Phase 2**: `T007` in parallel with `T006`; `T010` and `T011` in parallel after `T004`–`T009`.
- **Phase 3 (US1)**: `T013`, `T014`, and `T018` can all run in parallel (distinct script and test helper files).
- **Phase 4 (US2)**: `T020`, `T021`, `T030`, `T031`, and `T032` can run in parallel; `T024`, `T026`, and `T028` unit tests can run in parallel with their corresponding files.
- **Phase 5 (US3)**: `T034`, `T035`, and `T036` can all run in parallel.

---

## Parallel Example: User Story 1

```bash
# Create both Lucky Jet control scripts and the stand-in helper extension in parallel:
Task: "T013 [P] [US1] Create embedded Lucky Jet auto-cashout script in internal/worker/scripts/luckyjet-autocashout.js"
Task: "T014 [P] [US1] Create embedded Lucky Jet bet-amount script in internal/worker/scripts/luckyjet-bet-amount.js"
Task: "T018 [P] [US1] Extend standIn in tests/integration/onewin_helpers_test.go with luckyJet mode"
```

## Parallel Example: User Story 2

```bash
# Create bet/balance scripts and update CLI commands in parallel:
Task: "T020 [P] [US2] Create embedded Lucky Jet bet placement script in internal/worker/scripts/luckyjet-place-bet.js"
Task: "T021 [P] [US2] Create embedded Lucky Jet balance script in internal/worker/scripts/luckyjet-read-balance.js"
Task: "T030 [P] [US2] Update internal/cli/session_info.go for multi-game ResolvedGame() and balance eligibility"
Task: "T031 [P] [US2] Update internal/cli/game_scores.go to support both aviator and luckyjet"
Task: "T032 [P] [US2] Update internal/cli/reload.go to validate and preserve Game across reload"
```

---

## Implementation Strategy

### MVP First (Phases 1–3: Setup + Foundational + US1)

1. Complete Phase 1 (Setup + `luckyjet_probe.go`) and Phase 2 (multi-game catalog, registry `Game`, mandatory `"game"` session/snapshot validation, Aviator fixture updates).
2. Complete Phase 3 (User Story 1: `EnterLuckyJet`, `SetLuckyJetAutoCashout`, `SetLuckyJetBetAmount`, stand-in entry/setup verification).
3. **STOP and VALIDATE**: Confirm `go test ./...` passes and `onewin` `luckyjet` reaches configured `ready` on the stand-in.

### Full Parity Delivery (Phases 4–7)

1. Complete Phase 4 (US2: Lucky Jet `game scores` with `"?"` filtering, `RunStrategyForGame` with `lastBetRoundLen` guard, `VerifyLuckyJetBetPane`, `PlaceLuckyJetBet`, `ReadLuckyJetBalance`, CLI `session info`/`game scores`/`reload`).
2. Complete Phase 5 (US3: parse-refusal fast tests, help text updates, failure/drift teardown stand-in tests).
3. Complete Phase 6 (US4: concurrent `onewin` `luckyjet` + `onewin` `aviator` isolation and secret-hygiene verification).
4. Complete Phase 7 (`go vet ./...`, full `go test ./...`, and `//go:build slow` browser stand-in verification).

---

## Notes

- `[P]` tasks operate on separate files with no unmet dependencies and can be executed concurrently.
- `[US#]` labels trace every user-story task back to [spec.md](spec.md).
- Default verification gate is always `go test ./...` (no browsers, no live casino hosts). Browser integration tests under `tests/integration/` use `//go:build slow` and run explicitly with `-tags slow`.
- Never commit live session files, cookies, or live screenshots.

---

## Phase 8: Convergence

- [X] T043 CRITICAL: Fix JavaScript syntax error (`if !scores { return ""; }` → `if (!scores) return "";`) in `readScoresJS` inside `internal/worker/scores.go` and add a fast JS syntax/regression unit test so Aviator score reads remain unbroken per FR-020 (contradicts)
- [X] T044 Pass a retryable-step predicate (`no_pane`, `no_bet_button`) instead of `nil` in `PlaceLuckyJetBet` inside `internal/worker/luckyjet_controls.go` so `evalLuckyJetPaneScript` falls through across CDP target, `Page.getFrameTree`, and loopback root probes per FR-010 (partial)
- [X] T045 Add mandatory `"bet_amount": 5` to the three `onewin` `aviator` session fixtures in `tests/integration/reload_slow_test.go` so slow reload regression tests satisfy the session contract per FR-020 (partial)
- [X] T046 Expand `tests/integration/onewin_helpers_test.go` and `tests/integration/onewin_luckyjet_test.go` to assert second bet panel (`div[data-slot-id="1"]`) remains untouched, `reload` refuses without `--force` in `careful`/`betting`, `strategy state` log transitions and exact single-bet count (`== 1`) with all 5 live scores, plus UI-rejected auto-cashout (`rejectAutoCashout`) and bet-amount drift (`breakBetAmount`) teardowns per FR-007/FR-010/FR-011/FR-015/FR-019 (partial)
- [X] T047 Add multi-game (`luckyjet` / mandatory `"game"`) help-text assertions to `tests/integration/start_help_test.go`, `tests/integration/session_info_help_test.go`, and `tests/integration/game_scores_help_test.go` per FR-017 (partial)
- [ ] T048 Fetch `bin/chrome-headless-shell` (`./scripts/fetch-chrome-headless-shell.sh`) when prerequisites are available and execute the `//go:build slow` Lucky Jet and Aviator stand-in suite (`go test -tags slow -v -timeout 15m ./tests/integration/ -run 'TestOnewinLuckyJet|TestCasinos|TestSessionInfo|TestGameScores|TestBrazino|TestReload'`) per FR-019/SC-004/SC-005 (missing)
