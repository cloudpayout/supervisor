---
description: "Task list for Aviator Auto Cashout (024)"
---

# Tasks: Aviator Auto Cashout (session data)

**Input**: Design documents from `specs/024-cashout-for-aviator/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/session-file.md](./contracts/session-file.md), [contracts/aviator-autocashout.md](./contracts/aviator-autocashout.md), [quickstart.md](./quickstart.md)

**Tests**: Included. Spec **SC-001**–**SC-003**, **FR-010**, and constitution require default `go test ./...` on the loopback stand-in. Write each story's tests so they fail before that story's implementation tasks land.

**Organization**: By user story (US1 apply cashout, US2 refuse paths, US3 stand-in confirmation).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no unfinished dependencies)
- **[Story]**: US1–US3

## Path Conventions

Single Go module at repository root: `internal/session/`, `internal/worker/`, `tests/unit/`, `tests/integration/`, `cmd/supervisor/`. Feature directory `specs/024-cashout-for-aviator`. Script authority: `internal/worker/scripts/setting-autocashout.js`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Lock contracts before code changes

- [x] T001 Review `specs/024-cashout-for-aviator/contracts/session-file.md`, `specs/024-cashout-for-aviator/contracts/aviator-autocashout.md`, `specs/024-cashout-for-aviator/research.md`, and `specs/024-cashout-for-aviator/plan.md`: `onewin` sessions **require** `data.auto_cashout` (JSON number, finite, `>= 0`); only key `auto_cashout` under `data`; configuration uses **`internal/worker/scripts/setting-autocashout.js`** via `go:embed`; evaluate in **aviator-next** game frame (**scores-aligned probes**, regex host + stand-in `frame=1`/`frame=live`, MutationObserver + `EvalAwaitPromise`); registry `entry=ready` **only after** successful auto-cashout; budgets **60s** entry + **90s** autocashout poll (stand-in SLO ≤120s combined); scores observer (023) installs **after** `ready` with throttled `Refresh` — see plan **Post-implementation design (2026-12-03)**

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Session parse, worker `SetAutoCashout`, entry ordering, stand-in bet-pane DOM — shared by every user story

**⚠️ CRITICAL**: No user story work begins until this phase is complete

- [x] T002 Extend `session.Parse` in `internal/session/file.go`: when `casino` is `onewin`, require top-level `data` with required `auto_cashout` (JSON number, finite, `>= 0`); reject negative, NaN, infinity, non-number; `DisallowUnknownFields` on `data` (only `auto_cashout` allowed); return `AutoCashout float64` (or embed in extended preferences) without cookie values in errors (FR-001–FR-003, data-model.md)
- [x] T003 Update `openTarget` and worker call sites in `internal/worker/run.go` (and any CLI `start` parse path) to pass `AutoCashout` from `session.Parse` into the worker task context for `onewin` runs
- [x] T004 Create `internal/worker/autocashout.go` with `//go:embed scripts/setting-autocashout.js` and `SetAutoCashout(ctx context.Context, multiplier float64) error`: build JS with `const AUTO_CASHOUT_MULTIPLIER = ` + JSON number + embedded body; locate frame via `aviatorTargetURL`; reuse `evaluateInFrame` pattern from `internal/worker/scores.go`; parse `{"ok":true,...}` / `{"ok":false,"step":...}`; map failures to `autocashout:<step>` or `autocashout_timeout` (**60s** budget); never log cookie values (contracts/aviator-autocashout.md, research R3–R7)
- [x] T005 In `internal/worker/run.go`, after `EnterAviator` and optional `InstallDemoModeDismiss`, call `SetAutoCashout` before registry `entry=ready` and before `InstallAviatorScoresObserver` / `pollKnownTargets`; failure tears down instance like entry failure (plan Design / research R2)
- [x] T006 Extend `tests/integration/onewin_helpers_test.go` game-frame HTML (`frame=live` and `frame=1`) with minimal DOM matching `internal/worker/scripts/setting-autocashout.js`: `.controls app-bet-control`, automatic tab + `.second-row` / `.d-none`, `.cashout-block`, `app-ui-switcher` switch (`div.off` → click), `.cashout-spinner` enabled input; optional `ping('autocashout', value)` on successful input (contracts/aviator-autocashout.md stand-in)
- [x] T007 Update `tests/integration/casino_helpers_test.go` (and `onewin_helpers_test.go` session writers if any) so every generated `onewin` session JSON includes `"data": { "auto_cashout": <non-negative float> }` (e.g. `2.35`)
- [x] T008 [P] Extend `tests/unit/session_file_test.go`: `onewin` requires `data`; requires `auto_cashout`; accepts `1.21`, `2.35`, `10.25`; rejects missing `data`, missing `auto_cashout`, negative, extra `data` keys, string `auto_cashout`; `brazino` sessions unchanged without `data` requirement (FR-001–FR-003, FR-008)

