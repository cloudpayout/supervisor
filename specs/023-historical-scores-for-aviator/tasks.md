---
description: "Task list for Historical Aviator Scores (023)"
---

# Tasks: Historical Aviator Scores (game scores)

**Input**: Design documents from `specs/023-historical-scores-for-aviator/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/cli.md](./contracts/cli.md), [contracts/scores-socket.md](./contracts/scores-socket.md), [contracts/aviator-scores-binding.md](./contracts/aviator-scores-binding.md), [quickstart.md](./quickstart.md)

**Tests**: Included. Spec **FR-011** and the constitution require automated CLI coverage; default tests use the loopback Aviator stand-in only (`SUPERVISOR_PAGE_URL`), including at least one **`--headless`** success path. Write a story's tests so they fail before that story's implementation tasks.

**Organization**: By user story (US1 read snapshot, US2 refuse paths, US3 help/discovery).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no unfinished dependencies)
- **[Story]**: US1–US3

## Path Conventions

Single Go module at repository root: `internal/cli/`, `internal/worker/`, `tests/unit/`, `tests/integration/`, `cmd/supervisor/`. Feature directory `specs/023-historical-scores-for-aviator`. Branch `feature/historical-scores`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Lock contracts before code changes

- [x] T001 Review `specs/023-historical-scores-for-aviator/contracts/cli.md`, `specs/023-historical-scores-for-aviator/contracts/scores-socket.md`, `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md`, and `specs/023-historical-scores-for-aviator/research.md`: binding name **`supervisorAviatorScores`** registered **before** first `Navigate`; JSON `{"v":1,"kind":"snapshot","scores":[]}` max **64 KiB**; socket line **`SCORES\n`** → **`OK <nbytes>\n`** + JSON `{"scores":["…"]}`; DOM **`.payouts-block`** → **`.payout`** DOM order; CLI eligibility **`running`** ∧ **`entry=ready`** ∧ **`casino.Lookup` game `aviator`**; refusal stderr patterns in cli.md; `instances.json` schema version stays **1**

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Worker binding, observer cache, socket `SCORES`, and stand-in DOM — shared by every user story

**⚠️ CRITICAL**: No user story work begins until this phase is complete

- [x] T002 Create `internal/worker/scores.go` with `ScoresBinding` (mutex-protected `latest []string`, `installed bool`): parse binding payloads requiring **`v==1`**, **`kind=="snapshot"`**, **`scores` string array**; reject payloads over **64 KiB** or malformed JSON without updating cache (contracts/aviator-scores-binding.md)
- [x] T003 In `internal/worker/run.go`, before `Navigate` in the worker start path, call `RegisterScoresBinding(ctx, binding *ScoresBinding)` using `runtime.Enable`, `runtime.AddBinding` name **`supervisorAviatorScores`**, and `chromedp.ListenTarget` for `bindingCalled` events (research R4; must run before substantive navigation)
- [x] T004 Implement `InstallAviatorScoresObserver(ctx context.Context, binding *ScoresBinding) error` in `internal/worker/scores.go`: target the same Spribe game frame as **007** ready probe; inject idempotent script (`window.__supervisorScoresObs`) with **MutationObserver** on **`div.payouts-block`**, collect **`div.payout`** `textContent.trim()` in DOM order, invoke binding with **JSON string** `{"v":1,"kind":"snapshot","scores":[...]}` (contracts/aviator-scores-binding.md)
- [x] T005 Hook `InstallAviatorScoresObserver` from `internal/worker/aviator.go` immediately after registry `entry` becomes **`ready`** (and from any shared ready path used by stand-in entry); do not call before **Aviator ready**
- [x] T006 Extend `serveSocketConn` in `internal/worker/capture.go` to recognize exact line **`SCORES`** (after `CAPTURE` / watch admin lines per dispatch order in research R5); implement `serveScoresConn` under existing capture mutex returning **`OK %d\n`** + UTF-8 JSON body or **`ERR …\n`**; add `ReadScoresResponse` in `internal/worker/scores.go` for CLI parsing (contracts/scores-socket.md, **10s** handler budget class)
- [x] T007 Pass `ScoresBinding` and scores handler into `CaptureHandlers` / `ServeCapture` wiring in `internal/worker/run.go` alongside existing `Capture` and `Watch`
- [x] T008 Extend `tests/integration/onewin_helpers_test.go` `frame=live` (and minimal legacy `frame=1` if used by tests) HTML to include **`div.payouts-block`** with zero or more **`div.payout`** children; support query seeds for non-empty history (e.g. multipliers **`1.63x`**, **`1.37x`**, **`3.15x`**) and empty strip variant (data-model.md stand-in seeds)
- [x] T009 [P] Add Chrome-free tests in `tests/unit/game_scores_test.go`: validate JSON snapshot parsing (`v`, `kind`, `scores`); fake in-process listener: `SCORES\n` → `OK` + body; malformed JSON and oversize refusal paths on parser helpers

**Checkpoint**: `go test ./tests/unit/ -run GameScores` passes. Worker builds; stand-in shows `.payouts-block` when loaded. No `game` CLI yet.

---

## Phase 3: User Story 1 — Read Aviator round history (Priority: P1) 🎯 MVP

**Goal**: `supervisor game scores <instance-id>` prints visible multipliers one per line, oldest→newest; empty strip → success with empty stdout; instance stays running (FR-003–FR-006, FR-008, FR-011 partial).

**Independent Test**: Stand-in with seeded history, headless start, `entry ready`, `game scores <id>` → lines match stand-in order; empty history → zero stdout bytes.

### Tests for User Story 1

- [x] T010 [P] [US1] Add `tests/integration/game_scores_test.go` with `requireChrome`: **`TestGameScoresHeadlessSeeded`** — `start --headless`, wait **`ready`**, `game scores <id>` exit **0**, stdout lines equal stand-in `.payout` text in order, stderr empty, **`status`** still `running` (SC-001, FR-011 headless)
- [x] T011 [P] [US1] Add `tests/integration/game_scores_empty_test.go`: **`TestGameScoresEmptyHistory`** — stand-in empty `.payouts-block`, exit **0**, **zero** stdout bytes (SC-002, FR-006)

### Implementation for User Story 1

- [x] T012 [US1] Create `internal/cli/game.go` with `newGameCmd()`: parent `Use: "game"`, `Short`/`Long` per spec US3 baseline; `cmd.AddCommand(newGameScoresCmd())`; unknown subcommand usage error
- [x] T013 [US1] Create `internal/cli/game_scores.go` with `newGameScoresCmd()`: `Use: "scores <instance-id>"`, `Args: cobra.ExactArgs(1)`, **15s** budget; `store.View` — require **`StateRunning`**, **`casino.Lookup(inst.Casino).Game == "aviator"`**, **`inst.Entry == "ready"`** (onewin Aviator); dial `registry.Resolve().CaptureSocket(id)`, write **`SCORES\n`**, `worker.ReadScoresResponse`, print each score with **`strings.TrimSpace` only** on stdout; errors to stderr `game scores failed: <id>: …` exit **1**; success stderr empty (contracts/cli.md)
- [x] T014 [US1] Register `newGameCmd()` in `internal/cli/root.go` and add `game` to root help output list

**Checkpoint**: `go test ./tests/integration/ -run 'TestGameScores(Headless|Empty)' -v` passes when Chrome is installed.

---

## Phase 4: User Story 2 — Refuse reads that cannot succeed (Priority: P1)

**Goal**: Distinct failures for usage, not found, not running, not aviator, not ready (`entering`), worker errors; **no** score lines on stdout (FR-007, SC-003).

**Independent Test**: Matrix in spec US2 acceptance scenarios; each case stdout empty.

### Tests for User Story 2

- [x] T015 [P] [US2] Add `tests/integration/game_scores_refuse_test.go` with `requireChrome` where needed: **`TestGameScoresUsage`** no args exit **2**; **`TestGameScoresNotFound`** exit **1** `instance not found`; **`TestGameScoresNotRunning`** after `stop` exit **1** `instance not running`; **`TestGameScoresNotAviator`** blank or non-aviator start exit **1** `not aviator`; **`TestGameScoresEntering`** poll or slow stand-in so `entry` still **`entering`** → exit **1** `aviator not ready`, stdout empty (spec US2, FR-007, FR-011)

### Implementation for User Story 2

- [x] T016 [US2] Harden `runGameScores` in `internal/cli/game_scores.go`: blank ID usage **`instance ID required`** exit **2**; map worker **`ERR aviator not ready`** to **`aviator not ready`**; ensure **`entering`** refused on CLI without treating as not running; socket timeout/ERR → **`game scores failed`** exit **1** with empty stdout (contracts/cli.md, data-model eligibility)
- [x] T017 [US2] In `internal/worker/scores.go` `serveScoresConn`, return **`ERR aviator not ready`** when binding not installed or snapshot unavailable after ready contract (no partial stdout at CLI layer)

**Checkpoint**: `go test ./tests/integration/ -run TestGameScores -v` passes refuse + success tests.

---

## Phase 5: User Story 3 — Discover command and narrow scope (Priority: P2)

**Goal**: Help documents `game` / `game scores`, Aviator-only v1, readiness and mode clarifications; `worker` remains hidden (FR-010, SC-005).

**Independent Test**: `supervisor help`, `game --help`, `game scores --help` contain required phrases.

### Tests for User Story 3

- [x] T018 [P] [US3] Add `tests/integration/game_scores_help_test.go`: root help lists **`game`**; `game --help` lists **`scores`** and Aviator-only scope; `game scores --help` mentions required instance ID, one-shot stdout, **`entry ready`**, headed/headless parity, stand-in/live same rules (spec US3, FR-010)

### Implementation for User Story 3

- [x] T019 [US3] Set `Short`/`Long` on `internal/cli/game.go` and `internal/cli/game_scores.go` per `specs/023-historical-scores-for-aviator/contracts/cli.md` (include `entry ready`, not `entering`, Aviator-only, no stdin)
- [x] T020 [US3] Ensure `internal/cli/root.go` help text for `game` does not expose `worker` subcommands

**Checkpoint**: `go test ./tests/integration/ -run GameScoresHelp -v` passes.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Concurrency, repeat read, full suite, quickstart

- [x] T021 [P] Add `tests/integration/game_scores_concurrent_test.go`: with active `watch` or `screenshot` on same id, `game scores` still succeeds (spec US1 scenario 4)
- [x] T022 [P] Extend `tests/integration/game_scores_test.go` with **`TestGameScoresSecondInvocation`**: second `game scores` after stand-in appends a payout reflects updated DOM order without restart (spec US1 scenario 3)
- [x] T023 Run `go test ./...` and walk `specs/023-historical-scores-for-aviator/quickstart.md` Scenarios 1–5; fix gaps in contracts or tests under `tests/integration/game_scores_*` and `internal/cli/game_scores.go`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1** → **Phase 2** (blocking) → **Phase 3 (US1)** → **Phase 4 (US2)** → **Phase 5 (US3)** → **Phase 6**
- US2/US3 depend on US1 CLI existing but tests are independent per story

### User Story Dependencies

| Story | Depends on | Independent test |
|-------|------------|------------------|
| **US1** | Phase 2 complete | Seeded + empty `game scores` |
| **US2** | T013 CLI skeleton | Refuse matrix, empty stdout |
| **US3** | T012–T014 commands exist | Help strings only |

### Parallel Opportunities

- **Phase 2**: T009 ∥ after T006 (unit vs integration stand-in T008)
- **US1**: T010 ∥ T011 (integration files)
- **US2**: T015 after T013
- **US3**: T018 ∥ after T019
- **Polish**: T021 ∥ T022

### Parallel Example: User Story 1

```bash
# Integration tests in parallel (different files):
tests/integration/game_scores_test.go
tests/integration/game_scores_empty_test.go
```

---

## Implementation Strategy

### MVP First (User Story 1)

1. Phase 1 + Phase 2 (worker + stand-in)
2. Phase 3 (US1 CLI + success tests)
3. **Stop and validate** `go test ./tests/integration/ -run 'TestGameScores(Headless|Empty)'`

### Incremental Delivery

1. Foundation → readable scores on stand-in (no CLI): manual `SCORES` dial optional
2. US1 → operator `game scores`
3. US2 → script-safe refusals
4. US3 → help/discovery
5. Polish → concurrency + quickstart

---

## Notes

- Do not add registry fields or new socket file paths.
- Serialize `SCORES` with `CAPTURE` via capture mutex (research R8).
- Live casino verification is manual per quickstart Scenario 5; not a default-test gate.

## Phase 7: Convergence

- [x] T024 Add `TestGameScoresDuringScreenshot` in `tests/integration/game_scores_concurrent_test.go` (mirror `tests/integration/watch_screenshot_test.go`) so `game scores` succeeds while `screenshot` runs on the same Aviator-ready instance per **US1/AC4** and spec edge concurrent with capture (`partial`)
- [x] T025 Add Chrome-free `TestServeScoresSocket` in `tests/unit/game_scores_test.go` using an in-process `unix` listener wired through `worker.ServeCapture` with a stub `Scores` handler: assert `SCORES\n` → `OK <n>\n` + JSON and `ERR` paths per `specs/023-historical-scores-for-aviator/contracts/scores-socket.md` (`partial`, **T009**)
- [x] T026 Add `TestGameScoresDemoSession` in `tests/integration/game_scores_test.go` using stand-in demo flow (`demo: true` in session file, `Modo demo` path) and assert successful `game scores` output matches seeded history per **US1/AC6** and **FR-007b** (`partial`)
- [x] T027 Extend `tests/integration/game_scores_refuse_test.go` with usage cases for `game scores` blank ID, extra args, bare `supervisor game`, and `supervisor game bet` (exit **2**, empty stdout) per **US2/AC1** and spec Edge Cases (`partial`)
- [x] T028 In `internal/worker/scores.go` `ScoresBinding.Apply`, decode CDP `Runtime.bindingCalled` `payload` as the JSON argument array when the direct snapshot object parse fails (first string element), and add unit coverage for both payload shapes per `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md` (`partial`)

## Phase 8: Shared Spribe probe

- [x] T029 Move `Page.getFrameTree` listing, CDP target sort, and isolated-world `Runtime.evaluate` into `internal/worker/spribe_probe.go` (`listPageFrames`, `sortTargetsByAviatorPriority`, `evaluateInIsolatedWorld`, world `supervisorScores`). `ScoresBinding.Refresh` / `readScoresFrameTree` call those helpers and still try every `aviatorTargetURL` frame in tree order. `pickPreferredGameFrame` stays the 024 one-frame picker. Operator `game scores` behavior unchanged (`contracts/aviator-scores-binding.md`).
- [x] T030 Narrow live CDP game targeting to **one** aviator-next page target per probe: `aviatorNextCDPTargetURL` regex in `spribe_probe.go` (`aviator-next.spribegaming.com` and `aviator-next.spribegamingNNN.click`), `pickFirstAviatorNextCDPTarget`; scores/autocashout/007 supplemental probes share the matcher. `Refresh` and frame-tree reads use `pickPreferredGameFrame` with the same URL predicate. Update [contracts/aviator-scores-binding.md](./contracts/aviator-scores-binding.md), **007** / **024** contracts and plans.