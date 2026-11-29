# Feature Specification: Watch List and Stop Subcommands

**Feature Branch**: `feature/watch-subcommands`

**Feature Directory**: `specs/021-watch-subcommands-stop-and-ls`

**Created**: 2026-11-29

**Status**: Draft

**Input**: User description: "new subcommands for `watch` to list and stop the HTTP server of an instance, also add `all` keyword to stop all HTTP servers." (slug: `watch-subcommands-stop-and-ls`)

This feature **extends** the operator `watch` command from spec 018. It does not change `start`, `status`, `stop`, `screenshot`, `logs`, or `session` except where this spec explicitly amends help text. The existing blocking `supervisor watch <instance-id>` live-view flow, its `--fps` flag, and its refusal rules remain available and unchanged in behavior except as noted for help and command routing.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - List active watch streams (Priority: P1)

An operator has one or more live watch sessions running in background terminals (or forgotten tabs) and needs to see which instances currently expose a local watch URL without guessing ports. They run a list command and get a concise, script-friendly inventory.

**Why this priority**: Discovery is required before targeted teardown and for debugging port conflicts.

**Independent Test**: Start watch on two running instances in separate terminals, run the list command, confirm both appear with their instance IDs and loopback URLs; interrupt one watch, list again, confirm only the remaining session appears.

**Acceptance Scenarios**:

1. **Given** two running instances each with an active watch HTTP server, **When** the operator runs `supervisor watch ls`, **Then** standard output lists each active watch with its instance ID and loopback URL, one entry per line, with no interactive prompt.
2. **Given** no instance currently has an active watch HTTP server, **When** the operator runs `supervisor watch ls`, **Then** the command exits successfully, prints a plain-language message that no watch streams are active (on standard output or standard error per project conventions for empty inventory commands), and prints no URL lines.
3. **Given** an instance is running but not being watched, **When** the operator runs `supervisor watch ls`, **Then** that instance does not appear in the listing.

---

### User Story 2 - Stop one watch HTTP server from another terminal (Priority: P1)

An operator started `watch` in one terminal and now wants to end only the local MJPEG server and release the watch session without stopping the supervised browser instance and without sending interrupt to the original terminal.

**Why this priority**: Remote teardown is the core operator pain this feature addresses.

**Independent Test**: Start watch on a running instance, from a second terminal run stop for that ID, confirm the URL no longer serves a stream, the original watch command exits successfully within a few seconds, and `status` still shows the instance as running.

**Acceptance Scenarios**:

1. **Given** a running instance with an active watch HTTP server, **When** the operator runs `supervisor watch stop <instance-id>`, **Then** the watch HTTP server for that instance stops within **5** seconds, the loopback URL no longer delivers new stream frames, the supervised instance remains running, and any blocking `watch <instance-id>` process attached to that session ends with exit code **0**.
2. **Given** no watch HTTP server is active for the given instance ID, **When** the operator runs `supervisor watch stop <instance-id>`, **Then** the command exits successfully, reports clearly that no watch was active for that instance, and does not change instance lifecycle state.
3. **Given** an instance ID that is not in the registry, **When** the operator runs `supervisor watch stop <instance-id>`, **Then** the command fails with a clear not-found message consistent with other operator commands that require a known instance ID for a destructive or targeted action, and does not print success output.
4. **Given** `watch stop` is invoked with no argument, more than one argument, or a blank argument, **When** the command runs, **Then** it fails as a usage error and does not prompt on standard input.

---

### User Story 3 - Stop every active watch HTTP server (Priority: P1)

An operator or CI script wants to tear down all local watch listeners at once (for example after a test matrix) without stopping supervised browser instances.

**Why this priority**: Bulk cleanup mirrors `stop all` ergonomics and scales to multi-watch setups.

**Independent Test**: Start watch on two running instances, run `supervisor watch stop all`, confirm both streams stop, both blocking watch processes end successfully, instances remain running, and a subsequent list shows no active watches.

**Acceptance Scenarios**:

1. **Given** two or more instances each with an active watch HTTP server, **When** the operator runs `supervisor watch stop all`, **Then** every active watch HTTP server stops within **5** seconds per instance, each affected blocking `watch` process ends with exit code **0**, supervised instances remain running unless they ended on their own, and the command prints a concise summary of how many watch sessions were stopped versus had none active.
2. **Given** no watch HTTP server is active on any instance, **When** the operator runs `supervisor watch stop all`, **Then** the command exits successfully, reports that nothing was watching, and makes no instance lifecycle changes.
3. **Given** the sole argument `all`, **When** the command runs, **Then** it executes bulk watch teardown and is not interpreted as a literal instance ID named `all`.
4. **Given** `watch stop all` is invoked from a script, **When** the command runs, **Then** it does not read from standard input and does not require interactive confirmation.

---

### User Story 4 - Discover subcommands and preserve live watch (Priority: P2)

An operator learns the new capabilities from help text. Existing `supervisor watch <instance-id>` behavior from spec 018 remains the default way to start a live view.

**Why this priority**: Prevents surprise for scripts and documents the command tree.

**Independent Test**: Run `supervisor watch --help` and `supervisor watch stop --help`; confirm `ls`, `stop`, and the instance-ID live view are documented. Run `supervisor watch <id>` on a running instance and confirm behavior matches spec 018.

**Acceptance Scenarios**:

1. **Given** Supervisor is installed, **When** the operator runs `supervisor watch --help`, **Then** help documents listing active watch servers, stopping one by instance ID, stopping all via `watch stop all`, and the existing live view with required instance ID and `--fps`.
2. **Given** a running instance, **When** the operator runs `supervisor watch <instance-id>` without a subcommand name, **Then** behavior matches spec 018 (URL printed, stream active until interrupt, instance stop, or remote watch stop per this spec).
3. **Given** root help is shown, **When** the operator views the command list, **Then** `watch` remains listed with a description that covers live view and management subcommands.

---

### Edge Cases

- Second `watch stop` on an instance whose server was already stopped: success with a clear already-stopped message; no error storm.
- `watch stop all` while one instance's watch is still starting: affected sessions that become active are stopped or reported consistently; partial failures are summarized without leaving silent orphans when the worker is reachable.
- `watch stop` on a tracked instance that is not `running` but still has a stale listener: command reports no active watch or fails clearly without stopping unrelated instances.
- `watch ls` while watches are stopping: output reflects current active servers at command time; it does not hang waiting for teardown.
- Instance stopped via `supervisor stop` while watch is active: existing spec 018 behavior (watch ends within 5 seconds) still applies; list and stop commands do not resurrect streams.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Supervisor MUST expose `supervisor watch ls` as a subcommand of `watch` that prints every instance that currently has an active watch HTTP server, including each instance ID and its loopback watch URL, with one logical entry per active watch on success data lines.
- **FR-002**: When no watch HTTP server is active, `watch ls` MUST exit successfully and MUST NOT print fake URL lines.
- **FR-003**: Supervisor MUST expose `supervisor watch stop <instance-id>` that stops only the watch HTTP server and watch session for that instance, MUST NOT stop the supervised browser instance or remove registry rows, and MUST cause any blocking `watch <instance-id>` for that session to end within **5** seconds with exit code **0** when stop succeeds.
- **FR-004**: When `watch stop <instance-id>` targets an instance with no active watch, the command MUST exit successfully with a clear message and MUST NOT change instance lifecycle state.
- **FR-005**: When `watch stop <instance-id>` targets an unknown instance ID, the command MUST fail with a clear not-found message and empty success-style stdout, consistent with refusal patterns used by `screenshot` and `watch` for unknown IDs.
- **FR-006**: Supervisor MUST expose `supervisor watch stop all` that stops every active watch HTTP server using the same per-instance teardown rules as `watch stop <instance-id>`, treats `all` as the bulk keyword (not an instance ID), MUST NOT stop supervised browser instances, MUST NOT prompt on standard input, and MUST print a one-line summary counting stopped sessions versus instances with no active watch.
- **FR-007**: When no watch HTTP server is active anywhere, `watch stop all` MUST exit successfully with a clear empty message and MUST NOT change instance lifecycle state.
- **FR-008**: `watch ls`, `watch stop`, and the existing `watch <instance-id>` live view MUST coexist under the `watch` command; starting a live view MUST remain invocable as `supervisor watch <instance-id>` with optional `--fps` unchanged from spec 018.
- **FR-009**: `watch --help`, `watch ls --help`, and `watch stop --help` MUST document the subcommands, the `all` keyword on stop, that stop affects only watch HTTP servers, and that supervised instances keep running unless stopped separately.
- **FR-010**: Root help MUST continue to list `watch` and MUST reflect management subcommands in the short description.
- **FR-011**: Stopping a watch via `watch stop` or `watch stop all` MUST NOT prevent `screenshot` on the same instance once the watch session has ended, per spec 018 parallel-capture rules.

### Key Entities

- **Active watch session**: A pairing of one instance ID with one loopback watch URL and HTTP server currently serving (or bound for) that instance's live stream; at most one per instance, as in spec 018.
- **Watch inventory line**: Operator-visible record of one active watch session (instance ID and URL) emitted by `watch ls`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In **10** consecutive trials, an operator with two active watches can run the list command and correctly identify both instance IDs and URLs within **3** seconds without inspecting process lists manually.
- **SC-002**: In **10** consecutive trials, `watch stop <instance-id>` ends the stream and the blocking watch process within **5** seconds while **status** still shows the instance as running in **10** of **10** cases.
- **SC-003**: In **5** consecutive multi-instance trials, `watch stop all` stops every active watch within **5** seconds per instance and leaves **100%** of still-running supervised instances in the running state afterward.
- **SC-004**: In **20** scripted runs combining `watch ls` and `watch stop`, **100%** produce stable, parseable output (fixed fields per line for list; predictable summary line for stop all) with no interactive prompts.
- **SC-005**: Operators reading only `watch --help` can name all three capabilities (start live view, list, stop one or all) without reading spec 018, verified by a short internal doc review checklist before release.

## Assumptions

- Active watch sessions remain worker-scoped and loopback-only as in spec 018; list and stop query the same source of truth the worker uses for an active watch HTTP server.
- "HTTP server" means the local MJPEG watch listener for an instance, not the remote casino site and not the supervisor API.
- Bulk `watch stop all` follows the same keyword pattern as `supervisor stop all` (literal `all` in the stop argument position) rather than a separate top-level command.
- Unknown-ID failure for `watch stop` aligns with `screenshot` / live `watch` (exit **1**, stderr message) rather than `stop` not-found (exit **0**), because stop here is watch-specific teardown, not registry reconciliation.
- Platforms, Chrome availability, and worker socket protocol scope match spec 018; workers without watch support continue to fail watch operations until instances are restarted.