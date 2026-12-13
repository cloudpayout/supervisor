# Feature Specification: Aviator Bet Amount (session data)

**Feature Branch**: `031-bet-amount-for-aviator`

**Feature Directory**: `specs/031-bet-amount-for-aviator`

**Created**: 2026-12-13

**Status**: Draft

**Input**: User description: "a new attribute in `data` to set the bet to amount in Aviator. User wants to modify the bet to automatically amount besides than the default one" (slug: `bet-amount-for-aviator`)

This feature **amends** Aviator session configuration across all Aviator-enabled casinos (`onewin` and `brazino`; extending features **024**, **027**, and **030**): it adds a mandatory **`data.bet_amount`** attribute to Aviator session files so Supervisor automatically configures the stake on the **first** bet control pane during post-ready entry and re-verifies it alongside `data.auto_cashout` during active strategy runs. It supersedes the stake-modification prohibition in **024**, **027**, and **030** **only** for applying the session-configured `data.bet_amount` on the first bet control pane. It does **not** add new operator CLI commands, modify the second bet control pane, dynamically vary stake amounts between rounds, or change blank-start behavior.

## Clarifications

### Session 2026-12-13

- Q: What exact JSON attribute name under `data` should carry the bet amount? → A: **`bet_amount`** (`data.bet_amount`), matching the snake_case naming convention of `data.auto_cashout`.
- Q: Should `data.bet_amount` be optional or mandatory on Aviator session files? → A: **Mandatory** on every Aviator session file (`onewin` and `brazino`), matching `data.auto_cashout` and `data.strategy`. Omitting `data.bet_amount` or supplying `null` MUST fail session parse before any instance is created.
- Q: Should Supervisor re-verify `data.bet_amount` on each completed round during strategy execution, or only set it once during post-ready entry? → A: **Re-verify every round and stop on drift**. On each newly completed round before evaluating strategy conditions, Supervisor MUST re-verify that the first bet control pane's stake still matches `data.bet_amount` (alongside existing `data.auto_cashout` re-verification); any mismatch stops the instance immediately and cleans up browser data.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Set a custom Aviator bet amount from session data (Priority: P1)

An operator wants an automated Aviator run to wager an explicit stake rather than relying on the game's default bet amount. They specify the desired positive numeric stake in `data.bet_amount` alongside `data.auto_cashout` and `data.strategy`, then run `supervisor start` with that session file. After **Aviator ready**, Supervisor configures the first bet control pane—automatic bet mode enabled, automatic cashout enabled at `data.auto_cashout`, and the bet amount set to `data.bet_amount`—and verifies the pane before marking the instance `ready` for strategy execution.

**Why this priority**: Automatically applying and verifying an explicit stake from the session file is the core operator value of this feature; without it, operators cannot control wager size beyond the game's built-in default.

**Independent Test**: Against the local loopback Aviator stand-in, start an Aviator instance (for `onewin` and for `brazino`) with a session file specifying `data.bet_amount` distinct from the stand-in's default (for example `5` or `12.50`). Confirm the instance reaches configured **Aviator ready**, the first bet control pane displays a stake numerically equivalent to `data.bet_amount` alongside automatic mode and `data.auto_cashout`, and subsequent strategy bet placements execute with that configured stake without manual clicks.

**Acceptance Scenarios**:

