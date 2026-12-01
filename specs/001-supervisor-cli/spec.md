# Feature Specification: Supervisor CLI (start, status, stop)

**Feature Branch**: `001-supervisor-cli`

**Created**: 2026-11-07

**Status**: Draft

**Folded follow-ups** (2026-12-01): `002-status-stop-cli`, `005-start-command-syntax`, `011-stop-all-command`. Later user stories, requirements, and contracts live in this directory as amendments.

**Input**: User description: "Develop a CLI program named `supervisor`, it will run automations that run in `chromedp` instances. Initially, `supervisor` will have three commands: `start`, `status` and `stop`. Commands: `start`: No parameters (for now). It starts a `chromedp` instance in a blank page. Stores the instance's ID to monitor it. `status`: Displays all running `chromedp` instances in real-time. It shows the RAM and CPU usage in that moment. `stop`: Asks for an instance ID to kill the `chromedp` process."

## Clarifications

### Session 2026-11-07

- Q: After `supervisor start` succeeds, should the command exit immediately while the browser (chromedp) instance keeps running, or stay running in that terminal until the instance stops? → A: `start` exits after launch; each instance is owned by a detached background process (or agent) that holds the chromedp session until `stop` or crash.
- Q: When several instances run at once, must each instance use its own isolated Chrome browser (separate OS process and separate profile/storage), rather than sharing one browser with multiple tabs or one profile? → A: Each instance is exactly one dedicated Chrome browser with its own isolated profile/storage; no sharing between instances.
- Q: Should Supervisor refuse a new `start` once a fixed maximum number of concurrent instances is already running? → A: No enforced limit in v1; concurrent instances are allowed until the host cannot launch another browser.
- Q: If two operators run `supervisor start` at the same time in different terminals, must both calls be allowed to succeed with distinct instance IDs whenever the host can launch both browsers? → A: Yes; parallel `start` commands may succeed independently, each with a unique ID, when browsers can launch.
- Q: For each instance row in `status`, should CPU and memory include the instance's background helper and that instance's Chrome processes (including Chrome child processes), and exclude other instances? → A: Per instance, aggregate CPU and RAM for the background helper and the full Chrome process tree for that instance only.

### Session 2026-11-09

- Q: If an instance never reaches a running state after `start` has registered it, how long may it stay in the registry before Supervisor removes it and treats the start as failed? → A: Remove after 60 seconds if still not running.
- Q: While an instance is still coming up (registered but not yet running), should `status` list it with a visible non-running state and CPU/RAM as unavailable until it is running? → A: List `starting` instances in `status` with a distinct state; show CPU/RAM as `unavailable` until running.
- Q: When the operator runs `stop` for an instance ID that is already stopped or no longer on the machine, should Supervisor treat that as a successful stop with an informational message, or as an error? → A: Treat as success; exit `0` with a clear already-stopped message; prune stale registry when applicable.
- Q: For v1 of this feature, must Supervisor officially support only Linux and WSL2 environments, with other operating systems explicitly out of scope? → A: v1 supports Linux and WSL2 only; macOS and Windows are out of scope.
- Q: For v1 `start`, must the browser open in a visible window by default, or run headless with no window unless a future flag turns headed mode on? → A: Operator chooses headed vs headless on each `start` via a v1 flag.
- Q: How should the operator choose headed vs headless on `supervisor start` in v1? → A: Mutually exclusive flags `--headed` and `--headless`; default headed when both are omitted; error if both are set.
- Q: When the operator aborts `stop` by submitting an empty instance ID or canceling at the prompt, should the command exit with code 0 or a non-zero error code? → A: Exit `0`; no instance terminated.
- Q: For `stop`, should "not found" mean the ID is absent from the registry, and "already stopped" mean a registry row exists but processes are gone? → A: Both cases exit `0` with distinct operator messages; not found = no registry row; already stopped = row exists but processes gone (prune row).
- Q: When reconciliation detects the owner is dead but Chrome is still running for that instance, should Supervisor only remove the registry row, or also try to terminate the orphan Chrome process? → A: Remove the registry row and terminate the orphan Chrome process tree.
- Q: While `status` is running, if another terminal runs `start` or `stop`, must the next refresh show the updated instance list without duplicate IDs and without omitting IDs that were just added or removed? → A: Within one refresh cycle, the list matches the registry with no duplicate or stale IDs for concurrent `start`/`stop`.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Start a supervised browser instance (Priority: P1)

An operator runs the Supervisor CLI to bring up a new isolated browser session on a blank page so a future automation can attach to it. Supervisor assigns a stable instance identifier and records the session as active.

**Why this priority**: Without the ability to start and register instances, monitoring and stopping have nothing to manage. This is the minimum viable lifecycle entry point.

**Independent Test**: Run `supervisor start`, confirm a new identifier is returned or shown, confirm the browser session opens to a blank page, and confirm a subsequent status listing includes that identifier while the session remains running.

**Acceptance Scenarios**:

1. **Given** Supervisor is installed and no start failure occurred, **When** the operator runs `supervisor start` with exactly one of `--headed` or `--headless` or neither (default headed), **Then** a new browser automation instance opens on a blank page, Supervisor exposes a new unique instance ID, the `start` command exits while the instance continues in the background, and `status` may show that ID as `starting` with `unavailable` metrics until running.
2. **Given** one instance is already running in the background, **When** the operator runs `supervisor start` again (same or different terminal), **Then** a second instance is created with a different ID, each with its own Chrome process and profile, both instances keep running concurrently, and both appear in `status`.
3. **Given** the host cannot launch another browser process (resource exhaustion or OS error), **When** the operator runs `supervisor start`, **Then** Supervisor exits non-zero with a clear failure message, does **not** print an instance ID on stdout, and does **not** leave a registry row for that attempt (FR-011). Failures detected synchronously in `start` (e.g. Chrome binary missing, profile path error, detached worker process cannot be started) are handled in the CLI before success output.
4. **Given** an instance remains in a non-running state for 60 seconds after registration, **When** reconciliation runs, **Then** the instance is removed from the tracked set and any leftover browser or owner processes for that ID are torn down where possible.

---

### User Story 2 - Observe running instances and resource usage (Priority: P2)

An operator runs `supervisor status` to see every browser automation instance Supervisor is currently tracking, along with each instance's current CPU and memory usage, updated continuously until the operator ends the view.

**Why this priority**: Real-time resource visibility is the product's core monitoring value and supports decisions about scaling or stopping runs.

**Independent Test**: With at least one instance started, run `supervisor status` and verify all tracked IDs appear with CPU and RAM fields that change over time while workloads run; verify an empty list when no instances are tracked.

**Acceptance Scenarios**:

1. **Given** two instances are running and registered, **When** the operator runs `supervisor status`, **Then** both instance IDs are listed with CPU and memory usage for each, and each row reflects only that instance's owner plus Chrome tree (not the other instance's processes).
2. **Given** no instances are registered, **When** the operator runs `supervisor status`, **Then** Supervisor indicates that no instances are running (empty state message).
3. **Given** an instance exits outside Supervisor, **When** the operator views status, **Then** that instance is no longer listed or is clearly marked as no longer running within one refresh cycle.

---

### User Story 3 - Stop a supervised instance (Priority: P3)

An operator ends a specific browser automation instance by ID when a run should finish or must be reclaimed. Supervisor prompts for the ID when not provided on the command line (initial scope).

**Why this priority**: Completes the lifecycle Supervisor owns: start, monitor, stop.

**Independent Test**: Start an instance, run `supervisor stop`, enter its ID at the prompt, confirm the browser process ends and the instance disappears from status.

**Acceptance Scenarios**:

1. **Given** a running instance with a known ID, **When** the operator runs `supervisor stop` and enters that ID at the prompt, **Then** the corresponding browser process terminates and the instance is removed from the tracked set.
2. **Given** no instance matches the entered ID in the registry, **When** the operator confirms stop, **Then** Supervisor reports that the ID was not found, exits `0`, and does not affect other instances.
3. **Given** the entered ID matches a record but owner/browser processes are already gone, **When** the operator confirms stop, **Then** Supervisor exits `0`, reports already stopped (distinct message from not found), and removes any stale registry entry for that ID.
4. **Given** the operator cancels or submits empty input at the prompt, **When** they abort the stop flow, **Then** no instance is terminated and `stop` exits `0`.

---

### Edge Cases

- What happens when the operator starts many instances in sequence from the same terminal—each `start` must return without waiting for prior instances to stop; each must receive a unique ID, its own browser profile, and remain independently stoppable; there is no artificial cap beyond host capacity.
- What happens when two instances are running—cookies, storage, and sessions MUST NOT leak across profiles; stopping one MUST NOT terminate the other’s browser.
- What happens when a background instance owner crashes while Chrome is still running—or the reverse—registry and `status` must reconcile within one refresh cycle; if the owner is dead but Chrome remains, remove the row and terminate the orphan Chrome tree for that instance profile.
- What happens when Chrome is dead but the owner remains—reconciliation MUST remove the registry row and terminate the owner process if it is still running.
- How does Supervisor handle an instance whose browser process crashed or was killed externally—status must not show it as healthy indefinitely.
- What happens when `status` is run while `start` or `stop` is in progress—the next refresh (within one cycle) MUST reflect registry changes with no duplicate IDs and no omitted IDs that were added or removed by concurrent CLI commands.
- What happens when two `start` commands overlap in time—both MUST register distinct IDs without corrupting the shared registry; neither MUST block the other except for normal OS resource limits.
- How does Supervisor behave when CPU or memory metrics are temporarily unavailable for a process—show a clear placeholder or “unavailable” rather than silent failure.
- What happens on `stop` if the process is already gone—exit `0` with an already-stopped message and prune stale registry rows; unknown ID with no registry row also exits `0` with a not-found message (distinct wording from already stopped).
- What happens when an instance stays non-running after `start`—within 60 seconds of registration it must be removed from the registry and must not count as a successful long-lived instance.
- What happens when the operator passes both `--headed` and `--headless` on one `start`—Supervisor MUST exit non-zero with a clear usage error and MUST NOT register an instance.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Supervisor MUST expose a CLI command `start` that launches one new browser automation instance navigated to a blank page.
- **FR-001d**: `start` MUST expose mutually exclusive boolean flags `--headed` and `--headless`; when both are omitted, default MUST be **headed** (documented in operator help); when both are set on one invocation, MUST exit non-zero with a usage error and MUST NOT register an instance.
- **FR-001a**: On successful `start`, the CLI MUST exit promptly after registration; it MUST NOT block the terminal for the lifetime of the instance.
- **FR-001b**: Each successfully started instance MUST be kept alive by a detached background owner process (or equivalent agent) that holds the chromedp session until `stop`, owner failure, or browser exit.
- **FR-001c**: Each concurrent instance MUST launch a dedicated Chrome browser with an isolated profile/storage directory; instances MUST NOT share a single browser process or profile.
- **FR-002**: Supervisor MUST assign each successfully started instance a unique, opaque instance ID suitable for copy/paste at the stop prompt.
- **FR-003**: Supervisor MUST persist knowledge of active instances it started so `status` and `stop` operate on the same registry for the Supervisor process lifetime (and across CLI invocations on the same machine per product conventions in planning).
- **FR-004**: Supervisor MUST expose a CLI command `status` that lists every tracked instance that is `starting` or `running`, each with its ID, lifecycle state, current CPU usage, and current memory (RAM) usage.
- **FR-004b**: For instances in `starting`, CPU and RAM MUST display as `unavailable` until the instance reaches `running`.
- **FR-004a**: For each instance, CPU and RAM shown in `status` MUST aggregate the instance owner (background chromedp helper) and that instance's dedicated Chrome process tree (including child processes); metrics for one instance MUST NOT include processes belonging to another instance.
- **FR-005**: The `status` command MUST update displayed metrics on a recurring basis until the operator exits the command (live monitoring view), not only a single static snapshot.
- **FR-005a**: Each `status` refresh MUST read the current registry under lock and MUST show adds/removals from concurrent `start`/`stop` within one refresh cycle without duplicate or stale IDs.
- **FR-006**: Supervisor MUST expose a CLI command `stop` that prompts the operator to enter an instance ID and terminates the browser process associated with that ID when it exists.
- **FR-006a**: When the operator submits empty input or cancels the stop prompt without entering an ID, `stop` MUST exit `0` and MUST NOT terminate any instance.
- **FR-007**: When stop succeeds, Supervisor MUST remove the instance from the tracked set so it no longer appears in `status`.
- **FR-007a**: When `stop` targets an ID whose processes are already gone but a stale registry entry may remain, Supervisor MUST exit `0`, report already stopped, and remove that registry entry.
- **FR-007b**: When `stop` targets an ID that is not in the registry (never valid or unknown), Supervisor MUST exit `0` with a not-found message that is clearly distinct from the already-stopped message in FR-007a.
- **FR-008**: Supervisor MUST produce operator-readable messages for start success (including ID), empty status, unknown stop ID, and start/stop failures.
- **FR-009**: Stopping or losing an instance MUST end Supervisor's ownership of that run; no orphan browser processes should remain registered under that ID.
- **FR-009a**: On reconciliation, if the instance owner is dead but Chrome for that instance is still running, Supervisor MUST remove the registry row and MUST terminate that orphan Chrome process tree (scoped to the instance profile).
- **FR-009b**: On reconciliation, if Chrome is dead but the owner is still running, Supervisor MUST remove the registry row and MUST terminate the owner process.
- **FR-010**: This feature MUST NOT require casino, game, or automation script selection at `start` (blank page only); game/casino automation attachment is out of scope for this spec slice.
- **FR-014**: v1 MUST support operator use on **Linux and WSL2** only; **macOS and Windows** are out of scope for this feature slice unless a future spec extends platform support.
- **FR-011**: Supervisor MUST NOT enforce a fixed maximum concurrent-instance count in v1; operators MAY start additional instances until the host fails to launch a browser, at which point `start` MUST exit non-zero with a clear message, MUST NOT print a new instance ID on stdout, and MUST NOT persist a registry record for that failed attempt. This applies to failures handled **synchronously in `start`** before the command reports success (including Chrome preflight, filesystem setup, and failure to start the detached worker process). A row in `starting` is allowed only after the worker process has been started successfully; if Chrome later fails in the worker before `running`, the worker MUST remove that row (FR-013/reconcile) even though the operator may already have seen the ID from a prior successful `start` exit.
- **FR-012**: The shared instance registry MUST support concurrent `start` registrations from multiple CLI invocations; each successful parallel `start` MUST yield a unique ID without global serialization of the `start` command.
- **FR-013**: If an instance has not reached a running state within **60 seconds** of registration, Supervisor MUST remove it from the tracked set, treat the start as failed for lifecycle purposes, and reconcile any orphaned owner or browser processes associated with that ID.

