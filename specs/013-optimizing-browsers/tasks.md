---
description: "Task list for lightweight browser instances (013)"
---

# Tasks: Lightweight Browser Instances

**Input**: Design documents from `specs/013-optimizing-browsers/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/cli.md](./contracts/cli.md), [contracts/browser-allocator.md](./contracts/browser-allocator.md), [contracts/registry-schema.json](./contracts/registry-schema.json), [quickstart.md](./quickstart.md)

**Tests**: Spec **FR-008** and constitution require default integration coverage for start/status/stop, lightweight on/off, memory flags, and NOTE column. Red tests in Phase 2; implement per user story.

**Organization**: User stories from [spec.md](./spec.md): US1–US3 P1; **US5** P2 (`--no-lightweight`); US4 P3.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Parallel when different files and no unfinished dependencies
- **[Story]**: US1–US5
- Exact file paths in every task

## Path Conventions

- Allocator: `internal/browser/chromedp.go`, `headless-chrome-flags.txt`
- Memory parse/format: `internal/memlimit/`
- Registry: `internal/registry/types.go`, `internal/registry/registry.go`
- CLI: `internal/cli/start.go`, `internal/cli/status.go`
- Worker: `internal/worker/run.go`
- Tests: `tests/unit/`, `tests/integration/`
- Registry constraints: `schema_version` **2** when any 013 field written; `memory_limit_bytes` **minimum 1**; `memory_threshold_percent` **1–100**; **`lightweight` explicit `true`/`false` on every 013 `start`** ([data-model.md](./data-model.md))

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm feature context before code changes.

- [x] T001 Confirm branch `013-optimizing-browsers`, feature dir `specs/013-optimizing-browsers/`, and read [contracts/browser-allocator.md](./contracts/browser-allocator.md) (headless full, headed-safe, opt-out tiers) and [contracts/cli.md](./contracts/cli.md) (`--no-lightweight`, NOTE column, MiB `current/limit`).

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared packages, registry schema, and red tests. Blocks US3; US1 may start T006 after T001.

**⚠️ CRITICAL**: Complete registry + `memlimit` before US3 implementation.

- [x] T002 [P] Add `internal/memlimit/parse.go` with `ParseLimit(string) (uint64, error)`: accept `M`/`MiB` (×1024²), `G`/`GiB` (×1024³); reject `MB`/`GB`, bare numbers, ≤0 (FR-011, research R4).

- [x] T003 [P] Add `internal/memlimit/format.go` with `FormatMiBOneDecimal(bytes uint64) string` for status MEMORY/N (FR-005, research R7).

- [x] T004 Add optional fields to `internal/registry/types.go`: `MemoryLimitBytes uint64` `json:"memory_limit_bytes,omitempty"`, `MemoryThresholdPercent int` `json:"memory_threshold_percent,omitempty"`, `Lightweight bool` `json:"lightweight,omitempty"` (013 `start` MUST write explicit `true` or `false`). In `internal/registry/registry.go` and `types.go`, set document `schema_version` to **2** when writing any instance with memory policy and/or explicit `lightweight` on a new row; on read accept **1 or 2**; missing `lightweight` on v1 rows treated as legacy until stop (FR-018, research R5).

- [x] T005 [P] Add `tests/unit/memlimit_test.go`: `512M` == `512MiB`; `1G`; reject `512MB`, `512`, `0M` (FR-008).

- [x] T006 [P] Extend `internal/browser/chromedp_test.go` with `TestLightweightAllocatorTiers`: `headless && lightweight` includes full adopted flags (`force-device-scale-factor`, `renderer-process-limit`, `disk-cache-size`); `!headless && lightweight` includes **only** `force-device-scale-factor=1`; `!lightweight` includes **neither** tier; absent rejected `disable-gpu`, `disable-software-rasterizer` (FR-002, FR-008, FR-018, research R3, R10).

- [x] T007 [P] Add `tests/integration/memory_flags_usage_test.go`: `start --threshold 90` without `--memory-limit` exits non-zero and prints no new ID; `start --memory-limit 512MB` rejected; after each failed `start`, registry `instances` count unchanged (no phantom row) (FR-012, FR-008, FR-010).

- [x] T008 [P] Add `tests/integration/status_columns_test.go`: assert `status` header contains `NOTE`; row **without** `--memory-limit` has empty NOTE and running MEMORY matches `^\d+\.\d+ MiB$` (no `/` limit suffix); update any test that hard-codes old header only (`tests/integration/status_ten_instances_test.go` if needed) (FR-005, FR-008).

- [x] T032 [P] Add `TestStartInvalidMemoryLimitNoRegistryRow` in `tests/integration/memory_flags_usage_test.go`: capture registry path/instance count before `start --headless --memory-limit 512MB`; assert count unchanged and no new ID in stderr (FR-010; complements T007).

- [ ] T009 Record **pre-change** idle median MiB in `specs/013-optimizing-browsers/research.md` **Baseline Record** table **before** lightweight allocator lands (FR-007, research R10). Use default `start --headless` (lightweight on); do **not** use `--no-lightweight` for SC-001 baseline.

**Checkpoint**: `go test ./tests/unit/... -run Memlimit -v` green for parse; T006 and allocator integration tests **fail** until US1 lands.

---

## Phase 3: User Story 1 - Lower headless memory (Priority: P1) 🎯 MVP

**Goal**: Default headless **full** lightweight Chrome profile (`lightweight=true`); median idle MiB ↓ vs baseline (FR-001, FR-002, SC-001).

**Independent Test**: Headless `start`/`status`/`stop` pass; T006 headless+lightweight branch passes; post-change median documented vs T009 (≥20% reduction target).

### Implementation for User Story 1

- [x] T010 [US1] In `internal/browser/chromedp.go`, add `headlessLightweightOptions()` and `headedSafeLightweightOptions()` per [contracts/browser-allocator.md](./contracts/browser-allocator.md); change `AllocatorOptions(profileDir string, headless bool, lightweight bool)` to append the correct tier **after** WebGL/SwiftShader and `headlessUnset*` blocks (FR-001, FR-003).

- [x] T011 [US1] Confirm **rejected** flags are absent in all tiers: `disable-gpu`, `disable-software-rasterizer`, full operator `js-flags` bundle; headless full tier uses `js-flags=--max-old-space-size=384` only (research R2).

- [x] T012 [P] [US1] Update `headless-chrome-flags.txt` to list full bundle vs headed-safe vs opt-out and reference spec 013.

- [x] T013 [P] [US1] Add `tests/integration/headless_memory_smoke_test.go`: `start --headless`, wait `running`, `status` shows ` MiB` memory; no panic (SC-003 smoke).

- [x] T014 [US1] Append **post-change** median to research **Baseline Record**; verify ≥20% vs T009 or document shortfall in PR (SC-001 manual gate, not CI).

- [x] T035 [P] [US1] Add `tests/integration/five_headless_starts_test.go`: `TestFiveConcurrentHeadlessBlankStarts` — five `start --headless` without session, distinct IDs, all reach `running` when Chrome available (SC-005).

- [x] T036 [US1] In `internal/worker/run.go`, pass registry `inst.Lightweight` into `AllocatorOptions` (default **`true`** when field absent on legacy rows) with `inst.Headless` (FR-018).

- [x] T037 [US1] **(MVP interim only)** In `internal/cli/start.go` `runStart`, persist `Lightweight: true` on every new instance (explicit) and set `schema_version` **2** when first 013 field written (T004). **Superseded by T040** before feature ships: spec **FR-018** is not satisfied until `--no-lightweight` exists.

**Checkpoint**: T006, T013, T035 pass. **MVP** = default lightweight headless only—not feature-complete 013 (US5/T040 required for FR-018).

---

## Phase 4: User Story 2 - Automations remain reliable (Priority: P1)

**Goal**: No regressions on viewport, screenshot, stand-in entry paths (FR-003, SC-004).

**Independent Test**: Existing integration suites for headless viewport, screenshot, start/stop still pass with default lightweight profile.

### Implementation for User Story 2

- [x] T015 [P] [US2] Run `go test ./tests/integration/... -run 'HeadlessViewport|Screenshot|StartLaunch|start_worker' -count=1`; fix only regressions from lightweight flags (SC-004).

- [x] T016 [US2] Re-read `headlessUnsetBackgroundSuppression`, `headlessUnsetCanvasAndFonts`, site-isolation flags in `internal/browser/chromedp.go` and `internal/worker/run.go` headless branch—ensure lightweight block did not reintroduce chromedp defaults that break Spribe (FR-003).

- [x] T017 [P] [US2] If spec 007 stand-in tests exist in repo, run them headless after T010; file issue or adjust guardrails in `research.md` if fail (SC-004).

**Checkpoint**: US2 green with US1 profile enabled.

---

## Phase 5: User Story 3 - Memory limits & status NOTE (Priority: P1)

**Goal**: `--memory-limit`, `--threshold` on `start`; registry persistence; `status` MEMORY `current/limit` + NOTE `threshold exceeded` (FR-011–FR-016, FR-005).

**Independent Test**: T007, T008 extended; limited instance shows `MiB/MiB`; NOTE when RSS ≥ warning bytes.

### Tests for User Story 3

- [x] T018 [P] [US3] In `tests/integration/memory_limit_test.go`, add `TestMemoryLimitParsingOnStart`: `start --headless --memory-limit 512MiB` registers row with limit; status MEMORY matches spaced format (e.g. `\d+\.\d+ MiB/512\.0 MiB`) when running ([contracts/cli.md](./contracts/cli.md), FR-005, FR-014).

- [x] T019 [P] [US3] In `tests/integration/status_note_test.go`, add `TestNoteThresholdExceeded`: start with `--memory-limit 1M --threshold 50`; poll `status` up to **120s** until NOTE contains `threshold exceeded`; **must not skip** (FR-015, research R8).

- [x] T033 [P] [US3] In `tests/integration/memory_limit_test.go`, add `TestMemoryLimitEquivalentSuffixes`: start instance A with `--memory-limit 512M`, instance B with `--memory-limit 512MiB`; both status rows show same limit denominator `512.0 MiB` when running (spec US3 #9, FR-008).

- [x] T034 [US3] Add `tests/integration/memory_start_under_warning_test.go` with `TestStartSucceedsWhilePeerInMemoryWarning`: start A with `--memory-limit 1M --threshold 50` until NOTE warns; `start --headless` B succeeds with new ID (FR-016).

### Implementation for User Story 3

- [x] T020 [US3] In `internal/cli/start.go`, add `--memory-limit` and `--threshold` flags; validate threshold requires limit; default threshold **100** when limit set alone; parse via `memlimit.ParseLimit`; on any validation/parse error exit **before** registry write (no row) (FR-012, FR-013, FR-010).

- [x] T021 [US3] In `internal/cli/start.go` `runStart`, persist `MemoryLimitBytes` and `MemoryThresholdPercent` on new `registry.Instance`; preserve `Lightweight` from T037 when writing memory policy; set `doc.SchemaVersion = 2` when any 013 field written ([data-model.md](./data-model.md)).

- [x] T022 [US3] In `internal/cli/status.go`, add `NOTE` column; implement `formatMemory(inst, snap)` and `noteFor(inst, snap)` using `warning_bytes = limit * threshold / 100` and constant NOTE text `threshold exceeded` (FR-005, FR-015, research R6–R7).

- [x] T023 [US3] Update `internal/cli/status.go` header to `ID\tSTATE\tENTRY\tCPU%\tMEMORY\tNOTE`; `starting` rows use `unavailable/{limit} MiB` when limit configured.

- [x] T024 [P] [US3] Update `internal/cli/start.go` and `internal/cli/status.go` command `Long` and flag help for MiB suffix grammar (FR-017: state figures are **mebibytes**, not decimal MB/GB), default 100% threshold, MEMORY spacing (`245.3 MiB/512.0 MiB`), NOTE `threshold exceeded`, and when NOTE is empty. `--no-lightweight` help completed in T041 (FR-009).

**Checkpoint**: T007, T008, T018, T019, T033, T034 pass; quickstart §4–§5 runnable.

---

## Phase 6: User Story 5 - Opt out of lightweight profile (Priority: P2)

**Goal**: `--no-lightweight` on `start` for headed and headless; registry `lightweight: false`; worker honors opt-out (FR-018, US1 scenarios 4–5).

**Independent Test**: Headless with/without flag; headed with flag; mixed fleet; T006 contrasting `!lightweight` branch.

### Tests for User Story 5

- [x] T038 [P] [US5] Add `tests/integration/lightweight_flag_test.go`: `start --headless --no-lightweight` lifecycle pass; parallel default headless instance retains full bundle; no cross-instance leakage. **Requires T039 green** (allocator contrast—not optional smoke) (spec US1 #4–#5, US5).

- [x] T039 [P] [US5] Extend `internal/browser/chromedp_test.go` with `TestAllocatorNoLightweightOmitsFullTier`: `AllocatorOptions(..., headless=true, lightweight=false)` omits `renderer-process-limit` and other full-tier-only flags; default headless+lightweight still includes them (FR-008, FR-018).

### Implementation for User Story 5

- [x] T040 [US5] In `internal/cli/start.go`, add `--no-lightweight` flag: when set persist `Lightweight: false`; when omitted persist `Lightweight: true`; independent of `--memory-limit` / `--threshold` (FR-018). Replace T037 hardcoded-always-true with this logic.

- [x] T041 [P] [US5] Update `internal/cli/start.go` `--help` / `Long`: document `--no-lightweight`, defaults for headed vs headless, independence from memory flags (FR-009, SC-002).

**Checkpoint**: quickstart §2–§3 and §6 mixed fleet; US5 acceptance scenarios 1–3 pass.

---

## Phase 7: User Story 4 - Headed debugging usable (Priority: P3)

**Goal**: Headed default uses **headed-safe** tier only; headed `--no-lightweight` skips all 013 extras; optional memory flags (FR-002, User Story 4).

**Independent Test**: T006 headed branches; visible window; no headless-only flags on headed runs.

### Implementation for User Story 4

- [x] T025 [US4] Verify in `internal/browser/chromedp_test.go` or T006: `AllocatorOptions(..., headless=false, lightweight=true)` does **not** include `renderer-process-limit` or V8/cache bundle; `lightweight=false` adds no 013 extras (spec US4 #3–#4).

- [x] T026 [P] [US4] Run `go test ./tests/integration/... -run 'StartFlags|Headed' -count=1` (User Story 4 acceptance).

- [x] T027 [P] [US4] Add or extend integration in `tests/integration/lightweight_flag_test.go`: headed `start --no-lightweight` shows window; headed default `start` headed-safe only; headed `start --memory-limit 512M` shows limit formatting without full headless bundle (mixed fleet).

**Checkpoint**: Headed + headless fleet per spec edge cases.

---

## Phase 8: Polish & Cross-Cutting Concerns

- [x] T028 [P] Run `go test ./... -count=1` (constitution default suite, no live casino); confirms FR-004 via existing multi-instance tests (e.g. `tests/integration/status_ten_instances_test.go`); FR-010 covered by T007/T032.

- [x] T029 Execute [quickstart.md](./quickstart.md) scenarios **1–8** including §8 SC-006 (stop removes row; compare running MEMORY to Baseline Record); note baseline in PR.

- [x] T030 [P] Align `specs/001-supervisor-cli/contracts/registry-schema.json` or document supersession by `specs/013-optimizing-browsers/contracts/registry-schema.json` if monolith schema is maintained; if a repo-level operator doc exists, add one line that Supervisor memory units are **MiB** (FR-017).

- [x] T031 [P] Extend `tests/integration/start_help_test.go` (or add `status_help_test.go`): assert `start --help` mentions `--no-lightweight`, `--memory-limit`, `--threshold`, MiB; `status --help` mentions NOTE and `threshold exceeded` (FR-009, SC-002).

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1** → **Phase 2** → **US1 (Phase 3)** can overlap Phase 2 test authoring
- **US3 (Phase 5)** requires **T002–T004** (memlimit + registry)
- **US2 (Phase 4)** after **T010** (allocator tiers)
- **US5 (Phase 6)** after **US1** T010, T036, T037 (allocator + worker + default lightweight write)
- **US4 (Phase 7)** after **US5** (headed-safe vs opt-out both need CLI flag)
- **Phase 8** last

### User Story Dependencies

| Story | Depends on | Independent test |
|-------|------------|------------------|
| US1 | T001, T006 red→green via T010 | T013, T035, baseline T009/T014 |
| US2 | US1 | T015–T017 |
| US3 | T002–T004, T007–T008 | T018–T019, T033–T034, T020–T024 |
| US5 | US1 | T038–T041 |
| US4 | US5 | T025–T027 |

### Parallel Examples

```bash
# Phase 2 parallel:
T002 memlimit/parse.go + T003 format.go + T005 unit tests
T006 chromedp_test.go + T007 memory_flags_usage_test.go + T008 status_columns_test.go