1. **Given** a valid Aviator session file (for `onewin` or `brazino`) with `data.auto_cashout`, `data.strategy`, and `data.bet_amount` set to a positive number accepted by the game UI (for example `5` or `12.50`) that differs from the game's default stake, **When** `supervisor start` completes background entry and configuration, **Then** the first bet control pane is in automatic mode, automatic cashout is enabled at `data.auto_cashout`, the bet amount input is numerically equivalent to `data.bet_amount`, and the instance transitions to `ready` within the two-minute configured-entry budget.
2. **Given** an Aviator session specifying an integer or decimal `data.bet_amount` (such as `2`, `10.5`, or `25.75`), **When** configuration completes, **Then** the first bet control pane displays a value numerically equivalent to `data.bet_amount` regardless of trailing decimal formatting or locale formatting used by the game UI.
3. **Given** an `onewin` Aviator session with a valid `data.bet_amount` in either demo or real play mode per the existing `demo` flag, **When** entry and configuration run, **Then** bet amount configuration behaves identically in both modes.
4. **Given** a `brazino` Aviator session with a valid `data.bet_amount` on the Spanish-language interface, **When** entry and configuration run, **Then** bet amount configuration succeeds with the same reliability and numeric equivalence as `onewin`.
5. **Given** configuration succeeds with `data.bet_amount`, **When** the operator runs `supervisor screenshot <instance-id>`, **Then** the instance remains running, the screenshot reflects the configured stake on the first bet control pane, and no session secrets appear in CLI output.

---

### User Story 2 - Refuse missing or invalid bet amounts and tear down if UI rejects the stake (Priority: P1)

An operator or automated caller may omit `data.bet_amount`, pass `null`, supply a zero, negative, non-numeric, or non-finite value, include unknown keys under `data`, or supply a stake outside the game UI's accepted limits (for example below the minimum bet or above the maximum bet). Supervisor must never start betting with an unconfigured default or clamped stake.

**Why this priority**: Wagering an unintended stake on a real-money account is financially critical; enforcing strict mandatory parsing and tearing down failed configurations prevents silent misconfiguration.

**Independent Test**: Attempt `supervisor start` with invalid Aviator session `data` payloads (omitted `bet_amount`, `null`, zero, negative, string/boolean/object, non-finite, or unknown keys) and confirm parse-time refusal with zero instances created. On the local stand-in, supply a positive `data.bet_amount` that the stand-in rejects or clamps (below minimum or above maximum) or simulate a missing/unresponsive stake control, and confirm configuration fails, removes the instance from `status`, and deletes all browser data.

**Acceptance Scenarios**:

1. **Given** an Aviator session file (for `onewin` or `brazino`) that omits `data.bet_amount` or sets `data.bet_amount` to `null`, **When** `supervisor start` parses the session file, **Then** parse fails with a clear operator error stating `bet_amount` is required and no instance is created.
2. **Given** an Aviator session file where `data.bet_amount` is not a JSON number (for example a string, boolean, or object), is zero, is negative, or is not finite, **When** `supervisor start` parses the session file, **Then** parse fails with a clear operator error and no instance is created.
3. **Given** an Aviator session file containing any key under `data` other than `auto_cashout`, `strategy`, and `bet_amount`, **When** `supervisor start` parses the session file, **Then** parse fails with a clear unknown-field error and no instance is created.
4. **Given** a valid positive `data.bet_amount` that the Aviator bet UI rejects, clamps to a different value (for example minimum or maximum bet), or fails to apply, **When** background configuration verifies the applied stake, **Then** configuration fails with a clear error, Supervisor ends the browser, removes the instance from `status`, and deletes all browser data for that attempt, even if `supervisor start` already exited successfully.
5. **Given** **Aviator ready** is reached but the first pane's bet amount control cannot be located or updated within the two-minute total configured-entry budget, **When** the timeout elapses, **Then** Supervisor ends the browser, removes the instance from `status`, and deletes all browser data for that attempt.

---

### User Story 3 - Stop safely if the bet amount drifts during strategy execution (Priority: P2)

While a strategy-backed Aviator instance is running, the game UI may reset the stake or an external interaction may alter the bet amount on the first bet control pane. Before evaluating strategy conditions on each newly completed round, Supervisor must verify that the first bet control pane's stake still matches `data.bet_amount` (alongside existing `data.auto_cashout` verification) and stop the instance immediately on mismatch.

**Why this priority**: Matches the safety posture established for `data.auto_cashout` in features **027** and **030**; prevents a strategy from placing a real-money bet with an unintended stake after mid-run drift.

**Independent Test**: On the local loopback Aviator stand-in with an active strategy run configured with `data.bet_amount`, alter the first pane's displayed bet amount after `ready` and advance a new completed round; confirm Supervisor detects the drift before placing any bet, stops the instance immediately, removes it from `status`, and deletes all browser data.

