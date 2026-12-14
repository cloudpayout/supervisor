# Research: Automatic RAM-Usage Reload

**Feature**: `specs/032-ram-usage-automatic-reload`  
**Date**: 2026-12-13

## Decision 1: Unattended Monitoring & Reload Execution Topology

- **Decision**: Run a lightweight RAM monitor goroutine inside each `supervisor worker run` process whenever `inst.MemoryLimitBytes > 0`, and trigger automatic reloads by spawning a detached internal subprocess `supervisor worker auto-reload --id <id> --owner-pid <pid>` (`Setsid: true`) that delegates to the same shared reload engine used by manual `supervisor reload <id>`.
- **Rationale**:
  - Supervisor intentionally has no persistent central daemon; each instance is owned by its own isolated detached worker process (Constitution Principles II–IV).
  - A worker cannot terminate itself (`proc.Terminate(ownPID)`) mid-teardown and then continue cleaning up Chrome, removing the profile directory, and spawning a replacement worker. Spawning a detached `worker auto-reload` helper in its own session (`Setsid: true`) lets the helper safely terminate the old worker and Chrome tree, wait for exit, delete the old profile, register the replacement row, and launch the replacement `worker run`.
  - Reusing the exact reload engine in `internal/cli/reload.go` preserves a single source of truth for `SESSION_CONFIG` capture over the `0600` Unix socket, `--session-stdin` anonymous pipe secret handoff, browser preflight, startup-option preservation, `watch` teardown within 5s, and rollback on launch failure.
  - Zero new Go dependencies and zero extra idle processes when no limited instances are running.
- **Alternatives considered**:
  - **In-process worker self-replacement (`syscall.Exec`)**: Rejected because it duplicates teardown/registration logic from `internal/cli/reload.go`, complicates `watch`/socket shutdown and Chrome process-tree cleanup, and cannot easily roll back cleanly if replacement launch fails after teardown.
  - **Central fleet-wide Supervisor daemon**: Rejected because it violates Supervisor's daemon-less per-instance worker architecture and adds daemon lifecycle, crash-recovery, and startup complexity unrelated to this feature.

## Decision 2: Concurrent `reload`, `stop`, and `reconcile` Serialization

- **Decision**: During the atomic `StateRunning -> StateStopping` CAS in `executeReload` (shared by manual `reload` and `worker auto-reload`), claim the `StateStopping` row by setting `cur.OwnerPID = os.Getpid()` and `cur.BrowserPID = 0` (keeping `oldOwnerPID` and `oldBrowserPID` locally for teardown). After terminating the old worker and Chrome tree, re-register `StateStarting` ONLY if the registry row still exists with `State == StateStopping && OwnerPID == os.Getpid()`. Also catch `SIGTERM`/`SIGINT` during teardown only after teardown finishes so a concurrent `stop` never leaves orphan browser processes or resurrects the stopped instance.
- **Rationale**:
  - Previously, `StateStopping` kept the old worker's PID, which meant a concurrent `registry.Apply` (for example from `supervisor status`) could reap the row as dead while `reload` was mid-teardown, and a concurrent `supervisor stop <id>` could delete the row only to have `reload` blindly re-insert `StateStarting` and resurrect the stopped instance.
  - With `OwnerPID = reloaderPID` and `BrowserPID = 0`:
    1. `reconcile.Plan` sees `ownerUp == true` and `BrowserPID == 0`, so `status` does NOT prematurely reap an in-flight reload; if the reloader crashes unexpectedly, `ownerUp` becomes `false` and `reconcile.Plan` reaps it cleanly.
    2. The old worker's `defer removeOwned(reg, id, oldWorkerPID)` sees `OwnerPID != oldWorkerPID` and does not delete the in-flight reload row.
    3. A concurrent manual `reload` or second `worker auto-reload` sees `State == StateStopping != StateRunning` and exits cleanly without touching the instance.
    4. A concurrent `supervisor stop <id>` deletes the row and kills `reloaderPID` + profile Chrome processes; even if the reloader reaches the second `store.Update`, finding the row missing or owned by another PID causes it to abort without launching a new worker.
- **Alternatives considered**:
  - **Separate per-instance lockfile alongside the registry**: Rejected because the registry already uses a cross-process flock (`store.Update`), and a second lockfile risks lock-ordering deadlocks or stale lock cleanup bugs.
  - **Leaving `OwnerPID` as the old worker PID and blindly re-inserting**: Rejected because it allows concurrent `supervisor stop <id>` to be silently undone (resurrected) by an in-flight automatic reload (violating FR-008).

## Decision 3: Cooldown Persistence & Testability

