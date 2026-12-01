# Implementation Plan: Instance Watch (Local Live View)

**Branch**: `018-instance-watch` | **Feature directory**: `specs/018-instance-watch` | **Date**: 2026-11-25 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/018-instance-watch/spec.md` (assessment slug `real-time-streaming`)

## Summary

Add `supervisor watch <instance-id>` so an operator can open a loopback URL and see a live multipart JPEG view of one running instance. The detached worker that already owns the chromedp tab starts `Page.startScreencast`, throttles frames to `--fps` (default **1**, max **30**), and serves `multipart/x-mixed-replace` on `127.0.0.1` starting at port **8080** (next free port if busy). The CLI reaches that worker on the existing per-instance Unix socket with a `WATCH` line, prints the URL the worker returns, and stays attached until interrupt or the worker closes the connection because the instance stopped (FR-001, FR-004, FR-010, FR-011, FR-014). `screenshot` keeps using `CAPTURE` on the same socket and the same capture mutex so a still PNG can be taken while a watch is active (FR-012). One watch per instance (FR-013). No registry schema change. `start`, `status`, `stop`, and `logs` stay as they are.

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, constitution)

**Primary Dependencies**: `github.com/chromedp/chromedp` v0.23.0 and `github.com/chromedp/cdproto` (`page.StartScreencast`, `page.ScreencastFrameAck`, existing `CaptureScreenshot`); `github.com/spf13/cobra` v1.10.2 (`watch`, `--fps`)

**Storage**: Unchanged JSON registry (`internal/registry`, schema version 1). The live view is not a file and not a registry field. The capture socket path stays `{state}/sockets/<id>.sock`.

**Testing**: `go test ./...`. Unit tests for `--fps` parsing, port-fallback selection, and the `WATCH` line protocol without Chrome. Integration tests under `tests/integration/` with headless Chrome, skipped when Chrome is absent (`requireChrome`): start watch, read the multipart stream, interrupt, stop-while-watching, refuse unknown IDs, and screenshot during watch. A headed window is a manual quickstart check. Default tests do not open a live casino site. Optional soak stays behind `//go:build slow`.

**Target Platform**: Linux and WSL2 (constitution, spec edge case)

**Project Type**: CLI binary `cmd/supervisor`

**Performance Goals**: URL printed and first JPEG boundary within 10 seconds (SC-001). Watch exits within 5 seconds after the instance leaves `running` (FR-010, SC-003). Default cadence about 1 update/s on a changing stand-in page (SC-006). Per-frame chromedp work stays inside the existing 10-second child timeout used by screenshot.

**Constraints**: Loopback only. No second browser tab. Do not cancel the browser context from the watch path. Do not bump `schema_version`. Do not redact page pixels. At most one watch per instance. Do not replace `screenshot`.

**Scale/Scope**: One new operator command. One HTTP listener per active watch, owned by that instance's worker, torn down when the CLI disconnects or the worker shuts down. Multiple instances may be watched from separate terminals, each on its own port.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec `018-instance-watch` drives this plan |
| II. CLI as the Operator Interface | Pass | Observation is `watch`; the browser is only the viewer of the URL the CLI prints |
| III. Multiple Browser Instances | Pass | Each watch uses that instance's worker and tab. Ports are per process, not a shared browser |
| IV. Supervisor Owns the Run | Pass | Interrupt ends the stream and leaves the instance running. `stop` still owns teardown; watch follows |
| V. Named Casinos and Games Only | Pass | No casino or game selection |

Technical constraints: module path, Go 1.27.1, and chromedp stay as ratified. Stream bytes are runtime output and are not committed. Default tests do not hit a live casino site.

**Post–Phase 1 re-check**: Pass. [research.md](./research.md) keeps screencast on the worker tab and HTTP on loopback. [data-model.md](./data-model.md) adds no registry fields. [contracts/cli.md](./contracts/cli.md) is the operator delta. [contracts/watch-socket.md](./contracts/watch-socket.md) extends the internal socket only.

## Project Structure

### Documentation (this feature)

```text
specs/018-instance-watch/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── cli.md
│   └── watch-socket.md
└── tasks.md
```

### Source Code (repository root)

```text
internal/cli/
├── root.go            # register watch; usage strings for --fps
└── watch.go           # args, lookup, dial, print URL, wait

internal/worker/
├── run.go             # stop watch listener with capture on shutdown
├── capture.go         # existing CAPTURE path unchanged in contract
└── watch.go           # WATCH line, screencast, MJPEG, port bind

tests/unit/
├── watch_fps_test.go
└── watch_port_test.go

tests/integration/
├── watch_test.go
├── watch_refuse_test.go
└── watch_screenshot_test.go
```

**Structure Decision**: Keep the single-module layout from 001 and the socket from 003. The worker gains a second request verb on the same socket; the CLI gains one long-running command. No new module and no registry schema change.

## Design

### Command flow

```mermaid
flowchart TD
    A[watch id] --> B{exactly one non-blank id and valid fps?}
    B -->|no| U[usage error exit 2]
    B -->|yes| C[View registry]
    C --> D{row state}
    D -->|absent| N[not found exit 1]
    D -->|not running| R[not running exit 1]
    D -->|running| F[dial capture socket WATCH fps]
    F --> G{worker OK url?}
    G -->|no| W[watch failed exit 1]
    G -->|yes| H[print URL stdout]
    H --> I[hold connection]
    I --> J{interrupt or worker close}
    J -->|interrupt| K[close dial; instance still running exit 0]
    J -->|instance gone| L[exit 0 within 5s]
```

### Worker