**Acceptance Scenarios**:

1. **Given** a running, `ready` Aviator instance executing a strategy with configured `data.bet_amount`, **When** a new round completes and the first bet control pane's stake still matches `data.bet_amount` (and auto-cashout still matches `data.auto_cashout`), **Then** strategy evaluation proceeds normally.
2. **Given** a running, `ready` Aviator instance executing a strategy with configured `data.bet_amount`, **When** the first bet control pane's stake is changed or reset to any value not numerically equivalent to `data.bet_amount` and a new round completes, **Then** Supervisor detects the bet amount drift before evaluating strategy conditions, does not place any further bets, stops the instance immediately, removes it from `status`, and cleans up all browser data.

---

### User Story 4 - Verify bet amount behavior on the local stand-in without live casino calls (Priority: P2)

A validation engineer runs the default automated test suite against the shared local loopback Aviator stand-in to prove `data.bet_amount` parsing, first-pane stake configuration, numeric verification, UI-rejection teardown, per-round drift stops, and secret hygiene across both `onewin` and `brazino` without contacting live casino hosts.

**Why this priority**: Product governance requires fast default verification off live casinos with zero secret leakage and no regressions across existing Aviator workflows.

**Independent Test**: Run the default automated test suite with the shared local stand-in extended to expose an editable first-pane bet amount control with a default stake and testable min/max clamping/rejection plus drift simulation; verify valid stakes apply cleanly, invalid or UI-rejected stakes fail and clean up, drift triggers an immediate stop, zero live casino requests occur, and existing `onewin`, `brazino`, and blank-start tests continue to pass (with test session fixtures updated to include mandatory `data.bet_amount`).

**Acceptance Scenarios**:

1. **Given** the default automated confirmation runs against the local loopback stand-in for both `onewin` and `brazino`, **When** valid `data.bet_amount` values are supplied, **Then** automated checks observe automatic mode, enabled auto-cashout at `data.auto_cashout`, and a stake numerically equivalent to `data.bet_amount` on the first bet control pane with zero live casino requests.
2. **Given** the stand-in enforces minimum and maximum bet limits and supports post-ready stake drift simulation, **When** confirmation tests supply out-of-range stakes or simulate post-ready stake drift, **Then** Supervisor refuses or stops the instance cleanly and deletes all browser data.
3. **Given** a session file with known test cookie secrets, **When** bet amount configuration or drift verification succeeds or fails, **Then** no cookie values appear in CLI output, error messages, instance logs, instance listings, or project files.

---

### Edge Cases

