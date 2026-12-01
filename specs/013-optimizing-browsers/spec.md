# Feature Specification: Lightweight Browser Instances

**Feature Branch**: `013-optimizing-browsers`

**Created**: 2026-11-22

**Status**: Draft

**Folded follow-ups** (2026-12-01): `014-optimizing-browsers-2`, `015-optimizing-browsers-3`, `016-optimizing-browsers-experimental`, `017-optimizing-browsers-4`. Later user stories, requirements, and contracts live in this directory as amendments.

**Input**: User description: "Optimize the resources being expent by the browsers. I want to make the instances as lightweight as possible." (slug: optimizing-browsers)

## Clarifications

### Session 2026-11-22

- Q: When an instance’s aggregated memory crosses a defined limit, what should Supervisor do? → A: `status` marks instances that exceed the configured warning line (state or field); no automatic `stop` or `start` refusal in v1. Automatic restart when over limit is deferred to a future feature.
- Q: How should the v1 per-instance memory threshold be chosen? → A: By default, no memory limit is set. `supervisor start` accepts optional `--memory-limit` (maximum memory for that instance) and optional `--threshold` (percentage of that maximum at which `status` shows a warning). Limits are per instance at start time, not global defaults.
- Q: How should operators write values for `--memory-limit`? → A: Suffixed human-readable size strings (e.g. `512M`, `1G`, `512MiB`) with documented parsing rules; parsed limit is compared to the same aggregated-memory basis as the `status` MEMORY column.
- Q: For instances started with `--memory-limit`, should `status` show the configured limit and threshold on that row? → A: `status` adds a **NOTE** column (empty by default). When a memory limit is configured, the **MEMORY** column shows `{current-memory-use}/{memory-limit}`; when aggregated memory is at or above the warning line, NOTE shows a fixed threshold-exceeded message (v1, no auto-stop).
- Q: What memory numeral system should Supervisor use for limits, comparisons, and `status` display? → A: **Mebibytes (MiB)** end-to-end: binary (1024-based) units only; `status` shows memory in MiB; `--memory-limit` accepts `M`/`MiB` and `G`/`GiB` as mebibyte/gibibyte shorthands; decimal **MB**/**GB** are not accepted.

### Session 2026-11-23

- Q: How should an operator skip the lightweight headless Chrome profile on `start`? → A: **`--no-lightweight`** on `start` for **both headed and headless** runs. **Headless** without the flag uses the full lightweight profile by default; with the flag, skip the lightweight bundle (pre-013–style headless allocator for resource extras). **Headed** without the flag may receive only **headed-safe** lightweight extras defined in the feature plan; with the flag, skip **all** 013 lightweight extras. Memory limit flags are independent.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Lower cost per headless automation instance (Priority: P1)

An operator runs several headless supervised browser instances on one Linux or WSL2 host to drive casino automations. Each instance today consumes noticeable memory (MiB) even when idle on a blank page, which limits how many runs they can keep alive and increases host cost. After this change, a newly started headless instance uses a documented lightweight launch profile by default so typical idle and steady-state **memory** drop materially compared to the pre-change baseline, while supported automations still reach `running` and pass existing default integration checks.

**Why this priority**: Headless fleet density is the main driver of host spend; measurable per-instance savings directly deliver the operator goal; optional memory flags on `start` are not required to obtain the default lightweight profile.

**Independent Test**: On a reference host, record median idle memory (MiB) for one headless instance on `about:blank` before and after the change (same Chrome availability, same headless viewport policy). Start one headless instance, wait until `status` shows `running` with available memory, and verify RAM meets the success thresholds while default integration start/stop/status tests pass.

**Acceptance Scenarios**:

1. **Given** an operator runs `supervisor start --headless` with no extra resource flags, **When** the instance reaches `running` on a blank page, **Then** the aggregated memory reported for that instance in `status` is at or below the post-change targets defined in Success Criteria versus the documented baseline.
2. **Given** a headless instance is `running`, **When** the operator leaves it idle for five minutes, **Then** memory does not climb unbounded compared to baseline idle behavior (no new runaway growth attributable to the lightweight profile).
3. **Given** default integration tests for start, status, and stop with `--headless`, **When** the test suite runs without a live casino site, **Then** all such tests pass with no new failures attributable to the optimization profile.
4. **Given** `supervisor start --headless --no-lightweight`, **When** the instance is `running`, **Then** the instance uses the non-lightweight headless allocator (no 013 lightweight bundle) and still passes start/stop/status lifecycle tests.
5. **Given** two headless instances, one with default lightweight and one with `--no-lightweight`, **When** both are `running`, **Then** each retains its own profile independently (no cross-instance leakage).

---

### User Story 2 - Automations remain reliable (Priority: P1)

An operator depends on layout-sensitive, iframe-heavy casino automations (for example OneWin Aviator entry) that already required careful browser configuration. They need confidence that making instances lightweight does not silently break game entry, readiness probes, screenshots, or session lifecycle. Optimizations MUST be gated by compatibility guardrails so required capabilities for explicitly supported games remain available.

**Why this priority**: Resource savings are worthless if automations fail; constitution requires real-time monitoring while instances run supported games.

**Independent Test**: Re-run documented stand-in or integration scenarios that exercise headless viewport, screenshot capture, and casino entry paths that existed before this feature; confirm pass criteria unchanged except where this spec explicitly updates expectations.

**Acceptance Scenarios**:

1. **Given** a headless instance at the fixed headless layout size already defined for Supervisor, **When** the operator captures a screenshot, **Then** capture succeeds with the same dimensional semantics as before this feature (current view, documented width and height).
2. **Given** headless automation entry checks that succeeded on the reference stand-in path before optimization, **When** those checks run again after the lightweight profile is applied, **Then** readiness outcomes match pre-change pass/fail (no new failures solely due to resource tuning).
3. **Given** an optimization would disable a capability required for a supported game, **When** Supervisor applies the default lightweight profile, **Then** that capability remains enabled for that profile (compatibility overrides win over maximum savings).

---

### User Story 3 - Optional memory limits and status warnings (Priority: P1)

An operator uses `supervisor status` to decide when to stop idle instances or whether the host can accept another `start`. By default, instances have **no** configured memory limit: the MEMORY column shows current usage only and the NOTE column is empty. When they pass `--memory-limit` (and optionally `--threshold`) on `start`, MEMORY shows **`{current}/{limit}`** and NOTE stays empty until aggregated memory reaches the warning line, then NOTE shows a threshold-exceeded message. Alerts are informational in v1—no automatic stop, restart, or `start` refusal.

**Why this priority**: Clarified product focus is instance memory and limits; constitution mandates resource monitoring; operators tune limits per run before future automatic restart behavior.

**Independent Test**: Start one instance without memory flags (MEMORY current-only, NOTE empty). Start a second with `--memory-limit` and `--threshold`, confirm MEMORY uses `{current}/{limit}`, drive memory above the warning line, confirm NOTE shows the threshold message while the instance stays `running`. Run `status` on a mixed fleet and confirm formatting applies per row.

**Acceptance Scenarios**:

1. **Given** `supervisor start` without `--memory-limit`, **When** the instance is `running`, **Then** `status` MEMORY shows current aggregated memory only (not `current/limit`) and NOTE is empty.
2. **Given** `supervisor start --memory-limit <size>` where `<size>` is valid (for example `512MiB` or `512M`), **When** the instance is `running`, **Then** MEMORY displays `{current-memory-use}/{memory-limit}` with both sides in **MiB** (same precision rules, e.g. one decimal and `MiB` suffix), and NOTE is empty while aggregated memory is below the warning line.
3. **Given** an instance started with `--memory-limit` and `--threshold <percent>`, **When** aggregated memory is strictly below `<percent>`% of the parsed limit, **Then** NOTE is empty.
4. **Given** the same instance when aggregated memory is at or above the warning line, **When** the operator runs `status`, **Then** NOTE shows a fixed threshold-exceeded message (documented in help), MEMORY still shows `{current}/{limit}`, and the instance remains `running` until operator `stop` or crash—no auto-stop in v1.
5. **Given** two concurrent instances, only one started with `--memory-limit`, **When** the operator runs `supervisor status`, **Then** the limited row uses `current/limit` in MEMORY when running; the other row shows MEMORY without a limit suffix; NOTE is empty on the unconfigured row unless it has its own warning state (it cannot, without a limit).
6. **Given** an instance in `starting` with `--memory-limit` configured, **When** status refreshes, **Then** MEMORY is `unavailable` or shows `unavailable/{limit-in-MiB}` consistently for all rows with a limit; NOTE is empty while metrics are unavailable.
7. **Given** the operator runs `start` with `--threshold` but without `--memory-limit`, **When** `start` is invoked, **Then** Supervisor exits non-zero with a clear usage error and does not register an instance.
8. **Given** the operator runs `start` with `--memory-limit` set to an unparseable or non-positive size string (including decimal `MB`/`GB`), **When** `start` is invoked, **Then** Supervisor exits non-zero with a clear usage error citing invalid memory limit syntax and does not register an instance.
9. **Given** `512M` and `512MiB` limits, **When** both are started on separate instances, **Then** both configure the same 512 MiB maximum and MEMORY denominators match.

---

### User Story 4 - Headed debugging stays usable (Priority: P3)

An operator sometimes starts a headed instance to watch behavior. They accept modest savings where safe but MUST retain a visible window and debugging ergonomics; aggressive headless-only optimizations MUST NOT apply in ways that break headed mode.

**Why this priority**: Headed runs are fewer but critical for diagnosis; scope is headless-first per assumptions.

**Independent Test**: Start without `--headless`, confirm visible window, registry `headless` false, and no regression in headed start integration tests.

**Acceptance Scenarios**:

1. **Given** `supervisor start` without `--headless`, **When** the instance is `running`, **Then** a visible browser window is shown and lifecycle commands behave as today.
2. **Given** headed and headless instances on one host, **When** both are running, **Then** headless rows show larger relative savings than headed rows where optimizations are headless-specific.
3. **Given** `supervisor start --no-lightweight` without `--headless`, **When** the instance is `running`, **Then** a visible window is shown and **no** 013 lightweight extras are applied (legacy headed allocator behavior for this feature).
4. **Given** `supervisor start` without `--no-lightweight` and without `--headless`, **When** the instance is `running`, **Then** at most **headed-safe** lightweight extras from the feature plan apply; headless-only bundle flags MUST NOT be present.

---

### User Story 5 - Opt out of lightweight profile (Priority: P2)

An operator debugging game failures or comparing memory behavior needs to start a browser **without** the 013 lightweight extras. They use **`--no-lightweight`** on `start` for headed or headless runs; the choice is recorded for that instance until `stop`.

**Why this priority**: Reliability debugging must not require a separate binary or config file; same flag works for headed and headless.

**Independent Test**: Start headless with and without `--no-lightweight`; allocator tests (or integration checks) prove the lightweight bundle is present only when the flag is omitted on headless. Repeat headed with `--no-lightweight` vs default.

**Acceptance Scenarios**:

1. **Given** `start --help`, **When** the operator reads lightweight options, **Then** it documents `--no-lightweight`, defaults for headed vs headless, and independence from `--memory-limit`.
2. **Given** `supervisor start --headless --no-lightweight`, **When** the worker opens Chrome, **Then** the headless lightweight bundle from the feature plan is **not** applied.
3. **Given** `supervisor start --no-lightweight` (headed), **When** the instance is `running`, **Then** no 013 lightweight extras are applied.

---

### Edge Cases

- Host at capacity: `start` still fails clearly with no phantom registry row when the browser cannot launch; lightweight profile must not mask launch failures.
- Instance owner crash with Chrome still running: reconciliation and orphan cleanup behave as today; optimizations do not skip process termination.
- Mixed fleet (headed, headless, with and without session files): each instance gets the profile appropriate to its mode; stopping one does not affect others.
- Long-running automation with periodic network activity: memory may spike during heavy pages; success criteria compare idle blank-page baseline and documented steady-state probes; warning markers may appear during legitimate peaks without triggering auto-stop in v1.
- Instance above its configured warning line (`threshold`% of `--memory-limit`) for a sustained period: NOTE remains populated; operator must intervene manually in v1; automatic restart when over limit is out of scope and planned as a separate future feature.
- Instance at or above 100% of its configured `--memory-limit`: MEMORY may show current above limit (for example `600.0 MiB/512.0 MiB`); NOTE shows threshold message when warning line is crossed; no auto-stop in v1; future restart spec may treat at-cap differently.
- `start` with `--memory-limit` only (no `--threshold`): warning uses default 100% of the configured maximum (warn when aggregated memory is at or above the full limit).
- Mixed fleet: some rows with `current/limit` MEMORY, some with current-only; NOTE empty unless that row’s warning line is crossed.
- **NOTE** column present on every status row (one-shot and follow); empty string when no message applies.
- Ambiguous or unsupported `--memory-limit` suffixes (for example bare numbers with no unit when documentation requires a suffix): `start` fails with usage error; no registry row.
- Equivalent limits with different spellings (for example `512M` vs `512MiB`) MUST parse to the same configured maximum when both forms are supported.
- Screenshot or capture errors: unrelated capture failures still surface clearly; lightweight profile must not remove capture capability.
- Operator runs many parallel starts: distinct IDs and profiles per instance; no shared leakage of cookies or storage across profiles.
- Game vendor updates that need canvas, fonts, or background timers: compatibility guardrails documented in the plan must list which capabilities stay enabled even if they cost memory.
- Baseline drift across hosts: acceptance uses a documented reference measurement procedure; absolute MiB may vary by host but relative improvement thresholds apply.
- `--memory-limit 512MB` (decimal megabyte suffix): rejected at `start` with usage error; operators must use `MiB`/`M` or `GiB`/`G`.
- Fleet mix: instances with and without `--no-lightweight` on one host; each worker uses the profile stored for that instance ID.
- `--no-lightweight` with `--memory-limit`: memory policy applies; lightweight skip does not disable limits or NOTE logic.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Supervisor MUST apply the **lightweight browser launch profile** by default on **`--headless` starts** when `--no-lightweight` is omitted. Headed starts without `--no-lightweight` MUST apply at most **headed-safe** lightweight extras from the feature plan; headless-only bundle flags MUST NOT apply to headed runs. When `--no-lightweight` is set, Supervisor MUST NOT apply any 013 lightweight extras for that instance (headed or headless). Memory flags `--memory-limit` / `--threshold` are independent of lightweight profile selection.
- **FR-002**: The lightweight profile MUST prioritize headless instances for **SC-001**: baseline and savings claims use default **`start --headless`** (lightweight **on**). Headless starts with `--no-lightweight` are out of scope for SC-001 measurement. Headed starts MUST NOT adopt headless-only restrictions that remove the visible window or break headed integration tests.
- **FR-018**: `supervisor start` MUST accept `--no-lightweight`. When present, the instance MUST be started with lightweight profile **disabled** per session 2026-11-23. Supervisor MUST persist whether lightweight profile is enabled for that instance (for example `lightweight: true|false` on the registry row) so the worker applies the same choice at browser open. Default: **headless → lightweight enabled**; **headed → headed-safe tier only** unless `--no-lightweight` (then none).
- **FR-003**: The lightweight profile MUST NOT remove capabilities required for explicitly supported casino automations and documented stand-in entry paths; where a saving conflicts with a required capability, the capability MUST be kept and the conflict MUST be recorded in the feature plan as a compatibility guardrail.
- **FR-004**: Per-instance isolation MUST remain unchanged: one dedicated browser profile and process tree per instance; optimizations MUST NOT merge or share browsers between instances.
- **FR-005**: `supervisor status` MUST include a **NOTE** column on every row (empty when no message applies). MEMORY MUST continue to reflect per-instance aggregated memory for the owner and that instance’s browser process tree only (CPU reporting unchanged from prior specs). All memory quantities in MEMORY MUST be expressed in **mebibytes (MiB)** with the same display convention: one decimal, a space, then `MiB` (e.g. `245.3 MiB`; limited rows `245.3 MiB/512.0 MiB`). When the instance has no configured `--memory-limit`, MEMORY shows current usage only. When `--memory-limit` is configured, MEMORY MUST use `{current-mib}/{limit-mib}` with that spacing. While `starting`, current memory is `unavailable` (denominator may still show the configured limit, e.g. `unavailable/512.0 MiB`). Refresh and concurrency behavior from prior specs MUST NOT regress except for this column contract.
- **FR-011**: `supervisor start` MUST accept an optional `--memory-limit` argument as a **suffixed binary size string** that sets the configured maximum in **mebibytes**. Parsing rules MUST be documented in `start --help` and MUST accept `M` or `MiB` as mebibytes and `G` or `GiB` as gibibytes (1024 MiB per GiB). Decimal-suffixed **MB** and **GB** MUST be rejected. Invalid, non-positive, or bare unsuffixed values MUST fail `start` with a clear usage error and no registry row. The parsed limit MUST be compared to the same aggregated RSS basis displayed as MiB in MEMORY. When omitted, the instance has no configured memory maximum and no memory warning logic applies.
- **FR-017**: Baseline measurement, warning-line arithmetic, and integration assertions for memory MUST use MiB consistently; documentation MUST state that Supervisor memory figures are mebibytes, not decimal megabytes.
- **FR-012**: `supervisor start` MUST accept an optional `--threshold` argument: a percentage (1–100) of the instance’s configured `--memory-limit` at which `status` populates NOTE with the threshold-exceeded message. `--threshold` MUST NOT be accepted without `--memory-limit`; invalid combinations MUST fail `start` with a clear usage error and no registry row.
- **FR-013**: When `--memory-limit` is set without `--threshold`, Supervisor MUST treat the warning line as 100% of the configured maximum (warn when aggregated memory is at or above the full limit).
- **FR-014**: For each instance with a configured `--memory-limit`, Supervisor MUST persist the limit and effective threshold percentage on the registry row for that instance so `status` can evaluate warnings across refreshes until `stop`.
- **FR-015**: When a `running` instance’s aggregated memory is at or above its effective warning line (threshold% × memory-limit), `status` MUST set NOTE to a fixed threshold-exceeded message documented in `status --help`; when below the warning line, NOTE MUST be empty. The instance MUST remain `running` and MUST NOT be stopped or restarted automatically in v1. The configured maximum is not hard-enforced in v1 (current may exceed limit in MEMORY; NOTE reflects threshold state).
- **FR-016**: `start` MUST NOT be refused solely because other instances are in a memory warning state or above their configured limits, unless the host cannot launch a browser for an existing documented reason (unchanged start-failure rules).
- **FR-006**: Start, stop, status, screenshot, logging, and registry semantics defined in earlier Supervisor specs MUST remain satisfied unless this spec explicitly supersedes a narrower behavior. This spec supersedes prior **status** table shape for MEMORY and adds NOTE as defined in FR-005. Viewport size for headless is unchanged.
- **FR-007**: The feature MUST include a documented baseline measurement method (idle headless instance on blank page, duration, sample count) and post-change verification using the same method so operators and reviewers can reproduce savings claims.
- **FR-008**: Default automated tests MUST run without a live casino site and MUST include checks that headless instances still start, appear in status with memory when running, stop cleanly, include an automated **lightweight-profile regression** assertion for default `start --headless` (allocator includes adopted flags) and a contrasting check that `start --headless --no-lightweight` does **not** include the headless lightweight bundle (FR-018), verify starts without memory flags show MEMORY without a limit suffix and empty NOTE, verify NOTE column exists on all rows, verify `--threshold` without `--memory-limit` fails usage validation, verify invalid `--memory-limit` strings (including `MB`/`GB`) fail usage validation, verify `512M` and `512MiB` on separate starts yield the same limit denominator and MiB `current/limit` formatting, verify `start` succeeds while another instance is in memory warning state (FR-016), verify five concurrent headless blank starts succeed when the host can launch browsers (SC-005), and verify NOTE shows the threshold message when aggregated memory is driven above the warning line in a controlled test scenario without skip.
- **FR-009**: Operator-facing help for `start` MUST document `--no-lightweight`, default lightweight behavior for headed vs headless, `--memory-limit` binary suffix grammar (`M`/`MiB`, `G`/`GiB`, rejection of `MB`/`GB`), `--threshold`, default 100% when limit set alone, and that all memory is in **MiB**; `status` help MUST document MEMORY MiB `current/limit` formatting, the NOTE column, the threshold-exceeded message text, and when NOTE is empty.
- **FR-010**: If a particular optimization causes start failure on a supported environment, Supervisor MUST fail `start` with a clear message and MUST NOT leave a registry row for that failed attempt, consistent with existing start failure rules.

### Key Entities

- **Lightweight profile**: The named set of browser launch choices Supervisor applies at instance creation to reduce memory and background work while honoring compatibility guardrails; **headless full bundle** by default, **headed-safe** subset only when headed; skippable via `--no-lightweight`.
- **Compatibility guardrail**: A documented rule that forbids a specific optimization when a supported automation or probe requires the corresponding browser capability.
- **Resource snapshot**: One `status` row: ID, state, entry, CPU%, MEMORY (current only or `current/limit`), NOTE (optional message), aggregating only that instance’s processes for the current side of MEMORY.
- **Instance memory policy** (optional): Per-instance settings set at `start`: configured maximum (`--memory-limit`) and warning percentage (`--threshold`); absent unless operator passes `--memory-limit`.
- **Warning line**: Aggregated memory level equal to `(threshold ÷ 100) × memory-limit` for that instance; at or above this line triggers the `status` memory warning in v1.
- **Threshold NOTE message**: Fixed operator-facing text in the NOTE column when aggregated memory is at or above the warning line; empty otherwise.
- **Baseline measurement**: A repeatable procedure and recorded median idle memory for pre-change Supervisor on a reference host, used to judge optimization (SC-001); independent of optional per-instance limits.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: On the documented baseline procedure, median idle memory (MiB) per headless instance on `about:blank` after the change is at least 20% lower than the recorded pre-change median on the same reference host (same instance count, same measurement window). Verification is recorded in the feature **Baseline Record** (research/plan); it is not required to gate the default CI run unless the repository later adds a documented reference-host job.
- **SC-002**: Operator documentation describes `--no-lightweight`, optional `--memory-limit` and `--threshold`, MEMORY `current/limit` format, and NOTE threshold message; default integration tests cover lightweight on/off, no-limit starts, invalid flag combination, `current/limit` MEMORY when limited, and NOTE populated when above the warning line.
- **SC-003**: 100% of default integration tests for headless start, status, stop, screenshot, and registry lifecycle pass without requiring a live casino site.
- **SC-004**: 100% of documented stand-in or integration scenarios that validated supported game entry and iframe readiness before this feature still pass after the lightweight profile ships, with no new failures attributable solely to resource tuning.
- **SC-005**: An operator running five concurrent headless blank instances on the reference host completes start for all five without artificial cap errors when the host could launch five instances before the change (no reduction in achievable concurrent count attributable to optimization).
- **SC-006**: Within one refresh cycle of `status`, stopped optimized instances disappear from the list. For a single default headless instance on the reference host, `status` MEMORY (MiB) after optimization SHOULD be **observably lower** than the **Baseline Record** pre-change median for the same procedure (same as SC-001 comparison); validated manually via [quickstart.md](./quickstart.md) §8 / task T029—not a default CI numeric gate.

## Assumptions

- Primary optimization target is headless automation instances with lightweight **on** by default; operators may use `--no-lightweight` on headed or headless runs. Headed instances without the flag receive only headed-safe lightweight extras defined in the feature plan.
- The existing fixed headless layout dimensions from spec 012 remain in force; this feature does not change viewport width or height.
- Supported casino and game identifiers and CLI-only operator surface remain per project constitution; no web UI or alternate control plane.
- Chrome or Chromium is provided on the host (Linux/WSL2); absolute MiB will vary by binary version and host, but relative improvement thresholds in Success Criteria apply.
- All operator-facing memory figures, limits, and comparisons use **mebibytes (MiB)**; shorthand `M`/`G` on `--memory-limit` means MiB/GiB, not decimal MB/GB.
- Some vendor embeds require graphics, canvas, fonts, or background network behavior; the plan phase will enumerate guardrails rather than maximizing savings at any functional cost.
- Per-game memory policies and fleet-wide default limits in config files are out of scope for v1; only per-`start` optional flags apply.
- **Automatic restart** (or any automatic remediation) when memory exceeds the configured maximum or warning line is **out of scope for v1**; this spec delivers optimization, optional limit flags, and `status` warnings only. A follow-on feature will define restart policy, timing, and operator impact (including behavior at 100% of `--memory-limit`).
- Primary success metric for this feature is **memory**; CPU may improve collaterally but is not a gating success criterion in v1.
- Secrets, cookies, and session files continue to be supplied at runtime only; lightweight tuning must not log credentials.
- Baseline capture occurs during planning/implementation on the same repository version line immediately before applying optimization changes, stored in the feature plan or research artifact for auditability.

## Amendment — formerly `specs/014-optimizing-browsers-2`

- **Formerly**: `specs/014-optimizing-browsers-2`
- **Folded**: 2026-12-01

### Feature Specification: Further Chrome RAM Reduction (Phase 2)

**Feature Branch**: `013-optimizing-browsers`

**Created**: 2026-11-23

**Status**: Draft

**Input**: User description: "After specs/013-optimizing-browsers spec was implemented, still the resources taken by the instances are too much. We should add more flags to Chrome to reduce the RAM usage as much as we can." (slug: optimizing-browsers-2)

#### User Scenarios & Testing *(mandatory)*

##### User Story 1 - Lower idle RAM beyond spec 013 (Priority: P1)

An operator runs headless supervised instances on Linux or WSL2. After spec **013**, default `start --headless` already applies a lightweight Chrome profile, but a single idle instance on `about:blank` can still report on the order of **1 GiB** aggregated MEMORY in `status`. They need a **second wave** of Chrome launch choices that further reduces typical idle and steady-state **memory (MiB)** without turning off monitoring or breaking supported automations.

**Why this priority**: Host cost and fleet density remain the top operator pain; 013 was necessary but insufficient for their hardware budget.

**Independent Test**: On a reference host, compare median idle MEMORY (MiB) for one headless instance using the **013** profile versus the **014** profile using the same measurement procedure as spec 013. Default integration start/status/stop with `--headless` still pass without a live casino site.

**Acceptance Scenarios**:

1. **Given** `supervisor start --headless` with no opt-out flags, **When** the instance is `running` on `about:blank` after five minutes idle, **Then** aggregated MEMORY in `status` is materially lower than the documented **013 post-change** median on the same host (Success Criteria).
2. **Given** an instance started with the 014 profile, **When** the operator leaves it idle for five minutes, **Then** memory does not show runaway growth attributable solely to the new launch choices.
3. **Given** default integration tests for headless start, status, and stop, **When** the suite runs without a live casino site, **Then** all such tests pass with no new failures attributable to phase-2 flags.
4. **Given** `supervisor start --headless --no-lightweight`, **When** the instance is `running`, **Then** **neither** 013 **nor** 014 lightweight extras are applied (behavior unchanged from 013 for opt-out).

---

##### User Story 2 - Automations stay reliable (Priority: P1)

The operator still runs iframe-heavy casino automations (for example OneWin Aviator stand-in paths). Phase-2 flags MUST NOT trade away capabilities required for supported games. Any candidate flag that conflicts with canvas, WebGL, fonts, or Spribe background behavior remains **off**, with the conflict recorded in the feature plan.

**Why this priority**: Constitution and 013 guardrails still apply; additional savings are worthless if entry or readiness regress.

**Independent Test**: Re-run documented stand-in and integration scenarios that passed after 013 (headless viewport, screenshot, OneWin/Aviator stand-in suite). No new failures solely due to phase-2 tuning.

**Acceptance Scenarios**:

1. **Given** headless instance at the fixed layout size from spec 012, **When** screenshot is requested, **Then** capture succeeds with the same dimensional semantics as after 013.
2. **Given** stand-in paths that validated game entry and iframe readiness after 013, **When** they run with the 014 profile, **Then** outcomes match pre-014 pass/fail (no new failures attributable only to RAM flags).
3. **Given** a proposed flag would disable a capability required for a supported game, **When** Supervisor applies the default 014 headless profile, **Then** that flag is **not** present (compatibility overrides maximum savings).

---

##### User Story 3 - Operator visibility unchanged (Priority: P2)

The operator continues to use `status`, optional `--memory-limit` / `--threshold`, NOTE, and MiB display exactly as defined in **013**. Phase-2 changes affect **how much** RAM Chrome uses, not **how limits are enforced** (soft warnings only in v1).

**Why this priority**: Avoid scope creep into hard enforcement or new CLI surface unless needed.

**Independent Test**: Start with `--memory-limit 600MiB`; observe MEMORY `current/limit` and NOTE when over threshold; instance remains `running`.

**Acceptance Scenarios**:

1. **Given** `start --headless --memory-limit 512MiB`, **When** aggregated memory exceeds the warning line, **Then** NOTE shows the threshold message and the instance stays `running` (same as 013).
2. **Given** any instance started with 014 profile, **When** `status` is run, **Then** MEMORY is still expressed in MiB with the same column layout as 013 (including NOTE).

---

##### User Story 4 - Documented adopt/reject matrix (Priority: P2)

An operator or reviewer needs to see **which additional Chrome flags** were considered, which were adopted in the default headless profile, and which remain rejected (with reasons), so expectations about “600 MiB limit” vs “actual RSS” stay clear: limits **warn**; flags **reduce** typical use where safe.

**Why this priority**: Reduces confusion between `--memory-limit` policy and launch-time optimization.

**Independent Test**: Feature plan or research lists every new flag with adopt/reject and links to idle RAM measurement results.

**Acceptance Scenarios**:

1. **Given** the feature ships, **When** an operator reads operator-facing docs for this change, **Then** they can distinguish **status memory warnings** from **Chrome launch optimization** and see that decimal MB/GB are not used for limits.
2. **Given** a flag is rejected for game compatibility, **When** the operator inspects the plan artifact, **Then** the rejection reason is stated (for example WebGL, SwiftShader, Spribe background fetches).

---

##### Edge Cases

- Operator expected `--memory-limit` to **cap** Chrome near 600 MiB: v1 still only **warns** in `status`; phase-2 flags **lower typical RSS** but do not guarantee staying under an arbitrary limit (document clearly).
- Chrome version on host differs from reference: relative improvement vs 013 matters more than absolute MiB.
- `start --no-lightweight`: no 014 flags; measurement comparisons for SC-001 use **default** headless **without** `--no-lightweight`.
- Mix of instances: some started before upgrade (013 only in registry) until stopped; new starts get 014 profile.
- Flag combination causes start failure: `start` fails clearly with no registry row (same as 013).
- Long-running pages with heavy media: idle blank-page wins may not apply; stand-in steady-state probes included in plan.
- WSL2 vs bare Linux: baseline recorded per host; CI does not gate absolute MiB.
- Rejected candidates from 013 (for example `disable-gpu`, `disable-software-rasterizer`) remain out of scope for adoption unless a future spec amends guardrails with measured proof.

#### Requirements *(mandatory)*

##### Functional Requirements

- **FR-001**: Supervisor MUST extend the **default headless lightweight launch profile** (spec 013 full tier) with **phase-2 Chrome launch choices** chosen to reduce aggregated idle memory (MiB) as far as compatibility guardrails allow. Headed and `--no-lightweight` behavior MUST remain as in 013 (no additional 014 flags on those paths).
- **FR-002**: Phase-2 choices MUST be documented in a feature **adopt/reject matrix** (plan/research). Each adopted flag MUST map to an expected memory or process-behavior rationale; each rejected flag MUST cite a guardrail (game entry, WebGL, canvas, fonts, background networking, or prior 013 rejection).
- **FR-003**: Phase-2 MUST NOT remove capabilities required for explicitly supported casino automations and documented stand-in entry paths; where a saving conflicts with a required capability, the capability MUST be kept.
- **FR-004**: Per-instance isolation, `status` MEMORY/NOTE semantics, `--memory-limit`, `--threshold`, `--no-lightweight`, and registry fields from **013** MUST remain satisfied unless this spec explicitly states otherwise (this spec does **not** add hard memory enforcement or automatic stop/restart).
- **FR-005**: Default automated tests MUST run without a live casino site and MUST include regression checks that phase-2 flags are present on default headless `start` and absent when `--no-lightweight`; existing 013 integration coverage for memory flags, NOTE, and lightweight tiers MUST NOT regress.
- **FR-006**: The feature MUST define a **013-vs-014 baseline procedure** (same idle headless `about:blank` method as 013) and record median idle MiB for both profiles on a reference host for audit (manual gate acceptable; same policy as SC-001 in 013).
- **FR-007**: Operator-facing help or release notes MUST clarify that `--memory-limit` sets a **warning policy** in `status`, not a hard cap on Chrome RSS, and that phase-2 flags aim to reduce typical usage.
- **FR-008**: If a phase-2 flag causes `start` failure on a supported environment, Supervisor MUST fail `start` with a clear message and MUST NOT leave a registry row for that attempt.

##### Key Entities

- **013 lightweight profile**: Default headless bundle from spec 013 (baseline for comparison).
- **Phase-2 profile**: Additional launch choices appended to 013 headless full tier only.
- **Compatibility guardrail**: Same concept as 013; phase-2 MUST not violate existing guardrails without spec amendment.
- **Baseline record (014)**: 013 median and 014 median idle MiB on the same host, same procedure.

#### Success Criteria *(mandatory)*

##### Measurable Outcomes

- **SC-001**: On the documented procedure, median idle MEMORY (MiB) per headless instance on `about:blank` with the **014** default profile is at least **15% lower** than the median for the **013** profile on the **same reference host** (same sample window). Recorded in the feature baseline artifact; not required to gate default CI unless a documented reference job is added later.
- **SC-002**: 100% of default integration tests for headless start, status, stop, screenshot, and registry lifecycle pass without a live casino site (constitution).
- **SC-003**: 100% of documented stand-in or integration scenarios that passed after **013** still pass with the **014** profile, with no new failures attributable solely to phase-2 flags.
- **SC-004**: Operator documentation lists phase-2 adopted and rejected flags and explains the difference between MEMORY limits (warnings) and launch optimization (typical RSS).
- **SC-005**: An operator can still run at least as many concurrent headless blank instances on the reference host as with 013 (no artificial reduction in achievable concurrent count attributable to phase-2 flags).

#### Assumptions

- Spec **013** is implemented on the branch before **014** work begins; comparison baselines use 013 as the “before” profile for RAM measurements.
- Primary target is **headless** fleet automation; headed remains 013 headed-safe tier only.
- Chrome/Chromium is provided on the host; absolute MiB varies by binary version.
- Memory figures remain **mebibytes (MiB)** end-to-end per 013.
- Some operator-requested flags from the original RAM backlog remain **permanently rejected** unless this feature’s research proves safe stand-in results (for example GPU/software rasterizer disables with SwiftShader WebGL).
- Hard cgroups, OOM kill, or automatic restart when over `--memory-limit` are **out of scope** (deferred features).
- A follow-on may tighten V8 heap or renderer limits further if SC-001 is not met with “safe” flags alone.

#### Dependencies

- **Spec 013**: Lightweight tiers, guardrails, `status` NOTE/MiB, `--memory-limit`, `--no-lightweight`.
- **Spec 012**: Headless viewport dimensions unchanged.
- **Constitution**: CLI-only operator surface; chromedp; default tests without live casino.

## Amendment — formerly `specs/015-optimizing-browsers-3`

- **Formerly**: `specs/015-optimizing-browsers-3`
- **Folded**: 2026-12-01

### Feature Specification: Aggressive Chrome RAM Reduction (Phase 3)

**Feature Branch**: `013-optimizing-browsers`

**Created**: 2026-11-23

**Status**: Draft

**Input**: User description: "Still the RAM usage is too high. Let's add the following flags to the lightweight profile. They may work: `--disable-gpu`, `--disable-webgl`, `--disable-3d-apis`, `--js-flags=--max-old-space-size=128 --expose-gc --optimize-for-size --flush-bytecode --gc-global`, `--process-per-site`, `--disable-application-cache`, `--v8-cache-options=none`, `--single-process`, `--memory-pressure-off`, `--disable-background-networking`" (slug: optimizing-browsers-3)

#### User Scenarios & Testing *(mandatory)*

##### User Story 1 - Evaluate and adopt safe RAM flags (Priority: P1)

An operator runs headless supervised instances on Linux or WSL2. After specs **013** and **014**, default `start --headless` still reports on the order of **1 GiB** aggregated idle MEMORY on `about:blank`. They propose a **third wave** of Chrome launch choices (the operator list above) to cut RAM further.

**Why this priority**: 014 did not meet the idle RAM improvement target on the reference host; the operator wants to try more aggressive options.

**Independent Test**: Document an adopt/reject matrix for **each** proposed flag; apply only adopted flags to the default headless lightweight profile; compare median idle MEMORY (MiB) to the documented **014** baseline using the same measurement procedure.

**Acceptance Scenarios**:

1. **Given** the operator flag list, **When** the feature is planned, **Then** every listed flag has a recorded **adopt**, **reject**, or **already present** decision with a testable reason.
2. **Given** `supervisor start --headless` with no opt-out, **When** the instance is `running`, **Then** only flags marked **adopt** appear on the default headless lightweight profile (no duplicate switches for flags already in 013/014).
3. **Given** a proposed flag conflicts with supported casino automation or established compatibility policy (for example disabling capabilities required for canvas/WebGL/iframe games, or re-enabling background networking suppression that breaks Spribe bootstrap), **When** the default profile is built, **Then** that flag is **reject**ed and **not** present on default `start --headless`.
4. **Given** `supervisor start --headless --no-lightweight`, **When** the instance is `running`, **Then** **no** phase-3 lightweight extras are applied (same as 013/014 for opt-out).

---

##### User Story 2 - Automations must not regress (Priority: P1)

Supported casino stand-in and integration flows (for example OneWin Aviator paths) must keep passing when only **adopt**ed phase-3 flags are enabled.

**Why this priority**: Aggressive GPU/WebGL/process flags can silently break games; savings are worthless if entry fails.

**Independent Test**: Re-run documented stand-in and headless integration suites after each adopted flag group; fail the feature if a regression is attributable solely to phase-3 tuning.

**Acceptance Scenarios**:

1. **Given** a flag would set **disable-webgl** or **disable-3d-apis** while games require canvas/WebGL, **When** evaluating the operator list, **Then** that flag is **reject**ed unless stand-in proof shows equivalent game readiness (default: **reject**).
2. **Given** a flag would enable **disable-background-networking** on headless, **When** evaluating against Spribe/iframe compatibility policy, **Then** that flag is **reject**ed on the default headless profile.
3. **Given** phase-3 adoptions are merged, **When** stand-in tests run, **Then** pass/fail matches the pre-phase-3 baseline for failures not attributable to environment drift.

---

##### User Story 3 - Operator visibility unchanged (Priority: P2)

`status`, NOTE, `--memory-limit`, `--threshold`, MiB display, and `--no-lightweight` behavior remain as defined in **013**; phase-3 only changes launch tuning on the default lightweight path.

**Independent Test**: Existing memory/status integration tests pass without change to CLI contracts.

**Acceptance Scenarios**:

1. **Given** any instance with phase-3 profile, **When** `status` runs, **Then** MEMORY and NOTE columns behave as in 013/014.
2. **Given** `start --headless --memory-limit 512MiB`, **When** usage exceeds the warning line, **Then** NOTE shows the threshold message and the instance stays `running` (soft warning only).

---

##### User Story 4 - Transparent outcomes when RAM does not drop (Priority: P2)

If aggressive flags are rejected or idle RAM does not improve, the operator can read **what was tried**, **what shipped**, and **why** idle MEMORY may still read ~1 GiB.

**Why this priority**: 014 already showed idle `about:blank` RSS may not move with safe flags alone; phase-3 must not repeat confusion between flags and `--memory-limit`.

**Independent Test**: Plan/research artifacts list operator proposals, final profile deltas, and baseline comparison vs 014.

**Acceptance Scenarios**:

1. **Given** SC-001 is not met after phase-3, **When** the operator reads feature docs, **Then** they see measured medians and which proposals were rejected for compatibility.
2. **Given** a flag is **already present** in 013/014 (for example process-per-site, disable-application-cache, v8-cache-options=none), **When** documented, **Then** it is marked **skip (duplicate)** not added again.

---

##### Edge Cases

- Operator list includes **contradictory** pairs (for example current product enables WebGL for games while proposals disable WebGL/GPU): compatibility policy wins; conflicting proposals are **reject**ed.
- **single-process** and aggressive V8 bundles may improve RSS briefly but destabilize iframes or Chrome on WSL2: default **reject** unless stand-ins and idle measurement both pass.
- Flags already in the lightweight profile must not be duplicated on the command line.
- Chrome version drift changes absolute MiB; improvement is judged on the **same host** vs **014** median.
- Partial adoption (only **memory-pressure-off** or tighter **js-flags** without the full operator bundle) is acceptable if the bundle fails stand-ins.

#### Requirements *(mandatory)*

##### Functional Requirements

- **FR-001**: Supervisor MUST evaluate the operator’s phase-3 flag list against the current **013 + 014** default headless lightweight profile and publish an adopt/reject/**already present** matrix before implementation.
- **FR-002**: Only flags marked **adopt** in that matrix MAY be added to the default headless lightweight launch profile; headed and `--no-lightweight` paths MUST remain as in 013/014.
- **FR-003**: Flags that conflict with supported casino automation, documented Spribe/iframe compatibility policy, or prior **reject** decisions (for example headless must not suppress background networking required for config bootstrap) MUST NOT appear on the default headless profile.
- **FR-004**: Proposals that disable GPU, WebGL, or 3D APIs MUST NOT ship on the default profile unless stand-in tests prove supported games still enter and reach readiness; absent proof, they MUST be **reject**ed.
- **FR-005**: Proposals for **single-process** or the full aggressive **js-flags** bundle (expose-gc, optimize-for-size, flush-bytecode, gc-global) MUST be **reject**ed on the default profile unless a later spec explicitly opts into experimental instability risk after measured proof.
- **FR-006**: The feature MUST record a **014-vs-phase-3** idle MEMORY baseline on a reference host (same procedure as 013/014) and set **`sc001_pass`** for whether median idle MiB improved by at least **15%** vs the documented **014** median.
- **FR-007**: Per-instance isolation, `status` semantics, registry fields, and existing CLI from **013** MUST remain satisfied; this spec does not add hard memory enforcement or automatic stop/restart.
- **FR-008**: Default automated tests MUST continue to pass without a live casino site; stand-in suites MUST be re-run after any adoption batch.

##### Key Entities

- **014 baseline profile**: Current default headless lightweight bundle (comparison “before” for phase 3).
- **Operator phase-3 proposals**: The user-supplied Chrome switch list in the feature input.
- **Adopt/reject matrix**: Per-flag decision with rationale and links to stand-in/baseline results.
- **Baseline record (015)**: 014 median and phase-3 median idle MiB on the same host.

#### Success Criteria *(mandatory)*

##### Measurable Outcomes

- **SC-001**: On the documented idle procedure, median aggregated MEMORY (MiB) on `about:blank` with the **phase-3** default profile is at least **15% lower** than the documented **014** median on the **same reference host**, **or** the matrix documents that all remaining operator proposals were **reject**ed for compatibility and measured idle RSS did not improve (outcome recorded in the baseline artifact).
- **SC-002**: 100% of default integration tests for headless start, status, stop, and screenshot pass without a live casino site.
- **SC-003**: 100% of documented OneWin/Aviator stand-in scenarios that passed under **014** still pass with the **adopt**ed phase-3 profile only.
- **SC-004**: Operator-facing documentation lists each proposed flag with adopt/reject/**already present** and explains that `--memory-limit` remains a warning policy, not an RSS cap.

#### Assumptions

- Specs **013** and **014** are implemented; comparison baselines use **014** as the immediate “before” profile for RAM measurements.
- Several operator proposals are **already present** in 013/014 (`process-per-site`, `disable-application-cache`, `v8-cache-options=none`); phase 3 treats them as duplicates, not new work.
- Current headless product policy **enables WebGL with a software renderer path** for casino canvas games; proposals to disable GPU/WebGL/3D APIs are assumed **incompatible** until stand-ins prove otherwise.
- Headless must **not** enable Puppeteer-style **disable-background-networking** (compatibility with Spribe iframe config) unless a future spec amends that policy with measured proof.
- **`memory-pressure-off`** is net-new and may be adopted if stand-ins and baseline support it; it is the primary candidate not already in 014 among safe switches.
- Tighter V8 heap (for example **128 MiB**) may be tried only in controlled steps after stand-ins; the full operator **js-flags** bundle remains high risk.
- Hard cgroups or process-level RSS caps are **out of scope** (deferred).

#### Dependencies

- **Spec 014**: Phase-2 profile and baseline record.
- **Spec 013**: Lightweight tiers, `--no-lightweight`, memory `status` semantics.
- **Spec 012**: Headless viewport dimensions.
- **Compatibility policy**: Prior bug assessment for headless networking/canvas/fonts (`try-limit-of-app-config-exceeded`).
- **Constitution**: CLI-only operator surface; default tests without live casino.

## Amendment — formerly `specs/016-optimizing-browsers-experimental`

- **Formerly**: `specs/016-optimizing-browsers-experimental`
- **Folded**: 2026-12-01

### Feature Specification: Aggressive RAM Experiment (Default Headless)

**Feature Branch**: `013-optimizing-browsers`

**Created**: 2026-11-24

**Status**: Draft

**Input**: User description: "Previous specification rejected some flags due concerns about game's performance. In this spec we're going to implement them as a experiment to see if they work as expected: to reduce the RAM usage." (slug: optimizing-browsers-experimental)

**Experiment flag set** (default `start --headless` only; **not** on `--no-lightweight`):

- `--disable-gpu`
- `--disable-webgl`
- `--disable-3d-apis`
- `--disable-software-rasterizer`
- `--single-process` — **omit** when the reference Chrome cannot reach `running` with it (recorded in research; Google Chrome 157 exits during startup). The other five switches stay required.
- `--js-flags=--max-old-space-size=128 --expose-gc --optimize-for-size --flush-bytecode --gc-global`

Flags from earlier specs that are **not** part of this experiment include `disable-background-networking` (headless unset policy unchanged).

**Operator constraints**:

- No new experimental CLI flag.
- **`--no-lightweight`** MUST NOT apply any Chrome switches whose purpose is RAM or performance tuning (including the experiment flag set).

#### User Scenarios & Testing *(mandatory)*

##### User Story 1 - Default headless tries rejected RAM flags (Priority: P1)

An operator on Linux or WSL2 wants to test **previously rejected** Chrome launch choices from spec **015** on the usual `supervisor start --headless` path (lightweight default on). They compare MEMORY in `status` against a recorded **pre-016 / 015** baseline on the same host and accept possible game-compatibility risk on that default path.

**Why this priority**: No extra flag; the experiment answers whether aggressive switches help RAM on the path operators already use for headless.

**Independent Test**: Start default headless before and after the feature; confirm post-change default includes the experiment flag set and that `--no-lightweight` does not.

**Acceptance Scenarios**:

1. **Given** `supervisor start --headless` with **no** `--no-lightweight`, **When** the instance is `running`, **Then** the **experiment flag set** above is present on the Chrome command line, except `--single-process` when research records that this Chrome cannot start with it (with plan-defined override order for conflicts with **015**, such as `enable-webgl` vs `disable-webgl`).
2. **Given** `supervisor start --headless --no-lightweight`, **When** the instance is `running`, **Then** **no** 013/014/015 lightweight RAM tiers and **no** experiment flag set and **no** other RAM/performance optimization flags are applied—only headless baseline, casino/iframe tuning, and chromedp defaults documented at plan time.
3. **Given** a **headed** start with `--no-lightweight`, **When** the instance is `running`, **Then** behavior matches **013** (no headed-safe lightweight extras; no RAM/performance optimization flags from this spec).
4. **Given** any instance, **When** `status` runs, **Then** lightweight on/off uses **existing** registry semantics only (no new experimental markers).

---

##### User Story 2 - Measure whether RAM actually drops (Priority: P1)

The operator records whether the new default headless profile reduces idle aggregated MEMORY (MiB) compared to the **015** median on the same host, using the same sampling procedure as specs **013–015**.

**Why this priority**: The experiment exists to answer whether rejected flags help RAM.

**Independent Test**: Run idle measurement on default headless after change vs documented **median_015_mib**; optionally measure headless `--no-lightweight` as a **non-tuned control** (not expected to be lower RAM from optimization flags).

**Acceptance Scenarios**:

1. **Given** default headless on a reference host after ship, **When** idle measurement completes, **Then** **median_016_default_mib** and comparison to **median_015_mib** are recorded.
2. **Given** default median is **not** lower than 015 by at least **10%**, **When** the feature closes, **Then** documentation records the outcome; rollback to **015-only** default profile is planned as a follow-up task if stand-ins fail or RAM does not improve.

---

##### User Story 3 - Game and stand-in compatibility is measured, not assumed (Priority: P1)

Stand-in flows (for example OneWin Aviator) run on **default** `start --headless` after the experiment flag set ships on default headless. Failures are recorded; games are not claimed supported on the new default unless stand-ins pass.

**Why this priority**: **015** rejected these flags for compatibility; changing the default is high risk.

**Independent Test**: Stand-in suite on default headless post-change vs **015** reference pass rate.

**Acceptance Scenarios**:

1. **Given** default headless after change, **When** stand-in tests run, **Then** pass/fail is recorded.
2. **Given** stand-ins fail attributable to aggressive flags, **When** the feature closes, **Then** help and plan artifacts describe rollback to **015** profile on default headless (follow-up implementation).
3. **Given** `start --headless --no-lightweight`, **When** stand-ins run, **Then** results are optional control data; **`--no-lightweight` is not required to pass** for feature completeness.

---

##### User Story 4 - `--no-lightweight` remains a performance-neutral opt-out (Priority: P1)

Operators use `--no-lightweight` to skip **all** RAM/performance Chrome tuning and run a minimal profile—for example to debug Spribe issues or compare against a tuned default.

**Why this priority**: Mixing aggressive RAM flags with `--no-lightweight` contradicts the flag’s meaning (“skip lightweight extras”) and confuses baselines.

**Independent Test**: Allocator regression tests show headless and headed `--no-lightweight` omit 013/014/015 **and** the experiment flag set and any other performance-only switches defined in plan.

**Acceptance Scenarios**:

1. **Given** headless `--no-lightweight`, **When** Chrome args are inspected, **Then** none of the experiment flag set switches from **FR-003** appear, and none of the 013/014/015 performance switches appear.
2. **Given** help for `start`, **When** an operator reads it, **Then** `--no-lightweight` is described as skipping **all** lightweight and RAM-tuning flags, not enabling aggressive RAM.

---

##### Edge Cases

- Aggressive default may **disable WebGL** while **015** enabled it: plan defines override order; stand-ins are the gate.
- Experiment disables WebGL/GPU while **015** enabled WebGL + SwiftShader: stand-ins are the gate; plan documents final argv.
- **`single-process`** instability: omitted on default headless when the reference Chrome cannot start with it; **`--no-lightweight` stays without it**.
- Experiment does **not** add `disable-background-networking`; Spribe/iframe unset policy from prior specs remains on all headless paths.
- Operator runs default headless and headless `--no-lightweight` side by side: distinct MEMORY; no-lightweight is not a “faster” tuning arm.
- Chrome rejects a switch: baseline records effective argv.

#### Requirements *(mandatory)*

##### Functional Requirements

- **FR-001**: **`supervisor start --headless --no-lightweight`** MUST NOT apply **any** Chrome flag whose documented purpose is RAM reduction or performance tuning, including: the **013/014/015** lightweight tiers, the **experiment flag set** (**FR-003**), and any future performance-only slices unless a later spec explicitly amends this rule.
- **FR-002**: **`supervisor start` with `--no-lightweight` (headed or headless)** MUST behave as a **performance-neutral** opt-out: minimal applicable chromedp/supervisor flags only, with headless Spribe-safe unset overrides unchanged from pre-016 behavior.
- **FR-003**: **`supervisor start --headless`** without `--no-lightweight` (default lightweight on) MUST apply the experiment flag set from the feature Input: `disable-gpu`, `disable-webgl`, `disable-3d-apis`, `disable-software-rasterizer`, one `js-flags` value `--max-old-space-size=128 --expose-gc --optimize-for-size --flush-bytecode --gc-global`, and `single-process` **unless** research records that the reference Chrome cannot reach `running` with `single-process` (then that switch is omitted and the other five remain). Plan MUST define how these merge with remaining **013/014/015** lightweight switches without duplicate keys and how conflicting switches (for example prior `enable-webgl` / `use-angle=swiftshader` or phase-2 `js-flags=320`) are resolved so the experiment values win.
- **FR-004**: Supervisor MUST NOT add a new CLI flag, environment toggle, or registry field for “experimental mode.”
- **FR-005**: `status`, NOTE, `--memory-limit`, and `--threshold` semantics from **013** remain; only Chrome launch tuning changes on default headless per **FR-003**.
- **FR-006**: Record **median_015_mib** (pre-016 reference) and **median_016_default_mib** (post-change default headless) using the **013–015** idle procedure; optionally record headless `--no-lightweight` as **control** with label `performance_flags=none`.
- **FR-007**: Stand-in suite on **default** `start --headless` before feature close.
- **FR-008**: `start --help` MUST state: default headless uses aggressive RAM switches (compatibility risk); **`--no-lightweight` skips all RAM/performance tuning**; `--memory-limit` is NOTE-only.

##### Key Entities

- **015 baseline profile**: Pre-016 default headless lightweight; RAM comparison reference.
- **Experiment flag set**: The Input switches on **default headless only** (`single-process` omitted when research records a startup failure); excludes `disable-background-networking`.
- **No-lightweight profile**: Performance-neutral; `lightweight=false`; no RAM tuning flags.
- **Baseline record (016)**: `median_015_mib`, `median_016_default_mib`, optional control median for `--no-lightweight`, stand-in results.

#### Success Criteria *(mandatory)*

##### Measurable Outcomes

- **SC-001**: Headless `--no-lightweight` argv contains **zero** switches from the experiment flag set and **zero** 013/014/015 performance switches.
- **SC-002**: Default `start --headless` includes the experiment flag set from Input without a new CLI flag, omitting `single-process` only when research records that the reference Chrome cannot start with it.
- **SC-003**: Baseline artifact compares 015 vs post-change default idle medians.
- **SC-004**: Stand-in results on default headless are recorded.
- **SC-005**: Default integration tests for **non-game** headless flows pass, or failures are documented with rollback plan.
- **SC-006**: Help text matches **FR-001** and **FR-008**.

#### Assumptions

- **015** shipped as-is is the “before” reference until **016** lands.
- Default headless may regress games; rollback spec/task is acceptable if stand-ins fail.
- Headed starts are unchanged except **`--no-lightweight`** clarity in help (**FR-002**).
- Hard RSS caps remain out of scope.

#### Dependencies

- **Spec 015**: Reject matrix and before baseline.
- **Specs 013–014**: Defines what counts as “lightweight RAM tiers” excluded from `--no-lightweight`.
- **Bug `try-limit-of-app-config-exceeded`**: Experiment does not add `disable-background-networking`; headless unset policy unchanged.
- **Constitution**: CLI surface; default tests without live casino.

## Amendment — formerly `specs/017-optimizing-browsers-4`

- **Formerly**: `specs/017-optimizing-browsers-4`
- **Folded**: 2026-12-01

### Feature Specification: Headless Shell and Performance Flags (Phase 4)

**Feature Branch**: `013-optimizing-browsers`

**Created**: 2026-11-24

**Status**: Draft

**Input**: User description: "@specs/013-optimizing-browsers/spec.md was successful, help me to implement these flags too @chrome-performance-flags.txt. Also let's try to install `chrome-headless-shell` into the project to use it by default." (slug: optimizing-browsers-4). Additional: "the browser profile shouldn't be kept, that file can grow as the automation is executing."

**Operator performance flag proposals** (evaluate each for adopt / reject / already present on the **015** default headless lightweight profile; apply only **adopt** on default `start --headless`):

- `disable-gpu-compositing`
- `disable-gpu-rasterization`
- `disable-accelerated-2d-canvas`
- `disable-accelerated-video-decode`
- `disable-component-update`
- Additional `disable-features` entries: `OnDeviceModel`, `PaintHolding`, `AudioServiceOutOfProcess` (merge with existing casino/feature disables without contradicting supported games)
- `no-sandbox`
- `no-zygote`
- `single-process`
- (Duplicates against **013–015** such as `disable-crash-reporter`, `disable-breakpad`, `media-cache-size=1`, `disable-application-cache`, `renderer-process-limit=1`, `process-per-site` are **already present** candidates—not re-added)

Proposals that remain **forbidden by policy** unless a spec amends with measured proof:

- `disable-background-networking` on headless (Spribe / iframe bootstrap policy from prior specs)

**Headless browser selection (operator constraint)**:

- `supervisor start --headless` MUST launch only the project **chrome-headless-shell** binary.
- The `CHROME_PATH` environment variable MUST NOT be used on headless starts to select full Chrome, Chromium, or any binary other than **chrome-headless-shell** (ignore `CHROME_PATH` on headless, or treat a set `CHROME_PATH` as an error if it is not the headless-shell artifact—plan chooses UX; headless never falls back to PATH discovery of full Chrome).

**Ephemeral browser profile (operator constraint)**:

- Each instance MUST use a **fresh, dedicated** on-disk user-data profile only for the life of that run. The profile MUST NOT be retained, reused, or archived after the instance stops, crashes, or fails to start.
- While automation is `running`, Chrome may still write cache and storage under that profile; Supervisor MUST treat that directory as **disposable** and remove it when the run ends so disk use does not accumulate across sessions.

#### User Scenarios & Testing *(mandatory)*

##### User Story 1 - Adopt safe performance flags on the 015 baseline (Priority: P1)

An operator on Linux or WSL2 runs default headless after spec **015** shipped (`memory-pressure-off` and the 013/014 tiers without the **016** aggressive GPU/WebGL experiment). Idle MEMORY is still high (~1.1 GiB class on the reference host). They want the switches listed in `chrome-performance-flags.txt` evaluated and merged using the same adopt/reject discipline as **015**.

**Why this priority**: Extends a profile that already passed stand-ins; avoids repeating rejected networking and GPU kills without measurement.

**Independent Test**: Publish a per-flag matrix; default headless includes only **adopt** flags on top of the **015** profile; compare idle median MiB to the documented **015** median on the same host.

**Acceptance Scenarios**:

1. **Given** the operator list in this spec Input, **When** planning completes, **Then** every listed switch has **adopt**, **reject**, or **already present** with a testable reason.
2. **Given** `supervisor start --headless` with no opt-out, **When** the instance is `running`, **Then** only **adopt** flags from the list appear (no duplicates; forbidden switches absent).
3. **Given** a proposal conflicts with casino automation policy (background networking suppression, disabling capabilities required for canvas/WebGL games, or **015**/**016** documented rejects), **When** the default profile is built, **Then** that proposal is **reject**ed.
4. **Given** `supervisor start --headless --no-lightweight`, **When** the instance is `running`, **Then** no phase-4 performance extras and no 013/014/015 lightweight RAM tiers apply (unchanged **013** opt-out).

