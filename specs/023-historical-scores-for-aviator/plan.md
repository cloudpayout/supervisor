# Implementation Plan: Historical Aviator Scores (game scores)

**Branch**: `feature/historical-scores` | **Feature directory**: `specs/023-historical-scores-for-aviator` | **Date**: 2026-11-29 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/023-historical-scores-for-aviator/spec.md` (slug: `historical-scores-for-aviator`). Operator DOM note: multipliers in `div.payouts-block` → `div.payout`; track via **MutationObserver** and **`Runtime.addBinding`** (`supervisorAviatorScores`) with **JSON** payloads (reference: live Aviator `saved_resource.html`).

## Summary

Add operator commands **`supervisor game`** and **`supervisor game scores <instance-id>`** to print a one-shot snapshot of Aviator round multipliers visible in the history strip. The worker registers CDP binding **`supervisorAviatorScores` before the first navigation**, then after **Aviator ready** injects a game-frame script on the **aviator-next** CDP target / frame (regex host in [contracts/aviator-scores-binding.md](./contracts/aviator-scores-binding.md)) that observes `.payouts-block` with **MutationObserver** and pushes JSON snapshots to Go. `game scores` pull reads use the same single-target probe order before root-document fallback. The CLI dials **`SCORES`** on the existing per-instance capture Unix socket (003), parses `{"scores":[...]}`, and prints one trimmed line per value on stdout within 15 seconds. Eligibility: `running`, registered game **`aviator`**, registry **`entry=ready`** (refuse `entering`); headed/headless, demo/real, stand-in/live per clarifications. No registry schema change. Stand-in **`frame=live`** HTML gains `.payouts-block` / `.payout` seeds for default tests.

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, constitution)

**Primary Dependencies**: `github.com/chromedp/chromedp` v0.23.0 (`Runtime.addBinding`, `BindingCalled`, iframe evaluate); `github.com/spf13/cobra` v1.10.2; `internal/registry`, `internal/casino`, `internal/worker` capture socket

**Storage**: Unchanged JSON registry (schema version 1). Latest scores live in worker memory only.

**Testing**: `go test ./...`. Unit tests for socket `SCORES` line, JSON parse, CLI eligibility, binding payload validation. Integration tests `tests/integration/game_scores_*_test.go` via loopback stand-in (headless start for one success path). Live optional per [quickstart.md](./quickstart.md). Default suite does not hit live casino.

**Target Platform**: Linux and WSL2

**Project Type**: CLI binary `cmd/supervisor`

**Performance Goals**: `game scores` completes within **15s** (SC-001); worker `SCORES` handler budget **10s** (parallel to screenshot capture).

**Constraints**: No navigate/stop on success path; stdout only score lines on success; serialize `SCORES` with `CAPTURE` via existing mutex; binding JSON max **64 KiB**; no new registry fields; Aviator-only v1.

**Scale/Scope**: Parent + subcommand CLI (~200 LOC); worker scores module (~250 LOC); capture socket dispatch extension; stand-in HTML extension; no new socket file path.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec `023-historical-scores-for-aviator` + clarify session |
| II. CLI as the Operator Interface | Pass | `game scores` operator command |
| III. Multiple Browser Instances | Pass | Per-instance binding + socket |
| IV. Supervisor Owns the Run | Pass | Read-only snapshot; no session handoff |
| V. Named Casinos and Games Only | Pass | Only `casino.Lookup` game `aviator` |
| Technical: Go, chromedp, secrets | Pass | No secrets on stdout; chromedp bindings only |
| Delivery: default tests off live | Pass | Stand-in only in CI |

**Post–Phase 1 re-check**: Pass. [research.md](./research.md) resolves binding order, JSON, DOM. [data-model.md](./data-model.md) no registry fields. Contracts: [cli.md](./contracts/cli.md), [scores-socket.md](./contracts/scores-socket.md), [aviator-scores-binding.md](./contracts/aviator-scores-binding.md).

## Project Structure

### Documentation (this feature)

```text
specs/023-historical-scores-for-aviator/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── cli.md
│   ├── scores-socket.md
│   └── aviator-scores-binding.md
└── tasks.md             # /speckit-tasks — not created here
```

### Source Code (repository root)

```text
internal/cli/
├── root.go              # register game
├── game.go               # parent game command
└── game_scores.go        # eligibility, dial SCORES, print lines

