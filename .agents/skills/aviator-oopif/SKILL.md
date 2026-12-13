---
name: aviator-oopif
description: How Supervisor reaches the live onewin Aviator game inside Spribe OOPIF iframes (aviaport loader, aviator-next game doc) via chromedp/CDP. Use for entry=entering, autocashout, game scores, chromedp.Targets vs frame tree, spribe_probe, evaluateInIsolatedWorld, EvalAwaitPromise, aviator-next vs aviaport, a frozen .payouts-block, duplicate score blocks, scores that stop updating, or when DOM works in DevTools but worker scripts see no_pane or evaluate exception.
---

# Aviator OOPIF (live 1win & Brazino)

Supervisor does **not** drive Aviator from the outer casino chrome document (`1win.com` or `www.brazino777.mx/game/aviator`). The game lives in nested Spribe iframes, often as an **out-of-process iframe (OOPIF)** that may **not** appear in `chromedp.Targets` while still showing up in **`Page.getFrameTree`**.

Load this skill whenever you touch **entry**, **auto-cashout (024)**, **historical scores (023 / 025)**, or CDP framing for onewin Aviator.

## Document stack (typical live layout)

```
1win play tab (CDP target, type=page)     …/casino/play/v_spribe:aviator
  └── iframe aviaport.*.click               loader / bridge (no bet panes; a scores strip here is frozen)
        └── OOPIF aviator-next.*.click       game UI: .controls app-bet-control, .payouts-block
```

| Layer | URL pattern | Supervisor treats as game? |
|-------|-------------|----------------------------|
| Casino shell | `1win.*` + `v_spribe:aviator` | **No** for DOM automation (`aviatorTargetURL` is false for play URL in tests) |
| Aviaport | `aviaport.` | Loader frame — do not configure cashout or read `.payouts-block` here. **Does** host the live account balance (`.header .header__balance`) for `session info` (028) |
| Aviator-next / Aviator-demo | `aviator-next` / `aviator-demo` | **Primary** game document (`aviatorTargetPriority` 0) |

Stand-in tests use `SUPERVISOR_PAGE_URL` + `frame=1` / `frame=live` query markers instead of live Spribe hosts.

## Shared CDP probe order (scores + autocashout)

Shared CDP helpers live in `internal/worker/spribe_probe.go`. Scores (`Refresh`) and auto-cashout (`evalAutoCashout`) use the **same game document**. Do not scan every `aviatorTargetURL` host.

1. **One CDP page target:** `pickFirstAviatorNextCDPTarget` — `type=page` and `^https?://aviator-(?:next|demo)\.spribegaming(?:\d+\.click|\.com)(?:[:/?#]|$)`. Attach with `WithTargetID` + **`WithDetachOnCancel`** on a **new** context.
2. **One frame:** `listPageFrames` (`Page.getFrameTree` on the **root worker tab**), then **`pickPreferredGameFrame`** once with `autocashoutGameFrameURL` (that aviator-next host, or stand-in `frame=live` / `frame=1`). If the frame URL matches a CDP target, evaluate there; also `evaluateInIsolatedWorld`.
3. **Root document** last (loopback stand-in / same-process page).

`aviatorTargetURL` still matches **aviaport** and other Spribe hosts. Those are not score or cashout documents. Aviaport can keep a `.payouts-block` that never moves.

Evaluate:

- **Scores read:** short synchronous `readScoresJS`. On a frame, isolated world `supervisorScores`. Each target read is `pullVisibleEphemeral` — a fresh session. The observer’s long-lived `gameContext` is only for `bindingCalled`.
- **Scores observer:** `installScoresInTargets` arms the observer on that one aviator-next target only. `noteTarget` records only `aviatorNextCDPTargetURL`. If no such target exists yet, return `wait` so the stand-in can install on the root document.
- **Auto-cashout:** async `setting-autocashout.js` with **`AwaitPromise`** + `MutationObserver` waits (`supervisorAutoCashout`), or `chromedp.EvalAwaitPromise` on a matched CDP target.

When more than one of those reads is non-empty, `pickScoreWindow` keeps the strip that **adds pills** over an exact copy of `lastVisible`. First-non-empty and longest-array both select a frozen strip.

Do **not** evaluate long scripts on the 1win top document. Do **not** attach to the play tab without `WithDetachOnCancel` (detaches root target).

## Sliding history strip (025)

`.payouts-block` is a window, not the session log. Between reads it may insert pills, drop the head, drop the tail, or slide by many rounds. Normative merge: `specs/025-accumulated-aviator-scores/contracts/aviator-scores-session.md`.