---

##### User Story 2 - Default headless uses project chrome-headless-shell (Priority: P1)

The operator wants headless automations to start using **chrome-headless-shell** supplied with the project, without manually installing full Chrome for headless-only hosts. Full browser remains available for **headed** runs only (`CHROME_PATH` may still apply there per prior specs).

**Why this priority**: Headless shell is a smaller process footprint and matches the headless-only automation path.

**Independent Test**: Fresh checkout provisions the headless shell artifact; every headless `start` launches that binary even if `CHROME_PATH` points at full Chrome.

**Acceptance Scenarios**:

1. **Given** the project bundle step completed on a supported platform, **When** the operator runs `supervisor start --headless`, **Then** the running instance uses **chrome-headless-shell** from the project (not the system full Chrome).
2. **Given** a headed `supervisor start`, **When** the instance is `running`, **Then** the full Chrome/Chromium discovery path is used (headless shell is not forced on headed starts; `CHROME_PATH` behavior for headed is unchanged from pre-017 specs).
3. **Given** `CHROME_PATH` points at full Chrome (or any non-headless-shell binary), **When** the operator runs `supervisor start --headless`, **Then** Supervisor still launches **chrome-headless-shell** from the project and does not use `CHROME_PATH` to pick that other binary.
4. **Given** the headless shell bundle is missing or the platform is unsupported, **When** headless `start` runs, **Then** the operator sees a clear error with provisioning steps; headless MUST NOT silently fall back to full Chrome via `CHROME_PATH` or PATH.