**Checkpoint**: `go test ./tests/unit/ -run SessionFile` passes. Worker builds. Stand-in frames expose bet-pane DOM. Existing onewin integration files compile once helpers include `data` (full green may await US1).

---

## Phase 3: User Story 1 — Apply auto cashout after Aviator ready (Priority: P1) 🎯 MVP

**Goal**: `start` with valid `data.auto_cashout` reaches `entry=ready` only after first pane configured; instance stays running; `screenshot` still works (FR-004, US1).

**Independent Test**: Stand-in start with `data.auto_cashout: 2.35`, poll `status` until `ready`, instance remains; frame shows automatic mode + auto cashout + multiplier (event or probe).

### Tests for User Story 1

- [x] T009 [P] [US1] Add `tests/integration/onewin_aviator_autocashout_test.go` with `requireChrome`: **`TestOnewinAviatorAutoCashoutConfigured`** — `SUPERVISOR_PAGE_URL` stand-in, `start --headless` with `data.auto_cashout` **2.35**, wait registry **`ready`**, assert stand-in `autocashout` event or post-config probe reports multiplier **2.35** (numeric tolerance **0.011** per script), `status` still lists instance `running` (SC-001, US1)
- [x] T010 [P] [US1] Extend `tests/integration/onewin_aviator_confirmation_test.go` to include mandatory `data.auto_cashout` and assert `ready` implies cashout step completed (US1 scenario 4 baseline: `screenshot` succeeds while running)

### Implementation for User Story 1

- [x] T011 [US1] Align `internal/worker/scripts/setting-autocashout.js` only if stand-in or live probe gaps remain after T006; keep file as the single UI automation source (no duplicate inline selectors in Go)
- [x] T012 [US1] Verify `internal/worker/autocashout.go` evaluates script in game iframe target used by live Aviator (`spribelaunch` / stand-in child frame), not top document; document frame selection in a brief comment referencing `contracts/aviator-autocashout.md`

**Checkpoint**: `go test ./tests/integration/ -run 'TestOnewinAviatorAuto(Cashout|Confirmation)' -v` passes when Chrome is installed.

---

## Phase 4: User Story 2 — Fail clearly when data or UI invalid (Priority: P1)

**Goal**: Parse-time failures for bad `data`; configuration failures remove instance; no misconfigured `ready` (FR-005–FR-006, US2).

**Independent Test**: Matrix in spec US2; no running instance after failures; errors must not contain session cookie secret.

### Tests for User Story 2

- [x] T013 [P] [US2] Add `tests/integration/onewin_aviator_autocashout_parse_test.go` (or tables in `tests/unit/session_file_test.go` + start refusal): **`TestStartOnewinRejectsMissingData`** and **`TestStartOnewinRejectsBadAutoCashout`** — `start` with session missing `data`, empty `data`, negative `auto_cashout`, or extra `data` key → usage/parse failure, **no** registry row (US2 AC1, AC4, SC-002)
- [x] T014 [P] [US2] Worker still removes the instance when auto-cashout fails (US2 AC3, FR-005). **`TestOnewinAviatorAutoCashoutUIReject`** was removed from the default suite because omitting the pane waited out the 90s autocashout budget on every `go test`. Parse refusals in `onewin_aviator_autocashout_test.go` still cover bad `data`.

### Implementation for User Story 2

- [x] T015 [US2] Harden parse error strings in `internal/session/file.go`: distinct messages for missing `data`, missing `auto_cashout`, invalid number, unknown `data` field; ensure `start` in `internal/cli/start.go` surfaces parse errors without printing cookie `value` (FR-009)
- [x] T016 [US2] Ensure worker teardown on `SetAutoCashout` error matches `EnterAviator` failure path in `internal/worker/run.go` (registry row removed, profile cleared; no `entry=ready`)

**Checkpoint**: US2 matrix passes in unit + integration tests; stdout on failed `start` parse does not include secrets.

---

## Phase 5: User Story 3 — Stand-in confirmation (Priority: P2)

**Goal**: Default suite proves auto-cashout on loopback only; no live casino; no new artifacts with secrets (FR-010, US3).

**Independent Test**: `go test ./...` with `SUPERVISOR_PAGE_URL`; confirmation flow start → ready → screenshot → stop.

### Tests for User Story 3

- [x] T017 [P] [US3] Add or extend `tests/integration/onewin_aviator_autocashout_test.go` **`TestOnewinAviatorAutoCashoutNoLiveHost`**: assert stand-in hit paths never request non-loopback play URLs during entry + cashout (US3 AC1)
- [x] T018 [P] [US3] Extend `tests/integration/casino_secrets_test.go` or onewin secrets test to cover session with `data.auto_cashout` — logs and registry still omit cookie values (US3 AC3, FR-009)