# US3 tests before impl:
T018 memory_limit_test.go + T019 status_note_test.go + T033

# US5 parallel:
T038 lightweight_flag_test.go + T039 allocator contrast + T041 help text
```

---

## Implementation Strategy

### MVP First (User Story 1 only)

1. T001 → T006 (red) → **T010–T014, T035–T037** (lightweight headless + worker/default registry)
2. **STOP**: `go test` + baseline SC-001
3. Add US2 → US3 → **US5 (mandatory for FR-018)** → US4 → Polish

**Feature-complete 013** requires through **T040** (`--no-lightweight`), not MVP alone.

### Suggested delivery order

**T001 → T002–T009,T032 → T010–T014,T035–T037 (MVP) → T015–T017 → T018–T019,T033,T034 → T020–T024 → T038–T041 → T025–T027 → T028–T031**

### Task counts

| Phase | Tasks | Story |
|-------|-------|-------|
| Setup | 1 | — |
| Foundational | 9 | — |
| US1 | 8 | P1 MVP |
| US2 | 3 | P1 |
| US3 | 9 | P1 |
| US5 | 4 | P2 |
| US4 | 3 | P3 |
| Polish | 4 | — |
| **Total** | **41** | |

**Parallel opportunities**: T002–T003, T005–T008, T032, T012–T013, T035, T015+T017, T018–T019+T033, T024+T038+T039+T041, T026+T027, T028+T030+T031

---

## Notes

- SC-001 and T009/T014 use default `start --headless` only (not `--no-lightweight`).
- **T037** = MVP interim only; **T040** is required before merge/feature sign-off (FR-018).
- US1 acceptance #4–#5 and US5 share behavior; integration coverage is **T038+T039** (not duplicated scenarios).
- Task IDs T001–T041 are sequential (T032 = FR-010 registry guard).
- All tasks use checklist format `- [ ] Tnnn ...` with file paths for LLM execution.

---

## Phase 9: Convergence

- [x] T042 Run `go test ./tests/integration/ -count=1 -timeout 30m -run 'Onewin|onewin'` on reference host with Chrome; fix allocator guardrails in `internal/browser/chromedp.go` and note outcome in `specs/013-optimizing-browsers/research.md` if any fail (SC-004, partial)
- [x] T043 In `tests/integration/status_ten_instances_test.go`, assert `status -f` / one-shot output includes **NOTE** column header alongside CPU% and MEMORY (FR-005, partial)
- [ ] T044 Complete open baseline work: capture `pre_median_mib` and `post_median_mib` per quickstart §1 into `specs/013-optimizing-browsers/research.md` Baseline Record (`host`, `chrome_binary`, `sc001_pass`); requires default `start --headless` without `--no-lightweight` (FR-007, SC-001, missing)
- [x] T045 Execute `specs/013-optimizing-browsers/quickstart.md` scenarios 1–8 including §8 SC-006; record results in PR notes (T029, partial)

## Amendment — formerly `specs/014-optimizing-browsers-2`

- **Formerly**: `specs/014-optimizing-browsers-2`
- **Folded**: 2026-12-01

---
description: "Task list for further Chrome RAM reduction (014 phase 2)"
---

### Tasks: Further Chrome RAM Reduction (Phase 2)

**Input**: Design documents from `specs/013-optimizing-browsers/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/browser-allocator-phase2.md](./contracts/browser-allocator-phase2.md), [contracts/operator-memory-limits.md](./contracts/operator-memory-limits.md), [quickstart.md](./quickstart.md); spec **013** implemented on branch.