- **Missing or `null` `data.bet_amount`**: Omitting `data.bet_amount` or passing `"bet_amount": null` on any `onewin` or `brazino` Aviator session file fails parse before any instance is created (same rule as `data.auto_cashout` and `data.strategy`).
- **Formatting differences in the game UI**: The game UI may format an input such as `5` as `5.00`, `10.5` as `10.50`, or use locale-specific decimal or thousand separators (for example Spanish formatting on `brazino`); both initial configuration verification and per-round drift verification MUST compare numeric equivalence rather than raw string equality.
- **UI clamping on out-of-range stakes**: Some Aviator UIs automatically clamp a stake below the minimum or above the maximum to the nearest allowed boundary instead of displaying an error dialog; Supervisor MUST detect that the resulting displayed stake is not numerically equivalent to `data.bet_amount` and treat it as a configuration failure rather than betting the clamped amount.
- **Stake equal to the game's built-in default**: If `data.bet_amount` equals the game's built-in default stake, configuration MUST still verify the control reflects that amount and proceed normally, and per-round drift checks still enforce it.
- **Manual mid-run edit in headed mode**: If an operator manually alters the first pane's bet amount while a strategy run is active, Supervisor detects the mismatch on the next newly completed round and stops the instance immediately without placing further bets.
- **Second bet control pane untouched**: Only the **first** bet control pane is configured and re-verified; the second bet control pane MUST NOT be modified.
- **Blank start unchanged**: Running `supervisor start` without a session file opens a blank page and has no `data` or `bet_amount` requirement.
- **Non-Aviator casinos**: Casinos without `aviator` registered remain unaffected and do not accept Aviator `data` fields.
- **Existing CLI outputs unchanged**: `supervisor session info <instance-id>` continues to print the existing six plain-text lines (`casino`, `game`, `strategy`, `date`, `state`, `balance`), and `data` values are not printed on the `start` success path.
- **Headed and headless parity**: Bet amount configuration and drift re-verification behave identically in headed and `--headless` runs with no new CLI flags.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: For all Aviator-enabled casinos (`onewin` and `brazino`), top-level `data` in the session file MUST include a mandatory **`bet_amount`** attribute alongside existing mandatory `auto_cashout` and `strategy` (amending **024** FR-001/FR-003, **027** FR-002/FR-003, and **030** FR-003).
- **FR-002**: Omitting `data.bet_amount`, setting it to `null`, or supplying any unrecognized key under `data` beyond `auto_cashout`, `strategy`, and `bet_amount` MUST fail session parse with a clear operator error before any instance is created.
- **FR-003**: `data.bet_amount` MUST be a finite, strictly positive JSON number (`> 0`, integer or floating-point, for example `5`, `10.5`, or `25.75`). Non-numeric values, zero, negative numbers, or non-finite values MUST fail session parse before any instance is created.
- **FR-004**: Immediately after **Aviator ready** and before transitioning the instance to `ready`, background entry MUST configure the **first** bet control pane with automatic bet mode enabled, automatic cashout enabled at `data.auto_cashout`, and the bet amount set to `data.bet_amount`, and MUST verify that the applied stake is numerically equivalent to `data.bet_amount`.
- **FR-005**: When the game UI rejects a parsed positive `data.bet_amount`, clamps it to a different value (such as the game's minimum or maximum bet), or fails to reflect a numerically equivalent amount, configuration MUST fail with a clear error and MUST NOT transition the instance to `ready` or allow strategy betting to begin.
- **FR-006**: When bet amount configuration fails or exceeds the existing two-minute total configured-entry budget, Supervisor MUST terminate the browser, remove the instance from `status`, and delete all browser data for that attempt, even if `supervisor start` already exited successfully.
- **FR-007**: On each newly completed round during active strategy execution—before evaluating strategy conditions—Supervisor MUST re-verify that the first bet control pane's stake still matches `data.bet_amount` (numeric equivalence) alongside existing `data.auto_cashout` re-verification; on any mismatch, Supervisor MUST NOT place further bets, MUST stop the instance immediately, and MUST delete all browser data for that run (extending **027** FR-011 and **030** FR-010).
- **FR-008**: Bet amount configuration and per-round drift re-verification MUST apply identically across all Aviator-enabled casinos (`onewin` and `brazino`), across demo and real play where supported (`onewin`), across English and Spanish game interfaces, and across headed and `--headless` display modes.
- **FR-009**: This feature supersedes the stake-modification prohibitions in **024** FR-012, **027** FR-010, and **030** FR-010 **only** to set `data.bet_amount` on the first bet control pane; Supervisor MUST NOT modify the second bet control pane, vary stakes dynamically across rounds, or perform manual in-round cash-out.
- **FR-010**: This feature MUST NOT add new top-level CLI commands or CLI flags; operators configure the bet amount exclusively through `data.bet_amount` in the session file supplied to `supervisor start`.
- **FR-011**: Session cookies and secret values MUST NOT appear in parse errors, configuration errors, drift-stop logs, instance listings, or operator success output.
- **FR-012**: The shared local loopback Aviator stand-in used in default automated tests MUST support an editable first-pane bet amount control (with a default stake, testable min/max rejection or clamping, and post-ready drift simulation) so default verification confirms valid configuration, numeric equivalence, parse refusals, UI-rejection teardown, per-round drift stops, and secret hygiene without live casino hosts.

### Key Entities

- **Session `data` block (amended)**: Required top-level JSON object on Aviator session files (`onewin` and `brazino`) containing exactly three mandatory keys: `auto_cashout` (non-negative finite JSON number), `strategy` (valid lowercase bundled strategy name), and `bet_amount` (strictly positive finite JSON number). Unknown keys fail parse.
- **Bet Amount (`data.bet_amount`)**: Mandatory strictly positive numeric stake configured on the first Aviator bet control pane during entry and re-verified on every completed round during strategy execution.
- **First Bet Control Pane**: Primary Aviator betting panel on which Supervisor configures and re-verifies automatic mode, automatic cashout toggle, cashout multiplier (`data.auto_cashout`), and bet amount (`data.bet_amount`).
- **Configured Entry Success**: **Aviator ready** plus verified first-pane setup (automatic mode, auto-cashout enabled and matching `data.auto_cashout`, and bet amount matching `data.bet_amount`), after which the instance becomes `ready` and starts live score recording and strategy evaluation.
- **Shared Local Aviator Stand-In**: Local loopback test page simulating Aviator entry, bet-pane controls (including default and editable stake with min/max bounds and drift simulation), scores, and balance for default automated tests without live casino traffic.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In 100% of default stand-in confirmation runs with valid `data.bet_amount` (across both `onewin` and `brazino`), the first bet control pane displays a stake numerically equivalent to `data.bet_amount` alongside automatic mode and `data.auto_cashout`, with zero manual browser interaction.
- **SC-002**: In 100% of default parse-validation tests where `data.bet_amount` is omitted, `null`, zero, negative, non-numeric, or non-finite, or where `data` includes unrecognized keys, `supervisor start` fails clearly at parse time and creates zero instances.
- **SC-003**: In 100% of default stand-in tests where the game UI rejects or clamps `data.bet_amount` to a different value during entry, configuration fails before strategy betting begins, removes the instance from `status`, and deletes all browser data for that attempt.
- **SC-004**: In 100% of default stand-in tests that simulate post-ready bet amount drift on a running strategy-backed instance, Supervisor stops the instance on the next newly completed round without placing further bets and cleans up all browser data.
- **SC-005**: At least 90% of successful live Aviator entries with valid `data.bet_amount` complete entry and full first-pane configuration within two minutes of instance registration under typical connectivity (operator-verified; not a default CI gate).
- **SC-006**: 100% of default automated tests complete with zero requests to live casino hosts, zero session secrets in CLI output/logs/errors/project files, and zero regressions across existing `onewin`, `brazino`, and blank-start workflows (with Aviator session fixtures updated for mandatory `data.bet_amount`).

## Assumptions

- This feature applies to all casinos with registered game `aviator` (`onewin` and `brazino`), maintaining full multi-casino parity established in `specs/030-enter-aviator-brazino`.
- Because `data.bet_amount` is mandatory for all Aviator session files, existing operator session files and automated test fixtures for `onewin` and `brazino` Aviator will be updated to include `data.bet_amount` (mirroring the contract evolution in `024` and `027`).
- Only the **first** bet control pane is configured and re-verified; multi-pane staking remains out of scope.
- Stakes are static per session run (no progressive or dynamic stake changes between rounds); dynamic stake strategies remain future work.
- `supervisor session info <instance-id>` output remains unchanged (six lines: `casino`, `game`, `strategy`, `date`, `state`, `balance`), matching how `data.auto_cashout` is not printed in `session info`.
- Account balance sufficiency and game min/max stake bounds are enforced by the game UI; if the requested `data.bet_amount` cannot be applied verbatim (numerically equivalent) by the UI, Supervisor treats it as a configuration failure.
- Numeric equivalence uses a small floating-point comparison tolerance suitable for currency amounts (for example matching cents-level formatting differences) to be finalized during planning.
- Linux and WSL2 remain the supported operator environments, and the CLI remains the sole operator interface.
- Operators remain responsible for compliance with casino terms when automating sessions and wagers on their accounts.
