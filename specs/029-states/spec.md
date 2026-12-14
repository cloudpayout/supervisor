# Feature Specification: Instance Activity States

**Feature Branch**: `029-states` (operator branch name may differ)

**Feature Directory**: `specs/029-states`

**Created**: 2026-12-12

**Status**: Draft

**Input**: User description: "a mechanism to see if an instance is betting/waiting/careful, because the user would want to see what the instance is doing" (slug=`states`)

This feature adds operator-visible **activity states** (`waiting`, `careful`, `betting`) to `supervisor session info <instance-id>` so an operator can immediately tell what a running strategy-backed automation instance is currently doing without opening the browser or reading raw logs. It **amends** feature **019** (`supervisor session info`) by adding a `state` line to its plain-text output, and builds on feature **027** (Aviator wait-and-bet strategies) without altering `start`, `status`, `stop`, `watch`, `screenshot`, `logs`, or existing strategy betting behavior.

## Clarifications

### Session 2026-12-12

- Q: What exact conditions define and trigger `waiting`, `betting`, and `careful`? → A: **Derived from strategy progress** on strategy-backed runs:
  - `waiting`: The strategy is observing completed rounds with no progress yet toward the firing bet event (for example, zero consecutive qualifying rounds toward a multi-round streak condition, a wait countdown that has not yet entered the qualifying window, or a non-looping strategy that has completed all of its blocks).
  - `careful`: Progress toward the active strategy block's firing bet event has begun—activated **as soon as the first qualifying round of the firing bet event is achieved** (for example, 1 through `k - 1` consecutive low rounds on a `last k below X` strategy) or whenever the very next completed round can trigger a bet.
  - `betting`: The strategy has placed a bet for the current/upcoming round; the instance remains in `betting` until the next completed round is observed and re-evaluated.
- Q (follow-up): Should `careful` activate only one round before firing (`k - 1`), or earlier? → A: `careful` MUST activate **even when the first round of the firing bet event is achieved** (for example, from the 1st low round onward in a 5-low-round strategy, not only at the 4th).
- Q: Is `careful` purely observational or does it also change automation behavior? → A: **Observational visibility indicator only** in this version; the strategy continues evaluating and placing bets normally. Future implementations may consume `careful` (for example, to avoid restarting an instance to free resources while it is about to bet).
- Q: Where on the Supervisor CLI should operators view the activity state? → A: In **`supervisor session info <instance-id>`** (adding a `state` line alongside `casino`, `game`, `strategy`, and `date`). `supervisor status` output is unchanged.
- Q (follow-up): Should activity state transitions also appear in instance logs? → A: Yes. Whenever the strategy activity state changes, Supervisor MUST emit a `strategy state <prev> -> <next>` NOTICE log line for that instance (visible via `supervisor logs <id>`), containing no secrets.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - View what a running instance is currently doing (Priority: P1)

An operator has one or more running strategy-backed automation instances and wants to know at a glance whether a given instance is `waiting`, `careful`, or `betting` by running `supervisor session info <instance-id>`, without opening a live browser view or manually parsing log files.

**Why this priority**: Immediate visibility into instance behavior is the core user need; without it, operators only know that an instance is running with a strategy, not whether it is idle, about to bet, or actively betting.

**Independent Test**: Start a strategy-backed automation instance on a local stand-in environment, advance rounds to place the instance in `waiting`, then `careful`, then `betting`, and run `supervisor session info <id>` at each stage to verify the `state:` line matches the instance's actual strategy activity.

**Acceptance Scenarios**:

1. **Given** a running strategy-backed instance whose active strategy block has no progress yet toward its firing bet event (for example a 5-low-round strategy with zero consecutive trailing low rounds), **When** the operator runs `supervisor session info <id>`, **Then** the command exits successfully and includes `state: waiting` alongside `casino`, `game`, `strategy`, and `date`.
2. **Given** a running strategy-backed instance that has achieved at least the first qualifying round of its active strategy block's firing bet event without yet firing (for example a 5-low-round strategy with 1, 2, 3, or 4 consecutive low rounds), **When** the operator runs `supervisor session info <id>`, **Then** the command exits successfully and includes `state: careful`.
3. **Given** a running strategy-backed instance whose strategy condition has just fired and placed a bet, **When** the operator runs `supervisor session info <id>` before the next completed round is evaluated, **Then** the command exits successfully and includes `state: betting`.
4. **Given** two concurrent running strategy-backed instances at different stages of their strategies (for example one `waiting` and one `careful` or `betting`), **When** the operator runs `supervisor session info` for each ID, **Then** each instance reports its own independent `state` value with no cross-instance interference.

