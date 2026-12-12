# Feature Specification: Exclude Initial Iframe Score History (Timing in Scores)

**Feature Branch**: `028-timing-in-scores`

**Feature Directory**: `specs/028-timing-in-scores`

**Created**: 2026-12-12

**Status**: Draft

**Input**: User description: "`game scores` and strategy are taking the history of scores when the iframe is loaded the first time, it shouldn't load it"

**Related features**: Amends [023 — Historical Aviator Scores](../023-historical-scores-for-aviator/spec.md), [025 — Accumulated Aviator Scores](../025-accumulated-aviator-scores/spec.md), and [027 — Aviator Wait-and-Bet Strategies](../027-strategies-for-aviator/spec.md) for what enters an instance's session score history when the game iframe loads for the first time. Eligibility, refusal classes, CLI invocation, stdout/stderr formatting, cumulative post-load retention, and strategy rule syntax remain as specified in **023**, **025**, and **027** unless explicitly amended here.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Exclude pre-existing history from `game scores` on initial iframe load (Priority: P1)

When an operator starts a supervised Aviator instance and the game iframe loads for the first time, the game interface already displays a history strip of past round multipliers from before the session began. When the operator runs `supervisor game scores <instance-id>`, the output must not include any of those pre-existing historical multipliers—it must contain only multipliers from live rounds that complete after the game iframe has loaded and live observation has started.

**Why this priority**: Including pre-session multipliers in `game scores` contaminates session records with rounds the operator's instance never participated in, breaking downstream analytics and operator trust in session output.

**Independent Test**: Start a supervised Aviator instance against a local stand-in whose game iframe loads with pre-existing historical multipliers already displayed. Run `supervisor game scores <instance-id>` before any new round completes and confirm empty standard output; then advance the stand-in by one or more new rounds, run `supervisor game scores <instance-id>` again, and confirm only the newly completed round multipliers appear in chronological order.

**Acceptance Scenarios**:

1. **Given** a supervised Aviator instance that is `running` and has reached **Aviator ready**, and the game iframe loaded for the first time with pre-existing historical multipliers already visible in the game's history strip, **When** no new round has completed since initial load and the operator runs `supervisor game scores <instance-id>`, **Then** the command exits successfully and writes zero bytes to standard output (empty snapshot).
2. **Given** the same instance after initial iframe load with pre-existing historical multipliers visible, **When** one new live round completes and the operator runs `supervisor game scores <instance-id>`, **Then** standard output contains exactly one line matching that newly completed round's multiplier and none of the pre-existing historical multipliers.
3. **Given** the same instance after multiple new live rounds have completed (including when earlier live rounds have scrolled off the visible history strip), **When** the operator runs `supervisor game scores <instance-id>`, **Then** standard output contains all live rounds completed since initial load in oldest-to-newest order and still excludes every pre-existing historical multiplier from before load.
4. **Given** the same instance where multiple live rounds complete before the operator invokes `game scores` for the first time, **When** the operator runs `supervisor game scores <instance-id>`, **Then** standard output contains only those live rounds completed after initial load and none of the pre-existing history.

---

### User Story 2 - Prevent strategies from evaluating or betting on initial iframe history (Priority: P1)

When an operator starts a strategy-backed Aviator instance, the active strategy must start with an empty session score history once the game iframe loads for the first time. Pre-existing multipliers already displayed in the game interface at initial load must not trigger bet conditions, satisfy trailing-window rules (such as last *k* rounds below a threshold), or advance round-wait counters.

**Why this priority**: Acting on stale pre-load history causes strategies to place unintended bets immediately upon entry or advance past configured wait periods before the operator's live session has actually observed those rounds—directly risking real-balance automation discipline.

**Independent Test**: Start a strategy-backed Aviator instance against a local stand-in whose game iframe loads with pre-existing historical multipliers that already satisfy the active strategy's conditions (for example, enough consecutive low multipliers to trigger a wait-and-bet rule). Confirm no bet is placed and wait counters do not advance from initial history; then emit live rounds and verify the strategy evaluates and triggers strictly based on the rounds completed after initial load.

**Acceptance Scenarios**:

1. **Given** a strategy-backed Aviator instance where the game iframe loads for the first time with pre-existing historical multipliers that would satisfy the strategy's condition (such as `when newest` or `when last k below`), **When** no new live round has completed yet, **Then** the strategy does not evaluate those pre-existing multipliers as live rounds, does not advance any wait-round counter, and places zero bets.
2. **Given** a strategy requiring *k* consecutive recent multipliers matching a condition (for example, last 3 rounds below `2.00`), and the game iframe loaded with 3 or more pre-existing multipliers below `2.00`, **When** fewer than *k* new live rounds (for example, 1 or 2 rounds) complete below `2.00`, **Then** the strategy does not combine pre-existing multipliers with live multipliers and does not place a bet.
3. **Given** the same strategy and pre-load state, **When** *k* new live rounds complete after initial load and satisfy the strategy's conditions, **Then** the strategy evaluates those *k* live rounds and places a bet according to its normal rules.
4. **Given** a strategy with a `wait` of *N* rounds, and the game iframe loads with pre-existing historical multipliers, **When** live rounds begin completing, **Then** the strategy waits a full *N* newly completed live rounds after initial load before its wait requirement is satisfied.

---

### User Story 3 - Communicate live-only session boundary clearly to operators (Priority: P3)

An operator reading command help for `game scores` must understand that the recorded session scores start from live rounds completed after the game loads for the current instance run, and intentionally exclude prior game history that was already shown when the game opened.

**Why this priority**: Operators who see past multipliers on screen immediately after `start` need clear expectations about why `game scores` is initially empty until the first live round finishes.

**Independent Test**: Run `supervisor game scores --help` and confirm the help text states that output includes only rounds completed after the game iframe loads for the current run, excluding pre-existing history displayed on initial load.

**Acceptance Scenarios**:

1. **Given** Supervisor is installed, **When** the operator runs `supervisor game scores --help`, **Then** the help text explains that recorded scores begin with live rounds completed after the game loads for the current run and do not include prior history already displayed on initial load.

---

### Edge Cases

