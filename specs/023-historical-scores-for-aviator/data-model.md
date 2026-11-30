# Data Model: Historical Aviator Scores (023)

Operator-visible entities and in-process state. **No registry schema change** (`schema_version` stays **1**).

## Registry (unchanged fields used)

| Field | Use in `game scores` |
|-------|----------------------|
| `id` | CLI argument |
| `state` | Must be `running` |
| `casino` | Must resolve to registered game `aviator` via `casino.Lookup` |
| `entry` | For `onewin` Aviator: must be `ready`; `entering` ⇒ not ready |
| `headless` | **Not** used for eligibility |

## Ephemeral worker state (new, not persisted)

### ScoresBinding

| Attribute | Type | Rules |
|-----------|------|--------|
| `name` | const string | `supervisorAviatorScores` |
| `version` | int | JSON field `v` = `1` |
| `latest` | `[]string` | Last valid `snapshot.scores`; protected by mutex |
| `installed` | bool | Observer script ran in game frame |
| `lastError` | string | Diagnostic for worker logs only |

**Lifecycle**: Created when capture listener starts; cleared on worker shutdown.

### ScoresSnapshot (response DTO)

| Field | Type | Source |
|-------|------|--------|
| `scores` | `[]string` | Binding JSON or socket body |

Not stored on disk. One snapshot per CLI invocation.

## CLI stdout model

| Entity | Cardinality | Format |
|--------|-------------|--------|
| **Score line** | 0..N | One multiplier string per line, trimmed whitespace, UI text preserved |
| **History snapshot** | 1 per invocation | Ordered score lines; not a stream |

## Eligibility state machine (read path)

```text
running ∧ game=aviator ∧ entry=ready ∧ observer installed
  → SCORES may return JSON (possibly scores=[])
running ∧ entry=entering → refuse (not ready)
running ∧ game≠aviator → refuse (not aviator)
state≠running → refuse (not running)
```

## Stand-in DOM seeds (tests)

| Variant | `.payouts-block` | Expected stdout |
|---------|------------------|-----------------|
| `history=seeded` | ≥1 `.payout` children | Non-empty lines |
| `history=empty` | Present, zero `.payout` | Empty stdout, exit 0 |
| Pre-ready | No iframe / no block | CLI refuse or worker ERR until ready |

Stand-in encodes variants via query params on `frame=live` (documented in [quickstart.md](./quickstart.md)).