# Feature Specification: Disable Real-Money Betting

**Feature Branch**: `033-disable-betting`

**Feature Directory**: `specs/033-disable-betting`

**Created**: 2026-12-14

**Status**: Draft

**Input**: User description: "A new top-level property to enable/disable the bets with real-money. It will simply ignore the `bet` directives called by the strategies when executing" (slug=`disable-betting`)

This feature adds a mandatory top-level boolean session property, **`disable_betting`**, across all registered casinos and strategy-backed crash games (`onewin` `aviator`, `onewin` `luckyjet`, and `brazino` `aviator`). When `"disable_betting": true`, an operator can run a full supervised session—including authentication, game entry, first-panel configuration, live score tracking, balance monitoring, strategy evaluation, and activity-state transitions—while safely ignoring every `bet` directive triggered during strategy execution instead of placing wagers. When `"disable_betting": false`, strategy bet placement behaves identically to existing runs.

## Clarifications

### Session 2026-12-14

- Q: What exact top-level JSON property name and boolean polarity should session files use? → A: **`"disable_betting"`** (`true` = ignore strategy `bet` directives; `false` = execute strategy `bet` directives normally).
- Q: Should `"disable_betting"` be optional or mandatory on casino session files? → A: **Mandatory** on every casino session file across all registered casinos (`onewin` and `brazino`). Omitting `"disable_betting"`, setting it to `null`, or supplying a non-boolean value MUST fail session parse before any instance is created or browser is launched. Existing session files and test fixtures must be updated to include `"disable_betting"`.
- Q: When `"disable_betting": true` and a strategy triggers a `bet` directive, how should activity `state` (`session info`) and `supervisor reload` behave? → A: **Keep full `waiting` → `careful` → `betting` transitions** (emitting normal `strategy state <prev> -> <next>` logs alongside a distinct non-secret `strategy bet ignored` log notice instead of `strategy bet placed`) and **keep `supervisor reload` guarding `careful`/`betting` without `--force`** unchanged, providing faithful dry-run visibility of strategy timing and reload behavior.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Run a strategy safely with betting disabled (Priority: P1)

An operator wants to run an authenticated casino session (especially on a real-money account or a casino without a demo mode such as `brazino`) to verify game entry, first-panel setup, score accumulation, live balance reporting, and strategy timing without risking real money. They set `"disable_betting": true` at the top level of their session file and start the instance with `supervisor start`. Supervisor enters the game, configures the first bet panel, tracks newly completed rounds, and executes the bundled strategy as usual—including full `waiting` → `careful` → `betting` activity state transitions—except whenever a strategy block triggers a `bet` directive, Supervisor ignores the wager click, records a `strategy bet ignored` log notice, and continues running subsequent rounds and strategy blocks without stopping the instance.

**Why this priority**: Allowing operators to run live strategies safely without executing wagers is the core value of this feature; without it, validating or monitoring a real-money session risks unintended financial loss.

**Independent Test**: On a local stand-in game environment with advancing synthetic rounds and a bundled wait-and-bet strategy (including single-block, multi-block, and looping strategies), start an instance with `"disable_betting": true`; confirm game entry and first-panel setup succeed, rounds advance through `waiting` → `careful` → `betting` transitions in `supervisor session info <id>`, zero wagers are placed in the game interface, `strategy bet ignored` is recorded in instance logs (without `strategy bet placed` and without secrets), and the instance remains running across subsequent rounds.

**Acceptance Scenarios**:

1. **Given** a valid casino session file with `"disable_betting": true` and a bundled wait-and-bet strategy, **When** `supervisor start` completes configured entry and live rounds satisfy the strategy's trigger conditions, **Then** Supervisor ignores the triggered `bet` directive, places zero wagers in the game interface, transitions activity `state` to `betting`, records `strategy bet ignored` (and does not record `strategy bet placed`) in the instance log without secrets, and keeps the instance running.
2. **Given** a running instance with `"disable_betting": true` executing a multi-block or looping strategy, **When** a strategy block's `bet` directive is ignored, **Then** strategy execution advances past that block normally and continues evaluating subsequent blocks and rounds (transitioning out of `betting` on the next completed round according to the next block's progress) without stalling or re-triggering the same ignored block prematurely.
3. **Given** a running instance with `"disable_betting": true` where the game's bet button is unavailable or disabled at the moment a `bet` directive fires, **When** the strategy triggers that `bet` directive, **Then** Supervisor does not attempt to click the bet button and does not stop the instance for a bet-placement failure.
4. **Given** a running instance with `"disable_betting": true`, **When** the operator runs `supervisor game scores <id>`, `supervisor session info <id>`, `supervisor screenshot <id>`, `supervisor logs <id>`, or `supervisor stop <id>`, **Then** all inspection and lifecycle commands work identically to a normal strategy-backed run, and `supervisor reload <id>` continues refusing `careful`/`betting` without `--force`.

