# Data Model: Supervisor CLI (001-supervisor-cli)

**Date**: 2026-11-09  
**Registry contract**: [contracts/registry-schema.json](./contracts/registry-schema.json)

## Registry document (`instances.json`)

Top-level object with schema version and instance list.

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `schema_version` | integer | yes | Registry format version; start at `1` |
| `instances` | array | yes | All tracked instances (including `starting`) |

### Instance record

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `id` | string | yes | Opaque unique ID (stable for run lifetime) |
| `state` | enum | yes | `starting` \| `running` \| `stopping` \| `stopped` |
| `created_at` | string (RFC3339) | yes | Registration time |
| `profile_dir` | string | yes | Absolute path to Chrome user-data directory |
| `owner_pid` | integer | no | Worker process PID; set when worker starts |
| `browser_pid` | integer | no | Root Chrome PID for metrics tree; set after launch |
| `log_path` | string | no | Worker log file path |
| `headless` | boolean | no | `true` if launched with `--headless`; omitted or `false` for headed (FR-001d) |
| `last_seen_at` | string (RFC3339) | no | Updated by worker heartbeat or status reconciliation |

### Validation rules

- `id` MUST be unique within `instances`.
- While `state` is `running`, `owner_pid` and `browser_pid` MUST be present and > 0.
- `profile_dir` MUST be exclusive to that `id` (no two records share the same path).
- Records in `stopped` SHOULD be removed from the array on write (registry contains only active or `starting`/`stopping`).

## Runtime entities (in-memory)

### Instance (aggregate)

Mirrors registry record plus ephemeral **resource snapshot**:

| Field | Source |
|-------|--------|
| CPU percent | gopsutil aggregate |
| Memory bytes | gopsutil aggregate RSS |
| Metrics status | `ok` \| `unavailable` |

### Resource snapshot

Point-in-time metrics for display in `status`; not persisted to JSON (recomputed each refresh).

## State transitions

```text
(start CLI)     starting ──worker publishes PIDs──► running
(running)       running ──stop SIGTERM────────────► stopping ──reap──► (removed)
(running)       running ──worker/browser exit────► (reconcile remove)
(starting)      starting ──worker fail────────────► (remove, no phantom ID)
(starting)      starting ──>60s from created_at──► (remove, cleanup FR-013)
```

### Reconciliation rules

Triggered on `status` refresh, `stop`, and worker exit:

1. If `state` is `starting` and `created_at` + **60s** elapsed → remove as failed start; tear down owner/Chrome if present (FR-013).
2. If owner dead but Chrome alive for that profile → remove row; terminate orphan Chrome tree (FR-009a).
3. If Chrome dead but owner alive → remove row; terminate owner (FR-009b).
4. If both dead while row remains → remove row (FR-007a, FR-009).
5. Duplicate `id` MUST NOT be written (lock prevents concurrent corruption).

## Relationships

```text
Registry (1) ──contains──► (N) Instance records
Instance (1) ──has──► (1) Worker process
Instance (1) ──has──► (1) Chrome profile directory
Instance (1) ──has──► (1) Chrome process tree (root browser_pid)
```

## IDs and paths

- **ID generation**: cryptographically random string; collision re-roll under lock.
- **Profile path**: `${DATA_ROOT}/supervisor/profiles/${id}/` created before worker spawn.
- **No secrets** in registry (constitution); credentials are future runtime-only concerns.

## Amendment — formerly `specs/002-status-stop-cli`

- **Formerly**: `specs/002-status-stop-cli`
- **Folded**: 2026-12-01

### Data Model: Status and Stop CLI Behavior (002)

**Date**: 2026-11-09  
**Registry (unchanged)**: [001 registry schema](./contracts/registry-schema.json) and [001 data model](./data-model.md)

No new fields in `instances.json`. This feature only changes **how** the CLI reads and acts on existing records.

#### Persistent model

Identical to 001:

- `Registry document` → `Instance` records (`id`, `state`, PIDs, `profile_dir`, timestamps).

Reconciliation rules (60s `starting`, split-brain, dead PIDs) still run on:

| Trigger | Reconcile + display |
|---------|---------------------|
| `status` (default) | Once per invocation |
| `status --follow` | Each refresh cycle (~2s) |
| `stop <id>` | Before lookup (unchanged) |

#### Runtime / CLI entities

##### Status snapshot (ephemeral)

| Field | Source |
|-------|--------|
| Rows | Registry instances in `starting` or `running` after `registry.Apply` |
| CPU / memory columns | `internal/metrics` aggregate; `unavailable` while `starting` |
| `clearScreen` | `false` (default status); `isTTY(stdout)` when `--follow` |

One snapshot is produced per one-shot exit; follow mode produces a sequence of snapshots until interrupt.

##### Stop request (ephemeral)

| Field | Rule |
|-------|------|
| `instance_id` | Required positional arg; non-empty after trim |
| `stdin` | Not used (FR-005) |

Outcomes unchanged from 001: live stop (remove row), not-found, already-stopped, operational failure.

#### State transitions

No new transitions. Stop by ID still drives `running` → terminate → row removed; reconciliation paths unchanged.

#### Validation rules (CLI input)

| Input | Rule |
|-------|------|
| `status` args | None accepted (usage error if extras) |
| `status --follow` | Compatible with no args only |
| `stop` args | Exactly one non-blank `instance_id` |
| Unknown `instance_id` | Not-found message, exit `0` (FR-007) |

## Amendment — formerly `specs/005-start-command-syntax`

- **Formerly**: `specs/005-start-command-syntax`
- **Folded**: 2026-12-01

### Data Model: Start command syntax

Entities for `specs/001-supervisor-cli/spec.md`. Feature 004 rules stay unless this feature overrides them.

#### Session file