**Tests**: Spec **FR-005**, **SC-002**, **SC-003** require default integration coverage and allocator regression tests; foundational red tests before US1 implementation.

**Organization**: User stories from [spec.md](./spec.md): **US1** + **US2** P1; **US3** + **US4** P2.

#### Format: `[ID] [P?] [Story] Description`

- **[P]**: Parallel when different files and no unfinished dependencies
- **[Story]**: US1–US4
- Exact file paths in every task

#### Path Conventions

- Allocator: `internal/browser/chromedp.go`, `internal/browser/chromedp_test.go`, `headless-chrome-flags.txt`
- CLI (help only): `internal/cli/start.go`
- Tests: `tests/integration/`
- Baseline: `specs/013-optimizing-browsers/research.md` **Baseline Record (014)**
- Guardrails: `.specify/bugs/try-limit-of-app-config-exceeded/`, `headlessUnset*` in `internal/browser/chromedp.go`
- No registry/CLI schema changes ([data-model.md](./data-model.md))

---

#### Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm feature context and contracts before code changes.

- [x] T001 Confirm branch `013-optimizing-browsers`, feature dir `specs/013-optimizing-browsers/`, spec **013** present on tree; read [contracts/browser-allocator-phase2.md](./contracts/browser-allocator-phase2.md), [research.md](./research.md) §R2–R4 (skip/forbid lists), and existing `headlessLightweightOptions()` in `internal/browser/chromedp.go`.

---

#### Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Red allocator tests and baseline inputs. Blocks US1 implementation until tests exist and fail.

**⚠️ CRITICAL**: Do not land phase-2 flags until T002–T005 are written and fail on current code.

- [x] T002 [P] Add `TestHeadlessPhase2AllocatorFlags` in `internal/browser/chromedp_test.go`: for `AllocatorOptions(dir, true, true)` assert adopted phase-2 keys per [contracts/browser-allocator-phase2.md](./contracts/browser-allocator-phase2.md) (`aggressive-cache-discard`, `disable-back-forward-cache`, `disable-domain-reliability`, merged `disable-features` contains `BackForwardCache`, single `disk-cache-size=1048576`); assert `headless && !lightweight` and `headed && lightweight` omit phase-2 keys (FR-001, FR-005).

- [x] T003 [P] Extend `TestLightweightAllocatorTiers` in `internal/browser/chromedp_test.go`: after phase-2 lands, expect `js-flags=--max-old-space-size=320` **or** `384` per research gate (document constant in test comment); headed-safe and `--no-lightweight` paths still omit 013/014 bundles (FR-001, FR-005).

- [x] T004 [P] Add `TestHeadlessPhase2ForbiddenFlags` in `internal/browser/chromedp_test.go`: default headless lightweight args MUST NOT contain `disable-gpu`, `disable-software-rasterizer`, `disable-background-networking=true`, `enable-features=NetworkService`; MUST still apply bug **-4** unset overrides (`disable-background-networking` passed as false or absent per existing test helpers) (FR-003, research R4).

- [x] T005 Record **median_013_mib** in `specs/013-optimizing-browsers/research.md` **Baseline Record (014)** from `specs/013-optimizing-browsers/research.md` post-change row **or** re-measure idle headless `about:blank` with phase-2 slice disabled (FR-006, SC-001).

**Checkpoint**: `go test ./internal/browser/... -run 'Phase2|Lightweight' -count=1` — phase-2 tests **fail** until US1.

---

#### Phase 3: User Story 1 - Lower idle RAM beyond spec 013 (Priority: P1) 🎯 MVP

**Goal**: Append `headlessPhase2LightweightOptions()` after 013 bundle when `headless && lightweight`; achieve measurable idle MiB reduction (FR-001, SC-001).

**Independent Test**: T002–T004 pass; idle median in Baseline Record shows ≥15% improvement vs 013 on reference host; default headless integration smoke still passes.

##### Implementation for User Story 1

- [x] T006 [US1] Add `headlessPhase2LightweightOptions()` in `internal/browser/chromedp.go` with net-new flags from [contracts/browser-allocator-phase2.md](./contracts/browser-allocator-phase2.md): `aggressive-cache-discard`, `disable-back-forward-cache`, `disable-domain-reliability` (FR-001).

- [x] T007 [US1] In `AllocatorOptions` in `internal/browser/chromedp.go`, append `headlessPhase2LightweightOptions()` **only** when `headless && lightweight`, immediately after `headlessLightweightOptions()`; do not append for headed or `!lightweight` (FR-001, data-model).

- [x] T008 [US1] Ensure **one** effective `disk-cache-size` on the command line: set `1048576` via phase-2 slice and remove or override 013 `5242880` so the final allocator args expose a single `disk-cache-size=1048576` (research R3).

- [x] T009 [US1] Merge phase-2 `disable-features` additions (`BackForwardCache`, `MediaRouter`, `AudioServiceOutOfProcess`) with existing casino `IsolateOrigins,site-per-process` and chromedp defaults without passing `enable-features=NetworkService,NetworkServiceInProcess` (research R3, bug **-4**).

- [x] T010 [P] [US1] Update `headless-chrome-flags.txt` with **SPEC 014** section listing phase-2 flags, replaced `disk-cache-size`, and note that headed/`--no-lightweight` omit 014 (FR-002, SC-004).

- [x] T011 [P] [US1] Re-run `tests/integration/five_headless_starts_test.go` and `tests/integration/headless_memory_smoke_test.go`; fix only phase-2 regressions (SC-005).

- [x] T012 [US1] Fill **median_014_mib** and **sc001_pass** in `specs/013-optimizing-browsers/research.md` **Baseline Record (014)** using [quickstart.md](./quickstart.md) §1 procedure; if &lt;15% vs 013, document shortfall and defer `js-flags` step-down per research R3 (SC-001 manual gate).

**Checkpoint**: T002, T006–T009 green; MVP = default headless start includes 013+014 slices.

---

#### Phase 4: User Story 2 - Automations stay reliable (Priority: P1)

**Goal**: No regressions on viewport, screenshot, Spribe guardrails, stand-in entry (FR-003, SC-003).

**Independent Test**: `go test ./tests/integration/ -run 'OneWin|Aviator|HeadlessViewport|Screenshot'` passes; `headlessUnset*` unchanged.

##### Implementation for User Story 2

- [x] T013 [US2] Audit `headlessUnsetBackgroundSuppression`, `headlessUnsetChromedpDefaults`, `headlessUnsetCanvasAndFonts` in `internal/browser/chromedp.go` after T007—confirm phase-2 did not reintroduce bug **-4** forbidden enables (FR-003, research R4).

- [x] T014 [P] [US2] Run `go test ./tests/integration/ -count=1 -timeout 30m -run 'OneWin|Aviator'`; fix allocator only if new failures attributable to phase-2 flags (SC-003).

- [x] T015 [P] [US2] Run `go test ./tests/integration/ -count=1 -run 'HeadlessViewport|Screenshot|StartLaunch|start_worker'`; fix only phase-2 regressions (SC-002, SC-003).

- [x] T016 [US2] If T014 passes, set `js-flags=--max-old-space-size=320` in phase-2 slice (replace 013 `384` in final args); update T003 expectation and `js_flags_final` in research **Baseline Record**; if T014 fails, keep `384` and note in research (research R3 gate).

**Checkpoint**: US2 green with phase-2 profile enabled.

---

#### Phase 5: User Story 3 - Operator visibility unchanged (Priority: P2)

**Goal**: `status`, NOTE, `--memory-limit`, `--threshold`, `--no-lightweight` behave exactly as 013 (FR-004).

**Independent Test**: Existing memory/status integration tests pass unchanged.

##### Implementation for User Story 3

- [x] T017 [P] [US3] Run `go test ./tests/integration/ -count=1 -run 'Memory|NOTE|Status|memory_flags|status_columns|NoteThreshold'`; no code changes unless regression from allocator (FR-004, FR-005).

- [x] T018 [US3] Add or extend test in `internal/browser/chromedp_test.go` that `AllocatorOptions(..., true, false)` omits **both** 013 `renderer-process-limit` **and** phase-2 keys (`aggressive-cache-discard`, etc.)—align with `TestAllocatorNoLightweightOmitsFullTier` (FR-001 acceptance scenario 4).

**Checkpoint**: US3 verified; no new CLI fields.

---

#### Phase 6: User Story 4 - Documented adopt/reject matrix (Priority: P2)

**Goal**: Operators can distinguish launch optimization vs limit warnings (FR-007, SC-004).

**Independent Test**: Help text and contracts readable; research R2–R4 match shipped code.

##### Implementation for User Story 4

- [x] T019 [P] [US4] Extend `Long` (and optionally `Short`) text on `newStartCmd()` in `internal/cli/start.go` to state that `--memory-limit` is a **status warning policy**, not a Chrome RSS cap, and that default headless includes phase-2 RAM flags on top of 013 (FR-007); reference [contracts/operator-memory-limits.md](./contracts/operator-memory-limits.md).

- [x] T020 [US4] Cross-check shipped flags in `internal/browser/chromedp.go` against `specs/013-optimizing-browsers/research.md` §R2–R3; fix any doc drift in `research.md` or `headless-chrome-flags.txt` (FR-002, SC-004).

**Checkpoint**: US4 docs match code.

---

#### Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Full suite and quickstart validation.

- [x] T021 Run `go test ./... -count=1` and fix any failures attributable to phase-2 (SC-002).

- [x] T022 [P] Execute validation scenarios in [quickstart.md](./quickstart.md) §2–§6; note results in PR or research baseline comment.

- [x] T023 Run `/speckit-converge` or manually verify spec FR-001–FR-008 against tree; open follow-up tasks in research if `disable-shared-workers` or `js-flags=250` needed (deferred items).

---

#### Dependencies & Execution Order

##### Phase Dependencies

- **Phase 1** → **Phase 2** → **Phase 3 (US1)** → **Phase 4 (US2)** → **Phase 5–6** can overlap after US2 gate → **Phase 7**

##### User Story Dependencies

