# Data Model: Watch List and Stop (021)

This feature does not change the JSON registry or `schema_version`. It defines **ephemeral** worker-side state and **operator output** shapes.

## Ephemeral: ActiveWatchSession (worker memory)

| Field | Type | Rule |
|-------|------|------|
| `active` | bool | At most one per worker; 018 exclusivity |
| `url` | string | `http://127.0.0.1:<port>/` while active |
| `holder` | Unix client conn | Blocking `watch` CLI; closing ends session |

**Lifecycle**

```text
idle ──WATCH fps (TryBegin)──► starting ──OK sent──► active ──holder close / WATCH_STOP / taskCtx done──► idle
```

- Second `WATCH` while active: `ERR already watching` (018 unchanged).
- `WATCH_STATUS` in **active**: returns stored `url`.
- `WATCH_STOP` in **active**: close `holder`, run same teardown as holder EOF, return `stopped`.

## Operator: WatchInventoryLine

| Field | Source | Format |
|-------|--------|--------|
| `instance_id` | Registry row | opaque path segment |
| `url` | Worker `WATCH_STATUS` | loopback HTTP URL |

**Stdout line**: `instance_id + "\t" + url + "\n"` (sorted by `instance_id`).

## Operator: WatchStopOutcome (per instance)

| Outcome | Worker response | CLI stderr (examples) | Exit |
|---------|-----------------|----------------------|------|
| `stopped` | `OK stopped` | `stopped watch: <id>` | 0 |
| `not_active` | `OK none` | `watch not active: <id>` | 0 |
| `not_found` | (no dial) | `instance not found: <id>` | 1 |
| `failed` | `ERR …` or dial error | `watch stop failed: <id>: …` | 1 |

## Bulk: WatchStopAllCounters

| Counter | Increment when |
|---------|----------------|
| `stopped` | Per-ID outcome `stopped` |
| `skipped` | Per-ID outcome `not_active` or unreachable socket (`failed` dial class counted skipped only if spec tasks choose lenient; **plan default**: dial/`ERR` on stop increments `failed` and may exit 1 — see contract) |

**Summary line** (stderr): `watch stop all: stopped N, skipped M (no active watch or unreachable)`

**Empty running snapshot**: stderr `No instances are running.` exit `0` (011-aligned).

**No watches anywhere but running instances exist**: exit `0` with summary `stopped 0, skipped M`.

## Relationships

```text
Registry Instance (running) ──1:0..1── ActiveWatchSession (worker)
CLI watch ls ──queries──► WATCH_STATUS on each running ID
CLI watch stop ──mutates──► holder close only (not Instance state)
```

## Validation rules

- `watch stop` requires exactly one argument; `all` is reserved (not an instance ID).
- `watch ls` accepts no arguments.
- Unknown instance ID for `watch stop`: fail before socket (FR-005).
- Remote stop must not remove registry rows or change `Instance.State`.