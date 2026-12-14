# Feature Specification: Automatic RAM-Usage Reload

**Feature Branch**: `032-ram-usage-automatic-reload`

**Feature Directory**: `specs/032-ram-usage-automatic-reload`

**Created**: 2026-12-13

**Status**: Draft

**Input**: User description: "we should reload the instances that have reached an allowed percentage RAM usage to avoid filling up the RAM in the host" slug=ram-usage-automatic-reload

This feature builds on `specs/013-optimizing-browsers` (`--memory-limit` and `--threshold`), `specs/029-states` (activity states `waiting`, `careful`, `betting`, `null`), and `specs/031-reload-command` (`supervisor reload <instance-id>`). It **supersedes** the v1 warning-only clause in `specs/013-optimizing-browsers` (FR-015) for instances started with `--memory-limit`: crossing the configured `--threshold` percentage of `--memory-limit` now triggers an automatic full reload rather than remaining warning-only.

## Clarifications

### Session 2026-12-13

- Q: What is the allowed RAM percentage measured against, and how is automatic reload configured? → A: **Reuse existing `--memory-limit` and `--threshold` (1–100%, default 100%) on `supervisor start`**. Any instance started with `--memory-limit` automatically reloads when its aggregated RAM reaches or exceeds `--threshold`% of `--memory-limit` (no new CLI flags required). Instances started without `--memory-limit` are not automatically reloaded.
- Q: When an instance reaches its allowed RAM percentage while in activity state `careful` or `betting`, what should automatic reload do? → A: **Always defer until safe (`waiting` or `null`)**. Automatic reload never disrupts an imminent or active bet, even if RAM continues growing; it marks the reload pending in `status` NOTE and instance logs, and triggers once the instance returns to `waiting` or `null` while still at or above the threshold. Operators who want to override `careful`/`betting` immediately may still run `supervisor reload <instance-id> --force`.
- Q: How should Supervisor prevent rapid reload loops if memory climbs back over the threshold shortly after an automatic reload? → A: **Cooldown only (minimum 60 seconds between automatic reloads)**. Supervisor enforces at least 60 seconds between automatic reloads of the same instance and keeps retrying on subsequent cooldown intervals whenever aggregated RAM is at or above the threshold and the activity state is safe (`waiting` or `null`), without permanently disabling automatic reload or stopping the instance.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Automatically reload an instance when it reaches its configured RAM threshold (Priority: P1)

An operator runs one or more long-lived supervised browser instances started with `--memory-limit` (and optional `--threshold`, defaulting to `100`%) on a host with finite RAM. Over time, a browser instance's aggregated memory usage climbs toward the host's limits even when the operator is not watching `supervisor status` or manually invoking `supervisor reload <instance-id>`. Supervisor continuously monitors each running limited instance in the background; as soon as aggregated memory reaches or exceeds `--threshold`% of `--memory-limit` while the instance is in a safe activity state (`waiting` or `null`), Supervisor automatically performs a full reload of that instance under the same `<instance-id>` so its memory resets back to fresh-start levels before the host fills up.

**Why this priority**: Unattended protection against gradual browser memory growth filling up host RAM—using the memory policy flags operators already configure at `start`—is the core value of this feature.

**Independent Test**: Start a supervised instance with `--memory-limit` and `--threshold` on a local stand-in environment, inflate its memory consumption to or above the effective threshold without running any manual reload command, and verify that Supervisor automatically tears down the old browser session, starts a replacement browser session under the same `<instance-id>` with all original startup options preserved, and drops reported memory usage back near the fresh-start baseline.

**Acceptance Scenarios**:

1. **Given** a running supervised instance started with `--memory-limit <size>` and optional `--threshold <pct>` whose aggregated memory is strictly below `(threshold / 100) × memory-limit`, **When** it runs normally, **Then** Supervisor does not trigger an automatic reload and the instance continues operating uninterrupted.
2. **Given** a running supervised instance started with `--memory-limit <size>` (and `--threshold <pct>`, or default `100`% when omitted) whose activity state is `waiting` or `null`, **When** its aggregated memory reaches or exceeds `(threshold / 100) × memory-limit` during unattended background monitoring, **Then** Supervisor automatically executes a full reload of that instance without requiring the operator to run `supervisor status` or `supervisor reload`, replacing the browser session under the same `<instance-id>` so memory usage returns to fresh-start levels.
3. **Given** multiple supervised instances running concurrently on the same host where only one limited instance reaches its configured RAM threshold, **When** Supervisor automatically reloads that instance, **Then** only the over-threshold instance is reloaded and all sibling instances continue running uninterrupted with their own isolated sessions and memory usage untouched.
4. **Given** a running supervised instance started without `--memory-limit`, **When** its memory grows over time, **Then** Supervisor does not automatically reload it, preserving existing behavior for unlimited instances.

---

### User Story 2 - Protect active automation and preserve session continuity across automatic reloads (Priority: P1)

Long-running supervised instances run casino game automations with active sessions, credentials, and strategies that transition through `waiting`, `careful`, and `betting`. When a limited instance crosses its RAM threshold while in `careful` or `betting`, Supervisor must never interrupt the imminent or active bet: it defers the reload until the instance returns to `waiting` or `null`. Whenever an automatic reload executes, Supervisor must preserve the exact `<instance-id>`, active session configuration (even if the original session file was moved or deleted after `start`), and all original startup options (including display mode, lightweight preference, `--memory-limit`, and `--threshold`) without ever exposing secrets.

**Why this priority**: Automatic reloads that disrupt active bets, lose session state, change instance IDs, or drop the `--memory-limit`/`--threshold` policy after the first reload would make unattended operation unsafe or ineffective.

**Independent Test**: Start a strategy-backed stand-in instance with `--memory-limit` and `--threshold`, delete the original session file, drive the instance into `careful` and `betting` while pushing memory at or above the threshold to confirm reload is deferred and the bet completes normally, then transition the instance back to `waiting` and verify Supervisor automatically reloads it under the same `<instance-id>` with the active session and memory policy intact and zero secrets exposed.

**Acceptance Scenarios**:

1. **Given** a running strategy-backed instance with `--memory-limit` whose activity state is `careful` or `betting`, **When** its aggregated memory reaches or exceeds its reload threshold (even if memory exceeds 100% of `--memory-limit`), **Then** Supervisor does not reload the instance yet, leaves strategy execution and bet placement undisturbed, records the deferral in the instance log, and shows a pending-reload threshold note in `supervisor status`.
2. **Given** a running strategy-backed instance whose automatic reload was deferred while in `careful` or `betting`, **When** the instance transitions back to `waiting` (or `null`) and its aggregated memory is still at or above its reload threshold (outside cooldown), **Then** Supervisor triggers the automatic reload promptly under the same `<instance-id>`.
3. **Given** a running strategy-backed instance whose automatic reload was deferred while in `careful` or `betting`, **When** its aggregated memory drops strictly below the reload threshold before returning to `waiting` (or `null`), **Then** the pending deferral clears without performing an unnecessary reload.
4. **Given** a running session-backed instance started with `--memory-limit` whose original session file has since been moved or deleted from disk, **When** an automatic reload executes, **Then** the restarted instance keeps the exact same `<instance-id>`, restores the active casino/game/strategy session, and retains all original startup options including `--memory-limit` and `--threshold` so subsequent memory growth is also automatically reloaded.
5. **Given** an active local `watch` stream is attached to an instance when an automatic reload executes, **When** the old browser session is torn down for reload, **Then** the watch stream terminates cleanly within 5 seconds without blocking or preventing the automatic reload.
6. **Given** an instance started with session cookies or credentials, **When** an automatic reload is evaluated, deferred, executed, or fails, **Then** no cookie values, credentials, or sensitive account details appear in logs, status output, or tracked metadata, and no persistent plaintext secrets are written to disk.

