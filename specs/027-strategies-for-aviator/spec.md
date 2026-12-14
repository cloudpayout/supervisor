# Feature Specification: Aviator Wait-and-Bet Strategies

**Feature Branch**: `feature/strategies` (operator branch name may differ)

**Feature Directory**: `specs/027-strategies-for-aviator`

**Created**: 2026-12-03

**Status**: Implemented (spec updated 2026-12-04 for as-built behavior)

**Input**: Assessment handoff `strategies-for-crash-games` (verdict **go**, decision 2026-12-03). Bundled worker strategies for supervised **onewin Aviator**: named rule sets, wait on round history, place bet when conditions hold, operator-visible strategy on instance info.

This feature **adds** in-round **bet placement timing** for `onewin` / `aviator` when a valid bundled strategy is selected. It **amends** feature **024** (session `data`, post-ready lifecycle), **019** (`session info` strategy line), and the in-round non-goals in **007** only for the bounded behaviors defined here. It does **not** change stake amounts, auto-cashout multiplier after entry, second bet pane, manual in-round cash-out, or games other than `aviator` for casino `onewin`.

## Clarifications

### Session 2026-12-03 (assessment + operator Q&A)

- Q: Where does the operator select a strategy? → A: **Mandatory** field **`data.strategy`** on every `onewin` Aviator session file (alongside mandatory **`data.auto_cashout`** from **024**). The value is the **name** of a maintainer-bundled strategy shipped with the product. Omitting `data.strategy` MUST fail parse.
- Q: What is the **newest score**? → A: The **last crash multiplier** reported for the **most recently completed** Aviator round (the latest value in the visible round-history strip at evaluation time).
- Q: What may v1 rules express? → A: **Wait N rounds** without betting; conditions on the **newest** multiplier; conditions on **recent history** (e.g. the last *k* completed multipliers all below a threshold); action **place bet** on the **first** bet pane when conditions are satisfied.
- Q: Where do rules run? → A: Inside the **Supervisor worker** for that instance, using **internal** round history (not requiring the operator to poll `game scores` as the primary driver).
- Q: Pane drift? → A: Supervisor **re-verifies** that the first pane still matches session auto-cashout setup (automatic mode, auto cash-out on, multiplier consistent with `data.auto_cashout`) on a recurring basis tied to strategy evaluation; mismatch **stops** the instance.
- Q: Missed betting window / bet click failure? → A: **Stop** the instance (hard failure); do not silently skip to the next round.
- Q: Demo vs real? → A: **Same** strategy semantics when entry and **024** configuration succeed.
- Q: Legal posture? → A: **Operator responsibility** documented; no additional CLI consent gates in v1.

### Session 2026-12-04 (implementation alignment)

- Q: How is **newest** / **last k** defined when the strip rolls or adds rounds on the left? → A: Strategy evaluation reads the **025** accumulated session score log from `ScoresBinding` (already normalized to **oldest→newest** with newly observed rounds appended at the end, and not truncated by the visible `.payouts-block` strip or a JSON size cap). **Newest** is the last element and **last k** means the trailing *k* completed rounds, even when older pills have rolled off-screen.
- Q: What control is clicked for **bet**? → A: Inside the first `.controls app-bet-control`, the primary automatic-mode bet button matching **`.btn.btn-success.bet`** (live Spribe markup). Disabled detection uses native `disabled`, `aria-disabled="true"`, or class `disabled` only—not custom `data-*` betting-phase attributes.
- Q: When does evaluation run? → A: On each **new completed round** observed via the internal scores cache (**history length** increases). Re-verification runs on that same tick before conditions are evaluated.
- Q: May one strategy file place more than one bet per instance lifetime? → A: Yes when the file contains multiple **`bet`** lines: each `bet` ends a **block**; blocks run in order; after a block fires and placement succeeds, the runner advances to the next block. Each bundled file still caps at one successful placement per block fire.
- Q: Where do bundled files ship? → A: Maintainers edit `strategies/<name>.strategy` in the repo; release binaries **embed** copies under `internal/strategy/bundled/` (runtime does not read arbitrary paths from disk). Session parse and the worker both resolve names from that embedded catalog.
- Q: What appears in instance logs when a bet is placed? → A: A **`strategy bet placed`** NOTICE line after the place-bet click succeeds (no env var). Optional **`SUPERVISOR_STRATEGY_DEBUG=1`** adds per-round score snapshots; it must not log secrets.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Run a named wait-and-bet strategy (Priority: P1)

