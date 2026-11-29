# Implementation Plan: Watch List and Stop Subcommands

**Branch**: `feature/watch-subcommands` | **Feature directory**: `specs/021-watch-subcommands-stop-and-ls` | **Date**: 2026-11-29 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/021-watch-subcommands-stop-and-ls/spec.md` (slug: `watch-subcommands-stop-and-ls`)

## Summary

Extend `supervisor watch` with subcommands **`watch ls`** (inventory of active loopback MJPEG servers) and **`watch stop <instance-id|all>`** (tear down watch HTTP only, instances keep running). Implementation adds **`WATCH_STATUS`** and **`WATCH_STOP`** lines on the existing per-instance capture Unix socket; the worker tracks the active session URL and holder connection so remote stop closes the same path as operator interrupt. **`watch <instance-id>`** and **`--fps`** stay on the parent command unchanged from 018. No registry schema change. Integration tests cover list, stop one, stop all, help, and remote stop unblocking a background `watch` within 5 seconds.

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, constitution)

**Primary Dependencies**: `github.com/spf13/cobra` v1.10.2; existing `internal/registry`, `internal/worker` capture socket (`CAPTURE` / `WATCH` from 018)

**Storage**: Unchanged JSON registry (schema version 1). Watch inventory is ephemeral worker memory only.

**Testing**: `go test ./...`. Unit tests for admin-line parsing and socket dispatch. Integration tests in `tests/integration/watch_ls_test.go`, `watch_stop_test.go`, updates to `watch_help_test.go`; headless Chrome via `requireChrome` for end-to-end stop-unblocks-watch. Default tests do not hit a live casino site.

**Target Platform**: Linux and WSL2

**Project Type**: CLI binary `cmd/supervisor`

**Performance Goals**: `watch ls` completes within **3** seconds for up to **10** running instances on loopback (SC-001). Remote stop ends stream and blocking `watch` within **5** seconds (SC-002, FR-003).

**Constraints**: Loopback URLs only. Do not stop browser instances or mutate registry from watch stop. Do not cancel browser context from admin socket paths. Holder close must be idempotent. At most one watch per instance (018 FR-013 unchanged).

**Scale/Scope**: ~3 CLI files or sections (`watch.go` refactor + `watch_ls.go` + `watch_stop.go`); worker changes in `watch.go`, `capture.go`; contract amendment to [018 watch-socket](../018-instance-watch/contracts/watch-socket.md).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec `021-watch-subcommands-stop-and-ls` drives this plan |
| II. CLI as the Operator Interface | Pass | List/stop are CLI subcommands |
| III. Multiple Browser Instances | Pass | Per-instance socket; bulk stop iterates IDs |
| IV. Supervisor Owns the Run | Pass | Watch stop does not stop runs; `stop` still owns lifecycle |
| V. Named Casinos and Games Only | Pass | No casino/game surface |
| Technical: Go, chromedp, secrets | Pass | No new secrets; chromedp unchanged on admin path |
| Delivery: CLI tests | Pass | Integration coverage in plan |

**Post–Phase 1 re-check**: Pass. [research.md](./research.md) (R2 admin verbs, R8 holder registry). [data-model.md](./data-model.md) no registry fields. [contracts/cli.md](./contracts/cli.md) operator delta. [contracts/watch-socket.md](./contracts/watch-socket.md) internal amendment.

## Project Structure

### Documentation (this feature)

```text
specs/021-watch-subcommands-stop-and-ls/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── cli.md
│   └── watch-socket.md
└── tasks.md             # /speckit-tasks — not created here
```

### Source Code (repository root)

```text
internal/cli/
├── watch.go             # parent watch <id> + --fps (018, unchanged behavior)
├── watch_ls.go            # watch ls
└── watch_stop.go          # watch stop <id|all>

internal/worker/
├── watch.go             # session struct, WATCH_STATUS / WATCH_STOP handlers
└── capture.go           # dispatch admin lines before WATCH fps parse

tests/unit/
├── watch_admin_test.go    # parse/read admin responses

tests/integration/
├── watch_ls_test.go
├── watch_stop_test.go
├── watch_help_test.go     # extend for ls/stop in help
└── watch_test.go          # optional: assert remote stop path
```

**Structure Decision**: Same single-module layout as 001–020. No schema bump.

## Design

### Command flow

```mermaid
flowchart TD
    subgraph parent [watch parent]
        W[watch id --fps] --> W018[018 runWatch dial WATCH fps]
    end
    subgraph ls [watch ls]
        L[watch ls] --> LV[View running IDs sorted]
        LV --> LD[Dial WATCH_STATUS each]
        LD --> LO[stdout id tab url lines]
    end
    subgraph stop [watch stop]
        S[watch stop id] --> SV{View row?}
        SV -->|no| SN[stderr not found exit 1]
        SV -->|yes| SD[WATCH_STOP]
        SD --> SO{OK stopped / none / ERR}
        SA[watch stop all] --> SS[View snapshot running IDs]
        SS --> LOOP[stop each ID]
    end
```

### Socket admin verbs (internal)

See [contracts/watch-socket.md](./contracts/watch-socket.md). CLI never prints admin lines to operators.

### Refactor `newWatchCmd`

- Parent `Long` mentions `watch ls`, `watch stop`, `watch stop all`.
- `cmd.AddCommand(newWatchLsCmd(), newWatchStopCmd())`.
- Subcommands do not register `--fps`.

## Complexity Tracking

No constitution violations requiring justification.