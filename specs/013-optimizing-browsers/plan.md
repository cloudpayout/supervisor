# Implementation Plan: Lightweight Browser Instances

**Branch**: `013-optimizing-browsers` | **Date**: 2026-11-23 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/013-optimizing-browsers/spec.md` + operator Chrome flag recommendations (adopted with guardrails in [research.md](./research.md)).

## Summary

Deliver a **default headless lightweight Chrome profile** to reduce idle **memory (MiB)** without breaking casino guardrails; optional **`--no-lightweight`** to skip all 013 allocator extras (headed or headless); **headed-safe** lightweight tier when headed and lightweight is on; optional **`--memory-limit`** / **`--threshold`** on `start`; extend **`status`** with **NOTE** and **`current MiB/limit MiB`** MEMORY formatting; persist memory policy and **`lightweight`** on registry **schema v2**. Operator-suggested flags are integrated **except** GPU/software-rasterizer disables and the aggressive V8 JS bundle (see [contracts/browser-allocator.md](./contracts/browser-allocator.md)).

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`)

**Primary Dependencies**: `chromedp` v0.23, `cobra`, `gopsutil` (existing metrics path)

**Storage**: JSON registry (`instances.json`) + optional `memory_limit_bytes` / `memory_threshold_percent`; **`lightweight`** boolean on each 013 instance row (schema 2)

**Testing**: `go test ./...`; integration tests for memory flags, NOTE, five-headless (SC-005), start-under-warning (FR-016); unit `TestHeadlessLightweightAllocatorFlags` + **`--no-lightweight`** contrast (FR-008, FR-018); headed-safe vs full bundle tests; baseline capture in [research.md](./research.md) Baseline Record (SC-001 manual)

**Target Platform**: Linux and WSL2

**Project Type**: CLI (`cmd/supervisor`)

**Performance Goals**: ≥20% median idle MiB reduction vs documented pre-change baseline on reference host (SC-001); measurement uses default `start --headless` (lightweight **on**), not `--no-lightweight`

**Constraints**: chromedp-only; WebGL/SwiftShader + Spribe overrides preserved; no auto-stop/restart on memory (v1)

**Scale/Scope**: ~450–750 LOC across `internal/browser`, `internal/memlimit` (new), `internal/registry`, `internal/cli/start.go`, `internal/cli/status.go`, worker registry pass-through for `lightweight`; 3–5 integration test files

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec 013 + this plan |
| II. CLI as Operator Interface | Pass | start/status only |
| III. Multiple Browser Instances | Pass | Per-instance RSS + NOTE; per-instance lightweight |
| IV. Supervisor Owns the Run | Pass | Allocator at worker open from registry |
| V. Named Casinos and Games Only | Pass | Guardrails in research R2 |
| Technical: Go, chromedp | Pass | |
| Delivery: tests | Pass | Default suite no live casino |

**Gate result**: Pass.

**Post–Phase 1 re-check**: Pass. Registry schema v2 backward compatible; contracts document CLI deltas including `--no-lightweight`.

## Project Structure

### Documentation (this feature)

```text
specs/013-optimizing-browsers/
├── plan.md
├── spec.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── cli.md
│   ├── browser-allocator.md
│   └── registry-schema.json
└── tasks.md             # /speckit-tasks
```

### Source Code (repository root)

```text
internal/browser/chromedp.go       # headlessLightweightOptions(); headedSafeLightweightOptions(); tests
internal/memlimit/parse.go         # ParseLimit("--memory-limit" strings) → bytes
internal/memlimit/format.go        # FormatMiB for status
internal/registry/types.go         # memory + lightweight fields; SchemaVersion = 2 constant
internal/cli/start.go                # flags, parse, persist policy + lightweight
internal/cli/status.go               # NOTE + MEMORY formatting
internal/worker/run.go               # pass lightweight into AllocatorOptions (if not already via registry)
headless-chrome-flags.txt            # regenerate from allocator + research
tests/integration/memory_limit_test.go
tests/integration/status_note_test.go
tests/integration/lightweight_flag_test.go   # FR-018 on/off
# SC-001 median MiB: research.md Baseline Record (manual); not default CI gate
tests/integration/five_headless_starts_test.go  # SC-005
tests/integration/memory_start_under_warning_test.go  # FR-016
tests/unit/memlimit_test.go
internal/browser/chromedp_test.go      # lightweight on/off + headed-safe assertions
```

**Structure Decision**: Single Go module; parsing isolated in `memlimit`; allocator policy stays in `browser`.

