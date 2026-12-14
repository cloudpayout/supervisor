# Implementation Plan: Automatic RAM-Usage Reload

**Branch**: `032-ram-usage-automatic-reload` | **Date**: 2026-12-13 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/032-ram-usage-automatic-reload/spec.md`

## Summary

Add unattended background RAM-usage monitoring to every `running` supervised browser instance started with `--memory-limit` (and optional `--threshold`, defaulting to `100`%) so instances automatically perform a full reload under the same `<instance-id>` whenever aggregated owner + Chrome memory reaches `(threshold / 100) × memory-limit` (superseding spec `013`'s v1 warning-only clause with zero new operator CLI flags). Each limited worker runs a lightweight `MemoryMonitor` goroutine that polls aggregated RSS via `metrics.Aggregate` (default every 2 seconds) and wakes immediately when strategy `ActivityState` transitions back to `waiting`. Whenever memory reaches the threshold while `ActivityState` is `careful` or `betting`, automatic reload always defers without disturbing bets and `supervisor status` displays `threshold exceeded (reload pending)`; once safe (`waiting` or empty) and outside the persisted 60-second `LastAutoReloadAt` cooldown window, the worker spawns a detached hidden helper `supervisor worker auto-reload --id <id> --owner-pid <pid>` that reuses the shared `executeReload` orchestration from `internal/cli/reload.go` with race-free `StateStopping` ownership (`OwnerPID = reloaderPID`, `BrowserPID = 0`) so concurrent manual `reload`, `stop`, and `reconcile` serialize cleanly with zero orphans or resurrection.

## Technical Context

**Language/Version**: Go 1.27.1 (per `go.mod`)  
**Primary Dependencies**: `github.com/spf13/cobra` (CLI), `github.com/chromedp/chromedp` (browser control in worker), `github.com/shirou/gopsutil/v4` (process RSS/CPU metrics), Go standard library (`context`, `encoding/json`, `fmt`, `os`, `os/exec`, `os/signal`, `syscall`, `time`, `testing`)  
**Storage**: File-backed flock-protected JSON registry (`internal/registry`); adds optional `last_auto_reload_at` (`*time.Time`, `omitempty`) on `registry.Instance` under `SchemaVersionV2` to persist the 60-second cooldown across reloads. Active session snapshots continue flowing strictly in-memory over the `0600` Unix socket + anonymous stdin pipe with zero secrets persisted to disk.  
**Testing**: Fast default suite `go test ./...` (unit tests for `registry.Instance.InAutoReloadCooldown`, `status` `noteFor`, `worker.MemoryMonitor` deferral/wakeup/cooldown/unavailable-metrics/unlimited paths, and seeded CLI integration tests for help text, `status` NOTE values, `worker auto-reload` CAS serialization, concurrent `stop` abort, pre/post-teardown logging & rollback, and secret hygiene without launching Chrome); explicit browser integration suite `go test -tags slow -timeout 45m ./tests/integration/` covering unattended RAM-threshold automatic reload on stand-in pages, RAM drop & PID replacement, deleted-session-file preservation, `careful`/`betting` deferral & post-`waiting` reload, 60-second cooldown enforcement & retry, sibling isolation, and `watch` teardown within 5 seconds.  
**Target Platform**: Linux and WSL2  
**Project Type**: CLI (`cmd/supervisor` + `internal/*`)  
**Performance Goals**: Unattended automatic reload initiates and completes within 45 seconds of threshold crossing in >= 19/20 trials (2s poll cadence + immediate wakeup on `waiting` transition); attached `watch` streams end within 5 seconds; reloaded browser RAM drops to within 20% of fresh-start baseline; negligible CPU overhead from periodic RSS polling.  
**Constraints**: Zero new operator CLI flags; CLI-only non-interactive surface; zero cookie/credential exposure across stdout, stderr, logs, registry, argv, env, or disk; always defer during `careful`/`betting`; minimum 60-second cooldown persisted across reload; pre-teardown failures keep running instance untouched; post-teardown failures leave zero ghost rows or orphans.  
**Scale/Scope**: Multiple concurrent isolated browser instances per host; monitoring and automatic reload are strictly scoped per limited instance with zero sibling interference.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle / Constraint | Pre-Design | Post-Design | Notes |
| ---------------------- | ---------- | ----------- | ----- |
| I. Spec Before Implementation | Pass | Pass | `specs/032-ram-usage-automatic-reload/spec.md` complete with 16/16 checklist items passing and all 3 clarifications resolved |
| II. CLI as the Operator Interface | Pass | Pass | Zero new operator interfaces; reuses `supervisor start --memory-limit`/`--threshold`, updates `supervisor status` NOTE and `start`/`status` help, logs to `supervisor logs <id>` |
| III. Multiple Browser Instances | Pass | Pass | Per-instance worker monitor and isolated reload helper; sibling instances (limited or unlimited) are completely untouched |
| IV. Supervisor Owns the Run | Pass | Pass | Full teardown terminates old worker + Chrome tree and attached `watch` streams before Supervisor launches replacement worker under same `<instance-id>` |
| V. Named Casinos and Games Only | Pass | Pass | Preserves registered casino validation through shared `executeReload` (`session.Snapshot` validation against `inst.Casino`) |
| Technical Constraints (Go 1.27.1, chromedp, no secrets) | Pass | Pass | Zero new Go dependencies; cookies flow strictly over `0600` Unix socket + anonymous stdin pipe; `logfmt` redacts `snap.CookieSecrets()` across monitor, reload helper, and replacement worker |
| Delivery Workflow: Artifacts | Pass | Pass | Includes `research.md` (5 design decisions with alternatives), `data-model.md` (additive `last_auto_reload_at` registry field, `MemoryMonitor`, state machine), and `contracts/` (`status-and-start-cli.md`, `worker-auto-reload.md`). Omits `quickstart.md` because default & slow automated tests prove the feature. |
| Delivery Workflow: Fast Default Tests (`go test ./...`) | Pass | Pass | All unit tests (`MemoryMonitor`, cooldown, `noteFor`) and seeded CLI integration tests (help, `status` NOTE, `worker auto-reload` CAS/stop-race/rollback/secrets) run without Chrome; live Chrome E2E tests use `//go:build slow`. |

## Project Structure

### Documentation (this feature)

```text
specs/032-ram-usage-automatic-reload/
├── spec.md                                      # Feature specification (complete)
├── plan.md                                      # This file (/speckit-plan output)
├── research.md                                  # Phase 0 architectural decisions
├── data-model.md                                # Phase 1 registry/monitor entities & state machine
├── contracts/
│   ├── status-and-start-cli.md                  # Operator CLI contract for start/status help, NOTE, and logs
│   └── worker-auto-reload.md                    # Internal worker auto-reload & --auto-reloaded contract
├── checklists/
│   └── requirements.md                          # Spec quality checklist (16/16 passing)
└── tasks.md                                     # Phase 2 output (/speckit-tasks)
```

*(Per constitution Delivery Workflow, `quickstart.md` is intentionally omitted because automated tests prove the feature.)*

### Source Code (repository root)

```text
internal/
├── registry/
│   └── types.go               # Add LastAutoReloadAt (*time.Time), AutoReloadCooldown (60s), NoteThresholdReloadPending, and InAutoReloadCooldown()
├── worker/
│   ├── memmonitor.go          # New: MemoryMonitor loop (poll + stateChanged wakeup, careful/betting deferral, cooldown check, secret-free logging, detached trigger) + env config helpers
│   └── run.go                 # Add AutoReloaded option to RunOptions, log `auto-reload completed`, wire stateChanged channel + start MemoryMonitor when MemoryLimitBytes > 0
└── cli/
    ├── reload.go              # Refactor runReload into shared executeReload(reloadOptions): StateStopping reloader-PID ownership + concurrent stop check, Auto mode (ExpectedOwnerPID, cooldown CAS, LastAutoReloadAt persistence, redacted instance log errors/aborts, --auto-reloaded handoff)
    ├── worker.go              # Add hidden `worker auto-reload --id --owner-pid` subcommand and `--auto-reloaded` flag on `worker run`
    ├── start.go               # Update `start --help` Long & flag descriptions for automatic reload, careful/betting deferral, and 60s cooldown
    └── status.go              # Update noteFor() to return NoteThresholdReloadPending when careful/betting & rss>=warn; update `status --help` Long text

tests/
├── unit/
│   ├── registry_test.go       # Add tests for LastAutoReloadAt JSON round-trip and InAutoReloadCooldown()
│   └── memmonitor_test.go     # New: fast deterministic unit tests for MemoryMonitor (below/at/above threshold, unavailable metrics, careful/betting deferral + clear + immediate waiting wakeup, 60s cooldown + retry, non-running/owner-mismatch exit, log de-duplication)
└── integration/
    ├── start_help_test.go     # Update help assertions for automatic reload, deferral, cooldown, and reload-pending NOTE
    ├── auto_reload_fast_test.go  # New: fast seeded CLI tests (no Chrome) for status NOTE values, worker auto-reload CAS/cooldown/owner-mismatch/careful-betting no-op, concurrent stop non-resurrection, pre/post-teardown log errors & rollback, secret hygiene
    └── auto_reload_slow_test.go  # New (//go:build slow): live headless E2E tests for unattended RAM reload & baseline RAM drop, deleted session file preservation, careful/betting deferral & post-waiting reload, cooldown enforcement & retry, multi-instance sibling isolation, watch teardown <5s, concurrent stop, and secret hygiene
```

**Structure Decision**: Extend existing Go packages (`internal/registry`, `internal/worker`, `internal/cli`, `tests/unit`, `tests/integration`) with one focused new file `internal/worker/memmonitor.go` and dedicated unit/integration test files. Zero new packages or external dependencies are introduced.

## Complexity Tracking

No constitution violations; no extra complexity justifications needed.