---

##### User Story 3 - Games and stand-ins keep working (Priority: P1)

Supported casino stand-ins (for example OneWin Aviator) must pass on the **adopt**ed phase-4 profile and on **chrome-headless-shell** before the feature closes.

**Why this priority**: Performance and shell swaps can break iframe games even when idle RAM improves.

**Independent Test**: Re-run documented stand-in suite and default headless integration tests after adoptions and after switching default headless binary.

**Acceptance Scenarios**:

1. **Given** phase-4 flags and headless shell are active on default headless, **When** stand-in tests run, **Then** results are recorded and match or exceed the **015** reference pass rate for failures not attributable to environment drift.
2. **Given** `single-process`, `no-zygote`, or `no-sandbox` would ship on the default profile, **When** stand-ins or startup smoke fail, **Then** those switches are **reject**ed for default headless (partial adoption allowed).
3. **Given** a flag regresses stand-ins, **When** the matrix is updated, **Then** that flag is **reject**ed even if idle RAM improves.

---

##### User Story 4 - Ephemeral browser profile (Priority: P1)

An operator runs long casino automations. Chrome’s user-data profile on disk can grow during execution (cache, IndexedDB, service data), wasting disk and sometimes contributing to memory pressure. They want Supervisor **not to keep** profile directories after a run and not to reuse profiles across instances.

