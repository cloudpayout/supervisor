# Implementation Plan: Instance Activity States

**Branch**: `029-states` | **Date**: 2026-12-12 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/029-states/spec.md`

## Summary

Add operator-visible instance activity states (`waiting`, `careful`, `betting`, or `null`) to `supervisor session info <instance-id>` (amending feature **019** from four lines to five lines) for strategy-backed `onewin` / `aviator` runs (**027**). Derive `waiting` and `careful` deterministically via a pure method on `strategy.Program` (activating `careful` from the very first qualifying round of the firing bet event), hold `betting` in the worker strategy runner after a successful bet placement until the next completed round is observed, and persist transitions to a new `activity_state` field on `registry.Instance` only when the state changes. `careful` is purely observational in this version and `supervisor status` remains unchanged.

## Technical Context

**Language/Version**: Go 1.27.1 (per `go.mod`)  
**Primary Dependencies**: `github.com/spf13/cobra` (CLI), `github.com/chromedp/chromedp` (browser control in worker), Go standard library (`encoding/json`, `testing`)  
**Storage**: File-backed locked JSON registry (`internal/registry`); adds optional `activity_state` string field (`omitempty`) on `registry.Instance`  
**Testing**: Fast default suite `go test ./...` (unit + in-process worker + seeded CLI integration tests; zero browser launches); explicit browser integration suite `go test -tags slow -timeout 45m ./tests/integration/` against the loopback Aviator stand-in  
**Target Platform**: Linux and WSL2  
**Project Type**: CLI (`cmd/supervisor` + `internal/*`)  
**Performance Goals**: `supervisor session info <id>` completes in `< 2s` (registry read only, typically `< 50ms`); strategy runner writes to registry only on state transitions  
**Constraints**: CLI-only operator surface; plain-text 5-line `session info` output (no JSON); empty stdout on non-zero exits; no secrets in registry/stdout/stderr; `careful` MUST NOT alter betting behavior; `status` output unchanged  
**Scale/Scope**: Multiple concurrent isolated browser instances per host; each instance tracks and persists its own `activity_state` independently

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle / Constraint | Pre-Design | Post-Design | Notes |
| ---------------------- | ---------- | ----------- | ----- |
| I. Spec Before Implementation | Pass | Pass | `specs/029-states/spec.md` complete with 16/16 checklist items passing; amends `019` (`session info`) and extends `027` |
| II. CLI as the Operator Interface | Pass | Pass | Surfaced strictly through `supervisor session info <instance-id>` |
| III. Multiple Browser Instances | Pass | Pass | Per-instance `activity_state` stored on each instance's registry row; zero cross-instance sharing |
| IV. Supervisor Owns the Run | Pass | Pass | Worker owns strategy evaluation and state updates; teardown removes row |
| V. Named Casinos and Games Only | Pass | Pass | Applies to registered `onewin` / `aviator`; state labels are lowercase ASCII (`waiting`, `careful`, `betting`) or `null` |
| Technical Constraints (Go 1.27.1, chromedp, no secrets) | Pass | Pass | No new dependencies; no secrets persisted or printed |
| Delivery Workflow: Artifacts | Pass | Pass | Includes `research.md` (alternatives evaluated), `data-model.md` (new registry field + state transitions), `contracts/session-info.md` (amended CLI interface). Omits `quickstart.md` because default automated tests prove the feature |
| Delivery Workflow: Fast Default Tests (`go test ./...`) | Pass | Pass | All unit, runner-loop, and seeded CLI tests run without Chrome; new browser stand-in test uses `//go:build slow` |

## Project Structure

### Documentation (this feature)

```text
specs/029-states/
├── spec.md                    # Feature specification (complete)
├── plan.md                    # This file (/speckit-plan output)
├── research.md                # Phase 0 design decisions
├── data-model.md              # Phase 1 entity, field, and state-transition model
├── contracts/
│   └── session-info.md        # Amended 5-line CLI contract for session info
├── checklists/
│   └── requirements.md        # Spec quality checklist
└── tasks.md                   # Phase 2 output (/speckit-tasks)
```

*(Per constitution Delivery Workflow, `quickstart.md` is intentionally omitted because default automated tests prove the feature.)*

### Source Code (repository root)

```text
internal/
├── strategy/
│   ├── parse.go               # Add ActivityState constants + Program.ActivityState(Cursor, []float64)
│   └── parse_test.go          # Add exhaustive unit tests for ActivityState across all DSL rules
├── registry/
│   └── types.go               # Add Instance.ActivityState string (`json:"activity_state,omitempty"`)
├── worker/
│   ├── run.go                 # Set initial ActivityState at entry=ready; wire transition callback to RunStrategy
│   ├── strategy.go            # Emit waiting/careful/betting transitions on change + NOTICE logs; injectable loop helper for fast tests
│   └── strategy_test.go       # Add fast in-process RunStrategy transition & non-interference tests
└── cli/
    └── session_info.go        # Amend FormatSessionInfo (5 lines) and --help text for state field

tests/
├── unit/
│   └── session_info_format_test.go  # Update for 5-line output; cover waiting/careful/betting/null + help
└── integration/
    ├── session_info_test.go         # Update seeded & stand-in assertions for 5 lines + multi-instance states
    └── strategy_states_test.go      # //go:build slow: stand-in E2E waiting->careful->betting->waiting & multi-instance
```

**Structure Decision**: Reuse the existing single Go module and package boundaries (`internal/strategy` for pure rule logic, `internal/registry` for persisted instance metadata, `internal/worker` for the strategy execution loop, `internal/cli` for operator formatting, and `tests/unit` + `tests/integration` for fast/slow verification). No new packages or dependencies are required.

## Complexity Tracking

No constitution violations; no extra complexity justifications needed.
