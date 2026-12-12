# Implementation Plan: Exclude Initial Iframe Score History (Timing in Scores)

**Branch**: `028-timing-in-scores` | **Date**: 2026-12-12 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/028-timing-in-scores/spec.md`

## Summary

Amend `ScoresBinding` (`internal/worker/scores.go`), worker startup (`internal/worker/run.go`), strategy round counting (`internal/worker/strategy.go`), and `game scores --help` (`internal/cli/game_scores.go`) so that pre-existing historical multipliers displayed when the Aviator game iframe loads for the first time are captured as an **Initial History Baseline** (`lastVisible`) only—never appended to the session score log (`session`) and never evaluated by active strategies. Subsequent live rounds are detected via `visibleDelta` against `lastVisible` (preserving duplicate values matching baseline and consecutive identical live rounds), while an initially empty strip still records the very first live round and excludes any multi-pill delayed initial batch hydration.

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, module `github.com/cloudpayout/supervisor`)  
**Primary Dependencies**: `github.com/chromedp/chromedp` v0.23.0, `github.com/spf13/cobra` v1.10.2, `github.com/shirou/gopsutil/v4` v4.26.10 (no new dependencies)  
**Storage**: In-memory only inside worker process (`ScoresBinding`); no registry or on-disk schema changes  
**Testing**: Default fast suite (`go test ./...`, no browser launch); browser integration suite (`go test -tags slow -timeout 45m ./tests/integration/` using loopback stand-in and `bin/chrome-headless-shell`)  
**Target Platform**: Linux and WSL2  
**Project Type**: CLI (`cmd/supervisor` + `internal/*`)  
**Performance Goals**: Baseline seed before `entry=ready` bounded to 2s (typically <100ms); `game scores` CLI remains within 15s operator budget  
**Constraints**: Must not hit live casino hosts in default tests; must keep OOPIF probe order (`aviator-next` target/frame only, never `aviaport`) unchanged; must preserve existing refusal/error classes and strategy hard-stop behavior  
**Scale/Scope**: Surgical change across 4 production files (`internal/worker/scores.go`, `internal/worker/run.go`, `internal/worker/strategy.go`, `internal/cli/game_scores.go`) and updates/additions to unit + stand-in integration tests

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Spec Before Implementation**: PASS — [spec.md](spec.md) defines all operator-observable changes and explicitly amends **023**, **025**, and **027**.
- **II. CLI as the Operator Interface**: PASS — Uses existing `supervisor game scores <instance-id>`, `start`, `status`, `stop`, and `--help`; no non-CLI interface added.
- **III. Multiple Browser Instances**: PASS — Scoped per isolated `chromedp` worker instance (`ScoresBinding`).
- **IV. Supervisor Owns the Run**: PASS — Baseline and session score accumulation live inside the worker for the lifetime of the run.
- **V. Named Casinos and Games Only**: PASS — Applies only to `aviator` on supported casinos (`onewin` and loopback stand-in).
- **Technical Constraints**: PASS — Go 1.27.1, `chromedp`, sequential feature directory `specs/028-timing-in-scores`, zero committed secrets or new dependencies.
- **Delivery Workflow & Artifact Rules (v1.4.0)**:
  - `research.md`: Included — documents 3 genuine design alternatives (baseline state machine, synchronous pre-ready seed, duplicate live-round handling).
  - `data-model.md`: **Omitted per constitution** — no persistent entities, session fields, or registry fields change.
  - `contracts/`: Included (1 file: [contracts/aviator-scores-baseline.md](contracts/aviator-scores-baseline.md)) — amends the internal `ScoresBinding` merge/baseline & `RunStrategy` consumption contract.
  - `quickstart.md`: **Omitted per constitution** — default fast tests (`go test ./...`) and documented slow stand-in integration tests (`go test -tags slow ./tests/integration/...`) prove the feature directly.
  - Verification gate: Default verification uses `go test ./...` (no browser launch); slow browser integration tests run explicitly with `-tags slow`.

*Post-Design Re-check*: All gates PASS with zero violations or exceptions.

## Project Structure

### Documentation (this feature)

```text
specs/028-timing-in-scores/
├── spec.md                                 # Feature specification (amends 023, 025, 027)
├── plan.md                                 # This file (/speckit-plan output)
├── research.md                             # Phase 0 design decisions & alternatives
├── contracts/
│   └── aviator-scores-baseline.md          # Phase 1 amended internal binding/merge contract
├── checklists/
│   └── requirements.md                     # Spec quality checklist
└── tasks.md                                # Phase 2 output (/speckit-tasks — not created here)
```

*(Note: `data-model.md` and `quickstart.md` are intentionally omitted per Constitution v1.4.0 because no registry/entity schemas change and default/slow tests directly validate the feature.)*

### Source Code (repository root)

```text
internal/
├── cli/
│   └── game_scores.go                      # Update game scores --help Long text (FR-011)
└── worker/
    ├── scores.go                           # Initial baseline state machine, empty-strip refresh, consecutive-duplicate fix
    ├── run.go                              # Bounded baseline seed after BeginSessionRecording() before entry=ready
    ├── strategy.go                         # Live-only round count increment (cur.Rounds += len - prevLen)
    ├── scores_merge_test.go                # Unit tests for baseline exclusion, FR-006/007/008, consecutive duplicates
    └── strategy_test.go                    # Unit tests proving strategies ignore pre-load history and do not blend

tests/
├── unit/
│   └── game_scores_test.go                 # Update ScoresBinding.Apply / SnapshotJSON unit tests for baseline semantics
└── integration/
    ├── game_scores_help_test.go            # Fast test asserting updated help wording (FR-011)
    ├── game_scores_test.go                 # Slow stand-in tests: pre-load excluded, live rounds & matching value recorded
    ├── game_scores_empty_test.go           # Slow stand-in test: empty initial strip captures first live round (FR-007)
    ├── game_scores_accumulated_test.go     # Slow stand-in test: rolling strip excludes pre-load, retains live rounds
    ├── game_scores_concurrent_test.go      # Slow stand-in tests: watch/screenshot concurrent with live score reads
    ├── game_scores_delay_test.go           # Slow stand-in tests: delayed block & delayed batch pills excluded (FR-008)
    ├── strategy_threelow_test.go           # Slow stand-in tests: strategy ignores pre-load & never blends (FR-004/005)
    └── strategy_stop_test.go               # Slow stand-in tests: bet failure & pane drift trigger only on live rounds
```

**Structure Decision**: Reuse the existing Go single-module CLI/worker layout (`internal/worker`, `internal/cli`, `tests/unit`, `tests/integration`) with no new packages or files outside existing directories.

## Verification Strategy

1. **Default fast verification (constitution gate)**:
   ```bash
   go test ./...
   ```
   Proves baseline exclusion, delayed batch vs empty-initial handling, live-round delta merging, duplicate-value handling, strategy evaluation against `ScoresBinding`, and updated `game scores --help` without launching browsers.
2. **Explicit browser stand-in verification (when Chrome / `bin/chrome-headless-shell` is available)**:
   ```bash
   go test -tags slow -v -run 'TestGameScores|TestOnewinAviatorStrategy|TestStrategyStops' ./tests/integration/
   ```
   Proves end-to-end iframe loading, `game scores`, and strategy execution on the loopback stand-in (headed/headless, demo/real, rolling strip, delayed mount/batch, bet failure, pane drift).

## Complexity Tracking

No constitution violations or extra complexity to justify.
