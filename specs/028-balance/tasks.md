---

description: "Task list for Session Info Account Balance (028-balance)"
---

# Tasks: Session Info Account Balance

**Input**: Design documents from `/specs/028-balance/`

**Prerequisites**: `plan.md` (required), `spec.md` (required), `research.md`, `contracts/cli.md`, `contracts/balance-socket.md`, `quickstart.md`

**Tests**: Automated tests are explicitly required by `spec.md` (`FR-014`) and Constitution v1.4.0 (fast default `go test ./...` with zero browser launches + slow browser stand-in tests under `-tags slow`).

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (`US1`, `US2`, `US3`)
- Include exact file paths in descriptions

## Path Conventions

- Single Go module at repository root (`github.com/cloudpayout/supervisor`): `internal/cli/`, `internal/worker/`, `internal/worker/scripts/`, `tests/unit/`, `tests/integration/`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Create the embedded read-only DOM script used by the worker balance probe

- [X] T001 Create embedded read-only balance extractor script in `internal/worker/scripts/read-balance.js` using `.header` → `.header__balance span:nth-child(1)` (amount) and `.header__balance span:nth-child(2)` (currency), collapsing whitespace onto one line, preserving zero balances (e.g., `0.00 USD`), and returning `""` when absent or empty

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core worker balance probing (`aviaport.spribegaming.com`), capture socket `BALANCE` transport, and readiness gating required before any CLI user story can be completed

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T002 Implement `aviaport.spribegaming.com` CDP/frame-tree probe (`aviaportCDPTargetURL`, `pickFirstAviaportCDPTarget` for `page`/`iframe` targets with `WithDetachOnCancel`, `balanceFrameURL` + `balanceFramePriority` restricting stand-in `frame=aviaport`/`frame=live`/`frame=1` and root fallback to loopback hosts, `pickPreferredBalanceFrame`, isolated world `supervisorBalance` with `AwaitPromise: false`), `NormalizeBalance`, `BindBalanceDebug`, `ReadBalance`, and `ReadBalanceResponse` (max 4096-byte JSON `{"balance":"..."}`) in `internal/worker/balance.go`
- [X] T003 [P] Add `Balance func(context.Context) ([]byte, error)` to `CaptureHandlers`, define `BalanceSocketBudget` (`10s`), and dispatch `BALANCE\n` in `ServeCapture` / `serveSocketConn` without holding the `CAPTURE` mutex in `internal/worker/capture.go`
- [X] T004 Wire `balanceReady` (`atomic.Bool`, set to `true` only when `onewin` reaches `entry=ready`), optional `SUPERVISOR_BALANCE_DEBUG=1` logging hook, and the `Balance` handler (`8s` child timeout off `taskCtx`, returning `ERR aviator not ready` before ready or for non-`onewin` runs) into `internal/worker/run.go`
- [X] T005 [P] Add fast unit tests covering `aviaportCDPTargetURL`, `balanceFrameURL` (rejecting `aviator-next` and `1win.*`), `pickPreferredBalanceFrame`, `NormalizeBalance` (zero balance, embedded newlines/whitespace, empty, literal `"null"`), `ReadBalanceResponse`, and `ServeCapture` `BALANCE` handling (OK, ERR, malformed payload, non-blocking) in `internal/worker/balance_test.go`

**Checkpoint**: Foundation ready — worker `BALANCE` socket and `aviaport.spribegaming.com` probe are complete and unit-tested; user story implementation can now begin.

---

## Phase 3: User Story 1 - View current account balance in session info (Priority: P1) 🎯 MVP

**Goal**: Running `supervisor session info <instance-id>` on a running, Aviator-ready `onewin` instance outputs five plain-text lines (`casino`, `game`, `strategy`, `date`, `balance`) showing the live account balance and currency (including zero balances and real-time updates across consecutive calls).

**Independent Test**: Run `supervisor session info <instance-id>` against a seeded running `onewin` Aviator-ready row backed by an in-process mock capture socket (`go test ./...`) and against the Chrome loopback stand-in with a nested `frame=aviaport` header (`go test -tags slow ./tests/integration/`); verify 5-line plain-text output, updated balance on subsequent invocations, and zero balance (`0.00 USD`) preserved as non-null.

### Implementation for User Story 1

- [X] T006 [US1] Amend `FormatSessionInfo(inst registry.Instance, balance string) string` and `runSessionInfo` in `internal/cli/session_info.go` to print five plain-text lines (`casino`, `game`, `strategy`, `date`, `balance`), query `BALANCE\n` over the capture socket (12s CLI budget, 1s `socketNotReady` retry cap) when `state == running`, `casino == onewin`, catalog `game == aviator`, and `entry == ready`, and preserve normalized zero balances (e.g., `0.00 USD`)

### Tests for User Story 1

