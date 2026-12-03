# Feature Specification: Aviator Auto Cashout (session data)

**Feature Branch**: `feature/cashout` (operator branch name may differ)

**Feature Directory**: `specs/024-cashout-for-aviator`

**Created**: 2026-12-01

**Status**: Draft

**Input**: User description: "configure the automatic mode in a bet control pane, turn on the automatic cashout and insert a value provided in the data json" (slug: `cashout-for-aviator`)

This feature **amends** feature **007** for supervised `onewin` / `aviator` runs: after **Aviator ready**, Supervisor finishes configuration of the first bet control pane—automatic bet mode on, automatic cashout enabled, multiplier value from `data.auto_cashout`. Session files used for `onewin` Aviator entry **MUST** include a top-level `data` object with mandatory `auto_cashout`. It does **not** add operator commands beyond what **007** already uses (`start` with a session file). It does **not** place bets, change stake amounts, or trigger in-round manual cash-out.

## Clarifications

### Session 2026-12-02

- Q: What fields does the top-level `data` object carry, and are they optional? → A: `data` is **mandatory** for `onewin` Aviator session files. The only allowed field under `data` in v1 is **`auto_cashout`**, also **mandatory**. It MUST be a JSON number (non-negative floating-point value), for example `1.21`, `2.35`, or `10.25`. Unknown keys under `data` fail parse.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Apply auto cashout from session data after Aviator ready (Priority: P1)

An operator sets a fixed auto-cashout multiplier in the session file’s required `data.auto_cashout` field. They run `start` with that file. After **Aviator ready**, Supervisor switches the first bet control pane to automatic mode, turns on automatic cashout, and enters the multiplier without further clicks. The instance stays running.

**Why this priority**: Pre-round auto-cashout setup is the only new operator-visible outcome; without it the feature has no value.

**Independent Test**: Against the local Aviator stand-in from **007**, start with a session that includes `data.auto_cashout` (for example `2.35`). Confirm the stand-in’s first bet pane shows automatic mode, auto-cashout on, and the requested multiplier, and that configured entry completes within the bounded entry time.

**Acceptance Scenarios**:

1. **Given** a valid `onewin` session file with `data.auto_cashout` set to a non-negative float the game accepts (for example `2.35`), **When** `start` completes background entry including cashout configuration, **Then** the first bet control pane is in automatic mode, automatic cashout is enabled, and the visible cashout multiplier matches the session value (numeric equivalence; multiplier not printed on the CLI success path).
2. **Given** a session with `data.auto_cashout` such as `1.21` or `10.25`, **When** configuration completes, **Then** the pane reflects that multiplier with the same numeric equivalence rule as scenario 1.
3. **Given** a session whose `data.auto_cashout` is present, **When** entry runs in demo or real play per the existing `demo` flag, **Then** auto-cashout configuration runs the same way in both modes once **Aviator ready** is reached.
4. **Given** configuration succeeds, **When** the operator runs `screenshot`, **Then** the instance remains `running`, the image reflects the configured pane state, and no session secret appears in CLI success text.

---

### User Story 2 - Fail clearly when data is invalid or UI cannot be set (Priority: P1)

An operator or script may omit `data`, omit `auto_cashout`, supply a negative or non-numeric value, or hit a UI state where controls are unavailable. The run must not claim success while leaving auto cashout misconfigured.

**Why this priority**: Wrong or missing multipliers are operator-critical; silent partial configuration is worse than a removed instance.

**Independent Test**: On the stand-in, attempt `start` with sessions missing `data`, missing `auto_cashout`, negative values, or values the game rejects; confirm parse-time or configuration failures with clear errors and no leftover instance, without printing cookie secrets.

**Acceptance Scenarios**:

1. **Given** an `onewin` session file that omits top-level `data` or omits `data.auto_cashout`, **When** `start` parses the session file for Aviator entry, **Then** parse fails with a clear error that `data` / `auto_cashout` is required and no instance is created.
2. **Given** `data.auto_cashout` is not a JSON number, is negative, is not finite, or is a value the Aviator bet UI rejects (including when the UI does not accept zero), **When** parse or background configuration runs, **Then** the attempt fails with a clear error; if an instance was already registered, it is removed and browser data for the attempt is cleared.
3. **Given** **Aviator ready** is reached but the bet pane cannot be switched to automatic mode or auto cashout cannot be enabled within the configuration timeout, **When** the wait elapses, **Then** the instance is removed and browser data cleared, consistent with **007** timeout handling.
4. **Given** any key under `data` other than `auto_cashout`, **When** the session file is parsed, **Then** parse fails (unknown field in `data`).

---

### User Story 3 - Recorded confirmation on the local stand-in (Priority: P2)

A validation engineer extends the ordinary **007** stand-in so default tests prove auto-cashout configuration without the live casino. The stand-in exposes the same observable pane state (mode, toggle, multiplier field) the automation must set.

**Why this priority**: Constitution requires default tests off the live casino; cashout setup must be provable in CI.

**Independent Test**: Run the ordinary confirmation path: `start` with required `data.auto_cashout` → configured entry on stand-in → `status` still lists instance → `screenshot` shows configured pane → `stop` cleans up. Zero live-casino requests.

**Acceptance Scenarios**:

1. **Given** the ordinary confirmation with a session including mandatory `data.auto_cashout`, **When** it runs against loopback HTTP stand-in only, **Then** it does not open the live `onewin` play URL.
2. **Given** the stand-in after successful configuration, **When** the confirmation finishes, **Then** automated checks observe automatic mode, enabled auto cashout, and the requested multiplier on the first bet pane.
3. **Given** the confirmation, **When** it ends, **Then** no session secrets and no new committed gameplay artifacts are added to the project.

