# Internal Contract: Aviator Scores CDP Binding (023)

Not an operator interface. Documents the browser ↔ worker bridge for historical multipliers.

## Binding registration (before navigation)

On each supervised browser instance, the worker MUST, **before** the first `Navigate` to the play URL:

1. Enable `Runtime` domain on the browser target.
2. Call `Runtime.addBinding` with name **`supervisorAviatorScores`** (exposed to page as a callable binding).
3. Subscribe to `Runtime.bindingCalled` on **that same execution context**.

Root-tab registration alone is not enough for live Aviator. The Spribe game document is a **separate CDP target** (cross-origin iframe). `bindingCalled` for `supervisorAviatorScores` is delivered on **that target’s session**. The worker MUST `Listen` on a long-lived context created with `WithTargetID` for each Aviator game target (detach on cancel; do not `CloseTarget`), and MUST `Runtime.enable` + `addBinding` there for the life of the instance. A short-lived context that is cancelled after each poll detaches the session and drops events.

No second binding name in v1.

`entry=ready` follows Aviator entry (007). It does not wait for a binding snapshot. `game scores` reads `.payouts-block` with `Runtime.evaluate` at call time. Read order on each `SCORES` request: (1) ephemeral `WithTargetID` evaluate on each Aviator-matching CDP target (`chromedp.Targets` plus targets noted via `ListenBrowser`, ordered by `sortTargetsByAviatorPriority`); (2) `listPageFrames` (`Page.getFrameTree` on the root tab), then `evaluateInIsolatedWorld` (`Page.createIsolatedWorld` world `supervisorScores`, synchronous `Runtime.evaluate`) on every frame whose URL matches `aviatorTargetURL`, in tree order, until a strip is found; (3) root document last. Those CDP helpers live in `internal/worker/spribe_probe.go` and are shared with auto-cashout (024). Scores does not use `pickPreferredGameFrame` (that picker is the one-frame-per-poll path for 024). A failed `AddBinding` must not drop the target session. The binding and the in-page observer are optional cache updates, not the only read path.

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

- Inject once into the **Spribe game CDP target** (same targeting as **007**), not the casino top document.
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

- Script runs in the **Spribe game document** (innermost iframe: live host such as `aviator-next.spribegaming*.click`), using CDP targets that match `aviatorTargetURL` — not the outer 1win page. Aviaport (`aviaport.*`) is a wrapper; `.payouts-block` is on the game document inside it.
- The worker MAY also evaluate the same script in the current document for same-origin stand-in frames.
- Stand-in `frame=live` HTML MUST include `.payouts-block` for tests; optional query seeds documented in quickstart.

## Non-goals (v1)

- Streaming scores to operator (only latest snapshot + one-shot CLI).
- Persisting history across instance restarts.
- Subscribing to binding events from the CLI directly.