An operator prepares a session with required `data.auto_cashout` and `data.strategy` naming a bundled rule set (for example one that waits until three recent crash multipliers were below `2.00`, then places a bet). After `start`, entry and auto-cashout configuration complete as today (**024**). While the instance stays **running** and **Aviator ready**, Supervisor applies the rule set: it **waits** across rounds until conditions hold, then **places a bet** on the first pane without the operator clicking each round. The auto-cashout target remains the session value for the life of the run.

**Why this priority**: Programmed wait-and-bet discipline is the core outcome; without it the feature delivers no value beyond **024**.

**Independent Test**: On the loopback Aviator stand-in extended with advancing rounds and history, `start` with valid `data` including a bundled strategy name; observe at least one cycle where the instance **does not** bet until history conditions are met, then **bets** once conditions are met; instance remains running until a defined stop scenario; no live casino in the default test.

**Acceptance Scenarios**:

1. **Given** a valid `onewin` session with `data.auto_cashout` and `data.strategy` naming an existing bundled strategy, **When** `start` completes configured entry (`entry=ready`), **Then** the worker evaluates that strategy using internal round history and may place bets only when the strategy’s conditions are satisfied.
2. **Given** a strategy that requires *k* recent multipliers below a threshold, **When** fewer than *k* rounds have completed on the stand-in, **Then** Supervisor does not place a bet solely on partial history.
3. **Given** the same strategy and session used twice on the stand-in, **When** synthetic round sequences are equivalent, **Then** the operator observes the same class of wait-then-bet behavior without manual clicks between rounds.
4. **Given** a strategy-backed run in demo or real play per the session file, **When** entry and **024** configuration succeed, **Then** strategy behavior is the same in both modes.

---

### User Story 2 - See which strategy is active (Priority: P1)

An operator with a running instance needs to know **which bundled rule set** is in effect without opening the browser or parsing logs.

**Why this priority**: Visibility was an explicit assessment goal; **019** currently always shows `strategy: null`.

**Independent Test**: After successful strategy-backed `start`, `supervisor session info <id>` prints `strategy: <name>` matching `data.strategy` from the session file used for that run.

**Acceptance Scenarios**:

1. **Given** an instance started with `data.strategy` set to a valid bundled name, **When** the operator runs `session info` for that ID after configured entry, **Then** the `strategy` line shows that name (lowercase identifier) and is not `null`.
2. **Given** a blank `start` without a session file, **When** `session info` runs, **Then** `strategy: null` remains valid (no Aviator entry; this feature does not apply).

---

### User Story 3 - Refuse invalid or unknown strategies (Priority: P1)

An operator or script may reference a missing strategy name, malformed session fields, or a bundled file that fails validation. The run must fail clearly and must not bet using a partial or default ruleset.

**Why this priority**: Misconfigured automation on real balances is worse than refusing to start.

**Independent Test**: On the stand-in, `start` with unknown `data.strategy`, invalid identifier spelling, or session missing required fields when strategy is requested; expect parse or pre-run failure with clear errors and no lingering instance when failure occurs before or during entry/strategy activation.

**Acceptance Scenarios**:

1. **Given** an `onewin` session file that omits `data.strategy`, **When** `start` parses the session for Aviator entry, **Then** parse fails with a clear error and no instance is created.
2. **Given** `data.strategy` names a bundled strategy that does not exist, **When** session parse or strategy resolution runs (per planning), **Then** the attempt fails with a clear error and no strategy-backed run claims success.
3. **Given** `data.strategy` is present but not a valid strategy identifier (constitution: lowercase `a-z` only), **When** the session file is parsed, **Then** parse fails with a clear error.
4. **Given** a bundled strategy file that fails product validation rules, **When** the worker loads it, **Then** the instance does not enter sustained in-round betting and failure follows the same teardown posture as failed entry where applicable.

---

### User Story 4 - Stop safely on drift or missed bet (Priority: P2)

While a strategy runs, the bet pane may drift from configured auto-cashout setup, or a bet cannot be placed before the betting window closes. The operator must not be left with a silently misconfigured or betting-blind instance.

**Why this priority**: Assessment chose hard stop over silent skip; aligns with **024** operator-critical configuration.