---

### User Story 3 - Enforce reload cooldown and provide clear operator observability and help (Priority: P2)

An operator managing an unattended fleet needs protection against rapid back-to-back reload thrashing when a configured `--memory-limit` / `--threshold` is close to the browser's normal footprint, while still continuing to reclaim RAM automatically at controlled intervals. The operator also needs clear visibility in `supervisor status`, `supervisor logs <instance-id>`, and CLI `--help` output into automatic reload behavior, deferred reloads, and cooldown windows.

**Why this priority**: A fixed minimum cooldown prevents tight reload loops without abandoning unattended memory protection, and clear logs, status notes, and help text let operators tune limits confidently.

**Independent Test**: Start a limited instance with a threshold low enough to be exceeded immediately after restart, verify that after the first automatic reload Supervisor waits at least 60 seconds before initiating another automatic reload (keeping the instance running and showing the threshold note in `supervisor status` during cooldown) and retries automatically once the cooldown elapses; inspect `supervisor logs <id>`, `supervisor start --help`, and `supervisor status --help` to confirm clear, accurate messaging.

**Acceptance Scenarios**:

1. **Given** an instance that just underwent an automatic RAM-usage reload, **When** its aggregated memory reaches or exceeds its threshold again within 60 seconds of that reload, **Then** Supervisor does not start another automatic reload during the 60-second cooldown window, keeps the instance running, and shows the threshold-exceeded note in `supervisor status`.
2. **Given** an instance whose aggregated memory remains at or above its threshold after the 60-second cooldown elapses and whose activity state is `waiting` or `null`, **When** the next monitoring check evaluates memory, **Then** Supervisor automatically reloads the instance again and starts a new 60-second cooldown window, continuing to retry across cooldown intervals without disabling automatic reload or stopping the instance.
3. **Given** an instance triggers, defers, completes, or encounters an error during an automatic RAM-usage reload, **When** the operator inspects `supervisor logs <instance-id>`, **Then** the instance log contains clear, timestamped entries recording the observed memory (MiB), configured threshold (MiB), and lifecycle action taken without exposing any secrets.
4. **Given** Supervisor is installed, **When** the operator runs `supervisor start --help` and `supervisor status --help`, **Then** `start --help` clearly documents that `--memory-limit` (with optional `--threshold`, default 100%) triggers automatic reload when reached, that reload defers during `careful`/`betting`, and that a 60-second cooldown applies between automatic reloads; `status --help` documents the NOTE values for threshold exceeded and deferred pending reload.

---

### Edge Cases

