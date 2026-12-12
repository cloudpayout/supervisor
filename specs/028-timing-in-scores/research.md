# Research & Design Decisions: Exclude Initial Iframe Score History (`028-timing-in-scores`)

**Date**: 2026-12-12  
**Feature**: [spec.md](spec.md)

## Decision 1: Initial History Baseline State Machine in `ScoresBinding`

- **Decision**: Add two in-memory state flags (`baselineReady bool`, `sawEmptyInitial bool`) to `ScoresBinding` (`internal/worker/scores.go`), reset by `BeginSessionRecording()`.
  - When `!baselineReady`:
    - An empty visible strip (`len(cp) == 0`) sets `sawEmptyInitial = true` and `hasSnapshot = true`, leaving `baselineReady = false` and `session = nil`.
    - The first non-empty strip when `!sawEmptyInitial` (any length ≥ 1) OR when `sawEmptyInitial && len(cp) > 1` is captured solely into `lastVisible` as the **Initial History Baseline** (`baselineReady = true`, `hasSnapshot = true`, `session = nil`).
    - When `sawEmptyInitial && len(cp) == 1`, that single pill is treated as the first live round (`session = [cp[0]]`, `lastVisible = cp`, `baselineReady = true`, `hasSnapshot = true`).
  - Once `baselineReady == true`, `mergeVisibleIntoSession` always diffs incoming strips against `lastVisible` via `visibleDelta(b.lastVisible, cp)` (removing the old `if len(b.session) == 0 { toAppend = cp }` blind-append path).
- **Rationale**:
  - Satisfies `FR-001`, `FR-002`, `FR-004`, and `FR-005` cleanly in the single shared source of truth (`ScoresBinding`) consumed by both `supervisor game scores` and `RunStrategy`.
  - Satisfies `FR-007` (genuinely empty initial strip captures the very first single live round) AND `FR-008` (an initially empty `.payouts-block` that subsequently hydrates a batch of multiple prior multipliers from the game server excludes the batch as baseline rather than ingesting all historical rounds as simultaneous live rounds).
  - Avoids fragile wall-clock settle heuristics (which would either miss fast rounds or misclassify slow network hydration).
- **Alternatives considered**:
  - *Time-window grace period after `entry=ready` (e.g., ignore all snapshots for N seconds)*: Rejected because live Aviator rounds can finish quickly (e.g., `1.00x` instant crash), risking dropped live rounds, while slow game hydration could exceed a fixed window and still leak pre-load history.
  - *Filter in `RunStrategy` and CLI separately*: Rejected because `game scores` and strategy share `ScoresBinding` (per `025`/`027`); filtering in one place guarantees identical session logs across both consumers and keeps `ScoresBinding` as the single source of truth.
  - *Track baseline in injected JS (`installScoresObserverJS`)*: Rejected because on live Spribe OOPIF frames `Runtime.addBinding` / `MutationObserver` often cannot attach (`aviator-oopif` skill), so `Refresh` / `pollScores` via CDP isolated world is the primary path on live 1win.

## Decision 2: Synchronous Bounded Baseline Seed Before `entry=ready`

- **Decision**: In `internal/worker/run.go`, immediately after `scores.BeginSessionRecording()` and before writing `Entry = "ready"` to the registry, execute a bounded `scores.Refresh(seedCtx)` (2-second timeout) so the initial pre-load history baseline is captured synchronously while the game frame is already verified reachable by `SetAutoCashout`. Also extend `pullPreferredVisible` / `refreshLocked` to distinguish a mounted-but-empty `.payouts-block` (`[]`, `ok == true`) from a missing `.payouts-block` (`""`, `ok == false`), ensuring empty strips also seed `sawEmptyInitial = true` without overriding any non-empty candidate.
- **Rationale**:
  - Eliminates the startup race where an operator or automated test observes `entry=ready` and a live round completes (or `game scores` is invoked) before the asynchronous `InstallAviatorScoresObserver` goroutine completes its first poll.
  - Adds negligible latency (~10–100 ms) because `SetAutoCashout` just interacted with the same game document; when `.payouts-block` is delayed and not yet mounted, `readScoresJS` returns `""` immediately and `InstallAviatorScoresObserver` captures the baseline upon mount.
- **Alternatives considered**:
  - *Capture baseline lazily in background goroutine after `entry=ready`*: Rejected because any round completing between `entry=ready` and the goroutine's first read would be absorbed into the initial baseline and lost, causing flaky failures in fast stand-in tests and missed early live rounds on live casino.
  - *Block `entry=ready` until `.payouts-block` is non-empty*: Rejected because genuinely empty-history stand-in pages (`TestGameScoresEmptyHistory`) and delayed-history pages (`TestGameScoresDelayedPayoutsBlock`) must still reach `entry=ready` cleanly.

## Decision 3: Preserve Consecutive Identical Live Rounds & Accurate Strategy Round Counting

- **Decision**:
  1. In `mergeVisibleIntoSession`, do NOT pass `visibleDelta` output through `trimAlreadyRecorded(b.session, toAppend)` (and guard the single-pill fallback against empty `b.session`).
  2. In `internal/worker/strategy.go` (`RunStrategy`), simplify round counting from `if prevLen == 0 { cur.Rounds++ } else { cur.Rounds += len(msg.Scores) - prevLen }` to `cur.Rounds += len(msg.Scores) - prevLen`.
- **Rationale**:
  - `visibleDelta(b.lastVisible, cp)` already computes only pills newly added to `cp` relative to `b.lastVisible`. Passing its result through `trimAlreadyRecorded` silently dropped a second consecutive live round with the same multiplier value (e.g., `1.00x` followed by `1.00x`), violating the `spec.md` edge case and `FR-006` duplicate-value semantics.
  - The `if prevLen == 0 { cur.Rounds++ }` workaround in `RunStrategy` existed only to soften the impact of pre-load history flooding `msg.Scores` on tick 1; now that `msg.Scores` contains only live post-load rounds, `len(msg.Scores) - prevLen` accurately counts every live round completed since the prior tick (including if 2 live rounds completed between strategy polls).
- **Alternatives considered**:
  - *Keep `trimAlreadyRecorded` for all merge paths*: Rejected because consecutive identical crash multipliers (`1.00x`, `1.00x`) are common in Aviator and would be dropped from both `game scores` and strategy evaluation.
  - *Keep `if prevLen == 0 { cur.Rounds++ }` in `RunStrategy`*: Rejected because if two live rounds finish before the first strategy poll tick, counting only 1 round would under-count `wait rounds N`.