---

### User Story 2 - Observe activity state transitions across rounds (Priority: P1)

An operator monitoring an active run needs `supervisor session info <id>` to reflect state transitions promptly as rounds complete, so decisions—such as whether it is safe to stop or leave an instance running—are based on current activity rather than stale startup state.

**Why this priority**: Visibility is only trustworthy when transitions between `waiting`, `careful`, and `betting` stay synchronized with live round evaluation.

**Independent Test**: On a local stand-in with advancing rounds, drive a strategy-backed instance through a full cycle (`waiting` -> `careful` -> `betting` -> `waiting`) and confirm `supervisor session info <id>` reports each updated state after the corresponding round completes.

**Acceptance Scenarios**:

1. **Given** an instance reporting `state: waiting`, **When** the first qualifying round of the active strategy block's firing bet event completes (for example the first round below `2.00` in a 5-low-round strategy), **Then** `supervisor session info <id>` updates to `state: careful` without restarting the instance and remains `careful` as additional qualifying rounds accumulate before the bet fires.
2. **Given** an instance reporting `state: careful`, **When** the next completed round breaks the pending condition instead of triggering a bet (for example a high multiplier breaks a low-multiplier streak), **Then** `supervisor session info <id>` returns to `state: waiting`.
3. **Given** an instance reporting `state: careful`, **When** the next completed round satisfies the strategy condition and places a bet, **Then** `supervisor session info <id>` updates to `state: betting`, confirming `careful` does not block or alter normal bet placement.
4. **Given** an instance reporting `state: betting`, **When** the next completed round is observed and the strategy evaluates the updated history, **Then** `supervisor session info <id>` transitions to `waiting`, `careful`, or remains `betting` according to the strategy's progress on that new round.

---

### User Story 3 - Distinguish instances without active strategy evaluation (Priority: P2)

An operator may inspect instances that were started without a session/strategy (blank start), instances still starting or entering a game before strategy evaluation begins, or instances for casinos/games without active strategy automation. `supervisor session info <id>` must clearly indicate that no activity state applies so operators are never misled.

**Why this priority**: Reporting `waiting`, `careful`, or `betting` for a blank or still-entering instance would give operators false confidence about automation status.

**Independent Test**: Start a blank instance (no session file) and a session instance still in `entering`; run `supervisor session info <id>` on each and confirm the `state` line shows `state: null`.

**Acceptance Scenarios**:

1. **Given** an instance started with no session file (blank start), **When** the operator runs `supervisor session info <id>`, **Then** output includes `state: null` alongside `casino: null`, `game: null`, `strategy: null`, and `date`.
2. **Given** a strategy-backed instance whose game entry has not yet completed (`entering` or `starting`), **When** the operator runs `supervisor session info <id>`, **Then** output shows `state: null` until configured entry completes and strategy evaluation begins.
3. **Given** an instance that was stopped and is no longer tracked after reconciliation, **When** the operator runs `supervisor session info <id>`, **Then** the command fails with a not-found error on standard error and leaves standard output empty, consistent with feature **019**.

---

### User Story 4 - Keep output script-friendly, documented, and safe (Priority: P2)

An operator or automation script calling `supervisor session info <id>` expects fixed plain-text lines, updated help text describing the new `state` field, non-interactive execution, and zero exposure of session secrets.

**Why this priority**: Existing scripts and operators rely on `session info`'s strict plain-text contract and CLI discoverability.

**Independent Test**: Run `supervisor session info --help`, invoke `supervisor session info` with missing/unknown IDs, and inspect successful output for exact line count, line ordering, plain-text formatting, and absence of secrets.

**Acceptance Scenarios**:

1. **Given** Supervisor is installed, **When** the operator runs `supervisor session info --help`, **Then** help documents all five output lines (`casino`, `game`, `strategy`, `date`, `state`) and explains the possible `state` values (`waiting`, `careful`, `betting`, `null`).
2. **Given** a valid tracked instance, **When** `supervisor session info <id>` succeeds, **Then** standard output contains exactly five plain-text `label: value` lines in fixed order (`casino`, `game`, `strategy`, `date`, `state`) ending with a single trailing newline, with no JSON syntax and nothing written to standard error.
3. **Given** missing, extra, blank, or unknown instance IDs, **When** `supervisor session info` fails, **Then** it exits non-zero, writes a clear error to standard error only, leaves standard output empty, and prints no secrets or fabricated state values.

