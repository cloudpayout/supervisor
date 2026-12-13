# Research: Session Info Account Balance (028-balance)

**Date**: 2026-12-12  
**Spec**: [spec.md](./spec.md)

## Decision 1: Target & Frame Discovery (`aviaport.spribegaming.com`)

**Decision**: Probe exclusively the `aviaport.spribegaming.com` context on live `onewin` Aviator runs (and loopback stand-in frames during automated tests) using a 3-step read-only CDP probe in `internal/worker/balance.go`, reusing `listPageFrames`, `matchTargetForFrameURL`, and `evaluateInIsolatedWorld` from `internal/worker/spribe_probe.go`:

1. **CDP target probe**: Query `chromedp.Targets` and pick the first target with `Type` in `{"page", "iframe"}` matching `(?i)^https?://aviaport\.spribegaming\.com(?:[:/?#]|$)`. Attach with `chromedp.NewContext(parent, chromedp.WithTargetID(id), chromedp.WithDetachOnCancel())` and evaluate `read-balance.js` synchronously.
2. **Frame-tree probe**: Query `Page.getFrameTree` on the root worker tab (`listPageFrames`) and pick the highest-priority frame matching `balanceFrameURL`:
   - Priority 0: `aviaport.spribegaming.com`
   - Priority 1: loopback (`127.0.0.1` / `localhost`) with `frame=aviaport`
   - Priority 2: loopback (`127.0.0.1` / `localhost`) with `frame=live` or `frame=1`
   If `matchTargetForFrameURL` finds a matching CDP target, evaluate via an ephemeral `WithTargetID` + `WithDetachOnCancel` context first; otherwise (or if empty/error) evaluate via `evaluateInIsolatedWorld` using isolated world name `supervisorBalance` (`AwaitPromise: false`).
3. **Loopback root fallback**: Only if steps 1–2 yield no balance **and** the root tab URL is loopback, evaluate `read-balance.js` on the root document. Never evaluate `read-balance.js` on the live `1win.*` top document or on `aviator-next.*`.

**Rationale**:
- Operator verification on live `1win` Aviator established that the account balance DOM lives exclusively in the `aviaport.spribegaming.com` frame, not in `aviator-next.spribegaming*.click` (where `.payouts-block` and `.controls app-bet-control` live).
- OOPIF frames frequently appear in `Page.getFrameTree` even when absent from `chromedp.Targets`, or appear with CDP target `Type == "iframe"` rather than `"page"`. Supporting both `page` and `iframe` targets plus `Page.getFrameTree` + `CreateIsolatedWorld` covers both Chromium OOPIF layouts.
- Always pairing `WithTargetID` with `WithDetachOnCancel` prevents cancelling the probe from detaching or closing the live iframe.
- Restricting `frame=aviaport` / `frame=1` / `frame=live` and root fallback to loopback hosts ensures live runs never accidentally probe `aviator-next` or the `1win.com` shell.

**Alternatives considered**:
- *Reuse `pickFirstAviatorNextCDPTarget` / `autocashoutGameFrameURL`*: Rejected — those explicitly target `aviator-next` and skip `aviaport.*`, which would never find the live balance.
- *Scan every `aviatorTargetURL` host indiscriminately*: Rejected — wastes probe budget on `aviator-next` and unrelated Spribe frames and violates the scoped probe discipline in `.agents/skills/aviator-oopif/SKILL.md`.
- *Run a long-lived `Runtime.addBinding` observer on `aviaport`*: Rejected — unnecessary complexity and lifecycle risk for an on-demand operator read; synchronous short evaluation on `session info` directly satisfies freshness (FR-004) with zero background overhead.

---

## Decision 2: DOM Extraction Script & Normalization

**Decision**: Embed `internal/worker/scripts/read-balance.js` via `//go:embed scripts/read-balance.js` implementing the operator-supplied selectors with null-safety and single-line whitespace normalization:

```js
(() => {
  const header = document.querySelector('.header');
  if (!header) return '';
  const balEl = header.querySelector('.header__balance span:nth-child(1)');
  const curEl = header.querySelector('.header__balance span:nth-child(2)');
  const norm = (el) => ((el && el.textContent) || '').replace(/\s+/g, ' ').trim();
  const amount = norm(balEl);
  const currency = norm(curEl);
  if (!amount) return '';
  return currency ? amount + ' ' + currency : amount;
})()
```

Apply Go-side normalization (`NormalizeBalance`) via `strings.Join(strings.Fields(raw), " ")`; treat empty string or literal `"null"` as unavailable (`""` → rendered as `balance: null`).

**Rationale**:
- Matches the exact live `aviaport.spribegaming.com` selectors verified by the operator (`.header`, `.header__balance span:nth-child(1)`, `.header__balance span:nth-child(2)`).
- Preserves zero balances (`"0.00"` is a non-empty string in JS and Go, so `"0.00 USD"` is never coerced to `null`, satisfying FR-007).
- Collapses embedded newlines, tabs, or repeated spaces so stdout is always strictly 5 lines with one `balance: <value>` line (FR-001, FR-005).
- Strictly read-only, synchronous, side-effect-free, and touches no cookies/storage/secrets (FR-009, FR-012).
- Mirrors `internal/worker/scripts/setting-autocashout.js` and `internal/worker/scripts/place-bet.js` layout.