- **Starting, stopping, or stopped instances**: Automatic RAM-usage reload MUST NOT evaluate or trigger while an instance is in `starting`, `stopping`, or `stopped`; monitoring applies only while the instance is `running`.
- **Concurrent manual reload or stop**: If an operator runs `supervisor reload <instance-id>` (with or without `--force`) or `supervisor stop <instance-id>` at nearly the same moment an automatic reload initiates, Supervisor MUST serialize the transition so at most one replacement session runs (or the instance stops cleanly if `stop` won), with zero duplicate browsers or orphaned processes.
- **Manual `--force` reload while deferred**: When an automatic reload is deferred because the instance is in `careful` or `betting`, an operator MAY still manually override immediately using `supervisor reload <instance-id> --force` per spec `031-reload-command`.
- **Replacement launch failure during automatic reload**: If tearing down the old browser session succeeds during an automatic reload but launching the replacement browser fails (for example due to host resource exhaustion or a missing browser binary), Supervisor MUST record a clear error in the instance log, MUST NOT leave a ghost tracked entry in `supervisor status`, and MUST NOT leave orphaned browser processes or leftover profile directories.
- **Pre-teardown failure during automatic reload**: If a pre-teardown check fails before stopping the old browser session (for example inability to capture the active session configuration), Supervisor MUST keep the existing instance running, log the failure clearly, and retry on a subsequent monitoring cycle (subject to cooldown).
- **Memory metrics temporarily unavailable**: If aggregated memory cannot be read during a monitoring cycle, Supervisor MUST treat the sample as unavailable (neither zero nor over-threshold) and retry on the next cycle without triggering a spurious reload.
- **Cooldown continuity across reloads**: Because automatic reload replaces the underlying browser session under the same `<instance-id>`, the 60-second cooldown timestamp MUST persist across the reload so the newly launched session honors the remaining cooldown window and cannot immediately re-trigger a tight reload loop.
- **Multiple reloads over a long run**: Over hours or days, a limited instance MAY automatically reload many times whenever memory grows back to its threshold outside the 60-second cooldown window, preserving `<instance-id>`, original startup options, and `supervisor logs <instance-id>` history each time.
- **Accumulated game scores on automatic reload**: Consistent with manual `supervisor reload`, per-run accumulated game scores (`supervisor game scores <instance-id>`) reset with each new browser run.
- **Headed and headless support**: Automatic RAM-usage reload MUST work for both headless and visible-window instances, and for both blank-page and casino/game/strategy session instances.
- **Platform scope**: Supported on Linux and WSL2, matching all other Supervisor commands.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Supervisor MUST continuously monitor the aggregated memory usage (owner and browser process tree, on the same binary MiB basis displayed in `supervisor status`) of every `running` instance started with `--memory-limit`, completely unattended in the background without requiring any operator command (`status`, `reload`, etc.) to be active.
- **FR-002**: Automatic RAM-usage reload MUST reuse the existing `--memory-limit` and `--threshold` (1–100%, defaulting to `100` when omitted) flags on `supervisor start` with no new required CLI flags. When `--memory-limit` is configured, the instance's reload threshold MUST equal `(threshold / 100) × memory-limit`. Instances started without `--memory-limit` MUST NOT be automatically reloaded. Existing `--memory-limit` binary unit rules (`M`/`MiB`, `G`/`GiB`, rejecting `MB`/`GB`), `--threshold` validation, and `status` MEMORY `{current}/{limit}` formatting from spec `013-optimizing-browsers` MUST remain unchanged.
- **FR-003**: When a `running` instance started with `--memory-limit` reaches or exceeds its reload threshold, its activity state is `waiting` or `null`, and at least 60 seconds have elapsed since its last automatic reload, Supervisor MUST automatically execute a full instance reload equivalent to `supervisor reload <instance-id>`: terminating the existing browser process tree and temporary browser profile directory, and launching a brand-new isolated browser session with a fresh empty profile so RAM usage resets back to fresh-start levels. This requirement supersedes the v1 "MUST NOT be restarted automatically" clause of `specs/013-optimizing-browsers` FR-015 for limited instances.
- **FR-004**: An automatic RAM-usage reload MUST preserve the exact same `<instance-id>`, the active session configuration held by the running instance (even if the original session file on disk was moved or deleted after `start`), and all original startup options (display mode, lightweight preference, `--memory-limit`, and `--threshold`) across reloads.
- **FR-005**: When a `running` strategy-backed instance with `--memory-limit` reaches or exceeds its reload threshold while in activity state `careful` or `betting`, Supervisor MUST defer the automatic reload regardless of how high memory climbs, leaving active strategy evaluation and bet placement undisturbed. Once the instance returns to `waiting` or `null`, Supervisor MUST trigger the automatic reload promptly if aggregated memory is still at or above the reload threshold and outside the 60-second cooldown; if aggregated memory has dropped strictly below the threshold before becoming safe, deferral MUST clear with no reload.
- **FR-006**: Supervisor MUST enforce a minimum 60-second cooldown between automatic reloads of the same instance, persisted across the reload boundary for that `<instance-id>`. During the 60-second cooldown window, Supervisor MUST NOT initiate another automatic reload even if memory is at or above the threshold. After the 60-second cooldown expires, Supervisor MUST retry automatically on the next evaluation if memory is still at or above the threshold and the activity state is safe (`waiting` or `null`), continuing across subsequent cooldown intervals without permanently disabling automatic reload or stopping the instance.
- **FR-007**: Automatic RAM-usage reload MUST NOT evaluate or trigger while an instance is in `starting`, `stopping`, or `stopped` state, or when memory metrics for a monitoring cycle are unavailable.
- **FR-008**: Automatic RAM-usage reload MUST serialize with concurrent manual `supervisor reload <instance-id>` and `supervisor stop <instance-id>` commands so that at most one reload executes, a concurrent `stop` terminates the instance cleanly, and no duplicate instances or orphaned browser processes are created.
- **FR-009**: Automatically reloading one instance MUST affect only that instance; all sibling supervised instances MUST continue running uninterrupted with zero cross-instance cookie, profile, or session leakage.
- **FR-010**: If an active `watch` live view is attached to an instance when an automatic reload runs, the watch stream MUST end cleanly within 5 seconds and MUST NOT block or prevent the automatic reload.
- **FR-011**: In `supervisor status`, for a `running` instance with `--memory-limit`, the NOTE column MUST remain empty while aggregated memory is strictly below the reload threshold; when aggregated memory is at or above the reload threshold and reload is deferred due to `careful` or `betting`, NOTE MUST display a clear fixed pending-reload message (`threshold exceeded (reload pending)`); when aggregated memory is at or above the threshold during the 60-second cooldown window (or before reload teardown begins), NOTE MUST display `threshold exceeded`.
- **FR-012**: Supervisor MUST append clear, timestamped, secret-free entries to the instance log (`supervisor logs <instance-id>`) whenever an automatic RAM-usage reload is deferred due to `careful`/`betting`, triggered, completed, or fails (recording observed MiB and threshold MiB).
- **FR-013**: If a pre-teardown error prevents an automatic reload from starting, Supervisor MUST leave the existing instance running and log the failure. If teardown succeeds but launching the replacement browser fails, Supervisor MUST clean up any leftover profile directory and processes, remove any stale tracked entry so `supervisor status` shows no ghost row, and record the failure in the instance log.
- **FR-014**: Automatic RAM-usage monitoring, reloading, logging, status output, and tracked metadata MUST NOT expose session cookies, credentials, or sensitive account details, and MUST NOT write persistent plaintext secrets to disk.
- **FR-015**: Operator help (`supervisor start --help` and `supervisor status --help`) MUST clearly document that setting `--memory-limit` (with optional `--threshold`, default 100%) enables automatic full reload when reached, that reload always defers during `careful`/`betting`, that a 60-second cooldown applies between automatic reloads, and the exact `status` NOTE messages (`threshold exceeded` and `threshold exceeded (reload pending)`).
- **FR-016**: Default automated tests MUST verify automatic RAM-usage reload behavior (threshold calculation, unattended reload trigger, preservation of `<instance-id>` and startup/session options including after deleting the original session file, `careful`/`betting` deferral and post-transition trigger, 60-second cooldown enforcement and subsequent retry, unlimited instances never auto-reloading, concurrent `stop`/manual `reload` serialization, sibling isolation, `status` NOTE values, log entries, help text, and secret hygiene) using local stand-in environments without hitting live casino hosts, complying with the fast-default test gate.

