# Data Model: Lightweight Browser Instances (013)

**Spec**: [spec.md](./spec.md)

## Registry

### Document

| Field | Type | Change |
|-------|------|--------|
| `schema_version` | int | **1** default; bump to **2** on first write of any instance with `memory_limit_bytes` **or** explicit 013 `lightweight` on a new instance row (read accepts 1 or 2; v1 rows without 013 fields remain valid) |
| `instances` | []Instance | — |

### Instance (extensions)

| Field | JSON | Type | Required | Validation |
|-------|------|------|----------|------------|
| Memory limit | `memory_limit_bytes` | uint64 | No | >0 when present; set only when `start --memory-limit` parsed |
| Threshold | `memory_threshold_percent` | int | No | 1–100 when present; default **100** at write time if limit set and `--threshold` omitted |
| Lightweight profile | `lightweight` | bool | No* | **`true`**: apply headed-safe (headed) or full bundle (headless). **`false`**: `--no-lightweight` — no 013 allocator extras. *013 `start` MUST write explicit `true` or `false`. |

Existing fields (`id`, `state`, `headless`, `casino`, `entry`, PIDs, etc.) unchanged.

### Warning line (derived, not stored)

```
warning_bytes = floor(memory_limit_bytes * memory_threshold_percent / 100)
```

Compare to `metrics.Aggregate(...).MemoryRSS` for NOTE and tests.

## CLI start inputs (transient → persisted)

| Flag | Parsed type | Persisted |
|------|-------------|-----------|
| `--memory-limit` | suffix size → bytes | `memory_limit_bytes` |
| `--threshold` | int percent | `memory_threshold_percent` |
| `--no-lightweight` | presence bool | `lightweight: false` (omit flag ⇒ `lightweight: true`) |

Invalid: `--threshold` without `--memory-limit`; `MB`/`GB` suffixes; non-positive; bad suffix.

**Independence**: `--no-lightweight` does not clear or block memory fields; both may be set on one row.

## Allocator inputs (worker, from registry)

| Registry | Allocator tier |
|----------|----------------|
| `headless=true`, `lightweight=true` | Append `headlessLightweightOptions()` |
| `headless=false`, `lightweight=true` | Append `headedSafeLightweightOptions()` only |
| `lightweight=false` | Skip all 013 lightweight option slices |

## Status row (ephemeral view model)

| Column | Source |
|--------|--------|
| ID, STATE, ENTRY | registry.Instance |
| CPU% | metrics.Aggregate |
| MEMORY | format per [research.md](./research.md) R7 |
| NOTE | empty, or `threshold exceeded` when RSS ≥ warning_bytes and state `running` |

Lightweight tier is **not** shown as a status column in v1 (registry + tests only).

## Baseline artifact (plan-local, not registry)

Stored in `research.md` or `docs/baseline-013.md` at implementation time:

| Field | Meaning |
|-------|---------|
| `host` | machine id / uname |
| `chrome` | resolved binary |
| `pre_median_mib` | baseline median idle |
| `post_median_mib` | after lightweight profile |
| `samples` | count, window |

Measurement for SC-001: default `start --headless` with `lightweight=true` (no `--no-lightweight`).

## Lightweight profile (registry-backed)

Chrome allocator option sets documented in [contracts/browser-allocator.md](./contracts/browser-allocator.md); effective set = f(`headless`, `lightweight`).

## Amendment — formerly `specs/014-optimizing-browsers-2`

- **Formerly**: `specs/014-optimizing-browsers-2`
- **Folded**: 2026-12-01

### Data Model: Further Chrome RAM Reduction (014)

**Spec**: [spec.md](./spec.md)

#### Scope

**No new registry fields, CLI flags, or status columns.** Phase-2 affects only Chrome launch options for `headless && lightweight` (same as 013 tier gate).

#### Entities (unchanged from 013)

| Entity | 014 change |
|--------|------------|
| Registry `lightweight` | Unchanged; `true` still enables headless full tier **including** phase-2 slice |
| `Lightweight profile` | Semantic extension: 013 bundle + 014 slice (documented in contracts) |
| Resource snapshot / memory policy | Unchanged (013 `status` NOTE, `--memory-limit`) |

#### Allocator tiers (updated semantics)

| Condition | Chrome extras |
|-----------|----------------|
| `headless && lightweight` | Spribe/WebGL baseline + `headlessUnset*` + 013 `headlessLightweightOptions` + **014 `headlessPhase2LightweightOptions`** |
| `headed && lightweight` | Headed-safe only (013); **no** 014 |
| `!lightweight` | No 013 or 014 slices |

#### Baseline artifact

| Field | Location |
|-------|----------|
| 013 vs 014 medians | [research.md](./research.md) Baseline Record (014) |

## Amendment — formerly `specs/015-optimizing-browsers-3`

- **Formerly**: `specs/015-optimizing-browsers-3`
- **Folded**: 2026-12-01

