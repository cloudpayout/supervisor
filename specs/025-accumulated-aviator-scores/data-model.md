# Data Model: Accumulated Aviator Scores (025)

Extends [023 data model](../023-historical-scores-for-aviator/data-model.md). **No registry schema change.**

## Registry (unchanged)

Same fields and eligibility as **023** (`running`, `casino` → game `aviator`, `entry=ready`).

## Ephemeral worker state (ScoresBinding amendments)

### SessionScoreLog

| Attribute | Type | Rules |
|-----------|------|--------|
| `session` | `[]string` | Ordered multipliers recorded since recording started on this worker; source for `SCORES` / CLI |
| `lastVisible` | `[]string` | Previous visible strip `P` for merge alignment; updated after every successful ingest; not returned to operators |
| `hasSnapshot` | `bool` | True after first successful merge or valid binding snapshot (unchanged meaning for empty session) |

### ScoresBinding (revised semantics)

| Field | **023** | **025** |
|-------|---------|---------|
| `latest` | Last visible snapshot | Deprecated for output; may equal `session` after merge or be removed in implement |
| `session` | — | Append-only via merge (logical append; UI drop does not remove) |

**Lifecycle**: `session` and `lastVisible` cleared when `ScoresBinding` is created (new worker). Not persisted on stop.

### Merge operation

| Input | Output |
|-------|--------|
| `visible []string` from DOM/binding | Updates `session`, `lastVisible` per [aviator-scores-session.md](./contracts/aviator-scores-session.md) (insert + rolling tail + dedup) |
| `Refresh` | Aviator-next target, one game frame, root document; `pickScoreWindow` keeps the strip that adds pills; one merge |

| Invariant | Rule |
|-----------|------|
| Order | `session` oldest → newest |
| Dedup | Same round must not appear twice because of duplicate snapshots (**FR-006**) |
| UI drop | Removing `.payout` nodes does not remove from `session` |
| Empty visible | Does not clear `session` |

## Response DTO (unchanged shape)

### ScoresSnapshot

| Field | Type | Source |
|-------|------|--------|
| `scores` | `[]string` | **Full `session`**, not visible strip only |

Socket JSON still `{"scores":[...]}`; semantics amended in [contracts/scores-socket.md](./contracts/scores-socket.md).

## CLI stdout model (unchanged format)

| Entity | Cardinality | Format |
|--------|-------------|--------|
| **Score line** | 0..N | One multiplier per line; N = len(session) |
| **History snapshot** | 1 per invocation | Full session at invocation time |

## Stand-in test variants (new)

| Query / variant | DOM behavior | Expected `game scores` |
|-----------------|--------------|-------------------------|
| `historyVisibleCap=N` | ≤ N pills visible; server list longer | stdout lines = rounds emitted since ready, &gt; N |
| `history=empty` | No rounds | Empty stdout, exit 0 |
| Rolling after 3 rounds, cap 2 | Visible 2 pills | stdout ≥ 3 lines (**US1**) |

## Eligibility state machine

Unchanged from **023**; worker may return `{"scores":[]}` when session empty and ready.