When changing the read or the merge:

- Compare the new strip to **`lastVisible`**, not only to the tail of the session. A stable tail means suffix overlap with the session is zero while new pills are still in the window.
- Keep the longest in-order core of the previous strip that still appears in the new one, and append only the pills outside that core. A core that is a small fraction of a long strip is not the same window.
- A failed alignment appends nothing and leaves `lastVisible` unchanged. In Go, `s[0:]` is the **entire** slice — using that as the “unseen tail” replays the whole window on every read.
- Do not cap how many pills may enter or leave between reads. Several rounds can land between `game scores` calls; a small cap freezes the log on the first window.

## Feature-specific DOM

| Feature | Spec | Key selectors / script |
|---------|------|-------------------------|
| Entry ready (007) | `specs/007-enter-aviator-onewin/` | Shell: `app-root`, canvas, `.header__game-logo`; casino tab for currency/play |
| Historical scores (023, session log 025) | `specs/023-historical-scores-for-aviator/`, `specs/025-accumulated-aviator-scores/` | `.payouts-block` → `.payout`; session is the log, the strip is only the latest window |
| Auto cashout (024) | `specs/024-cashout-for-aviator/` | First `.controls app-bet-control`; `internal/worker/scripts/setting-autocashout.js` |
| Bet amount (031) | `specs/031-bet-amount-for-aviator/` | First `.controls app-bet-control` → `.spinner.big .input input`; `internal/worker/scripts/setting-bet-amount.js` (`SetBetAmount`) and per-round `VerifyBetPane` |
| Wait-and-bet (027) | `specs/027-strategies-for-aviator/` | After `entry=ready`, worker strategy runner uses scores history and `internal/worker/scripts/place-bet.js` (first pane: `.btn.btn-success.bet`) |
| Balance (028) | `specs/028-balance/` | `aviaport.spribegaming.com` only: `.header .header__balance span:nth-child(1)` & `span:nth-child(2)`; `internal/worker/scripts/read-balance.js`, isolated world `supervisorBalance` |

Worker lifecycle after session start: `EnterAviator` → optional demo dismiss → **`SetAutoCashout`** → **`SetBetAmount`** → `entry=ready` → scores observer + `RunStrategy` (`VerifyBetPane`).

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
| Scores stay on the first window | Read walked `aviatorTargetURL` (aviaport’s frozen strip), took the first non-empty aviator-next target, or reused the observer’s long-lived target session |
| Same ~30 multipliers appended again | Merge treated zero overlap as “append the rest”, and `s[0:]` is the whole strip |
| `evaluate exception` every 150ms | Busy-wait script re-entered on same OOPIF frame (use Promise + observer, one eval per poll) |
| `target detached` | `cancel()` on target context without `WithDetachOnCancel` |

## Debug env vars

| Variable | Effect |
|----------|--------|
| `SUPERVISOR_AUTOCASHOUT_DEBUG=1` | Instance log: `cdp target`, `frame_tree pick=`, `step=`, `dom_wait_ms=` |
| `SUPERVISOR_BETAMOUNT_DEBUG=1` | Instance log: `betamount:` `cdp target`, `frame_tree pick=`, `step=`, `dom_wait_ms=` (also enabled when `SUPERVISOR_AUTOCASHOUT_DEBUG=1`) |
| `SUPERVISOR_SCORES_DEBUG=1` | Scores refresh instrumentation when enabled in worker (see bug history) |
| `SUPERVISOR_BALANCE_DEBUG=1` | Instance log: `aviaport` target/frame picks and eval errors for `session info` balance |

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

- Specs: `007-enter-aviator-onewin`, `023-historical-scores-for-aviator`, `024-cashout-for-aviator`, `025-accumulated-aviator-scores`
- Bugs: `.specify/bugs/historical-scores-error/` (OOPIF frame-tree reads)
- Code map: [reference.md](reference.md)

## Triage checklist

1. Does log show **`pick=`** or **`step=`** on **`aviator-next`** (not only aviaport)?
2. Is the scores read a **fresh** `WithDetachOnCancel` session on that same document, not the observer’s long-lived context and not every Spribe target?
3. Is the error **`no_pane`** (DOM not ready / wrong frame) vs **`evaluate exception`** (context/re-entrancy) vs a **frozen or repeated window** (wrong document, or merge appended `s[0:]`)?
4. After fix, does **`entry=ready`** appear before running `game scores`, and does the session grow by the new pills only?

## Additional reference

Longer CDP notes: [reference.md](reference.md)