### Key Entities

- **Instance**: A single supervised browser automation session; attributes include unique ID, lifecycle state (`starting`, `running`, etc.), association to a background owner, a dedicated Chrome process, an isolated profile path, and OS-level process metrics (owner + browser tree) when running.
- **Instance owner**: The detached background helper process (one per instance) that holds the chromedp session and keeps the browser runnable until teardown; distinct from the Chrome browser process tree.
- **Instance registry**: The set of instances Supervisor currently tracks between start and stop (or detected exit), used by `status` and `stop`; shared across CLI invocations on the same machine.
- **Resource snapshot**: Point-in-time CPU and memory measurements for one instance in `status`, covering the instance owner and that instance's Chrome process tree combined.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator can start a new instance and obtain its ID in one command with the shell prompt returned in under 30 seconds on a typical developer workstation; when headed mode is selected, the blank page is visible in a Chrome window.
- **SC-006**: An operator can run three consecutive `start` commands from one terminal without waiting; all three instance IDs appear in `status` within 10 seconds and remain runnable until stopped.
- **SC-007**: When two `start` commands are issued concurrently from separate terminals, both complete with distinct IDs in under 30 seconds whenever the host can launch both browsers, and both appear in `status` without duplicate IDs.
- **SC-002**: With 10 concurrent instances (representative load test, not a product cap), `status` lists every instance with CPU and RAM fields refreshing at least once per 2 seconds while the command runs.
- **SC-003**: In 95% of manual test trials, stopping a valid ID removes the instance from `status` within 5 seconds and the browser window/process is no longer running.
- **SC-004**: Operators can complete the full cycle (start → observe status → stop) without editing configuration files or using unsupported interfaces.
- **SC-005**: When no instances are running, `status` communicates the empty state in plain language without appearing as an error.
- **SC-008**: Instances that never become running within 60 seconds of registration do not remain in `status` as healthy instances beyond one refresh cycle after the timeout.

## Assumptions

- Browser automation instances are backed by chromedp-driven browser processes, per project constitution and product README; this spec describes operator-facing behavior, not library layout.
- Instance IDs are generated by Supervisor and are stable for the life of that run.
- “Blank page” means a neutral empty document (e.g., `about:blank` or equivalent) with no casino or game URL loaded.
- `stop` uses an interactive prompt for the instance ID in v1; non-interactive flags may be planned later.
- Resource metrics per instance are the sum of the instance owner and that instance's dedicated Chrome tree; other instances' processes are never included in a given row.
- Each concurrent instance has its own background owner and dedicated Chrome browser with a distinct profile; owners run independently so multiple isolated chromedp sessions can be active at once without shared cookies or storage.
- Multiple CLI invocations share the same instance registry on the local machine (mechanism chosen in planning); operators expect `supervisor start` in one terminal and `supervisor status` in another to see the same instances while owners keep sessions alive.
- Authentication, credentials, and named game/casino automation are future features; this slice establishes only instance lifecycle and monitoring on a blank page.
- Default automated tests for this feature run without live casino sites; tests may use mocks or headless browser fixtures per constitution delivery workflow.
- v1 does not define a configurable concurrent-instance limit; a future spec may add one if operators need guardrails.
- Failed-start timeout is **60 seconds** from registration to running; reconciliation may run on `status`, `stop`, or background owner exit.
- Target platforms for v1 are Linux and WSL2; other OS behavior is not a requirement for this slice.
- Headed vs headless is selected per `start` via `--headed` or `--headless` (default headed); automated tests may use `--headless` while manual checks may use default or `--headed`.

## Amendment — formerly `specs/002-status-stop-cli`

- **Formerly**: `specs/002-status-stop-cli`
- **Folded**: 2026-12-01

### Feature Specification: Status and Stop CLI Behavior

**Feature Branch**: `001-supervisor-cli`

**Created**: 2026-11-09

**Status**: Draft

**Input**: User description: "Modify two commands: `status` and `stop`. `status` takes control over the terminal when executed. It should now print the status of the instances in that moment. The current behavior should be used when a new flag `--follow` or `-f` is being used. `stop` takes control over the terminal to prompt the user the instance ID. It should now receive the ID directly as a parameter. The current behavior should be removed, if no parameter is passed an error should be raised."

#### Clarifications

##### Session 2026-11-09