### Data Model: Aggressive Chrome RAM Reduction (015)

**Spec**: [spec.md](./spec.md)

#### Scope

No new registry fields, CLI flags, or `status` columns. Phase-3 affects only Chrome launch options for `headless && lightweight`, appended after 013 + 014 slices.

#### Entities (unchanged from 013/014)

| Entity | 015 change |
|--------|------------|
| `lightweight` registry field | Unchanged; `true` still enables full headless tier **including** phase-3 when implemented |
| Lightweight profile | Semantic extension: 013 + 014 + optional 015 adopt slice |
| Memory policy / NOTE | Unchanged (013) |

#### Allocator tiers (updated semantics)

| Condition | Chrome extras |
|-----------|----------------|
| `headless && lightweight` | … + `headlessPhase3LightweightOptions()` **if** research adopt list non-empty |
| `headed && lightweight` | Headed-safe only; **no** 015 |
| `!lightweight` | No 013/014/015 slices |

#### Baseline artifact

| Field | Location |
|-------|----------|
| 014 vs 015 medians | [research.md](./research.md) Baseline Record (015) |

## Amendment — formerly `specs/016-optimizing-browsers-experimental`

- **Formerly**: `specs/016-optimizing-browsers-experimental`
- **Folded**: 2026-12-01

### Data Model: Aggressive RAM Experiment (016)

**Spec**: [spec.md](./spec.md)

#### Scope

No new registry fields, CLI flags, or `status` columns (**FR-004**, **FR-005**). Behavior is entirely in Chrome launch options and `start` help text.

#### Entities (unchanged shape)

| Entity | 016 change |
|--------|------------|
| `lightweight` registry field | Unchanged; `true` → 013+014+015+**016 experimental** on headless; `false` → performance-neutral profile (**FR-001**) |
| `headless` | Unchanged |
| Memory policy / NOTE | Unchanged (**013**) |

#### Allocator semantics (updated)

| Condition | Chrome lightweight / experiment |
|-----------|----------------------------------|
| `headless && lightweight` | 013 + 014 + 015 + **016 experimental**; headless base **without** WebGL enable when lightweight (research R1) |
| `headless && !lightweight` | **No** 013/014/015/016; no RAM tuning flags ([no-lightweight-neutral.md](./contracts/no-lightweight-neutral.md)) |
| `headed && lightweight` | Headed-safe 013 only; **no** 016 |
| `headed && !lightweight` | No headed-safe scale; **no** 016 |

#### Baseline artifact

| Field | Location |
|-------|----------|
| 015 vs 016 medians, stand-ins | [research.md](./research.md) Baseline Record (016) |

## Amendment — formerly `specs/017-optimizing-browsers-4`

- **Formerly**: `specs/017-optimizing-browsers-4`
- **Folded**: 2026-12-01

### Data Model: Headless Shell and Performance Flags (017)

**Spec**: [spec.md](./spec.md)

#### Scope

No new registry fields or CLI flags (**FR-010**). Changes: headless **browser binary** selection, **015** profile restoration, optional **phase-4** Chrome flags, **ephemeral** profile lifecycle guarantees.

#### Entities (unchanged shape)

| Entity | 017 change |
|--------|------------|
| `Instance` / registry row | `profile_dir` still recorded while alive; directory MUST NOT survive after teardown |
| `lightweight` | Unchanged semantics; `true` → 013 + 014 + 015 + **phase-4 adopt** on headless |
| `headless` registry flag | When true, worker uses **chrome-headless-shell**, not full Chrome |
| Memory policy / NOTE | Unchanged (**013**) |

#### Binary selection

| Launch mode | Binary resolver | `CHROME_PATH` |
|-------------|-----------------|---------------|
| `start --headless` | Project `bin/chrome-headless-shell` | **Ignored** for selection |
| `start` (headed) | `Executable()` — `CHROME_PATH` then PATH | Honored |

#### Allocator tiers (updated)

| Condition | Chrome extras |
|-----------|----------------|
| `headless && lightweight` | 013 + 014 + 015 + **017 phase-4** (if adopt non-empty); **no** 016 experimental |
| `headless && !lightweight` | No lightweight tiers; WebGL + SwiftShader on headless base |
| `headed && lightweight` | Headed-safe 013 only |
| `headed && !lightweight` | No lightweight extras |

#### Ephemeral profile lifecycle

```text
start → Mkdir profile/<id> → running → stop / worker exit / reconcile → RemoveProfile(profile/<id>)
```

| State | Profile on disk |
|-------|-----------------|
| `starting` / `running` / `stopping` | MAY exist; MAY grow during run |
| After cleanup | MUST NOT exist (**FR-013**) |

#### Baseline artifact

| Field | Location |
|-------|----------|
| 015 vs 017 medians, shell version, stand-ins, SC-006/007 | [research.md](./research.md) Baseline Record (017) |