**Alternatives considered**:
- *Parse amount as `float64` in Go and reformat*: Rejected — risks altering decimal scale, thousands grouping, or currency presentation; spec FR-005 requires preserving the UI-displayed amount and currency.
- *Inline JS string in Go*: Rejected — an embedded file under `internal/worker/scripts/` matches existing worker scripts (`setting-autocashout.js`, `place-bet.js`) and is easier to review and keep synced with live markup.

---

## Decision 3: Transport, Concurrency & Failure Fallback

**Decision**: Extend the existing per-instance Unix domain capture socket (`internal/worker/capture.go`) with a `BALANCE\n` request command returning `OK <nbytes>\n{"balance":"<value>"}` or `ERR <reason>\n`.

- **No registry schema change**: Balance is ephemeral and fetched live on demand; `registry.Instance` and `instances.json` are unchanged.
- **Worker readiness gate**: Track an atomic `balanceReady` boolean in `internal/worker/run.go`, set to `true` when `entry=ready` is persisted for `onewin` sessions. If `BALANCE` arrives before ready (or for non-`onewin` / blank sessions), return `ERR aviator not ready` immediately.
- **Concurrency**: Do **not** hold `CAPTURE`'s mutex (`mu`) when handling `BALANCE` (same non-blocking pattern as `SCORES`), so `session info` never stalls behind `screenshot`, `html`, or `watch`.
- **Budgets**:
  - Per-probe CDP timeout: `2s` (target/frame list) / `3s` (JS evaluate)
  - Worker handler timeout: `8s` (child of `taskCtx`, so timeout never closes Chrome)
  - Socket connection deadline: `10s`
  - CLI outer deadline: `12s` (strictly inside FR-010/SC-001's `15s` ceiling), with a short retry window (`≤ 1s`) for transient `socketNotReady` errors so unreachable sockets fall back promptly.
- **CLI gating & fallback**: `runSessionInfo` checks registry state first. Only when `inst.State == StateRunning && inst.Casino == "onewin" && game == "aviator" && inst.Entry == "ready"` does it dial the socket. All other tracked states skip socket dialing entirely and print `balance: null`. Any dial, protocol, timeout, `ERR`, or empty-value outcome falls back to `balance: null` with exit `0` and empty stderr (FR-006).

**Rationale**:
- Reuses the established `0700`/`0600` Unix socket infrastructure (`CAPTURE`, `SCORES`, `HTML_SAVE`, `WATCH`) with zero new runtime files, sockets, or registry locks.
- Skipping the socket for ineligible states keeps `session info` instant for blank starts, `brazino`, `starting`, `entering`, `stopping`, and `stopped` rows.
- Failing closed to `balance: null` guarantees `session info` never fabricates a balance and never breaks existing metadata consumers on transient read issues.

**Alternatives considered**:
- *Poll balance in background and persist to `instances.json`*: Rejected — adds periodic registry write contention, risks stale balances between polls, and would require a registry schema change.
- *Return raw text instead of JSON over the socket*: Rejected — `OK <nbytes>\n` + JSON (`{"balance":"..."}`) is consistent with `SCORES` (`{"scores":[...]}`), safely frames arbitrary Unicode/whitespace, and stays strictly internal (never exposed on CLI stdout).

---

## Decision 4: Testing Strategy (Fast Default Suite vs Slow Browser Suite)

**Decision**: Split test verification to obey Constitution v1.4.0's fast default test gate (`go test ./...` launches zero browsers):

1. **Fast unit tests (`go test ./...`)**:
   - `internal/worker/balance_test.go`: URL matching (`aviaportCDPTargetURL`, `balanceFrameURL`, priority ordering rejecting `aviator-next` and `1win.com`), `NormalizeBalance` (zero balance, whitespace/newlines, empty, `"null"`), `ReadBalanceResponse`, and `ServeCapture` `BALANCE` handler (OK, ERR, bad payload, concurrent non-blocking).
   - `tests/unit/session_info_format_test.go`: Updated to 5-line format (`balance: null`, `balance: 150.25 USD`, `balance: 0.00 USD`).
2. **Fast integration tests (`go test ./...`, no browser)**:
   - `tests/integration/session_info_test.go` & `tests/integration/session_info_help_test.go`: Updated seeded-row and help assertions for 5-line output.
   - `tests/integration/session_info_balance_test.go`: Runs the compiled `supervisor` CLI binary against seeded registry rows + an in-process `worker.ServeCapture` Unix socket mock proving live balance, consecutive updated balance, zero balance (`0.00 USD`), read-failure/timeout fallback (`balance: null`), and zero socket dials for blank/`brazino`/`entering`/`stopped` rows.
3. **Slow browser integration tests (`go test -tags slow ./tests/integration/`)**:
   - Extend `tests/integration/onewin_helpers_test.go` stand-in with configurable `balance` / `currency` (and `/supervisor-balance` polling + `/supervisor-balance-set` mutation endpoint) plus an optional nested `frame=aviaport` wrapper iframe mirroring the live `1win -> aviaport -> aviator-next` stack.
   - Add browser end-to-end tests in `tests/integration/session_info_balance_slow_test.go` (gated by `slowTestsEnabled()`) proving live balance read, balance update across calls, zero balance, headless/demo modes, and non-interference with `game scores` / active strategy.

**Rationale**:
- Guarantees every FR and SC is verified in the fast default suite (`go test ./...`) without starting Chrome, while also providing true Chromium/chromedp OOPIF/iframe stand-in coverage under `-tags slow`.

**Alternatives considered**:
- *Only test balance via browser integration tests*: Rejected — violates Constitution v1.4.0 default verification coverage expectations if `go test ./...` skips all balance behavior.
