# Feature Specification: Historical Aviator Scores (game scores)

**Feature Branch**: `feature/historical-scores`

**Feature Directory**: `specs/023-historical-scores-for-aviator`

**Created**: 2026-11-29

**Status**: Draft

**Input**: User description: "new command 'game' and a subcommand 'scores' that will print to stdout all scores the aviator game has reached up to that moment" (assessment slug: `historical-scores-for-aviator`)

This feature **adds** operator commands under `game`; it does not change `start`, `status`, `stop`, `screenshot`, `html`, `watch`, or `logs` except where this spec explicitly amends help or root command discovery.

## Clarifications

### Session 2026-11-29

- Q: Should `game scores` be allowed on any instance that is `running`, **Aviator ready**, and registered for `aviator`, regardless of whether that instance was started with `--headless` or headed (visible window)? → A: Both headed and headless — same rules whenever **Aviator ready**; no extra mode flag on `game scores` and no refusal based on the instance’s headless flag (aligned with `screenshot`).
- Q: Should `game scores` work the same for instances that reached **Aviator ready** in demo play as for those in real play, as chosen in the session file at `start`? → A: Demo and real — identical eligibility when **Aviator ready**; the session file’s play mode does not permit or deny reads; demo and real share the same history UI.
- Q: For v1, should `game scores` be allowed on a live-casino instance that is `running`, **Aviator ready**, and `aviator`, or limited to the local Aviator stand-in used in default tests? → A: Stand-in and live — same rules when **Aviator ready**; default automated tests remain on the loopback stand-in only (same pattern as `screenshot` / **007**).
- Q: Should `game scores` be allowed only when the instance is `running` and registry entry is `ready`, and refused while entry is still `entering` even if status already shows `running`? → A: `running` and **Aviator ready** required; for `onewin` Aviator that means registry `entry` = `ready`; refuse `entering` with the same not-ready failure class (aligns with **007** status phases).

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Read Aviator round history from a running instance (Priority: P1)

An operator who already has a supervised instance in **Aviator ready** state wants the crash-game round multipliers the game UI currently shows in its historical strip—without opening the browser, taking a screenshot, or parsing an image by hand. They run `game scores` with that instance ID and pipe or save the result.

**Why this priority**: Structured historical multipliers are the core outcome; scripts and monitoring can use them only when the command returns a complete snapshot on standard output.

**Independent Test**: Against the local Aviator stand-in used for **007** entry confirmation, start one instance that reaches **Aviator ready**, run `supervisor game scores <instance-id>`, and confirm standard output lists every multiplier value the stand-in exposes in its history at that moment, in order, with no extra prompt and with the instance still running afterward.

**Acceptance Scenarios**:

1. **Given** an instance that status shows as `running` and whose registered game is `aviator` and has reached **Aviator ready**, **When** the operator runs `supervisor game scores <instance-id>`, **Then** the command writes to standard output only the multiplier values from the game’s visible round history at invocation time—one value per line—from oldest to newest among the values returned, exits successfully within 15 seconds, does not read from standard input, and leaves the instance running with the same owner and browser process as before.
2. **Given** the game history contains zero visible rounds on the stand-in (empty history), **When** the operator runs `supervisor game scores <instance-id>`, **Then** the command exits successfully and writes nothing to standard output (empty snapshot).
3. **Given** a successful read, **When** the operator runs `supervisor game scores <instance-id>` again on the same still-running instance after at least one new round appears in the UI history, **Then** the second output reflects the updated history (including any new values) without requiring instance restart.
4. **Given** one running Aviator instance, **When** the operator runs `supervisor game scores` with that ID while `screenshot` or `watch` is also active on the same ID, **Then** scores still returns the history snapshot and does not stop the other command’s session.
5. **Given** two instances that both reached **Aviator ready**, one started with `--headless` and one headed, **When** the operator runs `supervisor game scores` on each ID, **Then** both succeed under the same rules with no mode-specific flag on `game scores`.
6. **Given** two instances that both reached **Aviator ready**, one entered via demo and one via real play per the session file, **When** the operator runs `supervisor game scores` on each ID, **Then** both succeed under the same rules and read from the same style of visible history strip.

---

### User Story 2 - Refuse reads that cannot succeed (Priority: P1)

An operator or script may invoke `game scores` with a missing ID, an unknown ID, a non-running instance, or an instance that is not in a state where Aviator history can be read. The command must fail clearly and must not print misleading score lines on standard output.

**Why this priority**: Downstream automation must distinguish usage errors, missing instances, wrong lifecycle state, and wrong game from a genuine empty history.

**Independent Test**: Run `supervisor game scores` with no ID, an unknown ID, a not-running ID, and a running instance that has not reached **Aviator ready** on the stand-in; confirm each failure class is distinct, no score lines appear on standard output, and the registry is unchanged except by pre-existing lifecycle.

