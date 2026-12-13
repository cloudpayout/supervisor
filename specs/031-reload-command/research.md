# Research: Reload Instance Command

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-12-13

## 1. Active Session Configuration Handoff Across Reload (FR-004, FR-015)

- **Decision**: Add a read-only `SESSION_CONFIG` request to the existing per-instance 0600 Unix domain socket (`internal/worker/capture.go`), returning a JSON `session.Snapshot` (`has_session`, `casino`, `cookies`, `prefs`, optional `page_override`) held in memory by the running worker. When `supervisor reload <id>` spawns the replacement `supervisor worker run` process, pass that serialized JSON payload over an anonymous OS pipe attached to child `stdin` (`--session-stdin` hidden flag), closed immediately after transfer.
- **Rationale**:
  - Satisfies **FR-004**: reload reuses the exact active session (casino, cookies with resolved `Expires`, currency/demo/locale/auto-cashout/strategy) even if the original session file on disk was moved, edited, or deleted after `start`.
  - Satisfies **FR-015** and Constitution Technical Constraints: zero plaintext cookies or credentials are ever written to disk (not in `instances.json`, not in temp files, not in logs) and zero secrets appear in `/proc/<pid>/cmdline` or `/proc/<pid>/environ`.
  - Reuses the existing authenticated-by-filesystem-mode (`0700` dir, `0600` socket) worker IPC channel already proven for `CAPTURE`, `SCORES`, `BALANCE`, `HTML_SAVE`, and `WATCH_*`.
  - For blank-page instances (`inst.Casino == ""`), no session snapshot is needed; the replacement worker launches directly with no session flags, just like `supervisor start`.
  - For `SUPERVISOR_PAGE_URL` stand-in test runs, storing optional `page_override` inside `session.Snapshot` when set at worker startup ensures `reload` reconnects to the exact stand-in URL even if `SUPERVISOR_PAGE_URL` is omitted from the `reload` environment, while remaining empty in production so `casino.StartURL` is used.
- **Alternatives considered**:
  - *Store session path in `instances.json` and re-read on reload*: Rejected — violates user decision Q2 (fails when the original file is moved/deleted, and violates `005` FR-006 which forbids storing session paths in the registry).
  - *Write a 0600 temporary session file for the replacement worker*: Rejected — risks leaving plaintext cookies on disk if the process crashes or is `SIGKILL`ed before unlinking, violating FR-015.
  - *Pass cookies via CLI flags or environment variables*: Rejected — exposes secrets in `/proc/<pid>/cmdline` or `/proc/<pid>/environ`.

## 2. Full Process Replacement vs. In-Worker Browser Restart (FR-007, FR-012, SC-002)

- **Decision**: Terminate both the old background worker process (`OwnerPID`) and the old Chrome browser process tree (`BrowserPID` + `KillByProfile`), delete the old isolated profile directory and capture socket, and spawn a brand-new detached worker process (`setsid`) with a fresh profile directory under the same `<instance-id>`.
- **Rationale**:
  - Completely resets both Chrome RSS (renderer/GPU/utility processes and profile cache/disk state) and Go worker heap/goroutines (`ScoresBinding`, `WatchGate`, CDP sessions, observers) back to exact fresh-start baseline levels (SC-002).
  - Guarantees any attached `supervisor watch <id>` HTTP/MJPEG stream terminates cleanly within 5 seconds because the old worker closes its socket and exits (FR-012, SC-007).
  - Guarantees per-run accumulated scores (`supervisor game scores <id>`) start fresh for the new browser run (`025` FR-005).
  - Reuses the existing detached worker launch path (`start.go` / `worker.Run`), keeping startup behavior identical across `start` and `reload`.
- **Alternatives considered**:
  - *Keep the same worker process alive and send a `RELOAD` command over the Unix socket to restart Chrome internally*: Rejected — leaves worker-process heap/state accumulated, complicates concurrent shutdown of strategy goroutines/observers/watch sessions, and cannot recover from worker-side memory growth or stuck worker state.

## 3. Same-ID Lifecycle Safety, Concurrency Serialization, and `StartingTimeout` (FR-003, FR-010, FR-013, FR-014)

- **Decision**:
  1. **Pre-teardown validation before any mutation**: Reconcile registry (`registry.Apply`), verify target exists and `State == StateRunning`, enforce `!force => ActivityState != "careful" && ActivityState != "betting"`, run browser preflight (`PreflightHeadless` or `Preflight`), and fetch `SESSION_CONFIG` from the live worker (when `inst.Casino != ""`). Any failure aborts with the running instance untouched (FR-013).
  2. **Atomic CAS transition to `StateStopping`**: Re-acquire exclusive registry lock (`store.Update`), re-verify the row still exists, `State == StateRunning`, `OwnerPID` matches the pre-flight snapshot, and (unless `--force`) `ActivityState` has not transitioned into `careful` or `betting`. Atomically set `State = registry.StateStopping`. This serializes concurrent `reload <id>` invocations so a second concurrent caller sees `stopping` (or changed `OwnerPID`) and fails cleanly without spawning duplicates.
  3. **PID-guarded worker cleanup (`removeOwned`)**: Update `worker.Run`'s deferred `remove` to only delete the registry row when `inst.OwnerPID == 0 || inst.OwnerPID == os.Getpid()`, eliminating any possibility that a slow-exiting old worker deletes a newly registered replacement row under the same ID.
  4. **Add `ReloadedAt *time.Time` on `registry.Instance`**: Preserve `CreatedAt` (so `supervisor session info <id>` keeps the original `date`), set `ReloadedAt = &now` when re-registering `StateStarting`, and update `registry.Plan` to measure `StartingTimeout` (60s) from `inst.StartingSince()` (`ReloadedAt` when non-nil, else `CreatedAt`). Without this, reloading an instance older than 60 seconds would be immediately reaped as a timed-out `starting` row!
  5. **Exclusive-lock profile creation**: Run `browser.EnsureDirs(profile)` inside Phase 3's `store.Update` exclusive lock (mirroring `start.go`), ensuring mutual exclusion with any concurrent `status` call running `registry.Apply`'s `browser.RemoveProfile`.
- **Rationale**: Eliminates every race condition between concurrent `reload`, `status`, `stop`, and the exiting worker's `defer` without introducing new lock files or daemons.
- **Alternatives considered**:
  - *Overwrite `CreatedAt = now` on reload*: Rejected — alters `supervisor session info <id>` `date` contrary to spec Assumptions.
  - *Skip `StateStopping` CAS and kill immediately*: Rejected — allows two concurrent `reload` calls to race through teardown and launch duplicate workers/profiles for the same ID, and creates a TOCTOU window where an instance enters `careful`/`betting` during socket fetch.
