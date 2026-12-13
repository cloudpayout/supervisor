# Research & Design Decisions: Instance Activity States

**Feature**: `specs/029-states`  
**Date**: 2026-12-12

## R1: Where to store and read `activity_state`

- **Decision**: Persist `ActivityState` (`json:"activity_state,omitempty"`) directly on `registry.Instance` in the existing locked JSON registry, updated by the worker when `entry=ready` and whenever the strategy runner transitions state. `supervisor session info <instance-id>` reads it from the reconciled registry row.
- **Rationale**:
  - `supervisor session info <id>` already reads `Casino`, `Strategy`, and `CreatedAt` solely from the reconciled registry (`internal/cli/session_info.go`), returning in milliseconds with zero network or socket dependency.
  - Matches how `Entry` (`entering` / `ready`) and `Strategy` are already written by `internal/worker/run.go`.
  - Preserves read-only, non-intrusive inspection (FR-008) and works uniformly across seeded registry tests (`TestSessionInfoSeededRows`) and live worker runs.
  - Avoids adding a new worker socket RPC, timeout path, or backward-compatibility error mode.
- **Alternatives considered**:
  - *Worker Unix socket IPC query*: Rejected because `session info` is registry-backed (works on `starting`/`stopping`/`stopped` rows as well as `running` rows per `019`), adds IPC latency and failure modes, and would diverge from `Entry` and `Strategy` storage.
  - *Separate per-instance state file*: Rejected because it duplicates atomic locking and lifecycle cleanup already solved by `registry.Store` and `registry.Apply`.

## R2: Pure state derivation in `internal/strategy` plus runner `betting` latch

- **Decision**: Add an `ActivityState` string type (`StateWaiting = "waiting"`, `StateCareful = "careful"`, `StateBetting = "betting"`) and pure method `(p Program) ActivityState(c Cursor, scores []float64) ActivityState` in `internal/strategy`. Keep the `betting` latch inside the worker strategy runner (`RunStrategy`): after `Fire` returns `true` and `PlaceBet` succeeds, the runner emits `StateBetting` and holds it until the next completed round increases history length and triggers re-evaluation.
- **Rationale**:
  - `Program.ActivityState` is completely deterministic, side-effect-free, and exhaustively unit-testable in milliseconds without Chrome or timers.
  - `betting` depends on an actual successful `PlaceBet` execution (if `PlaceBet` fails, the worker stops the instance per `027` FR-012 rather than reporting `betting`), so holding the `betting` latch in the runner keeps `internal/strategy` pure while ensuring failed bets never falsely report `betting`.
  - Before `entry=ready`, `registry.Instance.ActivityState` remains empty (`""`), so `FormatSessionInfo` renders `state: null`. At the exact registry update that sets `Entry = "ready"` and `Strategy = prog.Name`, `ActivityState` is initialized to `string(prog.ActivityState(strategy.Cursor{}, nil))` (eliminating any `state: null` gap once strategy-backed automation is ready).
- **Alternatives considered**:
  - *Storing `Betting bool` on `strategy.Cursor`*: Rejected because `Fire` advances `Cursor` *before* `PlaceBet` runs; separating `PlaceBet` outcome from pure `Program` math avoids conflating rule firing with click confirmation.
  - *Extending the `.strategy` DSL with explicit state statements*: Rejected per Q1 clarification (states derive automatically from existing v1 strategy progress without changing bundled `.strategy` syntax).

## R3: Registry write frequency on state transitions

- **Decision**: Track `lastState` inside `RunStrategy` and invoke the registry update callback **only when the derived activity state changes** (and only after `VerifyAutoCashout` succeeds).
- **Rationale**:
  - `RunStrategy` polls every `400ms` (`strategyPoll`), and only evaluates when `len(msg.Scores) > lastLen`. Writing only on actual transitions (`waiting <-> careful <-> betting`) reduces registry lock/disk I/O to at most one small write per transition, avoiding contention with `status` or concurrent instances.
  - When a non-looping strategy finishes its final block (`cur.Block >= len(prog.Blocks)`), the next observed round transitions `betting` -> `waiting` once, and subsequent rounds do zero writes.
- **Alternatives considered**:
  - *Writing on every poll tick or every round*: Rejected as unnecessary disk writes and registry lock churn.

## R4: Fast default testability of worker runner transitions (Constitution Compliance)

- **Decision**: Factor the strategy evaluation loop in `internal/worker/strategy.go` so `RunStrategy` delegates to an internal helper (or accepts injectable `verify`, `placeBet`, and `onState` functions via a small internal config struct) while keeping `RunStrategy`'s production behavior intact.
- **Rationale**:
  - Constitution Delivery Workflow mandates that default `go test ./...` MUST run fast without launching browsers, while FR-015 and SC-002/SC-005 require proving full round-by-round transitions (`waiting` -> `careful` -> `betting` -> `waiting`, broken streaks, non-looping completion, concurrent instances, and pane-drift/bet-failure stops) in default tests.
  - Injectable hooks in `internal/worker` let default `go test ./...` exercise the real `RunStrategy` loop + `ScoresBinding` + real registry updates end-to-end in milliseconds, complemented by browser stand-in tests gated with `//go:build slow`.
- **Alternatives considered**:
  - *Testing runner transitions only via browser integration tests*: Rejected because browser tests are excluded from default `go test ./...` under the `slow` build tag.