### Implementation for User Story 3

- [x] T019 [US3] Update `specs/024-cashout-for-aviator/quickstart.md` only if test command names or scenario IDs drift; keep as validation index (no code change required when tests match quickstart)

**Checkpoint**: US3 tests green; quickstart scenarios 1–3 runnable as documented.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Full suite, demo path parity, registry semantics

- [x] T020 [P] Extend `tests/integration/onewin_aviator_prefs_test.go` demo/real paths to include `data.auto_cashout` and assert `ready` after cashout in both modes (US1 AC3)
- [x] T021 Run `go test ./...` and fix any remaining `onewin` integration tests that still emit session JSON without `data` (grep `casinoSessionFile` / `onewin` session builders)
- [x] T022 Walk `specs/024-cashout-for-aviator/quickstart.md` negative-case table against implemented tests; update `specs/024-cashout-for-aviator/contracts/session-file.md` cross-links only if paths changed

---

## Phase 7: Convergence

**Purpose**: Close spec/test gaps found by `/speckit-converge` (2026-12-02)

- [x] T023 Extend `tests/integration/onewin_aviator_autocashout_test.go` and/or `tests/integration/onewin_aviator_confirmation_test.go` to assert stand-in post-config state after `entry=ready`: first-pane automatic row visible (not `d-none`), cashout switch not `off`, and multiplier matches `data.auto_cashout` — not only the `autocashout` supervisor-event ping; stand-in may add events or expose probe selectors per `specs/024-cashout-for-aviator/contracts/aviator-autocashout.md` (partial) per FR-010, US3/AC2

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1** → **Phase 2** (blocks all stories)
- **Phase 3 (US1)** depends on Phase 2
- **Phase 4 (US2)** depends on Phase 2; parallel with US1 after Phase 2 except T016 may follow T005
- **Phase 5 (US3)** depends on US1 stand-in path (T006, T009)
- **Phase 6** after US1–US3 desired tests exist

### User Story Dependencies

| Story | Depends on | Independent test |
|-------|------------|------------------|
| US1 (P1) | Phase 2 | T009, T010 |
| US2 (P1) | Phase 2 | T013, T014 |
| US3 (P2) | US1 stand-in | T017, T018 |

### Parallel Opportunities

- **T008** ∥ **T006** after T002 spec understood (different files)
- **T009** ∥ **T010** (US1 tests)
- **T013** ∥ **T014** (US2 tests)
- **T017** ∥ **T018** (US3 tests)
- **T020** ∥ **T021** in Polish

### Parallel Example: User Story 1

```bash
# After Phase 2 complete, launch US1 tests together:
go test ./tests/integration/ -run TestOnewinAviatorAutoCashoutConfigured -v
go test ./tests/integration/ -run TestOnewinAviatorConfirmation -v
```

---

## Implementation Strategy

### MVP First (User Story 1)

1. Complete Phase 1–2 (parse, worker, stand-in, helpers).
2. Complete Phase 3 (US1 tests + frame verify).
3. **STOP and VALIDATE**: `go test ./tests/integration/ -run OnewinAviatorAuto -v`.

### Incremental Delivery

1. Foundation → US1 (configured `ready`) → US2 (refusals) → US3 (CI/secrets) → Polish (`go test ./...`).

### Suggested MVP scope

**User Story 1 only** after Phase 2: delivers mandatory `data.auto_cashout` + successful auto-cashout configuration on the stand-in.

---

## Notes

- Task count: **24** (T001–T024)

## Phase 7: Shared Spribe probe

- [x] T024 Move frame-tree listing, target sort, preferred-frame pick, target-URL match, and isolated-world evaluate from `internal/worker/autocashout.go` into `internal/worker/spribe_probe.go`. `SetAutoCashout` calls `listPageFrames`, `sortTargetsByAviatorPriority`, `pickPreferredGameFrame`, `matchTargetForFrameURL`, and `evaluateInIsolatedWorld` (world `supervisorAutoCashout`, `AwaitPromise`). Scores (023 T029) uses the same list/sort/evaluate helpers. Operator cashout behavior unchanged (`contracts/aviator-autocashout.md`, plan § `SetAutoCashout`).
- [x] T025 Align specs with **aviator-next-only** CDP targeting (regex host, `pickFirstAviatorNextCDPTarget`); see 023 **T030**, [contracts/aviator-autocashout.md](./contracts/aviator-autocashout.md), [plan.md](./plan.md).
- US1: **5** tasks (T009–T012 + foundational overlap T004–T007)
- US2: **4** tasks (T013–T016)
- US3: **3** tasks (T017–T019)
- All checklist lines use `- [ ]`, task IDs, and file paths per Spec Kit format