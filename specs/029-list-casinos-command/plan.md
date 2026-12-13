# Implementation Plan: List Supported Casinos and Games Command

**Branch**: `029-list-casinos-command` | **Date**: 2026-12-12 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/029-list-casinos-command/spec.md`

## Summary

Add a read-only, offline top-level CLI command `supervisor casinos` that lists every registered casino and its available games as a deterministic plain-text tree (`<casino>` followed by ` - <game>` lines, with no child lines when a casino has zero runnable games yet). Refactor `internal/casino/catalog.go` so `Lookup` and a new `List()` helper read from one authoritative catalog slice (with `Casino.AvailableGames()` returning sorted unique game identifiers for zero, one, or multiple games), add `internal/cli/casinos.go` with `newCasinosCmd()` and pure formatter `FormatCasinos()`, wire it into `internal/cli/root.go`, and cover all behavior in fast default unit and CLI integration tests (`go test ./...`).

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, module `github.com/cloudpayout/supervisor`)  
**Primary Dependencies**: `github.com/spf13/cobra` v1.10.2 (existing dependency; zero new dependencies)  
**Storage**: N/A — strictly read-only, compiled-in catalog (`internal/casino/catalog.go`); zero reads/writes to `instances.json`, `XDG_STATE_HOME`, or `XDG_DATA_HOME`  
**Testing**: Default fast suite (`go test ./...`) covering `tests/unit` and non-browser `tests/integration` tests; no browser-launching (`//go:build slow`) tests needed because the command never launches Chrome or contacts network hosts  
**Target Platform**: Linux and WSL2  
**Project Type**: CLI (`cmd/supervisor` + `internal/*`)  
**Performance Goals**: Complete well under 1 second (in-memory catalog lookup + stdout write completes in milliseconds)  
**Constraints**: Offline-only, zero filesystem writes, zero browser/Chrome requirement, zero network requests; lowercase ASCII `a-z` identifiers only (Constitution Principle V); invalid arguments/flags exit `2` with empty stdout and stderr diagnostics via existing `isUsageError` handling in `internal/cli/root.go`  
**Scale/Scope**: Small, focused addition touching 2 existing production files (`internal/casino/catalog.go`, `internal/cli/root.go`), 1 new production file (`internal/cli/casinos.go`), 1 updated unit test (`tests/unit/catalog_test.go`), 1 updated root help test (`tests/integration/root_help_test.go`), and 2 new fast test files (`tests/unit/casinos_format_test.go`, `tests/integration/casinos_test.go`)

### Design Choices (Folded — No Separate `research.md` Needed)