- [X] T007 [P] [US1] Update unit tests for the 5-line `FormatSessionInfo` contract (blank start, `onewin` with live balance, zero balance `0.00 USD`, whitespace normalization) in `tests/unit/session_info_format_test.go`
- [X] T008 [P] [US1] Add fast CLI integration tests (no browser, real `supervisor` binary + in-process `worker.ServeCapture` mock socket) verifying live balance display (`150.25 USD`), updated balance on consecutive invocations, and zero balance (`0.00 USD`) in `tests/integration/session_info_balance_test.go`
- [X] T009 [P] [US1] Extend the loopback stand-in in `tests/integration/onewin_helpers_test.go` with configurable `balance` / `currency`, `/supervisor-balance` polling + `/supervisor-balance-set` mutation endpoint, and an optional nested `frame=aviaport` wrapper iframe rendering `.header` → `.header__balance span:nth-child(1)` and `span:nth-child(2)`
- [X] T010 [US1] Add slow browser stand-in integration tests (`slowTestsEnabled()`) proving live balance retrieval from nested `frame=aviaport`, updated balance after `/supervisor-balance-set`, zero balance (`0.00 USD`), and demo/headless parity in `tests/integration/session_info_balance_slow_test.go`

**Checkpoint**: User Story 1 is fully functional and independently verifiable in both fast and slow suites (MVP complete).

---

## Phase 4: User Story 2 - Fall back to `balance: null` when live balance is unavailable (Priority: P1)

**Goal**: Any tracked instance that cannot provide a live `onewin` Aviator balance (blank start, `brazino`, `starting`, `running`+`entering`, `stopping`, `stopped`, missing socket, worker `ERR`, empty DOM reading, or read timeout) succeeds with exit `0`, empty stderr, and `balance: null` on line 5.

**Independent Test**: Run `supervisor session info <instance-id>` against blank, `brazino`, `starting`, `running`+`entering`, `stopped`, and failing/timing-out mock socket instances; verify exit `0`, empty stderr, five lines ending with `balance: null`, and zero socket dials for ineligible states.

### Implementation for User Story 2

- [X] T011 [US2] Harden eligibility gating and error fallback in `internal/cli/session_info.go` so ineligible rows never dial the capture socket and any dial error, timeout, `ERR` response, malformed JSON, or empty/whitespace-only balance cleanly falls back to `balance: null` with exit `0` and empty stderr

### Tests for User Story 2

- [X] T012 [P] [US2] Add fast CLI integration test cases in `tests/integration/session_info_balance_test.go` verifying zero socket dials and `balance: null` for blank start, `brazino`, `starting`, `running`+`entering`, and `stopped` rows, plus `balance: null` fallback on worker `ERR`, empty balance, closed/missing socket, and read timeout
- [X] T013 [P] [US2] Update existing 4-line assertions (`TestSessionInfoSeededRows` and `assertSessionLines`) to the amended 5-line contract (`balance: null` for blank/`brazino`/seeded-starting rows) in `tests/integration/session_info_test.go`
- [X] T014 [US2] Add slow browser stand-in test cases verifying `balance: null` when the balance header is absent/empty and while `entry=entering` in `tests/integration/session_info_balance_slow_test.go`

**Checkpoint**: User Stories 1 and 2 both work independently with complete fast and slow coverage.

---

## Phase 5: User Story 3 - Preserve session info contract, non-interference, and CLI help (Priority: P2)

**Goal**: `supervisor session info --help` documents the 5-line output and fallback rules; invalid invocations keep empty stdout and stderr errors; secrets are never surfaced; repeated `session info` calls never interfere with active strategies or concurrent `game scores` / `screenshot` / `watch`.

**Independent Test**: Run `supervisor session info --help`, verify usage/not-found failures and secret redaction, and invoke `session info` concurrently with `game scores` and an active strategy on the stand-in without disrupting bets or stopping the instance.

### Implementation for User Story 3

- [X] T015 [US3] Update `newSessionInfoCmd` `Short` and `Long` help text in `internal/cli/session_info.go` to document all five output lines (`casino`, `game`, `strategy`, `date`, `balance`), the running Aviator-ready `onewin` scope, `null` fallback, and a five-line plain-text example (not JSON)

### Tests for User Story 3

- [X] T016 [P] [US3] Update CLI help assertions to verify `balance`, `null` fallback, and five-line non-JSON example in `tests/integration/session_info_help_test.go`
- [X] T017 [P] [US3] Add fast secret-redaction and refusal regression checks (confirming cookies/session paths never appear on stdout or stderr, and stdout stays empty on usage/not-found errors) in `tests/integration/session_info_balance_test.go`
- [X] T018 [US3] Add slow browser stand-in test verifying repeated `supervisor session info` invocations run concurrently with `game scores` and an active strategy without placing/cancelling bets or stopping the instance in `tests/integration/session_info_balance_slow_test.go`

**Checkpoint**: All three user stories are complete, documented, and independently verified.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Project skill documentation sync and end-to-end validation runs