## Design

### Lightweight tiers (FR-001, FR-018)

| Mode | `--no-lightweight` | Allocator tier |
|------|--------------------|----------------|
| Headless | omitted | **Full** headless lightweight bundle ([browser-allocator.md](./contracts/browser-allocator.md)) |
| Headless | set | **None** — pre-013 headless extras only (Spribe/WebGL path unchanged) |
| Headed | omitted | **Headed-safe** only (`force-device-scale-factor=1`; no renderer/V8/cache bundle) |
| Headed | set | **None** — legacy headed path for 013 purposes |

Registry row **`lightweight: true|false`** records effective tier: `false` when `--no-lightweight`; `true` when headed-safe or full headless bundle applies. Worker MUST read this at browser open.

### Control flow (start → allocator)

```mermaid
flowchart TD
    A[start CLI] --> LW{--no-lightweight?}
    LW -->|yes| L0[lightweight=false on registry]
    LW -->|no| L1[lightweight=true on registry]
    L0 --> B{parse --memory-limit}
    L1 --> B
    B -->|invalid| X[exit usage error]
    B -->|ok / omit| C{--threshold without limit?}
    C -->|yes| X
    C -->|no| D[register instance + optional bytes/percent + lightweight]
    D --> E[worker: AllocatorOptions headless + lightweight from registry]
    E --> F{Tiers}
    F -->|headless + lightweight| H1[append headlessLightweightOptions]
    F -->|headed + lightweight| H2[append headedSafeLightweightOptions]
    F -->|lightweight false| H3[skip 013 extras]
    H1 --> G[status]
    H2 --> G
    H3 --> G
```

### Control flow (memory policy on status)

```mermaid
flowchart TD
    G[status: Aggregate RSS] --> W{warning_bytes set?}
    W -->|yes| F{rss >= warning?}
    F -->|yes| H[NOTE = threshold exceeded]
    F -->|no| I[NOTE empty]
    W -->|no| I
```

### Phase A — Lightweight allocator (P1)

1. Add `headlessLightweightOptions()` and `headedSafeLightweightOptions()` per [browser-allocator.md](./contracts/browser-allocator.md).
2. Extend `AllocatorOptions(profileDir, headless, lightweight bool)` (or equivalent) — append tier after Spribe/casino flags.
3. `--no-lightweight` ⇒ `lightweight == false` ⇒ no 013 slices appended.
4. Update `headless-chrome-flags.txt` to document full bundle vs headed-safe vs opt-out.
5. Record **pre-change baseline** MiB before merging (FR-007); SC-001 uses default headless **with** lightweight.

### Phase B — Registry + start flags (P1)

1. `registry.Instance`: `MemoryLimitBytes`, `MemoryThresholdPercent`, **`Lightweight`** (`omitempty`; write explicit `true`/`false` for new starts in 013).
2. Bump `SchemaVersion` to **2** when any 013 field first written (memory policy and/or explicit lightweight on new rows); reads tolerate v1.
3. `start` flags: `--memory-limit`, `--threshold`, **`--no-lightweight`**; validation per [contracts/cli.md](./contracts/cli.md).
4. Worker registration path MUST pass `lightweight` and `headless` into allocator.

### Phase C — Status columns (P1)

1. Header: add **NOTE**.
2. `formatMemory(inst, snap)` → single-value or `current/limit`.
3. `noteFor(inst, snap)` → `threshold exceeded` or empty.
4. Update integration tests that assert `MEMORY` header (e.g. ten-instances test).

### Phase D — Tests + docs (P2)

1. Unit: `memlimit` parse accept `512M`, `512MiB`, `1G`; reject `512MB`.
2. Unit/integration: default `start --headless` includes full bundle; `start --headless --no-lightweight` excludes it (FR-008); headed default includes only headed-safe; headed `--no-lightweight` excludes headed-safe.
3. Integration: invalid flag combos; NOTE column; low `--memory-limit` smoke.
4. Help strings on `start` / `status` (FR-009: document `--no-lightweight`).
5. Verify SC-001 on dev host post-implementation.

## Complexity Tracking

| Item | Why Needed | Simpler Alternative Rejected Because |
|------|------------|-------------------------------------|
| schema_version 2 | Persist limit + lightweight across refreshes | Worker cannot infer opt-out after CLI exits |
| `memlimit` package | FR-011 parsing + display DRY | Inline in CLI only (untested) |
| Three allocator tiers | FR-001, FR-018, FR-002 headed vs headless | Single boolean headless-only (rejected at clarify C) |
| Softened V8 heap 384 vs operator 250 | SC-004 game reliability | 250 breaks without measured proof |

