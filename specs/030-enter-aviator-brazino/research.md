# Research: Enter and Configure Aviator on Brazino (`030-enter-aviator-brazino`)

**Date**: 2026-12-13  
**Spec**: [spec.md](./spec.md)

## Decision 1: Direct-Launch Aviator Entry & OOPIF Readiness Detection for `brazino`

**Decision**: Keep `onewin`'s existing modal-driven `EnterAviator(ctx, prefs)` unchanged and introduce a casino-aware entry dispatcher (`EnterAviatorForCasino(ctx, casinoID, prefs)`) that invokes a direct-launch path (`EnterAviatorDirect(ctx)`) for `brazino`:

1. Skip `playCardShowsCurrency`, `openCurrency`, `chooseCurrency`, `activatePlay`, and `InstallDemoModeDismiss` entirely for `brazino` (FR-005).
2. Wait directly for **Aviator ready** within `aviatorEntryBudget` (60 seconds) using a strict direct-launch evaluator (`aviatorReadyDirectEvaluate`) plus three frame/target probes:
   - Same-process visible `<iframe>` inner ready check (`innerReady(f.contentDocument)`), **explicitly omitting** `onewin`'s outer-page `onGameSurface` fallback (`!playBtn && !demoBtn` + `[class*="aviator"]`).
   - `gameReadyInChildFrames(ctx)` (chromedp child-frame DOM query).
   - `gameReadyInAviatorTargets(ctx)` (`chromedp.Targets` probe for `aviator-next` CDP targets).
   - `gameReadyInFrameTree(ctx)`: `Page.getFrameTree` (`listPageFrames`) + `pickPreferredGameFrame(..., aviatorTargetURL)` + `evaluateInIsolatedWorld(frameID, aviatorFrameBodyReady, isolatedWorldEval{WorldName: "supervisorAviatorReady"})` so cross-origin Spribe OOPIFs that do not appear in `chromedp.Targets` are still reliably detected as ready.
3. Run `rejectIfGameConfigFailed(ctx)` on every positive ready check so Spribe config-retry failure pages never pass as ready.
4. Keep `aviatorTargetURL("https://www.brazino777.mx/game/aviator") == false` so Brazino's outer casino shell is never treated as the Spribe game document.

**Rationale**:
- On `onewin`, `aviatorReadyEvaluate` has an outer-page fallback that returns `true` when `[data-testid="game-play-card-play-button"]` is absent and any visible `[class*="aviator"]` / `[class*="spribe"]` element exists. On `https://www.brazino777.mx/game/aviator`, those `onewin` play-card buttons never exist, so reusing that fallback would falsely report **Aviator ready** on Brazino's outer wrapper even when cookies are expired or the Spribe iframe never loaded.
- Adding the `Page.getFrameTree` + isolated-world readiness probe matches `.agents/skills/aviator-oopif/SKILL.md`: Chromium frequently omits Spribe OOPIFs from `chromedp.Targets` while listing them in `Page.getFrameTree`. Without this probe, strict iframe-only readiness would time out on live OOPIFs.

**Alternatives considered**:
- *Reuse `EnterAviator` with a quick timeout on currency/play controls*: Rejected — wastes 3–60 seconds probing nonexistent `onewin` selectors, risks false matches on unrelated buttons on Brazino, and retains the unsafe outer-page `onGameSurface` ready fallback.
- *Check only `chromedp.Targets` for direct launch*: Rejected — fails whenever Chromium keeps the Spribe OOPIF out of `chromedp.Targets`.

---

## Decision 2: Catalog Capabilities & Strict Session Validation for `brazino`

**Decision**: Extend `internal/casino/catalog.go` and `internal/session/file.go` to drive game availability, play URL resolution, and session-option validation from the single authoritative casino catalog:

1. In `internal/casino/catalog.go`:
   - Set `brazino`'s catalog entry to `{ID: "brazino", Page: "https://www.brazino777.mx/", Game: "aviator"}`.
   - Record per-casino play URL and entry capabilities in the catalog (for example `PlayPage`, `SupportsLocale`, `SupportsDemo`, `SupportsCurrencyModal`, or explicit methods on `Casino`):
     - `onewin`: `PlayURL(locale)` → `https://1win.com/[<locale>/]casino/play/v_spribe:aviator`, supports `locale`, `demo`, `currency` (with outer currency modal).
     - `brazino`: `StartURL("brazino", "")` → `https://www.brazino777.mx/game/aviator`, does **not** support `locale`, `demo`, or `currency` (direct launch).
   - Keep exported `casino.PlayURL(locale string) string` unchanged for `onewin` backward compatibility; update `casino.StartURL(casinoID, locale string)` to dispatch per casino.
2. In `internal/session/file.go`:
   - Generalize `sessionData` to require `data.auto_cashout` and `data.strategy` whenever `found.Game == "aviator"` (covering both `onewin` and `brazino`).
   - Validate `currency`, `demo`, and `locale` against the resolved casino's capabilities before returning: for `brazino`, if any of `currency`, `demo`, or `locale` is present in the JSON document (including `"demo": false`, `"demo": true`, or explicit `null` checked via raw presence or non-nil fields), fail parse immediately with a clear error (e.g. `session file: demo is not supported for brazino`, `session file: locale is not supported for brazino`, `session file: currency is not supported for brazino`).
3. In `internal/worker/run.go`, `internal/cli/session_info.go`, and `internal/cli/game_scores.go`:
   - Replace hardcoded `inst.Casino == "onewin"` checks with catalog-driven checks (`found.Game == "aviator"`).
   - Update `session info --help` and `game scores --help` to describe Aviator-enabled casinos generally rather than `onewin`-only eligibility (while keeping existing help test assertions passing).

**Rationale**:
- Driving worker orchestration, `session info`, `game scores`, `casinos`, and `session.Parse` from `found.Game == "aviator"` eliminates casino-specific drift and guarantees `supervisor casinos` and runtime behavior share one source of truth (FR-001, FR-013).
- Rejecting `demo`, `locale`, and `currency` at parse time for `brazino` is a critical operator safety guard (FR-004): because Brazino has no demo mode, silently ignoring `"demo": true` would place real-money bets when the operator expected demo play.

**Alternatives considered**:
- *Silently ignore `demo`/`locale`/`currency` on `brazino`*: Rejected — unsafe for `"demo": true` on a real-money-only casino and inconsistent with Supervisor's strict session-file parsing policy (`DisallowUnknownFields`).
- *Keep `if casinoID == "onewin" || casinoID == "brazino"` scattered across packages*: Rejected — duplicates catalog knowledge across 4 packages and makes future casinos error-prone.

---

## Decision 3: Live Balance Probing for `brazino` (`aviaport` Primary + Direct `aviator-next` Fallback)

**Decision**: Preserve `028-balance`'s `aviaport.spribegaming.com` probe as Priority 0 (keeping `aviaportCDPTargetURL`, `balanceFrameURL`, and `pickPreferredBalanceFrame` behavior 100% unchanged for existing unit tests and `onewin` runs), and add a safe lower-priority fallback in `ReadBalance(ctx)` and `internal/worker/scripts/read-balance.js`:

1. Keep `read-balance.js` checking `.header .header__balance span:nth-child(1)` and `span:nth-child(2)` first (exact `028-balance` behavior for `aviaport.spribegaming.com`). If `.header__balance` is not present, fall back to Spribe's `aviator-next` header balance markup (`.balance-amount` / `app-header .balance .amount` paired with `.currency` or `.balance-currency`).
2. In `ReadBalance(ctx)`:
   - Step 1: Probe `aviaport.spribegaming.com` CDP target (`pickFirstAviaportCDPTarget`).
   - Step 2: Probe `Page.getFrameTree` via `pickPreferredBalanceFrame` (`aviaport.spribegaming.com` → loopback `frame=aviaport` → loopback `frame=live`/`frame=1`).
   - Step 3 (only if steps 1–2 found no `aviaport` target/frame and returned no balance): Probe `aviator-next` CDP target (`pickFirstAviatorNextCDPTarget`) or `aviator-next` frame in `Page.getFrameTree` (`pickPreferredGameFrame(..., aviatorNextCDPTargetURL)` via isolated world `supervisorBalance`).
   - Step 4: Loopback root fallback (`isLoopbackURL(rootURL)`).
   - Never probe the outer casino shell (`1win.*` or `brazino777.mx`).

