# Feature Specification: Enter and Configure Aviator on Brazino

**Feature Branch**: `030-enter-aviator-brazino`

**Feature Directory**: `specs/030-enter-aviator-brazino`

**Created**: 2026-12-12

**Status**: Draft

**Input**: User description: "take as reference the previous specs configuring Aviator for Onewin casino , we have to configure the same game for Brazino casino " (slug=`enter-aviator-brazino`)

This feature **amends** feature **020** (`specs/020-open-brazino-page`) and extends full `onewin` Aviator parity to `brazino` across features **007** (Aviator entry), **023** / **025** / **028-timing-in-scores** (cumulative post-load `game scores`), **024** (mandatory `data.auto_cashout` setup), **027** (mandatory `data.strategy` wait-and-bet execution), **028-balance** (live `session info` `balance`), **029-list-casinos-command** (`casinos` tree), and **029-states** (`session info` `state` and transition logs). Starting a supervised `brazino` instance with a session file no longer stops at the casino home page; instead, `brazino` registers `aviator` and runs the complete Aviator entry, configuration, score-recording, strategy, and inspection lifecycle. Existing `onewin` Aviator behavior and blank-start behavior remain unchanged.

## Clarifications

### Session 2026-12-12

- Q: Which Aviator capabilities should this Brazino spec include? → A: Full Aviator parity with `onewin` — automated entry to **Aviator ready**, mandatory `data.auto_cashout` first-pane setup, cumulative post-load `game scores` (excluding initial pre-load history), mandatory `data.strategy` wait-and-bet execution with activity `state` (`waiting`, `careful`, `betting`) and safety stops, live `session info` `balance`, and `supervisor casinos` listing `brazino` → ` - aviator`.
- Q: What is the exact Brazino Aviator play URL on `www.brazino777.mx` and how should `locale` and `demo` work? → A: The registered play URL is `https://www.brazino777.mx/game/aviator`. Brazino has no `locale` switching (the site is always Spanish) and no `demo` mode (real-money play only).
- Q: After opening the Brazino Aviator play URL with cookies, what outer-page controls appear before the Spribe iframe loads? → A: Direct launch into the Spribe Aviator game iframe using the account's active currency, with no outer-page currency modal and no outer-page Play/Demo trigger button.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Start a Brazino session and complete Aviator entry and auto-cashout setup (Priority: P1)

An operator who already holds an authenticated `brazino` session prepares a session file with their cookies plus mandatory `data.auto_cashout` and `data.strategy`, and runs `supervisor start` with that file path. Supervisor applies all session cookies, opens `https://www.brazino777.mx/game/aviator`, waits for the Spribe Aviator game surface to load directly without manual clicks, configures the first bet control pane (automatic mode on, automatic cashout enabled, and the requested multiplier), and transitions the instance to **Aviator ready** in the background while keeping it running.

**Why this priority**: Reaching configured **Aviator ready** on `brazino` without manual browser steps is the core capability that brings `brazino` from a home-page-only casino to a runnable Aviator casino.

**Independent Test**: Against the shared local Aviator stand-in simulating direct Spribe game launch (without a currency modal), run `supervisor start` with a valid `brazino` session file containing `data.auto_cashout` and `data.strategy`; confirm the stand-in reaches **Aviator ready**, the first bet pane is configured to automatic mode with auto-cashout enabled and matching multiplier, `supervisor status` lists the instance, `supervisor casinos` lists `brazino` with ` - aviator`, and no requests contact live casino hosts.

**Acceptance Scenarios**:

1. **Given** a valid `brazino` session file with cookies, `data.auto_cashout`, and `data.strategy`, **When** the operator runs `supervisor start` with that file path, **Then** `start` exits after registering the instance while entry continues in the background; all cookies are applied, `https://www.brazino777.mx/game/aviator` opens (not only `https://www.brazino777.mx/`), the Spribe Aviator game launches directly in the account's currency without any outer-page currency or demo modal, the first bet pane is configured for automatic mode with auto-cashout enabled at the requested multiplier, and the instance reaches configured **Aviator ready** within two minutes without manual interaction.
2. **Given** a `brazino` instance is entering Aviator in the background, **When** the operator runs `supervisor status`, **Then** the instance is listed as running while entering and remains listed once entry becomes ready.
3. **Given** `aviator` is registered for `brazino`, **When** the operator runs `supervisor casinos`, **Then** standard output lists `brazino` with child line ` - aviator` followed by `onewin` with child line ` - aviator`, with empty standard error.
4. **Given** two valid `brazino` runs, one started headed and one started with `--headless`, **When** entry and configuration run, **Then** both follow identical readiness and configuration rules without extra display-mode options.
5. **Given** `brazino` serves its interface in Spanish, **When** entry and first-pane auto-cashout configuration run on the Spanish Aviator UI, **Then** readiness detection and bet-pane configuration succeed with the same reliability as `onewin`.

