# Feature Specification: Accumulated Aviator Scores (game scores session history)

**Feature Branch**: `feature/no-limits-historical-scores`

**Feature Directory**: `specs/025-accumulated-aviator-scores`

**Created**: 2026-12-04

**Status**: Implemented (amended 2026-12-04 for merge semantics; amended 2026-12-11 for OOPIF background polling and gap resync)

**Input**: User description: "`game scores <instance-id>` should print all scores the Aviator has reached up to that moment, even if the game's history doesn't show them anymore, this spec is related to specs/023-historical-scores-for-aviator" (slug: `historical-scores-for-aviator-2`)

**Related feature**: [023 — Historical Aviator Scores (game scores)](../023-historical-scores-for-aviator/spec.md). This spec **extends** the same operator command (`supervisor game scores`) so the snapshot includes every round multiplier the supervised instance has recorded during the current run, not only the values still painted in the on-screen history strip. Eligibility, refusal classes, stdout/stderr split, and non-interactive behavior remain as in **023** unless this spec explicitly changes them.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Full session history when the UI strip has rolled forward (Priority: P1)

An operator runs Aviator on a supervised instance for many rounds. The game UI only shows a limited number of recent multipliers in `.payouts-block`; older rounds disappear from the strip as new rounds finish. The operator runs `game scores` and needs every multiplier that occurred on that instance since play began—not only the subset still visible on screen.

**Why this priority**: Scripts and analytics depend on complete session history; a visible-strip-only read silently drops data once the UI scrolls or caps the strip.

**Independent Test**: On the local Aviator stand-in, seed or drive rounds so that at least one multiplier was shown earlier but is no longer present in the DOM strip at read time; run `supervisor game scores <instance-id>` and confirm stdout lists that earlier value in correct chronological order together with currently visible values.

**Acceptance Scenarios**:

1. **Given** an instance that is `running`, registered for `aviator`, and **Aviator ready**, and the worker has observed at least three completed rounds during this run while only the two most recent multipliers remain visible in the history strip, **When** the operator runs `supervisor game scores <instance-id>`, **Then** standard output contains one line per observed round multiplier from this run (at least three lines), ordered oldest to newest, including multipliers no longer visible in the strip, and the command exits successfully within 15 seconds.
2. **Given** a successful read as above, **When** the operator runs `game scores` again without stopping the instance, **Then** the second output includes any new rounds that completed since the first read and still preserves all prior rounds from this run in order (no dropped earlier lines).
3. **Given** one running Aviator instance, **When** the operator runs `game scores` while `screenshot` or `watch` is active on the same ID, **Then** scores still returns the accumulated snapshot and does not stop the other command.

---

### User Story 2 - Unchanged refusal and eligibility (Priority: P2)

Operators and scripts must see the same preconditions and error classes as **023**; only the **content** of a successful snapshot grows to include accumulated rounds.

**Why this priority**: Prevents breaking existing automation that depends on refusal timing and messages.

**Independent Test**: Repeat **023** refusal scenarios (missing ID, not running, not aviator, `entry` `entering`) and confirm no score lines on stdout and unchanged failure classes.

**Acceptance Scenarios**:

1. **Given** `entry` is `entering`, **When** `game scores` runs, **Then** it fails as not **Aviator ready** with no score lines on stdout, same as **023**.
2. **Given** the instance is not `running`, **When** `game scores` runs, **Then** it fails as not running with no score lines on stdout.

---

### User Story 3 - Documented cumulative semantics (Priority: P3)

Operators reading help must understand that `game scores` returns session accumulation for the current instance run, not merely the visible strip.

**Why this priority**: Avoids misinterpreting output when stdout line count exceeds visible pills.

**Independent Test**: Run `supervisor game scores --help` and confirm help states that output includes all multipliers recorded for the instance since **Aviator ready**, including rounds no longer shown in the on-screen strip.

**Acceptance Scenarios**:

1. **Given** the operator runs `supervisor game scores --help`, **When** help is shown, **Then** it documents cumulative session history for the current run, **Aviator ready** requirement, and that older strip values may still appear in output after they leave the UI.

---

### Edge Cases

- **No rounds yet after ready**: Successful exit with empty stdout (same as **023** empty visible history).
- **Instance stop or new `start`**: Accumulation for a new run starts empty; a new instance ID or a stopped-then-started instance MUST NOT include prior run multipliers in output.
- **Round observed only once**: Each completed round contributes exactly one line; strip re-renders, duplicate observer snapshots, and repeated full-window DOM reads MUST NOT append the same visible window again (**FR-006**).
- **Live strip updates**: Between reads the on-screen window may insert pills, drop pills from the head or the tail, or slide by more than a few rounds. Accumulation MUST append only the pills that are new relative to the previous visible strip, including when suffix–prefix overlap with the session log is zero.
- **Where the strip is read**: `Refresh` uses the same game document as auto-cashout: one **aviator-next** CDP page target, then one preferred frame (`aviator-next`, or the loopback `frame=live` / `frame=1` stand-in). Aviaport and other Spribe hosts are not score sources. When more than one of those reads is non-empty, the worker MUST keep the strip that contains new pills over a copy of the previous strip. A shorter read that is already inside the previous strip MUST NOT replace it.
- **Very long sessions**: Output may be large; the command still completes within the same 15-second operator deadline as **023** on typical stand-in sessions. There is no fixed byte or line-count cap on successful output for this feature (**025** supersedes **023**'s 64 KiB JSON limit for `SCORES` / `game scores`). Stand-in tests need not simulate thousands of rounds.
- **Concurrent `stop`**: If the instance stops mid-read, the command fails without claiming a complete successful snapshot (**023** edge case unchanged).
- **Headed / headless, demo / real, stand-in / live**: Same eligibility as **023**; accumulation semantics apply whenever **Aviator ready**.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: For the same command `supervisor game scores <instance-id>`, when eligibility matches **023** (`running`, game `aviator`, **Aviator ready**), the command MUST print on standard output every round multiplier the supervisor has recorded for that instance since **Aviator ready** on the current run, one value per line, oldest to newest.
- **FR-002**: The snapshot MUST include multipliers for rounds that are no longer visible in the game’s on-screen history strip at invocation time, provided those rounds were recorded while the instance was **Aviator ready** on this run.
- **FR-003**: The snapshot MUST NOT omit a previously recorded round from this run solely because the UI removed or replaced that pill in `.payouts-block`.
- **FR-004**: Recording MUST begin no earlier than **Aviator ready** and MUST end when the instance stops or the worker exits; multipliers from before **Aviator ready** on this run MUST NOT appear in output.
- **FR-005**: Accumulation MUST be scoped to the current supervised instance run only; restarting the instance or starting a new instance ID MUST NOT carry forward multipliers from a prior run in `game scores` output.
- **FR-006**: Each completed round MUST contribute at most one line on stdout; duplicate lines for the same round MUST NOT appear because of strip re-renders, full-window republish, overlapping CDP reads, or observer/`Refresh` double-ingest.
- **FR-013**: The worker MUST merge each new visible strip against the **previous visible strip** (`lastVisible`) by keeping the longest in-order core of that strip that still appears in the new one, and appending only the pills outside that core, per [contracts/aviator-scores-session.md](./contracts/aviator-scores-session.md). It MUST NOT append the entire new array when core alignment fails, including when suffix overlap with the session log is zero. If `lastVisible` falls completely behind the live strip after a gap, the worker MUST recover only after a second read confirms the new window is actively advancing, appending only the confirmed delta and resyncing `lastVisible` without letting a frozen stale strip poison it.
- **FR-014**: On each `Refresh`, the worker MUST read `.payouts-block` only from the aviator-next game document (and the loopback stand-in frame), using the same target and frame choice as auto-cashout. It MUST choose the candidate that adds pills over an unchanged copy of `lastVisible`, and MUST NOT accept the first non-empty read from a loader or other Spribe host. Reads use a fresh target session; the observer’s long-lived session is only for `bindingCalled`.
- **FR-015**: After **Aviator ready**, the worker MUST continuously poll the game document in the background for the lifetime of the worker so rounds are recorded even on OOPIF frames where `MutationObserver` / `Runtime.addBinding` cannot attach and the operator is not actively running `game scores`. Background polls MUST be serialized against operator `Refresh` calls without blocking `game scores`.
- **FR-007**: **FR-002 through FR-006** apply in addition to **023** output formatting rules (trimmed lines, UI-faithful multiplier text, errors on stderr only on success path).
- **FR-008**: Refusal cases, usage errors, and not-ready failures MUST remain aligned with **023** (**FR-007**, **FR-007a**, **FR-007b** in **023**).
- **FR-009**: A successful `game scores` MUST NOT stop, restart, or navigate the instance away from the Aviator play surface (**023** **FR-008** unchanged).
- **FR-010**: Help for `game scores` MUST state that output is cumulative for the current instance run since **Aviator ready**, not limited to the visible history strip.
- **FR-011**: Automated tests MUST cover: (a) stand-in path where a multiplier leaves the visible strip but remains in `game scores` output; (b) empty accumulation before any round; (c) at least one refusal case carried from **023**. Live verification MAY be manual and MUST NOT gate default `go test`.
- **FR-012**: Successful `game scores` and worker `SCORES` responses MUST NOT refuse, truncate, or omit recorded session multipliers because of a maximum JSON or payload size. The **64 KiB** limit defined in **023** MUST NOT apply to session score log responses after **025** is implemented.

### Key Entities

- **Recorded round multiplier**: One crash-game outcome value (as displayed by the game when the round completes) that the supervisor appends to the session log for the instance run.
- **Session score log**: Ordered list of recorded round multipliers for one instance from **Aviator ready** until stop; source for `game scores` output.
- **Visible strip snapshot**: The subset of multipliers currently rendered in the history UI; may be smaller than the session score log.
- **Aviator ready**: Unchanged from **007** / **023** (for `onewin`, registry `entry` = `ready`).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: On a stand-in scenario where the visible strip shows fewer multipliers than were completed during the run, `supervisor game scores <instance-id>` completes within 15 seconds, exits successfully, and stdout line count equals the number of rounds completed since **Aviator ready** (not merely the visible pill count).
- **SC-002**: In that scenario, 100% of rounds that were visible at any time after **Aviator ready** appear exactly once in stdout, in chronological order.
- **SC-003**: **023** refusal scenarios (missing ID, not running, `entering`) continue to produce zero score lines on stdout in 100% of attempts in automated tests.
- **SC-004**: After a successful read, `status` within 5 seconds still shows the same instance `running` with the same instance ID.
- **SC-005**: `game scores --help` mentions cumulative session history in a single documented help review pass.

## Assumptions

- The game exposes each completed round’s multiplier to the automation surface at least once while the round is “current” history; accumulation depends on observing those completions after **Aviator ready**.
- DOM order within `.payouts-block` is oldest → newest (per **023**). Between reads the visible window may roll, insert before a stable tail, or slide by many pills. Merge keeps the longest remaining in-order core and appends only pills that were not in that core. A core that is only a small fraction of a long strip is not treated as the same window.
- “Up to that moment” means up to `game scores` invocation time on the **current** instance run, not historical data from other operators, browsers, or prior supervisor sessions.
- No new operator command is required; behavior changes apply to existing `game scores` per **023** command discovery.
- Persisting session logs to disk or the registry is out of scope; retention lasts for the life of the running worker unless a future spec adds export.
- Stand-in tests can simulate a capped or rolling strip (e.g., remove older `.payout` nodes while the worker has already seen them) without live casino access.
- Operator time budgets (15-second CLI, worker handler class from **023**) still apply; there is no product-imposed byte cap on the session log or its JSON encoding.