| Story | Depends on | Notes |
|-------|------------|-------|
| US1 | Phase 2 | Core phase-2 allocator |
| US2 | US1 T007 | Stand-ins before `js-flags` 320 (T016) |
| US3 | US1 | Regression-only |
| US4 | US1 | Docs reference shipped flags |

##### Parallel Opportunities

- **Phase 2**: T002, T003, T004, T005 in parallel (different test sections / doc).
- **US1**: T010 ∥ T011 after T009.
- **US2**: T014 ∥ T015 after T013.
- **US3**: T017 parallel with US4 T019 once US2 green.

##### Parallel Example: User Story 1

```bash
### After T009 lands:
go test ./internal/browser/... -run Phase2 -count=1   # T002–T004
### In parallel:
### T010 headless-chrome-flags.txt
### T011 integration smoke + five headless
```

---

#### Implementation Strategy

##### MVP First (User Story 1 only)

1. Complete Phase 1–2 (red tests + 013 baseline).
2. Complete Phase 3 through T009 (flags without aggressive `js-flags` step-down).
3. Validate T002, integration smoke, five headless.
4. Measure T012; only then US2 T016 for 320 MiB heap.

##### Incremental Delivery

1. Phase-2 flags except V8 step → measure (may meet SC-001).
2. T016 V8 step-down if stand-ins pass.
3. US3–US4 polish without behavior change.

##### Suggested MVP scope

**MVP** = T001–T011 + T012 with `js-flags` still **384** if stand-ins not yet run; feature-complete requires US2 T014–T016 and Phase 7.

---

#### Task Summary

| Phase | Tasks | Story |
|-------|-------|-------|
| 1 Setup | T001 | — |
| 2 Foundational | T002–T005 | — |
| 3 US1 | T006–T012 | US1 |
| 4 US2 | T013–T016 | US2 |
| 5 US3 | T017–T018 | US3 |
| 6 US4 | T019–T020 | US4 |
| 7 Polish | T021–T023 | — |

**Total**: **23 tasks** — US1: 7, US2: 4, US3: 2, US4: 2; infrastructure/polish: 8.

**Format validation**: All tasks use `- [ ]`, sequential `T001`–`T023`, story labels on US phases, and explicit file paths.

---

#### Notes

- Do **not** duplicate 013 flags already in `headlessLightweightOptions()` (research §R2).
- Do **not** add bug **-4** forbidden enables (research §R4).
- SC-001 is manual in research, not CI, unless a reference job is added later (research R6).

#### Phase 8: Convergence

**Purpose**: Gaps found by `/speckit-converge` (2026-11-23) — complete before closing the feature.

- [x] T024 Move `disk-cache-size` and `js-flags` out of `headlessLightweightOptions()` into `headlessPhase2LightweightOptions()` in `internal/browser/chromedp.go` so default headless lightweight emits exactly one `--disk-cache-size=1048576` and one `--js-flags=--max-old-space-size=320` on the Chrome command line per plan T008 / FR-001 (partial)

- [x] T025 Add assertions in `internal/browser/chromedp_test.go` (`TestLightweightAllocatorTiers` or new helper) that headless lightweight allocator args contain at most one `disk-cache-size` and one `js-flags` entry after T024 (partial; plan: single winning value)

#### Phase 9: Convergence

**Purpose**: Gaps found by `/speckit-converge` (2026-11-23, pass 2). Baseline measurement remains **open T012** (do not duplicate).

- [x] T026 If `sc001_pass` is `no` after **T012**, set `js-flags=--max-old-space-size=250` in `internal/browser/chromedp.go` `headlessPhase2LightweightOptions`, update `internal/browser/chromedp_test.go` and `headless-chrome-flags.txt`, rerun `go test ./tests/integration/ -run 'OneWin|Aviator'`, remeasure using T012 procedure, and update Baseline Record (014) per SC-001 (partial; research R3)

- [x] T027 If SC-001 still fails after T026, adopt `disable-shared-workers=true` in `headlessPhase2LightweightOptions` with stand-in re-run, document in `specs/013-optimizing-browsers/research.md` §R3, and remeasure per T012 (partial; research R3 defer)

#### Phase 10: Convergence

**Purpose**: Gaps found by `/speckit-converge` (2026-11-23, pass 3). All T001–T027 checked; **SC-001 outcome `no`** on reference host.

- [x] T028 Re-measure **013-only** idle median on the reference host (temporary disable `headlessPhase2LightweightOptions()` append or `--no-lightweight` is wrong—need 013 bundle without 014; use git stash/swap or build flag) with the same 150-sample procedure and Chrome binary as the final 014 window; update `median_013_mib` and recompute `sc001_pass` in `specs/013-optimizing-browsers/research.md` Baseline Record (014) per SC-001 (partial)

- [x] T029 Add an **SC-001 outcome** subsection to `specs/013-optimizing-browsers/quickstart.md`: record that idle blank-page RSS did not improve ≥15% on the reference host; link Baseline Record; note stand-ins still pass and phase-2 may help non-idle workloads; no change to `--memory-limit` semantics per FR-007 (partial; SC-004)

- [x] T030 If `sc001_pass` remains `no` after T028, revert aggressive steps with no idle RSS win: set `js-flags=--max-old-space-size=320`, remove `disable-shared-workers` from `internal/browser/chromedp.go`, sync `internal/browser/chromedp_test.go`, `headless-chrome-flags.txt`, and `specs/013-optimizing-browsers/contracts/browser-allocator-phase2.md`, rerun `go test ./tests/integration/ -run 'OneWin|Aviator'`, and update `specs/013-optimizing-browsers/research.md` §R3 verdicts (partial; spec Assumptions follow-on / harm reduction)

## Amendment — formerly `specs/015-optimizing-browsers-3`

- **Formerly**: `specs/015-optimizing-browsers-3`
- **Folded**: 2026-12-01

---
description: "Task list for aggressive Chrome RAM reduction (015 phase 3)"
---

### Tasks: Aggressive Chrome RAM Reduction (Phase 3)

