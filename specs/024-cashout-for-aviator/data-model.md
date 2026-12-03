# Data Model: Aviator Auto Cashout (024)

**Feature**: `specs/024-cashout-for-aviator`  
**Amends**: [007 data-model](../../007-enter-aviator-onewin/data-model.md), [004 session file](../../004-open-onewin-page/contracts/session-file.md)

## Session file (onewin only)

| Field | Type | Required | Rule |
|-------|------|----------|------|
| `casino` | string | yes | Must be `onewin` for this amendment |
| `cookies` | array | yes | Unchanged |
| `currency` | string | no | Unchanged (007) |
| `demo` | boolean | no | Unchanged (007) |
| `locale` | string | no | Unchanged (007) |
| `data` | object | **yes** for `onewin` | Parse fails if absent for `onewin` |
| `data.auto_cashout` | number | **yes** | Finite, `>= 0`; examples `1.21`, `2.35`, `10.25` |

**`data` object (v1)**

| Key | Allowed | Notes |
|-----|---------|-------|
| `auto_cashout` | required | Only permitted key in v1 |
| any other | forbidden | Parse error |

**Casinos other than `onewin`**: `data` not required; if present, same strict rules or parse error per planning (recommend: reject unknown top-level `data` only when `casino` is `onewin` — if `data` appears on `brazino`, fail parse as unknown top-level field unless a future spec adds it).

## In-memory worker preferences

Extend session parse result for worker consumption (names for planning; exact Go names in tasks):

| Field | Source | Use |
|-------|--------|-----|
| `PlayPreferences` | existing | `currency`, `demo`, `locale` |
| `AutoCashout` | `data.auto_cashout` | Passed into `SetAutoCashout` after **Aviator ready** |

`AutoCashout` is required for every `onewin` session file after this feature.

## Registry

No schema version change. **`entry`** field unchanged:

| Phase | Meaning after 024 |
|-------|-------------------|
| `entering` | Modal / iframe work in progress |
| `ready` | **Aviator ready** **and** auto-cashout configuration succeeded |

Operators still use `status`; no new registry columns for multiplier (not stored; session file is source of truth).

## Worker errors (internal taxonomy)

Mapped from script `step` or Go wrapper; never include cookie values.

| Cause | Typical trigger |
|-------|-----------------|
| `session file: data is required` | Missing `data` on `onewin` |
| `session file: auto_cashout is required` | Missing field |
| `session file: auto_cashout must be a non-negative number` | Negative / non-finite |
| `autocashout_timeout` | Budget exhausted finding frame or script hang |
| `autocashout:<step>` | Script `ok:false` (`no_pane`, `value_mismatch`, etc.) |
| `game_config` | Unchanged from 007 |

## Stand-in observable state (tests)

After successful configuration, first pane (stand-in):

- Automatic mode tab active (second row visible).
- Cashout switch not `off`.
- Input value numerically equals `data.auto_cashout` within `0.011` (same tolerance as script).

Optional: stand-in posts `supervisor-event` `kind=autocashout` with multiplier for integration assertions.

## Relationships

```text
Session file (data.auto_cashout)
        → session.Parse → worker openTarget
        → EnterAviator → SetAutoCashout(embedded setting-autocashout.js)
        → registry entry=ready
```