## Artifacts generated (Phase 0–1)

| Artifact | Path |
|----------|------|
| Research | [research.md](./research.md) |
| Data model | [data-model.md](./data-model.md) |
| CLI contract | [contracts/cli.md](./contracts/cli.md) |
| Allocator contract | [contracts/browser-allocator.md](./contracts/browser-allocator.md) |
| Registry JSON schema | [contracts/registry-schema.json](./contracts/registry-schema.json) |
| Quickstart | [quickstart.md](./quickstart.md) |

## Next step

Run **`/speckit-tasks`** to refresh dependency-ordered `tasks.md` for FR-018, then implement per constitution workflow.

## Amendment — formerly `specs/014-optimizing-browsers-2`

- **Formerly**: `specs/014-optimizing-browsers-2`
- **Folded**: 2026-12-01

### Implementation Plan: Further Chrome RAM Reduction (Phase 2)

**Branch**: `013-optimizing-browsers` | **Date**: 2026-11-23 | **Spec**: [spec.md](./spec.md)

**Input**: Spec 014 + operator phase-2 Chrome flag list (plan message) + 013 baseline. **Filter rules**: skip flags already applied in 013 lightweight bundle or chromedp defaults; **do not** add flags that contradict bug fix [`try-limit-of-app-config-exceeded`](../../../.specify/bugs/try-limit-of-app-config-exceeded/fix.md) (headless must keep networking/UA/safebrowsing unset policy).

#### Summary

Add **`headlessPhase2LightweightOptions()`** appended after existing **`headlessLightweightOptions()`** (013) when `headless && lightweight`. Phase-2 tightens caches and V8 heap and adds safe `disable-*` flags. **Replace** (not duplicate) `disk-cache-size` and `js-flags` values. Preserve all `headlessUnset*` blocks and Spribe/WebGL obligations. No CLI/registry changes. Document 013 vs 014 median MiB in research **Baseline Record (014)**.

#### Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`)

**Primary Dependencies**: `chromedp` v0.23 (unchanged)

**Storage**: No change (reuse 013 registry; `lightweight` still drives tiers)

**Testing**: Extend `internal/browser/chromedp_test.go`; rerun `go test ./...` + `OneWin|Aviator` stand-ins; optional `TestPhase2FlagsPresent` integration smoke

**Target Platform**: Linux / WSL2

**Project Type**: CLI — `internal/browser/chromedp.go`, `headless-chrome-flags.txt`

**Performance Goals**: SC-001 — ≥15% lower idle median MiB vs **013** profile on same host

**Constraints**: No `disable-gpu` / `disable-software-rasterizer`; no hard memory caps; bug **-4** unset flags must remain unset

**Scale/Scope**: ~80–150 LOC in `chromedp.go` + tests + flag doc; no new packages

#### Constitution Check

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec 014 + this plan |
| II. CLI as Operator Interface | Pass | No new commands; help note optional (FR-007) |
| III. Multiple Browser Instances | Pass | Per-instance allocator unchanged |
| IV. Supervisor Owns the Run | Pass | Worker still reads registry `lightweight` |
| V. Named Casinos / Games | Pass | Stand-in gate before aggressive V8 step |
| Technical: chromedp | Pass | |
| Delivery: tests | Pass | Default suite + Aviator stand-ins |

**Gate result**: Pass.

**Post–Phase 1 re-check**: Pass. Contracts amend 013 allocator only; data model unchanged.

#### Project Structure

##### Documentation (this feature)

```text
specs/013-optimizing-browsers/
├── plan.md
├── spec.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── browser-allocator-phase2.md
│   └── operator-memory-limits.md
└── tasks.md             # /speckit-tasks
```

##### Source Code

```text
internal/browser/chromedp.go       # headlessPhase2LightweightOptions(); merge/replace flags
headless-chrome-flags.txt          # SPEC 014 section
internal/browser/chromedp_test.go  # phase-2 presence + guardrail negatives
```

**Structure Decision**: Single Go module; phase-2 is a second slice in the headless lightweight path only.

#### Design

##### Allocator order (unchanged through 013)

