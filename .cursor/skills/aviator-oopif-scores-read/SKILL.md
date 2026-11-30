---
name: aviator-oopif-scores-read
description: Explains why live onewin Aviator game scores fail when chromedp sees only the top tab, and how to read .payouts-block from Spribe OOPIF frames via CDP. Use when game scores returns empty or no_aviator_targets, chromedp.Targets lists only 1win + service_worker, scores live in aviator-next iframe, cross-origin iframe DOM, or historical-scores bugs after entry=ready.
disable-model-invocation: true
---

# Aviator scores: OOPIF target gap (reason 3)

Live **`supervisor game scores`** can respond on the socket (`aviator not ready` or scores lines) while still **printing no multipliers**. That is distinct from socket deadlock or `entry=entering`. Root cause class **#3**: the history strip lives in a **Spribe out-of-process iframe (OOPIF)** that **`target.GetTargets` / `chromedp.Targets` often does not list** on the same snapshot as the operator’s DevTools, so reads on the **root tab** return empty.

## Document stack (live 1win Aviator)

```
1win play URL (top CDP target, type=page)
  └── iframe aviaport.spribegaming*.click / aviator.html
        └── OOPIF child aviator-next.spribegaming*.click  ← .payouts-block / .payout
```

- **DOM contract (022):** `.payouts-block` → children `.payout` (text = multiplier, DOM order oldest→newest).
- **Not** on the 1win document. Play URLs like `…/casino/play/v_spribe:aviator` must **`aviator_match=false`** for `aviatorTargetURL` — that is correct.

## Why `entry=ready` can succeed while scores fail

Spec **007** entry waits for **shell** readiness (`aviatorReadyEvaluate`: loader / `app-root` / canvas), optional child-frame probes, and periodic `gameReadyInAviatorTargets`. The worker can mark **`entry=ready`** when the casino shell is up **without** ever holding a stable Spribe target or a scores snapshot.

Scores (022) require reading the strip in the **game document**, not the 1win chrome.

## What `chromedp.Targets` returns on a failing live run

Historical log pattern (when verbose scores instrumentation existed; removed — use DevTools + same-binary check instead):

```text
scores refresh begin target_count=2
scores refresh merged target_count=2
target url=https://1win.com/.../v_spribe:aviator type=page aviator_match=false
target url=https://1win.com/sw.*.js type=service_worker aviator_match=false
scores evaluate label=root raw=
scores refresh miss reason=no_aviator_targets
scores snapshot none
```

Interpretation:

| Signal | Meaning |
|--------|---------|
| `target_count=2` | Browser session attached; **no** `spribegaming` / `aviator-next` **page** targets in `GetTargets` |
| `merged target_count=2` | `knownTargets` (from `ListenBrowser` / poll) also empty for Spribe |
| `root raw=` | `readScoresJS` on tab found no `.payouts-block` |
| `no_aviator_targets` | Zero targets passed `aviatorTargetURL` filter this request |

**Do not** treat this as “DOM missing in the browser.” DevTools on `aviator-next` can show the strip while Go still sees only two targets.

## Why root `Runtime.evaluate` is insufficient

`readScoresJS` (in `internal/worker/scores.go`) walks **same-tab** `iframe.contentDocument`. Cross-origin iframes throw on `contentDocument` from the parent world. Supervisor relaxes site isolation for casino (`internal/browser/chromedp.go`: `disable-features=IsolateOrigins,site-per-process`, `disable-site-isolation-trials`). OOPIFs can still be **separate CDP targets**; parent JS does not see Spribe DOM.

**Implication:** scores must run in the **Spribe target’s** execution context (or an equivalent CDP path), not only on `taskCtx` (root tab).

## `aviatorTargetURL` filter (`internal/worker/aviator.go`)

Treat as Aviator game targets when URL contains (case-insensitive):

- `spribelaunch.com/aviator`
- `spribegaming`
- `aviaport.`
- `/aviator` on `1win.` or `spribe` hosts

Priority for reads (lower first): `aviator-next` → other `spribegaming` → `aviaport.` → rest.

## Binding / observer path (secondary to reason 3)