**Why this priority**: Unbounded profile growth undermines RAM tuning goals and clutters the data directory.

**Independent Test**: Start headless, let automation run, `stop` the instance; verify the instance profile path no longer exists. Repeat starts get new profile paths. Orphan/crash paths still trigger cleanup per existing lifecycle specs.

**Acceptance Scenarios**:

1. **Given** a new `supervisor start --headless`, **When** the instance reaches `running`, **Then** it uses a newly created profile directory unique to that instance ID (no reuse of a prior instance’s profile).
2. **Given** a `running` instance, **When** the operator runs `supervisor stop <id>` and the worker exits, **Then** that instance’s profile directory is removed from disk.
3. **Given** a worker crash, failed start rollback, or reconcile of a dead instance, **When** cleanup runs, **Then** the associated profile directory is removed and does not remain under the supervisor data layout.
4. **Given** ten sequential start/stop cycles on the same host, **When** no instances are `running`, **Then** no orphaned profile directories from those instances remain (only active runs may have a profile on disk).

---

##### User Story 5 - Transparent RAM outcome (Priority: P2)

If idle MEMORY does not drop, the operator can read what was tried, what shipped on the **015** baseline, and why.

**Why this priority**: **015** and **016** already showed idle `about:blank` may not move with tuning alone.