**Input**: Design documents from `specs/013-optimizing-browsers/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/browser-allocator-phase3.md](./contracts/browser-allocator-phase3.md), [contracts/operator-flag-matrix.md](./contracts/operator-flag-matrix.md), [quickstart.md](./quickstart.md); spec **014** implemented on tree.

**Tests**: Spec **FR-008**, **SC-002**, **SC-003** require default integration coverage and allocator regression tests; foundational red tests before US1 implementation.

**Organization**: User stories from [spec.md](./spec.md): **US1** + **US2** P1; **US3** + **US4** P2.

**Note**: `/speckit-tasks` invoked with `slug=optimizing-browsers-4`; active feature directory is **`013-optimizing-browsers`** per `.specify/feature.json`.

#### Format: `[ID] [P?] [Story] Description`

- **[P]**: Parallel when different files and no unfinished dependencies
- **[Story]**: US1–US4
- Exact file paths in every task

#### Path Conventions

- Allocator: `internal/browser/chromedp.go`, `internal/browser/chromedp_test.go`, `headless-chrome-flags.txt`
- Tests: `tests/integration/`
- Baseline: `specs/013-optimizing-browsers/research.md` **Baseline Record (015)**
- Comparison baseline: `specs/013-optimizing-browsers/research.md` **Baseline Record (014)** (`median_014_mib` ~1122.1 MiB shipped)
- Guardrails: `.specify/bugs/try-limit-of-app-config-exceeded/`, `headlessUnset*` in `internal/browser/chromedp.go`
- No registry/CLI schema changes ([data-model.md](./data-model.md))

---

#### Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm feature context and contracts before code changes.

- [x] T001 Confirm branch `013-optimizing-browsers`, feature dir `specs/013-optimizing-browsers/`, spec **014** phase-2 slice present in `internal/browser/chromedp.go`; read [contracts/browser-allocator-phase3.md](./contracts/browser-allocator-phase3.md), [contracts/operator-flag-matrix.md](./contracts/operator-flag-matrix.md), [research.md](./research.md) §R2–R4, and `headlessPhase2LightweightOptions()` wiring in `internal/browser/chromedp.go`.

---

#### Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Red allocator tests, Chrome adopt smoke, baseline inputs. Blocks US1 until tests exist and fail.

**⚠️ CRITICAL**: Do not land phase-3 flags until T002–T005 are written and fail on current code.

- [x] T002 [P] Add `TestHeadlessPhase3AllocatorFlags` in `internal/browser/chromedp_test.go`: for `AllocatorOptions(dir, true, true)` assert adopted phase-3 keys per [contracts/browser-allocator-phase3.md](./contracts/browser-allocator-phase3.md) (`memory-pressure-off=true` when adopt set non-empty); assert 013+014 keys still present; assert `headless && !lightweight` and `headed && lightweight` omit phase-3 keys (FR-001, FR-002).

- [x] T003 [P] Add `TestHeadlessPhase3ForbiddenFlags` in `internal/browser/chromedp_test.go`: default headless lightweight args MUST NOT contain operator **reject** flags (`disable-gpu`, `disable-webgl`, `disable-3d-apis`, `single-process`, `disable-background-networking=true`, aggressive `js-flags` substrings `expose-gc`, `optimize-for-size`, `flush-bytecode`, `gc-global`); MUST still include `enable-webgl` and `use-angle=swiftshader`; bug **-4** unset policy unchanged (FR-003, FR-004, FR-005, research R4).

- [x] T004 [P] Extend `TestLightweightAllocatorTiers` or `TestAllocatorNoLightweightOmitsFullTier` in `internal/browser/chromedp_test.go`: `AllocatorOptions(..., true, false)` omits 013, 014, **and** phase-3 keys; headed lightweight omits all headless RAM slices (data-model, FR-002).

- [x] T005 [P] Smoke Chrome on reference binary: launch once with `--memory-pressure-off=true` (plus minimal headless args); if Chrome exits non-zero or ignores switch, record **empty adopt set** in `specs/013-optimizing-browsers/research.md` §R2 row for `memory-pressure-off` and update [contracts/browser-allocator-phase3.md](./contracts/browser-allocator-phase3.md) accordingly (plan Phase A).

- [x] T006 Copy **median_014_mib** (1122.1 or same-day re-measure) into `specs/013-optimizing-browsers/research.md` **Baseline Record (015)** before phase-3 measurement (FR-006, SC-001).

**Checkpoint**: `go test ./internal/browser/... -run 'Phase3|Lightweight' -count=1` — phase-3 tests **fail** until US1.

---

#### Phase 3: User Story 1 - Evaluate and adopt safe RAM flags (Priority: P1) 🎯 MVP

**Goal**: Append `headlessPhase3LightweightOptions()` after 014 bundle when `headless && lightweight`; only **adopt** rows from operator matrix (expected: `memory-pressure-off`).

**Independent Test**: T002–T004 pass; [contracts/operator-flag-matrix.md](./contracts/operator-flag-matrix.md) matches shipped args; idle median recorded vs 014 in Baseline Record (015).

##### Implementation for User Story 1

- [x] T007 [US1] Add `headlessPhase3LightweightOptions()` in `internal/browser/chromedp.go` returning adopt flags from T005 (default: `chromedp.Flag("memory-pressure-off", true)` only); return empty slice if adopt set empty (FR-001, contracts).

- [x] T008 [US1] In `AllocatorOptions` in `internal/browser/chromedp.go`, append `headlessPhase3LightweightOptions()` **only** when `headless && lightweight`, immediately after `headlessPhase2LightweightOptions()`; do not append for headed or `!lightweight` (FR-002, data-model).

- [x] T009 [US1] Ensure no duplicate Chrome keys across 013/014/015 slices (do not re-add skip rows: `process-per-site`, `disable-application-cache`, `v8-cache-options=none`) (FR-001, research R3).

- [x] T010 [P] [US1] Update `headless-chrome-flags.txt` with **SPEC 015** section listing phase-3 adopt flag(s), reject/skip summary, and note headed/`--no-lightweight` omit 015 (SC-004).

- [x] T011 [P] [US1] Run `tests/integration/five_headless_starts_test.go` and `tests/integration/headless_memory_smoke_test.go`; fix only phase-3 regressions (SC-002).

- [x] T012 [US1] Measure idle headless `about:blank` per [quickstart.md](./quickstart.md) §1; fill **median_015_mib** and **sc001_pass** in `specs/013-optimizing-browsers/research.md` **Baseline Record (015)** (≥15% lower than **median_014_mib** or `no` with matrix rationale per research R5) (FR-006, SC-001).

**Checkpoint**: T002, T007–T009 green; MVP = default headless start includes 013+014+015 adopt slice when non-empty.

---

#### Phase 4: User Story 2 - Automations must not regress (Priority: P1)

**Goal**: Stand-ins and Spribe guardrails unchanged with phase-3 adoptions only (FR-003, SC-003).

**Independent Test**: `go test ./tests/integration/ -run 'OneWin|Aviator|HeadlessViewport|Screenshot'` passes; `headlessUnset*` unchanged.

##### Implementation for User Story 2

- [x] T013 [US2] Audit `headlessUnsetBackgroundSuppression`, `headlessUnsetChromedpDefaults`, `headlessUnsetCanvasAndFonts` in `internal/browser/chromedp.go` after T008—confirm phase-3 did not reintroduce bug **-4** forbidden enables (FR-003, research R4).

- [x] T014 [P] [US2] Run `go test ./tests/integration/ -count=1 -timeout 30m -run 'OneWin|Aviator'`; if failure attributable to phase-3, remove adopt flag(s) from `headlessPhase3LightweightOptions()` in `internal/browser/chromedp.go`, sync tests and `headless-chrome-flags.txt`, document in `specs/013-optimizing-browsers/research.md` §R2 (SC-003, spec Edge Cases partial adoption).

- [x] T015 [P] [US2] Run `go test ./tests/integration/ -count=1 -run 'HeadlessViewport|Screenshot|StartLaunch|start_worker'`; fix only phase-3 regressions (SC-002, SC-003).

**Checkpoint**: US2 green with phase-3 profile enabled (or documented empty adopt after stand-in failure).

---

#### Phase 5: User Story 3 - Operator visibility unchanged (Priority: P2)

**Goal**: `status`, NOTE, `--memory-limit`, `--threshold`, `--no-lightweight` behave exactly as 013/014 (FR-007).

**Independent Test**: Existing memory/status integration tests pass unchanged.

##### Implementation for User Story 3

- [x] T016 [P] [US3] Run `go test ./tests/integration/ -count=1 -run 'Memory|NOTE|Status|memory_flags|status_columns|NoteThreshold'`; no code changes unless regression from allocator (FR-007).

- [x] T017 [US3] Assert in `internal/browser/chromedp_test.go` that `AllocatorOptions(..., true, false)` omits phase-3 keys alongside 013/014 (extend T004 or dedicated test) (spec US3 acceptance scenario 4).

**Checkpoint**: US3 verified; no new CLI fields.

---

#### Phase 6: User Story 4 - Transparent outcomes when RAM does not drop (Priority: P2)

**Goal**: Operators see adopt/reject/skip matrix, shipped deltas, and baseline vs 014 (FR-001, SC-004, SC-001 alt).

**Independent Test**: `research.md`, contracts, and `headless-chrome-flags.txt` agree with `internal/browser/chromedp.go`.

##### Implementation for User Story 4

- [x] T018 [P] [US4] Set `phase3_adopted` column in `specs/013-optimizing-browsers/research.md` **Baseline Record (015)** to final shipped adopt list (may be empty) (FR-001).

- [x] T019 [US4] Cross-check shipped flags in `internal/browser/chromedp.go` against `specs/013-optimizing-browsers/research.md` §R2 and [contracts/operator-flag-matrix.md](./contracts/operator-flag-matrix.md); fix doc drift in `research.md` or `headless-chrome-flags.txt` (SC-004).

- [x] T020 [P] [US4] Add **SC-001 outcome** subsection to `specs/013-optimizing-browsers/quickstart.md` after T012: median vs 014, `sc001_pass`, link Baseline Record; note `--memory-limit` remains warning-only (mirror `specs/013-optimizing-browsers/quickstart.md` pattern) (SC-001, FR-007).

**Checkpoint**: US4 docs match code and measured outcome.

---

#### Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Full suite and quickstart validation.

- [x] T021 Run `go test ./... -count=1` and fix any failures attributable to phase-3 (SC-002).

- [x] T022 [P] Execute validation scenarios in [quickstart.md](./quickstart.md) §2–§6; note results in research baseline comment or PR.

- [x] T023 Run `/speckit-converge` or manually verify spec FR-001–FR-008 against tree; file follow-up spec if experimental operator bundle needs opt-in CLI (out of scope for 015).

---

#### Dependencies & Execution Order

##### Phase Dependencies

- **Phase 1** → **Phase 2** → **Phase 3 (US1)** → **Phase 4 (US2)** → **Phase 5–6** can overlap after US2 gate → **Phase 7**

##### User Story Dependencies

| Story | Depends on | Notes |
|-------|------------|-------|
| US1 | Phase 2 | Core phase-3 allocator + baseline |
| US2 | US1 T008 | Stand-ins before declaring adopt final |
| US3 | US1 | Regression-only |
| US4 | US1 T012 | Docs need measured medians |

##### Parallel Opportunities

- **Phase 2**: T002, T003, T004, T005, T006 in parallel (tests vs smoke vs doc).
- **US1**: T010 ∥ T011 after T009.
- **US2**: T014 ∥ T015 after T013.
- **US3**: T016 parallel with US4 T018–T020 once US2 green.

##### Parallel Example: User Story 1

```bash
### After T009 lands:
go test ./internal/browser/... -run Phase3 -count=1
### In parallel:
### T010 headless-chrome-flags.txt
### T011 integration smoke
```

---

#### Implementation Strategy

##### MVP First (User Story 1 only)

1. Complete Phase 1–2 (red tests + Chrome smoke + 014 baseline copy).
2. Complete Phase 3 through T009 (allocator + docs).
3. Validate T002–T004, integration smoke (T011).
4. Measure T012; only then lock US2 stand-ins.

##### Incremental Delivery

1. Ship `memory-pressure-off` only if T005 + T014 pass.
2. If stand-ins fail, ship **empty** phase-3 slice and document in research (valid SC-001 alt).
3. US3–US4 polish without behavior change.

##### Suggested MVP scope

**MVP** = T001–T011 with adopt set as proven by T005/T014; feature-complete requires US2–US4 and Phase 7.

---

#### Task Summary

| Phase | Tasks | Story |
|-------|-------|-------|
| 1 Setup | T001 | — |
| 2 Foundational | T002–T006 | — |
| 3 US1 | T007–T012 | US1 |
| 4 US2 | T013–T015 | US2 |
| 5 US3 | T016–T017 | US3 |
| 6 US4 | T018–T020 | US4 |
| 7 Polish | T021–T023 | — |

**Total**: **23 tasks** — US1: 6, US2: 3, US3: 2, US4: 3; infrastructure/polish: 9.

**Format validation**: All tasks use `- [x]`, sequential `T001`–`T023`, story labels on US phases, and explicit file paths.

---

#### Notes

- Do **not** ship operator **reject** flags on default profile (FR-003–FR-005).
- Do **not** duplicate 013/014 flags (research §R2 skip rows).
- SC-001 is manual in **Baseline Record (015)**, not CI (research R6).
- Reject GPU/WebGL/background-networking/single-process/full js bundle even if idle RSS unchanged (compatibility policy).

## Amendment — formerly `specs/016-optimizing-browsers-experimental`

- **Formerly**: `specs/016-optimizing-browsers-experimental`
- **Folded**: 2026-12-01

---
description: "Task list for aggressive RAM experiment on default headless (016)"
---

### Tasks: Aggressive RAM Experiment (Default Headless)

**Input**: Design documents from `specs/013-optimizing-browsers/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/browser-allocator-experimental.md](./contracts/browser-allocator-experimental.md), [contracts/no-lightweight-neutral.md](./contracts/no-lightweight-neutral.md), [quickstart.md](./quickstart.md); specs **013–015** implemented.

**Tests**: **FR-007**, **SC-004**, **SC-005** require allocator regression and stand-in/integration coverage; foundational red tests before US1 implementation.

**Organization**: User stories from [spec.md](./spec.md): **US1–US4** are all **P1**.

#### Format: `[ID] [P?] [Story] Description`

