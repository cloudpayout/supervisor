# Feature Specification: Reload Instance Command

**Feature Branch**: `031-reload-command`

**Feature Directory**: `specs/031-reload-command`

**Created**: 2026-12-13

**Status**: Draft

**Input**: User description: "a new command `supervisor reload <instance-id>` that will completely restart an instance. RAM usage increases over the time, and the user wants to restart the instance so that its RAM usage starts again like at the beginning"

## Clarifications

### Session 2026-12-13

- Q: Should the reloaded instance keep the same `<instance-id>` or receive a brand-new `<instance-id>`? → A: **Keep the same `<instance-id>`**. Existing scripts, `supervisor status`, `supervisor logs <id>`, `supervisor session info <id>`, and `supervisor stop <id>` continue referencing the same instance ID.
- Q: For an instance started from a session file, should `reload` reuse the session already held by the running instance or re-read the original session file path from disk? → A: **Reuse the active session configuration** from the running instance. Reload continues to work even if the original session file was moved or deleted after `start`, preserving the exact casino, cookies, game, and strategy the instance was running with.
- Q: How should `supervisor reload <instance-id>` behave if the instance is currently in `careful` or `betting` (from feature `029-states`)? → A: **Refuse by default** with a clear error message on standard error so imminent or active bets are not disrupted, and provide an opt-in `--force` flag to override the activity-state guard and reload immediately.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Completely restart a running instance to reset memory usage (Priority: P1)

An operator has a supervised browser automation instance that has been running for a long time and whose memory (RAM) usage has grown noticeably over time (visible in `supervisor status`). Instead of manually looking up how the instance was started, stopping it, and re-running `supervisor start` with all original flags and session arguments, the operator runs `supervisor reload <instance-id>`. Supervisor tears down the existing browser session and its accumulated state completely and launches a brand-new isolated browser session under the **same `<instance-id>`** with the same startup options and active session configuration so memory consumption starts again from a fresh baseline.

**Why this priority**: Reclaiming accumulated browser memory in a single operator action without manual teardown, reconfiguration, or breaking scripts tied to the instance ID is the core reason this feature exists.

**Independent Test**: Start a supervised instance (both a blank-page instance and a casino/game session instance on a local stand-in), inflate memory usage in the running browser above its initial baseline, optionally move or delete the original session file, run `supervisor reload <instance-id>`, and verify that the old browser session is terminated, a fresh browser session is running under the same `<instance-id>` with the same original configuration, and reported memory usage drops back near the initial startup baseline.

**Acceptance Scenarios**:

1. **Given** a running supervised instance started on a blank page (in either visible or headless mode), **When** the operator runs `supervisor reload <instance-id>`, **Then** Supervisor terminates the existing browser session and removes its temporary browser profile, launches a brand-new isolated browser session under the same `<instance-id>` with the same display mode and startup options, and returns control to the shell promptly without requiring interactive input.
2. **Given** a running supervised instance started with a casino session (including any game entry and automation strategy), even if the original session file has since been moved or deleted from disk, **When** the operator runs `supervisor reload <instance-id>` while the instance is not in `careful` or `betting`, **Then** Supervisor completely tears down the prior browser session and starts a fresh browser session under the same `<instance-id>` using the instance's active session configuration, display mode, lightweight preference, and memory-warning policy so the instance returns to active operation with fresh-start memory usage.
3. **Given** a running instance whose memory usage has increased over time above its startup baseline, **When** the operator runs `supervisor reload <instance-id>` and the replacement browser finishes starting, **Then** the old browser processes are no longer running and `supervisor status` reports the same `<instance-id>` with memory usage consistent with a newly started instance rather than the accumulated prior footprint.
4. **Given** a running instance is reloaded while other supervised instances are running concurrently, **When** `supervisor reload <instance-id>` completes, **Then** only the targeted instance is restarted and all other instances continue running uninterrupted with their own isolated browser profiles and sessions unchanged.

---

### User Story 2 - Protect active automation and handle invalid reload targets safely (Priority: P1)

An operator or automated maintenance script may invoke `supervisor reload` with missing arguments, an unknown or already-stopped instance ID, an instance that is not yet running, or a strategy-backed instance that is currently about to bet (`careful`) or actively betting (`betting`). Supervisor must refuse unsafe or invalid reloads clearly without disturbing the running instance, while giving operators an explicit `--force` flag when they intentionally want to override the `careful`/`betting` protection.

**Why this priority**: Reload is a destructive restart operation; predictable argument validation, refusal handling, and safety protection around imminent or active bets prevent accidental financial or operational disruption.

