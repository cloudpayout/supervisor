# Feature Specification: List Supported Casinos and Games Command

**Feature Branch**: `029-list-casinos-command`

**Created**: 2026-12-12

**Status**: Draft

**Input**: User description: "a new command to list all casinos and the games available. `supervisor casinos`"

## Clarifications

### Session 2026-12-12

- Q: How should casinos and their available games be formatted? → A: Plain-text tree under each casino identifier, with each available game on its own indented line (` - <game>`).
- Q: Should the tree display registered lowercase identifiers or capitalized display names? → A: Lowercase identifiers matching Supervisor's catalog and session files (for example `onewin` with ` - aviator`).
- Q: How should a supported casino with zero available games (such as `brazino`) be rendered in the tree? → A: Show only the casino line with no child lines beneath it.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - List all supported casinos and their available games (Priority: P1)

An operator wants to check which casinos Supervisor supports and which games are available on each casino before preparing a session file or running `supervisor start`. They run `supervisor casinos` and immediately receive a clear, deterministic plain-text tree showing every registered casino identifier on its own line, with each available game listed on an indented bullet line (` - <game>`) beneath its casino. Casinos that are supported before any of their games are runnable appear as a casino line with no child lines beneath them.

**Why this priority**: Operators currently have no CLI command to inspect the supported casino and game catalog; they have to guess identifiers, consult documentation, or learn from `start` refusal errors. Listing all supported casinos and their available games is the core value of this feature.

**Independent Test**: Run `supervisor casinos` and verify that standard output displays every supported casino in alphabetical order (`brazino`, followed by `onewin` with ` - aviator` beneath it), standard error is empty, and the command exits successfully.

**Acceptance Scenarios**:

1. **Given** Supervisor's supported catalog contains `onewin` (with game `aviator`) and `brazino` (with no runnable games yet), **When** the operator runs `supervisor casinos`, **Then** the command exits successfully, leaves standard error empty, and writes the following plain-text tree to standard output in ascending alphabetical order by casino identifier:
   ```text
   brazino
   onewin
    - aviator
   ```
2. **Given** a supported casino in the catalog has multiple available games, **When** the operator runs `supervisor casinos`, **Then** that casino appears on its own line followed by one ` - <game>` line per available game, ordered in ascending alphabetical order by game identifier.
3. **Given** the operator runs `supervisor casinos` multiple times without changing the supported catalog, **When** each invocation completes, **Then** standard output is byte-for-byte identical across runs.

---

### User Story 2 - Run offline without browsers, sessions, or prior state (Priority: P2)

An operator on a fresh or restricted workstation—with no browser installed, no session files, no running instances, no state directory created yet, and no network connectivity—runs `supervisor casinos` to verify what Supervisor supports before setting up credentials or starting any automation.

**Why this priority**: Discovering supported casinos is a pre-flight lookup that operators often run before installing runtime prerequisites or creating sessions, and during active runs without wanting any side effects on live instances.

**Independent Test**: Run `supervisor casinos` in an isolated environment with no state directory, no browser executable, no session files, and no network access; verify it exits successfully with the full listing and creates no files or directories. Also run it while an instance registry exists and verify the registry is untouched.

**Acceptance Scenarios**:

1. **Given** no browser is installed, no state directory or instance registry exists, no session file is provided, and there is no network connectivity, **When** the operator runs `supervisor casinos`, **Then** the command exits successfully with the complete casino and game tree, creates no state files or directories on disk, launches no browser, and performs zero network requests.
2. **Given** an instance registry already exists with running or stopped instances, **When** the operator runs `supervisor casinos`, **Then** the command exits successfully with the catalog listing and leaves the instance registry and any running instances completely unchanged.

---

### User Story 3 - Discover usage via help and handle invalid invocations clearly (Priority: P3)

An operator explores Supervisor's help output to discover the `casinos` command and understand its tree output format, and receives a clear usage error if they pass unexpected arguments or unknown flags.

**Why this priority**: Consistent discoverability and predictable usage errors match the rest of Supervisor's CLI and prevent operator confusion when scripting or mistyping arguments.

**Independent Test**: Run root help (`supervisor --help`) and command help (`supervisor casinos --help`) to verify documentation; run `supervisor casinos` with an unexpected argument and with an unknown flag to verify the usage-error exit status, empty standard output, and diagnostic message on standard error.

**Acceptance Scenarios**:

1. **Given** Supervisor is installed, **When** the operator runs root help (`supervisor`, `supervisor help`, or `supervisor --help`), **Then** `casinos` appears in the available commands list with a concise summary.
2. **Given** Supervisor is installed, **When** the operator runs `supervisor casinos --help`, **Then** the help text explains that the command lists all supported casinos and their available games as a tree under each casino identifier (with no child lines when a casino has no available games yet), and indicates that no positional arguments are accepted.
3. **Given** the operator runs `supervisor casinos` with unexpected positional arguments (for example `supervisor casinos onewin`) or an unknown flag (for example `supervisor casinos --unknown`), **Then** the command exits with Supervisor's standard usage-error exit status, writes a clear error and usage message to standard error, and writes zero bytes to standard output.

---

### Edge Cases