```mermaid
flowchart TD
    A[DefaultExecAllocatorOptions] --> B[Headless casino flags]
    B --> C[headlessUnset background / canvas / chromedp]
    C --> D[disable-features isolate + site-isolation]
    D --> E{lightweight?}
    E -->|no| Z[done]
    E -->|yes headless| F[headlessLightweightOptions 013]
    F --> G[headlessPhase2LightweightOptions 014]
    E -->|yes headed| H[headedSafeLightweightOptions]
```

##### Flag filtering (plan input)

1. **Skip — already in 013 bundle** (do not add again): see [research.md](./research.md) §R2 “013 already present”.
2. **Skip — already effective via chromedp defaults** (e.g. `disable-extensions`, `disable-sync`): no duplicate `Flag(..., true)`.
3. **Forbidden — bug -4 / Spribe guardrails** (must **not** pass; keep unset `false` where applicable): `disable-background-networking`, `disable-background-timer-throttling`, `disable-backgrounding-occluded-windows`, `disable-renderer-backgrounding`, `disable-remote-fonts`, `disable-reading-from-canvas`, `safebrowsing-disable-auto-update`, `enable-features` (Puppeteer NetworkService pair), forced desktop UA removal.
4. **Forbidden — 013 permanent rejects**: `disable-gpu`, `disable-software-rasterizer`, full `js-flags` bundle with `expose-gc`, etc.

##### Implementation phases

**Phase A — Research lock** (pre-code)

- Finalize adopt/reject in `research.md` R3–R5.
- Record 013 median from `specs/013-optimizing-browsers/research.md` Baseline Record on reference host.

**Phase B — Code**

1. Add `headlessPhase2LightweightOptions()`; append after 013 slice in `AllocatorOptions`.
2. **Replace** `disk-cache-size` in 013 slice **or** override in phase-2 via single merged definition (avoid duplicate Chrome args — implementation uses one winning value per name).
3. **Replace** `js-flags` `--max-old-space-size=384` → `320` only after stand-in pass (research R4).
4. Extend or merge `disable-features` string without dropping `IsolateOrigins,site-per-process` or re-adding `enable-features`.

**Phase C — Verification**

- Unit: phase-2 flags present; forbidden flags absent; unset block still contains bug -4 entries.
- Integration: `OneWin|Aviator`; SC-005 style five-headless unchanged.
- Manual: Baseline Record (014) pre/post 013 vs 014 medians.

#### Complexity Tracking

| Item | Why Needed | Simpler Alternative Rejected Because |
|------|------------|-------------------------------------|
| Second options slice | Clear 013 vs 014 diff for tests and rollback | Editing 013 list in place hides regression baseline |
| `js-flags` step-down | Main remaining lever from deferred operator list | 250 MiB fails stand-ins without proof |

#### Artifacts generated (Phase 0–1)

| Artifact | Path |
|----------|------|
| Research | [research.md](./research.md) |
| Data model | [data-model.md](./data-model.md) |
| Allocator contract | [contracts/browser-allocator-phase2.md](./contracts/browser-allocator-phase2.md) |
| Operator limits doc | [contracts/operator-memory-limits.md](./contracts/operator-memory-limits.md) |
| Quickstart | [quickstart.md](./quickstart.md) |

#### Next step

Run **`/speckit-tasks`**, then implement Phase B after T009 records 013 baseline on host.

## Amendment — formerly `specs/015-optimizing-browsers-3`

- **Formerly**: `specs/015-optimizing-browsers-3`
- **Folded**: 2026-12-01

### Implementation Plan: Aggressive Chrome RAM Reduction (Phase 3)

**Branch**: `013-optimizing-browsers` | **Date**: 2026-11-23 | **Spec**: [spec.md](./spec.md)

**Input**: Operator phase-3 Chrome flag list (spec input) on top of **013 + 014** profile. **Note**: `/speckit-plan` was invoked with `slug=optimizing-browsers-4`; active feature directory is **`013-optimizing-browsers`** per `.specify/feature.json`.

#### Summary

Evaluate the operator’s aggressive flag list in [research.md](./research.md) §R2; append **`headlessPhase3LightweightOptions()`** only for **adopt**ed, non-duplicate switches when `headless && lightweight`. Expected net-new adopt: **`memory-pressure-off`** (if Chrome accepts on target build). **Reject** GPU/WebGL/3D disables, **`disable-background-networking`**, **`single-process`**, and the full **`js-flags`** bundle; keep **`enable-webgl`** + **`use-angle=swiftshader`**. No CLI/registry changes. Baseline **014 vs 015** in research **Baseline Record (015)**.

#### Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`)

**Primary Dependencies**: chromedp v0.23 (unchanged)