---

### Edge Cases

- **Immediate-trigger or single-round strategy blocks**: When a strategy's active block is a wait-only or unconditional block (`wait rounds 1` or bare `bet` with no `when` conditions), the instance enters `careful` once strategy evaluation is active because the very next round will unconditionally place a bet. When a block has only single-round conditions (`when newest ...` or `when last 1 ...` with no multi-round `last k` streak), it reports `waiting` while scanning non-matching rounds and transitions directly to `betting` when a matching round triggers the bet.
- **Completed non-looping strategy**: When a strategy without `loop` finishes its final `bet` block, the instance reports `betting` for that bet placement and, once the next completed round is observed with no remaining blocks, transitions to `waiting` (it MUST NOT remain stuck in `betting` or `careful`).
- **Consecutive bets on looping or multi-block strategies**: If a looping or multi-block strategy fires again immediately on the next completed round, the instance remains in (or re-enters) `betting` without falsely dropping to `null`.
- **Strategy starts before first round arrives**: Once configured entry completes and strategy evaluation starts, the initial activity state is determined immediately from the active block and any available round history (`careful` if progress toward the firing bet event is already present or if the very next completed round can trigger a bet, otherwise `waiting`).
- **Pane drift or failed bet placement**: If a safety stop occurs while the instance is in `waiting`, `careful`, or `betting`, the instance stops per existing **027** safety rules; once removed from tracking, `session info` reports not found rather than stale `betting`.
- **Headless vs. headed and demo vs. real**: Activity state derivation and display behave identically across headless and headed modes and across demo and real play modes once configured entry completes.
- **Concurrent commands**: Running `supervisor session info <id>` while `watch`, `screenshot`, `logs`, `status`, or `game scores` are running MUST be strictly read-only and MUST NOT disrupt strategy evaluation or other commands.
- **Unchanged `supervisor status`**: `supervisor status` columns and formatting remain unchanged by this feature.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Supervisor MUST track an operator-visible **activity state** per running strategy-backed automation instance, distinct from process lifecycle state (`starting`, `running`, `stopping`, `stopped`) and game entry state (`entering`, `ready`).
- **FR-002**: The activity state value MUST be one of the exact lowercase labels `waiting`, `careful`, or `betting` while strategy evaluation is active, or the literal `null` when no strategy activity state applies.
- **FR-003**: Supervisor MUST derive each strategy-backed instance's activity state deterministically from its active strategy progress and observed round history:
  - **`betting`**: Set when the active strategy block triggers and places a bet, remaining `betting` until the next completed round is observed and evaluated.
  - **`careful`**: Set when strategy evaluation is active, not currently `betting`, an active block remains, and progress toward the firing bet event has begun (even from the first qualifying round) or the very next completed round can trigger a bet—specifically:
    - For a block with one or more `last k` streak conditions (`k >= 2`, i.e., `below`, `above`, `atleast`, `atmost`): at least **1** consecutive trailing completed round matches the condition (covering rounds `1` through `k - 1` of the streak), any `wait rounds` countdown has at most `k - 1` rounds remaining, and no `last k` condition with equal or larger `k` in the same block is broken on the newest round.
    - For a wait-only block (`wait rounds N` with no `when` conditions): at least **1** round of the wait countdown has completed (or immediately when `N = 1` or bare `bet`).
    - For a single-round condition block (`when newest ...` or `when last 1 ...` with no multi-round `last k` condition): reports **`waiting`** while scanning (no multi-round streak progress yet) and transitions directly to **`betting`** when a matching round fires.
  - **`waiting`**: Set when strategy evaluation is active, no bet was just placed for the current round, and the `careful` condition does not hold (including when 0 consecutive qualifying rounds have occurred toward a `last k` streak, while scanning a single-round `when newest` / `when last 1` condition, during a `skip` block or wait countdown before the qualifying window, or when a non-looping strategy has completed all of its blocks).