---

### User Story 2 - Run bundled wait-and-bet strategies and inspect live Brazino state, balance, scores, and screenshots (Priority: P1)

Once a `brazino` Aviator instance reaches configured **Aviator ready**, the worker records newly completed live rounds (excluding pre-existing history shown on initial game load), evaluates the active bundled strategy from `data.strategy`, places bets on the first bet pane when conditions hold, re-verifies auto-cashout settings before each evaluation, and serves all existing operator inspection commands (`game scores`, `session info`, and `screenshot`) with identical semantics to `onewin`.

**Why this priority**: Full parity with `onewin` requires that operators can run strategies, track live activity states (`waiting`, `careful`, `betting`), monitor account balance, read cumulative post-load scores, and capture screenshots on `brazino` using the exact same CLI commands.

**Independent Test**: On the shared local Aviator stand-in with pre-existing initial history, advancing synthetic rounds, and an updating displayed balance, run a `brazino` strategy-backed instance; confirm `game scores` starts empty until new live rounds finish and accumulates all post-load rounds even after they scroll off the visible strip, confirm the strategy waits and then places a bet only on live rounds, confirm `session info` prints all six lines (`casino: brazino`, `game: aviator`, `strategy: <name>`, UTC `date`, live `state`, and live `balance`), and confirm `screenshot` captures the play page within 15 seconds while leaving the instance running.

**Acceptance Scenarios**:

1. **Given** a running `brazino` Aviator instance that reached **Aviator ready** with pre-existing historical multipliers already displayed on initial load, **When** no new live round has completed and the operator runs `supervisor game scores <instance-id>`, **Then** the command exits successfully with empty standard output, and the active strategy neither advances wait counters nor places bets based on pre-load history.
2. **Given** the same running `brazino` Aviator instance after live rounds complete (including after earlier live rounds scroll off the visible history strip), **When** the operator runs `supervisor game scores <instance-id>`, **Then** standard output lists every live round completed since initial load in oldest-to-newest order, one multiplier per line, within 15 seconds, while leaving the instance running.
3. **Given** a running `brazino` Aviator instance with a bundled wait-and-bet strategy, **When** live rounds advance through no progress, partial progress, and trigger conditions, **Then** the worker transitions activity state across `waiting`, `careful`, and `betting`, emits `strategy state <prev> -> <next>` log entries without secrets, and places a bet on the first bet pane when conditions hold.
4. **Given** a running, Aviator-ready `brazino` instance displaying an account balance (including a zero balance such as `0.00 MXN`), **When** the operator runs `supervisor session info <instance-id>`, **Then** the command exits `0` with empty standard error and prints six plain-text `label: value` lines in fixed order (`casino: brazino`, `game: aviator`, `strategy: <name>`, UTC `date`, current `state`, and live `balance`), reflecting real-time balance changes on subsequent invocations.
5. **Given** a running `brazino` Aviator instance, **When** the operator runs `supervisor screenshot <instance-id>`, **Then** within 15 seconds Supervisor writes one image of the current Aviator page, prints its path, exits successfully, and leaves the instance and active strategy uninterrupted.
6. **Given** a running `brazino` instance that is still entering (not yet **Aviator ready**), **When** the operator runs `supervisor game scores <instance-id>` or `supervisor session info <instance-id>`, **Then** `game scores` fails as not ready with zero bytes on standard output, and `session info` exits `0` showing `casino: brazino`, `game: aviator`, `strategy: null`, UTC `date`, `state: null`, and `balance: null`.

---

### User Story 3 - Enforce Brazino session rules, safety stops, and clean teardown on failure (Priority: P2)