**Acceptance Scenarios**:

1. **Given** `game scores` is run with no instance ID, more than one ID, or a blank ID, **When** the command runs, **Then** it does not prompt on standard input, writes no score lines to standard output, explains that an instance ID is required, and fails as a usage error.
2. **Given** an instance ID that status does not list, **When** the operator runs `supervisor game scores <instance-id>`, **Then** the command fails, reports that the instance was not found, writes no score lines to standard output, and does not change other instances.
3. **Given** a tracked row that status shows as not `running` (including `starting`, `stopping`, or stopped), **When** the operator runs `supervisor game scores <instance-id>`, **Then** the command fails, reports that the instance is not running, writes no score lines to standard output, and does not stop or alter other instances.
4. **Given** a row that status shows as `running` with registry `entry` still `entering` (Aviator not ready yet), **When** the operator runs `supervisor game scores <instance-id>`, **Then** the command fails with the same not-ready failure class as a not-yet-ready instance, writes no score lines to standard output, and leaves the instance running.
5. **Given** a running instance whose registered game is not `aviator` or whose automation has not reached **Aviator ready** (including `entry` not `ready`), **When** the operator runs `supervisor game scores <instance-id>`, **Then** the command fails with a clear reason that history cannot be read yet, writes no score lines to standard output, and leaves the instance running if it was running before the attempt.
6. **Given** the instance disappears or history cannot be retrieved during the read, **When** the command ends, **Then** it fails, does not claim success, and does not print a partial history as if complete.

---

### User Story 3 - Discover the command and keep game scope narrow (Priority: P2)

An operator learns the new surface from help. Only Aviator historical scores are in scope for v1; the `game` group exists so future game-specific subcommands can be added without overloading top-level commands.

**Why this priority**: CLI discoverability and constitution alignment (named game `aviator` only for this behavior).

**Independent Test**: Run `supervisor help`, `supervisor game --help`, and `supervisor game scores --help`; confirm documented invocation, required instance ID, Aviator-only scope, and non-interactive behavior. Confirm `worker` remains off the operator command list as today.

**Acceptance Scenarios**:

1. **Given** Supervisor is installed, **When** the operator runs `supervisor help`, **Then** `game` appears among operator-facing commands with a short description that it groups game-specific operator actions.
2. **Given** the operator runs `supervisor game --help`, **When** help is shown, **Then** it lists `scores` as a subcommand and does not claim support for other games in v1.
3. **Given** the operator runs `supervisor game scores --help`, **When** help is shown, **Then** it documents the required instance ID, that output is a one-shot snapshot on standard output, that only `aviator` is supported, that the instance must be `running` with **Aviator ready** (for `onewin`, `entry` `ready`, not `entering`), that headed and headless instances are both supported with no extra display-mode flag, and that stand-in and live origins use the same rules.

---

### Edge Cases

