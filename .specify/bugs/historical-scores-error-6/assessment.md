# Bug Assessment: Live game scores need OOPIF frame-tree read when GetTargets omits Spribe

- **Slug**: historical-scores-error-6
- **Created**: 2026-11-30T07:18:00-06:00
- **Source**: pasted text (retrospective; live incident + fix on branch `historical-scores`)
- **Verdict**: valid
- **Severity**: high

## Report (verbatim or summarized)

After `historical-scores-error-4` (decouple `entry=ready` from binding; evaluate-at-call on CDP targets) and `historical-scores-error-5` (diagnostics + socket reliability work), **live onewin Aviator** still failed `supervisor game scores <id>` while DevTools showed `.payouts-block` / `.payout` in `aviator-next.spribegaming*.click`.

Observed during the incident:

1. **Client** sometimes reported `read unix …sock: i/o timeout` even though instance logs already contained a full `scores refresh` in the same second (handler hung before replying on the socket).
2. **Client** sometimes responded quickly with `aviator not ready` after socket fixes.
3. **`SUPERVISOR_SCORES_DEBUG=1`** on the worker logged:
   - `target_count=2` — only 1win play tab + a **service worker**
   - `aviator_match=false` on the 1win play URL (expected)
   - `scores evaluate label=root raw=`
   - `scores refresh miss reason=no_aviator_targets`
   - `scores snapshot none`
4. **Success path** after implementation: frame-tree logging shows `spribegaming` URLs; isolated-world or target evaluate returns JSON multipliers; `game scores` prints lines on stdout.

Project skill capturing reason (3): `.cursor/skills/aviator-oopif-scores-read/`.

## Symptom

**Expected:** With `entry=ready`, `game scores` prints visible historical multipliers from the Spribe document.

**Actual (before fix):** Socket hang (`i/o timeout`) or fast `aviator not ready` with logs proving **no Spribe CDP target** in `GetTargets` and **empty root evaluate**, despite pills visible in the OOPIF.

## Reproduction

1. Build supervisor from `historical-scores` worktree; `SUPERVISOR_SCORES_DEBUG=1 ./supervisor start` with live onewin Aviator session (not stand-in).
2. Wait for `entry ready` in registry / logs (`scores socket handler v2` in log after worker start).
3. `./supervisor game scores <id>` using the **same binary** used for `start`.
4. **Before fix:** i/o timeout and/or `aviator not ready`; log shows `no_aviator_targets`.
5. **After fix:** scores on stdout or clear `scores frame url=` + `scores refresh hit source=frame` in log.

## Suspected Code Paths

| Location | Role |
|----------|------|
| `internal/worker/scores.go` — `Refresh`, `readScores`, `readScoresFrameTree`, `mergeScoreTargets`, `noteTarget` | Scores read path; frame tree + target merge |
| `internal/worker/scores.go` — `SnapshotJSON`, `scoresDebug()` | Deadlock when logging under mutex → socket hang |
| `internal/worker/scores.go` — `RegisterScoresBinding` + `ListenBrowser` | Discover Spribe targets when `GetTargets` lags |
| `internal/worker/run.go` — `pollKnownTargets`, `RequestSnapshot`, worker notice `scores socket handler v2` | Target poll + bounded SCORES handler |
| `internal/worker/capture.go` — `serveScoresConn` | SCORES no longer shares capture mutex |
| `internal/worker/aviator.go` — `aviatorTargetURL`, `aviatorTargetPriority` | Which URLs/frames qualify |
| `internal/browser/chromedp.go` | Site-isolation flags; does not remove OOPIF as separate documents |

## Root Cause Hypothesis

**Layer A — socket (confidence: high):** With debug enabled, `SnapshotJSON` held `ScoresBinding.mu` and called `scoresDebug()`, which re-locked `mu` → handler goroutine blocked forever → no `ERR`/`OK` line → CLI `i/o timeout`. Separately, SCORES behind the capture mutex could stall behind screenshot work.