- **Supported casino with zero available games**: A casino explicitly supported before any of its games can be run (currently `brazino`) MUST appear on its own line with no child lines beneath it—not omitted and without placeholder child bullets.
- **Supported casino with multiple available games**: Each available game for that casino MUST appear on its own ` - <game>` line immediately beneath its parent casino line, sorted in ascending alphabetical order.
- **Empty catalog**: If the supported catalog were ever empty (zero registered casinos), `supervisor casinos` MUST exit successfully and print a clear empty-state message (such as `No casinos are supported.`) instead of failing or printing empty output with no explanation.
- **Identifier formatting**: Every displayed casino identifier and game identifier MUST consist solely of lowercase ASCII letters (`a-z`); hostnames, URLs, mixed-case names, and display titles MUST NOT appear in the output.
- **Piped or redirected output**: When standard output is piped or redirected rather than attached to an interactive terminal, `supervisor casinos` MUST produce the exact same plain-text tree with no terminal escape codes or interactive prompts.
- **Single source of truth**: Every casino accepted by `supervisor start` MUST appear in `supervisor casinos`, and its displayed games MUST match the games Supervisor recognizes for that casino so the listing never drifts out of sync with supported automation behavior.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Supervisor MUST expose a top-level CLI command `supervisor casinos` that lists all explicitly supported casinos and the games available for each casino.
- **FR-002**: On success, `supervisor casinos` MUST write a plain-text tree to standard output where each supported casino appears on its own unindented line (`<casino>`) and each of its available games appears on an indented child line (` - <game>`), leaving standard error empty.
- **FR-003**: `supervisor casinos` MUST order casinos deterministically in ascending alphabetical order by casino identifier.
- **FR-004**: Beneath each casino line, `supervisor casinos` MUST list all available game identifiers for that casino on individual ` - <game>` lines in ascending alphabetical order.
- **FR-005**: When a supported casino has no available games yet (such as `brazino`), `supervisor casinos` MUST print only that casino's line with no child lines beneath it.
- **FR-006**: Every casino identifier and game identifier printed by `supervisor casinos` MUST follow Supervisor's naming rules (one or more lowercase ASCII letters `a-z`; never a URL, hostname, or mixed-case name).
- **FR-007**: `supervisor casinos` MUST read from the same authoritative catalog of supported casinos and games used by `start` and `session info` so newly registered casinos or games appear automatically without maintaining a duplicate list. For the currently supported catalog, output MUST list `brazino` (with no child lines) followed by `onewin` with child line ` - aviator`.
- **FR-008**: `supervisor casinos` MUST be strictly offline and read-only: it MUST NOT launch browsers, contact any network host, require a browser installation or session file, create or modify any state directory or instance registry file, or affect running instances.
- **FR-009**: `supervisor casinos` MUST accept no positional arguments and reject extra positional arguments or unknown flags with Supervisor's standard usage-error exit status, diagnostic text on standard error, and zero bytes on standard output.
- **FR-010**: Root help (`supervisor`, `supervisor help`, `supervisor --help`) MUST include `casinos` in the list of available commands, and `supervisor casinos --help` MUST document the command's purpose, tree output format (`<casino>` with ` - <game>` child lines, and no child lines when a casino has no available games), and that no arguments are accepted.
- **FR-011**: Output of `supervisor casinos` MUST remain plain text without terminal control sequences or interactive prompts regardless of whether standard output is an interactive terminal or piped/redirected.
- **FR-012**: If the supported catalog contains zero casinos, `supervisor casinos` MUST exit successfully and output a clear message stating that no casinos are supported.

### Key Entities

- **Supported Casino**: A casino explicitly registered in Supervisor's catalog, identified by a unique lowercase ASCII letter identifier (for example `onewin`, `brazino`) and associated with zero or more available games.
- **Available Game**: A game registered as runnable on a Supported Casino, identified by a lowercase ASCII letter identifier (for example `aviator`).
- **Casino Catalog Tree**: The deterministic, human-readable plain-text tree of all Supported Casinos and their nested Available Games printed by `supervisor casinos`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Operators can view every supported casino and its available games in one `supervisor casinos` command that completes in under 1 second on a standard workstation.
- **SC-002**: 100% of casinos registered in Supervisor's catalog appear in `supervisor casinos` output in deterministic alphabetical order as a tree with their accurate available games (and no child lines for casinos with zero runnable games), with 0% discrepancy against the casinos accepted by `supervisor start`.
- **SC-003**: 100% of test runs executed without a browser installation, session files, state directory, or network connectivity exit successfully with zero network requests and zero filesystem writes.
- **SC-004**: 100% of invalid invocations (extra positional arguments or unknown flags) exit with Supervisor's usage-error status, write zero bytes to standard output, and emit an actionable error message to standard error.
- **SC-005**: An operator reading root help and `supervisor casinos --help` can discover the command and understand its tree output format on the first read without consulting source code.

## Assumptions

- Plain-text tree output (`<casino>` followed by ` - <game>` lines) is the expected format for this initial version; structured machine-readable formats (such as JSON) and filtering options (such as filtering by casino or game name) are out of scope unless requested in a follow-up.
- Site URLs and game play URLs are intentionally omitted from `supervisor casinos` output so operators interact exclusively with registered lowercase identifiers rather than hosts or addresses.
- The currently registered catalog contains `onewin` (with `aviator`) and `brazino` (with no runnable games yet); the tree format accommodates future casinos having zero, one, or multiple available games without changing command usage.
- All automated verification for this feature runs offline without launching browsers or connecting to live casino hosts.