- History longer than the UI retains: output includes only the values currently visible in the game history at read time, not rounds aged off the strip.
- Duplicate multiplier values in the strip: each visible pill or chip in order is emitted as its own line even when numerically equal to a neighbor.
- Very large multiplier display strings (for example values with many digits): emitted as shown in the game UI without truncation on standard output.
- Concurrent `game scores` and `stop` on the same ID: if the instance stops mid-read, the command fails without a complete-history success outcome.
- Operator runs `game` with no subcommand: usage error consistent with other command groups; no scores printed.
- Unknown subcommand under `game` (for example `supervisor game bet`): unknown-command or usage error; no scores printed.
- Headed vs headless fleet: history reads use the same eligibility rules; the registry `headless` flag does not by itself permit or deny `game scores`.
- Demo vs real play: session-file play choice does not change `game scores` eligibility; both paths expose the same history UI once **Aviator ready**.
- Loopback stand-in vs live casino: origin does not change eligibility; only **Aviator ready** and visible history at read time matter for operators.
- `running` with `entry` `entering`: history read disabled until `entry` becomes `ready`; `running` alone is insufficient.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Supervisor MUST expose `supervisor game` as an operator-facing command group and `supervisor game scores` as a subcommand that accepts exactly one argument: the target instance ID.
- **FR-002**: `game scores` MUST NOT read from standard input and MUST be suitable for non-interactive scripts.
- **FR-003**: When the target instance is `running`, registered for game `aviator`, and **Aviator ready**, `game scores` MUST read the visible round-history multipliers from that instance’s current game surface and print each value as one line on standard output, ordered from oldest to newest among the values read, then exit successfully. For `onewin` Aviator instances, **Aviator ready** MUST mean registry `entry` is `ready` as in **007** (not `entering`).
- **FR-004**: Each printed line MUST represent a single round multiplier using the same numeric form the game UI shows for that history entry (including decimal separator and scale), without decorative prefixes or suffixes added by Supervisor beyond what the UI displays for that entry.
- **FR-005**: Diagnostic messages, errors, and summaries MUST go to standard error (or the project’s established non-stdout stream for CLI errors); standard output MUST contain only score lines on success.
- **FR-006**: When the visible history is empty, `game scores` MUST exit successfully with an empty standard output body.
- **FR-007**: `game scores` MUST refuse invocation when the instance ID is missing, unknown, not `running`, not `aviator`, or not **Aviator ready**, with distinct failure outcomes aligned with screenshot and watch refusal patterns where applicable. For `onewin` Aviator, `running` with `entry` `entering` MUST fail as not **Aviator ready** (not as not running).
- **FR-007a**: `game scores` MUST NOT refuse an otherwise eligible instance solely because it was started headed or with `--headless`; display mode MUST NOT require a separate operator flag on `game scores` for v1.
- **FR-007b**: `game scores` MUST NOT refuse an otherwise eligible instance solely because the session file selected demo or real play; when **Aviator ready**, both paths MUST be readable because the history strip uses the same UI.
- **FR-008**: A successful `game scores` MUST NOT stop, restart, or navigate the instance away from the Aviator play surface.
- **FR-009**: v1 MUST support historical scores only for game identifier `aviator` on instances Supervisor already supports for Aviator entry (**007** and successors); other games MUST be rejected until a future spec registers them.
- **FR-009a**: `game scores` MUST apply the same eligibility and output rules on loopback stand-in instances and on live-casino instances whenever **Aviator ready**; v1 MUST NOT restrict the command to stand-in-only origins.
- **FR-010**: Root and subcommand help MUST document `game` and `game scores` per User Story 3 without exposing internal worker commands.
- **FR-011**: Automated tests MUST cover: successful read on the local Aviator stand-in with non-empty history, empty history on the stand-in, usage error for missing ID, not-found ID, not-running ID, not-ready instance (`entry` `entering` or missing ready), and refusal while `running` but `entry` is not `ready`; at least one successful stand-in read MUST use `--headless` start. Live-casino `game scores` verification MAY be manual or external and MUST NOT gate the default test run; product behavior on live MUST still match stand-in eligibility rules when **Aviator ready**.

### Key Entities

- **Score line**: One round multiplier value from Aviator’s visible history at read time; one line on standard output.
- **History snapshot**: The ordered set of score lines returned by a single `game scores` invocation; not a live stream.
- **Aviator ready**: The same entry milestone defined in **007** (game launch surface present and registered ready marker visible); for supervised `onewin` Aviator, `status` exposes this as registry `entry` = `ready`. History reads are disabled while `entry` is `entering`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: On the local Aviator stand-in with a seeded non-empty history, `supervisor game scores <instance-id>` completes within 15 seconds, exits successfully, and prints at least one line on standard output that matches the stand-in’s documented history values in order.
- **SC-002**: In 10 consecutive invocations against an empty-history stand-in state, 100% exit successfully with zero bytes on standard output.
- **SC-003**: For missing ID, unknown ID, and not-running ID cases, 100% of attempts produce no score lines on standard output and exit with the same error classes scripts already use for `screenshot` refusal cases.
- **SC-004**: After a successful read, a `status` check within 5 seconds still shows the same instance as `running` with unchanged instance ID.
- **SC-005**: Help for `game scores` mentions required instance ID, Aviator-only scope, and one-shot standard output in 100% of manual help review (single documented pass).

## Assumptions

- Operators target a specific supervised instance by opaque ID, consistent with `screenshot`, `watch`, and `logs`.
- Headed and headless instances follow the same history-read eligibility when **Aviator ready**, consistent with `screenshot` capture after entry (**007**, **003**).
- Demo and real Aviator entry (**007**) present the same on-screen history strip after **Aviator ready**; play mode is not a separate enablement gate for v1.
- Loopback stand-in and live casino are both in scope for operator use when **Aviator ready**; CI and default tests use the stand-in only, consistent with **007** confirmation boundaries.
- Between `start` exit and `entry` `ready`, operators may see `running` with `entering`; `game scores` stays disabled until `entry` is `ready`.
- “Scores” means crash-game round multipliers from Aviator’s on-screen history strip, not bet amounts, balances, or operator-stored aggregates.
- **Amendment (025)**: `game scores` output is the session log since Aviator ready, including multipliers no longer shown in the history strip. The 64 KiB JSON ceiling from the original 023 plan does not apply to session responses. See [025](../025-accumulated-aviator-scores/spec.md).
- **Aviator ready** semantics and stand-in behavior remain authoritative from **007**; this feature reads history after that milestone.
- Linux and WSL2 remain the supported operator environments.
- Ordering oldest-to-newest matches left-to-right order in the typical Aviator history strip; if the stand-in uses a different visual order, tests document the stand-in’s canonical order.