**Rationale**:
- On `onewin` (and on `brazino` if Brazino wraps Aviator in `aviaport.spribegaming.com`), Steps 1–2 succeed immediately via `aviaport.spribegaming.com` with zero behavior change.
- If live `www.brazino777.mx/game/aviator` embeds `aviator-next.spribegaming*.click` / `aviator-next.spribegaming.com` directly without an `aviaport` wrapper, Step 3 still reads the live balance from Spribe's game header instead of always returning `balance: null`.
- All existing `internal/worker/balance_test.go` assertions (`balanceFrameURL` rejecting `aviator-next`) remain intact without weakening `028-balance`.

**Alternatives considered**:
- *Only probe `aviaport.spribegaming.com`*: Rejected — risks returning `balance: null` on live Brazino if Brazino embeds `aviator-next` directly without `aviaport`.
- *Add `aviator-next` directly into `balanceFrameURL`*: Rejected — breaks existing `028-balance` unit test `TestBalanceFrameURLAndPriority` and violates `aviaport`-first priority when both frames are present.

---

## Decision 4: Spanish Locale Hardening & Shared Stand-In Architecture

**Decision**:
1. **Spanish numeric/UI resilience**:
   - All existing Spribe game scripts (`setting-autocashout.js`, `place-bet.js`, `read-balance.js`, `VerifyAutoCashout`, `readScoresJS`) already rely on language-independent CSS classes and DOM structure (`.controls app-bet-control`, `.navigation-switcher button:nth-child(2)`, `.cash-out-switcher app-ui-switcher div`, `.cashout-spinner app-spinner .input input`, `.btn.btn-success.bet`, `.payouts-block .payout`).
   - Harden decimal parsing for Spanish comma decimals (`"2,35"` / `"1,63x"`) in `setting-autocashout.js`, `VerifyAutoCashout` (`internal/worker/strategy.go`), and `strategy.ParseMultipliers` (`internal/strategy/parse.go`) by normalizing `,` to `.` when no `.` is present before float parsing, while keeping `game scores` stdout faithful to the exact text displayed by the UI (023 FR-004).
2. **Shared local stand-in (`tests/integration/onewin_helpers_test.go`)**:
   - Extend the existing single `standIn` struct with a `directLaunch bool` option (rather than creating a second stand-in server implementation, respecting `020` FR-010 and `.agents/skills/casino-support/SKILL.md`).
   - When `directLaunch: true`: omit outer `onewin` currency/play/demo buttons, include an outer `<div class="aviator-shell">` wrapper (to prove `waitReadyDirect` does NOT falsely pass on an outer `class*="aviator"` element when `blockReady: true`!), and invoke `reveal()` automatically on page load unless `blockReady: true`.
   - Update shared multi-casino integration tests (`casino_helpers_test.go`, `casino_start_test.go`, `casino_screenshot_test.go`, `casino_stop_test.go`, `casino_secrets_test.go`) to supply `data` for `brazino` and configure `directLaunch: true` for `brazino` runs on the shared stand-in.
   - Follow Constitution v1.4.0 test layering: fast default suite (`go test ./...`, zero browsers) proves catalog, session parsing, URL/frame probe helpers, Spanish decimal parsing, `casinos`, `session info` (including mock-socket live balance & `state` for `brazino`), `game scores` CLI gating, and help text; slow suite (`//go:build slow`) proves full headless Chrome end-to-end flows on the shared stand-in for `brazino`.

**Rationale**:
- Preserves the single shared stand-in architecture, keeps `go test ./...` fast and browser-free per Constitution v1.4.0, and guarantees Spanish-locale decimal formatting cannot cause false auto-cashout `value_mismatch` or skipped multipliers on live Brazino.

**Alternatives considered**:
- *Create a separate `brazinoStandIn` HTTP server*: Rejected — duplicates stand-in maintenance and contradicts `020` / `casino-support` shared stand-in conventions.
- *Leave comma-decimal parsing unaddressed*: Rejected — a Spanish UI rendering `"2,35"` in the auto-cashout input or `"1,50x"` in history pills would silently misparse under JavaScript `parseFloat` (`2`) or fail `strconv.ParseFloat`.