- **Decision**: Persist `LastAutoReloadAt *time.Time` (`json:"last_auto_reload_at,omitempty"`) on `registry.Instance` under `SchemaVersionV2`. Enforce a default `AutoReloadCooldown = 60 * time.Second` both in the worker monitor (before spawning `worker auto-reload`) and inside `executeReload`'s atomic CAS (preventing concurrent trigger races). On automatic reload, set `LastAutoReloadAt = &now` on the replacement row; on manual `supervisor reload`, preserve `inst.LastAutoReloadAt`. Support internal test-only environment overrides `SUPERVISOR_MEMORY_POLL_INTERVAL` (default `2s`) and `SUPERVISOR_AUTO_RELOAD_COOLDOWN` (default `60s`) for deterministic fast/slow tests without adding operator CLI flags.
- **Rationale**:
  - Because automatic reload replaces the worker process under the same `<instance-id>`, storing `LastAutoReloadAt` in the registry ensures the replacement worker immediately knows when the prior automatic reload occurred and honors the remaining 60-second cooldown window (FR-006).
  - Existing slow tests (`TestNoteThresholdExceeded`, `TestStartSucceedsWhilePeerInMemoryWarning`) start headless instances with `--memory-limit 1M --threshold 50`; after the initial automatic reload, the replacement instance enters the 60-second cooldown window and displays `threshold exceeded` in `supervisor status`, keeping those tests green naturally.
  - Internal env overrides mirror existing repo conventions (`SUPERVISOR_STOP_ALL_PAUSE`, `SUPERVISOR_PAGE_URL`) and keep operator CLI surface untouched (Q1: A — zero new flags).
- **Alternatives considered**:
  - **In-memory cooldown only (passed as a CLI flag to the replacement worker)**: Rejected because `registry.Instance` is already the durable source of truth for per-instance metadata and lets `executeReload`'s atomic CAS check cooldown directly without extra worker flags.
  - **Reusing `ReloadedAt` as the cooldown timestamp**: Rejected because `ReloadedAt` is also set by manual `supervisor reload` and drives `StartingTimeout` (`StartingSince()`), whereas FR-006 specifically scopes cooldown to automatic reloads.

## Decision 4: Stateless `status` NOTE Derivation for Deferred Reload

- **Decision**: Derive `supervisor status` NOTE directly from `inst.State`, `metricsOK`, `rss >= inst.WarningBytes()`, and `inst.ActivityState`:
  - Below threshold (or no limit / not running / metrics unavailable): `""`
  - At or above threshold AND `inst.ActivityState` is `"careful"` or `"betting"`: `registry.NoteThresholdReloadPending` (`"threshold exceeded (reload pending)"`)
  - At or above threshold otherwise (during 60s cooldown or immediately prior to reload teardown): `registry.NoteThresholdExceeded` (`"threshold exceeded"`)
- **Rationale**:
  - `inst.ActivityState` is already kept synchronized in the registry by `worker.RunWithOptions` (`onState` callback from spec `029-states`).
  - Stateless derivation guarantees NOTE never goes stale when RAM drops back below the threshold or when `ActivityState` transitions back to `waiting`, without adding periodic registry write contention from the monitor loop.
  - Both strings contain `"threshold exceeded"`, preserving clarity and compatibility with substring assertions while making deferred pending reload unambiguous (FR-011).
- **Alternatives considered**:
  - **Persisting a mutable `AutoReloadPending bool` field in the registry**: Rejected because it adds periodic registry writes/flock contention on every monitor tick and risks stale `"reload pending"` display if memory drops between monitor ticks.

## Decision 5: Monitor Start Timing & Event-Driven Wakeup

- **Decision**: Start the worker RAM monitor goroutine only when `inst.MemoryLimitBytes > 0 && inst.WarningBytes() > 0`, immediately after the instance reaches its steady operational state:
  - For blank-page or non-Aviator instances (`!hasAviator`): immediately after `StateRunning` and the capture socket is ready.
  - For Aviator session instances (`hasAviator`): immediately after `Entry = "ready"`, initial `ActivityState` is stored in the registry, and `RunStrategy` starts.
  Wire a buffered `stateChanged chan struct{}` (capacity 1) from `onState` into the monitor so transitions back to `waiting` trigger an immediate evaluation without waiting for the next 2-second poll tick.
- **Rationale**:
  - Starting after `hasAviator` entry finishes prevents premature reloads while Chrome is still loading the game iframe and before the initial strategy `ActivityState` (`waiting` vs `careful`) is computed.
  - Waking the monitor immediately on `careful`/`betting` → `waiting` transitions ensures deferred reloads fire promptly (well inside SC-001's 45s budget) before the next qualifying streak begins.
- **Alternatives considered**:
  - **Starting monitor before `EnterAviatorForCasino` finishes**: Rejected because `ActivityState` is still empty (`null`) during `entering`, which could trigger a reload mid-game-entry before strategy state is even initialized.
  - **Polling only (no `stateChanged` channel)**: Rejected because a fast-round crash game could start a new `careful` streak within the 2-second poll interval before the monitor noticed the brief `waiting` window.