- **[P]**: Parallel when different files and no unfinished dependencies
- **[Story]**: US1–US4
- Exact file paths in every task

#### Path Conventions

- Allocator: `internal/browser/chromedp.go`, `internal/browser/chromedp_test.go`, `headless-chrome-flags.txt`, `lightweight-profile-flags.txt`
- CLI help: `internal/cli/start.go`
- Tests: `tests/integration/`
- Baseline: `specs/013-optimizing-browsers/research.md` **Baseline Record (016)**; **median_015_mib** from [015 research](./research.md)
- Guardrails: bug **-4** unset slices in `internal/browser/chromedp.go`; no `disable-background-networking=true` on any headless path

---

#### Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm feature context and contracts before code changes.

- [x] T001 Confirm branch `013-optimizing-browsers`, feature dir `specs/013-optimizing-browsers/`, specs **015** on tree; read [contracts/browser-allocator-experimental.md](./contracts/browser-allocator-experimental.md), [contracts/no-lightweight-neutral.md](./contracts/no-lightweight-neutral.md), [research.md](./research.md) §R1–R3, and current `AllocatorOptions` in `internal/browser/chromedp.go`.

---

#### Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Red allocator tests, Chrome smoke, baseline import. Blocks US1 until tests exist and fail.

**⚠️ CRITICAL**: Do not land experimental slice until T002–T005 are written and fail on current code.

- [x] T002 [P] Add `TestHeadlessExperimentalAllocatorFlags` in `internal/browser/chromedp_test.go`: for `AllocatorOptions(dir, true, true)` assert all six experiment switches per [contracts/browser-allocator-experimental.md](./contracts/browser-allocator-experimental.md); assert `js-flags` contains `--max-old-space-size=128`, `expose-gc`, `optimize-for-size`, `flush-bytecode`, `gc-global`; assert headed `(false, true)` and opt-out `(true, false)` omit experiment keys (**SC-002**).

- [x] T003 [P] Add `TestHeadlessExperimentalForbiddenFlags` in `internal/browser/chromedp_test.go`: default headless lightweight MUST NOT contain `enable-webgl`, `use-angle=swiftshader`; MUST have at most one `js-flags`; MUST NOT pass `disable-background-networking=true`; experiment path must still honor bug **-4** unset list from `TestHeadlessPhase2ForbiddenFlags` (research R1, contract).

- [x] T004 [P] Add or extend `TestNoLightweightOmitsExperimentalAndLightweightTiers` in `internal/browser/chromedp_test.go`: `AllocatorOptions(..., true, false)` and `(..., false, false)` omit experiment six flags and 013/014/015 keys (`renderer-process-limit`, `aggressive-cache-discard`, `memory-pressure-off`, etc.) per [contracts/no-lightweight-neutral.md](./contracts/no-lightweight-neutral.md) (**SC-001**, **FR-001**).

- [x] T005 [P] Smoke Chrome on reference binary with experiment six-switch subset (minimal headless argv); record accept/ignore in `specs/013-optimizing-browsers/research.md` §R3 (plan Phase A).

- [x] T006 Copy **median_015_mib** into `specs/013-optimizing-browsers/research.md` **Baseline Record (016)** from [015 research](./research.md) before post-change measurement (**FR-006**).

**Checkpoint**: `go test ./internal/browser/... -run 'Experimental|NoLightweight' -count=1` — experimental tests **fail** until US1.

---

#### Phase 3: User Story 1 - Default headless tries rejected RAM flags (Priority: P1) 🎯 MVP

**Goal**: Default `start --headless` applies experiment flag set on top of 013/014/015 with R1 overrides (**FR-003**).

**Independent Test**: T002–T004 pass; default headless argv matches contract.

##### Implementation for User Story 1

- [x] T007 [US1] Add `headlessExperimentalLightweightOptions()` in `internal/browser/chromedp.go` with the six switches from [spec.md](./spec.md) Input (**FR-003**).

- [x] T008 [US1] In `AllocatorOptions` in `internal/browser/chromedp.go`, append `headlessExperimentalLightweightOptions()` when `headless && lightweight`, after `headlessPhase3LightweightOptions()`; never append when `!lightweight` (**FR-003**, data-model).

- [x] T009 [US1] When `headless && lightweight`, omit `enable-webgl` and `use-angle=swiftshader` from headless base options; when `headless && !lightweight`, keep pre-016 headless WebGL path unchanged per research R2 (**FR-001** vs default experiment path).

- [x] T010 [US1] Ensure exactly one effective `js-flags` on default headless lightweight: suppress `js-flags=--max-old-space-size=320` from `headlessPhase2LightweightOptions()` when experimental slice is active (research R1, contract).

- [x] T011 [P] [US1] Update `headless-chrome-flags.txt` with **SPEC 016** section; update `lightweight-profile-flags.txt` at repo root to reflect post-016 default headless argv (**SC-002**).

**Checkpoint**: T002–T004 green; MVP = default headless includes experiment bundle.

---

#### Phase 4: User Story 2 - Measure whether RAM actually drops (Priority: P1)

**Goal**: Record **median_016_default_mib** vs **median_015_mib** (**FR-006**, **SC-003**).

**Independent Test**: Baseline Record (016) filled per [quickstart.md](./quickstart.md) §1.

##### Implementation for User Story 2

- [x] T012 [US2] Measure idle headless `about:blank` for default `start --headless` (150 samples, 30s warmup); fill **median_016_default_mib** and **ram_improvement_pct** in `specs/013-optimizing-browsers/research.md` **Baseline Record (016)**; document if &lt;10% vs 015 (spec US2).

- [x] T013 [P] [US2] Optional control: measure `start --headless --no-lightweight`; record **median_016_no_lightweight_control_mib** with label `performance_flags=none` in same Baseline Record (research R4).

**Checkpoint**: US2 artifact complete.

---

#### Phase 5: User Story 3 - Game and stand-in compatibility (Priority: P1)

**Goal**: Stand-ins on default headless; rollback narrative if fail (**FR-007**, **SC-004**, research R5).

**Independent Test**: `go test ./tests/integration/ -run 'OneWin|Aviator'` outcome recorded in Baseline Record.

##### Implementation for User Story 3

- [x] T014 [US3] Audit `headlessUnsetBackgroundSuppression`, `headlessUnsetChromedpDefaults`, `headlessUnsetCanvasAndFonts` in `internal/browser/chromedp.go` after T008—confirm experiment did not add `disable-background-networking=true` or other bug **-4** forbidden enables.

- [x] T015 [P] [US3] Run `go test ./tests/integration/ -count=1 -timeout 30m -run 'OneWin|Aviator'`; set **standins_pass** and **rollback_recommended** in `specs/013-optimizing-browsers/research.md` **Baseline Record (016)**; if fail, append rollback steps to research §R5 (revert experimental slice, restore WebGL on default headless lightweight).

- [x] T016 [P] [US3] Run `go test ./tests/integration/ -count=1 -run 'HeadlessViewport|Screenshot|StartLaunch|five_headless|headless_memory'`; fix only 016 regressions (**SC-005**).

**Checkpoint**: US3 recorded; feature complete only if rollback path documented when stand-ins fail.

---

#### Phase 6: User Story 4 - `--no-lightweight` performance-neutral (Priority: P1)

**Goal**: Help text and tests prove opt-out skips all RAM tuning (**FR-001**, **FR-008**, **SC-006**).

**Independent Test**: T004 passes; `supervisor start --help` matches FR-008.

##### Implementation for User Story 4

- [x] T017 [US4] Update `Long` (and flag help if needed) on `newStartCmd()` in `internal/cli/start.go`: default headless uses aggressive RAM switches (compatibility risk); `--no-lightweight` skips **all** lightweight and RAM tuning including experiment; `--memory-limit` is NOTE-only (**FR-008**, **SC-006**).

- [x] T018 [US4] Cross-check shipped argv in `internal/browser/chromedp.go` against [contracts/browser-allocator-experimental.md](./contracts/browser-allocator-experimental.md) and [contracts/no-lightweight-neutral.md](./contracts/no-lightweight-neutral.md); fix drift in `research.md` or `headless-chrome-flags.txt`.

**Checkpoint**: US4 docs and help match code.

---

#### Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Full suite and quickstart validation.

- [x] T019 Run `go test ./... -count=1` and fix failures attributable to 016 (**SC-005**).

- [x] T020 [P] Execute [quickstart.md](./quickstart.md) §2–§6; note results in Baseline Record or PR comment.

- [x] T021 Run `/speckit-converge` or manually verify **FR-001–FR-008** against tree; open follow-up spec for 015 rollback if stand-ins fail and research R5 rollback is executed.

---

#### Dependencies & Execution Order

##### Phase Dependencies

- **Phase 1** → **Phase 2** → **Phase 3 (US1)** → **Phase 4 (US2)** ∧ **Phase 5 (US3)** after US1 → **Phase 6 (US4)** → **Phase 7**

##### User Story Dependencies

| Story | Depends on | Notes |
|-------|------------|-------|
| US1 | Phase 2 | Allocator core |
| US2 | US1 T008 | Measurement needs shipped profile |
| US3 | US1 T008 | Stand-ins on default headless |
| US4 | US1 | Help describes shipped behavior |

##### Parallel Opportunities

- **Phase 2**: T002–T006 in parallel.
- **US1**: T011 after T010.
- **US2**: T013 ∥ T012 after T012 starts (different arms).
- **US3**: T015 ∥ T016 after T014.
- **US4**: T017 ∥ T018 after US1 green.

##### Parallel Example: User Story 1

```bash
go test ./internal/browser/... -run Experimental -count=1
### In parallel after T010:
### T011 headless-chrome-flags.txt + lightweight-profile-flags.txt
```

---

#### Implementation Strategy

##### MVP First (User Story 1 only)

1. Phase 1–2 (red tests + median_015 copy).
2. Phase 3 through T010.
3. `go test ./internal/browser/... -run 'Experimental|NoLightweight'`.
4. Then US2 measurement and US3 stand-ins before declaring merge-ready.

##### Incremental Delivery

1. Ship allocator + unit tests (US1).
2. Measure RAM (US2) and stand-ins (US3); rollback per R5 if needed.
3. Help + doc polish (US4).

##### Suggested MVP scope

