# Implementation Plan: Disable Real-Money Betting

**Branch**: `033-disable-betting` | **Date**: 2026-12-14 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/033-disable-betting/spec.md`

## Summary

Add a mandatory top-level boolean session property **`disable_betting`** across all registered casinos and strategy-backed crash games (`onewin` `aviator`, `onewin` `luckyjet`, and `brazino` `aviator`). Parse and strictly validate `"disable_betting"` in `internal/session/file.go` (rejecting missing, `null`, or non-boolean values before creating any instance), store it on `session.PlayPreferences.DisableBetting` so in-memory reload snapshots (`session.Snapshot.Prefs`) preserve it automatically across `supervisor reload` even after the original session file is deleted, document it in `supervisor start --help`, and pass it into `worker.RunStrategyForGame` so that when `disable_betting` is `true`, triggered `bet` directives skip `placeBet` (zero wager clicks, never stopping for bet-button failures), advance strategy blocks normally, preserve full `waiting` → `careful` → `betting` state transitions and `reload` safety guards, and emit a non-secret `strategy bet ignored` log notice instead of `strategy bet placed`.

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, module `github.com/cloudpayout/supervisor`)

**Primary Dependencies**: `github.com/chromedp/chromedp v0.23.0`, `github.com/chromedp/cdproto v0.159.0`, `github.com/spf13/cobra v1.10.2`, `github.com/shirou/gopsutil/v4 v4.26.10`

**Storage**: Existing local XDG JSON instance registry (`internal/registry`), per-instance ephemeral Chrome profiles (`$XDG_DATA_HOME/supervisor/profiles/<id>/`), per-instance Unix domain capture/reload socket, and per-instance logs (`$XDG_STATE_HOME/supervisor/logs/<id>.log`). **No registry schema changes**; `disable_betting` lives in runtime worker memory (`session.PlayPreferences.DisableBetting`) and in-memory reload snapshots (`session.Snapshot.Prefs`).

**Testing**: Go standard `testing` package split into fast default suite (`go test ./...`, zero browser launches — Constitution v1.4.0 gate) and explicit browser integration suite (`go test -tags slow -timeout 45m ./tests/integration/` using repo `bin/chrome-headless-shell` and local loopback stand-ins).

**Target Platform**: Linux and WSL2 CLI environments (headed Chrome and bundled `chrome-headless-shell`).

**Project Type**: CLI (`cmd/supervisor` + `internal/*` packages).

**Performance Goals**: Zero runtime overhead — checking a boolean flag (`deps.disableBetting`) before invoking `deps.placeBet(ctx)` avoids an 8-second CDP bet-placement round-trip on ignored bets while preserving existing 400 ms strategy polling cadence and 5-second per-round pane drift verification.

**Constraints**: Zero new top-level CLI commands or flags; `session info` keeps its exact 6 plain-text lines; runtime-only session cookies never exposed in argv, logs, errors, registry, or repo files; zero live casino network calls in automated tests; full backward consistency on `disable_betting: false` and blank starts; all existing test session fixtures updated to include mandatory `"disable_betting"`.

**Scale/Scope**: Single-host multi-instance CLI supervising isolated `onewin` (`aviator`, `luckyjet`) and `brazino` (`aviator`) browser instances concurrently without cross-instance leakage.

**Design Choices (folded per Constitution v1.4.0 — no `research.md` required)**:
- *No unresolved unknowns or competing technical alternatives*: All operator-facing decisions (`disable_betting` key name/polarity, mandatory boolean validation, full `waiting` → `careful` → `betting` transitions with `strategy bet ignored` log notice, and unchanged `reload` guard) were resolved in `spec.md` Clarifications.
- *Reload preservation via `session.PlayPreferences`*: Adding `DisableBetting bool` to `session.PlayPreferences` automatically persists it inside `session.Snapshot.Prefs` (`EncodeSnapshot`/`DecodeSnapshot`) with zero registry schema changes and zero disk persistence of session payloads.
- *Strategy runner wiring*: Adding `disableBetting bool` to `strategyRunnerDeps` and threading it through `RunStrategy` / `RunStrategyForGame` keeps both Aviator and Lucky Jet (and future crash games) on one single code path without duplicating game-specific logic.

## Constitution Check

*GATE: Evaluated before design and re-checked post-Phase 1 design.*

| Principle / Constraint | Pre-Design Status | Post-Design Status | Evidence |
|---|---|---|---|
| **I. Spec Before Implementation** | PASS | PASS | `specs/033-disable-betting/spec.md` clarified (3/3 operator answers recorded) and validated (16/16 checklist passed); all planned changes trace directly to FR-001–FR-012 and SC-001–SC-005. |
| **II. CLI as the Operator Interface** | PASS | PASS | Controlled solely via mandatory top-level `"disable_betting"` in the session file supplied to `supervisor start <path>`; `supervisor start --help` updated; zero new commands, flags, or non-CLI surfaces. |
| **III. Multiple Browser Instances** | PASS | PASS | Each worker holds its own isolated `PlayPreferences.DisableBetting` and strategy runner goroutine inside its own `chromedp` instance with zero cross-instance sharing. |
| **IV. Supervisor Owns the Run** | PASS | PASS | Worker owns strategy evaluation, bet-directive ignoring, per-round pane drift stops, reload snapshot transfer, and full teardown/cleanup. |
| **V. Named Casinos and Games Only** | PASS | PASS | Applies uniformly across registered lowercase casinos (`onewin`, `brazino`) and registered lowercase crash games (`aviator`, `luckyjet`). |
| **Technical Constraints** | PASS | PASS | Go 1.27.1, `github.com/cloudpayout/supervisor`, `chromedp`, sequential directory `033-disable-betting`, runtime-only cookies never logged, printed, or committed. |
| **Fast Default Tests (v1.4.0)** | PASS | PASS | `go test ./...` launches zero browsers and proves `session.Parse`, `Snapshot` encode/decode & reload socket round-trip, `runStrategyWithDeps` disabled/enabled behavior, and CLI parse refusals + `--help`. Browser stand-in tests remain gated behind `//go:build slow` / `requireChrome(t)`. |
| **Plan Artifact Hygiene** | PASS | PASS | `research.md` omitted (no unresolved unknowns or alternatives; folded above); `quickstart.md` omitted (default fast + slow stand-in tests prove the feature end-to-end); `data-model.md` and two focused `contracts/` files generated for the amended session contract and strategy execution interface. |

## Project Structure

### Documentation (this feature)

```text
specs/033-disable-betting/
├── spec.md                              # Feature specification (clarified & validated)
├── plan.md                              # This file (/speckit-plan output)
├── data-model.md                        # Phase 1 entity, snapshot & state-transition updates
├── contracts/
│   ├── session-file.md                  # Amended casino session JSON, CLI help & reload snapshot contract
│   └── strategy-execution.md            # Strategy runner bet-ignoring, state & log notice contract
├── checklists/
│   └── requirements.md                  # Spec quality checklist (16/16 passed)
└── tasks.md                             # Phase 2 output (/speckit-tasks - not created here)
```

*(Per Constitution v1.4.0 Delivery Workflow, `research.md` and `quickstart.md` are intentionally omitted because there are no unresolved technical unknowns and automated tests prove the feature end-to-end.)*

### Source Code (repository root)

```text
internal/
├── cli/
│   └── start.go                         # Update start --help Long text to document mandatory top-level "disable_betting" boolean
├── session/
│   └── file.go                          # Add DisableBetting bool to PlayPreferences; enforce mandatory boolean top-level "disable_betting" in Parse
└── worker/
    ├── run.go                           # Pass prefs.DisableBetting into RunStrategyForGame
    ├── strategy.go                      # Add disableBetting to RunStrategy, RunStrategyForGame, strategyRunnerDeps, runStrategyWithDeps (skip placeBet, emit StateBetting & "strategy bet ignored")
    └── strategy_test.go                 # Add unit tests for disableBetting: true (single/multi-block, loop, skip, dedup, zero placeBet calls, full waiting->careful->betting, "strategy bet ignored", drift still stops) & disableBetting: false parity

tests/
├── unit/
│   ├── session_file_test.go             # Update existing fixtures with "disable_betting":false; add parse tests for true/false/missing/null/non-boolean on onewin & brazino + Snapshot round-trip with DisableBetting:true
│   └── reload_socket_test.go            # Verify DisableBetting:true round-trips over the in-memory reload snapshot socket
└── integration/
    ├── casino_helpers_test.go           # Update casinoSessionFile / casinoSessionFileSecure to include "disable_betting":false
    ├── disable_betting_fast_test.go     # New (fast, zero browsers): CLI parse refusals (missing, null, string, int, array, object) on onewin & brazino with secret hygiene + start --help documentation check
    ├── disable_betting_slow_test.go     # New (//go:build slow): stand-in end-to-end tests across onewin aviator (real & demo), onewin luckyjet, and brazino aviator verifying zero bet clicks, waiting->careful->betting, "strategy bet ignored", drift stop still active, and reload guard + reload preservation after deleting session file
    └── <existing test fixtures>         # Update hardcoded casino session JSON literals across fast and slow integration test files to include mandatory "disable_betting":false
```

**Structure Decision**: Single Go CLI repository following the existing `internal/{cli,session,worker}` and `tests/{unit,integration}` layout established across features `024`, `027`, `029`, `030`, `031`, and `032`.

## Architecture & Implementation Design

### 1. Mandatory Session Parsing & Reload Snapshot (`internal/session/file.go`)
- Add `DisableBetting bool` to `PlayPreferences`.
- In `Parse`:
  - Add `DisableBetting json.RawMessage` tagged `json:"disable_betting"` to the `DisallowUnknownFields()` anonymous document struct.
  - Add helper `parseDisableBetting(raw json.RawMessage) (bool, error)`:
    - Call `nonNull, trimmed := rawFieldNonNull(raw)`; if `!nonNull`, return `false, fmt.Errorf("disable_betting is required")`.
    - `var v bool`; if `err := json.Unmarshal(trimmed, &v); err != nil`, return `false, fmt.Errorf("disable_betting must be a boolean")`.
    - Return `v, nil`.
  - Invoke `parseDisableBetting(doc.DisableBetting)` after `casino.Lookup` and `parseSessionGame`, wrapping any error as `fmt.Errorf("session file: %w", err)` (never including cookie values).
  - Assign `prefs.DisableBetting = disableBetting`.
- Reload preservation (`internal/session/snapshot.go`, `internal/worker/run.go`):
  - `activeSnap` in `worker.Run` already captures `Prefs: prefs` and `openTargetFromSnapshot` returns `snap.Prefs`.
  - `EncodeSnapshot` / `DecodeSnapshot` automatically serialize `PlayPreferences.DisableBetting`, preserving the setting across both manual `supervisor reload` and automatic RAM reload even when the original session file is moved, edited, or deleted.

### 2. Strategy Execution Bet-Ignoring Path (`internal/worker/strategy.go`, `internal/worker/run.go`)
- Add `disableBetting bool` to `strategyRunnerDeps`.
- Update `RunStrategy` and `RunStrategyForGame` to accept `disableBetting bool` and set `disableBetting: disableBetting` in `strategyRunnerDeps`.
- Update `internal/worker/run.go` call site (`go RunStrategyForGame(taskCtx, gameID, prog, prefs.AutoCashout, prefs.BetAmount, prefs.DisableBetting, scores, taskCancel, sink.Notice, onState)`).
- In `runStrategyWithDeps`, immediately after the single-round dedup guard (`if lastLen <= lastBetRoundLen`) and before `deps.placeBet(ctx)`:
  - When `deps.disableBetting` is `true`:
    - Do **not** call `deps.placeBet(ctx)` (zero wager clicks; disabled/unavailable bet button never triggers `stop()`).
    - Set `lastBetRoundLen = lastLen`.
    - Call `emitState(strategy.StateBetting)` (preserving full `waiting` → `careful` → `betting` transitions in `session info`, `strategy state <prev> -> <next>` notices, and existing `reload` `careful`/`betting` guards).
    - Emit `"strategy bet ignored"` via `notice` (or `os.Stderr` fallback when `notice == nil`), never `"strategy bet placed"`.
    - `continue` to await the next completed round.
  - When `deps.disableBetting` is `false`:
    - Execute the exact existing `deps.placeBet(ctx)` → stop-on-error → `lastBetRoundLen = lastLen` → `emitState(strategy.StateBetting)` → `"strategy bet placed"` path unchanged.
- Per-round pane drift verification (`deps.verify(ctx, multiplier, betAmount)`) continues running before rule evaluation on every completed round regardless of `disableBetting`, so drift still triggers immediate teardown.

### 3. CLI Help Text (`internal/cli/start.go`)
- Update `newStartCmd()` `Long` text to mention that casino session files must declare both a registered `"game"` and a mandatory boolean `"disable_betting"` (`true` ignores strategy `bet` directives; `false` executes strategy `bet` directives normally).
- Keep all CLI commands, flags, exit codes, and `supervisor session info <id>` output lines completely unchanged.

### 4. Automated Test & Fixture Strategy (`tests/` & `internal/worker/strategy_test.go`)
- **Existing fixture updates**:
  - Update valid session JSON fixtures in `tests/unit/session_file_test.go`, `tests/integration/casino_helpers_test.go`, and hardcoded session literals across fast and slow `tests/integration/*_test.go` files to include `"disable_betting":false` so every existing test validates its intended behavior with zero regressions.
- **Fast default verification (`go test ./...`, zero browsers)**:
  - `tests/unit/session_file_test.go`: verify `"disable_betting": true` and `"disable_betting": false` parse cleanly on `onewin` (`aviator`, `luckyjet`) and `brazino` (`aviator`), including `demo: true` + `disable_betting: true`; verify parse failures for omitted, `null`, `"true"`, `"false"`, `0`, `1`, `[]`, `{}` with zero secret leakage; verify `EncodeSnapshot`/`DecodeSnapshot` preserves `Prefs.DisableBetting: true`.
  - `tests/unit/reload_socket_test.go`: verify `Prefs.DisableBetting: true` survives reload Unix socket round-trip.
  - `internal/worker/strategy_test.go`: add unit tests covering `disableBetting: true` for:
    - Single-block wait-and-bet (`waiting` → `careful` → `betting` → `waiting`), confirming `placeBet` is called **0 times** (even if `placeBet` would return an error), `"strategy bet ignored"` is logged, and `"strategy bet placed"` is never logged.
    - Multi-block and `loop` strategies advancing across multiple ignored `bet` blocks without stalling or repeating on the same round.
    - Strategies with `skip` directives (confirming `skip` does not emit `"strategy bet ignored"` or enter `betting`).
    - Per-round pane drift still calls `stop()` when `disableBetting: true`.
    - `disableBetting: false` parity confirming `placeBet` is called and `"strategy bet placed"` is emitted.
  - `tests/integration/disable_betting_fast_test.go`: CLI binary tests verifying `supervisor start` refuses missing/`null`/non-boolean `"disable_betting"` on both `onewin` and `brazino` with zero registry rows and zero cookie secret leakage, plus `supervisor start --help` documents `"disable_betting"`.
- **Slow browser stand-in verification (`go test -tags slow -timeout 45m ./tests/integration/`)**:
  - `tests/integration/disable_betting_slow_test.go` (`//go:build slow`):
    - `onewin` `aviator` (real & `demo: true`), `onewin` `luckyjet`, and `brazino` `aviator` with `"disable_betting": true` on local loopback stand-ins: prove configured entry succeeds, rounds advance through `waiting` → `careful` → `betting` in `session info`, zero `bet-placed` events reach the stand-in, `strategy bet ignored` appears in logs (never `strategy bet placed`, zero cookie secrets), and disabled bet button does not stop the instance.
    - Panel drift with `"disable_betting": true` still stops the instance immediately and cleans up profile data.
    - `supervisor reload <id>` on a `"disable_betting": true` instance after deleting the original session file: refuses without `--force` when `careful`/`betting`, succeeds when `waiting` (or with `--force`), preserves `"disable_betting": true` under the same instance ID, and still places zero bets on subsequent triggered rounds.

## Complexity Tracking

No constitution violations — no complexity waivers required.
