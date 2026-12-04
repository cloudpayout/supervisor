---
name: aviator-oopif
description: How Supervisor reaches the live onewin Aviator game inside Spribe OOPIF iframes (aviaport loader, aviator-next game doc) via chromedp/CDP. Use for entry=entering, autocashout, game scores, chromedp.Targets vs frame tree, spribe_probe, evaluateInIsolatedWorld, EvalAwaitPromise, aviator-next vs aviaport, or when DOM works in DevTools but worker scripts see no_pane or evaluate exception.
---

# Aviator OOPIF (live 1win)

Supervisor does **not** drive Aviator from the 1win casino chrome document. The game lives in nested Spribe iframes, often as an **out-of-process iframe (OOPIF)** that may **not** appear in `chromedp.Targets` while still showing up in **`Page.getFrameTree`**.

Load this skill whenever you touch **entry**, **auto-cashout (024)**, **historical scores (023)**, or CDP framing for onewin Aviator.

## Document stack (typical live layout)

```
1win play tab (CDP target, type=page)     …/casino/play/v_spribe:aviator
  └── iframe aviaport.*.click               loader / bridge (often no bet panes, no scores strip)
        └── OOPIF aviator-next.*.click       game UI: .controls app-bet-control, .payouts-block
```

| Layer | URL pattern | Supervisor treats as game? |
|-------|-------------|----------------------------|
| Casino shell | `1win.*` + `v_spribe:aviator` | **No** for DOM automation (`aviatorTargetURL` is false for play URL in tests) |
| Aviaport | `aviaport.` | Game frame URL, but usually **loader only** — do not configure cashout here |
| Aviator-next | `aviator-next` | **Primary** game document (`aviatorTargetPriority` 0) |

Stand-in tests use `SUPERVISOR_PAGE_URL` + `frame=1` / `frame=live` query markers instead of live Spribe hosts.

## Shared CDP probe order (scores + autocashout)

Shared CDP helpers live in `internal/worker/spribe_probe.go`. `internal/worker/scores.go` (`Refresh`) and `internal/worker/autocashout.go` (`evalAutoCashout`) both call them:

1. **`chromedp.Targets`** — `sortTargetsByAviatorPriority` (aviator-next → spribegaming → aviaport). Autocashout skips `aviaport` on the target pass. Attach with `WithTargetID` + **`WithDetachOnCancel`**.
2. **`listPageFrames`** (`Page.getFrameTree` on the **root worker tab**). Scores tries every `aviatorTargetURL` frame in tree order. Autocashout calls **`pickPreferredGameFrame`** once per poll (aviator-next over aviaport, including stand-in `frame=1` / `frame=live`).
3. **`evaluateInIsolatedWorld`:**
   - **Scores read:** short synchronous `readScoresJS` in isolated world `supervisorScores`.
   - **Auto-cashout:** async `setting-autocashout.js` with **`AwaitPromise`** + `MutationObserver` waits (`supervisorAutoCashout`), or `chromedp.EvalAwaitPromise` on a matched CDP target.

Do **not** evaluate long scripts on the 1win top document. Do **not** attach to the play tab without `WithDetachOnCancel` (detaches root target).

## Feature-specific DOM

| Feature | Spec | Key selectors / script |
|---------|------|-------------------------|
| Entry ready (007) | `specs/007-enter-aviator-onewin/` | Shell: `app-root`, canvas, `.header__game-logo`; casino tab for currency/play |
| Historical scores (023) | `specs/023-historical-scores-for-aviator/` | `.payouts-block` → `.payout` |
| Auto cashout (024) | `specs/024-cashout-for-aviator/` | First `.controls app-bet-control`; `internal/worker/scripts/setting-autocashout.js` |
| Wait-and-bet (025) | `specs/025-strategies-for-aviator/` | After `entry=ready`, worker strategy runner uses scores history and `internal/worker/scripts/place-bet.js` (first pane: `.btn.btn-success.bet`) |

Worker lifecycle after session start: `EnterAviator` → optional demo dismiss → **`SetAutoCashout`** → `entry=ready` → scores observer.

## Why `chromedp.Targets` lies (sometimes)

Live logs often show only:

- `https://1win.com/…/v_spribe:aviator` (page)
- service worker

while frame tree lists `aviaport` and `aviator-next`. That is **normal**. Use **frame-tree + isolated world**, or wait until a Spribe **page** target appears, then `WithTargetID` evaluate.

Historical failure modes:

| Symptom | Typical cause |
|---------|----------------|
| `no_aviator_targets` / empty scores | Read ran on root tab only |
| `no_pane` on aviaport | Probing loader iframe, not aviator-next |
| `evaluate exception` every 150ms | Busy-wait script re-entered on same OOPIF frame (use Promise + observer, one eval per poll) |
| `target detached` | `cancel()` on target context without `WithDetachOnCancel` |

## Debug env vars

| Variable | Effect |
|----------|--------|
| `SUPERVISOR_AUTOCASHOUT_DEBUG=1` | Instance log: `cdp target`, `frame_tree pick=`, `step=`, `dom_wait_ms=` |
| `SUPERVISOR_SCORES_DEBUG=1` | Scores refresh instrumentation when enabled in worker (see bug history) |

Logs go to **`supervisor logs <id>`**, not `start` stdout.

## `aviatorTargetURL` filter (`internal/worker/aviator.go`)

Game frame URLs include (case-insensitive): `spribelaunch.com/aviator`, `spribegaming`, `aviaport.`, and `/aviator` on spribe/1win hosts where applicable. **Play URL** `…/v_spribe:aviator` on 1win is **not** the game document for DOM scripts.

## Stand-in vs live

| Environment | CDP behavior |
|-------------|----------------|
| `SUPERVISOR_PAGE_URL` loopback | Often same-process `frame=1`; root frame tree sufficient |
| Live 1win | OOPIF; aviator-next + observers; 90s autocashout budget / 55s DOM wait cap |

Integration tests prove CLI on stand-in; **passing `go test` does not prove live OOPIF target listing**.

## Related artifacts

- Specs: `007-enter-aviator-onewin`, `023-historical-scores-for-aviator`, `024-cashout-for-aviator`
- Bugs: `.specify/bugs/historical-scores-error/` (OOPIF frame-tree reads)
- Code map: [reference.md](reference.md)

## Triage checklist

1. Does log show **`pick=`** or **`step=`** on **`aviator-next`** (not only aviaport)?
2. Is the error **`no_pane`** (DOM not ready / wrong frame) vs **`evaluate exception`** (context/re-entrancy)?
3. After fix, does **`entry=ready`** appear before running `game scores`?

## Additional reference

Longer CDP notes: [reference.md](reference.md)