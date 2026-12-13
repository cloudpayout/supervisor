# Data Model: Reload Instance Command

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-12-13

## 1. Registry Entity Amendment (`internal/registry`)

### `registry.Instance` (amended)

Adds one optional field to `registry.Instance` in `internal/registry/types.go` (backward-compatible with existing `instances.json` files):

| Field | Go Type | JSON Tag | Purpose & Rules |
| ----- | ------- | -------- | --------------- |
| `ReloadedAt` | `*time.Time` | `json:"reloaded_at,omitempty"` | UTC timestamp set when `supervisor reload <id>` resets the instance row to `starting`. Absent (`nil`) on never-reloaded instances. |

**Helper method**:
- `func (inst Instance) StartingSince() time.Time`: returns `*inst.ReloadedAt` when `inst.ReloadedAt != nil`, otherwise `inst.CreatedAt`.
- `registry.Plan` uses `now.Sub(inst.StartingSince()) > StartingTimeout` for `StateStarting` timeout evaluation, while `supervisor session info <id>` continues formatting `inst.CreatedAt` as `date`.

**Fields preserved across reload**:
- `ID` (exact same instance ID)
- `CreatedAt` (original registration timestamp)
- `ProfileDir` (path reused after old profile directory is completely deleted and recreated empty)
- `LogPath` (existing append-only log file retained; reload events appended)
- `Headless` (`*bool`)
- `Lightweight` (`*bool`)
- `Casino` (registered lowercase casino identifier, or empty for blank start)
- `MemoryLimitBytes` (`uint64`)
- `MemoryThresholdPercent` (`int`)

**Fields reset on reload (fresh `starting` row)**:
- `State` = `StateStarting`
- `ReloadedAt` = `&now` (UTC)
- `OwnerPID` = `0`
- `BrowserPID` = `0`
- `LastSeenAt` = `nil`
- `Entry` = `""` (worker sets `"entering"` -> `"ready"` after launching fresh browser)
- `Strategy` = `""` (worker restores bundled strategy name once entry completes)
- `ActivityState` = `""` (reports `state: null` in `session info` until strategy evaluation restarts)

## 2. Runtime Session Snapshot (`internal/session`)

### `session.Snapshot` (new, in-memory / pipe only — NEVER persisted to disk)

Represents the active session configuration transferred from the running worker (`SESSION_CONFIG` socket response) to the replacement worker (`--session-stdin` pipe):

| Field | Go Type | JSON Tag | Validation / Rules |
| ----- | ------- | -------- | ------------------ |
| `HasSession` | `bool` | `json:"has_session"` | `false` for blank-page starts; `true` for session-file starts. |
| `Casino` | `string` | `json:"casino,omitempty"` | Registered lowercase casino ID; required and validated against `casino.Lookup` and `inst.Casino` when `HasSession` is `true`. |
| `Cookies` | `[]Cookie` | `json:"cookies,omitempty"` | Active cookies (with resolved `Expires` timestamps); must have `>= 1` cookie with non-empty `Name` and `Value` when `HasSession` is `true`. Values are registered with `logfmt.Open` for redaction and never logged or persisted. |
| `Prefs` | `PlayPreferences` | `json:"prefs,omitempty"` | Active `Currency`, `Demo`, `Locale`, `AutoCashout`, and `Strategy`. |
| `PageOverride` | `string` | `json:"page_override,omitempty"` | Optional loopback override captured when `SUPERVISOR_PAGE_URL` was active at worker start; empty in production runs. |

## 3. Instance Reload State Transitions

```text
  [running]  --(1) pre-flight & SESSION_CONFIG pass;
                   CAS check (same OwnerPID, state=running,
                   !force => activity not careful/betting)--> [stopping]
                                                                  |
             (2) Terminate old OwnerPID, BrowserPID, KillByProfile,
                 RemoveProfile, remove old socket
                                                                  |
                                                                  v
                                                              [starting]  (same ID, ReloadedAt=now,
                                                                  |        fresh empty ProfileDir,
                                                                  |        preserved startup options)
                                                                  |
                       +---(3a) worker spawn or pipe write fails--+
                       |                                          |
                       v                                          | (3b) replacement worker launches Chrome
                 [removed]                                        v
             (row deleted, profile cleaned up,                [running]  (new OwnerPID & BrowserPID,
              non-zero exit, empty stdout)                                fresh browser RAM baseline,
                                                                          entry entering -> ready)
```

### Guard & Ownership Invariants

1. **Pre-teardown immutability (FR-013)**: If any step before transition `(1)` fails, the row remains `[running]` with its original `OwnerPID`, `BrowserPID`, and browser session completely untouched.
2. **Concurrent reload exclusion**: Because transition `(1)` atomically verifies `State == StateRunning` and `OwnerPID == snapshot.OwnerPID` under `store.Update` before writing `StateStopping`, a second concurrent `reload <id>` either sees `StateStopping` / `StateStarting` (`instance not running`) or a changed `OwnerPID`, and fails without interfering.
3. **Worker ownership cleanup**: When any worker exits, its deferred registry removal (`removeOwned`) deletes the row for `id` ONLY if `doc.Instances[i].OwnerPID == 0 || doc.Instances[i].OwnerPID == os.Getpid()`.