internal/worker/
├── capture.go            # dispatch SCORES on unix socket
├── spribe_probe.go       # aviator-next CDP URL regex, pickFirstAviatorNextCDPTarget, frame tree, isolated-world evaluate (023 + 024)
├── scores.go             # binding listener, cache, observer install; calls spribe_probe
├── aviator.go            # entry; supplemental aviator-next CDP probe (007); aviatorTargetURL for legacy iframe src
└── run.go                # register binding before navigate; wire ScoresBinding

internal/casino/
└── catalog.go            # unchanged; Lookup game id for CLI

tests/unit/
├── game_scores_test.go           # JSON / socket parsing
└── game_scores_eligibility_test.go

tests/integration/
├── game_scores_test.go           # headless success + order
├── game_scores_empty_test.go
├── game_scores_refuse_test.go
└── game_scores_help_test.go

tests/integration/onewin_helpers_test.go  # frame=live payouts-block seeds
```

**Structure Decision**: Single-module layout from 001. Reuse capture socket path from `internal/registry/paths.go`. Extend stand-in in existing integration helpers.

## Design

### Command flow

```mermaid
flowchart TD
    A[game scores id] --> B{exactly one id?}
    B -->|no| U[usage exit 2]
    B -->|yes| C[View registry]
    C --> D{row state}
    D -->|absent| N[not found exit 1]
    D -->|not running| R[not running exit 1]
    D -->|running| E{game aviator?}
    E -->|no| G1[not aviator exit 1]
    E -->|yes| F{entry ready?}
    F -->|no| G2[not ready exit 1]
    F -->|yes| H[dial SCORES]
    H --> I{JSON scores?}
    I -->|ERR/timeout| W[failed exit 1]
    I -->|OK| J[print lines exit 0]
```

### Worker lifecycle

1. **Browser start** (before `Navigate`): enable Runtime, `AddBinding("supervisorAviatorScores")`, start `bindingCalled` loop updating `ScoresBinding.latest`.
2. **Aviator entry** (existing): on `entry=ready`, call `InstallAviatorScoresObserver` in game iframe — MutationObserver on `.payouts-block`, publish JSON snapshots via binding ([aviator-scores-binding.md](./contracts/aviator-scores-binding.md)).
3. **Socket**: `SCORES\n` → read cache (or trigger one synchronous publish if cache stale — prefer cache from last observer event); respond `OK <n>\n` + JSON.
4. **Shutdown**: drop cache; binding listener stops with browser context.

### DOM / observer (from operator sample)

- Container: `div.payouts-block`
- Items: `div.payout` (live: `class="payout ng-star-inserted"`)
- Text example: `1.63x` (whitespace trimmed for stdout)
- Order: DOM order within block

### Output

- Success: stdout only score lines; stderr empty (FR-005).
- Empty strip: success, zero stdout bytes (FR-006).

### Complexity Tracking

No constitution violations. No extra table rows.

## Phase 0 / Phase 1 outputs

| Artifact | Path |
|----------|------|
| Research | [research.md](./research.md) |
| Data model | [data-model.md](./data-model.md) |
| Operator CLI | [contracts/cli.md](./contracts/cli.md) |
| Socket `SCORES` | [contracts/scores-socket.md](./contracts/scores-socket.md) |
| CDP binding | [contracts/aviator-scores-binding.md](./contracts/aviator-scores-binding.md) |
| Quickstart | [quickstart.md](./quickstart.md) |

## Next step

Run **`/speckit-tasks`** to generate `tasks.md`, then implement.