- **Single authoritative catalog slice**: Replace the `switch` in `internal/casino/catalog.go` with a package-level `catalog` slice queried by both `Lookup(id string)` and `List() []Casino`. `List()` returns a sorted defensive copy so `supervisor casinos` and `supervisor start` / `session info` can never drift (`FR-007`).
- **Multi-game readiness without breaking callers**: Keep `Casino.Game string` for existing callers (`StartURL`, `session_info.go`, `game_scores.go`, `catalog_test.go`), add optional `Games []string`, and provide `(c Casino) AvailableGames() []string` which returns deduplicated, non-empty game IDs from `c.Game` and `c.Games` sorted ascending (`FR-004`, `FR-005`).
- **Pure formatting helper**: Export `FormatCasinos(casinos []casino.Casino) string` in `internal/cli/casinos.go` (mirroring `FormatSessionInfo` in `internal/cli/session_info.go`) so empty-catalog fallback (`FR-012`), multi-game sorting (`FR-004`), zero-game rendering (`FR-005`), and deterministic ordering (`FR-003`) are directly unit-testable without mutating package globals.
- **Usage error reuse**: `cobra.NoArgs` plus Cobra flag parsing already feed into `isUsageError` in `internal/cli/root.go` (exit `2`, empty stdout, error + usage on stderr), satisfying `FR-009` without duplicating error-routing logic.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Spec Before Implementation**: PASS — [spec.md](spec.md) specifies all operator-visible behavior, edge cases, and clarifications before planning/tasks/code.
- **II. CLI as the Operator Interface**: PASS — Exposed exclusively via top-level CLI command `supervisor casinos` and CLI help (`--help`).
- **III. Multiple Browser Instances**: PASS — Read-only catalog query; does not interfere with isolated `chromedp` browser instances.
- **IV. Supervisor Owns the Run**: PASS — Does not start, alter, or stop any run or touch the instance registry.
- **V. Named Casinos and Games Only**: PASS — Lists only registered lowercase ASCII (`a-z`) casino and game identifiers; supports casinos with zero runnable games (`brazino`); never exposes hostnames or URLs as identifiers.
- **Technical Constraints**: PASS — Go 1.27.1, module `github.com/cloudpayout/supervisor`, sequential feature directory `specs/029-list-casinos-command`, zero committed secrets, zero new dependencies.
- **Delivery Workflow & Artifact Rules (v1.4.0)**:
  - `research.md`: **Omitted per constitution** — no unresolved unknowns or competing architectural alternatives; straightforward design choices are folded into Technical Context above.
  - `data-model.md`: **Omitted per constitution** — no persistent entities, session schemas, or registry fields change.
  - `contracts/`: Included (1 file: [contracts/cli-casinos.md](contracts/cli-casinos.md)) — defines the new `supervisor casinos` operator CLI interface.
  - `quickstart.md`: **Omitted per constitution** — default fast tests (`go test ./...`) prove the entire feature offline.
  - Verification gate: Default fast suite `go test ./...` runs all unit and CLI integration tests without launching browsers or hitting live hosts.

*Post-Design Re-check*: All gates PASS with zero violations or exceptions.

## Project Structure

### Documentation (this feature)

```text
specs/029-list-casinos-command/
├── spec.md                       # Feature specification
├── plan.md                       # This file (/speckit-plan output)
├── contracts/
│   └── cli-casinos.md            # Phase 1 operator CLI interface contract
├── checklists/
│   └── requirements.md           # Spec quality checklist
└── tasks.md                      # Phase 2 output (/speckit-tasks — not created here)
```

*(Note: `research.md`, `data-model.md`, and `quickstart.md` are intentionally omitted per Constitution v1.4.0.)*

### Source Code (repository root)

```text
internal/
├── casino/
│   └── catalog.go                # Authoritative catalog slice, List(), Casino.Games & AvailableGames()
└── cli/
    ├── casinos.go                # newCasinosCmd() and FormatCasinos() tree formatter
    └── root.go                   # Register newCasinosCmd() on root command

tests/
├── unit/
│   ├── catalog_test.go           # Extend with List(), AvailableGames(), identifier & single-source-of-truth checks
│   └── casinos_format_test.go    # Unit tests for FormatCasinos (current catalog, multi-game, empty, sorting, plain text)
└── integration/
    ├── casinos_test.go           # Fast CLI tests: tree output, determinism, offline/no-write/no-browser, registry untouched, help, usage errors
    └── root_help_test.go         # Assert "casinos" appears in root help
```

**Structure Decision**: Reuse the existing Go single-module CLI layout (`internal/casino`, `internal/cli`, `tests/unit`, `tests/integration`) with no new packages or external dependencies.

## Verification Strategy

Default fast verification (`go test ./...`):
- Runs all unit tests in `tests/unit/` (catalog single source of truth, `List()`, `AvailableGames()`, `FormatCasinos()` tree formatting including zero-game, multi-game, unsorted input, and empty catalog).
- Runs all fast CLI integration tests in `tests/integration/` (`TestCasinosCommand*`, `TestRootHelpNoCompletion`) against the compiled `supervisor` binary in isolated environments with no state directory, no Chrome binary, and pre-existing registry files to verify exact stdout/stderr, exit codes (`0` and `2`), determinism, zero filesystem writes, and help text.
- No browser-launching (`-tags slow`) tests are required for this offline catalog command.

## Complexity Tracking

No constitution violations or extra complexity to justify.