**Independent Test**: On the stand-in, simulate pane drift or a forced bet-window failure after strategy activation; confirm the instance is stopped and does not continue placing bets.

**Acceptance Scenarios**:

1. **Given** a running strategy-backed instance, **When** re-verification detects the first pane no longer matches session auto-cashout setup, **Then** Supervisor stops the instance and does not place further bets.
2. **Given** conditions say to bet, **When** bet placement cannot complete within the strategy’s allowed window, **Then** Supervisor stops the instance rather than deferring silently to a later round.

---

### Edge Cases

- `onewin` Aviator session omitting `data` or `data.strategy`: parse failure before instance creation (same class as missing `data.auto_cashout` per **024**).
- `data` contains unknown keys beyond `auto_cashout` and `strategy`: parse fails (extends **024** v1 single-key rule).
- Operator runs `game scores`, `screenshot`, or `watch` while a strategy is active: instance remains running; strategy and operator commands must not corrupt each other’s outcomes beyond documented refusal classes.
- Registry `entry` not `ready`: strategy evaluation does not place bets (same **Aviator ready** gate as **023**).
- Headless and headed: same strategy rules when **Aviator ready**.
- Strategy requests bet while a bet is already queued for the next round: at most **one** `PlaceBet` attempt per successful block fire; the runner does not re-enter the same block until the program advances to the next block.
- Live strip shows three “blue” (&lt; 2.00×) pills on the **left** while `threelow` does not fire: confirm history normalization—conditions use trailing rounds after oldest→newest ordering, and **below 2.00** is strict (`&lt; 2.00`, not `≤`).
- `when last 3 below 2.00` with values `1.00`, `2.15`, `1.66` (newest-first in DOM): does **not** fire—`2.15` is not below `2.00`.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: This feature MUST apply only to registered casino `onewin` and game `aviator` on instances that completed configured entry per **024** (`entry=ready`).
- **FR-002**: For `onewin` / `aviator` session files, `data` MUST include required `auto_cashout` (unchanged from **024**) and required **`strategy`**. Each MUST be present; omission MUST fail session parse.
- **FR-003**: `data.strategy` MUST be a non-empty strategy **name** referencing exactly one maintainer-bundled strategy. Only `auto_cashout` and `strategy` keys are permitted under `data` in v1; additional keys MUST fail parse (amends **024** FR-003).
- **FR-004**: When `data.strategy` is **present**, Supervisor MUST resolve the name to a maintainer-bundled strategy shipped with the product; unknown names MUST fail before sustained in-round betting begins.
- **FR-005**: Strategy **names** exposed to operators MUST use lowercase ASCII letters `a-z` only (constitution V).
- **FR-006**: Bundled strategies MUST be declarative rule sets (conditions and actions), not arbitrary operator-supplied code at runtime.
- **FR-007**: In v1, bundled strategies MUST be limited to: (a) `wait rounds` up to a configured maximum without betting within the current block; (b) `when newest` below / above / atleast / atmost / equals on the normalized newest multiplier; (c) `when last k` below / above / atleast / atmost on the trailing *k* multipliers after normalization; (d) `bet` on the **first** bet pane (or `skip` to advance without placing a bet) when the current block’s wait and all `when` lines are true; (e) optional trailing `loop` after the final `bet` or `skip` to wrap back to the first block on subsequent rounds. A file MAY contain multiple `bet` or `skip` blocks (sequential blocks). Caps: `wait rounds` **1–100**, `k` **1–20**, file **≤ 8 KiB**.
- **FR-008**: Strategy evaluation MUST consume the **025** accumulated session score log from `ScoresBinding` (ordered **oldest→newest** with newly observed rounds appended at the end, and not limited to the currently visible `.payouts-block` strip or capped by JSON payload size). **Newest score** is the last element; **last k** refers to the trailing *k* elements.
- **FR-009**: Strategy evaluation MUST run inside the worker process for the instance without requiring external polling of `game scores` as the primary driver.
- **FR-010**: Supervisor MUST NOT change `data.auto_cashout` multiplier, stake amount fields, second-pane controls, or execute manual in-round cash-out during flight; strategies govern **when** to place a bet only.
- **FR-011**: When the scores cache shows a **new** completed round (history length increases), Supervisor MUST re-verify that the first bet pane still matches session auto-cashout configuration from **024** (automatic row visible, cash-out switch on, multiplier within **0.011** of `data.auto_cashout`) before evaluating strategy conditions; on hard mismatch MUST stop the instance.
- **FR-012**: When a strategy block commands a bet, Supervisor MUST attempt placement via the embedded place-bet script (CDP probe order aligned with **024**) within an **8 second** outer budget per attempt. Terminal steps such as **`bet_disabled`** or exhausted budget MUST stop the instance rather than deferring to a later round.
- **FR-012a**: Successful bet placement MUST click **`.btn.btn-success.bet`** inside the first `app-bet-control` while that control is enabled per the place-bet contract.
- **FR-013**: On successful strategy-backed runs, `supervisor session info` MUST print `strategy: <name>` matching the resolved bundled strategy for that instance; this **amends** **019** FR-008 for such runs.
- **FR-014**: Demo and real play MUST use identical strategy semantics when entry and **024** configuration succeed.
- **FR-015**: Default automated tests MUST prove at least one wait-then-bet scenario on the loopback Aviator stand-in with synthetic advancing rounds and history, without live casino hosts.
- **FR-016**: Session secrets and cookie values MUST NOT appear in errors, registry fields, or operator success output.
- **FR-017**: Product documentation MUST state that operators are responsible for compliance with casino terms when using automated bet placement.
- **FR-018**: For instances with `data.strategy` set, this feature **supersedes** the in-round betting prohibitions in **007** FR-015 and **024** FR-012 **only** for placing a bet on the first pane when the active bundled strategy commands it; all other in-round prohibitions in those specs remain unless this spec explicitly allows them.