**Independent Test**: Invoke `supervisor reload` with no argument, multiple arguments, a blank argument, an unknown ID, a stopped instance ID, a `starting` instance ID, and a strategy-backed instance in `careful` and `betting` states (both without `--force` and with `--force`); verify clear non-interactive behavior, errors on standard error only, zero unintended side effects on refusals, and successful immediate reload when `--force` is passed.

**Acceptance Scenarios**:

1. **Given** `supervisor reload` is invoked with no instance ID, more than one positional argument, an unknown flag, or a whitespace-only ID, **When** the command runs, **Then** it does not read from standard input, prints a clear usage error to standard error explaining that an instance ID is required, leaves standard output empty, exits with a usage-error code, and modifies no running instances.
2. **Given** an instance ID that is not tracked (unknown or already stopped after reconciliation), **When** the operator runs `supervisor reload <instance-id>`, **Then** the command fails with a clear not-found error on standard error, leaves standard output empty, and starts no new browser instance.
3. **Given** a tracked instance that is not currently running (for example still `starting` or `stopping`), **When** the operator runs `supervisor reload <instance-id>`, **Then** the command fails with a clear message stating that the instance is not running, leaves standard output empty, and leaves the tracked instance untouched.
4. **Given** a running strategy-backed instance whose activity state is `careful` or `betting`, **When** the operator runs `supervisor reload <instance-id>` without `--force`, **Then** Supervisor refuses the reload, exits non-zero with a clear error message on standard error naming the active state and mentioning `--force`, leaves standard output empty, and keeps the instance running undisturbed.
5. **Given** a running strategy-backed instance whose activity state is `careful` or `betting`, **When** the operator runs `supervisor reload <instance-id> --force` (or `supervisor reload --force <instance-id>`), **Then** Supervisor overrides the activity-state guard and performs the full reload immediately under the same `<instance-id>`.

---

### User Story 3 - Preserve clean operator workflow, side-channel hygiene, and discoverability (Priority: P2)

An operator who uses other Supervisor commands (`status`, `watch`, `screenshot`, `logs`, `session info`, `game scores`, `stop`) alongside `reload` needs clear CLI help, continuity of instance ID across all commands, clean teardown of attached live views when an instance restarts, consistent behavior across headed and headless modes, and strict protection of session secrets.

**Why this priority**: Operators rely on Supervisor's CLI help to discover commands and depend on predictable interactions between `reload` and existing monitoring/inspection commands.

**Independent Test**: Run `supervisor --help` and `supervisor reload --help` to confirm command documentation including `--force`; start a `watch` stream on a running instance and run `supervisor reload <instance-id>` to confirm the watch session ends cleanly; verify `status`, `logs <id>`, `session info <id>`, `screenshot <id>`, and `stop <id>` continue working with the same `<instance-id>` and that no cookies or credentials appear in CLI output or logs.

**Acceptance Scenarios**:

1. **Given** an active `supervisor watch <instance-id>` stream is attached to a running instance, **When** the operator runs `supervisor reload <instance-id>`, **Then** the existing watch stream terminates cleanly within 5 seconds as the old browser session ends, without hanging or blocking the reload.
2. **Given** an instance originally started with specific startup options (such as headless mode, lightweight-mode override, or memory-limit warning policy), **When** the operator runs `supervisor reload <instance-id>`, **Then** the restarted instance retains all of those startup options under the same `<instance-id>` without requiring the operator to pass them again.
3. **Given** an instance started with session cookies or credentials, **When** `supervisor reload <instance-id>` runs (whether it succeeds or fails), **Then** no cookie values, credentials, or sensitive account details appear in standard output, standard error, instance logs, or tracked instance metadata, and no session secrets are left behind on disk after reload completes.
4. **Given** Supervisor is installed, **When** the operator runs `supervisor --help` and `supervisor reload --help`, **Then** root help lists `reload` alongside existing instance lifecycle commands with a concise description, and `reload --help` clearly documents the required `<instance-id>` argument, that the same instance ID is preserved, the full-restart RAM-reset behavior, the default refusal on `careful`/`betting` states, and the `--force` flag.

---

### Edge Cases

