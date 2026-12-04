# Data Model: Aviator Wait-and-Bet Strategies (025)

**Feature**: `specs/025-strategies-for-aviator`  
**Amends**: [024 data-model](../../024-cashout-for-aviator/data-model.md), [019 data-model](../../019-session-data/data-model.md)

## Session file (`onewin` only)

| Field | Type | Required | Rule |
|-------|------|----------|------|
| `data` | object | yes | Same as 024 |
| `data.auto_cashout` | number | yes | Unchanged (024) |
| `data.strategy` | string | **yes** | Non-empty; lowercase `a-z` only; must match `strategies/<name>.strategy` |

**`data` object (v1 after 025)**

| Key | Allowed |
|-----|---------|
| `auto_cashout` | required |
| `strategy` | required |
| any other | parse error |

## Bundled strategy file

| Property | Rule |
|----------|------|
| Path (repo) | `strategies/<name>.strategy` where `<name>` === `data.strategy` |
| Runtime | Embedded copy `internal/strategy/bundled/<name>.strategy` in the supervisor binary |
| Identifier | `name` matches `[a-z]+` |
| Size | ≤ 8 KiB |
| Semantics | Parsed to ordered **blocks**; each block: optional `wait rounds`, zero or more `when` lines, one `bet` |

See [contracts/strategy-dsl.md](./contracts/strategy-dsl.md).

## In-memory (session parse → worker)

| Field | Source | Use |
|-------|--------|-----|
| `PlayPreferences.AutoCashout` | `data.auto_cashout` | 024 |
| `PlayPreferences.Strategy` | `data.strategy` | Registry + runner |
| `Program` (worker) | `strategy.Load` after parse / at worker start | Block list + cursor; validated at session parse via embedded file |

## Registry (`Instance`)

| Field | Type | When set | Notes |
|-------|------|----------|-------|
| `strategy` | string (JSON) | `entry=ready` after successful 024 setup | Empty omitted on blank start; lowercase name |
| `entry` | string | unchanged | `ready` still means 024 configured |
| `casino` | string | unchanged | `onewin` for this feature |

No registry schema version bump required if optional field with omitempty (legacy rows lack key → `session info` shows `null`).

## Strategy runner state (worker memory)

Ephemeral per instance (not persisted):

| State | Meaning |
|-------|---------|
| `block` | Index of active DSL block (0-based) |
| `rounds` | Completed rounds observed while current block is active |
| `lastHistoryLen` | Prior scores length; increase triggers one evaluation tick |

## Worker errors (taxonomy)

| Token | Meaning |
|-------|---------|
| `strategy:unknown` | Bundled file missing |
| `strategy:invalid` | DSL parse/validation |
| `strategy:bet_failed` | PlaceBet timeout/step failure |
| `strategy:pane_drift` | VerifyAutoCashout mismatch |
| `strategy:history` | Insufficient history for `last k` rule |

Operators see generic teardown like failed entry. **`strategy bet placed`** (NOTICE) is logged after a successful place-bet click. **`SUPERVISOR_STRATEGY_DEBUG=1`** adds optional `strategy scores=...` lines (no secrets).

## Relationship to scores cache

Runner reads the same snapshot as **023** (`ScoresBinding`). Before DSL evaluation, multipliers are normalized to **oldest → newest** (reverse when DOM order is newest-first). **Newest score** = last element after normalization. Runner MUST NOT maintain a separate history source.