**Storage**: No change (013 registry; `lightweight` tier)

**Testing**: Extend `internal/browser/chromedp_test.go`; `go test ./...`; `OneWin|Aviator` after any adopt

**Target Platform**: Linux / WSL2

**Project Type**: CLI — `internal/browser/chromedp.go`, `headless-chrome-flags.txt`

**Performance Goals**: SC-001 — ≥15% idle median MiB vs **014** on same host, **or** documented reject-all outcome per spec SC-001 alt

**Constraints**: Bug **-4** unset policy; no contradicting `enable-webgl`; FR-005 rejects experimental process/V8 bundle on default profile

**Scale/Scope**: Small slice (0–3 flags likely); matrix + tests + docs

#### Constitution Check

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec 015 + this plan |
| II. CLI as Operator Interface | Pass | No new commands |
| III. Multiple Browser Instances | Pass | Per-instance allocator |
| IV. Supervisor Owns the Run | Pass | Unchanged |
| V. Named Casinos / Games | Pass | Stand-in gate before any adopt |
| Technical: chromedp | Pass | |
| Delivery: tests | Pass | FR-008 |

**Gate result**: Pass.

**Post–Phase 1 re-check**: Pass.

#### Project Structure

##### Documentation (this feature)

```text
specs/013-optimizing-browsers/
├── plan.md
├── spec.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── browser-allocator-phase3.md
│   └── operator-flag-matrix.md
└── tasks.md             # /speckit-tasks
```

##### Source Code

```text
internal/browser/chromedp.go       # headlessPhase3LightweightOptions()
headless-chrome-flags.txt          # SPEC 015 section
internal/browser/chromedp_test.go  # phase-3 + guardrail tests
```

**Structure Decision**: Third slice after `headlessPhase2LightweightOptions()` when `headless && lightweight`.

#### Design

##### Allocator order

```mermaid
flowchart TD
    A[Default + headless casino + unset blocks] --> B{casino disable-features}
    B --> C{lightweight?}
    C -->|no| Z[done]
    C -->|yes headless| D[013 headlessLightweightOptions]
    D --> E[014 headlessPhase2LightweightOptions]
    E --> F[015 headlessPhase3LightweightOptions]
    C -->|yes headed| G[headedSafeLightweightOptions]
```

##### Operator list → plan disposition (pre-research lock in research.md)

| Proposal | Disposition |
|------------|-------------|
| `process-per-site`, `disable-application-cache`, `v8-cache-options=none` | **Skip** (013) |
| `disable-gpu`, `disable-webgl`, `disable-3d-apis` | **Reject** (FR-004; conflicts with `enable-webgl` + SwiftShader) |
| `disable-background-networking` | **Reject** (FR-003; bug **-4**) |
| `single-process` | **Reject** (FR-005) |
| `js-flags` bundle (128 + expose-gc + …) | **Reject** on default profile (FR-005); optional gated experiment in research only |
| `memory-pressure-off` | **Adopt candidate** (only net-new safe switch) |

##### Implementation phases

**Phase A** — Lock matrix in `research.md` R2–R4 after Chrome flag smoke on reference binary.

**Phase B** — If ≥1 adopt: add `headlessPhase3LightweightOptions()`, tests, `headless-chrome-flags.txt` §015.

**Phase C** — Baseline Record (015) vs 014 median **~1122 MiB** (shipped 014); stand-ins.

#### Complexity Tracking

| Item | Why Needed | Simpler Alternative Rejected Because |
|------|------------|-------------------------------------|
| Third options slice | Traceable 014 vs 015 diff | Editing phase-2 in place hides rollback |
| Reject GPU/WebGL list | Operator asked; spec forbids default ship | Blind adopt breaks Aviator |

#### Artifacts generated (Phase 0–1)

| Artifact | Path |
|----------|------|
| Research | [research.md](./research.md) |
| Data model | [data-model.md](./data-model.md) |
| Allocator contract | [contracts/browser-allocator-phase3.md](./contracts/browser-allocator-phase3.md) |
| Flag matrix | [contracts/operator-flag-matrix.md](./contracts/operator-flag-matrix.md) |
| Quickstart | [quickstart.md](./quickstart.md) |

#### Next step

Run **`/speckit-tasks`**, then implement only **adopt** rows from the matrix.

## Amendment — formerly `specs/016-optimizing-browsers-experimental`

- **Formerly**: `specs/016-optimizing-browsers-experimental`
- **Folded**: 2026-12-01

### Implementation Plan: Aggressive RAM Experiment (Default Headless)