- **Concurrent reload on the same instance**: If two operators or scripts invoke `supervisor reload <instance-id>` for the same instance at nearly the same time, Supervisor MUST NOT leave duplicate instances or orphaned browser processes running; at most one replacement session runs under `<instance-id>` and the conflicting call fails cleanly.
- **Original session file moved, edited, or deleted after `start`**: Because reload reuses the active session configuration held by the running instance, moving or deleting the original session file after `start` MUST NOT cause `reload` to fail, and subsequent edits to the file on disk do not silently alter the active session during reload.
- **Launch failure after stopping old instance**: If tearing down the old browser session succeeds but launching the replacement browser fails (for example due to host resource exhaustion or a missing browser binary), Supervisor MUST exit non-zero with a clear failure message on standard error, MUST NOT leave a ghost tracked entry in `status`, and MUST NOT leave orphaned browser processes or leftover profile directories.
- **Pre-teardown failure (including `careful`/`betting` refusal or browser preflight failure)**: Whenever any precondition fails before teardown begins, Supervisor MUST abort without stopping or altering the currently running instance.
- **Instance started with `waiting` or `null` activity state**: Instances in `waiting` (strategy active, no imminent/active bet) or `null` (blank start or non-strategy session) MUST be allowed to reload without requiring `--force`.
- **Flag ordering**: Both `supervisor reload <instance-id> --force` and `supervisor reload --force <instance-id>` MUST behave identically.
- **Accumulated game scores on reload**: Because reload completely restarts the browser session, per-run accumulated scores (`supervisor game scores <instance-id>`) start fresh for the restarted run rather than carrying over multipliers from the terminated browser session (consistent with existing per-run score accumulation rules).
- **Instance log continuity**: Because the same `<instance-id>` is preserved, `supervisor logs <instance-id>` continues referencing that instance's log history across reloads, recording reload lifecycle events without exposing secrets.
- **Non-interactive execution**: `supervisor reload` never prompts on standard input and never blocks waiting for terminal input, making it safe for unattended cron jobs and maintenance scripts.
- **Platform scope**: Supported on Linux and WSL2, matching all other Supervisor commands.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Supervisor MUST expose a top-level CLI command `supervisor reload <instance-id>` that performs a full restart of a targeted supervised browser instance.
- **FR-002**: `supervisor reload` MUST require exactly one positional argument: the target instance ID. Missing, blank, whitespace-only, or extra positional arguments MUST fail as a usage error without reading from standard input and without modifying any instance.
- **FR-003**: After a successful `supervisor reload <instance-id>`, the restarted instance MUST retain the **same `<instance-id>`** so existing scripts, `supervisor status`, `supervisor logs <id>`, `supervisor session info <id>`, `supervisor screenshot <id>`, `supervisor game scores <id>`, `supervisor watch <id>`, and `supervisor stop <id>` continue operating on that same ID without needing a new identifier.
- **FR-004**: When reloading an instance that was started with a session file (casino, cookies, game, and strategy), Supervisor MUST reuse the **active session configuration** already held by the running instance rather than re-reading the original session file from disk, so reload succeeds with the exact active session even if the original session file was moved or deleted after `start`.
- **FR-005**: Reload MUST preserve all original startup options of the targeted instance automatically without requiring the operator to re-specify them, including display mode (visible window vs. headless), lightweight-mode preference, and memory-limit warning policy (limit and threshold).
- **FR-006**: When the targeted instance is a strategy-backed run currently in activity state `careful` or `betting`, `supervisor reload <instance-id>` MUST refuse the reload by default, exit non-zero with a clear error message on standard error indicating the active state and that `--force` can override it, leave standard output empty, and leave the running instance undisturbed.
- **FR-006a**: `supervisor reload` MUST accept an optional boolean `--force` flag (valid before or after `<instance-id>`). When `--force` is provided, Supervisor MUST bypass the `careful`/`betting` activity-state refusal and proceed with the full reload immediately. `--force` MUST NOT bypass usage validation, unknown-ID checks, or not-running checks.
- **FR-007**: Reload MUST perform a complete teardown of the targeted instance's existing browser process tree, background owner, and isolated browser profile directory before launching a brand-new browser process with a fresh, empty isolated profile directory so accumulated browser RAM is reclaimed and starts again at fresh-start levels.
- **FR-008**: Reload MUST support both blank-page instances (started without a session file) and casino/game/strategy session instances, across both visible-window and headless modes.
- **FR-009**: Before executing reload, Supervisor MUST reconcile tracked instances using the same rules as other instance-targeting commands. If the target ID is not found (or already stopped after reconciliation), `reload` MUST fail with a clear not-found error on standard error, produce no success output on standard output, and MUST NOT launch a new instance.
- **FR-010**: If the target ID exists in the tracked set but is not currently in the `running` state (for example `starting` or `stopping`), `reload` MUST refuse the operation with a clear not-running error on standard error, produce no success output on standard output, and leave the existing instance untouched.
- **FR-011**: Reloading one instance MUST NOT stop, restart, alter, or leak cookies/storage into any other concurrently running supervised instance.
- **FR-012**: If an active `watch` live view is attached to the targeted instance when `reload` runs, the existing watch session MUST end cleanly within 5 seconds as the prior browser session is torn down, and MUST NOT block or prevent the reload.
- **FR-013**: Whenever a pre-teardown check fails (usage error, unknown ID, not-running state, browser preflight error, inability to obtain active session configuration, or `careful`/`betting` refusal without `--force`), the existing running instance MUST remain running and unaltered.
- **FR-014**: If teardown succeeds but launching the replacement browser instance fails, Supervisor MUST exit non-zero with a clear failure message on standard error, MUST NOT leave a stale tracked entry or orphaned browser/owner processes, and MUST clean up any partially created profile directory.
- **FR-015**: Reload output, error messages, instance logs, and tracked metadata MUST NOT expose session cookies, credentials, or sensitive account details, and transferring the active session configuration across reload MUST NOT leave persistent plaintext secrets on disk.
- **FR-016**: Root help (`supervisor --help`) MUST list `reload` alongside existing operator commands (`start`, `status`, `stop`, etc.), and `supervisor reload --help` MUST document the required `<instance-id>` argument, that the same instance ID is preserved, the full-restart RAM-reset behavior, preserved startup options, default refusal on `careful`/`betting` states, and the `--force` flag.
- **FR-017**: Default automated tests MUST verify reload behavior (blank instance, session/stand-in instance including after deleting the original session file, preserved startup options, same instance ID, memory/process replacement, `careful`/`betting` refusal and `--force` override, other refusal cases, and concurrent-instance isolation) using local stand-in environments without hitting live casino hosts.

