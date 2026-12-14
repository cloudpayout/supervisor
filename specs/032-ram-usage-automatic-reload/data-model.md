# Data Model: Automatic RAM-Usage Reload

**Feature**: `specs/032-ram-usage-automatic-reload`  
**Date**: 2026-12-13

## 1. Registry Schema Addition (`internal/registry/types.go`)

Additive field on `registry.Instance` under existing `SchemaVersionV2` (backward-compatible with legacy registry rows via `omitempty`):

| Field | Go Type | JSON Tag | Semantics & Validation |
| ----- | ------- | -------- | ---------------------- |
| `LastAutoReloadAt` | `*time.Time` | `last_auto_reload_at,omitempty` | UTC timestamp of the most recent automatic RAM-usage reload for this `<instance-id>`. `nil` until the first automatic reload executes. Updated to `&now` when an automatic reload registers the replacement `StateStarting` row; preserved across manual `supervisor reload`. |

### Existing Fields Reused (Unchanged)

- `ID` (`string`): Stable `<instance-id>` preserved across automatic reloads (FR-004).
- `State` (`State`): `starting`, `running`, `stopping`, `stopped`.
- `CreatedAt` (`time.Time`): Original start timestamp, preserved across reloads.
- `ReloadedAt` (`*time.Time`): Most recent reload timestamp (manual or automatic), drives `StartingSince()` for `StartingTimeout`.
- `OwnerPID` / `BrowserPID` (`int`): Process IDs; during `StateStopping` of a reload, `OwnerPID` is temporarily set to the reloader process PID and `BrowserPID` is set to `0` so reconciliation does not prematurely reap an in-flight reload while concurrent `stop` still cleanly removes/terminates it.
- `ActivityState` (`string`): `"waiting"`, `"careful"`, `"betting"`, or `""` (empty = `null`).
- `MemoryLimitBytes` (`uint64`): Parsed `--memory-limit` in bytes (MiB-based). `0` means no limit and automatic reload is disabled.
- `MemoryThresholdPercent` (`int`): Effective `--threshold` (`1`–`100`, defaulting to `100` when `--memory-limit` is set alone).
- `Headless`, `Lightweight`, `Casino`, `ProfileDir`, `LogPath`: Preserved verbatim across automatic reloads.

### Constants & Helper Methods (`internal/registry/types.go`)

- `NoteThresholdExceeded = "threshold exceeded"` (existing)
- `NoteThresholdReloadPending = "threshold exceeded (reload pending)"` (new, FR-011)
- `AutoReloadCooldown = 60 * time.Second` (new, FR-006)
- `(inst Instance) WarningBytes() uint64` (existing): `floor(MemoryLimitBytes * MemoryThresholdPercent / 100)`, `0` when unlimited.
- `(inst Instance) InAutoReloadCooldown(now time.Time, cooldown time.Duration) bool` (new): returns `true` iff `inst.LastAutoReloadAt != nil && cooldown > 0 && now.Sub(*inst.LastAutoReloadAt) < cooldown`.

## 2. Runtime Entities

### `MemoryMonitor` (`internal/worker/memmonitor.go`)

Per-worker background monitor running only when `inst.MemoryLimitBytes > 0 && inst.WarningBytes() > 0`:

| Attribute | Type | Purpose |
| --------- | ---- | ------- |
| `Store` | `registry.Store` | Read current `registry.Instance` (`State`, `OwnerPID`, `ActivityState`, `LastAutoReloadAt`, `MemoryLimitBytes`, `MemoryThresholdPercent`). |
| `ID` | `string` | Instance ID being monitored. |
| `OwnerPID` | `int` | Current worker PID; loop exits if registry row is gone or owned by a different PID. |
| `PollInterval` | `time.Duration` | Periodic evaluation interval (default `2s`, test override `SUPERVISOR_MEMORY_POLL_INTERVAL`). |
| `Cooldown` | `time.Duration` | Minimum interval between automatic reloads (default `60s`, test override `SUPERVISOR_AUTO_RELOAD_COOLDOWN`). |
| `StateChanged` | `<-chan struct{}` | Event signal fired when strategy transitions to `waiting`, enabling immediate post-deferral evaluation. |
| `Sample` | `func() (uint64, bool)` | Returns aggregated RSS bytes and availability flag (default `metrics.Aggregate(ownerPID, browserPID)`). |
| `Trigger` | `func(context.Context) error` | Spawns detached `supervisor worker auto-reload` (injectable in unit tests). |
| `Now` | `func() time.Time` | Clock function (injectable in unit tests). |
| `LogNotice` / `LogError` | `func(string)` | Secret-redacted instance log writers. |