---

### User Story 2 - Require explicit betting selection and refuse missing or invalid values (Priority: P1)

Every casino session file must make an explicit decision by setting `"disable_betting"` to either `false` (enable real-money strategy bets) or `true` (ignore strategy `bet` directives). When `"disable_betting": false`, strategy bet placement operates with 100% parity to existing behavior. When `"disable_betting"` is omitted, `null`, or not a JSON boolean (such as `"true"`, `"false"`, `0`, `1`, `[]`, or `{}`), Supervisor must refuse the session file clearly at parse time before creating any instance or launching any browser.

**Why this priority**: Making `"disable_betting"` mandatory with strict boolean validation prevents accidental real-money bets caused by typos, omitted fields, or unreviewed legacy session files, while keeping `"disable_betting": false` completely reliable.

**Independent Test**: Test session parsing with `"disable_betting": false`, `"disable_betting": true`, omitted `"disable_betting"`, `"disable_betting": null`, and non-boolean values (`"false"`, `"true"`, `0`, `1`, `[]`, `{}`), confirming invalid or missing values fail at parse time with zero instances created; then run a stand-in instance with `"disable_betting": false` and confirm strategy `bet` directives place wagers normally, emit `strategy bet placed`, and still stop the instance on bet-placement failure.

**Acceptance Scenarios**:

1. **Given** a valid casino session file with `"disable_betting": false`, **When** `supervisor start` completes configured entry and live rounds satisfy the strategy's trigger conditions, **Then** Supervisor executes the `bet` directive normally, places the wager in the game interface, transitions activity `state` to `betting`, emits `strategy bet placed`, and stops the instance if bet placement fails.
2. **Given** any casino session file (`onewin` or `brazino`) that omits top-level `"disable_betting"` or sets `"disable_betting": null`, **When** `supervisor start` parses the session file, **Then** parse fails with a clear operator error stating `disable_betting` is required, no instance is created, and no browser is launched.
3. **Given** any casino session file where `"disable_betting"` is not a JSON boolean (for example `"false"`, `"true"`, `0`, `1`, `[]`, or `{}`), **When** `supervisor start` parses the session file, **Then** parse fails with a clear operator error stating `disable_betting` must be a boolean, no instance is created, and no browser is launched.
4. **Given** a casino session file with `"disable_betting"` set to `true` or `false` where session cookies contain secret values, **When** parse fails or strategy execution succeeds, **Then** no cookie values appear in error messages, standard output, standard error, or instance logs.

---

### User Story 3 - Preserve `disable_betting` across reloads, casinos, games, and display modes (Priority: P2)

An operator uses `"disable_betting"` consistently across all supported casinos and crash games (`onewin` `aviator`, `onewin` `luckyjet`, and `brazino` `aviator`), in both headed and headless modes, and may run `supervisor reload <instance-id>` to reclaim browser memory on a long-running dry-run instance even after the original session file has been moved or deleted. Reload must preserve the instance's active `disable_betting` setting so a dry-run observation instance never silently begins placing real-money bets after a reload.

**Why this priority**: Losing `"disable_betting": true` across a reload would expose an operator's real-money account to unintended wagers; uniform behavior across all casinos and games eliminates operator confusion.

**Independent Test**: Start instances with `"disable_betting": true` on `onewin` `aviator`, `onewin` `luckyjet`, and `brazino` `aviator`, remove the original session file from disk, run `supervisor reload <instance-id>` (while `waiting`, or with `--force` if `careful`/`betting`), advance rounds to trigger the strategy's `bet` directive, and confirm zero wagers are placed after reload and `strategy bet ignored` continues to be logged.

**Acceptance Scenarios**:

1. **Given** a running instance started with `"disable_betting": true` whose original session file has since been moved, edited, or deleted, **When** the operator runs `supervisor reload <instance-id>` (while `waiting`, or with `--force` while `careful`/`betting`) and live rounds later satisfy the strategy's trigger conditions, **Then** the reloaded instance preserves `"disable_betting": true` under the same instance ID, places zero wagers, and emits `strategy bet ignored`.
2. **Given** valid session files with `"disable_betting": true` targeting `onewin` `aviator`, `onewin` `luckyjet`, and `brazino` `aviator`, **When** each instance reaches ready and executes its strategy (in headed or headless mode), **Then** all three casino/game combinations enforce identical bet-ignoring behavior, activity-state transitions, and log notices.
3. **Given** a running instance with `"disable_betting": true` where the first bet panel drifts from configured `data.auto_cashout` or `data.bet_amount`, **When** a new round completes, **Then** Supervisor still detects the panel drift before evaluating strategy conditions and stops the instance immediately, preserving existing panel-verification safeguards.

---

### User Story 4 - Verify `disable_betting` offline without live casino requests (Priority: P2)

A validation engineer runs the default automated verification suite against local stand-in game servers to prove mandatory `"disable_betting"` parse validation, bet-directive ignoring across single-block, multi-block, and looping strategies, unchanged `"disable_betting": false` bet execution, activity-state and `reload`-guard parity, `reload` persistence, multi-casino/multi-game parity, and strict secret hygiene—with zero live casino requests.

**Why this priority**: Project governance mandates fast offline automated verification with zero live casino calls and zero regressions across existing workflows.

**Independent Test**: Run the default automated test suite covering parse validation (required field, `null`, non-booleans), strategy execution with `"disable_betting": true` and `"disable_betting": false`, full `waiting` → `careful` → `betting` transitions, `reload` guard and persistence, and multi-casino/multi-game coverage on local stand-ins (with existing test session fixtures updated to include mandatory `"disable_betting"`); confirm zero live casino requests, zero secret leakage, and zero regressions.

**Acceptance Scenarios**:

1. **Given** the default automated test suite executes `"disable_betting": true` and `"disable_betting": false` scenarios across `onewin` `aviator`, `onewin` `luckyjet`, and `brazino` `aviator`, **When** tests complete, **Then** 100% of `"disable_betting": true` runs execute zero wager clicks while preserving `waiting` → `careful` → `betting` state transitions and logging `strategy bet ignored`, and 100% of `"disable_betting": false` runs place wagers as before, with zero requests sent to live casino hosts.
2. **Given** a blank `supervisor start` with no session file, **When** automated verification runs, **Then** blank-start behavior remains completely unchanged without requiring `"disable_betting"`.

---

### Edge Cases