**Branch**: `013-optimizing-browsers` | **Date**: 2026-11-24 | **Spec**: [spec.md](./spec.md)

**Input**: Experiment flag set on default `start --headless` (lightweight on); performance-neutral `--no-lightweight`; no new CLI flag. Slug: `optimizing-browsers-experimental`.

#### Summary

Add **`headlessExperimentalLightweightOptions()`** (six switches from spec Input) applied when `headless && lightweight` **after** 013/014/015 slices. **Omit** `enable-webgl` and `use-angle=swiftshader` from the headless base when lightweight is on so the experiment GPU/WebGL disables are not contradicted. **Single** effective `js-flags`: experimental **128** bundle wins over phase-2 **320** (implement by not appending phase-2 `js-flags` when experimental slice is active, or equivalent dedupe). **`--no-lightweight`** skips 013/014/015 **and** experimental (minimal headless per **FR-001**). Update `headless-chrome-flags.txt`, `start` help, allocator tests, baseline **015 vs 016** in [research.md](./research.md), stand-in gate. Rollback task if stand-ins fail.

#### Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`)

**Primary Dependencies**: chromedp v0.23 (unchanged)

**Storage**: No registry/CLI schema changes (**FR-004**, **FR-005**)

**Testing**: `internal/browser/chromedp_test.go`; `go test ./...`; `OneWin|Aviator` on default headless after change (**FR-007**)

**Target Platform**: Linux / WSL2

**Project Type**: CLI — `internal/browser/chromedp.go`, `internal/cli/start.go`, `headless-chrome-flags.txt`

**Performance Goals**: SC-003 — record **median_016_default_mib** vs **median_015_mib**; target **≥10%** idle reduction per spec US2 (document if not met)

**Constraints**: No `disable-background-networking` in experiment; bug **-4** unset blocks unchanged on all headless paths; no new experimental CLI/registry flag

**Scale/Scope**: One allocator slice + conditional headless WebGL + js-flags dedupe + docs/help/tests/baseline

#### Constitution Check

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec 016 + this plan |
| II. CLI as Operator Interface | Pass | Help text only; no new commands |
| III. Multiple Browser Instances | Pass | Per-instance allocator |
| IV. Supervisor Owns the Run | Pass | Unchanged |
| V. Named Casinos / Games | **Conditional** | Default headless may break stand-ins until proven; **FR-007** + rollback in research R5 |
| Technical: chromedp | Pass | |
| Delivery: tests | Pass | FR-007, SC-005 |

**Gate result**: Pass with **V** gated on stand-in results before calling feature complete.

**Post–Phase 1 re-check**: Pass.

#### Project Structure

##### Documentation (this feature)

```text
specs/013-optimizing-browsers/
├── plan.md
├── spec.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── browser-allocator-experimental.md
│   └── no-lightweight-neutral.md
└── tasks.md             # /speckit-tasks
```

##### Source Code

```text
internal/browser/chromedp.go       # headlessExperimentalLightweightOptions(), AllocatorOptions branch
headless-chrome-flags.txt          # SPEC 016 section
internal/browser/chromedp_test.go  # experimental + no-lightweight neutral tests
internal/cli/start.go              # Long help (FR-008)
lightweight-profile-flags.txt      # regenerate / update after implement
```

**Structure Decision**: Fourth lightweight slice when `headless && lightweight`, after phase 3.

#### Design

##### Allocator order (post-016)

```mermaid
flowchart TD
    A[Default + headless base] --> B{headless and lightweight?}
    B -->|no| H[Headless casino + unset blocks; no 013–016 tiers]
    B -->|yes| C[Headless base WITHOUT enable-webgl / use-angle]
    C --> D[unset blocks + casino features]
    D --> E[013 headlessLightweightOptions]
    E --> F[014 headlessPhase2 without js-flags OR deduped]
    F --> G[015 headlessPhase3LightweightOptions]
    G --> H2[016 headlessExperimentalLightweightOptions]
    B -->|headed lightweight| I[headedSafeLightweightOptions]
```

##### Experiment flag set (locked)

Per [spec.md](./spec.md) Input: `disable-gpu`, `disable-webgl`, `disable-3d-apis`, `disable-software-rasterizer`, `single-process`, `js-flags=--max-old-space-size=128 --expose-gc --optimize-for-size --flush-bytecode --gc-global`.

##### `--no-lightweight`