Internal de-duplication state (in-memory only, prevents log spam across 2-second ticks):
- `deferred bool`: Whether a `careful`/`betting` deferral is currently active.
- `deferredState string`: The activity state (`"careful"` or `"betting"`) last logged for deferral.

### `reloadOptions` (`internal/cli/reload.go`)

Unified parameter struct for `executeReload(opts reloadOptions) error`:

| Field | Type | Manual `reload` | Automatic `worker auto-reload` |
| ----- | ---- | --------------- | ------------------------------ |
| `ID` | `string` | CLI positional arg | `--id` flag |
| `Force` | `bool` | `--force` flag | Always `false` |
| `Auto` | `bool` | `false` | `true` |
| `ExpectedOwnerPID` | `int` | `0` (unused) | `--owner-pid` flag |
| `Cooldown` | `time.Duration` | `0` (unused) | Effective cooldown (`60s` default) |

## 3. Lifecycle State Transitions

```text
StateRunning (OwnerPID=oldWorker, MemoryLimitBytes>0)
  │
  ├─ rss < WarningBytes() ──────────────────────────► stay StateRunning (clear deferred if set; NOTE="")
  │
  ├─ rss >= WarningBytes() && ActivityState in {careful, betting}
  │    └────────────────────────────────────────────► stay StateRunning (log deferral once; NOTE="threshold exceeded (reload pending)")
  │
  ├─ rss >= WarningBytes() && ActivityState in {waiting, ""} && InAutoReloadCooldown
  │    └────────────────────────────────────────────► stay StateRunning (hold off; NOTE="threshold exceeded")
  │
  └─ rss >= WarningBytes() && ActivityState in {waiting, ""} && !InAutoReloadCooldown
       │
       ▼  (worker spawns detached `worker auto-reload --id <id> --owner-pid <oldWorker>`)
       │
       ├─ Pre-teardown checks (preflight, SESSION_CONFIG fetch) fail
       │    └───────────────────────────────────────► log ERROR to inst.LogPath; stay StateRunning (oldWorker untouched)
       │
       ├─ Atomic CAS (`store.Update`):
       │    requires State==StateRunning && OwnerPID==oldWorker && !careful/betting && !InAutoReloadCooldown
       │    sets State=StateStopping, OwnerPID=reloaderPID, BrowserPID=0
       │    (if CAS precondition fails -> benign no-op exit; no teardown)
       │
       ▼  (teardown: terminate oldWorker, oldBrowser, KillByProfile, RemoveProfile, unlink socket)
       │
       ├─ Concurrent `supervisor stop <id>` deleted the row during teardown
       │    └───────────────────────────────────────► second `store.Update` finds row missing/different owner -> log notice & abort (no resurrection)
       │
       ├─ Second `store.Update` writes StateStarting (same ID, CreatedAt, options; ReloadedAt=&now; LastAutoReloadAt=&now)
       │    and spawns detached `worker run --id <id> --log-path <log> --reloaded --auto-reloaded [--headless] [--session-stdin]`
       │    ├─ Launch/pipe write fails ─────────────► rollbackStart (delete row & profile), log ERROR to inst.LogPath
       │    └─ Launch succeeds ─────────────────────► new worker transitions to StateRunning, logs `auto-reload completed`
```
