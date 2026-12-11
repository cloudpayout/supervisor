# Research: Historical Aviator Scores (game scores)

**Feature**: `023-historical-scores-for-aviator`  
**Date**: 2026-11-29  
**Inputs**: [spec.md](./spec.md), operator HTML sample (`saved_resource.html` from live Aviator shell), user plan note (MutationObserver + `Runtime.addBinding` + JSON)

## R1: Live DOM contract for history strip

**Decision**: In the Spribe Aviator game document (Aviaport shell inside the launch iframe), visible round multipliers live under `div.payouts-block`; each pill is `div.payout` (often with `ng-star-inserted`). Display text is `textContent` with optional surrounding whitespace and a trailing `x` (e.g. `1.63x`). Collection order is DOM order within `.payouts-block` (left-to-right in the saved sample; maps to spec oldest→newest).

**Rationale**: Operator-supplied HTML shows 66 `.payout.ng-star-inserted` nodes under `.payouts-block` with values like `1.63x`, `3.15x`, `90.90x`. Class `payout` without requiring `ng-star-inserted` keeps stand-in markup simple.

**Alternatives considered**: Query outer page only (rejected: strip is in game iframe). OCR from screenshot (rejected: spec). Single `querySelectorAll('.payout')` on `document` (rejected: too broad).

## R2: MutationObserver + CDP binding transport

**Decision**: After **Aviator ready**, inject a page script in the game frame that (1) reads `.payouts-block` → `.payout` on each change, (2) observes the block with `MutationObserver` (`childList`, `subtree`, `characterData`), and (3) calls the Chrome DevTools **binding** named `supervisorAviatorScores` with a **single-line JSON string** payload. The worker registers `Runtime.addBinding` **before** the first substantive navigation for that browser (same worker start path as cookies + navigate), enables `Runtime` events, and maintains an in-memory **latest snapshot** updated from `bindingCalled` payloads.

**Rationale**: User mandate; matches existing in-page `MutationObserver` pattern in `internal/worker/aviator.go` (demo dismiss) but pushes updates to Go via binding instead of polling. `chromedp` v0.23.0 ships `cdproto/runtime` for `AddBinding` and `BindingCalled` events.

**Alternatives considered**: Go polling `Evaluate` on each `game scores` (rejected: misses spec direction and races UI updates). Unix-socket streaming from page (rejected: bindings are the established CDP bridge). Persisting history in registry (rejected: spec one-shot snapshot from UI).

## R3: JSON payload shape (binding ↔ worker)

**Decision**: UTF-8 JSON objects, one per binding invocation, max **64 KiB** per message.

| Field | Type | Required | Meaning |
|-------|------|----------|---------|
| `v` | number | yes | Schema version `1` |
| `kind` | string | yes | Always `snapshot` for v1 |
| `scores` | string[] | yes | Multiplier display strings in DOM order; may be empty |

Worker rejects malformed JSON, wrong `v`, or non-array `scores` (log only; do not update cache). On valid `snapshot`, replace the cached list atomically.

**Rationale**: Spec needs ordered list; `kind` leaves room for future events without breaking v1 CLI. JSON satisfies user “CDP events MUST interchange information using JSON.”

**Alternatives considered**: Newline-delimited plain text on binding (rejected: user JSON requirement). Protobuf (rejected: no precedent).

## R4: When binding and observer are installed

**Decision**:

1. **Binding registration** (browser-wide): first chromedp setup for the instance, **before** `Navigate` to play URL — `Runtime.enable`, `Runtime.addBinding("supervisorAviatorScores")`, listener for `bindingCalled`.
2. **Observer installation** (game frame): once entry sets registry `entry` to `ready`, attach to the **aviator-next** CDP page target (`^https?://aviator-next\.spribegaming(?:\d+\.click|\.com)` via `pickFirstAviatorNextCDPTarget`) and/or frame-tree fallback per [contracts/aviator-scores-binding.md](./contracts/aviator-scores-binding.md). Re-install is idempotent (`window.__supervisorScoresObs`).
3. **Stand-in**: extend loopback `frame=live` (and minimal `frame=1` if needed) HTML to include `.payouts-block` / `.payout` seeds for CI.

**Rationale**: User: binding “defined before starting the instance.” Observer needs `.payouts-block` in DOM → after ready / frame loaded.

**Alternatives considered**: Register binding only at ready time (rejected: violates ordering). Observer on top document (rejected: payouts live in iframe).

## R5: CLI / worker IPC (`game scores` one-shot)

**Decision**: Extend the existing per-instance capture Unix socket ([003 capture-socket](../003-screenshot-cli/contracts/capture-socket.md)) with admin line `SCORES\n`. Response success: `OK <nbytes>\n` + JSON body `{"scores":["..."]}`. Worker serves `SCORES` under the same mutex as `CAPTURE` (serialize chromedp/socket work). If cache is empty but observer reports zero payouts, return `{"scores":[]}`. If observer never installed or binding cannot produce a snapshot within worker budget, `ERR <reason>`.

**Rationale**: Matches screenshot/watch socket reuse (018, 021). CLI `game scores` dials socket, parses JSON, prints each string on stdout (FR-004), 15s budget like screenshot.

**Alternatives considered**: New socket file (rejected: extra path). CLI reading registry-only (rejected: no history in registry).

## R6: Eligibility and refusal text

**Decision**: CLI checks mirror spec clarifications:

| Condition | Outcome |
|-----------|---------|
| Arity / blank ID | usage, exit `2`, empty stdout |
| Unknown ID | `instance not found: <id>`, exit `1` |
| `state != running` | `instance not running: <id>`, exit `1` |
| `casino.Lookup` game ≠ `aviator` | `game scores failed: <id>: not aviator` (exit `1`) |
| `entry` missing or `entering` | `game scores failed: <id>: aviator not ready` (exit `1`) |
| Socket `ERR` / timeout | `game scores failed: <id>: <reason>`, exit `1` |

Blank `start` (no casino) has no `aviator` game → not aviator.

**Rationale**: Aligns with screenshot exit classes (SC-003); distinguishes not-ready from empty history (FR-006 vs FR-007).

## R7: Output normalization

**Decision**: Emit `strings.TrimSpace` of each `scores[]` element on stdout. Do not strip the `x` suffix or decimal formatting. No prefixes on stdout.

**Rationale**: Saved HTML uses ` 1.63x `; FR-004 wants UI form; trim spaces only.

## R8: Concurrent commands

**Decision**: `SCORES` may run while `CAPTURE` / `WATCH` active; shared mutex orders requests; observer keeps updating cache between calls. No navigation or stop from `SCORES`.

**Rationale**: Spec US1 scenario 4; same as capture serialization.

## R9: Testing strategy

**Decision**: Default `go test ./...` only on loopback stand-in: (1) headless success with seeded payouts, (2) empty `.payouts-block`, (3) refuse paths, (4) `entering` refuse. Optional manual quickstart on live with operator HTML reference. No live gate.

**Rationale**: Constitution + FR-011.

**Alternatives considered**: Vendor saved_resource.html in repo (deferred: use minimal stand-in clone of structure).