**Independent Test**: Baseline artifact records **015** vs phase-4 median on the same procedure; docs list the matrix and headless-shell version.

**Acceptance Scenarios**:

1. **Given** phase-4 completes, **When** the operator reads feature docs, **Then** they see **median_015_mib**, **median_017_mib**, and **adopt/reject** outcomes.
2. **Given** SC-001 is not met, **When** docs are published, **Then** they state that remaining proposals were rejected or ineffective without implying `--memory-limit` caps RSS.

---

##### Edge Cases

- **016 experimental** GPU/WebGL disables may still be on tree: phase 4 **replaces** default headless tuning with **015 + adopt** list; overlapping **016** experiment flags are removed from default headless unless the matrix explicitly readopts them with stand-in proof.
- Headless shell version skew vs full Chrome on the same host: pin versions in the bundle step; record in baseline.
- `no-sandbox` weakens isolation: default **reject** for operator-facing default profile unless plan documents a constrained dev-only exception (not default).
- `single-process` / `no-zygote` caused startup failures on reference Chrome in **016**: default **reject** until smoke and stand-ins pass on headless shell.
- Duplicate `media-cache-size` or feature-list entries in the operator file: dedupe on argv.
- WSL2 without sandbox support: failures surface at preflight with actionable message.
- Operator sets `CHROME_PATH` for headed debugging: headless starts MUST ignore it for binary selection (document in help/docs).
- Games requiring GPU features headless shell lacks: stand-ins **reject** related flags or block shell default until proof exists.
- Long automation sessions: in-run profile growth is expected; **stop** and worker teardown MUST still delete the profile so only **running** instances may have profile data on disk.
- Operator inspects data directory while instances run: profile size may grow; after **stop**, that subdirectory MUST be gone.