### Key Entities

- **Session `data` block (amended)**: Required `auto_cashout` and required `strategy` (bundled name). Unknown keys under `data` fail parse.
- **Bundled strategy**: Named rule set in `strategies/<name>.strategy` (embedded in the supervisor binary). Defines one or more blocks (`wait`, `when`, `bet` per block).
- **Newest score**: The most recently completed round’s crash multiplier—the **last** value in the oldest→newest history slice used for evaluation.
- **History normalization**: Consumption of the **025** accumulated session score log (`ScoresBinding.SnapshotJSON`) in **oldest→newest** order so DSL rules see all session rounds including those that have rolled off the visible strip.
- **Strategy-backed run**: Instance with `entry=ready`, **024** configuration applied, and active evaluation of a resolved bundled strategy until stop or strategy termination policy.
- **Configured entry success**: Unchanged from **024**; strategy evaluation begins only after this milestone.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In 100% of default stand-in tests with a bundled wait-and-bet strategy and synthetic history, the instance exhibits **at least one** wait cycle followed by **at least one** bet placement without operator clicks between rounds.
- **SC-002**: In 100% of default stand-in tests with valid `data.strategy`, `session info` shows a **non-null** `strategy` line matching the session name.
- **SC-003**: In 100% of default stand-in tests that omit `data.strategy`, use unknown or invalid names, or use invalid identifier spelling, the attempt fails at parse or resolution with a clear error and does not leave a strategy-backed run in an ambiguous success state.
- **SC-004**: In 100% of default stand-in tests that simulate pane drift or bet-window failure after strategy activation, the instance is **stopped** and does not place further bets.
- **SC-005**: Default automated test suite adds no live-casino requests for strategy scenarios and commits no session secrets or gameplay artifacts.

## Assumptions

- Assessment slug `strategies-for-crash-games` and feature option **Bundled worker strategies (Aviator v1)** remain the authority for scope; Spaceman, Dino, and other games are future work.
- **007** and **024** remain authoritative for entry, cookies, currency modal, demo dismiss, and one-time auto-cashout setup; this spec **amends** the **024** session contract so every `onewin` Aviator session file MUST include `data.strategy`, and adds mandatory post-ready strategy evaluation after configured entry.
- Stake amount is set by the operator in the game UI (or game defaults); strategies do not set stake in v1.
- Round independence and no claims about profitability are assumed; bundled examples are for automation discipline, not guaranteed outcomes.
- Maximum wait rounds and comparison operators allowed in v1 bundled files will be capped in planning to prevent unbounded scripts (numeric caps not fixed in this spec).
- Linux and WSL2 remain supported operator environments.
- Legal permission to automate betting on the operator’s account is assumed; implementation is blocked by site terms conflicts, not by this spec alone.