**Layer B — wrong document (confidence: high):** Live history lives in **OOPIF** `aviator-next` (and/or `aviaport`), not the 1win tab. `chromedp.Targets` / `target.GetTargets` on the incident often returned **only two targets** (top page + service worker). `readScoresJS` on the root tab cannot read cross-origin iframe DOM via `contentDocument`. Hence `no_aviator_targets` and empty `raw=` even when DevTools shows the strip.

**Layer C — discovery (confidence: medium):** Spribe targets may appear in `Page.getFrameTree` and via `target.EventTargetCreated` before or without stable listing in `GetTargets`. Without `ListenBrowser`, periodic target poll, and **frame-tree isolated-world evaluate**, the worker never attached reads to the game document.

## Proposed Remediation

**Preferred (implemented on branch; encode as regression contract for error-6 fix/test):**

1. **Never deadlock on SCORES:** `SnapshotJSON` copies `hasSnapshot`, `debug`, and `latest` under lock, unlocks, then logs `scores snapshot none`. Add `TestSnapshotJSONDoesNotDeadlockWithDebug`.
2. **Socket responsiveness:** `serveScoresConn` does not take the capture mutex (CAPTURE only). `RequestSnapshot` runs bounded `Refresh` + `SnapshotJSON` synchronously within `scoresRefreshHandler` / `ScoresSocketBudget`.
3. **Target discovery:** `chromedp.ListenBrowser` on `EventTargetCreated` / `EventTargetInfoChanged` → `noteTarget` for `aviatorTargetURL` matches; background `pollKnownTargets` merges into `knownTargets` via `mergeScoreTargets`.
4. **OOPIF read:** After target iteration, `readScoresFrameTree`: `Page.getFrameTree` on root, log `scores frame url=`, for matching frames run `Page.createIsolatedWorld` + `Runtime.evaluate` with `readScoresJS`; store snapshot on non-empty JSON array. Keep ephemeral `WithTargetID` evaluate per listed target (priority `aviator-next` first).
5. **Operability:** Log `scores socket handler v2` at worker start; require **stop → start** with rebuilt binary (`start` spawns `os.Args[0] worker run`).
6. **Docs:** Project skill `.cursor/skills/aviator-oopif-scores-read/SKILL.md` for future triage.

**Alternatives not chosen:**

- `--disable-web-security` — rejected (out of scope, unsafe).
- Binding-only / observer-only read — insufficient when `addBinding` misses existing iframe context (errors 1–3).
- DOM pierce on root only — fails when game is strictly OOPIF and targets are absent from `GetTargets`.

**Files likely to change** (already touched in incident branch; formalize in fix.md):

- `internal/worker/scores.go`
- `internal/worker/run.go`
- `internal/worker/capture.go`
- `internal/worker/scores_snapshot_test.go`, `scores_request_test.go`, `scores_debug_test.go`
- `tests/unit/game_scores_test.go` (socket no-snapshot fast path)
- Optional: `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md` (read path: targets + frame tree)
- `.cursor/skills/aviator-oopif-scores-read/` (operational knowledge)

**Tests to add or update:**

- Keep existing unit deadlock + socket tests green.
- Integration: stand-in still passes `TestGameScoresHeadlessSeeded` (target/frame path must not regress loopback).
- **Gap (live-only):** no CI proof of OOPIF frame read — document manual check: log must show `scores frame url=…spribegaming…` and stdout multipliers after `game scores`.

## Risks & Considerations

- **Isolated world** may not see all game DOM in every Chrome build; retain `WithTargetID` path when targets appear in `GetTargets`.
- **Log volume** with `SUPERVISOR_SCORES_DEBUG=1`; keep env-gated.
- **Worker binary drift:** operator must use one rebuilt `supervisor` for `start` and `game scores`.
- Background `InstallAviatorScoresObserver` may still log `scores unavailable` after 60s without affecting successful frame/target read.

## Open Questions

- [NEEDS CLARIFICATION: Whether CI should add a multi-frame stand-in that simulates OOPIF-only scores without a Spribe target URL in `GetTargets`.]
- [NEEDS CLARIFICATION: Contract update for 022 — frame-tree read as normative for live vs optional fallback.]