- **Legacy session files omitting `"disable_betting"`**: Any existing `onewin` or `brazino` session file that omits top-level `"disable_betting"` or sets it to `null` MUST fail parse clearly stating `"disable_betting"` is required rather than defaulting silently.
- **`"disable_betting": true` combined with `"demo": true` on `onewin`**: When a `onewin` session sets both `"demo": true` and `"disable_betting": true`, Supervisor still ignores strategy `bet` directives uniformly so `"disable_betting"` always has one predictable meaning regardless of play mode.
- **Per-round bet-panel setup and drift checks while `"disable_betting": true`**: Session `data` (`auto_cashout`, `bet_amount`, `strategy`), configured entry first-panel setup, and per-round drift re-verification remain active even when `"disable_betting": true`, because the feature only ignores strategy `bet` directives during execution (validating the full setup pipeline end-to-end).
- **Non-looping strategy completion when `"disable_betting": true`**: When a non-looping strategy's final `bet` directive is ignored, the instance transitions to `betting` for that round and, once the next completed round is observed with no remaining blocks, transitions to `waiting` cleanly (matching `"disable_betting": false` behavior).
- **Strategies containing `skip` directives**: Existing `skip` directives continue behaving identically whether `"disable_betting"` is `true` or `false`, do not transition to `betting`, and do not emit `strategy bet ignored`.
- **Single-round bet dedup guard when `"disable_betting": true`**: Just as enabled betting fires at most once per newly completed round transition, ignored `bet` directives advance at most once per newly completed round transition and wait for a subsequent completed round before any later block can fire.
- **Zero-balance real-money account with `"disable_betting": true`**: If an operator opens a real-money session with zero balance and `"disable_betting": true`, configured entry still verifies `auto_cashout` and `bet_amount` (provided the game UI accepts configuring them), and triggered `bet` directives are ignored without attempting to click the bet button.
- **Blank start unchanged**: Running `supervisor start` without a session file requires no `"disable_betting"` field and opens a blank page unchanged.
- **Unchanged CLI command surface and `session info` layout**: No new top-level CLI commands or flags are added, and `supervisor session info <id>` preserves its existing six plain-text lines (`casino`, `game`, `strategy`, `date`, `state`, `balance`).
- **Help text discoverability**: `supervisor start --help` documents mandatory top-level `"disable_betting"` clearly so operators know both valid values (`true` / `false`) and their effect on strategy `bet` directives.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Every casino session file passed to `supervisor start` across all registered casinos and strategy-backed crash games (`onewin` `aviator`, `onewin` `luckyjet`, and `brazino` `aviator`) MUST include a mandatory top-level JSON boolean property named **`disable_betting`**, where `true` ignores strategy `bet` directives and `false` executes strategy `bet` directives normally.
- **FR-002**: Omitting top-level `disable_betting`, setting `disable_betting` to `null`, or supplying any non-boolean value (such as a string, number, array, or object) MUST fail session parse with a clear operator error before any instance is created or browser is launched.
- **FR-003**: When `disable_betting` is `true` for an active instance, strategy execution MUST continue evaluating every newly completed post-load round and advancing through strategy blocks (`wait`, `when`, `skip`, sequential blocks, and `loop`) identically to a normal run, EXCEPT every triggered `bet` directive MUST be ignored so zero wager clicks are performed in the game interface.
- **FR-004**: When `disable_betting` is `true` and a strategy triggers a `bet` directive, Supervisor MUST NOT attempt bet placement, MUST NOT stop the instance for bet-placement failure, MUST transition activity `state` to `betting` (preserving full `waiting` → `careful` → `betting` state visibility and `strategy state <prev> -> <next>` transition logs), and MUST emit a non-secret `strategy bet ignored` instance log notice (distinct from `strategy bet placed`). `supervisor reload <instance-id>` MUST continue enforcing its existing `careful`/`betting` refusal guard (overridable with `--force`) identically regardless of `disable_betting`.
- **FR-005**: When `disable_betting` is `false` for an active instance, Supervisor MUST preserve all existing strategy bet placement, activity state transitions (`waiting`, `careful`, `betting`), `strategy bet placed` log entries, and bet-failure safety stops with zero regressions.
- **FR-006**: Setting `disable_betting` to `true` MUST NOT skip or alter mandatory session `data` validation (`auto_cashout`, `bet_amount`, `strategy`), game entry, first-panel setup (`auto_cashout` and `bet_amount`), per-round bet-panel drift verification and drift stops, cumulative post-load `game scores`, live `session info` `balance`, `screenshot`, `watch`, `logs`, or `stop`.
- **FR-007**: `disable_betting` MUST behave identically across all supported casinos and crash games (`onewin` `aviator`, `onewin` `luckyjet`, and `brazino` `aviator`), across real-money and demo play modes where supported, and across headed and headless display modes, without adding new top-level CLI commands or CLI flags.
- **FR-008**: `supervisor reload <instance-id>` MUST preserve the instance's active `disable_betting` setting alongside `casino`, `game`, cookies, play preferences, `data`, and startup options under the same `<instance-id>`, even if the original session file was moved, modified, or deleted after `start`.
- **FR-009**: Blank starts (`supervisor start` with no session file) MUST remain unchanged and require no session file or `disable_betting` property.
- **FR-010**: CLI help (`supervisor start --help`) MUST document mandatory top-level `disable_betting`, its required boolean values (`true` / `false`), and its effect on strategy `bet` directives.
- **FR-011**: Session cookies and secret values MUST exist only at runtime and MUST NEVER appear in parse errors, `strategy bet ignored` notices, activity state logs, CLI output, instance listings, or project files.
- **FR-012**: Default automated verification MUST prove mandatory `disable_betting` parse acceptance/rejection rules (missing, `null`, non-boolean, `true`, `false`), disabled-betting strategy execution across single-block, multi-block, and looping strategies (confirming zero wager clicks, full `waiting` → `careful` → `betting` transitions, `strategy bet ignored` notices, and absence of `strategy bet placed`), enabled-betting parity, `reload` guard and setting preservation, multi-casino/multi-game parity (`onewin` `aviator`, `onewin` `luckyjet`, `brazino` `aviator`), and secret hygiene against local stand-ins with zero live casino requests.