An operator who supplies an invalid `brazino` session file—including omitting required `data.auto_cashout` or `data.strategy`, naming an unknown strategy, or supplying options that do not exist on Brazino (`demo`, `locale`, `currency`)—must receive a clear refusal before any instance starts. If entry times out, auto-cashout setup fails, the bet pane drifts from configured auto-cashout during a strategy run, or a bet cannot be placed in time, Supervisor must stop the instance and remove all browser data for that run.

**Why this priority**: Because Brazino has no demo mode (real money only), rejecting unsupported options like `demo: true` at parse time and stopping hard on configuration drift or missed bets prevents unintended real-money betting and ensures no session credentials remain on disk.

**Independent Test**: Test session parse failures for `brazino` (missing `data`, missing `auto_cashout`, missing/unknown `strategy`, presence of `demo`, `locale`, or `currency`, invalid casino spelling) confirming zero instances created; then on the local stand-in simulate entry timeout, auto-cashout rejection, pane drift, and bet-window failure confirming hard stop, removal from `status`, and complete browser-data cleanup.

**Acceptance Scenarios**:

1. **Given** a `brazino` session file that omits `data`, omits `data.auto_cashout`, omits `data.strategy`, uses an invalid or unknown strategy name, or includes unknown keys under `data`, **When** the operator runs `supervisor start`, **Then** `start` fails clearly at parse time and creates no instance.
2. **Given** a `brazino` session file that specifies `demo`, `locale`, or `currency` (for example `"demo": true` when Brazino has no demo mode), **When** the operator runs `supervisor start`, **Then** `start` fails clearly at parse time stating that the option is not supported for `brazino`, creates no instance, and never silently enters real-money play.
3. **Given** a `brazino` instance whose background entry does not reach **Aviator ready** within one minute, or whose first-pane auto-cashout setup fails or exceeds the two-minute total entry budget, **When** the failure or timeout occurs, **Then** Supervisor ends the browser, removes the instance from `status`, and deletes all browser data for that attempt, even if `start` already exited successfully.
4. **Given** a running strategy-backed `brazino` instance where re-verification detects first-pane auto-cashout drift or where a triggered bet cannot be placed within the betting window, **When** that safety failure occurs, **Then** Supervisor stops the instance rather than silently skipping or betting misconfigured, and cleans up browser data.
5. **Given** a `brazino` instance is ended by `supervisor stop <instance-id>` or external browser exit, **When** teardown finishes, **Then** `status` no longer lists the instance and all browser data for that run is deleted.

---

### User Story 4 - Verify Brazino Aviator on the shared local stand-in with zero live calls and zero secret leakage (Priority: P3)

A validation engineer runs the default automated verification suite to prove `brazino` Aviator entry, configuration, scores, strategy execution, activity states, live balance, screenshots, and teardown using the shared local stand-in—without contacting live casino hosts and without leaking session secrets—while verifying zero regressions on `onewin` and blank starts.

**Why this priority**: Constitution governance requires fast default verification off live casinos, strict runtime-only secret handling, and additive multi-casino compatibility.

**Independent Test**: Run the default automated test suite covering `brazino` and `onewin` on the shared local loopback stand-in; verify zero live requests to `www.brazino777.mx` or `1win.com`, verify test cookie values never appear in CLI output, logs, error messages, instance listings, screenshot filenames, or project files, and verify all existing `onewin` tests pass unchanged.

**Acceptance Scenarios**:

1. **Given** the default automated suite runs for `brazino`, **When** it exercises `start`, `status`, `session info`, `game scores`, `screenshot`, strategy wait-and-bet, `casinos`, and `stop` against the local loopback stand-in, **Then** zero requests are sent to live Brazino or Onewin hosts and all checks pass alongside existing `onewin` confirmations.
2. **Given** a `brazino` session file with known test cookie secrets, **When** a run executes and ends (whether succeeding or failing), **Then** none of those cookie values appear in command text, instance logs, instance lists, error messages, screenshot filenames, or repository files.
3. **Given** concurrent `brazino` and `onewin` Aviator runs on the same machine, **When** both execute strategies and operator commands simultaneously, **Then** each instance maintains isolated browser data, session logs, scores, states, and balances with zero cross-instance interference.

---

### Edge Cases

