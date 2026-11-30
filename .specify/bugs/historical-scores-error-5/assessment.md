# Bug Assessment: Live scores still fail with no visibility into the read path

- **Slug**: historical-scores-error-5
- **Created**: 2026-11-30T06:33:00-06:00
- **Source**: pasted text ("Option 1")
- **Verdict**: valid
- **Severity**: medium

## Report (verbatim or summarized)

**Option 1** from the post–error-4 follow-up: instrument the live `game scores` read path before attempting another functional fix. After `historical-scores-error-4` (approach 3: `entry=ready` after Aviator entry; `Refresh` uses `Runtime.evaluate` on Aviator CDP targets), live onewin Aviator still reports **scores unavailable** (or equivalent refusal) while the operator can confirm `.payouts-block` and `.payout` children in the `aviator-next.spribegaming*.click` document.

The proposed next step is **diagnostic logging**, not another DOM reader variant yet:

1. On each scores read, list **every** Chrome target URL (not only those that pass `aviatorTargetURL`).
2. For each target considered for a read, log **attach** outcome (`gameContext` success vs error).
3. Log the **raw** `Runtime.evaluate` return string and any evaluate error.
4. Log why `hasSnapshot` remains false after `Refresh` (no targets, attach failures, empty evaluate, JSON parse failure, etc.).

Branch decisions from that log:

| Observation | Next fix direction |
|---------------|-------------------|
| No `aviator-next` target listed | Frame-tree / target discovery (approach 3 in follow-up list) |
| Target listed but attach error | CDP session / context attach |
| Attach OK, evaluate `""` while pills visible | DOM pierce / shadow walk (error-4 approach 4) or wrong execution context |
| Valid JSON array but CLI still errors | Socket / `SnapshotJSON` gate |

## Symptom

Live Aviator instance reaches `entry=ready` (after error-4), but `game scores <id>` still fails. The operator sees the history strip in DevTools on the Spribe iframe. Expected: either printed multipliers or **actionable** instance-log detail explaining which step failed. Actual: opaque `scores unavailable` / `aviator not ready` with no per-target read trace.

## Reproduction

1. Build supervisor with `historical-scores-error-4` fix applied.
2. `supervisor start` with a live onewin Aviator session (not `SUPERVISOR_PAGE_URL`).
3. Wait until `status` shows `entry=ready`.
4. Run `supervisor game scores <instance-id>`.
5. Observe failure; inspect instance log — no structured breakdown of targets, attach, or evaluate results.

[NEEDS CLARIFICATION: exact CLI error string on the failing live run after error-4 — `aviator not ready` vs `scores unavailable`.]

## Suspected Code Paths

- `internal/worker/scores.go:244-263` — `Refresh` iterates `chromedp.Targets`, filters with `aviatorTargetURL`, calls `gameContext` and `readScores`; failures are silent (`continue`).
- `internal/worker/scores.go:266-282` — `readScores` returns `false` on evaluate error, empty string, or JSON unmarshal failure; no logging.
- `internal/worker/scores.go:78-86` — `SnapshotJSON` returns `aviator not ready` when `!hasSnapshot` after a failed `Refresh`.
- `internal/worker/run.go:158-161` — capture `Scores` handler calls `scores.Refresh(taskCtx)` then `SnapshotJSON()`.
- `internal/worker/scores.go:566-579` (`aviator.go`) — `aviatorTargetURL` filter may skip relevant targets if URL shape differs from live.
- `internal/worker/capture.go:126-138` — socket surfaces worker error as `ERR <message>` to CLI.
- `internal/cli/game_scores.go:89-94` — CLI wraps socket errors as `game scores failed`.

## Root Cause Hypothesis

The functional read path may be failing for several distinct reasons (wrong target set, failed attach, evaluate on empty/wrong document, or snapshot gate). The implementation **discards** that evidence: `Refresh` and `readScores` use early `continue` / `return false` without writing to the instance log. Operators and developers cannot distinguish “no Spribe target” from “evaluate returned empty on the correct target” without attaching a debugger. Confidence: **high** for the observability gap; **low** for which live failure mode applies until instrumentation is run once.

## Proposed Remediation

**Preferred**: Add **opt-in** scores read diagnostics controlled by environment variable `SUPERVISOR_SCORES_DEBUG=1` (worker process only, consistent with `SUPERVISOR_PAGE_URL` test overrides). When set, on each `Refresh` invoked from the capture `Scores` handler:

1. Log `scores refresh begin` once per request (include target count from `chromedp.Targets`).
2. For **all** targets: log `target url=<url> type=<type> aviator_match=<bool>`.
3. For each target with `aviator_match=true`: log `scores attach target_id=…` and `ok` or `err=<one line>`.
4. For each attach that proceeds: log `scores evaluate raw=<truncated>` or `scores evaluate err=<one line>`; cap raw length (e.g. 256 bytes) to avoid log blow-up; redact secrets via existing `logfmt.Redact`.
5. If `Refresh` returns false: log `scores refresh miss reason=<summary>` (e.g. `no_aviator_targets`, `all_evaluate_empty`, `json_parse_failed`).
6. If `SnapshotJSON` fails with `!hasSnapshot`: log `scores snapshot none` at notice level when debug is on.

Thread the instance `*logfmt.FileLog` (or a narrow `func(string)` debug hook) into `ScoresBinding` at construction in `Run`, so lines land in the same instance log as `entry ready` and are visible via existing test `debugLog` helpers.

Do **not** change DOM logic, ready timing, or binding behavior in this fix — diagnostics only.

**Alternatives**:

- **Always-on notice logs** for failed reads — simpler but noisy in production; prefer env gate.
- **CLI-side debug** — insufficient; attach and evaluate run only in the worker.
- **One-shot `supervisor game scores --debug`** — would require socket protocol extension; env on worker is smaller scope.

**Files likely to change**:

- `internal/worker/scores.go` — debug logging in `Refresh` / `readScores`; optional `SetScoresDebug` or constructor field on `ScoresBinding`
- `internal/worker/run.go` — pass sink into scores binding when `SUPERVISOR_SCORES_DEBUG` is set
- `tests/unit/` or `internal/worker/` — unit test that mock/log capture records target lines when env set (no Chrome required if hook is injectable)

**Tests to add or update**:

- Unit test: with a fake log sink and stubbed target list / evaluate outcomes, assert log lines contain URL, attach error, and evaluate raw snippet.
- Integration: optional — run stand-in with `SUPERVISOR_SCORES_DEBUG=1`, `game scores`, assert instance log contains `scores refresh` and at least one `target url=` line (does not assert live URLs).

## Risks & Considerations

- Log volume if debug left on in long-running instances — mitigate with per-request logging only on `SCORES` socket calls, not on background observer poll.
- Target URLs may contain session query parameters — rely on `logfmt.Redact` and cookie secret list.
- Diagnostics do not fix live scores; they unblock choosing among DOM pierce, frame tree, or target URL filter changes.
- No change to operator-facing success path when debug is off.

## Open Questions

- [NEEDS CLARIFICATION: After error-4, does live `status` show `entry=ready` while only `game scores` fails, or does entry regress?]
- [NEEDS CLARIFICATION: Does the live CDP target list include multiple `spribegaming` frames (aviaport vs aviator-next) and which URL does evaluate currently hit?]