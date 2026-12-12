# Internal Contract: Aviator Initial History Baseline & Live Session Recording (028)

Amends [025 aviator-scores-session](../../025-accumulated-aviator-scores/contracts/aviator-scores-session.md) and aligns [027 strategy evaluation](../../027-strategies-for-aviator/spec.md). Wire formats (`SCORES` Unix socket protocol, `{"scores":[...]}` JSON response, `supervisorAviatorScores` binding payload) and CDP target/frame probe order (`pickFirstAviatorNextCDPTarget`, `pickPreferredGameFrame`, `pickScoreWindow`) are unchanged.

## Lifecycle & Baseline Seed (worker)

1. Before writing `entry=ready` to the registry (`internal/worker/run.go`):
   - Call `scores.BeginSessionRecording()` to clear all pre-ready state (`session`, `lastVisible`, `pendingVisible`, `latest`, `hasSnapshot`, `baselineReady`, `sawEmptyInitial`).
   - Run a bounded synchronous `scores.Refresh(seedCtx)` (budget: `2s`) to capture the initial visible history strip as baseline while the game document is already mounted. Failure or missing `.payouts-block` MUST NOT fail `entry=ready`; `InstallAviatorScoresObserver` and `pollScores` capture the baseline once `.payouts-block` mounts.
2. Write `entry=ready` to the registry, then start `InstallAviatorScoresObserver` / `pollScores`, `pollKnownTargets`, and `RunStrategy`.

## Merge & Baseline State Machine (normative)

Given incoming trimmed non-empty pill slice `V = compactScores(visible)`, previous visible strip `P` (`lastVisible`), session score log `A` (`session`), and booleans `baselineReady` and `sawEmptyInitial`:

### Phase 1: Baseline Establishment (`!baselineReady`)

1. If `len(V) == 0`:
   - Set `sawEmptyInitial = true`, `hasSnapshot = true`, `latest = nil`.
   - Leave `baselineReady = false`, `P = nil`, `A = nil`.
   - Return (`SnapshotJSON()` returns `{"scores":[]}`, `nil`).
2. If `len(V) > 0` and (`!sawEmptyInitial` or `len(V) > 1`):
   - **Initial History Baseline**: set `P = V`, `baselineReady = true`, `hasSnapshot = true`, `latest = nil`.
   - MUST NOT append `V` to `A` (`A` remains empty).
   - Return (`SnapshotJSON()` returns `{"scores":[]}`, `nil`).
3. If `len(V) == 1` and `sawEmptyInitial`:
   - **First live round after genuinely empty initial strip**: append `V[0]` to `A`, set `P = V`, `baselineReady = true`, `hasSnapshot = true`, `latest = copy(A)`.
   - Return.

### Phase 2: Live Delta Accumulation (`baselineReady == true`)

1. If `len(V) == 0`: preserve `A` and `P`, set `hasSnapshot = true`, return.
2. If `V == P`: clear `pendingVisible`, preserve `A`, return.
3. If `len(P) > len(V)` and `V` is a contiguous sub-window of `P`: ignore partial DOM sample, return.
4. If `len(A) > 0`, `sessionOverlap(P, V) == 0`, and `V` is a contiguous sub-window of `A`: ignore stale window, return.
5. Compute `delta, ok := visibleDelta(P, V)`:
   - If `ok`: append `delta` directly to `A` (do **not** trim trailing values matching `A` so consecutive identical live rounds such as `1.20x`, `1.20x` are preserved), set `P = V`, clear `pendingVisible`.
   - Else if `len(V) == 1` and (`len(A) == 0` or `V[0] != A[len(A)-1]`): append `V[0]` to `A`, set `P = V`, clear `pendingVisible`.
   - Else: apply confirmed-advance resync via `pendingVisible` per **025** (appending confirmed `delta` without trimming consecutive identical values).
6. Set `latest = copy(A)` and `hasSnapshot = true`.

## Empty-Strip Refresh Detection

In `pullPreferredVisible`:
- Non-empty candidates from any preferred source always beat empty (`[]`) candidates.
- If **no** candidate is non-empty, and at least one preferred candidate observed `.payouts-block` with zero `.payout` children (`readScoresJS` returned `"[]"`), `pullPreferredVisible` returns `([]string{}, true)` so `refreshLocked` invokes `mergeVisibleIntoSession([]string{})` (recording `sawEmptyInitial = true` and `hasSnapshot = true` when `!baselineReady`, or preserving state when `baselineReady`).
- When `.payouts-block` is absent (`readScoresJS` returned `""`), `pullPreferredVisible` returns `(nil, false)` and does not mark `hasSnapshot`.

## Strategy Consumption (`RunStrategy`)

- `RunStrategy` continues polling `scores.Refresh(ctx)` + `scores.SnapshotJSON()`.
- While `len(msg.Scores) == 0` (baseline captured, zero live rounds completed), `len(msg.Scores) <= lastLen` holds (`0 <= 0`), so `RunStrategy` performs zero drift checks, zero round-counter increments, zero `prog.Fire` evaluations, and zero bet placements.
- When `len(msg.Scores) > lastLen`, `cur.Rounds += len(msg.Scores) - prevLen`, and `prog.Fire(&cur, strategy.ParseMultipliers(msg.Scores))` evaluates strictly against live post-load rounds.

## CLI Help Surface (`supervisor game scores --help`)

`Long` help text MUST retain **023**/**025** keywords (`instance`, `ready`, `headless`, `Aviator`, `cumulative`, `no longer shown`) and additionally state that recorded scores begin with live rounds completed after the game loads for the current run and exclude prior history displayed on initial load.