---

### Edge Cases

- Session file missing, unreadable, wrong casino, or empty cookies: unchanged from **007**; no instance.
- `start` without session file: blank page; no Aviator entry and no cashout configuration (no `data` requirement on blank start).
- `onewin` session file without `data` or without `data.auto_cashout`: parse failure before instance creation.
- Headless and headed instances: same configuration rules once **Aviator ready**; no new CLI flags.
- Operator changes pane controls manually after configuration: Supervisor does not re-apply values until a new `start`; this feature does not monitor or correct drift.
- Placing bets, editing stake, or cashing out during a round: explicitly out of scope (see Assumptions).
- `session info` `strategy` field remains `null` in this feature; `data` is not echoed on the CLI success path.
- Second bet control pane is never configured in v1; only the first pane is in scope.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: For `onewin` / `aviator` session files, the document MUST include top-level `data` with required `auto_cashout`. Omission MUST fail session parse.
- **FR-002**: `data.auto_cashout` MUST be a JSON number representing a non-negative floating-point multiplier (examples: `1.21`, `2.35`, `10.25`). Strings or other types MUST fail parse.
- **FR-003**: The only permitted key under `data` in v1 is `auto_cashout`. Additional keys MUST fail parse.
- **FR-004**: After **Aviator ready**, background entry MUST configure the **first** bet control pane: automatic bet mode on, automatic cashout enabled, multiplier set from `data.auto_cashout`, matching what the game UI accepts.
- **FR-005**: When the game UI rejects a parsed non-negative value (including zero if the UI disallows it), configuration MUST fail with a clear error and MUST NOT treat entry as successfully configured.
- **FR-006**: When configuration is required and fails (parse error, control not found, value rejected, or timeout), Supervisor MUST remove the instance and browser data for the attempt, consistent with **007** failed entry, even if `start` already exited successfully.
- **FR-007**: Configuration MUST complete within a bounded time added to entry; the total time from `start` registration to successful configured entry MUST NOT exceed two minutes under typical stand-in conditions unless planning documents a different bound with spec amendment.
- **FR-008**: This feature MUST apply only to registered game `aviator` for casino `onewin`. Other casinos or games are unchanged and are not required to carry `data`.
- **FR-009**: Session secrets and cookie values MUST NOT appear in errors, registry fields, or operator success output; only non-secret configuration outcomes may be inferred from `screenshot` or private observation.
- **FR-010**: The local Aviator stand-in used in default tests MUST be extended so the ordinary confirmation can assert automatic mode, auto-cashout enabled, and multiplier value on the first bet pane without live casino access.
- **FR-011**: This feature MUST NOT add new top-level operator commands; operators continue to use `start` with `--session-file` only.
- **FR-012**: This feature MUST NOT place bets, change bet amount fields, or execute manual or automatic in-round cash-out during flight; it configures pre-round auto-cashout settings only.

### Key Entities

- **Session `data` block**: Required top-level JSON object on `onewin` Aviator session files. Contains exactly `auto_cashout` (non-negative floating-point JSON number).
- **Bet control pane**: Aviator betting panel; v1 configures the first pane only—manual/automatic mode, automatic-cashout toggle, and multiplier input.
- **Aviator ready**: Unchanged definition from **007** (modal settled, play or demo active, launch iframe and inner ready marker). Configuration runs immediately after this milestone on every successful `onewin` Aviator entry subject to this spec.
- **Configured entry success**: **Aviator ready** plus successful auto-cashout setup on the first pane; operators use `status` and `screenshot` as today.
- **Local Aviator stand-in**: **007** loopback page, amended to simulate the first bet pane and observable auto-cashout state for confirmation tests.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In 100% of stand-in confirmation runs with valid mandatory `data.auto_cashout`, the first bet pane shows automatic mode, auto cashout on, and the requested multiplier without manual browser steps.
- **SC-002**: In 100% of stand-in tests that omit `data` or `data.auto_cashout` on an `onewin` Aviator session, `start` fails at parse with a clear error and no instance.
- **SC-003**: In 100% of stand-in tests with negative, non-numeric, or UI-rejected `auto_cashout` values, the attempt fails with a clear error and leaves no running instance.
- **SC-004**: At least 90% of successful live entries with valid `data.auto_cashout` finish configuration within two minutes of instance registration under typical connectivity (operator-verified; not a default CI gate).
- **SC-005**: Default automated test suite completes with no live-casino requests for cashout scenarios and no session secrets in test logs or committed files.

## Assumptions

- Assessment slug `cashout-for-aviator` describes pre-round UI setup only; in-round betting and cash-out automation remain out of scope and may be future specs.
- Feature **007** remains the authority for cookie application, play URL, currency modal, demo/real choice, and **Aviator ready** detection; this spec adds a mandatory post-ready configuration step for `onewin` Aviator sessions that include the amended session contract.
- The session file is the operator’s configuration source: `data.auto_cashout` sits alongside existing optional `currency`, `demo`, and `locale` keys at the top level.
- Non-negative values may still be rejected by the live or stand-in UI if they fall outside the game’s allowed multiplier range; that is a configuration failure, not a parse failure, when the JSON number is otherwise valid.
- Feature **019** `strategy: null` is unchanged; displaying configured cashout on `session info` is deferred.
- Linux and WSL2 remain supported operator environments.
- Legal permission to automate UI on the operator’s account is assumed; site terms conflicts block implementation, not this spec.