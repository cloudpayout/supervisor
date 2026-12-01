# Data Model: Instance Watch (018)

No registry schema change. `schema_version` stays 1. Watch state is process-local to the worker and the CLI.

## Instance (unchanged)

| Field | Role for watch |
|-------|----------------|
| `id` | Positional argument. Must be one path segment before it is joined into the socket path (same rule as screenshot). |
| `state` | Must be `running` before dial. Any other tracked state is "not running". No row is "not found". |
| `pid` / browser pid | Must be unchanged by a watch that the operator interrupts (SC-008). |

`watch` does not write the registry and does not reconcile.

## Watch session (ephemeral)

| Attribute | Rule |
|-----------|------|
| Instance | Exactly one running instance |
| Cadence | Integer 1–30 frames per second; default 1 |
| URL | `http://127.0.0.1:<port>/` where port is 8080 or the next free loopback port |
| Viewer | One HTTP client at a time is enough for v1; a second browser may connect but is not a product guarantee beyond "local processes can open the URL" |
| Exclusivity | At most one watch session per instance. A second `watch` fails |
| End | CLI interrupt closes the control connection and stops the stream; the instance stays `running`. Instance leaving `running` closes the control connection; the CLI exits within 5 seconds |
| Persistence | None. No file, no registry field, no recording |

## Live view

| Attribute | Rule |
|-----------|------|
| Subject | Current viewport of that instance's worker tab |
| Headless size | 1280×720 when the instance was started `--headless` (spec 012). Watch does not change viewport |
| Sensitivity | Pixels may include page secrets. No redaction, no upload, no commit |
| Static page | Fewer updates than `--fps` is valid |

## State transitions

```text
running, no watch ──watch──► running + watch session
running + watch ──interrupt──► running, no watch
running + watch ──stop / crash / entry teardown──► row removed or not running; watch ended
starting / stopping / stopped / absent ──watch──► refused, row unchanged
running + watch ──second watch──► refused, first session unchanged
running + watch ──screenshot──► running + watch, plus one PNG per spec 003
```

A watch failure before `OK` does not change instance state and does not leave an HTTP listener.

## Amendment — formerly `specs/021-watch-subcommands-stop-and-ls`

- **Formerly**: `specs/021-watch-subcommands-stop-and-ls`
- **Folded**: 2026-12-01

### Data Model: Watch List and Stop (021)

This feature does not change the JSON registry or `schema_version`. It defines **ephemeral** worker-side state and **operator output** shapes.

#### Ephemeral: ActiveWatchSession (worker memory)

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

#### Operator: WatchInventoryLine

| Field | Source | Format |
|-------|--------|--------|
| `instance_id` | Registry row | opaque path segment |
| `url` | Worker `WATCH_STATUS` | loopback HTTP URL |

**Stdout line**: `instance_id + "\t" + url + "\n"` (sorted by `instance_id`).

#### Operator: WatchStopOutcome (per instance)

| Outcome | Worker response | CLI stderr (examples) | Exit |
|---------|-----------------|----------------------|------|
| `stopped` | `OK stopped` | `stopped watch: <id>` | 0 |
| `not_active` | `OK none` | `watch not active: <id>` | 0 |
| `not_found` | (no dial) | `instance not found: <id>` | 1 |
| `failed` | `ERR …` or dial error | `watch stop failed: <id>: …` | 1 |

#### Bulk: WatchStopAllCounters

| Counter | Increment when |
|---------|----------------|
| `stopped` | Per-ID outcome `stopped` |
| `skipped` | Per-ID outcome `not_active` or unreachable socket (`failed` dial class counted skipped only if spec tasks choose lenient; **plan default**: dial/`ERR` on stop increments `failed` and may exit 1 — see contract) |

**Summary line** (stderr): `watch stop all: stopped N, skipped M (no active watch or unreachable)`

**Empty running snapshot**: stderr `No instances are running.` exit `0` (011-aligned).

**No watches anywhere but running instances exist**: exit `0` with summary `stopped 0, skipped M`.

#### Relationships

```text
Registry Instance (running) ──1:0..1── ActiveWatchSession (worker)
CLI watch ls ──queries──► WATCH_STATUS on each running ID
CLI watch stop ──mutates──► holder close only (not Instance state)
```

#### Validation rules

- `watch stop` requires exactly one argument; `all` is reserved (not an instance ID).
- `watch ls` accepts no arguments.
- Unknown instance ID for `watch stop`: fail before socket (FR-005).
- Remote stop must not remove registry rows or change `Instance.State`.
