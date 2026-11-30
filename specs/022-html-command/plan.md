# Implementation Plan: HTML Page Save CLI

**Branch**: `022-html-command` | **Feature directory**: `specs/022-html-command` | **Date**: 2026-11-29 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/022-html-command/spec.md`

## Summary

Add `supervisor html <instance-id>` to save a **page bundle** (main HTML, readable iframe HTML, best-effort assets) for the page a running instance is showing. The worker on the existing chromedp tab handles `HTML_SAVE` on the per-instance Unix capture socket and returns a bounded tar archive. The CLI unpacks into a temp directory under the operator-chosen parent, then atomically renames to a host-based folder with timestamp disambiguation (FR-006, FR-008). Optional `-o` / `--output` sets the parent directory. Missing args are usage errors (exit 2). Unknown or non-running instances and failed saves exit 1 with `html failed:`. No registry schema change. Default tests use headless fixtures, not live casino sites.

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, constitution)

**Primary Dependencies**: `github.com/chromedp/chromedp` v0.23.0 and `github.com/chromedp/cdproto` (DOM, Page frame tree, Network resource load); `github.com/spf13/cobra` v1.10.2; standard `archive/tar`

**Storage**: Unchanged JSON registry. Bundle directories are operator filesystem output under cwd or `-o`.

**Testing**: `go test ./...`. Unit tests for directory naming, disambiguation, tar validation, and failed rename cleanup without Chrome. Integration tests with headless Chrome and a local/fixture page for bundle layout and refusals.

**Target Platform**: Linux and WSL2

**Project Type**: CLI binary `cmd/supervisor`

**Performance Goals**: Success or failure within **15 s** on a typical page (FR-012). Worker collection capped at **12 s**. Tar cap **64 MiB**.

**Constraints**: No second browser tab, no registry bump, no overwrite of existing host directories, no partial bundle at final path, no per-asset stderr on best-effort skips, serialize with screenshot on same socket mutex.

**Scale/Scope**: One new command, one new socket verb, one bundle per invocation.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec `022-html-command` + clarifications |
| II. CLI as the Operator Interface | Pass | New `html` command only |
| III. Multiple Browser Instances | Pass | Worker tab only; no shared browser |
| IV. Supervisor Owns the Run | Pass | Read-only capture; no stop/navigate |
| V. Named Casinos and Games Only | Pass | No new casino/game identifiers |

Technical constraints: module path, Go 1.27.1, chromedp unchanged. Bundle output is runtime-only. Default tests avoid live casino sites (R7).

**Post–Phase 1 re-check**: Pass. [research.md](./research.md) keeps collection on worker. [data-model.md](./data-model.md) adds no registry fields. [contracts/](./contracts/) document operator and socket deltas.

## Project Structure

### Documentation (this feature)

```text
specs/022-html-command/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── cli.md
│   └── capture-socket.md
└── tasks.md            # /speckit-tasks (not created here)
```

### Source Code (repository root)

```text
internal/cli/
├── root.go                 # register html
├── html.go                 # args, lookup, dial, unpack, publish dir
└── html_bundle.go          # host dir naming, disambiguation, tar unpack (testable)

internal/worker/
├── capture.go              # dispatch HTML_SAVE in serveSocketConn
└── html_save.go            # frame walk, assets, tar encode

tests/unit/
├── html_bundle_test.go     # naming, tar layout, collision
└── html_publish_test.go    # failed rename removes temp

tests/integration/
├── html_test.go            # default bundle on running instance
├── html_refuse_test.go     # usage, not found, not running
└── html_output_test.go     # -o parent, disambiguation
```

**Structure Decision**: Extend 003’s socket and CLI patterns. No new top-level packages.

## Design

### Command flow

```mermaid
flowchart TD
    A[html id] --> B{exactly one non-blank id?}
    B -->|no| U[usage exit 2]
    B -->|yes| C[View registry]
    C --> D{row state}
    D -->|absent| N[not found exit 1]
    D -->|not running| R[not running exit 1]
    D -->|running| P{parent dir ok?}
    P -->|no| F[html failed exit 1]
    P -->|yes| E[dial socket HTML_SAVE]
    E --> G{OK tar?}
    G -->|no| F
    G -->|yes| H[MkdirTemp unpack]
    H --> I[rename host dir]
    I --> J[print path exit 0]
```

### Worker

- Implement `HTMLSave(ctx)` on the worker: build tar in memory or temp file; enforce size cap.
- Register in `CaptureHandlers` (or inline in `run.go` alongside capture fn).
- `serveSocketConn`: branch `HTML_SAVE` → `serveHTMLSaveConn` with shared `mu` and 12 s timeout (R4).
- Frame traversal depth-first; file names `frames/001.html`, etc. (R3).
- Asset pipeline best-effort with silent omit (FR-005a).

### Output directory

- Compute host dir from `manifest.page_url` (R5, FR-006).
- Disambiguate existing directories with `-YYYYMMDD-HHMMSS` local time, then `-2`, … on collision (FR-008).
- `-o` resolves relative to cwd; must be an existing writable directory (FR-009).

### Exit codes

| Outcome | Code |
|---------|------|
| Bundle directory published | 0 |
| Usage | 2 |
| Not found, not running, worker/unpack/parent errors | 1 |

## Phase 0 / Phase 1 Artifacts

| Artifact | Path |
|----------|------|
| Research decisions | [research.md](./research.md) |
| Data model | [data-model.md](./data-model.md) |
| Operator contract | [contracts/cli.md](./contracts/cli.md) |
| Socket amendment | [contracts/capture-socket.md](./contracts/capture-socket.md) |
| Validation guide | [quickstart.md](./quickstart.md) |

## Complexity Tracking

No constitution violations. Table omitted.