- [X] T019 [P] Update Aviator OOPIF skill documentation in `.agents/skills/aviator-oopif/SKILL.md` and `.agents/skills/aviator-oopif/reference.md` to document `aviaport.spribegaming.com` as the live balance context (`.header .header__balance`), `supervisorBalance` isolated world, `BALANCE` socket command, and `SUPERVISOR_BALANCE_DEBUG=1`
- [X] T020 Run default fast verification suite (`go test ./...`) per `specs/028-balance/quickstart.md` and Constitution v1.4.0, confirming all unit and fast integration tests pass with zero browser launches
- [ ] T021 Run targeted browser stand-in verification (`go test -tags slow -v -run 'TestSessionInfo' ./tests/integration/`) per `specs/028-balance/quickstart.md` when `bin/chrome-headless-shell` is available

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: `T001` — no dependencies; must complete before `T002` embeds `scripts/read-balance.js`.
- **Foundational (Phase 2)**: Depends on `T001` — blocks all user stories.
  - `T002` (`balance.go`) and `T003` (`capture.go`) can run in parallel.
  - `T004` (`run.go`) and `T005` (`balance_test.go`) depend on `T002` + `T003` and can run in parallel with each other.
- **User Story 1 (Phase 3 — P1 MVP)**: Depends on Phase 2 completion. `T009` (stand-in helper) can start in parallel with `T006`; `T007` and `T008` run in parallel after `T006`; `T010` depends on `T006` and `T009`.
- **User Story 2 (Phase 4 — P1)**: Depends on `T006` (`internal/cli/session_info.go`). `T012` and `T013` run in parallel after `T011`; `T014` depends on `T009` and `T011`.
- **User Story 3 (Phase 5 — P2)**: Depends on `T011` (`internal/cli/session_info.go`). `T016` and `T017` run in parallel after `T015`; `T018` depends on `T010` and `T015`.
- **Polish (Phase 6)**: `T019` can run in parallel after Phase 2; `T020` and `T021` run after all desired user stories are complete.

### Parallel Opportunities

```bash
# Phase 2 parallel pair 1 (after T001):
T002: internal/worker/balance.go
T003: internal/worker/capture.go

# Phase 2 parallel pair 2 (after T002, T003):
T004: internal/worker/run.go
T005: internal/worker/balance_test.go

# Phase 3 (US1) parallel test batch (after T006):
T007: tests/unit/session_info_format_test.go
T008: tests/integration/session_info_balance_test.go
T009: tests/integration/onewin_helpers_test.go

# Phase 4 (US2) parallel test batch (after T011):
T012: tests/integration/session_info_balance_test.go
T013: tests/integration/session_info_test.go

# Phase 5 (US3) parallel test batch (after T015):
T016: tests/integration/session_info_help_test.go
T017: tests/integration/session_info_balance_test.go
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 (`T001`) and Phase 2 (`T002`–`T005`).
2. Complete Phase 3 (`T006`–`T010`) — delivers live `balance: <amount> <currency>` in `supervisor session info <instance-id>`.
3. Validate fast suite (`go test ./...`) and stand-in (`-tags slow`).

### Incremental Delivery

1. Setup + Foundational (`T001`–`T005`) → Worker `BALANCE` socket + `aviaport.spribegaming.com` probe ready.
2. User Story 1 (`T006`–`T010`) → Live balance, updates, zero balance (MVP).
3. User Story 2 (`T011`–`T014`) → Complete `balance: null` fallback & zero-dial gating.
4. User Story 3 (`T015`–`T018`) → CLI help, secret safety, concurrent non-interference.
5. Polish (`T019`–`T021`) → Skill docs synced, full fast & slow verification green.


---

## Phase 7: Convergence

- [X] T022 Update the `frame=aviaport` stand-in markup in `tests/integration/onewin_helpers_test.go` to include a live-matching Aviator ready marker (`.header__game-logo` inside `.header` and `title="gameIFrame"` on the inner `aviator-next` iframe) so `EnterAviator` reaches `entry=ready` during slow browser stand-in runs per `T009`, `T010`, `US1/AC1` (partial)
- [X] T023 Add fast CLI integration test cases in `tests/integration/session_info_balance_test.go` covering `StateStopped` (with live PIDs, asserting zero socket dials), malformed JSON socket responses, and a stalled/timed-out balance handler falling back to `balance: null` within bounded time per `T012`, `US2/AC4`, `US2/AC5`, `FR-006`, `FR-010` (partial)
- [X] T024 Add slow browser stand-in test cases in `tests/integration/session_info_balance_slow_test.go` verifying demo-play (`"demo":true`) balance parity and `balance: null` while `entry=entering` (`blockReady=true`) per `T010`, `T014`, `US1/AC4`, `US2/AC3`, `FR-008` (partial)
- [X] T025 Add cookie/secret non-leakage assertions in `tests/integration/session_info_balance_slow_test.go` and refusal/secret regression checks in `tests/integration/session_info_balance_test.go` per `T017`, `US3/AC1`, `FR-012` (partial)
- [X] T026 Expand `TestServeCaptureBalance` in `internal/worker/balance_test.go` to cover `nil` balance handler, handler error (`ERR`), and oversized payload (`> maxBalancePayload`) responses per `T005`, `contracts/balance-socket.md` (partial)
