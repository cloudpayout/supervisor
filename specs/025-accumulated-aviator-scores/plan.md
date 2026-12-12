# Implementation Plan: Accumulated Aviator Scores (game scores session history)

**Branch**: `feature/no-limits-historical-scores` | **Feature directory**: `specs/025-accumulated-aviator-scores` | **Date**: 2026-12-04 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/025-accumulated-aviator-scores/spec.md` (slug: `historical-scores-for-aviator-2`). Extends [023](../023-historical-scores-for-aviator/spec.md): same `supervisor game scores` command and `SCORES` socket; snapshot semantics change from **visible strip only** to **session log since Aviator ready**.

## Summary

Keep **023** transport and CLI eligibility unchanged. Extend worker `ScoresBinding` to maintain an in-memory **session score log** (ordered multipliers) for the current instance run. Each visible-strip observation (binding push or `Refresh` DOM read) **merges** into the log via **insertion-aware** rules (live strip) plus **rolling-tail** rules (capped strip); pills removed from the UI strip do **not** remove entries from the log. Full-window re-reads and stale partial DOM samples must not duplicate the session. `SnapshotJSON` / `SCORES` return the full session log. Update `game scores` help to describe cumulative output. Stand-in gains a rolling-history variant (visible cap &lt; rounds emitted) plus integration test **US1**. Cross-reference **023** spec assumption (visible-only) when implementing.

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, constitution)

**Primary Dependencies**: Unchanged from **023** — `chromedp` (bindings, evaluate, frame tree), existing `internal/worker/scores.go` observer + `readScoresJS`, capture socket in `internal/worker/capture.go`, CLI `internal/cli/game_scores.go`

**Storage**: No registry change. Session log lives only in `ScoresBinding` for the worker process lifetime; cleared on worker shutdown / new instance.

**Testing**: `go test ./...`. New unit tests for merge/dedup helper. Integration test for rolling strip (stdout line count &gt; visible pill count). Existing `game_scores_*` tests must remain green (empty history, refusal, help).

**Target Platform**: Linux and WSL2

**Project Type**: CLI `cmd/supervisor`

**Performance Goals**: **15s** CLI budget and **10s** worker `SCORES` budget unchanged (**023**). Session log merge is O(n) on strip length per event; stand-in sessions are small.

**Constraints**: **No** maximum JSON or session-log size for `SCORES` / `game scores` (**025** lifts **023**'s 64 KiB cap). Remove or bypass `maxScoresJSON` checks on session snapshot marshal, socket write, and CLI read for this path. No navigate/stop on success. Mutex with `CAPTURE` unchanged. Recording starts at **Aviator ready**. Practical limits are memory and the 15s CLI deadline only.

**Scale/Scope**: ~80–150 LOC in `scores.go` (merge + snapshot semantics); ~30 LOC CLI help; stand-in helper + one integration test file or case; three contract deltas under `specs/025/.../contracts/`.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec **025** + this plan; amends behavior documented relative to **023** |
| II. CLI as the Operator Interface | Pass | Same operator command; help text update only |
| III. Multiple Browser Instances | Pass | Session log per worker / instance |
| IV. Supervisor Owns the Run | Pass | Read-only output; no script handoff |
| V. Named Casinos and Games Only | Pass | Aviator-only eligibility unchanged |
| Technical: Go, chromedp | Pass | In-process merge; no new secrets |
| Delivery: default tests off live | Pass | Rolling-strip test on loopback stand-in |

**Post–Phase 1 re-check**: Pass. [research.md](./research.md) fixes merge algorithm and ingest paths. [data-model.md](./data-model.md) adds session log fields. Contracts document socket/binding semantics delta.

## Project Structure

### Documentation (this feature)

```text
specs/025-accumulated-aviator-scores/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── cli.md
│   ├── scores-socket.md
│   └── aviator-scores-session.md
└── tasks.md             # /speckit-tasks — not created here
```

### Source Code (repository root)

```text
internal/worker/
├── scores.go              # session log, merge on Apply + readScores, SnapshotJSON
└── scores_merge_test.go   # unit: rolling strip, dedup, first snapshot

internal/cli/
└── game_scores.go         # Long/Short help: cumulative session history

tests/integration/
├── onewin_helpers_test.go # optional historyCap / rolling history for stand-in
└── game_scores_accumulated_test.go   # US1: dropped pill still in stdout
```

**Structure Decision**: Extend **023** modules in place; no new socket line or CLI subcommand.

## Design

### Accumulation flow

```mermaid
flowchart LR
  subgraph ingest [Ingest paths]
    O[MutationObserver publish]
    R[Refresh readScoresJS]
  end
  subgraph worker [ScoresBinding]
    M[mergeVisibleIntoSession]
    S[session []string]
  end
  subgraph out [Output]
    J[SnapshotJSON]
    SOCK[SCORES socket]
    CLI[game scores stdout]
  end
  O --> M
  R --> M
  M --> S
  S --> J --> SOCK --> CLI
```

### Merge rule (canonical)

Normative text: [contracts/aviator-scores-session.md](./contracts/aviator-scores-session.md).

On each ingest, compare **previous visible strip** `P` (`lastVisible`, empty on first snapshot) with new visible strip `V` (DOM order, oldest→newest):

1. If `V` is empty, do not truncate the session log `A`.
2. If `V` equals `P`, no append.
3. Take the longest contiguous core of `P` that still occurs in order inside `V` after dropping a head and/or a tail. Append only the pills in `V` outside that match. A core shorter than one third of a long `P`, with more than two extras, is ignored.
4. Never append all of `V` when no core matches.
5. Update `P` only when alignment matched or this was the first snapshot. If `P` falls completely behind after a gap, resync `P` only once a second read confirms the new window is advancing (non-empty delta against the pending candidate), appending only that delta.

**Implementation note (live bugfix)**: naive `A[len(A)-k:] == V[:k]` with `k=0` in Go implies `V[0:]`, i.e. the **full** strip—this caused repeated ~30-line blocks; **FR-013** forbids that. Stopping after a four-pill slide left the session stuck on the first window. Exiting `InstallAviatorScoresObserver` after the first snapshot without a background poller also let OOPIF sessions fall behind when idle (**FR-015**); `pollScores` now refreshes every 3s via non-blocking `refreshMu.TryLock()`.

### Refresh candidate selection

`Refresh` uses the auto-cashout game document, not every Spribe target: one `pickFirstAviatorNextCDPTarget` read on a fresh session, one `pickPreferredGameFrame` read (`autocashoutGameFrameURL`), then the root document. **`pickScoreWindow(lastVisible, candidates)`** keeps a candidate that adds pills over an exact copy of `P`. Merge **once**. Aviaport is not a candidate.

**Reset**: New `ScoresBinding` or explicit reset when worker begins Aviator scores recording after `entry=ready` (session empty).

### What changes from **023**

| Area | **023** | **025** |
|------|---------|---------|
| `storeSnapshot` / `Apply` | Replace `latest` | Merge visible into `session`; `latest` may mirror session for compat |
| `readScores` / `Refresh` | Replace `latest` with DOM | Merge DOM into `session` |
| `SnapshotJSON` | Returns `latest` | Returns full `session` |
| Binding JSON `scores` | Visible strip only | Full session log (same schema) |
| CLI help | One-shot snapshot | Cumulative since **Aviator ready** |

Socket wire format unchanged: `{"scores":[...]}`.

## Complexity Tracking

> No constitution violations requiring justification.

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| — | — | — |