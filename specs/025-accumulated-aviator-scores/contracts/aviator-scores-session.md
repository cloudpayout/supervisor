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

`Refresh` MAY probe multiple CDP targets and frames. It MUST merge **at most one** chosen visible strip per call, selected by continuity with `P` (see **Refresh** below). Observer and `Refresh` both call the same merge function.

## Merge (normative)

Given previous visible strip `P` and new visible strip `V` (DOM order). `P` is empty on the first snapshot after Aviator ready.

- If `len(V)==0`, do not clear the session.
- If `V` equals `P`, do not append.
- If `P` still occurs in order inside `V` (stable prefix and suffix, new pills inserted before the tail — live Aviator), append **only** the inserted pills. Pills inserted ahead of surviving older pills are appended oldest → newest.
- Otherwise if a long suffix of `P` equals a prefix of `V` (rolling strip), append the unseen tail. A one-pill overlap against a long window is not a roll and MUST NOT append the rest of `V`.
- MUST NOT append `V` itself when alignment fails.
- If no alignment matches and the newest pill changed, append that one pill only when `V` is not already a contiguous slice of the session.
- If `len(V)` is large and the candidate append is already a contiguous subsequence at the end of `A`, append nothing (full-window replay guard).

Normalize multiplier strings with `strings.TrimSpace`; skip empty pill texts before merge.

## Refresh (normative)

Given candidate strips `C₁…Cₙ` from prioritized `aviatorTargetURL` targets, frame-tree evaluates, and root `readScoresJS`:

1. Let `P` = `lastVisible` at refresh start.
2. Choose `V` = `pickScoreWindow(P, {Cᵢ})`: highest score for prefix overlap with `P`; prefer candidates where `visibleDelta(P, V)` is non-empty and prefix overlap is substantial; tie-break toward longer `V` among equals; if `P` is empty, longest non-empty candidate.
3. Call merge once with `V`. Do not merge every candidate.

Shorter `V` that is already a contiguous sub-window of `P` MUST NOT update `P` or grow `A` (partial/stale read).

## Binding payload (page → worker)

JSON string shape unchanged:

```json
{"v":1,"kind":"snapshot","scores":["2.50x","4.00x"]}
```

The `scores` array in the payload is still the **visible** strip at publish time. Worker MUST merge into session; MUST NOT treat payload as full session unless merge has been applied.

## Output

`SnapshotJSON` and socket responses use **session** order oldest → newest.

## Dedup

Repeated identical visible snapshots must not grow session length. Insertion alignment and rolling-tail alignment satisfy **FR-006**. A full-window re-read MUST NOT be appended again.