### Key Entities

- **Supervised Instance**: A tracked browser automation run identified by a stable instance ID preserved across reloads, holding lifecycle state (`starting`, `running`, `stopping`, `stopped`), startup options (display mode, lightweight preference, memory-warning policy), optional casino/game/strategy association, activity state (`waiting`, `careful`, `betting`, or `null`), isolated browser profile, and live resource metrics.
- **Active Session Configuration**: The runtime session parameters (casino, cookies, game, strategy) currently held by a running instance, preserved across a reload without requiring the original session file to remain on disk and without persisting plaintext secrets.
- **Reload Operation**: A single operator-triggered full lifecycle reset of one running instance: validate target and preconditions (including activity-state safety unless `--force` is set), capture active session configuration, terminate the old browser session and discard its profile, and launch a fresh isolated browser session under the same `<instance-id>` with all preserved options.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In at least 19 of 20 trials on a running headless stand-in instance, `supervisor reload <instance-id>` terminates the previous browser session, starts a replacement browser session under the exact same `<instance-id>` with all original options preserved, and returns control to the shell within 30 seconds without manual intervention.
- **SC-002**: After reloading an instance whose memory footprint was artificially inflated above its fresh-start baseline on a stand-in page, reported RAM in `supervisor status` drops back to within 20% of a newly started instance's baseline memory usage in 100% of test trials, and zero processes from the previous browser run remain alive.
- **SC-003**: In 100% of test trials where a session-backed instance's original session file is deleted after `start`, `supervisor reload <instance-id>` still restores the active session and resumes normal operation under the same `<instance-id>`.
- **SC-004**: In 100% of test trials on a strategy-backed stand-in instance in `careful` or `betting` state, `supervisor reload <instance-id>` without `--force` refuses cleanly without disturbing the running instance, while `supervisor reload <instance-id> --force` reloads immediately.
- **SC-005**: 100% of invalid reload invocations (missing ID, extra arguments, blank ID, unknown ID, already-stopped ID, or non-running ID) exit non-zero with a clear error on standard error, empty standard output, and zero impact on running instances.
- **SC-006**: In 100% of multi-instance tests (2 or more concurrent instances), reloading one instance leaves all sibling instances running continuously with unchanged sessions and zero cross-instance cookie or storage leakage.
- **SC-007**: In 100% of trials where a local `watch` stream is active on the targeted instance, the old watch session ends within 5 seconds of `reload` starting without hanging the reload command.
- **SC-008**: 100% of reload executions (success and failure paths) expose zero known test cookie or credential values across standard output, standard error, instance logs, tracked metadata, and leftover files on disk.

## Assumptions

- `supervisor reload` targets a single `<instance-id>` per invocation in v1; bulk reload (`reload all`) is out of scope unless requested in a future amendment.
- Once teardown finishes and the replacement browser launch begins, `reload` returns promptly after registration (mirroring `supervisor start`), rather than blocking until full casino/game entry completes; operators observe transition from `starting` to `running` via `supervisor status` and `supervisor session info`.
- Because `<instance-id>` is preserved, `supervisor session info <instance-id>` retains the instance's original start timestamp (`date`) and `supervisor logs <instance-id>` retains prior log history with reload events appended.
- Per-run accumulated Aviator scores (`supervisor game scores <instance-id>`) reset with the new browser run, consistent with feature 025's rule that score accumulation is scoped to one supervised browser run.
- Reload applies to Linux and WSL2 environments only, consistent with all other Supervisor commands.
- Default automated tests run headless against local stand-in servers without live casino network calls, complying with the repository Constitution's fast-default test gate.