**MVP** = T001–T011 + T014 + T016 (non-game integration); **merge-ready** requires T015 stand-ins + T012 + T017–T021.

---

#### Task Summary

| Phase | Tasks | Story |
|-------|-------|-------|
| 1 Setup | T001 | — |
| 2 Foundational | T002–T006 | — |
| 3 US1 | T007–T011 | US1 |
| 4 US2 | T012–T013 | US2 |
| 5 US3 | T014–T016 | US3 |
| 6 US4 | T017–T018 | US4 |
| 7 Polish | T019–T021 | — |

**Total**: **21 tasks** — US1: 5, US2: 2, US3: 3, US4: 2; infrastructure/polish: 9.

**Format validation**: All tasks use `- [x]`, sequential `T001`–`T021`, story labels on US phases, and explicit file paths.

---

#### Notes

- Do **not** add a new CLI flag or registry field (**FR-004**).
- Do **not** put experiment flags on `--no-lightweight` (**FR-001**).
- Do **not** enable `disable-background-networking` on any headless path.
- Default headless **changes** production profile; stand-ins (**T015**) gate completion per plan Constitution **V**.

#### Phase 8: Convergence

- [x] T022 Amend `specs/013-optimizing-browsers/spec.md` Input, **FR-003**, **SC-002**, and US1 AC1 to document Chrome-version conditional omission of `single-process` (shipped off on Chrome 157 per research §R3) so spec matches allocator and `TestHeadlessExperimentalAllocatorFlags` per **FR-003** (`contradicts`)
- [x] T023 Measure idle `about:blank` for `supervisor start --headless --no-lightweight` (same R4 procedure); set **median_016_no_lightweight_control_mib** with `performance_flags=none` in `specs/013-optimizing-browsers/research.md` Baseline Record (016) per **FR-006** / T013 (`partial`)
- [x] T024 Add `## SC-003 outcome` to `specs/013-optimizing-browsers/quickstart.md` (015-style): medians, ~2.9% RAM shortfall vs 015, five-flag effective argv, stand-in pass; link Baseline Record per **SC-003** and US2 AC1 (`partial`)
- [x] T025 Update `specs/013-optimizing-browsers/contracts/browser-allocator-experimental.md` Verification to require five shipped experiment flags and assert `single-process` absent on Chrome 157 (align with tests, not stale “six present”) per plan contract (`partial`)
- [x] T026 Per US2 AC2, when **median_016_default_mib** is not ≥10% below 015, add an explicit follow-up plan in `specs/013-optimizing-browsers/research.md` §R5 (revert experimental slice → 015-only default) **or** document a dated retention decision why default keeps 016 despite RAM shortfall and passing stand-ins (`partial`)
- [x] T027 Fix `specs/013-optimizing-browsers/quickstart.md` §2 allocator regression text (“six flags”) to match effective shipped set after T022/T025 per **SC-002** (`partial`)

## Amendment — formerly `specs/017-optimizing-browsers-4`

- **Formerly**: `specs/017-optimizing-browsers-4`
- **Folded**: 2026-12-01

---
description: "Task list for headless shell, phase-4 flags, ephemeral profiles (017)"
---

### Tasks: Headless Shell and Performance Flags (Phase 4)

**Input**: Design documents from `specs/013-optimizing-browsers/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/](./contracts/), [quickstart.md](./quickstart.md); specs **013–015** implemented; **016** may be on tree to remove.

**Tests**: **SC-003**–**SC-007** and constitution delivery rules require allocator regression, headless-shell preflight, ephemeral profile integration, and stand-in coverage; foundational red tests before reversions and new slices.

**Organization**: User stories from [spec.md](./spec.md): **US1–US4** are **P1**; **US5** is **P2**. Phase numbers **3–7** follow dependency order, not numeric story IDs (e.g. **Phase 5 = US4**, **Phase 6 = US3**).

#### Format: `[ID] [P?] [Story] Description`

- **[P]**: Parallel when different files and no unfinished dependencies
- **[Story]**: US1–US5
- Exact file paths in every task

#### Path Conventions

- Allocator: `internal/browser/chromedp.go`, `internal/browser/chromedp_test.go`, `internal/browser/executable.go`, `internal/browser/executable_test.go`
- Shell: `scripts/fetch-chrome-headless-shell.sh`, `bin/chrome-headless-shell` (gitignored)
- CLI: `internal/cli/start.go`
- Worker / stop: `internal/worker/run.go`, `internal/cli/stop.go`, `internal/registry/reconcile.go`
- Integration: `tests/integration/`
- Docs: `headless-chrome-flags.txt`, `lightweight-profile-flags.txt`
- Baseline: `specs/013-optimizing-browsers/research.md` **Baseline Record (017)**; **median_015_mib** from [015 research](./research.md)

---

#### Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm feature context and contracts.

- [x] T001 Confirm branch `013-optimizing-browsers`, feature dir `specs/013-optimizing-browsers/`, read [contracts/headless-shell-binary.md](./contracts/headless-shell-binary.md), [contracts/browser-allocator-phase4.md](./contracts/browser-allocator-phase4.md), [contracts/ephemeral-profile.md](./contracts/ephemeral-profile.md), [contracts/operator-flag-matrix.md](./contracts/operator-flag-matrix.md), and current `internal/browser/chromedp.go` (016 experimental slice if present).

---

#### Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Provision headless shell, import baseline, red tests. Blocks all user stories until complete.

**⚠️ CRITICAL**: Do not remove 016 or add phase-4 until T004–T008, T032–T033 exist and fail appropriately on current tree. Do **not** delete `TestHeadlessExperimental*` until **T010** (US1 revert).

- [x] T002 [P] Add `scripts/fetch-chrome-headless-shell.sh` per [research.md](./research.md) R4; pin **157.0.8103.78** chrome-headless-shell-linux64; extract to `bin/chrome-headless-shell`; append `bin/chrome-headless-shell` to `.gitignore` (**FR-005**).

- [x] T003 Run `scripts/fetch-chrome-headless-shell.sh` on reference host; record pinned version in `specs/013-optimizing-browsers/research.md` Baseline Record (017) **headless_shell_version** (blocking for local implement).

- [x] T004 [P] Copy **median_015_mib** into `specs/013-optimizing-browsers/research.md` **Baseline Record (017)** from [015 research](./research.md) (**FR-008**).

- [x] T005 [P] Add `TestHeadlessPhase4AllocatorFlags` in `internal/browser/chromedp_test.go` **alongside** existing 016 tests (remove 016 tests only in **T010**); assert adopt flags from [contracts/operator-flag-matrix.md](./contracts/operator-flag-matrix.md) and **no** 016 experiment keys (`disable-gpu`/`disable-webgl` wholesale, 128 js bundle); assert `enable-webgl` present on default headless lightweight (**FR-011**, **US1**).

- [x] T006 [P] Add `TestHeadlessPhase4ForbiddenFlags` and `TestNoLightweightOmitsPhase4Tiers` in `internal/browser/chromedp_test.go`: no `disable-background-networking=true`; no default `no-sandbox`, `single-process`, `no-zygote` unless matrix marks adopt; `AllocatorOptions(..., true, false)` omits phase-4 keys and 013/014/015 RAM tiers (**FR-002**, **FR-003**, **FR-004**, US1 AC4).

- [x] T007 [P] Add `TestHeadlessShellExecPath` in `internal/browser/executable_test.go`: `AllocatorOptions` with `headless` uses bundled shell path from `HeadlessShellPath()` in `internal/browser/executable.go` when file exists (**SC-002**).

- [x] T008 [P] Add `TestHeadlessIgnoresChromePath` in `tests/integration/headless_shell_binary_test.go`: with `CHROME_PATH=/usr/bin/google-chrome`, headless start uses `chrome-headless-shell` in process command line or allocator smoke (**FR-007**, **SC-002**).

- [x] T009 [P] Add `TestProfileRemovedAfterStop` in `tests/integration/profile_ephemeral_test.go`: start headless → profile dir exists while `running` → `stop` → directory absent (**SC-006**, [contracts/ephemeral-profile.md](./contracts/ephemeral-profile.md)).

- [x] T032 [P] Add `TestProfileUniquePerInstance` in `tests/integration/profile_ephemeral_test.go`: two sequential headless start/stop cycles; second `profile_dir` MUST differ from first (**FR-012**).

- [x] T033 [P] Add `tests/integration/headless_shell_require.go` helper: skip or fail fast when `bin/chrome-headless-shell` missing; use in headless integration tests; document in `README.md` Development and [quickstart.md](./quickstart.md) Prerequisites (**R8**, research R8).

**Checkpoint**: `go test ./internal/browser/... -run 'Phase4|HeadlessShell' -count=1` and new integration tests **fail** until US1–US2–US4 land; run **T003** before headless integration.

---

#### Phase 3: User Story 1 - Adopt safe performance flags on 015 baseline (Priority: P1) 🎯 MVP

**Goal**: Revert **016**; restore **015** profile; append phase-4 adopt slice only (**FR-001**, **FR-002**, **FR-011**).

**Independent Test**: T005–T006 pass; argv matches [contracts/browser-allocator-phase4.md](./contracts/browser-allocator-phase4.md).

##### Implementation for User Story 1

- [x] T010 [US1] Remove `headlessExperimentalLightweightOptions()` and its call from `internal/browser/chromedp.go`; remove obsolete `TestHeadlessExperimental*` from `internal/browser/chromedp_test.go`; restore `enable-webgl` + `use-angle=swiftshader` when `headless && lightweight`; restore phase-2 `js-flags=--max-old-space-size=320` in `headlessPhase2LightweightOptions()` (**FR-011**).

- [x] T011 [US1] Finalize adopt list in `specs/013-optimizing-browsers/contracts/operator-flag-matrix.md` and `specs/013-optimizing-browsers/research.md` R2 after Chrome headless-shell smoke on candidate flags (**FR-001**).

- [x] T012 [US1] Implement `headlessPhase4LightweightOptions()` in `internal/browser/chromedp.go` with **adopt** switches only; merge extra `disable-features` tokens via `casinoDisableFeatures` or dedicated flags without breaking IsolateOrigins merge; note FR-014 adopts in [contracts/operator-flag-matrix.md](./contracts/operator-flag-matrix.md) and research R2 (**FR-002**, **FR-014**).

- [x] T013 [US1] Append `headlessPhase4LightweightOptions()` in `AllocatorOptions` when `headless && lightweight`, after `headlessPhase3LightweightOptions()`; never when `!lightweight` ([data-model.md](./data-model.md)).

- [x] T014 [P] [US1] Update `headless-chrome-flags.txt` **SPEC 017** section and `lightweight-profile-flags.txt` for post-017 default headless argv (015 + phase-4; no 016) (**SC-005**).

**Checkpoint**: US1 allocator tests green; default headless matches 015 + adopts.

---

#### Phase 4: User Story 2 - Default headless uses chrome-headless-shell (Priority: P1)

**Goal**: Bundled shell only for headless; ignore `CHROME_PATH` for full Chrome (**FR-006**, **FR-007**).

**Independent Test**: T007–T008 pass; missing bundle fails preflight.

##### Implementation for User Story 2

- [x] T015 [US2] Add `HeadlessShellPath()` and headed `Executable()` in `internal/browser/executable.go` only (move from `chromedp.go` if duplicated); resolve repo `bin/chrome-headless-shell`, validate executable (**FR-005**, [contracts/headless-shell-binary.md](./contracts/headless-shell-binary.md)).

- [x] T016 [US2] In `AllocatorOptions`, set `chromedp.ExecPath` from `HeadlessShellPath()` when `headless`; headed keeps `Executable()` + `CHROME_PATH` behavior (**FR-006**).

- [x] T017 [US2] In `internal/cli/start.go` headless preflight: require bundled shell; error if missing with fetch script hint; if `CHROME_PATH` set, log stderr that headless ignores it for binary selection (**FR-007**, **SC-005**).

- [x] T018 [P] [US2] Add integration test in `tests/integration/start_launch_failure_test.go` (or extend): missing `bin/chrome-headless-shell` → start headless fails, no instance ID (**SC-004**).

**Checkpoint**: US2 tests green; headed start still uses full Chrome path.

---

#### Phase 5: User Story 4 - Ephemeral browser profile (Priority: P1) *(spec US4; after US2 for working headless starts)*

**Goal**: Verify and document profile teardown (**FR-012**, **FR-013**, **SC-006**, **SC-007**).

**Independent Test**: T009, T032 pass; 10-cycle test pass.

##### Implementation for User Story 4

- [x] T019 [US4] Audit `internal/worker/run.go`, `internal/cli/stop.go`, `internal/cli/start.go` rollback, and `internal/registry/reconcile.go` for `browser.RemoveProfile` on all paths in [contracts/ephemeral-profile.md](./contracts/ephemeral-profile.md); add missing calls if any (**FR-013**).

- [x] T020 [P] [US4] Extend `tests/integration/profile_ephemeral_test.go`: **N=10** consecutive headless start/stop; assert zero leftover profile dirs when status empty (**SC-007**).

**Checkpoint**: US4 integration tests green.

---

#### Phase 6: User Story 3 - Games and stand-ins keep working (Priority: P1) *(spec US3)*

**Goal**: Stand-ins on headless shell + phase-4 profile (**FR-009**, **SC-003**).

**Independent Test**: `go test ./tests/integration/ -run 'OneWin|Aviator'`.

##### Implementation for User Story 3

- [x] T021 [US3] Audit `headlessUnsetBackgroundSuppression` and related unset slices in `internal/browser/chromedp.go` after T012 — confirm phase-4 did not enable `disable-background-networking=true` (**FR-003**).

- [x] T022 [P] [US3] Run `go test ./tests/integration/ -count=1 -timeout 30m -run 'OneWin|Aviator'`; set **standins_pass** in `specs/013-optimizing-browsers/research.md` Baseline Record (017); if fail, update matrix rejects and drop failing adopts (**SC-003**, research R7).

- [x] T023 [P] [US3] Run `go test ./tests/integration/ -count=1 -run 'HeadlessViewport|Screenshot|StartLaunch|five_headless|headless_memory'`; fix 017 regressions only (**SC-004**).

**Checkpoint**: US3 recorded; merge gate = stand-ins pass or adopts rolled back in matrix.

---

#### Phase 7: User Story 5 - Transparent RAM outcome (Priority: P2)

**Goal**: Baseline + operator docs (**FR-008**, **SC-001**, **SC-005**).

**Independent Test**: Baseline Record (017) filled per [quickstart.md](./quickstart.md) §2.

##### Implementation for User Story 5

- [x] T024 [US5] Measure idle `about:blank` default `start --headless` (150 samples, 30s warmup); fill **median_017_mib** and **ram_improvement_pct** in `specs/013-optimizing-browsers/research.md` Baseline Record (017); document if &lt;10% vs 015 (**SC-001**).

- [x] T025 [P] [US5] Optional control: `start --headless --no-lightweight`; record median with `performance_flags=none` in same Baseline Record (**FR-008**).

- [x] T026 [US5] Update `Long` on `newStartCmd()` in `internal/cli/start.go`: headless shell, `CHROME_PATH` ignored on headless, ephemeral profiles, phase-4 tuning summary (**SC-005**, **FR-010**).

- [x] T027 [P] [US5] Add `## SC-001 outcome` section to `specs/013-optimizing-browsers/quickstart.md` after measurement (015-style).

