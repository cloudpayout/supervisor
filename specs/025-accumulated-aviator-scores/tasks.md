---
description: "Task list for Accumulated Aviator Scores (025)"
---

# Tasks: Accumulated Aviator Scores (game scores session history)

**Input**: Design documents from `specs/025-accumulated-aviator-scores/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/cli.md](./contracts/cli.md), [contracts/scores-socket.md](./contracts/scores-socket.md), [contracts/aviator-scores-session.md](./contracts/aviator-scores-session.md), [quickstart.md](./quickstart.md)

**Tests**: Included per spec **FR-011** and **FR-012** validation. Default suite stays on loopback stand-in (`SUPERVISOR_PAGE_URL`). Write each story's failing tests before that story's implementation tasks.

**Organization**: US1 session accumulation (P1 MVP), US2 refusal unchanged (P2), US3 help (P3).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Parallel when different files and no unfinished dependencies
- **[Story]**: US1–US3

## Path Conventions

Single Go module: `internal/worker/`, `internal/cli/`, `tests/unit/`, `tests/integration/`. Feature dir `specs/025-accumulated-aviator-scores`. Branch `feature/no-limits-historical-scores`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Lock **025** contracts and deltas vs **023**

- [x] T001 Review `specs/025-accumulated-aviator-scores/contracts/aviator-scores-session.md`, `specs/025-accumulated-aviator-scores/contracts/scores-socket.md`, `specs/025-accumulated-aviator-scores/contracts/cli.md`, and `specs/025-accumulated-aviator-scores/research.md`: suffix–prefix merge into **`session []string`**; **`SnapshotJSON`** / **`SCORES`** return full session (not visible strip only); **no max JSON / payload size** on session output (**FR-012** supersedes **023** 64 KiB); socket line **`SCORES\n`** unchanged; eligibility unchanged from **023**

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Session log, merge on all ingest paths, lift size cap on output — blocks all user stories

**⚠️ CRITICAL**: No user story work until this phase is complete

- [x] T002 Add `session []string` and `lastVisible []string` to `ScoresBinding` in `internal/worker/scores.go` per `specs/025-accumulated-aviator-scores/data-model.md`; document fields on the struct
- [x] T003 Implement `mergeVisibleIntoSession(visible []string)` in `internal/worker/scores.go` per `specs/025-accumulated-aviator-scores/contracts/aviator-scores-session.md` (visible-strip delta: insert + rolling tail + dedup; empty `V` does not clear session; tail fallback when alignment fails)
- [x] T004 [P] Add `internal/worker/scores_merge_test.go`: table tests for rolling strip (`A=[1x,2x,3x]`, `V=[2x,3x,4x]` → four entries), duplicate snapshot no growth, first snapshot, empty visible preserves session
- [x] T005 Route binding ingest through merge: change `storeSnapshot` / `Apply` in `internal/worker/scores.go` to call `mergeVisibleIntoSession(msg.Scores)` instead of replacing `latest` only; set `hasSnapshot` when session updated
- [x] T006 Route DOM ingest through merge: change `readScores` and `readScoresFrameTree` in `internal/worker/scores.go` to merge parsed visible arrays into `session` (not replace-only)
- [x] T007 Change `SnapshotJSON` in `internal/worker/scores.go` to marshal **`session`** (oldest→newest); remove **`payload too large`** rejection for session body (**FR-012**)
- [x] T008 Remove **64 KiB** enforcement on session output path: drop or bypass `maxScoresJSON` checks in `SnapshotJSON`, `serveScoresConn` in `internal/worker/capture.go`, and `ReadScoresResponse` in `internal/worker/scores.go` for valid `SCORES` responses; keep optional sanity limit on single malformed **page** binding events only if needed to ignore garbage (must not cap returned session)
- [x] T009 [P] Update `tests/unit/game_scores_test.go`: add test that `SnapshotJSON` succeeds with session length forcing JSON **> 64 KiB**; add `ReadScoresResponse` case with large `OK <n>` body; adjust `TestScoresBindingApply` oversize single-event behavior to match merge semantics (oversize visible event ignored without corrupting accumulated session)

**Checkpoint**: `go test ./internal/worker/ -run 'Merge|Scores|Snapshot'` passes. Session merge unit tests green.

---

## Phase 3: User Story 1 — Full session history when UI strip rolls (Priority: P1) 🎯 MVP

**Goal**: `game scores` prints every recorded multiplier since **Aviator ready**, including values no longer in `.payouts-block` (**FR-001**–**FR-003**, **SC-001**, **SC-002**).

**Independent Test**: Stand-in with rolling visible cap; stdout line count equals rounds since ready, greater than visible pill count.

### Tests for User Story 1

- [x] T010 [P] [US1] Extend `tests/integration/onewin_helpers_test.go` `payoutsHTML` / `/supervisor-history` sync: support query **`historyVisibleCap=N`** (or documented equivalent) so full round list on server syncs but DOM keeps at most **N** `.payout` children (rolling strip)
- [x] T011 [P] [US1] Add `tests/integration/game_scores_accumulated_test.go` with `requireChrome`: **`TestGameScoresAccumulatedRollingStrip`** — start headless, wait **`entry=ready`**, wait for ≥3 rounds with visible cap **2**, `game scores <id>` exit **0**, stdout ≥3 lines, includes multiplier no longer in live DOM strip, stderr empty, instance still `running`

### Implementation for User Story 1

- [x] T012 [US1] Ensure `RequestSnapshot` in `internal/worker/scores.go` returns merged **session** after `Refresh` (no visible-only regression on socket path)
- [x] T013 [US1] Reset `session` and `lastVisible` on new `ScoresBinding` / worker scores recording start aligned with **Aviator ready** in `internal/worker/scores.go` and `internal/worker/run.go` (no carry-over **FR-005**)

**Checkpoint**: `go test ./tests/integration/ -run 'TestGameScoresAccumulated|TestGameScoresHeadless|TestGameScoresEmpty' -count=1` passes with Chrome.

---

## Phase 4: User Story 2 — Unchanged refusal and eligibility (Priority: P2)

**Goal**: **023** refusal matrix unchanged; no score lines on stdout for failure cases (**FR-008**, **SC-003**).

**Independent Test**: Existing `tests/integration/game_scores_refuse_test.go` passes without message regressions.

### Tests for User Story 2

- [x] T014 [P] [US2] Run and fix if needed: `go test ./tests/integration/ -run 'TestGameScores(Refuse|Usage|NotFound|NotRunning|NotAviator|Entering)' -count=1` after foundational changes; stdout must stay empty on failures

### Implementation for User Story 2

- [x] T015 [US2] Confirm `internal/cli/game_scores.go` eligibility and stderr patterns unchanged; only success path reads larger session JSON from `worker.ReadScoresResponse` (no new refusal branches)

**Checkpoint**: All refuse integration tests pass; no accidental session data on stderr.

---

## Phase 5: User Story 3 — Documented cumulative semantics (Priority: P3)

**Goal**: Help states cumulative session history since **Aviator ready** (**FR-010**, **SC-005**).

**Independent Test**: `supervisor game scores --help` mentions cumulative / session history and pills may disappear from UI.

### Tests for User Story 3

- [x] T016 [P] [US3] Update `tests/integration/game_scores_help_test.go`: assert `game scores --help` includes cumulative session history wording (e.g. **cumulative**, **session**, or **no longer shown** in strip); retain existing **ready** / **Aviator** checks

### Implementation for User Story 3

- [x] T017 [US3] Update `Long` / `Short` on `newGameScoresCmd()` in `internal/cli/game_scores.go` per `specs/025-accumulated-aviator-scores/contracts/cli.md`
- [x] T018 [P] [US3] Optionally one line in `internal/cli/game.go` parent `Long` mentioning scores subcommand returns session accumulation

**Checkpoint**: `go test ./tests/integration/ -run TestGameScoresHelp -count=1` passes.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Spec traceability, regression, quickstart

- [x] T019 Add **Amendment** subsection to `specs/023-historical-scores-for-aviator/spec.md` pointing to **025** for cumulative output and lifted 64 KiB cap (research **R7**)
- [x] T020 [P] Update `specs/023-historical-scores-for-aviator/contracts/scores-socket.md` with one-line note that **025** amends session semantics and payload cap (or rely on **025** contract as canonical; avoid contradiction)
- [x] T021 Run `go test ./internal/worker/ ./tests/unit/ -count=1` and `go test ./tests/integration/ -run TestGameScores -count=1` per `specs/025-accumulated-aviator-scores/quickstart.md`
- [x] T022 [P] Mark completed tasks `[x]` in this `specs/025-accumulated-aviator-scores/tasks.md` after implement review

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: Start immediately
- **Foundational (Phase 2)**: After T001 — **blocks** US1–US3
- **US1 (Phase 3)**: After Phase 2 — MVP
- **US2 (Phase 4)**: After Phase 2; parallel with US1/US3 once foundation stable
- **US3 (Phase 5)**: After Phase 2; parallel with US2
- **Polish (Phase 6)**: After US1 minimum; full polish after US1–US3

### User Story Dependencies

- **US1**: Depends on Phase 2 only
- **US2**: Depends on Phase 2; no US1 code dependency (regression)
- **US3**: Depends on Phase 2 only

### Parallel Opportunities

- **T004** ∥ **T009** (different test files) after T003
- **T010** ∥ **T011** (both integration; T011 depends on T010 stand-in helper)
- **T014** ∥ **T016** ∥ **T018** after Phase 2
- **T019** ∥ **T020** ∥ **T022**

### Parallel Example: User Story 1

```bash
# After Phase 2:
# 1) Land stand-in rolling strip (T010), then integration test (T011) — expect fail
# 2) T012–T013 until TestGameScoresAccumulatedRollingStrip passes
```

---

## Implementation Strategy

### MVP First (User Story 1)

1. Phase 1: T001  
2. Phase 2: T002–T009  
3. Phase 3: T010–T013  
4. **STOP**: `TestGameScoresAccumulatedRollingStrip` + existing `TestGameScores*` success paths green  

### Incremental Delivery

1. Foundation → US1 (cumulative scores) → demo  
2. US2 regression confirmation → US3 help → Polish  

---

## Notes

- **FR-012**: No product byte cap on session `SCORES` JSON; tasks T007–T009 and T011 should cover large payloads.
- Do not add new CLI flags or socket verbs in v1.
- Default `go test ./...` must not require live casino.

## Phase 7: Convergence

**Purpose**: Close gaps found by `/speckit-converge` (2026-12-04) after initial implement pass.

- [x] T023 Add `BeginSessionRecording()` on `ScoresBinding` in `internal/worker/scores.go` that clears `session`, `lastVisible`, and `hasSnapshot`; call it from `internal/worker/run.go` immediately before registry `entry` is set to `ready` (after `SetAutoCashout`, before `InstallAviatorScoresObserver`) so merges from early `bindingCalled` during `entering` are not returned per **FR-004** / **T013** (`partial`)
- [x] T024 [P] Add `TestBeginSessionRecordingClearsPreReady` in `internal/worker/scores_merge_test.go`: merge before `BeginSessionRecording`, reset, assert `SnapshotJSON` is `{"scores":[]}` or `aviator not ready` until next merge per **FR-004** (`missing`)
- [x] T025 [P] Amend `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md`: note **025** session log semantics and that the **64 KiB** per-event note does not cap socket/session output per **FR-012** / plan **R7** (`partial`)

## Post-delivery — live merge fix (2026-12-04)

**Context**: Live instances duplicated full visible windows (~30 pills) or stopped appending new rounds when merge used session-only suffix overlap / `V[0:]` on zero overlap.

- [x] T026 Align `mergeVisibleIntoSession` with insertion + rolling-tail rules in [contracts/aviator-scores-session.md](./contracts/aviator-scores-session.md) (`internal/worker/scores.go`)
- [x] T027 Add unit tests: republish dedup, insert-before-suffix, `pickScoreWindow` (`internal/worker/scores_merge_test.go`)
- [x] T028 [P] Reconcile **025** `spec.md`, `plan.md`, `research.md` (R2/R8/R9), `data-model.md`, `quickstart.md` with amended merge and `Refresh` selection; add **FR-013** / **FR-014** to `spec.md`

## Post-delivery — OOPIF background polling & gap resync (2026-12-11)

**Context**: Live instances stopped adding scores after ~80 rounds when left idle because `InstallAviatorScoresObserver` returned after the first OOPIF snapshot with no background poller, allowing `lastVisible` to fall >2/3 behind `.payouts-block` and permanently fail `visibleDelta`.

- [x] T029 Add `pollScores` background refresh loop (3s period, `refreshMu` serialization with non-blocking `TryLock`) in `internal/worker/scores.go` and invoke it after `InstallAviatorScoresObserver` in `internal/worker/run.go` (**FR-015**)
- [x] T030 Add two-step confirmed-advance resync (`pendingVisible`) in `mergeVisibleIntoSession` (`internal/worker/scores.go`) and unit tests in `internal/worker/scores_merge_test.go` (**FR-013**)
- [x] T031 [P] Update **025** `spec.md` (**FR-013**, **FR-015**), `plan.md`, `contracts/aviator-scores-session.md`, and `tasks.md`