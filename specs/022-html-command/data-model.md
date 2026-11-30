# Data Model: HTML Page Save CLI (022)

**Date**: 2026-11-29

**Registry (unchanged)**: [001 registry schema](../001-supervisor-cli/contracts/registry-schema.json) and [001 data model](../001-supervisor-cli/data-model.md)

No new fields in `instances.json`. `schema_version` stays `1`. This feature adds a socket verb and operator-owned bundle directories.

## Persistent model

Same `Instance` records as 001/002/003. `html` does not write the registry or reconcile.

## Runtime entities

### HTML save request (ephemeral)

One CLI invocation.

| Field | Rule |
|-------|------|
| `instance_id` | Required positional argument. Non-empty after trim. Single path segment (`filepath.Base(id) == id`) before socket or output paths. |
| `parent_dir` | Optional `--output` / `-o`. Empty means current working directory. Must exist as a directory and be writable. |
| `stdin` | Not read |

### Capture socket (extended ephemeral)

Same path and lifetime as [003 capture socket](../003-screenshot-cli/contracts/capture-socket.md). Additional request type `HTML_SAVE`.

### Page bundle (operator output)

Not stored in the registry.

| Field | Rule |
|-------|------|
| Location | `<parent>/<host-dir>/` where `host-dir` comes from FR-006 / FR-008 |
| `index.html` | Main document outer HTML at save time (possibly rewritten asset refs) |
| `frames/` | Zero or more `NNN.html` files, stable traversal order |
| `assets/` | Zero or more files; only successful downloads |
| `manifest.json` | `page_url`, `saved_at`, `frame_files` (implementation aid; operators may ignore) |
| Sensitivity | May contain credentials, scripts, PII. Not redacted or uploaded |

### Bundle transfer blob (transient)

| Field | Rule |
|-------|------|
| Format | ustar tar, max 64 MiB on wire |
| Producer | Worker on `HTML_SAVE` |
| Consumer | CLI unpack into temp directory before rename |

## State transitions

No new instance states. Save allowed only from `running`.

```text
starting ──html──► refused (not running)
running  ──html──► running (same URL); bundle published or error with no final host dir
stopped / row removed ──html──► not found or not running per 003 rules
```

A failed save does not change instance state.

## Validation rules

| Input | Rule |
|-------|------|
| Argument count | Exactly one positional ID |
| Blank ID or blank `--output` | Usage error; no bundle |
| No registry row | Not found; no bundle |
| `state != running` | Not running; no bundle |
| Parent dir invalid | Fail before socket dial |
| Host dir exists | Create disambiguated name; never delete or merge existing |
| Unpack or rename fails | Remove temp tree; no success stdout |
| Asset download failures | Omit file; success if `index.html` + layout complete |
| Other instances | Unchanged |

## Relationships

```text
Instance (1) ──while running──► (1) Capture socket
HTML save request (1) ──targets──► (1) Instance
HTML save request (1) ──publishes──► (0..1) Page bundle directory
Worker (1) ──on HTML_SAVE──► (1) Bundle transfer blob
```