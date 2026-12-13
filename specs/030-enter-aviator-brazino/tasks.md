---

description: "Actionable, dependency-ordered task list for entering and configuring Aviator on Brazino"
---

# Tasks: Enter and Configure Aviator on Brazino

**Input**: Design documents from `/specs/030-enter-aviator-brazino/`

**Prerequisites**: `plan.md`, `spec.md`, `research.md`, `data-model.md`, `contracts/brazino-session-file.md`, `contracts/cli-surface.md`, `quickstart.md`

**Tests**: Included per specification requirements (`FR-018`, `SC-003`–`SC-006`) and Constitution v1.4.0 (fast browser-free default suite `go test ./...` + explicit `//go:build slow` browser stand-in suite).

**Organization**: Tasks are grouped by user story in priority order (`US1` P1 → `US2` P1 → `US3` P2 → `US4` P3) so each increment can be implemented and verified cleanly.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: User story label (`[US1]`, `[US2]`, `[US3]`, `[US4]`) for story phases only
- Exact file paths included in every task description

## Path Conventions

- Single Go CLI repository (`cmd/supervisor`, `internal/{casino,session,strategy,cli,worker}`, `tests/{unit,integration}`)

---

## Phase 1: Setup (Baseline Verification)

**Purpose**: Verify clean fast-suite baseline before modifying catalog, session, worker, or CLI code

- [X] T001 Run fast default test suite baseline via `go test ./...` from repository root to confirm green starting state before edits

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Update the single authoritative casino catalog and strict session-file validator that all user stories depend on

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T002 Update `brazino` catalog entry (`ID: "brazino"`, `Page: "https://www.brazino777.mx/"`, `Game: "aviator"`, play URL `"https://www.brazino777.mx/game/aviator"` returned by `StartURL("brazino", "")`) and add per-casino capability flags (`SupportsLocale`, `SupportsDemo`, `SupportsCurrencyModal` = `true` for `onewin`, `false` for `brazino`; keep exported `PlayURL(locale)` backward-compatible for `onewin`) in `internal/casino/catalog.go` (`FR-001`, `FR-002`, `FR-004`)
- [X] T003 Generalize `sessionData` and `preferences` in `internal/session/file.go` so any casino with `found.Game == "aviator"` (`onewin` and `brazino`) requires top-level `data` containing exact keys `auto_cashout` (non-negative finite JSON number `>= 0`) and `strategy` (non-empty lowercase `[a-z]+` bundled name resolved via `strategy.Load`, rejecting unknown keys under `data`), and reject presence of `currency`, `demo` (whether `true`, `false`, or `null`), or `locale` when `!found.SupportsCurrencyModal` / `!found.SupportsDemo` / `!found.SupportsLocale` with clear errors (`<field> is not supported for brazino`) (`FR-003`, `FR-004`)
- [X] T004 [P] Update `tests/unit/catalog_test.go` to verify `brazino` `Game == "aviator"`, `StartURL("brazino", "") == "https://www.brazino777.mx/game/aviator"`, capability flags (`SupportsLocale`/`SupportsDemo`/`SupportsCurrencyModal`), `onewin` catalog & `StartURL` unchanged, and invalid identifiers (`Brazino`, `brazino777`, `www.brazino777.mx`, `brazino777.bet.br`) refused (`FR-001`, `FR-002`, `SC-003`)
- [X] T005 [P] Update `tests/unit/session_file_test.go` to verify valid `brazino` sessions require `data.auto_cashout` and `data.strategy`, reject missing `data`/`auto_cashout`/`strategy`/negative `auto_cashout`/unknown `data` keys/unknown strategy names, reject `demo` (`true`, `false`, `null`), `locale`, and `currency` for `brazino`, and preserve all existing `onewin` session parse rules (`FR-003`, `FR-004`, `SC-005`)