- **Live round matches a pre-existing multiplier value**: If the first live round after initial load produces the exact same numeric multiplier as the newest pre-existing multiplier (for example, the pre-load history ends with `1.20x` and the first live round also ends at `1.20x`), that live round MUST still be detected, recorded as the first entry in `game scores`, and delivered to strategy evaluation.
- **Initial history arrives as a batch right after iframe load**: If the game iframe briefly displays an empty strip during initialization and then populates its initial batch of prior historical multipliers all at once as part of first-time loading, that initial pre-session history MUST be treated as baseline history and excluded from `game scores` and strategy evaluation—not ingested as multiple simultaneously completed live rounds.
- **Game iframe starts with genuinely zero historical rounds**: If the game opens with no prior history at all (for example, on a fresh stand-in), the baseline is empty and the very first live round that completes MUST be recorded in `game scores` and evaluated by the strategy without being discarded.
- **Repeated `game scores` reads before any live round completes**: Running `supervisor game scores <instance-id>` multiple times while pre-existing history is visible and no new round has finished MUST return empty standard output every time and leave the instance running.
- **Consecutive identical live rounds**: Two consecutive live rounds with the same multiplier value after initial load MUST still each be recorded once in `game scores` and evaluated as distinct round completions by the strategy.
- **Consistent behavior across all modes and origins**: Exclusion of pre-load history applies identically to headed and `--headless` instances, demo and real play, and local stand-in and live casino sessions.
- **Unchanged refusal and lifecycle rules**: `game scores` refusal conditions (missing ID, unknown ID, not `running`, non-`aviator` game, or `entry` still `entering`) and instance lifecycle semantics remain unchanged from **023** and **025**.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: When a supervised Aviator instance loads the game iframe for the first time and reaches **Aviator ready**, Supervisor MUST capture any pre-existing historical multipliers already present in the game interface as baseline context only and MUST NOT add them to the instance's session score log.
- **FR-002**: `supervisor game scores <instance-id>` MUST exclude all pre-existing historical multipliers displayed when the game iframe first loads; if no live round has completed since initial load, the command MUST exit successfully with empty standard output.
- **FR-003**: `supervisor game scores <instance-id>` MUST record and output every live round multiplier that completes after the game iframe has loaded for the current instance run, ordered oldest to newest, preserving **025** cumulative retention even after earlier live rounds scroll off the visible history strip.
- **FR-004**: Strategy evaluation (**027**) MUST begin with zero observed rounds when the game iframe loads for the first time and MUST NOT ingest, evaluate, advance wait counters on, or trigger bets from pre-existing historical multipliers displayed on initial load.
- **FR-005**: Strategy evaluation MUST NOT blend pre-existing pre-load multipliers with newly completed live multipliers when evaluating multi-round rules (such as `when last k below`); only live rounds completed after initial load may satisfy strategy conditions.
- **FR-006**: When a new live round completes after initial load—even if its multiplier value is identical to one or more multipliers in the pre-existing initial history—Supervisor MUST record that live round in `game scores` and trigger normal strategy evaluation for it.
- **FR-007**: When the game iframe loads with an empty initial history strip (no pre-existing rounds), Supervisor MUST record and evaluate the very first live round that completes without treating it as excluded initial history.
- **FR-008**: If the game iframe populates its initial pre-session history strip shortly after initial load (multiple prior multipliers appearing together as the game initializes), Supervisor MUST treat that initial history population as pre-session baseline rather than newly completed live rounds.
- **FR-009**: Pre-load history exclusion MUST apply identically across headed and `--headless` instances, demo and real play, and local stand-in and live casino origins.
- **FR-010**: Existing `game scores` eligibility, refusal classes, output formatting, and non-disruptive read behavior from **023** and **025**, as well as strategy auto-cashout re-verification and hard-stop behavior from **027**, MUST remain unchanged.
- **FR-011**: `supervisor game scores --help` MUST document that returned scores include only live rounds completed after the game loads for the current run and exclude prior history shown on initial load.
- **FR-012**: Automated tests on the local Aviator stand-in MUST verify: (a) `game scores` returns empty output immediately after initial iframe load when pre-existing history is displayed; (b) `game scores` records only subsequent live rounds (including when a live round's value equals a pre-existing value); (c) a strategy whose conditions are already satisfied by pre-existing initial history does not bet or advance prematurely, and triggers only after sufficient new live rounds complete; and (d) an initially empty strip still captures the first live round.

### Key Entities

- **Initial History Baseline**: The set of pre-existing round multipliers already belonging to past rounds when the game iframe loads for the first time; observed only to establish the boundary between prior history and live play, never recorded in the session score log or passed to strategies.
- **Live Session Round**: A crash-game round that completes after the game iframe has finished initial loading and live observation has started for the current instance run.
- **Session Score Log**: The chronological (oldest-to-newest) sequence of Live Session Rounds recorded for one supervised instance run; shared source of truth for both `supervisor game scores` and active strategy evaluation.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In 100% of test runs where the game iframe opens with pre-existing historical multipliers and zero new rounds have completed, `supervisor game scores <instance-id>` exits successfully with zero lines on standard output.
- **SC-002**: In 100% of test runs where pre-existing historical multipliers are followed by *M* new live rounds, `supervisor game scores <instance-id>` outputs exactly *M* lines matching those live rounds in chronological order, with 0% leakage of pre-existing multipliers.
- **SC-003**: In 100% of strategy test runs where pre-existing initial history satisfies a strategy's trigger conditions, zero bets are placed before the required number of new live rounds complete after initial load.
- **SC-004**: In 100% of strategy test runs where the required *k* live rounds complete after initial load (including when a live round repeats a pre-existing multiplier value), the strategy evaluates the live rounds and triggers as configured without false misses.
- **SC-005**: `supervisor game scores --help` explicitly documents the exclusion of pre-load history in a single help review pass, and 100% of existing refusal and lifecycle checks from **023**, **025**, and **027** continue to pass.

## Assumptions

- Both `game scores` and strategy evaluation read from the same underlying session score log (**025** / **027**), so establishing a clean post-load baseline for the session score log keeps `game scores` and strategies consistently aligned.
- This feature intentionally amends earlier stand-in assumptions from **023** and **025** where pre-seeded initial history on first load was returned immediately by `game scores`; existing automated tests that assert pre-load seed values appear immediately without advancing a live round will be updated to reflect the amended behavior.
- No new CLI commands or flags are required; operators continue using `supervisor game scores <instance-id>` and existing session configuration (`data.strategy`).
- Scope remains limited to `aviator` on supported casinos (`onewin` and loopback stand-in), consistent with **023**, **025**, and **027**.
- Default automated verification uses the local Aviator stand-in without hitting live casino hosts; live-casino verification may be performed separately.