- Serve `WATCH <fps>` on the existing capture socket, one request per connection, same as `CAPTURE`.
- If a watch is already active for this worker, reply `ERR already watching` and do not start a second listener.
- Bind `127.0.0.1` from port 8080 upward until `Listen` succeeds. Reply `OK http://127.0.0.1:<port>/\n` and keep the Unix connection open.
- Start `page.StartScreencast` (JPEG) on the existing tab context. Acknowledge each `screencastFrame` in a separate goroutine so the listener is not blocked.
- Publish to the HTTP handler at most `--fps` JPEGs per second (drop or replace older frames). Static headless pages may emit fewer frames; that is success.
- `CaptureScreenshot` stays behind the existing mutex and 10-second child context. Do not hold that mutex across the screencast event loop.
- When the Unix client disconnects, call `page.StopScreencast`, close the HTTP listener, and clear the "watching" flag. Do not cancel `taskCtx`.
- When `taskCtx` ends, close the Unix connection and the HTTP listener before the existing registry remove.

### Exit codes (delta)

| Outcome | Code | Stream |
|---------|------|--------|
| URL printed, then interrupt or instance ended | 0 | URL only, stdout |
| Missing, extra, or blank ID; invalid `--fps`; bad flags | 2 | stderr, usage |
| Not found, not running, watch failed, second watch | 1 | stderr |

## Phase 0 / Phase 1 Artifacts

| Artifact | Path |
|----------|------|
| Research decisions | [research.md](./research.md) |
| Data model | [data-model.md](./data-model.md) |
| Operator contract | [contracts/cli.md](./contracts/cli.md) |
| Worker socket contract | [contracts/watch-socket.md](./contracts/watch-socket.md) |
| Validation guide | [quickstart.md](./quickstart.md) |

## Complexity Tracking

No constitution violations. Table omitted.

## Amendment — formerly `specs/021-watch-subcommands-stop-and-ls`

- **Formerly**: `specs/021-watch-subcommands-stop-and-ls`
- **Folded**: 2026-12-01

### Implementation Plan: Watch List and Stop Subcommands

**Branch**: `feature/watch-subcommands` | **Feature directory**: `specs/018-instance-watch` | **Date**: 2026-11-29 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/018-instance-watch/spec.md` (slug: `watch-subcommands-stop-and-ls`)

#### Summary

Extend `supervisor watch` with subcommands **`watch ls`** (inventory of active loopback MJPEG servers) and **`watch stop <instance-id|all>`** (tear down watch HTTP only, instances keep running). Implementation adds **`WATCH_STATUS`** and **`WATCH_STOP`** lines on the existing per-instance capture Unix socket; the worker tracks the active session URL and holder connection so remote stop closes the same path as operator interrupt. **`watch <instance-id>`** and **`--fps`** stay on the parent command unchanged from 018. No registry schema change. Integration tests cover list, stop one, stop all, help, and remote stop unblocking a background `watch` within 5 seconds.

#### Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, constitution)

**Primary Dependencies**: `github.com/spf13/cobra` v1.10.2; existing `internal/registry`, `internal/worker` capture socket (`CAPTURE` / `WATCH` from 018)

**Storage**: Unchanged JSON registry (schema version 1). Watch inventory is ephemeral worker memory only.

**Testing**: `go test ./...`. Unit tests for admin-line parsing and socket dispatch. Integration tests in `tests/integration/watch_ls_test.go`, `watch_stop_test.go`, updates to `watch_help_test.go`; headless Chrome via `requireChrome` for end-to-end stop-unblocks-watch. Default tests do not hit a live casino site.

**Target Platform**: Linux and WSL2

**Project Type**: CLI binary `cmd/supervisor`

**Performance Goals**: `watch ls` completes within **3** seconds for up to **10** running instances on loopback (SC-001). Remote stop ends stream and blocking `watch` within **5** seconds (SC-002, FR-003).

**Constraints**: Loopback URLs only. Do not stop browser instances or mutate registry from watch stop. Do not cancel browser context from admin socket paths. Holder close must be idempotent. At most one watch per instance (018 FR-013 unchanged).

**Scale/Scope**: ~3 CLI files or sections (`watch.go` refactor + `watch_ls.go` + `watch_stop.go`); worker changes in `watch.go`, `capture.go`; contract amendment to [018 watch-socket](./contracts/watch-socket.md).

#### Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec `018-instance-watch` drives this plan |
| II. CLI as the Operator Interface | Pass | List/stop are CLI subcommands |
| III. Multiple Browser Instances | Pass | Per-instance socket; bulk stop iterates IDs |
| IV. Supervisor Owns the Run | Pass | Watch stop does not stop runs; `stop` still owns lifecycle |
| V. Named Casinos and Games Only | Pass | No casino/game surface |
| Technical: Go, chromedp, secrets | Pass | No new secrets; chromedp unchanged on admin path |
| Delivery: CLI tests | Pass | Integration coverage in plan |

**Post–Phase 1 re-check**: Pass. [research.md](./research.md) (R2 admin verbs, R8 holder registry). [data-model.md](./data-model.md) no registry fields. [contracts/cli.md](./contracts/cli.md) operator delta. [contracts/watch-socket.md](./contracts/watch-socket.md) internal amendment.

#### Project Structure

##### Documentation (this feature)

```text
specs/018-instance-watch/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── cli.md
│   └── watch-socket.md
└── tasks.md             # /speckit-tasks — not created here
```

##### Source Code (repository root)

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

#### Design

##### Command flow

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

##### Socket admin verbs (internal)

See [contracts/watch-socket.md](./contracts/watch-socket.md). CLI never prints admin lines to operators.

##### Refactor `newWatchCmd`

- Parent `Long` mentions `watch ls`, `watch stop`, `watch stop all`.
- `cmd.AddCommand(newWatchLsCmd(), newWatchStopCmd())`.
- Subcommands do not register `--fps`.

#### Complexity Tracking

No constitution violations requiring justification.