#### Requirements *(mandatory)*

##### Functional Requirements

- **FR-001**: Supervisor MUST evaluate every switch in this spec’s operator performance list against the **015** default headless lightweight profile and publish an adopt/reject/**already present** matrix before implementation.
- **FR-002**: Only **adopt** switches MAY be added on default `supervisor start --headless` (lightweight on); headed and `--no-lightweight` paths MUST stay performance-neutral per **013** (no phase-4 RAM extras on opt-out).
- **FR-003**: `disable-background-networking=true` MUST NOT appear on the default headless profile; headless unset/bootstrap policy from prior specs remains.
- **FR-004**: Proposals for `no-sandbox`, `single-process`, and `no-zygote` MUST default to **reject** on the operator-facing default profile until stand-in and startup smoke on **chrome-headless-shell** pass; security-sensitive `no-sandbox` MUST NOT ship on default without an explicit spec amendment for production use.
- **FR-005**: The project MUST include a repeatable way to obtain **chrome-headless-shell** for supported developer platforms (bundle, download script, or documented install step checked into the repo) with a pinned version recorded in feature artifacts.
- **FR-006**: Headless launches MUST use only the project **chrome-headless-shell** (provisioned per **FR-005**); headed launches MUST NOT use headless shell by default.
- **FR-007**: On `supervisor start --headless`, Supervisor MUST NOT use `CHROME_PATH` to select full Chrome, Chromium, or any binary other than **chrome-headless-shell**. On headed starts, `CHROME_PATH` and PATH discovery behavior remain as in specs **001** and **013** (full browser only).
- **FR-008**: Record **median_015_mib** (reference) and **median_017_mib** (post-change default headless) using the **013–015** idle procedure (30s warmup, 150 samples); optionally record headless `--no-lightweight` as control labeled `performance_flags=none`.
- **FR-009**: Stand-in suite on default headless MUST run before feature close; results recorded in the baseline artifact.
- **FR-010**: `status`, NOTE, `--memory-limit`, `--threshold`, and registry semantics from **013** MUST remain unchanged; this spec changes launch binary selection and Chrome tuning only.
- **FR-011**: Default headless profile MUST remove **016 experimental** GPU/WebGL/js bundle overrides from the default lightweight path unless the adopt matrix explicitly reintroduces an equivalent switch with stand-in proof.
- **FR-012**: Each instance MUST be assigned a **new** browser user-data profile directory at `start`; profiles MUST NOT be shared across instance IDs or reused after `stop`.
- **FR-013**: Supervisor MUST delete the instance profile directory on normal `stop`, worker shutdown, failed-start rollback, and orphan reconcile paths (headed and headless) so profile data is **not kept** after the run ends.
- **FR-014**: Phase-4 launch tuning (adopted performance flags plus **015** baseline) MUST include measures that limit unnecessary on-disk profile growth **during** automation where compatible with stand-ins (for example cache and application-cache policy already in lightweight tiers); plan documents any additional Chrome switches adopted for this purpose.

##### Key Entities

- **015 baseline profile**: Shipped default headless lightweight after spec **015** (RAM comparison reference).
- **Operator performance proposals**: Switches from `chrome-performance-flags.txt` and this spec Input.
- **Adopt/reject matrix (017)**: Per-switch decision with rationale and test links.
- **Headless shell bundle**: Project-local **chrome-headless-shell** binary (or platform-specific artifact) and version pin.
- **Baseline record (017)**: Medians, stand-in pass/fail, headless-shell version, effective argv notes.
- **Ephemeral instance profile**: Per-instance user-data directory; exists only while the instance is starting, running, or stopping; removed after teardown.

#### Success Criteria *(mandatory)*

##### Measurable Outcomes

- **SC-001**: On the documented idle procedure, median aggregated MEMORY (MiB) with the phase-4 default profile is at least **10% lower** than the documented **015** median on the **same reference host**, **or** the matrix and baseline artifact record that remaining proposals were **reject**ed or ineffective (measured outcome documented).
- **SC-002**: **100%** of headless starts use **chrome-headless-shell** from the project, including when `CHROME_PATH` is set to a full Chrome binary in the same shell session.
- **SC-003**: **100%** of documented OneWin/Aviator stand-in scenarios that passed under **015** still pass with phase-4 adoptions and default headless shell (or failing switches are **reject**ed and documented).
- **SC-004**: **100%** of default integration tests for headless start, status, stop, and screenshot pass without a live casino site.
- **SC-005**: Operator-facing documentation lists each proposed performance switch with adopt/reject/**already present**, headless-shell provisioning steps, and explicit rule that headless ignores `CHROME_PATH` for full-Chrome selection (`CHROME_PATH` remains for headed only).
- **SC-006**: **100%** of integration scenarios that start and then `stop` an instance leave **no** profile directory for that instance ID under the supervisor profiles layout after cleanup completes.
- **SC-007**: In a documented test of **N** consecutive start/stop cycles (plan defines **N**, minimum 5) with no instances left `running`, **zero** leftover profile directories from those instance IDs remain on disk.

#### Operator amendments (shipped 2026-11-24)

After initial **017** implement, the operator re-shipped the **016** experimental slice on default headless lightweight, plus explicit **`disable-breakpad`**, **`single-process`**, **`no-zygote`**, and **`no-sandbox`**, while keeping **`disable-background-networking=false`**. This amends the original **FR-011** revert for branch **013-optimizing-browsers**. Canonical argv: [contracts/shipped-lightweight-argv-amendment.md](./contracts/shipped-lightweight-argv-amendment.md).

#### Assumptions

- Spec **015** remains the RAM comparison reference; default shipped argv may combine **015** tiers, **017** phase-4, and **016** experiment per operator amendment above.
- Operators develop on Linux or WSL2; bundle step targets those platforms first (other platforms may document manual install).
- **chrome-headless-shell** is distributed under Google Chrome terms; the project documents license and download source without committing proprietary blobs unless policy allows (plan chooses vendor dir vs script-only).
- Several operator proposals are already on **013–015** profiles; phase 4 treats duplicates as **already present**.
- Headed casino debugging may still require full Chrome with WebGL (`CHROME_PATH` applies to headed only); headless always uses **chrome-headless-shell**, never full Chrome via env override.
- Hard RSS caps and automatic stop/restart remain **out of scope**.
- Session cookies and in-run state live in the ephemeral profile until `stop`; persistence across runs is **out of scope** (operators restart sessions via session files as today).

#### Dependencies

- **Spec 015**: Adopt/reject methodology and shipped default profile reference.
- **Specs 013–014**: Lightweight tiers and `--no-lightweight` semantics.
- **Spec 016** (if merged): Experimental slice must not contradict **FR-011** without matrix proof.
- **Compatibility policy**: Bug `try-limit-of-app-config-exceeded` (headless networking/canvas).
- **Constitution**: CLI operator surface; default tests without live casino; chromedp browser control.
- **Specs 001 / stop & worker lifecycle**: Existing stop and worker cleanup behavior; phase 4 makes ephemeral profiles an explicit operator requirement and validates it in tests (**FR-012**, **FR-013**).