- **FR-004**: In this version, `careful` MUST be purely an observational visibility indicator; entering or leaving `careful` MUST NOT pause, delay, cancel, or otherwise alter strategy bet placement or existing safety stop behavior.
- **FR-005**: Supervisor MUST display the activity state in `supervisor session info <instance-id>` by amending **019** FR-005 so successful output prints exactly **five** plain-text `label: value` lines in fixed order: `casino`, `game`, `strategy`, `date`, `state`, ending with a single trailing newline, with no JSON output and empty standard error.
- **FR-006**: When an instance is not running active strategy evaluation (including blank starts, casinos/games without active strategy automation, or instances still in `starting` or `entering`), `supervisor session info <instance-id>` MUST display `state: null`.
- **FR-007**: Activity state MUST update automatically as strategy evaluation starts and as each completed round or bet placement occurs, so subsequent `supervisor session info <instance-id>` calls reflect the current state without restarting the instance or attaching a browser view.
- **FR-008**: Querying `supervisor session info <instance-id>` MUST remain strictly read-only and MUST NOT alter round history, strategy progress, browser navigation, bet placement, or instance lifecycle state.
- **FR-009**: Activity state tracking MUST be isolated per instance so concurrent instances independently report accurate `state` values.
- **FR-010**: Activity state tracking and display MUST behave identically across headless and headed runs and across demo and real play modes once configured entry completes.
- **FR-011**: On every non-zero exit from `supervisor session info` (usage error, unknown instance ID, or storage read failure), standard output MUST remain empty and errors MUST be written to standard error only (preserving **019** FR-005b).
- **FR-012**: Activity state output and errors MUST NOT expose session cookies, credentials, secret file paths, or sensitive account details.
- **FR-013**: `supervisor session info --help` MUST document all five output lines (`casino`, `game`, `strategy`, `date`, `state`) and explain the meaning of `waiting`, `careful`, `betting`, and `null`.
- **FR-014**: `supervisor status` output columns and formatting MUST remain unchanged by this feature.
- **FR-015**: Default automated tests MUST verify `state: waiting`, `state: careful`, `state: betting`, `state: null` (blank start and pre-ready), state transitions across synthetic rounds, and non-interference with bet placement using local stand-in environments with no live casino requests.
- **FR-016**: Whenever a strategy-backed instance's activity state changes (`waiting`, `careful`, `betting`), Supervisor MUST emit a `strategy state <prev> -> <next>` NOTICE log entry for that instance (no redundant logs when unchanged, and no secrets exposed).

### Key Entities

- **Session Info Record (amended from 019)**: Ephemeral five-line plain-text summary returned by `supervisor session info <instance-id>` containing `casino`, `game`, `strategy`, `date`, and `state`.
- **Activity State**: The operator-visible operational label for a tracked instance—`waiting`, `careful`, or `betting` during active strategy evaluation, or `null` when no strategy evaluation is active.
- **Strategy Progress**: The relationship between an instance's active strategy block (remaining wait rounds and streak/multiplier conditions) and its observed round history, used to derive `waiting`, `careful`, and `betting`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Operators can check whether a running instance is `waiting`, `careful`, `betting`, or `null` with a single `supervisor session info <id>` command completing in under 2 seconds, without opening a browser window or inspecting log files.
- **SC-002**: In 100% of default automated stand-in tests covering strategy round progressions, `supervisor session info <id>` reports `state: waiting`, `state: careful`, and `state: betting` accurately after each corresponding transition.
- **SC-003**: In 100% of default automated tests for blank starts and pre-ready instances, `supervisor session info <id>` reports `state: null` and never falsely reports `waiting`, `careful`, or `betting`.
- **SC-004**: In 100% of default automated multi-instance tests with instances in different activity stages, each instance's `session info` reports its own state with zero cross-instance leakage.
- **SC-005**: 100% of existing strategy wait-then-bet scenarios continue to place bets identically while reporting `careful` beforehand, proving `careful` is purely observational with zero regression to existing `start`, `status`, `stop`, or strategy workflows.

## Assumptions

- This feature **amends** feature **019** (`specs/019-session-data`) by expanding `supervisor session info <id>` from four lines to five lines (appending `state: <value>` after `date: <value>`); existing tests asserting the exact four-line `session info` contract will be updated for the five-line contract during implementation.
- This feature builds on feature **027** (`specs/027-strategies-for-aviator`) and initially applies to strategy-backed `onewin` / `aviator` runs; other casinos or games without active strategies report `state: null` until future specs extend them.
- Future features (out of scope for this spec) may consume the `careful` and `betting` activity states to avoid interrupting or restarting an instance to reclaim host resources when a bet is imminent or active.
- `supervisor status` is intentionally not modified in this feature; operators inspect activity state per instance through `supervisor session info <id>`.
- Supervisor remains CLI-only on Linux and WSL2, and default verification runs without live casino sites.
