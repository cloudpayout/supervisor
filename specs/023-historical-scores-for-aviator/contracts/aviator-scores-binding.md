# Internal Contract: Aviator Scores CDP Binding (023)

Not an operator interface. Documents the browser ↔ worker bridge for historical multipliers.

## Binding registration (before navigation)

On each supervised browser instance, the worker MUST, **before** the first `Navigate` to the play URL:

1. Enable `Runtime` domain on the browser target.
2. Call `Runtime.addBinding` with name **`supervisorAviatorScores`** (exposed to page as a callable binding).
3. Subscribe to `Runtime.bindingCalled` on **that same execution context**.

Root-tab registration alone is not enough for live Aviator. The Spribe game document is a **separate CDP target** (cross-origin iframe). `bindingCalled` for `supervisorAviatorScores` is delivered on **that target’s session**. The worker MUST `Listen` on a long-lived context created with `WithTargetID` for the **aviator-next** game page target (detach on cancel; do not `CloseTarget`), and MUST `Runtime.enable` + `addBinding` there for the life of the instance. A short-lived context that is cancelled after each poll detaches the session and drops events.

**Aviator-next CDP target URL** (case-insensitive):

```text
^https?://aviator-next\.spribegaming(?:\d+\.click|\.com)
```

Examples: `https://aviator-next.spribegaming.com/`, `https://aviator-next.spribegaming114.click/`. `ListenBrowser` and `pollKnownTargets` record only targets whose URLs match this pattern. Observer install uses `pickFirstAviatorNextCDPTarget` (at most one `type=page` target per attempt).

No second binding name in v1.

`entry=ready` follows Aviator entry (007). It does not wait for a binding snapshot. `game scores` reads `.payouts-block` with `Runtime.evaluate` at call time. On each `SCORES` request (`ScoresBinding.Refresh`) the worker collects non-empty reads and merges **one** strip — the one that adds pills over an unchanged copy of the previous strip. See [025 aviator-scores-session](../../025-accumulated-aviator-scores/contracts/aviator-scores-session.md). The reads are:

1. Ephemeral `WithTargetID` evaluate on **one** CDP page target: `pickFirstAviatorNextCDPTarget` over `chromedp.Targets` merged with `ListenBrowser`-tracked targets (aviator-next URL regex above). Not the observer’s long-lived session.
2. Root tab `listPageFrames` (`Page.getFrameTree`), then **one** frame via `pickPreferredGameFrame` with the auto-cashout game-frame predicate (aviator-next host, or stand-in `frame=live` / `frame=1`). Matching target evaluate, then `evaluateInIsolatedWorld` (world `supervisorScores`, synchronous `Runtime.evaluate`).
3. Root document last.

Helpers live in `internal/worker/spribe_probe.go` and are shared with auto-cashout (024). The 1win play tab, **aviaport** loader targets/frames, and other Spribe hosts outside the regex are not used on the CDP target pass. A failed `AddBinding` must not drop the target session. The binding and the in-page observer are optional cache updates, not the only read path. The first non-empty strip MUST NOT win when another candidate from this list contains new pills.

## Page DOM (live + stand-in)

| Selector | Role |
|----------|------|
| `.payouts-block` | History strip container |
| `.payout` | One round multiplier pill (class contains `payout`; live uses `payout ng-star-inserted`) |

**Collection**: `[...block.querySelectorAll('.payout')]` → `textContent.trim()` per element, preserve displayed text (including `x` suffix).

**Order**: DOM order within `.payouts-block` (spec oldest→newest).

Reference layout confirmed from operator saved Aviator shell HTML (2026-11-29).

## Injected observer script (game frame, after Aviator ready)

After Aviator ready (before registry `entry` = `ready`), install once per frame (idempotent):

- Inject once into the **aviator-next** Spribe game CDP target (regex above; same family as **007** supplemental probe and **024** auto-cashout), not the casino top document.
- If `.payouts-block` is already present, arm immediately. Otherwise install an idempotent bootstrap `MutationObserver` on `documentElement` (`childList` + `subtree`) that arms when the block is inserted. Evaluate may return `pending` until that happens.
- When the block is armed, publish a snapshot (including `[]` if there are no `.payout` children yet) and observe the block for added or changed `.payout` nodes (`childList`, `subtree`, `characterData`).
- The worker waits for the first binding snapshot until the worker is cancelled or **60 seconds** elapse (`scoresObserverBudget`). A missing snapshot within that budget fails startup with `scores unavailable` (required before `entry=ready`). An empty strip is a successful snapshot.
- On each publish, call the binding with a **JSON string** argument (not a JS object) of the form:

```json
{"v":1,"kind":"snapshot","scores":["1.63x","1.37x"]}
```

Rules:

- `scores` may be `[]` when the strip is empty.
- Invalid/missing block: do not call binding until block exists (or publish `[]` only after ready contract confirms game UI loaded — stand-in may ship empty block).

## Worker handling of `bindingCalled`

| Step | Rule |
|------|------|
| Parse | `json.Unmarshal` payload; require `v==1`, `kind=="snapshot"`, `scores` array |
| Store | Merge visible `scores` into the session log (**025**); do not replace the session with the visible strip |
| Log | Malformed payloads at debug/error; never write to operator stdout |

**025**: `SCORES` / `game scores` return the session log. A **64 KiB** note on a single page event does **not** cap the session snapshot or socket response. See [025 scores-socket](../../025-accumulated-aviator-scores/contracts/scores-socket.md).

## Installation context

- Script runs in the **Spribe game document** (`aviator-next.spribegaming.com` or `aviator-next.spribegamingNNN.click`), using the single aviator-next CDP target / frame from the read order above — not the outer 1win page or **aviaport** loader. `.payouts-block` lives on the aviator-next document.
- The worker MAY also evaluate the same script in the current document for same-origin stand-in frames.
- Stand-in `frame=live` HTML MUST include `.payouts-block` for tests; optional query seeds documented in quickstart.

## Non-goals (v1)

- Streaming scores to operator (only latest snapshot + one-shot CLI).
- Persisting history across instance restarts.
- Subscribing to binding events from the CLI directly.