`Runtime.addBinding` applies to execution contexts created **after** the call. A game iframe that already exists when Supervisor attaches may never get `window.supervisorAviatorScores`, so `bindingCalled` never fires. That explained **gating `entry=ready` on binding** (historical-scores-error-4). Reason 3 remains: even with **evaluate-at-call** and **`entry=ready` after entry**, reads fail until the worker reaches the **correct document**.

Do **not** reintroduce binding snapshot as the startup gate. Optional observer + binding may stay for cache updates; **SCORES** read path must not depend on them alone.

## CDP mechanics (chromedp v0.23)

- `chromedp.Targets(ctx)` → `target.GetTargets` on the **browser** (`chromedp.go`). Should list targets across the browser, but live runs may still show only top page + service worker until discovery/attach catches up.
- Root tab enables `target.SetDiscoverTargets` + `SetAutoAttach` during attach (`chromedp` `attachTarget`). OOPIF children may appear as **`target.EventTargetCreated`** on **`ListenBrowser`**, not on root `Listen`.
- Per-target read: `chromedp.NewContext(parent, chromedp.WithTargetID(id))` + `Runtime.evaluate` with `readScoresJS`.
- When targets are missing but frames exist in the tree: **`Page.getFrameTree`** on the root tab, walk `FrameTree`, for frames with `aviatorTargetURL(frame.URL)` try **`Page.createIsolatedWorld`** + **`Runtime.evaluate`** with `contextId` from the isolated world (see `readScoresFrameTree` / `evaluateInFrame` in `scores.go`).

**Not for this problem:** `--disable-web-security` (not used in Supervisor). **Not sufficient alone:** shadow-DOM pierce if light-DOM evaluate on the **correct target** already returns JSON.

## Remediation checklist (implement / debug)

When logs show `no_aviator_targets`:

1. **Confirm worker binary** — log must include `scores socket handler v2` after start; `start` and `game scores` must use the **same** built `supervisor` (`os.Args[0]` for worker).
2. **Track targets** — `RegisterScoresBinding`: `chromedp.ListenBrowser` → `noteTarget` for `EventTargetCreated` / `EventTargetInfoChanged`. Background `pollKnownTargets` every 2s; merge into refresh via `mergeScoreTargets`.
3. **Read paths (try in order)** — (a) ephemeral `WithTargetID` + evaluate for each `aviatorTargetURL` target; (b) **frame tree + isolated world** for matching frame URLs; (c) root evaluate last (stand-in / same-process iframe tests).
4. **Timeouts** — per-target probe ~800ms; do not hold capture mutex across SCORES (serialize with CAPTURE only). `SnapshotJSON` must not acquire `ScoresBinding.mu` twice on the SCORES path (historical deadlock → client `i/o timeout`).

## Stand-in vs live

| Environment | Typical behavior |
|-------------|------------------|
| `SUPERVISOR_PAGE_URL` stand-in | Often single target or same-process iframe; `readScoresJS` on root or one `spribelaunch.com/aviator` marker frame |
| Live 1win | OOPIF `aviator-next`; `GetTargets` may omit game until discovery; frame-tree path required |

Integration tests in `tests/integration/game_scores_*` prove CLI + socket on stand-in; **do not** assume passing CI implies live OOPIF target listing.

## Related specs and bugs

- Feature: `specs/022-historical-scores-for-aviator/` (contracts: `aviator-scores-binding.md`, `scores-socket.md`)
- Bugs: `historical-scores-error` (target poll), `-3` (per-target listen), `-4` (ready vs binding), `-5` (debug), **`-6`/future** if attach still missing after frame tree
- Casino iframe flags: `specs/004-open-onewin-page` / `internal/browser/chromedp.go`

## When assessing a new fix

Ask:

1. Does live log show **any** `spribegaming` / `aviator-next` in `target url=` or `scores frame url=`?
2. If yes, does `raw=` show JSON array or empty?
3. If targets never appear, is frame-tree evaluate logging errors (`evaluate exception`)?
4. Is the operator error **`i/o timeout`** (handler hung) vs **`aviator not ready`** (read path ran, no snapshot)?

Only pursue **DOM pierce / WebSocket feed** if frames and targets show the game URL but isolated-world + target evaluate both return empty while DevTools still shows pills.

## Additional reference

- Longer CDP notes and log excerpts: [reference.md](reference.md)