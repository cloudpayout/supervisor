# Implementation Plan: Aviator Wait-and-Bet Strategies

**Branch**: `025-strategies-for-aviator` | **Feature directory**: `specs/025-strategies-for-aviator` | **Date**: 2026-12-03 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/025-strategies-for-aviator/spec.md` (assessment slug `strategies-for-crash-games`).

## Summary

Mandatory `data.strategy` on every `onewin` session (with `data.auto_cashout`). After **024** configured entry (`entry=ready`), a **strategy runner** goroutine in the worker consumes the **023 scores cache** (newest multiplier + trailing history), evaluates **bundled** `strategies/<name>.strategy` files, **re-verifies** auto-cashout pane state on each new round, and runs **`place-bet.js`** when rules fire. Unknown/invalid strategy, pane drift, or failed bet placement **stop** the instance. Registry gains `strategy` for **019** `session info`. No new top-level CLI commands.

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`)

**Primary Dependencies**: chromedp v0.23.0; existing `internal/worker` (scores, autocashout, aviator frames); new Go DSL parser + embed `place-bet.js`

**Storage**: Session file on disk; bundled `strategies/*.strategy` in repo; registry `strategy` name (not full DSL)

**Testing**: `go test -timeout 45m ./...`; unit tests for session + DSL; integration `onewin_*` + new `strategy_*`; extended stand-in round simulator in `onewin_helpers_test.go`

**Target Platform**: Linux / WSL2

**Project Type**: CLI

**Performance Goals**: Bet attempt budget **8s** per fire (stand-in); pane verify piggybacks on score-update cadence; no extra operator command latency

**Constraints**: chromedp only; first pane only; no stake/cashout changes in-round; default tests off live casino; secrets never in registry/stdout

**Scale/Scope**: `onewin` + `aviator` only; amends 007/019/024 boundaries per spec FR-018

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | `025-strategies-for-aviator` |
| II. CLI as the Operator Interface | Pass | Still `start` / `session info` / `stop`; no new commands |
| III. Multiple Browser Instances | Pass | Per-instance runner goroutine |
| IV. Supervisor Owns the Run | Pass* | *In-round runner is worker-lifecycle automation (see Complexity) |
| V. Named Casinos and Games Only | Pass | `onewin` / `aviator`; strategy names `[a-z]+` |
| Technical: Go, chromedp, secrets | Pass | Strategy name not secret |
| Delivery: default tests off live | Pass | [quickstart.md](./quickstart.md) |

**Gate result**: Pass.

**Post–Phase 1 re-check**: Pass. [research.md](./research.md), [data-model.md](./data-model.md), [contracts/](./contracts/) keep DSL and cookies out of registry beyond strategy name.

## Project Structure

### Documentation (this feature)

```text
specs/025-strategies-for-aviator/
├── plan.md
├── spec.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── session-file.md
│   ├── strategy-dsl.md
│   ├── aviator-place-bet.md
│   └── cli-session-info.md
├── checklists/
│   └── requirements.md
└── tasks.md             # /speckit-tasks
```

### Source Code (repository root)

```text
strategies/
├── threelow.strategy          # bundled example
└── README.md                  # operator-responsibility + naming rules

internal/session/
└── file.go                    # data.strategy required for onewin

internal/strategy/
├── load.go                    # resolve strategies/<name>.strategy
├── parse.go                   # DSL v1
└── parse_test.go

internal/registry/
└── types.go                   # Instance.Strategy string

internal/worker/
├── scripts/
│   └── place-bet.js           # .btn.btn-success.bet in first app-bet-control
├── strategy.go                # runner loop, VerifyAutoCashout hook
├── placebet.go                # embed + CDP probes
├── run.go                     # start runner after entry=ready
└── scores.go                  # expose latest slice to runner (no new socket)

internal/cli/
└── session_info.go            # print registry strategy

tests/unit/
├── session_file_test.go       # data.strategy required
└── strategy_parse_test.go

tests/integration/
├── onewin_helpers_test.go     # synthetic rounds + bet window
├── strategy_threelow_test.go  # SC-001
└── session_info_test.go       # strategy line (update)

.grok/skills/aviator-oopif/    # triage for place-bet + verify
```

**Structure Decision**: Parser in Go; UI in one embed script; runner colocated with worker entry tail.

## Complexity Tracking

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| Principle IV — in-round loop in worker | Operator mandated worker-internal wait/bet; 024 already runs embedded lifecycle JS | External `game scores` poll orchestrator conflicts with spec FR-009 and assessment decision |
| Registry field `strategy` | FR-013 without storing session path on registry | Re-read session from argv on each `session info` — path not persisted today |

## Design

### Session parse

1. For `onewin`, require `data.strategy` string matching `^[a-z]+$`.
2. Load and validate `strategies/<name>.strategy` at parse time (fail if missing/invalid).
3. Extend `PlayPreferences` with `Strategy` string.
4. Update **all** integration session builders and **024** tests to include `data.strategy` (e.g. `threelow`).

### Worker entry (`run.go`)

```text
EnterAviator → [demo] → SetAutoCashout → entry=ready (+ registry strategy) → scores observer → strategy runner (blocking on taskCtx)
```

Runner exits when `taskCtx` cancelled; fatal errors call existing teardown path.

### Strategy runner (`strategy.go`)

- Poll `ScoresBinding`; act only when history **length** increases (new completed round).
- Normalize snapshot to oldest→newest before DSL; evaluate block cursor + `when` lines; call `VerifyAutoCashout` on the same tick before `bet`.
- On `bet`, `PlaceBet` with 8s budget; error → return → worker teardown.

### Stand-in

- HTTP handler advances history list and toggles `betting-phase` attribute for place-bet script.
- Document test helper `advanceStandInRounds(t, n)`.

### Documentation

- README or `strategies/README.md`: operator responsibility (FR-017).
- Amend 024 contract pointer in release notes / implement tasks only (024 spec unchanged on disk).

## Phase Artifacts

| Phase | Output | Status |
|-------|--------|--------|
| 0 | [research.md](./research.md) | Done |
| 1 | [data-model.md](./data-model.md), [contracts/](./contracts/), [quickstart.md](./quickstart.md) | Done |

## Next

Run `/speckit-tasks` to generate `tasks.md`, then `/speckit-implement`.