**Checkpoint**: US5 docs and baseline complete.

---

#### Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Full suite and handoff.

- [x] T028 Run `go test ./... -count=1` after **T003** (bundled shell present); fix failures attributable to 017 (**SC-004**).

- [x] T029 [P] Execute [quickstart.md](./quickstart.md) §1–§7; set **sc006_sc007_pass** in Baseline Record (017).

- [x] T030 Update final **phase4_adopted_flags** list in `specs/013-optimizing-browsers/research.md` Baseline Record (017) and cross-check argv vs `lightweight-profile-flags.txt`.

- [x] T031 Run `/speckit-converge` after `/speckit-implement` completes.

---

#### Dependencies & Execution Order

##### Phase Dependencies

| Phase | Depends on |
|-------|----------------|
| 1 Setup | — |
| 2 Foundational | 1; **T003** blocks shell-dependent tests on other machines |
| 3 US1 | 2 |
| 4 US2 | 2 (T015–T017 after T002); may parallel US1 after T010 if coordinated on `chromedp.go` |
| 5 US4 | 2 (T009); best after US2 headless starts work |
| 6 US3 | 3 + 4 |
| 7 US5 | 3 + 4 + 6 recommended |
| 8 Polish | desired stories complete |

##### User Story Dependencies

| Story | Notes |
|-------|--------|
| US1 | 015 baseline + phase-4; blocks meaningful stand-ins |
| US2 | Independent of flags but shares `chromedp.go` — serialize edits |
| US4 | Mostly test/audit; after headless start works |
| US3 | Needs US1 + US2 |
| US5 | After US3 optional but needs shipped profile |

##### Parallel Examples

```bash
### Foundational (different files):
### T002 script, T004 baseline copy, T005–T007 unit tests, T008–T009 integration stubs

### After US1+US2:
### T022 stand-ins parallel T023 non-game integration (same package — prefer sequential if flake)
```

##### Suggested MVP scope

**MVP** = Phase 1–4 (T001–T018): **015** profile + phase-4 adopts + headless shell + allocator tests.

**Merge-ready** = MVP + US4 (T019–T020) + US3 (T022) + T028.

---

#### Task Summary

| Phase | Tasks | Story |
|-------|-------|-------|
| 1 Setup | T001 | — |
| 2 Foundational | T002–T009, T032–T033 | — |
| 3 US1 | T010–T014 | US1 |
| 4 US2 | T015–T018 | US2 |
| 5 US4 | T019–T020 | US4 |
| 6 US3 | T021–T023 | US3 |
| 7 US5 | T024–T027 | US5 |
| 8 Polish | T028–T031 | — |

**Total**: **33 tasks** — US1: 5, US2: 4, US3: 3, US4: 2, US5: 4; setup/foundational/polish: 15.

**Format validation**: All tasks use `- [x]`, sequential `T001`–`T033`, story labels on US phases, explicit file paths.

---

#### Notes

- Do **not** use `CHROME_PATH` for headless full Chrome (**FR-007**).
- Do **not** ship `disable-background-networking=true` on headless (**FR-003**).
- **016** experimental slice re-shipped on lightweight per operator amendment 2026-11-24 (**FR-011** superseded on this branch).
- Stand-ins (**T022**) gate default adopts per constitution **V**.
- Run `scripts/fetch-chrome-headless-shell.sh` before headless tests (**T003**, **T033**).

#### Phase 9: Convergence

- [x] T034 Create `headless-chrome-flags.txt` at repo root with **SPEC 017** section documenting chrome-headless-shell default, 015+phase-4 argv, and `--no-lightweight` policy; cross-check with `internal/browser/chromedp.go` per **T014**, **SC-005** (`partial`)
- [x] T035 Measure `start --headless --no-lightweight` idle median and record **median_017_no_lightweight_control_mib** (`performance_flags=none`) in `specs/013-optimizing-browsers/research.md` Baseline Record (017) per **FR-008**, **T025** (`partial`)
- [x] T036 Add `TestStartHeadlessFailsWithoutBundledShell` in `tests/integration/start_launch_failure_test.go` (temporarily rename `bin/chrome-headless-shell`); assert headless start fails with no instance ID per [contracts/headless-shell-binary.md](./contracts/headless-shell-binary.md), **T018** (`partial`)
- [x] T037 Extend `TestNoLightweightOmitsExperimentalAndLightweightTiers` in `internal/browser/chromedp_test.go` to include phase-4 keys (`disable-gpu-compositing`, etc.) and rename comment from 016 to 017 per **FR-002** (`partial`)

#### Phase 10: Operator argv amendment (docs)

- [x] T038 Document 016 re-ship plus `disable-breakpad`, `single-process`, `no-sandbox`, `no-zygote` in [contracts/shipped-lightweight-argv-amendment.md](./contracts/shipped-lightweight-argv-amendment.md), [research.md](./research.md) R3b, [operator-flag-matrix.md](./contracts/operator-flag-matrix.md), and [spec.md](./spec.md) amendments section (post-PR #16 operator request).