**Checkpoint**: Foundation ready (`go test ./tests/unit -run 'TestCatalog|TestSession'` green) — user story implementation can proceed

---

## Phase 3: User Story 1 - Start a Brazino session and complete Aviator entry and auto-cashout setup (Priority: P1) 🎯 MVP

**Goal**: Starting a `brazino` session opens `https://www.brazino777.mx/game/aviator`, skips `onewin`'s currency/play modal, detects Spribe Aviator iframe readiness (including OOPIFs via `Page.getFrameTree` isolated world, never matching outer wrapper divs), configures first-pane auto-cashout (handling Spanish comma decimals), transitions `entering` → `ready`, and lists `brazino` → ` - aviator` in `supervisor casinos`

**Independent Test**: Run `go test ./internal/worker/... ./tests/unit/... ./tests/integration/ -run 'TestAviatorTarget|TestCasinos|TestFormatCasinos'` to confirm direct-launch URL guards and `supervisor casinos` output (`brazino\n - aviator\nonewin\n - aviator\n`), plus slow stand-in entry check in US4

### Implementation for User Story 1

- [X] T006 [P] [US1] Implement `EnterAviatorForCasino(ctx, casinoID, prefs)`, `EnterAviatorDirect(ctx)`, `waitReadyDirect(ctx, deadline)`, `aviatorReadyDirectEvaluate` (same-process iframe `innerReady` check explicitly omitting `onewin`'s outer-page `onGameSurface` fallback), and `gameReadyInFrameTree(ctx)` (`listPageFrames` → `pickPreferredGameFrame(..., aviatorTargetURL)` → `evaluateInIsolatedWorld` with `WorldName: "supervisorAviatorReady"` plus `aviatorConfigErrorScript` check) in `internal/worker/aviator.go` (`FR-005`, `FR-008`, `FR-015`)
- [X] T007 [P] [US1] Harden Spanish comma-decimal multiplier parsing (`String(input.value || "").trim().replace(",", ".")` before `parseFloat`) in `internal/worker/scripts/setting-autocashout.js` without changing dot-decimal behavior (`FR-006`)
- [X] T008 [US1] Replace hardcoded `inst.Casino == "onewin"` gates in `internal/worker/run.go` with catalog-driven `casinoHasAviator(inst.Casino)` (`found.Game == "aviator"`) and call `EnterAviatorForCasino(taskCtx, inst.Casino, prefs)` (keeping `InstallDemoModeDismiss` gated on `prefs.Demo` only) (`FR-002`, `FR-005`, `FR-006`, `FR-007`, `FR-008`, `FR-015`)
- [X] T009 [P] [US1] Extend `internal/worker/aviator_target_test.go` with unit assertions verifying `aviatorTargetURL("https://www.brazino777.mx/game/aviator") == false` while Spribe game URLs remain matched (`FR-005`)
- [X] T010 [P] [US1] Update expected catalog tree output (`brazino\n - aviator\nonewin\n - aviator\n`) in `tests/unit/casinos_format_test.go` and `tests/integration/casinos_test.go` (`FR-001`, `FR-013`, `SC-003`)

**Checkpoint**: User Story 1 complete — `brazino` is registered with `aviator`, `supervisor casinos` lists `brazino` → ` - aviator`, and worker runs direct-launch entry + first-pane auto-cashout for `brazino`

---

## Phase 4: User Story 2 - Run bundled wait-and-bet strategies and inspect live Brazino state, balance, scores, and screenshots (Priority: P1)

**Goal**: Enable live `session info` `balance` and `state`, cumulative post-load `game scores`, Spanish comma-decimal resilience in strategy evaluation and drift re-verification, and updated `--help` documentation for `brazino` Aviator runs

**Independent Test**: Run `go test ./internal/strategy/... ./internal/worker/... ./tests/integration/ -run 'TestBalance|TestStrategy|TestParse|TestSessionInfo|TestGameScores'` (all fast, browser-free) confirming live mock-socket balance for ready `brazino` rows, `balance: null`/`state: null` for pre-ready `brazino` rows, `game scores` refusal while `entering`, Spanish comma-decimal parsing, and updated help output

### Implementation for User Story 2

- [X] T011 [P] [US2] Harden Spanish comma-decimal parsing (`"1,63x"` → `1.63`, `"2,35"` → `2.35`) in `ParseMultipliers` in `internal/strategy/parse.go` and in `VerifyAutoCashout` in `internal/worker/strategy.go` while leaving `game scores` stdout faithful to raw UI text (`FR-009`, `FR-010`)
- [X] T012 [P] [US2] Keep `.header .header__balance span:nth-child(1)/(2)` primary and add safe fallback for direct `aviator-next` header balance markup in `internal/worker/scripts/read-balance.js`, and keep `aviaport.spribegaming.com` Priority 0 / unchanged `balanceFrameURL` while adding a lower-priority `aviator-next` fallback in `ReadBalance` only when no `aviaport` target or frame exists in `internal/worker/balance.go` (`FR-012`)
- [X] T013 [P] [US2] Generalize `sessionBalanceEligible` in `internal/cli/session_info.go` to check `inst.State == registry.StateRunning && inst.Entry == "ready"` plus catalog `found.Game == "aviator"` (removing `inst.Casino != "onewin"`), and update `onewin`-only wording in `--help` Long descriptions in `internal/cli/session_info.go` and `internal/cli/game_scores.go` (`FR-009`, `FR-012`, `FR-014`)
- [X] T014 [P] [US2] Add fast unit tests in `internal/worker/balance_test.go` (rejecting `https://www.brazino777.mx/game/aviator` in `aviaportCDPTargetURL`/`balanceFrameURL` and verifying `aviator-next` fallback helper when `aviaport` is absent) and `internal/worker/strategy_test.go` (Spanish comma-decimal `ParseMultipliers` and `brazino` strategy activity-state isolation) (`FR-010`, `FR-011`, `FR-012`)
- [X] T015 [P] [US2] Update fast CLI integration tests in `tests/integration/session_info_test.go` (`brazino` seeded row prints `game: aviator`), `tests/integration/session_info_balance_test.go` (`brazino` `running`+`ready` queries live mock-socket balance including `0.00 MXN` and consecutive updates; `brazino` `starting`/`entering` skips socket dial and prints `balance: null`), `tests/integration/game_scores_refuse_test.go` (`brazino` `running`+`entering` refuses as `aviator not ready`), `tests/integration/session_info_help_test.go`, and `tests/integration/game_scores_help_test.go` (`FR-009`, `FR-011`, `FR-012`, `FR-014`, `SC-003`)

**Checkpoint**: User Stories 1 and 2 complete and proven in fast default suite (`go test ./...`)

---

## Phase 5: User Story 3 - Enforce Brazino session rules, safety stops, and clean teardown on failure (Priority: P2)

**Goal**: Prove parse-time CLI refusals for invalid `brazino` sessions (missing `data`, invalid `strategy`, unsupported `demo`/`locale`/`currency`, bad casino spellings) and slow stand-in failure/safety-stop teardown (blocked iframe with outer `.aviator-shell` div, auto-cashout rejection, pane drift, bet-window failure)

**Independent Test**: Run `go test ./tests/integration/ -run TestCasinoUsage` (fast, no browser) for parse-time CLI refusals, and `go test -tags slow ./tests/integration/ -run TestBrazinoAviatorFailures` for stand-in timeout/drift/bet-window teardown

### Implementation & Tests for User Story 3

- [X] T016 [P] [US3] Extend fast CLI usage tests in `tests/integration/casino_usage_test.go` confirming `supervisor start` refuses `brazino` sessions missing `data`/`auto_cashout`/`strategy`, naming unknown strategies, or passing `demo` (`true`/`false`), `locale`, or `currency`, exiting non-zero with empty stdout and zero instances or profiles created (`FR-003`, `FR-004`, `SC-005`)
- [X] T017 [US3] Extend the shared loopback `standIn` in `tests/integration/onewin_helpers_test.go` with `directLaunch bool` (omits outer currency/play/demo buttons, includes outer `<div class="aviator-shell">` wrapper to verify no false ready on `blockReady: true`, auto-reveals game iframe on page load unless `blockReady: true`) and update `sessionData("brazino")` plus a shared `directLaunch` helper in `tests/integration/casino_helpers_test.go` (`FR-005`, `FR-018`)
- [X] T018 [US3] Create `tests/integration/brazino_aviator_test.go` (`//go:build slow`) with failure and safety-stop tests covering: (a) direct-launch stand-in with `blockReady: true` + visible outer `.aviator-shell` never reaches `ready`, tears down, and removes profile dir; (b) UI-rejected auto-cashout tears down and removes profile dir; (c) pane drift (`breakPane`) and disabled bet button (`noBet`) trigger hard stop and remove profile dir (`FR-006`, `FR-008`, `FR-010`, `FR-017`, `FR-018`, `SC-004`, `SC-006`)

**Checkpoint**: User Story 3 complete — parse-time guards and runtime failure/safety-stop cleanups verified

---

## Phase 6: User Story 4 - Verify Brazino Aviator on the shared local stand-in with zero live calls and zero secret leakage (Priority: P3)

**Goal**: Align shared multi-casino slow tests with `brazino` direct-launch Aviator and prove full end-to-end Brazino parity (entry, auto-cashout, post-load `game scores`, wait-and-bet strategies + `waiting`/`careful`/`betting` states, live `session info` `balance`, `screenshot`, secret hygiene, and concurrent `onewin` + `brazino` isolation) with zero live casino requests

**Independent Test**: Run `go test -tags slow -timeout 45m ./tests/integration/ -run 'TestBrazino|TestCasino'` confirming 100% pass with zero requests to `www.brazino777.mx` or `1win.com` and zero cookie secrets in logs, registry, argv, or filenames

### Tests for User Story 4

- [X] T019 [P] [US4] Update shared slow multi-casino integration tests in `tests/integration/casino_start_test.go`, `tests/integration/casino_screenshot_test.go`, `tests/integration/casino_stop_test.go`, and `tests/integration/casino_secrets_test.go` so `brazino` runs use `directLaunch: true` on the shared `standIn`, wait for `entry=ready` where applicable, verify zero live `brazino777.mx` requests, confirm cookie secrets are absent from argv/logs/registry/screenshot filenames, and verify profile deletion (`FR-016`, `FR-017`, `FR-018`, `FR-019`, `SC-006`)
- [X] T020 [US4] Add end-to-end stand-in confirmation tests to `tests/integration/brazino_aviator_test.go` (`//go:build slow`) verifying: (a) direct-launch entry + auto-cashout + `status` + `screenshot` (≤15s) + `stop` cleanup; (b) post-load `game scores` excluding pre-load initial history and accumulating rolled-off live rounds; (c) bundled wait-and-bet strategy progression (`waiting` → `careful` → `betting` + NOTICE state log + bet placement); (d) live `session info` `balance` (updated balance + `0.00 MXN`) with nested `aviaportFrame: true` and direct frame; and (e) concurrent `onewin` + `brazino` runs confirming strict per-instance isolation and zero live casino requests (`FR-005`–`FR-019`, `SC-001`, `SC-003`, `SC-004`, `SC-006`)

**Checkpoint**: All four user stories complete and independently verified

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Keep project skill docs aligned, run final fast default verification gate, and verify repo hygiene

- [X] T021 [P] Update Brazino Aviator catalog/direct-launch reference rows in `.agents/skills/casino-support/SKILL.md` and `.agents/skills/aviator-oopif/SKILL.md` so skill docs match the updated `brazino` (`https://www.brazino777.mx/game/aviator`) behavior
- [X] T022 Run full fast default verification suite (`go test ./...`) confirming 100% pass with zero browser launches and zero regressions across `onewin`, `brazino`, and blank-start tests (`FR-018`, `FR-019`, `SC-006`)
- [X] T023 Validate `specs/030-enter-aviator-brazino/quickstart.md` steps (and run targeted `-tags slow` integration confirmation if `bin/chrome-headless-shell` is present) and confirm working tree contains zero committed session files, live screenshots, or runtime secrets (`FR-017`, `SC-006`)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: `T001` — starts immediately.
- **Foundational (Phase 2)**: `T002` → `T003`, then `T004` & `T005` in parallel. **Blocks all user story phases.**
- **User Story 1 (Phase 3 — P1 MVP)**: Depends on Phase 2. `T006`, `T007`, `T009`, `T010` can run in parallel; `T008` depends on `T006`.
- **User Story 2 (Phase 4 — P1)**: Depends on Phase 2 (and integrates smoothly after `T008`). `T011`, `T012`, `T013` can run in parallel; `T014` follows `T011`/`T012`; `T015` follows `T013`.
- **User Story 3 (Phase 5 — P2)**: `T016` depends only on Phase 2 (`T003`); `T017` extends shared `standIn`; `T018` depends on `T008` and `T017`.
- **User Story 4 (Phase 6 — P3)**: `T019` depends on `T008` and `T017`; `T020` depends on `T011`–`T013`, `T017`, and `T018`.
- **Polish (Phase 7)**: `T021` can run anytime after Phase 4; `T022` and `T023` run last after all code and test tasks complete.

### User Story Dependencies

- **US1 (P1)**: Independent after Phase 2 — delivers registered `brazino` `aviator` catalog, direct-launch entry, auto-cashout, and `supervisor casinos`.
- **US2 (P1)**: Independent of US3/US4 after Phase 2 — delivers live `session info` `balance`/`state`, Spanish decimal resilience, and `game scores` parity.
- **US3 (P2)**: Independent fast CLI refusal checks (`T016`) + slow failure/safety-stop verification (`T017`–`T018`) building on US1/US2 worker wiring.
- **US4 (P3)**: Completes shared stand-in confirmation and multi-casino isolation across US1–US3.

### Parallel Opportunities

- **Phase 2**: `T004` (`catalog_test.go`) and `T005` (`session_file_test.go`) in parallel after `T002`/`T003`.
- **Phase 3 (US1)**: `T006` (`aviator.go`), `T007` (`setting-autocashout.js`), `T009` (`aviator_target_test.go`), and `T010` (`casinos_format_test.go` + `casinos_test.go`) in parallel.
- **Phase 4 (US2)**: `T011` (`strategy/parse.go` + `worker/strategy.go`), `T012` (`read-balance.js` + `worker/balance.go`), and `T013` (`cli/session_info.go` + `cli/game_scores.go`) in parallel; then `T014` and `T015` in parallel.
- **Phase 5 & 6**: `T016` (`casino_usage_test.go`) in parallel with `T017` (`onewin_helpers_test.go` + `casino_helpers_test.go`); `T019` (`casino_*_test.go`) in parallel with `T018` (`brazino_aviator_test.go`).

---

## Parallel Example: User Story 2

```bash
# Implement independent US2 packages in parallel:
Task T011: Harden Spanish comma-decimal parsing in internal/strategy/parse.go & internal/worker/strategy.go
Task T012: Add direct aviator-next balance fallback in internal/worker/scripts/read-balance.js & internal/worker/balance.go
Task T013: Generalize sessionBalanceEligible & CLI help in internal/cli/session_info.go & internal/cli/game_scores.go

# Then run US2 fast unit & CLI integration test updates in parallel:
Task T014: Update internal/worker/balance_test.go & internal/worker/strategy_test.go
Task T015: Update tests/integration/session_info*_test.go & tests/integration/game_scores*_test.go
```

---

## Implementation Strategy

### MVP First (Phase 1–3: Foundation + User Story 1)

1. Complete Phase 1 (`T001`) and Phase 2 (`T002`–`T005`).
2. Complete Phase 3 (`T006`–`T010`) so `brazino` registers `aviator`, opens `https://www.brazino777.mx/game/aviator`, performs direct-launch entry + auto-cashout, and appears under `supervisor casinos`.
3. **Validate MVP**: Run `go test ./...` for catalog, session, worker, and `casinos` coverage.

### Full Parity Delivery (Phases 4–7)

1. Complete Phase 4 (`T011`–`T015`) for full `onewin` parity on `session info` (`balance`, `state`), `game scores`, Spanish numeric resilience, and CLI help.
2. Complete Phase 5 (`T016`–`T018`) for strict `brazino` parse-time CLI refusals and slow failure/safety-stop teardown tests.
3. Complete Phase 6 (`T019`–`T020`) for shared multi-casino stand-in alignment and end-to-end `brazino` confirmation + concurrent `onewin` isolation.
4. Complete Phase 7 (`T021`–`T023`) for skill docs, final fast test gate (`go test ./...`), and quickstart / hygiene verification.

---

## Notes

- All fast tests (`go test ./...`) MUST launch zero browsers and make zero live casino requests (Constitution v1.4.0).
- All Chromium stand-in tests MUST carry `//go:build slow` and reuse the single shared `standIn` server in `tests/integration/onewin_helpers_test.go`.
- Every production code change should cite the corresponding `030-enter-aviator-brazino` FR or task ID.

---

## Phase 8: Convergence

- [X] T024 Gate `readAviatorNextBalance` in `internal/worker/balance.go` so it runs only when no `aviaport.spribegaming.com` target or frame exists in the page (`!sawAviaport`), and add a unit test in `internal/worker/balance_test.go` verifying `aviator-next` fallback is skipped when an `aviaport` target/frame is present per plan: Section 4 / research: Decision 3 (contradicts)
- [X] T025 Add a `rejected_autocashout_tears_down` subtest in `tests/integration/brazino_aviator_test.go` (extending `tests/integration/onewin_helpers_test.go` if needed so the stand-in rejects invalid multiplier input) confirming UI-rejected `auto_cashout` removes the instance and deletes its profile directory, and assert `waitStandInEvent(t, page, "autocashout-pane", "automatic=1;switch=on;multiplier=2.35")` in `TestBrazinoAviatorFullParityStandIn` per FR-006 / FR-008 / US3/AC3 (missing)
- [X] T026 Extend `TestBrazinoAviatorFullParityStandIn` in `tests/integration/brazino_aviator_test.go` (and direct `frame=live` balance rendering in `tests/integration/onewin_helpers_test.go` when `!aviaportFrame`) to verify `state: betting` in `supervisor session info`, `strategy state` NOTICE transition lines in `supervisor logs`, and live balance retrieval on a direct-launch stand-in frame without `aviaportFrame` per FR-011 / FR-012 / US2/AC3 / US2/AC4 (partial)
- [X] T027 Update `tests/integration/casino_usage_test.go` to check stdout and stderr separately on bad `brazino` sessions confirming empty stdout (`stdout == ""`) on parse failures, and extend `tests/unit/session_file_test.go` to cover `brazino` `locale: null` and `currency: null` and assert the `"is not supported for brazino"` error wording per FR-004 / contracts/brazino-session-file.md (partial)
- [X] T028 Add negative regression assertions in `tests/integration/session_info_help_test.go` and `tests/integration/game_scores_help_test.go` confirming `--help` output does not claim `onewin`-only balance or readiness scope per FR-014 (partial)