- **No demo mode safety guard**: Passing `"demo": true` or `"demo": false` in a `brazino` session file MUST fail parse so operators can never mistakenly believe a Brazino session is running in demo mode.
- **Unsupported `locale` and `currency` on Brazino**: Passing `locale` or `currency` in a `brazino` session file MUST fail parse clearly because Brazino is always Spanish and launches directly in the account's active currency without a currency modal.
- **Invalid casino spelling**: Supplying `Brazino`, `brazino777`, `www.brazino777.mx`, or `brazino777.bet.br` is refused; only lowercase identifier `brazino` is accepted.
- **Session casino mismatch**: A session file whose `casino` field does not match `brazino` fails clearly with no running instance created.
- **Blank start unchanged**: Running `supervisor start` with no session file continues to open a blank page (`casino: null`, `game: null`, `strategy: null`, `state: null`, `balance: null`) without requiring `data` or triggering Aviator entry.
- **Unauthenticated or expired Brazino cookies**: If cookies do not authenticate `https://www.brazino777.mx/game/aviator` and the Spribe game surface never becomes ready, background entry fails within the timeout and removes the instance and its browser data without claiming readiness.
- **Zero live balance vs unavailable balance**: When a running, Aviator-ready `brazino` instance displays a zero balance (for example `0.00 MXN`), `session info` displays that exact zero balance and MUST NOT replace it with `balance: null`; when balance cannot be read or the instance is not ready/stopped, `session info` exits `0` and prints `balance: null`.
- **Spanish UI labels and formatting**: Because Brazino is always Spanish, pre-round auto-cashout controls, bet triggers, score history, and balance display MUST handle Spanish-language game text and numeric/currency formatting faithfully without truncation or misreads.
- **Initial iframe history matching a live round**: If the first live round after initial load produces the exact same multiplier value as a pre-existing historical multiplier, it is still recorded in `game scores` and evaluated by the active strategy.
- **Concurrent commands on the same `brazino` instance**: Invoking `session info`, `game scores`, `screenshot`, `status`, or `watch` while a strategy is running MUST remain strictly read-only and MUST NOT interrupt strategy evaluation, bet placement, or pane configuration.
- **Unchanged `onewin` behavior**: `onewin` continues to support optional `locale`, `demo`, and `currency`, its outer-page currency modal, its play URL pattern, and all existing Aviator capabilities with zero regressions.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Supervisor MUST register game identifier `aviator` as an available game for casino identifier `brazino` in the authoritative casino catalog, using lowercase ASCII identifiers only (`brazino`, `aviator`), while keeping `onewin`'s catalog registration unchanged.
- **FR-002**: For `brazino`, successful `supervisor start` with a session file MUST apply all cookies in the session file before navigation and open the registered Brazino Aviator play URL **`https://www.brazino777.mx/game/aviator`** (amending **020** FR-002/FR-003 so `brazino` `start` enters Aviator instead of stopping at `https://www.brazino777.mx/`).
- **FR-003**: `brazino` session files MUST include required top-level `casino` (`"brazino"`), non-empty `cookies`, and required top-level `data` containing exactly `auto_cashout` (non-negative finite JSON number) and `strategy` (valid lowercase bundled strategy name). Omitting `data`, omitting either required key, supplying an invalid/unknown value, or adding unknown keys MUST fail session parse before any instance is created (extending **024** FR-001–FR-003 and **027** FR-002–FR-005 to `brazino`).
- **FR-004**: Because Brazino is always Spanish, has no demo mode, and launches directly in the account's active currency, `brazino` session files MUST reject `locale`, `demo`, and `currency` fields at parse time with a clear operator error rather than ignoring them. Existing `onewin` support for optional `locale`, `demo`, and `currency` MUST remain unchanged.
- **FR-005**: After opening `https://www.brazino777.mx/game/aviator`, Brazino entry MUST NOT expect or interact with an outer-page currency modal or outer-page Play/Demo trigger; it MUST wait directly for **Aviator ready**—meaning the Spribe Aviator game iframe is present and its inner game-ready indicator is visible—within a one-minute entry timeout.
- **FR-006**: Immediately after **Aviator ready** is reached on `brazino`, background entry MUST configure the **first** bet control pane before marking the instance ready: automatic bet mode enabled, automatic cashout enabled, and the cashout multiplier set to `data.auto_cashout` (matching **024** FR-004–FR-007, including full support for Brazino's Spanish-language UI and a two-minute maximum total configured-entry budget).
- **FR-007**: `supervisor start` MUST remain non-blocking after registering the `brazino` instance and launching its isolated browser; entry and first-pane auto-cashout setup MUST execute in the background. While entering, the instance MUST be tracked as `entering`; only after **Aviator ready** and successful auto-cashout configuration MUST it transition to `ready` and begin live score recording and strategy evaluation.
- **FR-008**: When `brazino` entry or auto-cashout configuration fails or times out before `ready`, Supervisor MUST terminate the browser, remove the instance from `status`, and delete all browser data for the attempt, even if `start` already exited successfully (matching **007** FR-009 and **024** FR-006).
- **FR-009**: Once a `brazino` instance reaches `ready`, Supervisor MUST capture any pre-existing historical multipliers shown on initial game load as baseline only and record every subsequent live round multiplier in chronological (oldest-to-newest) order for the lifetime of the run (extending **023**, **025**, and **028-timing-in-scores** to `brazino`). `supervisor game scores <instance-id>` MUST serve this cumulative post-load snapshot for running, ready `brazino` instances with identical formatting, refusal classes (including refusing while `entering`), and 15-second deadline as `onewin`.
- **FR-010**: Once a `brazino` instance reaches `ready`, the worker MUST execute the resolved bundled strategy from `data.strategy` using the live post-load session score log: re-verifying first-pane auto-cashout setup on each newly completed round, placing bets on the first bet pane when conditions hold, stopping the instance immediately on hard pane drift or bet-placement failure, never modifying stake amounts or second-pane controls, and never performing manual in-round cash-out (extending **027** FR-006–FR-018 to `brazino`).
- **FR-011**: Supervisor MUST track and expose the strategy activity state (`waiting`, `careful`, `betting`, or `null` when not actively evaluating a strategy) for `brazino` instances and emit `strategy state <prev> -> <next>` log transitions without secrets, matching **029-states** FR-001–FR-016 identically to `onewin`.
- **FR-012**: `supervisor session info <instance-id>` MUST support `brazino` Aviator instances across all six plain-text lines in fixed order (`casino`, `game`, `strategy`, `date`, `state`, `balance`), showing `casino: brazino`, `game: aviator`, the active `strategy` name once ready, UTC `date`, current `state`, and the live account `balance` (amount and currency, single-line whitespace-normalized, preserving zero balances) when `running` and `ready`—amending **020** FR-014 (`game: null`), **028-balance** FR-003/FR-006 (`onewin`-only balance scope), and **029-states** (`onewin`-only initial strategy scope). When a `brazino` instance is `starting`, `entering`, `stopping`, `stopped`, or live balance retrieval fails or times out, `session info` MUST still exit `0` with empty standard error and print `balance: null`.
- **FR-013**: `supervisor casinos` MUST automatically display `brazino` with ` - aviator` beneath it in ascending alphabetical order alongside `onewin` and its ` - aviator` entry, reflecting the single authoritative catalog (updating **029-list-casinos-command** catalog output expectations).
- **FR-014**: `supervisor session info --help` and `supervisor game scores --help` MUST accurately reflect support for all Aviator-enabled casinos rather than claiming `onewin`-only eligibility where `brazino` is now supported.
- **FR-015**: Entry and all Aviator capabilities on `brazino` MUST behave identically for headed and `--headless` instances, with no new top-level commands or casino-specific CLI flags.
- **FR-016**: `supervisor screenshot <instance-id>` MUST continue to capture the current page of a running `brazino` Aviator instance within 15 seconds while leaving the instance and active strategy uninterrupted.
- **FR-017**: Session cookies and secret values MUST exist only at runtime and MUST NEVER appear in CLI command text, error messages, instance listings, logs, screenshot filenames, or project files. Ending a `brazino` instance via `stop`, external browser exit, safety stop, or failed startup/entry MUST delete its isolated browser data completely.
- **FR-018**: Default automated verification MUST confirm `brazino` Aviator behavior on the shared local loopback stand-in—covering direct-launch entry without a currency modal, session parse validation (including refusal of `demo`/`locale`/`currency` and missing `data`), first-pane auto-cashout setup, post-load `game scores`, wait-and-bet strategy execution with `waiting`/`careful`/`betting` state transitions and drift/bet safety stops, live `session info` `balance` (including zero balance and `null` fallbacks), `supervisor casinos`, `screenshot`, secret hygiene, and cleanup—with zero requests to live casino hosts. Live Brazino verification MUST remain manual/external and MUST NOT gate default verification.
- **FR-019**: All existing `onewin` Aviator features, blank-start behavior, and multi-instance isolation MUST remain fully preserved with zero regressions.

### Key Entities

- **Supported Casino (`brazino`)**: Registered casino identifier `brazino` with home page `https://www.brazino777.mx/`, Aviator play address `https://www.brazino777.mx/game/aviator`, and registered game `aviator`.
- **Registered Game (`aviator`)**: The Spribe Aviator crash game supported with full entry, auto-cashout, cumulative post-load scores, bundled strategies, activity states, and live balance on both `onewin` and `brazino`.
- **Brazino Session File**: Runtime JSON file supplied by path to `supervisor start` containing `"casino": "brazino"`, one or more `cookies`, and mandatory `data` (`auto_cashout`, `strategy`). Disallows `locale`, `demo`, and `currency`.
- **Aviator Ready (`brazino`)**: Entry milestone where `https://www.brazino777.mx/game/aviator` has launched the Spribe Aviator game surface directly with its inner ready indicator visible, within the one-minute entry bound.
- **Configured Entry Success**: **Aviator ready** plus verified first-pane auto-cashout setup (automatic mode on, auto-cashout enabled, multiplier matching `data.auto_cashout`), after which the instance becomes `ready`, seeds its initial score baseline, and begins live score tracking, strategy evaluation, and live balance queries.
- **Shared Local Aviator Stand-In**: Local loopback test server supporting both `onewin` (with outer currency/demo modal) and `brazino` (direct launch into the Aviator game surface without a currency modal) for default automated confirmations without live casino access.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: With a valid `brazino` session, three consecutive supervised runs reach configured **Aviator ready** (game loaded and first-pane auto-cashout set) without manual browser interaction (baseline: stops at Brazino home page with zero automated Aviator entries).
- **SC-002**: At least 90% of successful live `brazino` entries with typical connectivity complete entry and auto-cashout configuration within two minutes of instance registration (1 minute for game readiness; 2 minutes total configured entry).
- **SC-003**: `supervisor casinos` lists `brazino` with ` - aviator` beneath it in 100% of invocations, and `supervisor session info <id>` prints all six lines (`casino: brazino`, `game: aviator`, `strategy`, UTC `date`, `state`, and `balance`) accurately across ready, pre-ready, zero-balance, and unavailable states in 100% of default tests.
- **SC-004**: In 100% of default stand-in tests for `brazino`, `game scores` excludes pre-load initial history, accumulates every subsequent live round in chronological order, and bundled wait-and-bet strategies exhibit wait-then-bet behavior with accurate `waiting` → `careful` → `betting` transitions and immediate safety stops on pane drift or bet-window failure.
- **SC-005**: In 100% of default parse-validation tests for `brazino`, sessions missing `data`/`auto_cashout`/`strategy`, naming unknown strategies, or specifying `demo`, `locale`, or `currency` fail clearly at parse time and create zero instances.
- **SC-006**: 100% of default confirmations for `brazino` complete with zero requests to live casino hosts (`www.brazino777.mx` or `1win.com`), complete browser-data cleanup after every stopped or failed run, zero session secrets in CLI output/logs/errors/filenames/project files, and zero regressions across all existing `onewin` and blank-start tests.

## Assumptions

- `brazino`'s registered casino domain remains `https://www.brazino777.mx/` (from `specs/020-open-brazino-page`), and its Aviator play URL is `https://www.brazino777.mx/game/aviator` (operator-confirmed, 2026-12-12). Other regional Brazino domains remain out of scope.
- `brazino` always presents its interface in Spanish and offers real-money play only (no `locale` selector, no `demo` mode, and no outer-page currency selection modal).
- Once launched at `https://www.brazino777.mx/game/aviator`, Brazino loads the same Spribe Aviator game surface used on `onewin`, so post-launch capabilities (auto-cashout setup, live post-load cumulative scores, bundled wait-and-bet strategies, activity states, and live balance display) follow the same operator semantics while accommodating Brazino's Spanish game interface and hosting layout.
- The operator already holds a valid `brazino` session cookie file; login/sign-in automation and CAPTCHA solving remain out of scope.
- Operator judgment of live runs on `www.brazino777.mx` remains private on the operator's machine; no live screenshots or session credentials are stored in the repository.
- Linux and WSL2 remain the supported operator environments, and the CLI remains the sole operator interface.
- Operators are responsible for compliance with casino terms when automating sessions and bet placement on their accounts.
