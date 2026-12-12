# Internal Contract: Aviator Session Score Log (025)

Extends [023 aviator-scores-binding](../../023-historical-scores-for-aviator/contracts/aviator-scores-binding.md). Binding name, DOM selectors, and observer install remain as in **023**.

## Session log (worker)

| Property | Value |
|----------|--------|
| Scope | One supervised instance worker process |
| Start | First merge after Aviator ready (observer and/or `Refresh`) |
| End | Worker shutdown |
| Persistence | None (memory only) |

## Ingest

All paths that produce an ordered visible strip `V` MUST call the same merge (`mergeVisibleIntoSession`):

1. `Runtime.bindingCalled` → parsed `scores` field from snapshot JSON (visible strip at publish time).
2. `readScoresJS` / `Refresh` → JSON array from DOM.

`Refresh` reads the game document the same way auto-cashout does, then merges **at most one** chosen visible strip per call (see **Refresh** below). Observer and `Refresh` both call the same merge function.

## Merge (normative)

Given previous visible strip `P` and new visible strip `V` (DOM order). `P` is empty on the first snapshot after Aviator ready. Session log is `A`.

- If `len(V)==0`, do not clear `A`.
- If `V` equals `P`, do not append.
- Otherwise find the longest core: a contiguous slice of `P` with some head and/or tail removed, that still occurs **in order** inside `V`. Pills in `V` that are not part of that match are the delta.
- Append only that delta. Pills inserted ahead of surviving older pills are appended oldest → newest.
- When `len(P) > 8`, a core shorter than one third of `P` with more than two extra pills is not a window slide. Do not use it.
- MUST NOT append `V` itself when no core matches.
- If no core matches and `V` is a single pill different from the session tail, append that pill only when `V` is not already a contiguous slice of `A`.
- Do not append a delta that is already the end of `A`.
- A shorter `V` that is already a contiguous sub-window of `P` MUST NOT update `P` or grow `A`.
- A full window that is already a contiguous slice of `A`, and that does not overlap `P`, MUST NOT be appended again.
- Update `P` to `V` only when a core matched (including an empty delta) or this was the first snapshot. A failed alignment MUST leave `P` unchanged.
- **Confirmed-advance resync**: If core alignment against `P` fails (and `V` is not already a contiguous slice of `A`), record `V` as a pending candidate without appending or updating `P`. If a subsequent read equals that candidate (a frozen stale strip), do nothing. If a subsequent read aligns with that candidate with a non-empty delta (confirming the live strip is actively advancing), append only that delta, update `P` to the new strip, and clear the pending candidate.

Normalize multiplier strings with `strings.TrimSpace`; skip empty pill texts before merge.

## Background polling (normative)

After Aviator ready (following initial observer install/seed), the worker MUST run a periodic background `Refresh` loop (`pollScores`, every 3s with a 4s per-poll timeout) for the lifetime of the worker context so OOPIF game frames where `Runtime.addBinding` cannot attach continue accumulating rounds when the operator is not invoking `game scores`. Background polls use a non-blocking `TryLock` on the refresh mutex so operator `SCORES` requests are never delayed.

## Refresh (normative)

Candidates, in this order, using a **fresh** `WithTargetID` session (detach on cancel). Do not read through the observer’s long-lived target session.

1. The one CDP page target from `pickFirstAviatorNextCDPTarget` (`^https?://aviator-next\.spribegaming(?:\d+\.click|\.com)`), plus targets noted for that same URL.
2. One frame from the root `Page.getFrameTree` via `pickPreferredGameFrame` with the auto-cashout game-frame predicate (that aviator-next host, or stand-in `frame=live` / `frame=1`). If that frame URL matches a CDP target, evaluate there; also evaluate in isolated world `supervisorScores`.
3. Root document `readScoresJS` last (stand-in / same-process page).

Aviaport, the 1win play tab, and other Spribe hosts are not candidates.

1. Let `P` = `lastVisible` at refresh start.
2. Choose `V` = `pickScoreWindow(P, candidates)`: a candidate whose delta against `P` is non-empty beats an exact copy of `P`. If `P` is empty, use the longest non-empty candidate.
3. Call merge once with `V`. Do not merge every candidate.

## Binding payload (page → worker)

JSON string shape unchanged:

```json
{"v":1,"kind":"snapshot","scores":["2.50x","4.00x"]}
```

The `scores` array in the payload is still the **visible** strip at publish time. Worker MUST merge into session; MUST NOT treat payload as full session unless merge has been applied.

## Output

`SnapshotJSON` and socket responses use **session** order oldest → newest.

## Dedup

Repeated identical visible snapshots must not grow session length. Core alignment satisfies **FR-006**. A full-window re-read MUST NOT be appended again.