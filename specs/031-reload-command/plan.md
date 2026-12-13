# Implementation Plan: Reload Instance Command

**Branch**: `031-reload-command` | **Date**: 2026-12-13 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/031-reload-command/spec.md`

## Summary

Add a top-level operator CLI command `supervisor reload <instance-id> [--force]` that completely restarts a running supervised browser instance under the **same `<instance-id>`** so accumulated browser and worker RAM resets back to fresh-start levels. Before tearing down the existing run, `reload` reconciles the registry, validates target state (`running`), enforces the activity-state safety guard (refusing `careful` or `betting` unless `--force` is provided), runs browser preflight, and retrieves the active session configuration (`session.Snapshot`) from the running worker over its existing 0600 Unix domain socket via a new `SESSION_CONFIG` request (requiring no session file on disk and persisting zero secrets). After an atomic `running -> stopping` registry CAS transition that serializes concurrent reloads, `reload` terminates the old worker and Chrome process tree, removes the old profile directory and capture socket, re-registers the same `<instance-id>` as `starting` with a fresh `reloaded_at` timestamp (preserving original `created_at` and all startup options), and launches a replacement detached worker receiving any active session snapshot over an anonymous stdin pipe (`--session-stdin`).

## Technical Context

**Language/Version**: Go 1.27.1 (per `go.mod`)  
**Primary Dependencies**: `github.com/spf13/cobra` (CLI), `github.com/chromedp/chromedp` (browser control in worker), `github.com/shirou/gopsutil/v4` (process metrics/discovery), Go standard library (`encoding/json`, `net`, `os`, `os/exec`, `syscall`, `testing`)  
**Storage**: File-backed flock-protected JSON registry (`internal/registry`); adds optional `reloaded_at` (`*time.Time`, `omitempty`) field on `registry.Instance` so `StartingTimeout` uses `StartingSince()` without altering `created_at`. Active session snapshots are transferred strictly in-memory over Unix socket + stdin pipe and never persisted to disk.  
**Testing**: Fast default suite `go test ./...` (unit tests for `registry.Instance.StartingSince`/`Plan`, `session.Snapshot`, `SESSION_CONFIG` socket framing, and seeded CLI integration tests for usage/refusal/help/`careful`/`betting`/`--force`/CAS/rollback without launching Chrome); explicit browser integration suite `go test -tags slow -timeout 45m ./tests/integration/` covering live blank & stand-in session reload (after session file deletion), RAM drop & process replacement, watch teardown within 5s, multi-instance isolation, and secret hygiene.  
**Target Platform**: Linux and WSL2  
**Project Type**: CLI (`cmd/supervisor` + `internal/*`)  
**Performance Goals**: `supervisor reload <id>` completes teardown and launches the replacement worker within 30 seconds in >= 19/20 trials (typically < 3s); attached `watch` streams exit within 5 seconds; reloaded browser RAM drops to within 20% of fresh-start baseline.  
**Constraints**: CLI-only non-interactive operator surface; empty stdout on all non-zero exits; zero cookie/credential exposure across stdout, stderr, logs, registry, argv, env, or disk; pre-teardown failures leave the running instance untouched; same `<instance-id>` preserved.  
**Scale/Scope**: Multiple concurrent isolated browser instances per host; reloading one instance is isolated to its own owner, Chrome tree, profile directory, and capture socket.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle / Constraint | Pre-Design | Post-Design | Notes |
| ---------------------- | ---------- | ----------- | ----- |
| I. Spec Before Implementation | Pass | Pass | `specs/031-reload-command/spec.md` complete with 16/16 checklist items passing and all 3 clarifications resolved |
| II. CLI as the Operator Interface | Pass | Pass | Exposed strictly as `supervisor reload <instance-id> [--force]` with updated root and command help |
| III. Multiple Browser Instances | Pass | Pass | Isolated per-instance Chrome tree, profile directory, socket, and stdin pipe; sibling instances are untouched |
| IV. Supervisor Owns the Run | Pass | Pass | Teardown terminates old owner + Chrome tree completely (ending old script/watch control) before Supervisor launches the new owned worker |
| V. Named Casinos and Games Only | Pass | Pass | Reload validates `session.Snapshot.Casino` against registered `casino.Lookup` and `inst.Casino` |
| Technical Constraints (Go 1.27.1, chromedp, no secrets) | Pass | Pass | Zero new Go dependencies; cookies transferred only over 0600 Unix socket and anonymous child stdin pipe; cookie values redacted in replacement worker logs |
| Delivery Workflow: Artifacts | Pass | Pass | Includes `research.md` (3 architectural trade-offs evaluated), `data-model.md` (new `reloaded_at` registry field + `session.Snapshot` + state machine), and `contracts/` (`reload-cli.md`, `worker-session-config-socket.md`). Omits `quickstart.md` because default & slow automated tests prove the feature |
| Delivery Workflow: Fast Default Tests (`go test ./...`) | Pass | Pass | All unit, socket, registry, and seeded CLI refusal/help/concurrency tests run without Chrome; live Chrome reload E2E tests use `//go:build slow` |

## Project Structure

### Documentation (this feature)

```text
specs/031-reload-command/
├── spec.md                                      # Feature specification (complete)
├── plan.md                                      # This file (/speckit-plan output)
├── research.md                                  # Phase 0 architectural decisions
├── data-model.md                                # Phase 1 registry/snapshot entities & state transitions
├── contracts/
│   ├── reload-cli.md                            # Operator CLI contract for supervisor reload
│   └── worker-session-config-socket.md          # Worker SESSION_CONFIG socket & --session-stdin handoff contract
├── checklists/
│   └── requirements.md                          # Spec quality checklist (16/16 passing)
└── tasks.md                                     # Phase 2 output (/speckit-tasks)
```

*(Per constitution Delivery Workflow, `quickstart.md` is intentionally omitted because automated tests prove the feature.)*

### Source Code (repository root)

```text
internal/
├── registry/
│   ├── types.go               # Add Instance.ReloadedAt (*time.Time) + StartingSince() helper
│   └── reconcile.go           # Use inst.StartingSince() for StartingTimeout check in Plan
├── session/
│   └── snapshot.go            # Add Snapshot struct, Marshal/Decode/Validate + CookieSecrets helpers
├── worker/
│   ├── capture.go             # Add SessionConfig handler + SESSION_CONFIG socket command + ReadSessionConfigResponse
│   └── run.go                 # Add RunWithOptions (supporting --session-stdin & --reloaded), serve SESSION_CONFIG from active memory, PID-guarded removeOwned in defer
└── cli/
    ├── root.go                # Register newReloadCmd() on root command
    ├── worker.go              # Add hidden --session-stdin and --reloaded flags to worker run
    └── reload.go              # Implement supervisor reload <instance-id> [--force]: validation, preflight, SESSION_CONFIG fetch, StateStopping CAS, teardown, fresh registration, stdin-pipe worker launch & rollback

tests/
├── unit/
│   ├── registry_test.go       # Add tests for ReloadedAt / StartingSince() reconciliation timeout
│   ├── session_file_test.go   # Add unit tests for session.Snapshot validation & secret extraction
│   └── reload_socket_test.go  # Add unit tests for SESSION_CONFIG socket handler, framing, size cap & error cases
└── integration/
    ├── root_help_test.go      # Verify reload appears in root help
    ├── reload_help_test.go    # Verify supervisor reload --help documents ID, preservation, careful/betting, --force
    ├── reload_refuse_test.go  # Fast seeded CLI tests: usage errors, unknown/stopped ID, starting/stopping refusal, careful/betting refusal, pre-teardown immutability, concurrent CAS & empty stdout on errors
    └── reload_slow_test.go    # //go:build slow: live headless blank reload, stand-in session reload after session file deletion, RAM reset & old PID exit, careful/betting refusal & --force override, watch teardown <5s, multi-instance isolation, secret hygiene
```

**Structure Decision**: Extend the existing single Go module and package boundaries (`internal/registry`, `internal/session`, `internal/worker`, `internal/cli`, `tests/unit`, `tests/integration`). No new packages or external dependencies are needed.

## Complexity Tracking

No constitution violations; no extra complexity justifications needed.