### Key Entities

- **Instance Memory Reload Policy**: The per-instance `--memory-limit` (in MiB) and effective `--threshold` percentage (1–100, default 100) set at `start` and preserved across reloads; defines the reload threshold `(threshold / 100) × memory-limit` above which automatic reload triggers.
- **Memory Sample**: A periodic measurement of one running instance's aggregated RAM consumption (owner and browser process tree, in MiB) compared against its reload threshold.
- **Automatic Reload Event**: An unattended full lifecycle restart initiated by Supervisor when a limited running instance reaches or exceeds its reload threshold in a safe activity state (`waiting` or `null`) outside cooldown; preserves `<instance-id>` and active session configuration and is recorded in instance logs.
- **Cooldown Window**: A 60-second per-instance interval following an automatic reload (persisted across the reload boundary for `<instance-id>`) during which additional automatic reloads are held off to prevent rapid reload loops before retrying.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In at least 19 of 20 unattended test trials on a running headless stand-in instance started with `--memory-limit` and `--threshold`, when instance RAM is driven to or above its reload threshold in a safe activity state (`waiting` or `null`), Supervisor automatically initiates and completes a full reload under the same `<instance-id>` within 45 seconds of threshold crossing without any manual operator command.
- **SC-002**: After an automatic RAM-usage reload completes on an instance whose memory was inflated above its fresh-start baseline, reported RAM in `supervisor status` drops back to within 20% of a newly started instance's baseline in 100% of test trials, and zero processes from the previous browser run remain alive.
- **SC-003**: In 100% of test trials on a strategy-backed stand-in instance in `careful` or `betting`, crossing the reload threshold (including exceeding 100% of `--memory-limit`) causes zero bet interruptions, displays `threshold exceeded (reload pending)` in `supervisor status`, logs the deferral, and automatically reloads promptly once the instance transitions to `waiting` while still over threshold.
- **SC-004**: In 100% of repeat-threshold test trials where memory remains at or above the threshold immediately after an automatic reload, zero second automatic reloads occur before 60 seconds have elapsed, and a subsequent automatic reload triggers once the 60-second cooldown expires while the instance remains over threshold and safe.
- **SC-005**: In 100% of multi-instance test trials (2 or more concurrent instances, including unlimited sibling instances), automatic reload of one over-threshold limited instance leaves all sibling instances running continuously with unchanged sessions, zero unlimited instances are ever auto-reloaded, and zero cross-instance cookie or storage leakage occurs.
- **SC-006**: In 100% of test trials where a session-backed limited instance's original session file is deleted after `start`, an automatic RAM-usage reload restores the active session and retains `--memory-limit` and `--threshold` under the same `<instance-id>`.
- **SC-007**: In 100% of trials where a local `watch` stream is active on the instance when an automatic reload runs, the watch stream ends cleanly within 5 seconds without blocking the reload.
- **SC-008**: In 100% of automatic reload executions (trigger, deferral, cooldown, and failure paths), zero known test cookie or credential values appear across standard output, standard error, instance logs, tracked metadata, or leftover files on disk.

## Assumptions

- Automatic RAM-usage reload builds directly on the full-restart semantics established by `specs/031-reload-command` (same `<instance-id>`, active in-memory session reuse, fresh browser profile, preserved startup options, clean `watch` teardown within 5 seconds, and per-run game score reset).
- Reusing `--memory-limit` and `--threshold` without a separate opt-in flag supersedes the v1 warning-only behavior documented in `specs/013-optimizing-browsers` FR-015; existing tests that asserted limited instances stay un-reloaded above threshold will be updated or adjusted to reflect automatic reload (for example testing during `careful`/`betting` deferral or within the 60-second cooldown window where `threshold exceeded` NOTE is observable without immediate reload).
- Background memory monitoring runs at a modest periodic cadence (on the order of a few seconds) so host CPU overhead remains negligible while detecting threshold crossings well within the 45-second reload budget.
- Memory figures, limits, and threshold comparisons continue to use binary mebibytes (MiB) end-to-end.
- Automatic RAM-usage reload applies to Linux and WSL2 hosts, consistent with all other Supervisor commands.
- Default automated verification runs without a live casino site and complies with the repository's fast-default test gate (browser-launching end-to-end checks separated from fast default tests).