When `!lightweight`: do not append 013/014/015/016; headless keeps Spribe-safe unset policy; **no** performance/RAM tuning flags (**[contracts/no-lightweight-neutral.md](./contracts/no-lightweight-neutral.md)**).

##### Implementation phases

**Phase A** — Lock merge rules in [research.md](./research.md) (R1–R3).

**Phase B** — Implement slice + tests + flags doc + help.

**Phase C** — Baseline + stand-ins; rollback branch documented in R5 if needed.

#### Complexity Tracking

| Item | Why Needed | Simpler Alternative Rejected Because |
|------|------------|-------------------------------------|
| Default profile behavior change | Spec FR-003: experiment on default headless without new flag | Opt-in flag rejected by operator |
| Conditional headless WebGL | Spec Input disables WebGL/GPU | Blind append breaks experiment semantics |
| js-flags dedupe | Two heap targets (320 vs 128) | Duplicate `js-flags` on argv is invalid |

#### Artifacts generated (Phase 0–1)

| Artifact | Path |
|----------|------|
| Research | [research.md](./research.md) |
| Data model | [data-model.md](./data-model.md) |
| Allocator contract | [contracts/browser-allocator-experimental.md](./contracts/browser-allocator-experimental.md) |
| No-lightweight contract | [contracts/no-lightweight-neutral.md](./contracts/no-lightweight-neutral.md) |
| Quickstart | [quickstart.md](./quickstart.md) |

#### Next step

Run **`/speckit-tasks`**, then implement per contracts and research R1–R3.

## Amendment — formerly `specs/017-optimizing-browsers-4`

- **Formerly**: `specs/017-optimizing-browsers-4`
- **Folded**: 2026-12-01

### Implementation Plan: Headless Shell and Performance Flags (Phase 4)

**Branch**: `013-optimizing-browsers` | **Date**: 2026-11-24 | **Spec**: [spec.md](./spec.md)

**Input**: `chrome-performance-flags.txt`, **015** baseline, project **chrome-headless-shell**, ephemeral profiles, headless ignores `CHROME_PATH` for full Chrome.

#### Summary

Deliver four coupled changes on the default headless path:

1. **Revert** spec **016** experimental slice; restore **015** allocator (WebGL + SwiftShader, `memory-pressure-off`, no GPU/WebGL/128-js experiment).
2. **Bundle** `chrome-headless-shell` via repo script into a gitignored `bin/` artifact; headless `start` **always** uses it (**FR-006**, **FR-007**).
3. **Evaluate** `chrome-performance-flags.txt` per **015** discipline; append **`headlessPhase4LightweightOptions()`** only for **adopt** switches when `headless && lightweight`.
4. **Harden** ephemeral profile lifecycle with integration tests (**FR-012**–**FR-013**, **SC-006**–**SC-007**); worker/stop/reconcile paths already call `RemoveProfile`.

Baseline: **median_015_mib** vs **median_017_mib** (10% bar per spec **SC-001**).

#### Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`)

**Primary Dependencies**: chromedp v0.23; **chrome-headless-shell** (Chrome for Testing distribution, pinned in [research.md](./research.md))

**Storage**: Ephemeral per-instance profile under `XDG_DATA_HOME/.../profiles/<id>`; deleted on teardown. Headless shell binary under `bin/chrome-headless-shell` (gitignored, provisioned by script).

**Testing**: `internal/browser/chromedp_test.go` (allocator + binary selection); new integration test for profile removal; `go test ./...`; stand-ins `OneWin|Aviator` after adopt + shell switch

**Target Platform**: Linux / WSL2 (amd64 first; plan documents gap for other GOARCH)

**Project Type**: CLI — `internal/browser/`, `internal/cli/start.go`, `internal/worker/run.go`, `scripts/fetch-chrome-headless-shell.sh`

**Performance Goals**: **SC-001** — ≥10% idle median MiB vs **015** on same host, or documented reject outcome

**Constraints**: No `disable-background-networking=true` on headless; headless ignores `CHROME_PATH` for full Chrome; constitution default tests without live casino

**Scale/Scope**: Medium — binary provisioning, `Executable()` split, remove 016 slice, phase-4 flags, profile tests, docs

#### Constitution Check

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec 017 + this plan |
| II. CLI as Operator Interface | Pass | `start`/`stop`; help text updates |
| III. Multiple Browser Instances | Pass | Isolated profile + shell per instance |
| IV. Supervisor Owns the Run | Pass | Profile deleted when run ends |
| V. Named Casinos / Games | Pass | Stand-ins gate adoptions + shell |
| Technical: chromedp | Pass | Same control stack; different headless binary |
| Delivery: tests | Pass | SC-004, SC-006, SC-007 |

