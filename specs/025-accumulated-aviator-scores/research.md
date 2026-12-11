# Research: Accumulated Aviator Scores (025)

## R1: Where to accumulate (Go vs page)

**Decision**: Merge in Go inside `ScoresBinding` on every ingest path (binding `Apply` and `readScores` / `Refresh`).

**Rationale**: Both paths already converge on `[]string` visible snapshots. Single merge function avoids duplicating session state in JS and Go. Observer script stays focused on publishing visible strip; no change to binding name or JSON schema version.

**Alternatives considered**: Page-side `__supervisorScoresSession` in `installScoresObserverJS` (rejected: `Refresh` bypasses observer; two sources of truth). Persist session in registry file (rejected: spec out of scope).

## R2: Merge algorithm (visible strip delta)

**Decision**: Merge using **previous visible strip** `P` (`lastVisible`) and new visible strip `V`. Keep the longest in-order core of `P` still present in `V` and append only the other pills. See [contracts/aviator-scores-session.md](./contracts/aviator-scores-session.md).

**Rationale**:

- **Stand-in rolling cap**: `P=[2.0x,3.0x]`, `V=[2.0x,3.0x,4.0x]` → core is the first two pills → append `4.0x`.
- **Live insert or multi-pill slide** (observed 2026-12-04): the window can insert before a stable tail or drop many head pills between `game scores` calls. A four-pill drop limit left the session on the first window. The longest core still appends only the new pills.
- **Session-only suffix overlap** (`A` vs `V`) is insufficient on live and is **unsafe** when `k=0` because `V[k:]` is the full array in Go.

**Alternatives considered**: Session-only suffix overlap (rejected after live: misses inserts and duplicated full windows). Cap the slide at four pills (rejected: list stopped updating). Replace when `len(V) < len(P)` (rejected: loses dropped head from session). Hash round IDs (rejected: not in DOM).

**Edge handling**:

- First observation: `A` empty → append all of `V`.
- Identical consecutive snapshots: no append.
- Full strip republish / zero alignment: no bulk append; single tail pill only if newest pill changed and `V` is not already contiguous in `A`.
- Large candidate equal to an existing contiguous slice of `A`: drop append (blocks full-block replay).

## R8: Live `.payouts-block` update pattern

**Decision**: Treat every live update as a window slide against `P`: longest in-order core, append the unmatched pills in `V`. That covers insert-before-suffix, head drop, and a slide of many pills.

**Evidence**: Operator `instance.log` showed repeated blocks of the same ~30 multipliers when merge used zero-overlap full append; after inserts were handled, new rounds recorded without block replay.

**Alternatives considered**: Assume only tail rolls (rejected: contradicts live DOM). Reverse DOM order (rejected: **023** binding contract is oldest→newest).

## R9: `Refresh` multi-target reads

**Decision**: Read only the auto-cashout game document: `pickFirstAviatorNextCDPTarget` on a fresh session, one `pickPreferredGameFrame` (`autocashoutGameFrameURL`), then the root document. **`pickScoreWindow(P, candidates)`** keeps a strip that adds pills over an exact copy of `P`.

**Rationale**: “First non-empty aviator-next target” kept returning the strip from load and never consulted the frame that was updating. Walking every `aviatorTargetURL` (including Aviaport) mixed in a loader strip that does not move. Reusing the observer’s long-lived target session also repeated the first read.

**Alternatives considered**: Longest visible array (rejected: stale/cache DOM). Merge every target in one `Refresh` (rejected: multiplied duplicates). First non-empty aviator-next target only (rejected: list stopped updating).

## R3: When the session log starts and resets

**Decision**: Session log is empty at `ScoresBinding` creation; first merge after **Aviator ready** when observer runs and/or first successful `Refresh`. No carry-over across workers (new `start` ⇒ new worker ⇒ empty log).

**Rationale**: Matches **FR-004** / **FR-005**. `entry=ready` already gates CLI; observer install is post-ready in `run.go`.

**Alternatives considered**: Start at first binding registration before navigate (rejected: pre-ready DOM not trustworthy). Seed from initial DOM at ready (accepted as first merge event).

## R4: Socket and CLI surface

**Decision**: No new socket verb; amend semantics of existing `SCORES` body per [contracts/scores-socket.md](./contracts/scores-socket.md). CLI unchanged except help strings.

**Rationale**: **025** explicitly keeps command and eligibility; operators and scripts keep dialing `SCORES`.

**Alternatives considered**: `SCORES FULL\n` (rejected: unnecessary protocol fork).

## R5: Stand-in rolling history for tests

**Decision**: Extend loopback stand-in `payoutsHTML` / `/supervisor-history` sync script with query-driven **visible cap** (e.g. `historyVisibleCap=2`): server holds full round list; periodic sync replaces DOM with only the last N multipliers while rounds accumulate.

**Rationale**: Proves **SC-001** without live casino. Reuses existing `supervisorSyncHistory` interval pattern in `onewin_helpers_test.go`.

**Alternatives considered**: Manual DOM removal in test via CDP (rejected: brittle, slower). Separate static HTML fixture (rejected: cannot simulate time series).

## R6: Payload size ceiling

**Decision**: **No** fixed byte cap on session `SCORES` JSON (**FR-012**). Remove **023** `maxScoresJSON` enforcement on session snapshot output, binding storage of merged session, `serveScoresConn`/`ReadScoresResponse`, and per-event caps that would drop or reject accumulated history.

**Rationale**: Session accumulation is the product goal; a 64 KiB ceiling would truncate long runs and contradict "all scores up to that moment." Operator-facing limits remain time budgets (15s CLI) and process memory.

**Alternatives considered**: Keep 64 KiB (rejected: operator request). Truncate oldest when large (rejected: violates FR-002/FR-003). Stream on socket (rejected: new protocol). Much higher cap only (rejected: arbitrary; prefer no product cap).

## R7: **023** documentation reconciliation

**Decision**: During implement, add a short **Amendment** subsection to `specs/023-historical-scores-for-aviator/spec.md` pointing to **025** for session semantics (visible-only assumption superseded for `game scores` output).

**Rationale**: Avoid contradictory Spec Kit traces per checklist note in **025** specify.

**Alternatives considered**: Silent override (rejected: violates Principle I traceability).