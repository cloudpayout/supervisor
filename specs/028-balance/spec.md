# Feature Specification: Session Info Account Balance

**Feature Branch**: `028-balance`

**Feature Directory**: `specs/028-balance`

**Created**: 2026-12-12

**Status**: Draft

**Input**: User description: "`supervisor session info <instance-id>` should display the current balance of the account, to see if the strategy is working or not" slug=balance

This feature **amends** `supervisor session info <instance-id>` (originally defined in **019-session-data** and amended for `strategy` in **027-strategies-for-aviator`) to include a fifth plain-text line showing the account's current balance. It does not change `start`, `status`, `stop`, `game scores`, `screenshot`, `html`, `watch`, or `logs`, except that `session info` help text is updated to document the five-line output.

## Clarifications

### Session 2026-12-12

- Q: Which supervised instances should support live balance reading in v1? → A: `onewin` / `aviator` only, when the instance is `running` and Aviator is ready (matching **023** and **027**). Blank starts, `brazino`, and pre-ready runs fall under unavailable-balance behavior (`balance: null`).
- Q: What should `supervisor session info <instance-id>` output and return when a live balance cannot be read (blank start, out-of-scope casino/game, not yet ready, stopped/stopping, or live read failure)? → A: Always succeed (exit `0`) for tracked instances and print `balance: null` whenever a live balance cannot be read, keeping `session info` non-failing across all tracked lifecycle states (consistent with `casino: null`, `game: null`, and `strategy: null`).
- Q: How should the balance value be formatted on standard output? → A: A single `balance:` line (the fifth line, immediately after `date:`) showing the amount and currency as displayed by the game/account UI, whitespace-normalized onto one line (for example `balance: 150.25 USD`), or `balance: null` when unavailable.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - View current account balance in session info (Priority: P1)

An operator running a supervised `onewin` Aviator automation with an active strategy wants to check the account's current balance directly from `supervisor session info <instance-id>` so they can quickly see whether the strategy is gaining or losing funds—without opening the browser, taking screenshots, or interrupting the running session.

**Why this priority**: Showing the live account balance alongside casino, game, strategy, and start time is the core purpose of this feature and directly answers whether a running strategy is working.

**Independent Test**: Start a `onewin` Aviator instance against the local stand-in displaying a known account balance (amount and currency), run `supervisor session info <instance-id>`, verify the five labeled lines on standard output include `balance: <displayed balance>`, update the stand-in's balance to simulate completed bets, run `supervisor session info <instance-id>` again, and verify the updated balance is shown while the instance remains running.

**Acceptance Scenarios**:

1. **Given** a running `onewin` Aviator instance that has reached Aviator ready and whose account balance is visible in the active game UI, **When** the operator runs `supervisor session info <instance-id>`, **Then** the command exits successfully, writes exactly five plain-text lines to standard output in fixed order (`casino`, `game`, `strategy`, `date`, `balance`), each in `label: value` form with a single trailing newline, shows the current displayed amount and currency on the `balance:` line (for example `balance: 150.25 USD`), writes no JSON, and writes nothing to standard error.
2. **Given** a running `onewin` Aviator instance whose balance changes after one or more bets or game rounds, **When** the operator runs `supervisor session info <instance-id>` again on the same instance, **Then** the `balance:` line reflects the newly observed current balance rather than a stale initial value, without restarting or interrupting the instance.
3. **Given** two running `onewin` Aviator instances that reached Aviator ready, one started headed and one started headless, **When** the operator runs `supervisor session info <instance-id>` on each, **Then** both report the current balance under the same rules with no extra display-mode flag.
4. **Given** two running `onewin` Aviator instances that reached Aviator ready, one in demo play and one in real play, **When** the operator runs `supervisor session info <instance-id>` on each, **Then** both report the account's current displayed balance under the same rules.
5. **Given** a running `onewin` Aviator instance whose displayed account balance is zero (for example `0.00 USD`), **When** the operator runs `supervisor session info <instance-id>`, **Then** the `balance:` line displays that zero balance (for example `balance: 0.00 USD`) and MUST NOT print `balance: null`.

---

### User Story 2 - Fall back to `balance: null` when live balance is unavailable (Priority: P1)

An operator or script runs `supervisor session info <instance-id>` on a tracked instance that cannot provide a live `onewin` Aviator balance—such as a blank start with no casino session, a `brazino` instance, an instance still `starting` or `entering`, a `stopping` or `stopped` instance, or a running instance where live balance retrieval fails or times out. The command must still return the instance's metadata and print `balance: null` rather than failing or fabricating a balance.

**Why this priority**: `session info` is used across the full lifecycle of all tracked instances; non-failing fallback to `balance: null` preserves compatibility with existing metadata lookups and clearly distinguishes an unavailable reading from a zero balance.

**Independent Test**: Run `supervisor session info <instance-id>` against a blank-start instance, a `brazino` instance, a `onewin` instance not yet Aviator ready, a stopped instance, and a stand-in instance where the balance cannot be read; confirm every case exits `0`, prints five lines ending with `balance: null`, writes nothing to standard error, and never fabricates a balance value.

**Acceptance Scenarios**:

1. **Given** a tracked blank-start instance (no casino session), **When** the operator runs `supervisor session info <instance-id>`, **Then** the command exits `0` with empty standard error and writes five lines with `casino: null`, `game: null`, `strategy: null`, the UTC `date`, and `balance: null`.
2. **Given** a tracked instance for a supported casino outside v1 balance scope (such as `brazino`), **When** the operator runs `supervisor session info <instance-id>`, **Then** the command exits `0` with empty standard error and writes `balance: null` as the fifth line.
3. **Given** a tracked `onewin` instance that is `starting`, or `running` while still `entering` (not yet Aviator ready), **When** the operator runs `supervisor session info <instance-id>`, **Then** the command exits `0` promptly with empty standard error, writes `balance: null` as the fifth line, and does not disrupt entry.
4. **Given** a tracked instance whose state is `stopping` or `stopped`, **When** the operator runs `supervisor session info <instance-id>`, **Then** the command exits `0` with empty standard error and writes `balance: null` as the fifth line.
5. **Given** a running `onewin` Aviator instance where live balance retrieval fails, returns an empty/unreadable value, or times out (including if the instance stops mid-read), **When** the operator runs `supervisor session info <instance-id>`, **Then** the command exits `0` within its bounded timeout with empty standard error, writes `balance: null` as the fifth line, and never fabricates a balance value.

---

### User Story 3 - Preserve session info contract, non-interference, and CLI help (Priority: P2)

An operator relies on `supervisor session info` remaining safe to invoke repeatedly while strategies and other inspection commands run, continuing to reject invalid arguments cleanly, hiding all secrets, and documenting the new fifth `balance` line in CLI help.

**Why this priority**: Maintains compatibility with existing operator scripts, constitution safety constraints, and CLI discoverability.

**Independent Test**: Run `supervisor session info --help`, invoke `session info` with missing/extra/unknown IDs, and invoke `session info` concurrently with an active strategy and other inspection commands on the stand-in; verify updated five-line help text, empty stdout on errors, absence of secrets, and uninterrupted strategy execution.

**Acceptance Scenarios**:

1. **Given** `supervisor session info` is invoked with no instance ID, more than one ID, a blank ID, or an unknown ID not present after registry reconciliation, **When** the command runs, **Then** it exits non-zero, writes a clear error to standard error only, leaves standard output completely empty, and does not read from standard input.
2. **Given** a running `onewin` Aviator instance actively executing a wait-and-bet strategy, **When** the operator runs `supervisor session info <instance-id>`, **Then** reading the balance does not place bets, cancel bets, change auto-cashout settings, navigate away from the game, or stop the instance.
3. **Given** a running `onewin` Aviator instance where another operator inspection command (such as `game scores`, `screenshot`, or `watch`) is also used, **When** the operator runs `supervisor session info <instance-id>`, **Then** both commands succeed without interfering with each other or stopping the instance.
4. **Given** Supervisor is installed, **When** the operator runs `supervisor session info --help`, **Then** the help output documents all five output lines (`casino`, `game`, `strategy`, `date`, `balance`), explains that `balance` shows the current account balance for a running ready `onewin` Aviator instance or `null` when unavailable, and shows an updated five-line plain-text example.

---

### Edge Cases

- **Zero balance vs unavailable balance**: A live balance of zero (for example `0.00 USD` or `0 MXN`) MUST be displayed as the actual zero balance and MUST NOT be coerced to `null`.
- **Balances with thousands separators, decimals, or varied currency placements**: Displayed faithfully as shown by the game UI (whether currency appears before or after the amount, or with spaces/commas as grouping separators) without truncating digits or altering decimal precision.
- **Repeated checks during a strategy run**: Consecutive invocations reflect real-time balance changes (after wins, losses, or stakes deducted) without serving a stale initial snapshot.
- **Concurrent stop mid-query**: If the instance stops while `session info` is reading the live balance, the command completes promptly within its bounded timeout and outputs `balance: null` without hanging or emitting partial/corrupted lines.
- **Slow or unresponsive page**: Live balance retrieval has a bounded operator-facing timeout so `session info` falls back cleanly to `balance: null` instead of hanging indefinitely.
- **No secret leakage**: Session cookies, credentials, session file paths, account login identifiers, and profile directories MUST NEVER appear in standard output or standard error.
- **Embedded newlines or excess whitespace**: Any extra leading/trailing whitespace, tabs, or line breaks present around the displayed balance in the game UI MUST be collapsed/trimmed to single spaces so `balance: <value>` is always strictly one line.
- **Empty or whitespace-only balance reading**: If the UI balance text is blank or whitespace-only, treat it as unavailable and output `balance: null` rather than printing `balance: ` with an empty value.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: `supervisor session info <instance-id>` MUST output exactly five plain-text `label: value` lines on standard output in fixed order: `casino`, `game`, `strategy`, `date`, and `balance`, ending with a single trailing newline (amending **019-session-data** FR-005). Output MUST NOT be JSON, and standard error MUST be empty on success.
- **FR-002**: The first four lines (`casino`, `game`, `strategy`, `date`) MUST preserve all existing labels, ordering, values, and UTC date formatting rules from **019-session-data** and **027-strategies-for-aviator**.
- **FR-003**: Live balance reading in v1 MUST apply exclusively to `onewin` / `aviator` instances whose state is `running` and whose Aviator entry is `ready` (matching the Aviator-ready eligibility rule in **023** and **027**).
- **FR-004**: For an eligible running `onewin` Aviator instance, `supervisor session info <instance-id>` MUST retrieve the current account balance displayed in the active game session at invocation time so consecutive invocations reflect balance changes after bets and round outcomes.
- **FR-005**: When a live balance is retrieved, the fifth line MUST be formatted as `balance: <value>` where `<value>` is the amount and currency as displayed by the game/account UI, trimmed and normalized to a single line with collapsed internal whitespace (for example `balance: 150.25 USD`).
- **FR-006**: When a live balance is not applicable or cannot be retrieved—including blank starts, casinos or games outside `onewin` / `aviator` (such as `brazino`), instances in `starting`, `stopping`, or `stopped` state, `running` instances whose Aviator entry is not `ready` (such as `entering`), or live balance read errors, empty readings, or timeouts—`supervisor session info <instance-id>` MUST still succeed (exit `0` with empty standard error) and MUST print `balance: null` as the fifth line.
- **FR-007**: A live zero balance (such as `0.00 USD`) MUST be printed as its displayed zero value and MUST NOT be converted to `balance: null`.
- **FR-008**: Live balance reading MUST apply identical rules regardless of whether the instance runs headed or headless, and regardless of whether the session uses demo play or real play.
- **FR-009**: Balance reading MUST be strictly read-only: invoking `supervisor session info <instance-id>` MUST NOT place or cancel bets, alter auto-cashout or stake controls, navigate away from the active page, or stop the instance.
- **FR-010**: Live balance retrieval MUST complete within a bounded timeout (at most 15 seconds) and MUST NOT prompt or read from standard input.
- **FR-011**: Invalid invocations (missing ID, extra positional arguments, blank ID, unknown ID after registry reconciliation, or registry read errors) MUST continue to exit non-zero with operator-readable errors on standard error only and completely empty standard output (preserving **019-session-data** FR-002, FR-004, FR-005b).
- **FR-012**: `supervisor session info` MUST NOT print or log session cookies, credentials, session file paths, or profile directories in standard output or standard error.
- **FR-013**: `supervisor session info --help` MUST be updated to document the five-line output format including `balance`, note its `onewin` / `aviator` running-ready scope and `null` fallback, and show a five-line plain-text example.
- **FR-014**: Default automated tests MUST verify current balance retrieval (amount and currency), updated balance across consecutive invocations, zero balance, `balance: null` fallback across unavailable cases (blank start, non-aviator/out-of-scope casino, not-ready, stopped, and read failure), and existing `session info` error cases using a local stand-in without contacting live casino hosts.

### Key Entities

- **Session info record (amended)**: Ephemeral five-line plain-text view returned by `supervisor session info <instance-id>` — `casino`, `game`, `strategy`, `date`, and `balance`.
- **Account balance**: The monetary or demo-credit amount and currency currently displayed in the active `onewin` Aviator game surface, whitespace-normalized onto a single line, or `null` when unavailable.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In 100% of default stand-in test runs on a running, Aviator-ready `onewin` instance, `supervisor session info <instance-id>` completes within 15 seconds, exits `0`, and prints exactly five `label: value` lines whose `balance:` line matches the stand-in's displayed amount and currency.
- **SC-002**: When the account balance changes on the stand-in between two consecutive invocations on the same running instance, 100% of follow-up invocations reflect the updated balance without restarting the instance or interrupting active automation.
- **SC-003**: In 100% of default test runs covering zero balance, `balance:` displays the zero amount and currency (never `null`); in 100% of unavailable-balance test cases (blank start, `brazino`, not-ready, stopped, or failed read), the command exits `0` with `balance: null` and empty standard error.
- **SC-004**: In 100% of default test runs for invalid invocations (missing ID, extra args, unknown ID), the command exits non-zero with completely empty standard output and zero secret leakage.
- **SC-005**: Operators can check a running strategy's current account balance in a single CLI command invocation without opening a browser window or taking screenshots.
- **SC-006**: The default automated test suite passes without live casino network calls and with zero regressions in existing `start`, `status`, `stop`, `game scores`, `screenshot`, and `session info` tests.

## Assumptions

- `supervisor session info <instance-id>` remains a one-shot, plain-text `label: value` command (no JSON output, no watch/streaming mode).
- Appending `balance:` as the fifth line after `date:` preserves the established relative ordering of `casino`, `game`, `strategy`, and `date`.
- Demo play and real play expose the balance in the same `onewin` Aviator game UI and follow identical eligibility rules (consistent with **023** and **027**).
- Headed and headless instances follow identical eligibility rules with no extra display-mode flag (consistent with **003**, **023**, and **027**).
- Loopback stand-in and live `onewin` Aviator origins follow identical operator rules; default automated tests run exclusively against the local loopback stand-in and never contact live casino hosts.
- Comparing the current balance against a starting balance or computing profit/loss delta (`+/-`) is out of scope for v1; operators inspect the current balance directly.
- Non-`onewin` casinos (such as `brazino`) and future games remain out of scope for live balance reading in v1 and display `balance: null` until explicitly specified.
- Linux and WSL2 remain the supported operator environments.