- Q: When `status` runs without `--follow` on an interactive terminal, should it print the table once without clearing the screen (full-screen refresh only in follow mode)? → A: One-shot never clears the screen; follow mode keeps TTY full-screen refresh between refresh cycles (same as today's loop on a TTY).

#### User Scenarios & Testing *(mandatory)*

##### User Story 1 - Snapshot instance status (Priority: P1)

An operator runs a status check from a script or another terminal and needs a single answer: which instances exist right now and how they look, without blocking the shell or waiting for Ctrl+C.

**Why this priority**: Default `status` is the most common automation and scripting path; holding the terminal was the main friction.

**Independent Test**: With zero or more registered instances, run status once; verify one table (or empty message) is printed and the command exits immediately with success.

**Acceptance Scenarios**:

1. **Given** one or more active instances in the registry, **When** the operator runs status with no follow flag, **Then** the system prints one status table (ID, state, CPU, memory, optional age) reflecting the current moment, does not clear the terminal screen, and exits successfully without waiting for user interrupt.
2. **Given** no active instances, **When** the operator runs status with no follow flag, **Then** the system prints the same plain-language empty message used today and exits successfully.
3. **Given** instances in `starting` state, **When** the operator runs a one-shot status, **Then** those rows appear with CPU and memory shown as unavailable, consistent with existing status semantics.

---

##### User Story 2 - Live status monitoring (Priority: P2)

An operator wants to watch instance health over time in an interactive session, as today.

**Why this priority**: Preserves the existing monitoring experience for humans at a terminal, opt-in via a flag.

**Independent Test**: Run status with follow enabled; observe repeated refreshes until interrupt; verify exit is successful after interrupt.

**Acceptance Scenarios**:

1. **Given** active instances, **When** the operator runs status with `--follow` or `-f`, **Then** on an interactive terminal the system clears and redraws the status table on the same interval as today (~2 seconds) until the operator sends interrupt (e.g. Ctrl+C), then exits successfully.
2. **Given** follow mode, **When** each refresh cycle runs, **Then** the system reads current registry state and reconciles stale rows using the same rules as the existing status command.
3. **Given** follow mode and no instances, **When** refresh cycles run, **Then** the system shows the empty-state message and continues refreshing until interrupt.

---

##### User Story 3 - Stop by instance ID (Priority: P1)

An operator or script stops a run by passing the instance ID on the command line, without an interactive prompt.

**Why this priority**: Scripts and CI cannot drive stdin prompts; explicit IDs match how `start` already prints IDs.

**Independent Test**: Start an instance, run stop with that ID as an argument; verify the instance is torn down and registry updated. Run stop with no argument and verify a clear usage error.

**Acceptance Scenarios**:

1. **Given** a running instance with a known ID, **When** the operator runs stop with that ID as the sole required argument, **Then** the system reconciles the registry, stops the live instance if present, removes it from the registry on success, and exits successfully.
2. **Given** stop is invoked with no instance ID argument, **When** the command runs, **Then** the system does not read from standard input, prints a clear usage error stating that an instance ID is required, and exits with a non-zero code reserved for usage errors (same class as invalid flags today).
3. **Given** an ID that is not in the registry, **When** stop is run with that ID, **Then** the system exits successfully with the existing not-found message (distinct from already-stopped).
4. **Given** an ID that is already stopped or stale, **When** stop is run with that ID, **Then** the system exits successfully with the existing already-stopped message and prunes stale registry data as today.
5. **Given** a live instance that cannot be stopped due to an operational failure, **When** stop is run with that ID, **Then** the system exits with a general error code and does not claim success.

---

##### Edge Cases

- One-shot status on a TTY: output is appended or printed in place without ANSI full-screen clear; follow on a TTY keeps full-screen clear between refreshes.
- Follow and one-shot status when the registry is temporarily locked or unreadable: the operator sees a clear error and a non-zero exit (same failure class as other registry I/O errors), not a hung command.
- One-shot status while instances are starting: rows appear immediately; metrics remain unavailable until running.
- Stop with extra unexpected positional arguments: treated as a usage error (ID must be exactly one argument).
- Stop with whitespace-only or empty string ID if the shell passes it: treated as missing/invalid ID with usage error.
- Piping or redirecting stdin no longer affects stop; behavior depends only on the ID argument.
- Documentation and help text for both commands reflects the new default behaviors and flags.

#### Requirements *(mandatory)*

##### Functional Requirements

- **FR-001**: The status command MUST, by default (no follow flag), produce exactly one status output for all current instances, MUST NOT clear the terminal screen (including on a TTY), and MUST exit without entering a refresh loop or requiring interrupt.
- **FR-002**: The status command MUST accept `--follow` and `-f` as equivalent flags; when either is set, behavior MUST match the pre-change status command (periodic refresh until interrupt, TTY full-screen clear between refresh cycles, successful exit after interrupt).
- **FR-003**: One-shot and follow status MUST use the same table columns, state labels, empty-state message, metric rules (`unavailable` while starting), and reconciliation logic as the existing status command.
- **FR-004**: The stop command MUST require exactly one positional argument: the target instance ID.
- **FR-005**: The stop command MUST NOT prompt on standard input or block for operator input.
- **FR-006**: When stop is invoked without a valid instance ID argument, the system MUST fail with a usage error (non-zero exit in the usage-error class) and MUST NOT attempt termination.
- **FR-007**: When stop is invoked with a valid ID argument, reconciliation, stop, registry update, not-found, and already-stopped behaviors MUST remain as defined for the existing stop command (successful exit for not-found and already-stopped with distinct messages; general error when stop fails on a live instance).
- **FR-008**: Operator-facing help for status MUST describe default one-shot behavior and the follow flag; help for stop MUST describe the required ID argument and MUST NOT describe interactive prompting.
- **FR-009**: Integration tests that today drive stop via stdin MUST be updated to pass the ID as an argument; tests that assert follow-loop behavior MUST use the follow flag.

##### Key Entities

- **Instance**: A supervised browser automation run identified by a stable ID, with lifecycle state and optional resource metrics shown in status output.
- **Status snapshot**: A point-in-time view of all instances eligible for display (starting and running, after reconciliation).
- **Stop request**: A non-interactive command identified by a single instance ID argument.

#### Success Criteria *(mandatory)*

##### Measurable Outcomes

- **SC-001**: In 10 consecutive one-shot status runs with active instances, each run completes and returns control to the shell in under 5 seconds without operator interrupt.
- **SC-002**: With follow mode enabled and 10 registered instances, the operator sees at least one full refresh every 2 seconds until interrupt, matching prior monitoring expectations.
- **SC-003**: 100% of stop invocations without an ID argument fail immediately with a usage error and produce no registry change.
- **SC-004**: Operators and scripts can stop a known instance using only `stop <id>` with no stdin interaction; successful stop removes the instance from the next one-shot status output.
- **SC-005**: Help text review: zero references to interactive stop prompting; follow flag documented for status.

#### Assumptions

- The refresh interval in follow mode remains approximately 2 seconds unless a separate performance spec changes it.
- Usage-error exit code remains distinct from general operational failures (aligned with existing CLI exit code contract).
- `start` continues to print instance IDs in the same format; stop accepts that same ID string.
- Breaking change to stop (removing prompt) is intentional for v1 of this feature; migration is updating scripts to pass the ID argument.
- Hidden `worker` and `start` commands are unchanged by this feature.

## Amendment — formerly `specs/005-start-command-syntax`

- **Formerly**: `specs/005-start-command-syntax`
- **Folded**: 2026-12-01

### Feature Specification: Start command syntax

**Feature Branch**: `001-supervisor-cli`

**Created**: 2026-11-16

**Status**: Draft

**Input**: Original request (superseded by clarifications below): mandatory `--session-file` and `casino` in the file. **As specified**: optional positional session path (or no path for a blank page); `casino` only in the file; no `--session-file`, `--casino`, or `--headed` on operator `start`; default visible window unless `--headless`. Example file: `{"casino": "onewin", "cookies": [...]}`.

An operator starts a supervised session by passing a session file path as the positional argument, or by passing no path. When a path is passed, the file names the casino and carries the cookies, and that casino's page opens. When no path is passed, a blank page opens. `start` does not take `--session-file`, a casino option, or `--headed`. Omitting `--headless` opens a visible window. Passing `--headless` runs with no window.

#### Clarifications

##### Session 2026-11-16

- Q: Which command lines should `supervisor start` accept as a successful start? → A: The session path is positional: `supervisor start <path>`, `supervisor start <path> --headless`, and `supervisor start --headless <path>`. An extra argument is a usage error. `--help` and `-h` are decided separately.
- Q: Should `supervisor start --headless <path>` succeed the same way as `supervisor start <path> --headless`? → A: Yes. `supervisor start --headless <path>` succeeds and has the same result as `supervisor start <path> --headless`.
- Q: Which `start` with no session file should open a blank page? → A: No path on the command opens a blank page (`supervisor start` and `supervisor start --headless`). A path that is not on disk fails and opens nothing.
- Q: Do `supervisor start --help` and `supervisor start -h` print help without opening a blank page? → A: Only `supervisor start --help` prints help and exits successfully. It does not start an instance, including when a path or `--headless` is also present. `supervisor start -h` is a usage error and opens no page.
- Q: Does `supervisor start --session-file=<path>` count as the same command as `supervisor start --session-file <path>`? → A: Remove the `--session-file` flag. The session file path is only the positional argument. Passing `--session-file` is a usage error and opens no page.

#### User Scenarios & Testing *(mandatory)*

##### User Story 1 - Start from a session file that names the casino (Priority: P1)

An operator who already holds a session file runs `start` with that file's path as the positional argument. The file names the casino, for example `onewin`, and lists the cookies. The operator does not type the casino name on the command, and does not type the page address. A successful start applies every cookie and opens that casino's registered page. `start` exits while the instance keeps running.

**Why this priority**: The command the operator types is the change. The casino belongs with the session they already hold. A start with no path stays a blank page.

**Independent Test**: Write a session file whose casino is `onewin` and whose cookie is the one a local stand-in expects. Run `start <path> --headless`. Confirm the stand-in shows the balance, the command text contains no `--session-file` flag and no casino option, and the command prints an instance id. Repeat with a file that omits the expected cookie and confirm the stand-in withholds the balance. Do not open the live casino.

**Acceptance Scenarios**:

1. **Given** a session file whose casino is `onewin` and whose cookies are valid, **When** the operator runs `start <path>`, **Then** Supervisor applies every cookie, opens the casino's registered page, prints an instance id, and exits while the instance keeps running.
2. **Given** a local stand-in that shows a balance only when its expected cookie is present, **When** the ordinary confirmation runs `start <path> --headless` with a file that names `onewin` and includes that cookie, **Then** the stand-in shows the balance.
3. **Given** the same local stand-in, **When** the ordinary confirmation runs `start <path> --headless` with a file that names `onewin` and omits that cookie, **Then** the stand-in does not show the balance.
4. **Given** a valid session file, **When** the operator runs `start <path>`, **Then** the command passes that path as the positional argument and does not include `--session-file`, a casino option, or the session document.
5. **Given** the operator runs `start` with no path, **When** the command finishes, **Then** it opens a blank page, prints an instance id, and exits while the instance keeps running.
6. **Given** the operator runs `start --headless` with no path, **When** the command finishes, **Then** it opens a blank page with no window, prints an instance id, and exits while the instance keeps running.
7. **Given** the operator passes a path that is not on disk, **When** the command finishes, **Then** it fails, prints no instance id, opens no page, and leaves no instance and no browser data.
8. **Given** a valid session file, **When** the operator runs `start --headless <path>`, **Then** the outcome matches `start <path> --headless` for that same file.
9. **Given** any invocation that passes `--session-file`, adds an extra argument, or passes a flag other than `--headless` or `--help`, **When** the command finishes, **Then** it fails as a usage error, opens no page, and leaves no instance.

---

##### User Story 2 - Open a visible window unless headless is requested (Priority: P2)

An operator who wants to look at the page runs `start` with a session file path and no display option. The instance opens in a visible window. An operator who wants no window adds `--headless`. `--headed` is not a `start` option. `--session-file` is not a `start` option.

**Why this priority**: The visible window is how the operator judges the live page. A separate headed option repeats the default and is withdrawn. The session path is the positional argument, so a session-file flag is withdrawn too.

**Independent Test**: Run `start <path>` with no `--headless` and confirm a visible window on the page the file's casino opens. Run `start <path> --headless` and confirm that run has no window. Run `start <path> --headed` and `start --session-file <path>` and confirm each is a usage error, with no instance id and no instance. The ordinary confirmation uses the windowless form and does not require the visible-window check.

**Acceptance Scenarios**:

1. **Given** a valid session file, **When** the operator runs `start <path>` and does not pass `--headless`, **Then** the instance opens in a visible window.
2. **Given** the operator runs `start` with no path and does not pass `--headless`, **When** the command finishes, **Then** the blank page opens in a visible window.
3. **Given** a valid session file, **When** the operator runs `start <path> --headless` or `start --headless <path>`, **Then** the instance runs with no window, and the page is still the one that casino opens. `start --headless <path>` matches `start <path> --headless` for the same file.
4. **Given** any arguments, **When** the operator passes `--headed` or `--session-file` on `start`, **Then** the command fails as a usage error, prints no instance id, and leaves no instance.
5. **Given** the operator runs `supervisor start --help`, including with a path or `--headless` also present, **When** the command finishes, **Then** it prints help and exits successfully, and it does not start an instance or open a page. The help lists the positional path as the way to pass the session file, states that omitting the path opens a blank page, lists `--headless` as the display option, and does not list `--session-file`, `--headed`, or a casino option.
6. **Given** the operator runs `supervisor start -h`, **When** the command finishes, **Then** it fails as a usage error, opens no page, and leaves no instance.

---

##### User Story 3 - Keep the rest of the run (Priority: P3)

After a start that follows the new command, the operator can still list the instance, capture its page, and end it. Cookie values stay out of the command, the run's recorded output, the instance list, and the project. Ending the instance removes that run's browser data.

**Why this priority**: A shorter command is only useful if the run that follows still behaves as it does today.

**Independent Test**: After the headless stand-in start in User Story 1, run `status` and confirm the instance is listed, run `screenshot` and confirm one image of that page, then run `stop` and confirm the instance is gone and that run's browser data is gone. Confirm the known test cookie value is absent from the command text, the recorded output, the instance list, and the project.

**Acceptance Scenarios**:

1. **Given** a start from a valid session file has printed an instance id, **When** the operator runs `status`, **Then** that instance is listed as running.
2. **Given** that instance is running, **When** the operator runs `screenshot` with its id, **Then** the image is the page `start` opened, and the instance is still running.
3. **Given** that instance is running, **When** the operator runs `stop` for it, **Then** the instance ends and that run's browser data is removed.
4. **Given** a session file with a known test cookie value, **When** `start` and `screenshot` have run, **Then** that value is absent from the command text, the run's recorded output, the instance list, and the project. The session file path may appear on the command as the positional argument.

---

##### Edge Cases

- The operator runs `start` with no path. A blank page opens, an instance id is printed, and the instance keeps running. `start --headless` with no path opens that blank page with no window.
- The operator runs `start <path>`, `start <path> --headless`, or `start --headless <path>` with a valid file. Each opens that casino's page. `start --headless <path>` matches `start <path> --headless`.
- The operator passes `--session-file`, including `--session-file <path>` and `--session-file=<path>`, or adds an extra argument. The command fails as a usage error, opens no page, and leaves no instance.
- The operator passes a casino option such as `--casino onewin`. The command fails as a usage error and leaves no instance. The casino name is read only from the session file.
- The operator passes `--headed`, including together with `--headless`. The command fails as a usage error and leaves no instance.
- The operator runs `supervisor start --help`. Help is printed, the command exits successfully, and no instance starts, including when a path or `--headless` is also present. `supervisor start -h` fails as a usage error and opens no page.
- The session file path is not on disk, or the file is unreadable or not a session document. `start` fails with a clear message, opens no page, leaves no instance, and leaves no browser data for the attempt.
- The session file omits `casino`, leaves it empty, or sets it to a value other than the registered identifier `onewin`. `Onewin` and `1win.com` are refused. `start` leaves no instance.
- The session file names `onewin` and contains no cookies, or contains a cookie with an empty name or an empty value. `start` fails and leaves no instance.
- The session file contains more than one cookie. All of them are applied before the page opens.
- The operator pastes the session document on the command instead of passing its path. `start` does not accept the document that way.
- The session file contains a field the operator was not told to supply. `start` rejects the file and leaves no instance.
- The ordinary confirmation uses a cookie for the local stand-in only. It does not open the live casino.
- The operator asks to run `aviator` or a casino other than `onewin`. This feature does not start them.
- A visible window is the run the operator gets by omitting `--headless`. Judging the live page by eye uses that window. `screenshot` still captures the page when the run is windowless.
- `start` fails after creating browser data for the attempt. No instance remains, and that browser data is removed.
- `status`, `stop`, and `screenshot` keep their current arguments and failure results. `screenshot` does not end the instance. `stop` does.

#### Requirements *(mandatory)*

##### Functional Requirements

- **FR-001**: A session file path, when supplied, MUST be the single positional argument. The successful file command lines are `supervisor start <path>`, `supervisor start <path> --headless`, and `supervisor start --headless <path>`. `supervisor start --headless <path>` MUST match `supervisor start <path> --headless` for the same file. `supervisor start` and `supervisor start --headless` with no path MUST open a blank page, MUST print an instance id, and MUST exit while the instance keeps running. A path that is not on disk MUST fail, MUST print no instance id, MUST open no page, and MUST leave no instance and no browser data. Passing `--session-file` in any spelling, an extra argument, or any flag other than `--headless` or `--help` MUST fail as a usage error, MUST open no page, and MUST leave no instance. `supervisor start --help` MUST print help and exit successfully, and MUST NOT start an instance, including when a path or `--headless` is also present. `supervisor start -h` MUST fail as a usage error, MUST open no page, and MUST leave no instance.
- **FR-002**: When a session file is passed, the casino for that start MUST be the `casino` value in that file. A start with no path MUST NOT name a casino and MUST NOT read a session file. `start` MUST NOT offer a casino option or a `--session-file` option. Passing either MUST fail as a usage error and MUST leave no instance.
- **FR-003**: A session file MUST name the casino and MUST list the cookies. A file the operator supplies for `onewin` has the shape `{"casino": "onewin", "cookies": [...]}`. `start` MUST accept the file only by its positional path. It MUST NOT accept the document as argument text, and it MUST NOT accept a `--session-file` flag.
- **FR-004**: When the file names `onewin` and its cookies are valid, `start` MUST apply every cookie before the page opens, and the page MUST be the registered `onewin` page, `https://1win.com/`. The operator MUST NOT have to type that address. `start` MUST print an instance id and exit while the instance keeps running.
- **FR-005**: The casino value MUST be the registered identifier `onewin`, one or more lowercase letters. A missing casino, an empty casino, `Onewin`, `1win.com`, and any other value MUST be refused with no instance left behind.
- **FR-006**: `--headed` MUST NOT be a `start` option. Passing it MUST fail as a usage error and MUST leave no instance, including when `--headless` is also present. When the operator omits `--headless`, the instance MUST open in a visible window. When the operator passes `--headless`, the instance MUST run with no window.
- **FR-007**: `supervisor start --help` MUST print operator help for `start` and MUST exit successfully without starting an instance. That help MUST list the positional path as the way to pass the session file, MUST state that omitting the path opens a blank page, and MUST list `--headless` as the display option. Help MUST NOT list `--session-file`, `--headed`, `-h`, or a casino option. `supervisor start -h` MUST fail as a usage error and MUST open no page.
- **FR-008**: A session file with no cookies, or with a cookie that has an empty name or an empty value, MUST fail `start` with no instance and no browser data left behind. A file with more than one cookie MUST apply every cookie before the page opens.
- **FR-009**: Cookie values MUST be supplied only at runtime. They MUST NOT appear in the command text of `start`, of the background run, or of `screenshot`, in the run's recorded output, in the instance list, or in the project. The session file path MAY appear on the command as the positional argument. The casino name is not a secret.
- **FR-010**: `status`, `stop`, and `screenshot` MUST keep their current commands and results. `status` MUST list a running instance from this `start`. `screenshot` MUST capture the page that `start` opened and MUST leave the instance running. When an instance ends, including a failed `start` after browser data was created, Supervisor MUST remove that run's browser data.
- **FR-011**: The ordinary confirmation MUST use a local stand-in, a session file that contains `"casino": "onewin"` and the expected cookie, and the command `start <path> --headless`, then `status`, then `screenshot`, then `stop`. It MUST NOT open the live casino. The stand-in MUST show a balance only when the expected cookie is present, and MUST withhold it otherwise. The default test run MUST include this confirmation. The visible-window check MUST NOT gate the default test run.
- **FR-012**: This feature MUST NOT add a casino, MUST NOT start `aviator`, and MUST NOT change which cookie attributes a session file may carry beyond requiring `casino` in the same file.

##### Key Entities

- **Session file**: A file the operator already holds. `start` receives its path as the single positional argument. It names one casino and lists one or more cookies. It is not copied into the project. Example contents: `{"casino": "onewin", "cookies": [...]}`. A start with no path does not read one.
- **Casino**: The registered site named in the session file. This feature accepts `onewin`. The page address is `https://1win.com/` and is not the identifier. The operator does not type the address or the identifier on `start`.
- **Cookie**: A name, a secret value, and the attributes already required to store it for a page. The value exists only at runtime.
- **Browser instance**: One supervised browser for one run. With no `--headless`, it has a visible window. With `--headless`, it has no window. Its browser data is removed when the instance ends.
- **Screenshot**: One image of that instance's current page, produced by the existing `screenshot` command.

#### Success Criteria *(mandatory)*

##### Measurable Outcomes

- **SC-001**: An operator with a valid session file opens the casino page in one `start` that passes the file path as the positional argument and passes no `--session-file` flag and no casino name. In the ordinary confirmation, the stand-in shows the balance when the expected cookie is present and withholds it when the cookie is absent. That confirmation completes `start`, `status`, `screenshot`, and `stop` with zero requests to the live casino.
- **SC-002**: Each rejected `start` in this feature — `--session-file` in any spelling, an extra argument, a casino option, `--headed`, `-h`, a path that is not on disk, an unreadable file, a file with no casino or a casino other than `onewin`, or a file with no cookies — finishes with no instance id and zero instances left running.
- **SC-003**: A `start` that omits `--headless` shows a visible window, including a blank page when no path is given. A `start` that includes `--headless` shows no window, including `start --headless` with no path. `supervisor start --help` prints help and starts no instance. `supervisor start -h` finishes with no instance and no page. The help lists the positional path, the blank page for no path, and `--headless`, and lists neither `--session-file`, `--headed`, nor a casino option.
- **SC-004**: After the ordinary confirmation, the known test secret is absent from the command text, the run's recorded output, the instance list, and the project, and that run's browser data is gone after `stop`.
- **SC-005**: `supervisor start` and `supervisor start --headless` with no path each open a blank page and print an instance id. A path that is not on disk finishes with no instance id and no page.

#### Assumptions

- "By default that mode will be chosen at least `--headless` is called" means the visible window is the default, and `--headless` is the only display option that selects a windowless run. `--headed` is withdrawn because it repeated the default.
- The session file path is optional and is only the positional argument. `--session-file` is not a `start` option. Passing it, with a space or an equals sign, is a usage error and opens no page. `supervisor start` and `supervisor start --headless` with no path open a blank page. A path that is not on disk fails and opens nothing.
- The casino option from the onewin page feature is withdrawn. The session file is the only place the operator names the casino. A command that still passes a casino option fails as a usage error.
- Cookie fields, and the rules that reject a bad cookie, stay those already specified for the onewin session file. This feature adds a required `casino` name beside `cookies`. Unknown fields are still rejected.
- The only registered casino remains `onewin`. Its page remains `https://1win.com/`. `aviator` stays named and is not started. A file that names any other casino is refused.
- `status`, `stop`, and `screenshot` keep the commands already specified. This feature changes the `start` command the operator types and where the casino name is read.
- The ordinary confirmation stays a local stand-in plus `--headless`, using `start <path> --headless`. Looking at a visible window on the live page stays the operator's own check and does not gate the default test run.
- Linux and WSL2 remain the supported operator environments. Other operating systems stay out of scope.
- A usage error prints a clear message, prints no instance id, and leaves no instance and no browser data. The message does not include a cookie value. `supervisor start -h` and any `start` that passes `--session-file` are usage errors. `supervisor start --help` prints help and does not start an instance.

## Amendment — formerly `specs/011-stop-all-command`

- **Formerly**: `specs/011-stop-all-command`
- **Folded**: 2026-12-01

### Feature Specification: Stop All Instances Command

**Feature Branch**: `001-supervisor-cli`

**Created**: 2026-11-22

**Status**: Draft

**Input**: User description: "a new command `stop all` to stop all running instances"

#### User Scenarios & Testing *(mandatory)*

##### User Story 1 - Tear down every tracked instance (Priority: P1)

An operator or CI job has several supervised browser instances still registered and wants to shut them all down without copying each ID from a status snapshot. They run stop all once and expect every instance that still has live work to stop the same way as a single-ID stop, with a concise summary.

**Why this priority**: Manual one-by-one stopping does not scale in scripts, multi-instance tests, or end-of-day cleanup. This is the main operator value.

**Independent Test**: Start two instances with distinct IDs, run stop all, then run a one-shot status and verify the empty state and that neither browser session remains supervised.

**Acceptance Scenarios**:

1. **Given** the registry lists two or more instances that are eligible to stop (for example `starting` or `running`), **When** the operator runs `supervisor stop all`, **Then** the system reconciles the registry, stops each remaining live instance using the same termination and registry-removal rules as `stop <instance-id>`, reports each stopped ID or already-stopped/not-found outcome on standard error, prints a one-line summary of how many instances were stopped versus skipped as already gone, and exits successfully when every attempted live stop succeeds.
2. **Given** one instance is running and another was already removed by a prior `stop <id>`, **When** the operator runs `supervisor stop all`, **Then** the live instance is stopped and removed from the registry, the absent ID is not treated as a usage error, and the command exits successfully.
3. **Given** `stop all` is invoked from a script, **When** the command runs, **Then** it does not read from standard input and completes without an interactive prompt.

---

##### User Story 2 - No-op when nothing is tracked (Priority: P2)

An operator runs stop all after already stopping everything (or on a fresh state directory) and wants immediate success without an error.

**Why this priority**: Idempotent teardown in scripts should not require a prior status check.

**Independent Test**: With an empty registry (or zero rows after reconciliation), run `supervisor stop all`; verify exit success, a clear empty message aligned with one-shot status empty wording, and no registry change.

**Acceptance Scenarios**:

1. **Given** reconciliation leaves zero instance rows in the registry, **When** the operator runs `supervisor stop all`, **Then** the system prints a plain-language message that no instances are running, makes no registry writes, and exits successfully.
2. **Given** rows exist but every row is already stale (processes gone, pruned during reconciliation), **When** the operator runs `supervisor stop all`, **Then** the command exits successfully, reports already-stopped outcomes as appropriate, and leaves the registry with zero active rows (consistent with single-ID stop semantics).

---

##### User Story 3 - Discover the command and preserve single-ID stop (Priority: P2)

An operator learns bulk stop from help text. Existing `supervisor stop <instance-id>` behavior remains unchanged.

**Why this priority**: Prevents confusion between bulk and targeted stop and avoids breaking scripts that pass opaque IDs.

**Independent Test**: Run `supervisor stop --help`; confirm documentation for `<instance-id>` and for `all`. Run `supervisor stop <id>` on a running instance and confirm behavior matches the 002 stop contract.

**Acceptance Scenarios**:

1. **Given** Supervisor is installed, **When** the operator runs `supervisor stop --help`, **Then** help documents stopping one instance by ID and stopping every tracked instance via `stop all`, and does not describe interactive prompting.
2. **Given** a running instance with a known ID, **When** the operator runs `supervisor stop <instance-id>`, **Then** behavior is unchanged from the status-and-stop CLI feature (required single ID argument, same messages and exit codes for not-found, already-stopped, and live failure).
3. **Given** an operator passes `all` as the sole argument to stop, **When** the command runs, **Then** it executes bulk stop and is not interpreted as a literal instance ID lookup first.

---

##### Edge Cases

- One live instance fails to terminate while others succeed: the system continues attempting the remaining instances, reports which IDs failed, and exits with the same non-zero general-error class used when a single-ID live stop fails.
- Concurrent `start` or single-ID `stop` while `stop all` runs: registry updates follow existing locking conventions; no duplicate IDs and no torn registry; each instance is stopped at most once.
- Instance in `starting` state: included in bulk stop the same as `running` (tear down owner/browser and remove registry row when stop succeeds).
- Operator sends interrupt during bulk stop: the system stops scheduling further instances, leaves the registry consistent with instances already fully stopped (rows removed as in single-ID stop), reports how many completes before interrupt, and exits with a non-zero code indicating the command did not finish the full set.
- Reserved word `all`: only honored as the sole argument to `stop` for bulk teardown; opaque instance IDs generated by Supervisor are not the literal string `all` (see Assumptions).
- More than one positional argument to `stop` (for example `supervisor stop <id1> <id2>` or `supervisor stop all extra`): Cobra usage error exit `2`; no stop runs. The shell command `supervisor stop all` passes exactly one argument (`all`) to `stop`.
- `stop` with no arguments: unchanged usage error from 002 (instance ID required).

#### Requirements *(mandatory)*

##### Functional Requirements

- **FR-001**: Supervisor MUST accept `supervisor stop all` as an operator-facing invocation that stops every instance row remaining in the registry after reconciliation, using the same per-instance stop, profile cleanup, and registry-removal semantics as `supervisor stop <instance-id>`.
- **FR-002**: `stop all` MUST NOT prompt on standard input and MUST be suitable for non-interactive scripts.
- **FR-003**: When the registry has zero instance rows after reconciliation, `stop all` MUST print a message equivalent in meaning to the one-shot status empty state (`No instances are running.`), MUST NOT modify the registry, and MUST exit successfully.
- **FR-004**: For each instance targeted by `stop all`, outcomes MUST match single-ID stop: successful live stop removes the row and reports `stopped instance <id>`; unknown ID after reconciliation is skipped without usage error; already-stopped rows report the existing already-stopped wording and are pruned as today.
- **FR-005**: When at least one snapshotted instance hits an **operational failure**, `stop all` MUST still attempt the remaining snapshot IDs, MUST report each failure distinctly on standard error, and MUST exit with the general-error class (`1`) if any operational failure occurred (even when other IDs succeeded). **Operational failure** means `stopInstance` returns a non-nil error to the bulk loop—the same conditions that make single-ID `stop` exit `1` today (for example registry `store.Update` failure after a live terminate attempt), excluding not-found, already-stopped, and user interrupt.
- **FR-006**: When every snapshotted ID ends in live stop, already-stopped, or not-found (no operational failure) and the command was not interrupted, `stop all` MUST exit successfully.
- **FR-007**: `stop all` MUST print a one-line summary after processing that states how many instances were stopped and how many were already absent or already stopped (counts may be zero).
- **FR-008**: `supervisor stop <instance-id>` with any ID other than the reserved bulk token MUST remain unchanged from the 002 stop contract (exactly one argument, no stdin).
- **FR-009**: The reserved bulk token MUST be exactly `all` (case-sensitive per existing CLI conventions unless planning documents otherwise).
- **FR-010**: Operator help for `stop` MUST document both single-ID and `all` forms and MUST NOT claim that `all` is an instance ID format.
- **FR-011**: Integration and quickstart documentation that today say “stop all” informally MUST be updated to name `supervisor stop all` as the supported bulk teardown command.

##### Key Entities

- **Bulk stop request**: A non-interactive `stop` invocation whose sole argument is the reserved token `all`.
- **Stop target set**: The ordered list of instance IDs read from the registry immediately after reconciliation at the start of `stop all` (snapshotted so mid-run registry changes from other terminals do not skip or double-stop IDs incorrectly).
- **Per-instance stop outcome**: The same success, not-found, already-stopped, or operational-failure classification used by single-ID stop, aggregated into the bulk summary.

#### Success Criteria *(mandatory)*

##### Measurable Outcomes

- **SC-001**: With five concurrently registered running instances, one `stop all` invocation removes all five from the next one-shot status output within 60 seconds on a typical development host, without operator input.
- **SC-002**: With zero registered instances, `stop all` completes and returns control to the shell in under 3 seconds with a success exit code.
- **SC-003**: In 10 consecutive bulk-stop runs against an empty registry, 100% exit successfully with the empty-state message and no registry modification.
- **SC-004**: Scripts can replace N sequential `stop <id>` calls after status parsing with a single `stop all` in documented quickstart teardown flows.
- **SC-005**: Help text for `stop` mentions both single-ID and `all` forms with zero references to interactive stop prompting.

#### Assumptions

- Instance IDs remain opaque, URL-safe strings that are not assigned the literal value `all`; bulk stop therefore does not collide with a real ID.
- Single-ID stop semantics, exit codes (including usage error for missing argument), reconciliation, profile removal, and log file retention rules from prior features remain the authority for each instance during bulk stop.
- `stop all` is the supported bulk lifecycle teardown: it stops processes and removes instance rows together. Supervisor no longer exposes a top-level `clear` command (removed in the logs-clear feature); `logs clear` only deletes eligible log files and does not modify the instance registry or stop browsers.
- Order of stopping among IDs is not operator-visible; only outcomes and counts matter for v1.
- Linux and WSL2 remain the supported operator environments (unchanged from 001).