JSON on disk. Read when `start` receives a positional path. Not copied into the project, registry, or worker log.

| Field | Rule |
|-------|------|
| `casino` | Required string when a path is passed. Must pass `casino.Lookup` (`onewin` only today). Missing, empty, wrong case, URL-shaped values, and unknown casinos fail parse before an instance is registered. |
| `cookies` | Required array, length ≥ 1. Same cookie objects and validation as feature 004. |
| `currency`, `demo`, `locale` | Optional. Added by feature 007. Omitted keys keep the 004/005 document valid. Rules: [007 session-file contract](../007-enter-aviator-onewin/contracts/session-file.md). |

Shape for `onewin`:

```json
{
  "casino": "onewin",
  "cookies": [ ... ]
}
```

Unknown top-level fields are errors. Cookie secrets never stored in registry.

See [contracts/session-file.md](./contracts/session-file.md).

#### Cookie

Unchanged from feature 004. One element of `cookies`.

#### Casino

Unchanged catalog (`internal/casino`). Identifier from session file `casino` field, not from `start` argv. Registry `casino` optional string on instance row; omitted for blank start.

#### Browser instance

Extends feature 004 row.

| Field | Rule |
|-------|------|
| `casino` | Set from session file when positional path present. Omitted when blank `start`. |
| `headless` | Optional pointer; set when operator passed `--headless` on `start`. |
| Other fields | Unchanged from 001/004. |

#### CLI invocation (logical, not registry)

| Form | Page | Window |
|------|------|--------|
| `start` | `about:blank` | headed |
| `start --headless` | `about:blank` | headless |
| `start <path>` | catalog page for file's casino | headed |
| `start <path> --headless` | same | headless |
| `start --headless <path>` | same | headless |

Rejected: `--session-file`, `--casino`, `--headed`, `-h`, extra positionals, missing file on disk.

#### State

```text
no path              → blank page, no casino on row
positional + valid file → parse casino + cookies → starting → running (casino page)
positional + missing/bad file → error, no row, no profile
usage error (bad flags) → error, no row, no profile
```

Ended paths unchanged from 004 (stop, worker exit, failed open).

## Amendment — formerly `specs/011-stop-all-command`

- **Formerly**: `specs/011-stop-all-command`
- **Folded**: 2026-12-01

### Data Model: Stop All Instances Command

**Feature**: `001-supervisor-cli` | **Date**: 2026-11-22  
**Registry (unchanged)**: [001 registry schema](./contracts/registry-schema.json) and [001 data model](./data-model.md)

No new fields in `instances.json`. Bulk stop reuses existing `Instance` records and reconciliation rules.

#### Persistent model

Identical to 001–010. States `starting`, `running`, `stopping`, and reconciliation (60s `starting`, split-brain, dead PIDs) apply on:

| Trigger | Reconcile |
|---------|-----------|
| `stop <id>` | Before lookup (unchanged) |
| `stop all` | Once at bulk start (snapshot), then again per `stopInstance` call |

#### Runtime / CLI entities

##### Bulk stop request (ephemeral)

| Field | Rule |
|-------|------|
| `token` | Sole positional arg must equal `all` (case-sensitive) |
| `stdin` | Not used (FR-002) |
| `reserved` | `all` is not a valid opaque instance ID (spec assumption) |

##### Stop target set (ephemeral)

| Field | Source |
|-------|--------|
| `ids` | Copy of `Instance.ID` for every row in registry document **after** first `registry.Apply` in bulk entry |
| Order | Document instance slice order at snapshot time |
| Stability | Fixed for this invocation; not refreshed mid-loop |

##### Per-instance outcome (ephemeral)

Same enumeration as single-ID stop (002 data model), aggregated for bulk:

| Outcome | Registry effect | Stderr line | Bulk counter |
|---------|-----------------|-------------|--------------|
| Live stop success | Row removed | `stopped instance <id>` | `stopped++` |
| Not found | None | `instance not found: <id>` | `skipped++` |
| Already stopped | Row pruned if stale | `instance already stopped: <id>` | `skipped++` |
| Operational failure | Row may remain | Same distinct failure text as single-ID stop exit `1` | Set `failed` flag; **continue** loop; aggregate exit `1` at end |
| Registry I/O error on bulk snapshot | No per-ID loop | Error to stderr | Return error immediately (fail before loop) |

**Operational failure (FR-005)**: `stopInstance` returns non-nil `error` after a live row was present—registry update failure after terminate, or any path where single-ID `stop` would exit `1`. Not-found and already-stopped return `nil` error with outcome counters only.

##### Bulk summary (ephemeral)

| Field | Rule |
|-------|------|
| `stopped_count` | Live stops succeeded |
| `skipped_count` | Not-found + already-stopped from snapshot |
| Line format | `stop all: stopped N, skipped M (already stopped or not found)` |

##### Empty bulk result

When `len(ids)==0` after initial reconcile: message `No instances are running.` on stderr; no further stops; exit `0` unless initial `store.Update` failed.

#### State transitions

No new transitions. Each live stop still drives terminate → profile removal → row removed, identical to `stop <id>`.

#### Validation rules (CLI input)

| Input | Rule |
|-------|------|
| `stop` args | Exactly one non-blank token |
| Token `all` | Bulk mode |
| Token other than `all` | Single-ID mode (002 contract) |
| Token `All` / `ALL` | Treated as opaque ID → not found unless such ID exists |
| Extra args to `stop` | Two or more positionals (e.g. `stop all extra`) → Cobra usage error, exit `2`; no stops run |

#### Interrupt handling

| Event | Behavior |
|-------|----------|
| SIGINT before next ID | Stop scheduling; finish current `stopInstance` |
| Exit | `1` with interrupted summary line |
| Registry | Reflects only fully completed stops |
