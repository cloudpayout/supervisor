# Contract: Internal Worker Automatic Reload Subcommand

**Feature**: `specs/032-ram-usage-automatic-reload`  
**Applies to**: Hidden internal commands `supervisor worker auto-reload` and `supervisor worker run`

## 1. `supervisor worker auto-reload` (Hidden Internal Subcommand)

Spawned detached (`Setsid: true`, stdout/stderr redirected to `/dev/null`) by a running worker's `MemoryMonitor` when aggregated RAM reaches or exceeds `inst.WarningBytes()` outside cooldown and outside `careful`/`betting`.

### Invocation

```text
supervisor worker auto-reload --id <instance-id> --owner-pid <pid>
```

| Flag | Required | Type | Description |
| ---- | -------- | ---- | ----------- |
| `--id` | Yes | `string` | Target instance ID |
| `--owner-pid` | Yes | `int` | Expected `OwnerPID` of the worker triggering the automatic reload |

### Behavior & Guarantees

1. **Hidden from operator help**: Registered under the hidden `worker` parent command; does not appear in `supervisor --help`.
2. **Benign no-op conditions** (exit `0`, no error logged, running instance untouched):
   - Instance row no longer exists or `State != StateRunning`.
   - `inst.OwnerPID != --owner-pid` (a concurrent manual `reload` or `stop` already superseded this owner).
   - `inst.MemoryLimitBytes == 0` or `inst.InAutoReloadCooldown(now, cooldown)` is `true`.
   - `inst.ActivityState` is `"careful"` or `"betting"` (closes TOCTOU race between monitor sample and CAS).
3. **Pre-teardown failure** (preflight failure, `SESSION_CONFIG` socket dial/decode error, session mismatch):
   - Leaves existing `running` instance untouched.
   - Appends redacted `ERROR` entry `auto-reload failed before teardown: <reason>` to `inst.LogPath`.
   - Exits non-zero (`1`).
4. **Atomic teardown & re-registration**:
   - Claims the row via flock-protected `store.Update`: transitions `StateRunning -> StateStopping`, sets `OwnerPID = os.Getpid()`, `BrowserPID = 0`.
   - Terminates `oldOwnerPID`, `oldBrowserPID`, `KillByProfile(oldProfileDir)`, removes `oldProfileDir`, removes capture socket.
   - Verifies in the second `store.Update` that the row still exists with `State == StateStopping && OwnerPID == os.Getpid()`; if removed concurrently by `supervisor stop`, logs `auto-reload aborted: instance stopped concurrently` and exits `0` without launching a replacement worker.
   - Writes replacement `StateStarting` row preserving `ID`, `CreatedAt`, `ProfileDir`, `LogPath`, `Headless`, `Casino`, `MemoryLimitBytes`, `MemoryThresholdPercent`, `Lightweight`, setting `ReloadedAt = &now` and `LastAutoReloadAt = &now`.
   - Spawns detached `supervisor worker run --id <id> --log-path <logPath> --reloaded --auto-reloaded [--headless] [--session-stdin]`, transferring any `session.Snapshot` solely over an anonymous stdin pipe.
5. **Post-teardown failure** (directory creation, worker spawn, or stdin pipe transfer error):
   - Executes `rollbackStart` (removes registry row and partial profile directory; terminates spawned child if started).
   - Appends redacted `ERROR` entry `auto-reload failed after teardown: <reason>` to `inst.LogPath`.
   - Exits non-zero (`1`).
6. **Secret hygiene**:
   - Never prints to stdout; never writes cookies/credentials to disk, argv, env, registry, or logs (any `FileLog` opened by `worker auto-reload` is initialized with `snap.CookieSecrets()` once decoded).

## 2. `supervisor worker run` Addition (Hidden Flag)

| Flag | Default | Description |
| ---- | ------- | ----------- |
| `--auto-reloaded` | `false` | Marks that this replacement worker was spawned by an automatic RAM-usage reload; appends `auto-reload completed` (`NOTICE`) to `inst.LogPath` once the worker registers `StateRunning`. |
