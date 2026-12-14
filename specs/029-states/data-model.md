# Data Model: Instance Activity States

**Feature**: `specs/029-states`  
**Date**: 2026-12-12

## Entities

### 1. `strategy.ActivityState` (`internal/strategy`)

Operator-visible activity state emitted by strategy evaluation.

| Constant | Value | Meaning |
| -------- | ----- | ------- |
| `StateWaiting` | `"waiting"` | Active strategy evaluation with no qualifying progress toward the firing bet event (or non-looping strategy finished) |
| `StateCareful` | `"careful"` | Active strategy evaluation where at least the first qualifying round of the firing bet event is achieved, or the very next completed round can trigger a bet |
| `StateBetting` | `"betting"` | Active strategy block triggered and placed a bet; held until the next completed round is observed and evaluated |

Validation constraints:
- Non-empty values MUST be one of the exact lowercase ASCII labels `"waiting"`, `"careful"`, or `"betting"`.
- Purely observational in this feature (FR-004): MUST NOT alter `Program.Fire`, bet placement, or safety stops.

### 2. `registry.Instance` (extended in `internal/registry/types.go`)

Adds one optional field to the persisted instance record (schema version remains compatible; omitted when empty):

| Field | JSON Key | Type | Nullable / Empty Semantics | Constraints |
| ----- | -------- | ---- | -------------------------- | ----------- |
| `ActivityState` | `activity_state,omitempty` | `string` | Empty (`""`) for blank starts, non-strategy casinos/games, `starting`, or `entering` rows; rendered as `state: null` in `session info` | When non-empty, MUST be `"waiting"`, `"careful"`, or `"betting"`. Never stores cookies, secrets, or DSL contents. |

### 3. Session Info View (`internal/cli/session_info.go`)

Amended from 4 lines (`019`) to 5 lines (`029`):

| Line | Label | Source | Empty Fallback |
| ---- | ----- | ------ | -------------- |
| 1 | `casino` | `inst.Casino` | `null` |
| 2 | `game` | `casino.Lookup(inst.Casino).Game` | `null` |
| 3 | `strategy` | `inst.Strategy` | `null` |
| 4 | `date` | `inst.CreatedAt.UTC().Format("2006-01-02 15:04")` | *(always present)* |
| 5 | `state` | `inst.ActivityState` | `null` |

## Deterministic State Derivation Rules (`Program.ActivityState`)

Given `(c Cursor, scores []float64)` when not currently in `betting`:

1. **No active block remaining** (`c.Block < 0 || c.Block >= len(p.Blocks)`):
   - Return `waiting`.
2. Let `b = p.Blocks[c.Block]`, `remainingWait = max(0, b.WaitRounds - c.Rounds)`.
3. **Block contains one or more `last_*` conditions with `K >= 2`**:
   - For each `last_*` condition `cond` with `cond.K >= 2`, compute `streak(cond)` = count of consecutive trailing elements in `scores` matching `cond`.
   - A condition `cond` is **broken on the newest round** if `streak(cond) == 0` (meaning `len(scores) == 0` or the newest score does not match `cond`).
   - Return `careful` if there exists at least one `last_*` condition `cond` (`cond.K >= 2`) such that:
     - `streak(cond) >= 1`, AND
     - `remainingWait <= cond.K - 1`, AND
     - no `last_*` condition `other` in `b.Conds` with `other.K >= cond.K` has `streak(other) == 0`.
   - Otherwise return `waiting`.
4. **Block has NO `last_*` with `K >= 2`, and `len(b.Conds) == 0` (wait-only or bare `bet` block)**:
   - If `b.WaitRounds <= 1` (i.e. `0` or `1`): return `careful`.
   - Else (`b.WaitRounds >= 2`): return `careful` if `c.Rounds >= 1`, else `waiting`.
5. **Block has NO `last_*` with `K >= 2`, and has single-round condition(s) (`newest_*` or `last_*` with `K == 1`)**:
   - Return `waiting` while scanning; transitions directly to `betting` when a matching round fires.

## State Transition Lifecycle

```text
[blank start / starting / entering]
  activity_state = ""  (session info -> "state: null")
        │
        │ (onewin/aviator entry=ready + strategy loaded)
        ▼
  initial = prog.ActivityState(Cursor{}, nil)
  ("waiting" for fivelow; "careful" for single-round/wait-1 blocks)
        │
        │ (each new completed round after VerifyAutoCashout succeeds)
        ├─► Fire == true & PlaceBet succeeds ──► "betting"
        │                                            │
        │                                            │ (next completed round observed)
        │                                            ▼
        │                                      re-evaluate next block / loop:
        │                                      - Fire == true & PlaceBet ok -> "betting"
        │                                      - cur.Block >= len(Blocks)   -> "waiting"
        │                                      - else prog.ActivityState()  -> "careful" | "waiting"
        │
        ├─► Fire == false ──► prog.ActivityState(cur, values) ("careful" | "waiting")
        │
        └─► VerifyAutoCashout fails OR PlaceBet fails ──► stop() tears down instance & removes row
```