### Key Entities

- **Session File (amended)**: Runtime JSON file supplied to `supervisor start` now requiring top-level `casino`, `game`, `disable_betting` (mandatory boolean), non-empty `cookies`, optional casino preferences (`locale`, `currency`, `demo`), and mandatory `data` (`auto_cashout`, `bet_amount`, `strategy`) for all supported crash games.
- **Disable Betting Flag (`disable_betting`)**: Mandatory top-level boolean session setting persisted across the lifetime of the run (including `supervisor reload`) that determines whether triggered strategy `bet` directives are ignored (`true`) or executed as real wager clicks (`false`).
- **Ignored Bet Directive Event**: Strategy execution event occurring when a strategy block's `wait` and `when` conditions are satisfied and its action is `bet` while `disable_betting` is `true`; advances the strategy cursor once for that round, transitions activity `state` to `betting`, performs zero game-UI clicks, and emits a non-secret `strategy bet ignored` notice.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In 100% of default stand-in tests with `"disable_betting": true` (across `onewin` `aviator`, `onewin` `luckyjet`, and `brazino` `aviator`, covering single-block, multi-block, and looping strategies), zero wagers are placed in the game UI while 100% of triggered `bet` directives advance strategy execution cleanly, transition activity `state` to `betting`, and emit `strategy bet ignored` (never `strategy bet placed`).
- **SC-002**: In 100% of default stand-in tests with `"disable_betting": false`, strategy bet placement, `strategy bet placed` log notices, activity state transitions, and bet-failure safety stops remain 100% consistent with existing behavior.
- **SC-003**: In 100% of default parse-validation tests across `onewin` and `brazino` where `"disable_betting"` is omitted, `null`, or non-boolean (`"true"`, `"false"`, `0`, `1`, `[]`, `{}`), `supervisor start` fails clearly at parse time and creates zero instances.
- **SC-004**: In 100% of default `reload` tests on instances started with `"disable_betting": true` (even after removing the original session file), `reload` preserves the existing `careful`/`betting` guard without `--force`, and once reloaded the instance preserves `"disable_betting": true` and places zero wagers after reload.
- **SC-005**: 100% of default automated tests complete with zero requests to live casino hosts, zero session secrets in CLI output/logs/errors/project files, and zero regressions across existing `onewin`, `brazino`, and blank-start workflows (with existing test session fixtures updated to include mandatory `"disable_betting"`).

## Assumptions

- Because top-level `"disable_betting"` is mandatory on every casino session file, existing operator session files and automated test fixtures for `onewin` and `brazino` will be updated to include `"disable_betting"` (mirroring how features `024`, `027`, `031`, and `032` evolved the session file contract).
- Setting `"disable_betting": true` applies strictly to ignoring strategy `bet` directives during execution; all other session lifecycle steps (entry, `data` validation, first-panel `auto_cashout` and `bet_amount` configuration, per-round drift checks, score recording, live balance reporting, activity-state transitions, `reload` guards, and screenshots) continue operating normally so operators can validate the entire pipeline safely.
- When `"disable_betting": true` is paired with `"demo": true` on `onewin`, `bet` directives are still ignored uniformly rather than special-casing demo mode.
- `supervisor session info <instance-id>` keeps its existing six plain-text lines (`casino`, `game`, `strategy`, `date`, `state`, `balance`) to preserve compatibility with existing operator scripts.
- No new top-level CLI commands or CLI flags are added; betting execution is controlled exclusively via top-level `"disable_betting"` in the session file.
- Existing supported casinos (`onewin`, `brazino`) and crash games (`aviator`, `luckyjet`) are all in scope; future strategy-backed games will inherit `"disable_betting"` automatically.
- Linux and WSL2 remain the supported operator environments, and operators remain responsible for compliance with casino terms when automating sessions.
