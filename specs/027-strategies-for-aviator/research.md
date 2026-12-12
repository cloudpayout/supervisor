# Research: Aviator Wait-and-Bet Strategies (027)

**Date**: 2026-12-03

## R1 — Bundled strategy file format (v1 DSL)

**Decision**: One file per strategy under `strategies/<name>.strategy` at repo root (extension fixed). Line-oriented declarative grammar parsed in Go (no embedded JS interpreter). UTF-8 text; `#` line comments.

**Rationale**: Spec FR-006 (declarative, not operator code). Assessment chose custom DSL in `strategies/` directory. Go parser keeps worker boundary testable in unit tests.

**Alternatives considered**: YAML/JSON only — rejected for v1 readability goal (“pseudocode”); embed Lua/WASM — rejected (scope, safety).

## R2 — v1 language surface (caps)

**Decision**:

| Construct | Limit |
|-----------|-------|
| `wait rounds <n>` | `1 <= n <= 100` |
| `when last <k> below <x>` | `1 <= k <= 20`, `x` finite `> 0` |
| `when newest below <x>` / `above` / `equals` | `x` finite `> 0` |
| Actions | `bet` only (once per evaluation fire) |
| Strategy file size | ≤ 8 KiB |

**Rationale**: Spec FR-007 and assumption to cap unbounded scripts. Example “three below 2.00” maps to `when last 3 below 2.00` then `bet`.

**Alternatives considered**: Full expression language — rejected for v1.

## R3 — Strategy resolution timing

**Decision**: Resolve and parse bundled strategy during `session.Parse` path for `onewin` (read file, validate DSL). Unknown name or invalid DSL → parse/validation error **before** instance registration when possible; if worker re-reads session, repeat same validation before `entry=ready` betting loop starts.

**Rationale**: US3 — no partial rulesets; fail early like missing `auto_cashout`.

**Alternatives considered**: Resolve only in worker — rejected (late failure).

## R4 — Worker lifecycle placement

**Decision**: After existing block `SetAutoCashout → entry=ready → scores observer`, start **strategy runner** goroutine when `data.strategy` is set (always for `onewin` after 027). Runner:

1. Blocks until scores cache has at least one snapshot mechanism ready (reuse `ScoresBinding` latest slice).
2. On **new** trailing multiplier (compare length or last element), evaluate DSL state machine (wait counters + conditions).
3. On `bet`, invoke **PlaceBet** script once; on failure or timeout → stop instance (teardown same as entry failure).
4. After each new multiplier, run **VerifyAutoCashout** (read-only DOM check); mismatch → stop instance.

**Rationale**: FR-009 internal history; FR-011 tied to evaluation cycle; 024 ordering preserved.

**Alternatives considered**: Poll `game scores` socket from worker — rejected (spec non-goal).

## R5 — Bet placement UI automation

**Decision**: New embedded script `internal/worker/scripts/place-bet.js` (async IIFE + `MutationObserver` aligned with `setting-autocashout.js`). Within the first `.controls app-bet-control`, click **`.btn.btn-success.bet`** when not `disabled` / `aria-disabled` / class `disabled`. Go wrapper `PlaceBet` shares CDP probe order with `SetAutoCashout` / `scores.Refresh`; **8 s** budget; `bet_disabled` terminal.

**Rationale**: 024 precedent; spec FR-018 scoped to first pane bet only.

**Alternatives considered**: Toggle Auto Bet feature only — rejected per operator clarification (explicit bet click when rules fire).

## R6 — Betting window budget

**Decision**: Per attempted `bet`, outer budget **8s** on stand-in; live may use same cap initially (spec amendment in plan if stand-in proves tighter). Failure within budget → stop instance (FR-012).

**Rationale**: Assessment hard-stop; crash games use short inter-round windows (external context, not a test gate).

**Alternatives considered**: Skip to next round — rejected by problem clarifications.

## R7 — Registry and `session info`

**Decision**: Add optional registry field `strategy` (lowercase name) set when `entry=ready` succeeds for strategy-backed runs. `FormatSessionInfo` prints `strategy: <name>` or `null` if empty.

**Rationale**: FR-013 amends 019 without re-parsing session file on every `session info`.

**Alternatives considered**: Re-read session path from argv — rejected (session path not on registry today).

## R8 — Stand-in round simulation

**Decision**: Extend loopback Aviator game frame with:

- Script-driven `.payouts-block` append (synthetic multipliers).
- Query or timer API so tests can advance **N** rounds before expecting bet.
- Observable `ping('bet-placed')` when place-bet script clicks.

**Rationale**: FR-015 / SC-001 without live casino.

**Alternatives considered**: Static history only — insufficient for wait-N-rounds.

## R10 — History order for DSL (2026-12-04, aligned with 025)

**Decision**: `RunStrategy` consumes `ScoresBinding.SnapshotJSON()` (the **025** accumulated session score log) via `strategy.ParseMultipliers` without reversing, because `mergeVisibleIntoSession` appends newly observed rounds to the end of `b.session` (**oldest→newest**) and retains rounds that have rolled off the visible `.payouts-block` strip.

**Rationale**: Reversing `b.session` would invert accumulated history and break `newest` / `last k` once new rounds are appended; using `b.session` directly also gives strategies full session history even when the UI strip is capped.

**Alternatives considered**: Reverse `b.session` in `HistoryMultipliers` — rejected once **025** accumulated session order replaced raw **023** DOM snapshots in `SnapshotJSON`.

## R9 — Concurrency with capture socket

**Decision**: Strategy runner and scores observer use **scores mutex** already held by `ScoresBinding`; bet/autocashout verify acquire same mutex family as capture handlers document for 023 (serialize with CAPTURE/WATCH via existing worker mutex where required — planning aligns bet placement outside capture handler critical sections by using worker task context, not capture socket).

**Rationale**: Research rabbit hole; avoid bet evaluate during active CAPTURE unless mutex shared (pattern from 023 research).

**Alternatives considered**: Separate browser tab — rejected.

## R10 — Constitution Principle IV (worker in-round loop)

**Decision**: Treat strategy runner as **part of the Supervisor-started worker lifecycle** (same as embedded autocashout), not an external script. Document in plan Complexity table.

**Rationale**: Operator chose worker-only; product already runs embedded JS in worker for 024.

**Alternatives considered**: External orchestrator — rejected in concept Option C.

## R11 — Session `data` amendment vs 024

**Decision**: `data` allows exactly `auto_cashout` and `strategy` for `onewin`. Both required. Update 024 contract docs via 027 amendment files only (do not rewrite 024 spec body in this pass).

**Rationale**: User mandate mandatory `data.strategy`.

## R12 — Example bundled strategy

**Decision**: Ship `strategies/threelow` (name `threelow`) implementing wait until last 3 multipliers `< 2.00` then `bet` for stand-in tests and quickstart.

**Rationale**: Spec example and SC-001 independent test.