**Gate result**: Pass.

**Post–Phase 1 re-check**: Pass (contracts + research lock decisions).

#### Project Structure

##### Documentation (this feature)

```text
specs/013-optimizing-browsers/
├── plan.md
├── spec.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── browser-allocator-phase4.md
│   ├── headless-shell-binary.md
│   ├── ephemeral-profile.md
│   └── operator-flag-matrix.md
└── tasks.md             # /speckit-tasks
```

##### Source Code

```text
internal/browser/chromedp.go       # Remove 016 slice; phase-4 allocator
internal/browser/executable.go   # HeadlessShellPath + headed Executable (required)
internal/browser/executable_test.go
internal/browser/chromedp_test.go
internal/cli/start.go            # preflight + help (headless shell, CHROME_PATH rule)
scripts/fetch-chrome-headless-shell.sh
bin/chrome-headless-shell        # gitignored artifact
.gitignore                       # bin/chrome-headless-shell, download cache if any
headless-chrome-flags.txt
lightweight-profile-flags.txt
tests/integration/               # profile_ephemeral_test.go, start binary smoke
```

**Structure Decision**: Single Go module; shell fetch is bash script invoked from quickstart/Makefile target (plan does not add Makefile unless tasks choose).

#### Design

##### Headless binary resolution

```mermaid
flowchart TD
    A[start --headless] --> B{Bundled headless shell exists?}
    B -->|no| E[Preflight error: run fetch script]
    B -->|yes| C[ExecPath = bin/chrome-headless-shell]
    C --> D[Ignore CHROME_PATH for binary choice]
    H[start headed] --> F{CHROME_PATH set?}
    F -->|yes| G[Use CHROME_PATH]
    F -->|no| I[PATH discovery google-chrome / chromium]
```

##### Allocator order (post-017)

```mermaid
flowchart TD
    A[Base headless] --> B{lightweight?}
    B -->|no| W[enable-webgl + SwiftShader]
    W --> Z[done]
    B -->|yes| C[013 incl disable-breakpad]
    C --> D[014 phase-2 no 320 js if 016]
    D --> E[015 phase-3]
    E --> F[017 phase-4]
    F --> G[016 experimental + single-process + no-sandbox + no-zygote]
```

##### Implementation phases

**Phase A** — Provision headless shell pin; smoke `chromedp` with bundled binary; lock adopt/reject matrix in [research.md](./research.md) R2 after argv smoke.

**Phase B** — Remove `headlessExperimentalLightweightOptions`; implement `HeadlessShellExecutable()` + start preflight; headed `Executable()` unchanged.

**Phase C** — `headlessPhase4LightweightOptions()` + unit tests + flag docs.

**Phase D** — Ephemeral profile integration tests; baseline + stand-ins; quickstart validation.

#### Complexity Tracking

| Item | Why Needed | Simpler Alternative Rejected Because |
|------|------------|-------------------------------------|
| Bundled headless shell | Spec FR-005/006; RAM footprint | Full Chrome on headless missed operator goal |
| Ignore `CHROME_PATH` on headless | Spec FR-007 | Operators already set CHROME_PATH for headed; accidental full Chrome on headless breaks experiment |
| 016 + process flags after phase-4 | Operator amendment 2026-11-24 | Original FR-011 revert superseded on this branch; see [contracts/shipped-lightweight-argv-amendment.md](./contracts/shipped-lightweight-argv-amendment.md) |
| Fourth allocator slice | Traceable rollback vs editing 015 | Single blob hides what changed |

#### Artifacts generated (Phase 0–1)

| Artifact | Path |
|----------|------|
| Research | [research.md](./research.md) |
| Data model | [data-model.md](./data-model.md) |
| Quickstart | [quickstart.md](./quickstart.md) |
| Phase-4 allocator | [contracts/browser-allocator-phase4.md](./contracts/browser-allocator-phase4.md) |
| Headless shell | [contracts/headless-shell-binary.md](./contracts/headless-shell-binary.md) |
| Ephemeral profile | [contracts/ephemeral-profile.md](./contracts/ephemeral-profile.md) |
| Flag matrix | [contracts/operator-flag-matrix.md](./contracts/operator-flag-matrix.md) |
| Shipped argv amendment | [contracts/shipped-lightweight-argv-amendment.md](./contracts/shipped-lightweight-argv-amendment.md) |
