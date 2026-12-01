# Bug Assessment: Headless Aviator shows Spribe “Retry limit of app config exceeded!”

- **Slug**: try-limit-of-app-config-exceeded
- **Created**: 2026-11-22T23:37:00-07:00
- **Source**: pasted text + operator screenshot (1win play page, game canvas area)
- **Verdict**: valid
- **Severity**: high
- **Status**: verified
- **Updated**: 2026-12-01

## Report (verbatim or summarized)

> When using `--headless` mode, the aviator game doesn't start; the following error message appears: Retry limit of app config exceeded!

**Operator screenshot** (2026-11-22): Authenticated 1win session (`es-MX`), Aviator play route loaded. Game container is black with centered red badge text **“Retry limit of app config exceeded!”** (variant of Spribe’s common **“client config”** retry message seen when the embedded client cannot load its remote configuration). 1win chrome (balance, deposit, notification prompt) is visible; failure is inside the game surface, not at login.

**Unverified external context**: Third-party Aviator demo troubleshooting pages record the same family of message when launching Spribe inside automated Chrome (mobile emulation / headless), before betting controls appear — consistent with provider-side config fetch or environment checks failing in automation, not with a Supervisor string in-repo.

## Symptom

With `supervisor start <session> --headless`, navigation and 1win shell succeed, but the Spribe Aviator client inside the game iframe never reaches a playable state. The operator sees (via `screenshot` or headed observation of the same session) a red error: **Retry limit of app config exceeded!** instead of the game UI.

**Expected**: Headless runs behave like headed runs after feature 012 (1280×720 layout): Spribe config loads, game renders, entry automation can reach **ready** (per `007-enter-aviator-onewin`).

**Observed**: Game client exhausts its internal config retry loop and surfaces the error; Aviator does not start in headless mode.

## Reproduction

1. Build: `go build -o supervisor ./cmd/supervisor/main.go`
2. `./supervisor start ~/.supervisor/data.json --headless` (valid `onewin` session with cookies).
3. Wait for play page / entry (`status` → `running` or `entering`).
4. `./supervisor screenshot <id>` → black game area with red **Retry limit of app config exceeded!** badge.

**Contrast**: Repeat steps 2–4 **without** `--headless` on the same host and session file; game loads and plays (operator-reported; not re-verified in this workspace).

**Environment**: WSL2 Linux, live `1win.com` (screenshot shows `MXN` balance and Spanish notification copy). [NEEDS CLARIFICATION: Chrome version, `CHROME_PATH`, and whether headed vs headless share the same profile.]

## Suspected Code Paths

- `internal/browser/chromedp.go:54-74` — `AllocatorOptions`: headless path keeps chromedp’s default **headless** allocator (`DefaultExecAllocatorOptions` includes `chromedp.Headless`); only adds `WindowSize(1280,720)`. Does **not** apply `VisibleWindow` removals (`enable-automation`, etc.) that headed mode gets. No GPU / `headless=new` / anti-automation tuning for casino embeds.
- `internal/worker/run.go:83-89` — Headless prepends single `EmulateViewport(1280,720)` before first `openActions` batch; no re-apply after in-game navigations (unlikely root cause for config API failures, but relevant to layout).
- `internal/worker/aviator.go:246-336` — `aviatorReadyEvaluate` / `waitReady`: can treat large visible game iframes or `[class*="spribe"]` / `[class*="aviator"]` nodes as “shell visible” without detecting Spribe fatal error text → risk of false **ready** or timeout while UI shows config error.
- `github.com/chromedp/chromedp` `DefaultExecAllocatorOptions` (`allocate.go:90-116`) — Baseline automation flags (`enable-automation`, `disable-extensions`, legacy `--headless=true`) differ materially from headed `VisibleWindow` path; Spribe client may reject config under that fingerprint.
- `specs/012-headless-mode-viewport/spec.md` — SC-003 allows documenting headless Aviator failures unrelated to viewport size; this bug is **not** fixed by 1280×720 alone.

## Root Cause Hypothesis

The error string is emitted by **Spribe’s in-iframe client**, not Supervisor. In `--headless`, Chrome is launched via chromedp defaults (legacy headless, automation infobar flag, no visible window), while headed starts strip several of those flags via `VisibleWindow`. Spribe’s bootstrap likely fetches “app” or “client” config over XHR/WebSocket; in headless/automation that request chain fails or is blocked until an internal retry cap is hit — surfacing **Retry limit of app config exceeded!**

Viewport standardization (012) addresses undersized layout but does not change headless Chrome’s rendering stack, automation bit, or network/user-agent surface that providers often gate. Headed success on the same operator account strongly implicates **browser mode / automation environment**, not session cookies or 1win entry steps.

**Confidence**: **medium** for environment/automation as primary cause (consistent with operator report, screenshot, and external Spribe demo failures in automated Chrome); **low** without captured network logs from a failing headless run proving which config URL fails (4xx, CORS, TLS, or empty body).

## Proposed Remediation

**Preferred**: Harden headless Chrome for embedded Spribe in `AllocatorOptions` (headless branch only), then tighten ready detection.

1. **Allocator (headless)**:
   - Prefer `Flag("headless", "new")` over boolean `true` (replace default `Headless` option ordering so the modern headless path is used).
   - Mirror headed hygiene where safe: delete `enable-automation`; add `Flag("disable-blink-features", "AutomationControlled")`.
   - Enable software/WebGL stack commonly required by canvas games: e.g. `--enable-webgl`, `--use-angle=swiftshader` or platform-appropriate GPU flags; validate on WSL2 CI and operator host.
   - Document required Chrome version in quickstart if a minimum is discovered.

2. **Ready probe** (`aviator.go`):
   - Treat visible text matching `/retry limit of (app|client) config exceeded/i` inside game iframes as a hard failure with stable token `game_config` (distinct from `timeout` / `unexpected`).
   - Avoid counting bare `[class*="spribe"]` loaders as ready when the error badge is visible (narrow the fallback in `aviatorReadyEvaluate`).

3. **Operator docs**: Note that live Aviator in headless may require the flag set above; headed remains the verification path per `007` spec edge case.

**Alternatives**:

- **Xvfb / headed-on-virtual-display** instead of true headless for casino workers — higher ops cost, best compatibility.
- **No product change**: document “Aviator requires headed Chrome” — rejects FR/scenarios that assume `--headless` automation on 1win.

**Files likely to change**:

- `internal/browser/chromedp.go`
- `internal/browser/chromedp_test.go` (assert new flags present only when `headless`)
- `internal/worker/aviator.go`
- `specs/007-enter-aviator-onewin/contracts/aviator-entry.md` or `specs/012-headless-mode-viewport/quickstart.md`

**Tests to add or update**:

- Unit: headless `AllocatorOptions` includes `headless=new` (or chosen policy) and omits `enable-automation`.
- Integration (stand-in): HTML fixture with error node text “Retry limit of app config exceeded!” → entry must **not** reach `ready`; logs or error token `game_config` if wired through worker.
- Manual / optional gated live test: headless `start` + screenshot hash or DOM probe for error string (off by default in CI).

## Risks & Considerations

- Spribe may change error copy (`app` vs `client` config); match case-insensitively.
- GPU/software GL flags vary by OS; WSL2 may need different angles than bare Linux.
- Stripping automation flags can affect other sites; scope changes to headless allocator only.
- False **ready** if only iframe size is checked — error detection reduces silent success.
- Provider-side bot blocking may remain; remediation should log config endpoint failures when CDP Network is enabled for debugging.

## Open Questions

- [NEEDS CLARIFICATION: Does headed `start` with the same session reach `entry ready` in logs, or only “looks playable” to the operator?]
- [NEEDS CLARIFICATION: Failing network request URL/status for Spribe config in headless (HAR or worker Network logging).]
- [NEEDS CLARIFICATION: Whether error appears immediately after play click or only after prior 012 viewport work — i.e. regression vs long-standing Spribe+headless limitation.]

## Loop 1 — 2026-11-22T23:52:00-07:00

- **Trigger**: new report
- **Formerly**: `try-limit-of-app-config-exceeded-2`
- **Source**: pasted text (follow-up to `try-limit-of-app-config-exceeded`)

### Bug Assessment: Headless Spribe config retry — chromedp background suppression flags

#### Report (verbatim or summarized)

> In `headless` mode the game is failing with the following error message: Retry limit of app config exceeded. Gathered new root causes, and it may be caused by `--disable-background-networking`, `--disable-background-timer-throttling`, `--disable-backgrounding-occluded-windows`, or `--disable-renderer-backgrounding`

Prior fix (`try-limit-of-app-config-exceeded`) added `headless=new`, automation hygiene, SwiftShader WebGL, and `game_config` detection. **Live headless still shows the Spribe config retry error.**

#### Symptom

Headless `supervisor start` reaches the 1win Aviator embed; Spribe displays **Retry limit of app config exceeded** (or **client** config variant). Headed on the same session reportedly works.

#### Root Cause Hypothesis

`AllocatorOptions` starts from `chromedp.DefaultExecAllocatorOptions`, which enables Puppeteer-style **background throttling and background networking off** for all headless runs. Spribe’s config bootstrap likely depends on timely iframe network fetches and timers while the game surface is not “focused” in the usual headed sense; suppressing background networking/rendering may prevent config from loading before Spribe’s internal retry cap.

Headed runs use `VisibleWindow`, which does **not** remove these four flags—but headed also differs in other ways. The operator narrowed suspects to the four chromedp defaults that **only affect background work**, making them the best **headless-specific** lever without rebuilding the entire default set.

**Confidence**: medium (plausible mechanism, operator triage); needs live confirmation after change.

#### Proposed Remediation

**Preferred** (headless branch only): after other headless overrides, set these flags to **false** in chromedp’s allocator so they are **not** passed to Chrome:

- `disable-background-networking`
- `disable-background-timer-throttling`
- `disable-backgrounding-occluded-windows`
- `disable-renderer-backgrounding`

Keep existing headless Spribe flags from `try-limit-of-app-config-exceeded`. Headed path unchanged.

**Files likely to change**: `internal/browser/chromedp.go`, `internal/browser/chromedp_test.go`, `specs/007-enter-aviator-onewin/contracts/aviator-entry.md`

**Tests**: unit test that headless argv omits the four flags; headed argv still includes them (chromedp default).

#### Risks & Considerations

- Slightly higher background CPU/network in headless instances (acceptable for short casino sessions).
- If failure persists, next suspects remain provider bot checks or other chromedp defaults (`disable-extensions`, etc.).


## Loop 2 — 2026-11-23T00:05:00-07:00

- **Trigger**: new report
- **Formerly**: `try-limit-of-app-config-exceeded-3`
- **Source**: pasted text + live verification (`p7csnu2sphg4g`, `screenshot-p7csnu2sphg4g-20261122-175524.png`, `./test.md`)

### Bug Assessment: Headless Spribe config error — false `entry ready` + next Chrome flags

#### Report (verbatim or summarized)

> Focus on tighten ready / game_config so this error cannot produce `entry ready`. Next headless Chrome flags to try and remove these two flags: `--disable-remote-fonts` and `--disable-reading-from-canvas`.

**Prior attempts** (`try-limit-of-app-config-exceeded`, `-2`): `headless=new`, automation/WebGL tuning, four background-suppression flags cleared. **Live headless still shows** “Retry limit of app config exceeded!”; worker logged **`entry ready`** in ~9s (`p7csnu2sphg4g`).

#### Symptom

Headless `supervisor start ~/.supervisor/data.json --headless` leaves a **running** instance with registry **`entry ready`**, but screenshots show the Spribe fatal config badge. Headed runs reportedly load the game.

**Expected**: `entry ready` only when the game is past config bootstrap (no retry-limit message); otherwise `ERROR game_config` and teardown.

**Observed**: Broken game UI + **`entry ready`** (false positive).

#### Reproduction

1. `go build -o supervisor ./cmd/supervisor/main.go`
2. `./supervisor start ~/.supervisor/data.json --headless`
3. `./supervisor screenshot <id>` → red **Retry limit of app config exceeded!**
4. `./supervisor logs <id>` → `entry ready` without `ERROR game_config`

**Evidence**: Instance `p7csnu2sphg4g` (2026-11-22); PNG in repo root. Headed contrast not re-run in workspace.

#### Suspected Code Paths

- `internal/worker/aviator.go:50-59` — On `waitReady` **success**, `EnterAviator` returns **without** a final `game_config` check; failure path checks `game_config` only after `waitReady` **error**.
- `internal/worker/aviator.go:341-354` — `aviatorReadyEvaluate`: `crossOriginGameShell` / large `best` iframe area can return **ready true** when inner `contentDocument` is null (cross-origin) — matches visible error in frame Supervisor cannot read from the top document.
- `internal/worker/aviator.go:418-424` — `waitReady` returns **nil** immediately when `aviatorReadyEvaluate` or `gameReadyInChildFrames` is true, **without** re-probing `game_config` on that success path (race: ready fires before error paints, or ready heuristics ignore unreadable error).
- `internal/worker/aviator.go:249-262` — `aviatorConfigErrorScript` only sees iframe text via `contentDocument`; **cross-origin** game hosts skip the error string → `game_config` never fires live.
- `internal/worker/aviator.go:444-468` — `gameReadyInAviatorTargets` probes Spribe targets via CDP but **does not** run config-error text in those frame contexts before declaring ready.
- `internal/browser/chromedp.go` — Headless overrides exist; **`disable-remote-fonts`** and **`disable-reading-from-canvas`** are **not** set in repo or in `chromedp@v0.23.0` `DefaultExecAllocatorOptions` (grep). They may appear from **Chrome’s own headless** defaults on the operator build — treat as headless-only `Flag(name, false)` overrides once confirmed on argv (same pattern as `-2` background flags).

#### Root Cause Hypothesis

**Two coupled problems:**

1. **Detection gap**: Spribe’s error text lives in a **cross-origin** game frame. Top-document `Evaluate` + `iframe.contentDocument` cannot read it; `waitReady` still hits **geometry/shell heuristics** (`crossOriginGameShell`, large iframe, canvas/app-root in readable frames) and exits success → `entry ready` while the operator sees the error overlay.

2. **Loader/config environment**: Removing four background flags did not fix config bootstrap. Operator suspects **`disable-remote-fonts`** and **`disable-reading-from-canvas`** (observed on real Chrome headless invocations) interfere with canvas/text rendering Spribe needs before config succeeds. Not present in chromedp defaults in-tree; must be **unset headless-only** if they appear on the launched command line.

**Confidence**: **high** for false `entry ready` mechanism (documented code paths + live log/screenshot mismatch); **medium** for the two new Chrome flags as config fix (not in chromedp source; need argv diff headed vs headless on operator Chrome).

#### Proposed Remediation

**Preferred** (two tracks in one fix):

##### A. Tighten `game_config` / `waitReady` (P0 — stops lying `entry ready`)

1. **Before any successful return** from `waitReady` and from `EnterAviator`, require `aviatorGameConfigFailed` is false; if true → `game_config`.
2. Extend config-error probing to **chromedp frame targets** (reuse `gameReadyInAviatorTargets` target selection): `Evaluate` the same regex in each Aviator/Spribe target’s `frameBody`, not only top `contentDocument`.
3. Narrow `aviatorReadyEvaluate`: remove or gate `crossOriginGameShell` / “large iframe only” ready when config cannot be read — require inner ready marker **or** target-frame body check, not iframe area alone.
4. Remove or fix `EnterAviator` shell fallback (`waitReady` error → `aviatorGameShellVisible` → `return nil`) unless config-error probe passes in targets.
5. Integration: stand-in with config error in **child target** (or `?frame=configerr` cross-origin simulate) must log `game_config` and never set `entry ready`.

##### B. Headless Chrome flags (P1 — may fix underlying load)

In `AllocatorOptions` headless branch, append (same `Flag(..., false)` pattern as `headlessUnsetBackgroundSuppression`):

- `disable-remote-fonts` → false (omit from argv)
- `disable-reading-from-canvas` → false (omit from argv)

Extend `chromedp_test.go` to assert these flags are **absent** on headless argv (after building opts). Document that headed path unchanged. If operator argv still lists them, investigate Chrome version adding them implicitly.

**Alternatives**:

- Post-ready screenshot OCR in worker — heavy; not v1.
- Headed-only Aviator — rejects headless automation goal.

**Files likely to change**:

- `internal/worker/aviator.go`
- `internal/browser/chromedp.go`
- `internal/browser/chromedp_test.go`
- `tests/integration/onewin_helpers_test.go`, `onewin_aviator_game_config_test.go`
- `specs/007-enter-aviator-onewin/contracts/aviator-entry.md`

**Tests to add or update**:

- Unit/integration: config error inside Spribe-like target must yield `game_config`, not `ready`.
- Unit: headless allocator omits `disable-remote-fonts` and `disable-reading-from-canvas`.
- Regression: existing `TestAviatorReadyOnStandIn` still passes.

#### Risks & Considerations

- Stricter ready may increase `timeout` on slow loads — keep 60s budget; prefer target-frame probes with short timeouts.
- Unsetting font/canvas flags is headless-scoped; minor perf/rendering cost.
- If Chrome never passes those two flags, tests still pass (absent flags).

#### Open Questions

- [NEEDS CLARIFICATION: Operator `chrome --version` and actual headless argv slice showing `disable-remote-fonts` / `disable-reading-from-canvas`.]
- [NEEDS CLARIFICATION: Exact iframe origin of error text on live 1win — Aviaport vs bundled `aviator.html` — for target URL matching.]
- [NEEDS CLARIFICATION: Does headed `start` still reach `entry ready` with playable UI on same `data.json` after stricter ready rules?]


## Loop 3 — 2026-11-23T00:15:00-07:00

- **Trigger**: new report
- **Formerly**: `try-limit-of-app-config-exceeded-4`
- **Source**: pasted text (follow-up to `try-limit-of-app-config-exceeded` failed live test)

### Bug Assessment: Headless Spribe config — User-Agent + unset safebrowsing / enable-features

#### Report (verbatim or summarized)

> Change the User-Agent for headless mode. Let's try to remove these flags too: `--disable-background-networking`, `--safebrowsing-disable-auto-update`, and `--enable-features`

**Chain context**: Live headless 1win Aviator still shows **Retry limit of app config exceeded!** after slugs `-1`…`-3`. Instance `iwquviyzougi2` (post `-3` rebuild) logged `entry ready` while screenshot showed the error (`./test.md` on slug `-3`). Headed runs reportedly work on the same session.

Supervisor **does not** set `--user-agent` today; headless and headed rely on Chrome’s default strings (which may differ under `headless=new`).

#### Symptom

`supervisor start <session> --headless` → Spribe client fails config bootstrap (retry-limit message). Headed start on the same host/session loads the game.

**Expected**: Headless presents a **headed-like** network fingerprint (UA + flags) so Spribe config loads; entry reaches true ready or fails with `game_config`, not silent false ready.

**Observed**: Config error UI persists; prior fixes to flags and ready probes did not resolve live load.

#### Reproduction

1. `go build -o supervisor ./cmd/supervisor/main.go`
2. `./supervisor start ~/.supervisor/data.json --headless`
3. `./supervisor screenshot <id>` → Spribe **Retry limit of app config exceeded!**
4. Optional contrast: same steps without `--headless`

[NEEDS CLARIFICATION: Capture `navigator.userAgent` from headed vs headless on operator Chrome for before/after proof.]

#### Suspected Code Paths

- `internal/browser/chromedp.go:69-98` — `AllocatorOptions` headless branch: no `chromedp.UserAgent`; inherits chromedp `DefaultExecAllocatorOptions` including `enable-features=NetworkService,NetworkServiceInProcess`, `safebrowsing-disable-auto-update`, and (by default) `disable-background-networking` **overridden to off** only on headless via `headlessUnsetBackgroundSuppression` (`-2`).
- `github.com/chromedp/chromedp` `DefaultExecAllocatorOptions` (`allocate.go:96-114`) — sources of `disable-background-networking`, `enable-features`, `safebrowsing-disable-auto-update`.
- `internal/worker/run.go` — open batch runs `EmulateViewport` headless only; **no** `network.SetUserAgentOverride` in worker.
- `internal/worker/aviator.go` — config/ready probes; false `entry ready` on live remains a **parallel** defect if Spribe rejects headless before error text is probe-able (see `-3` test.md).

#### Root Cause Hypothesis

Spribe’s config API likely **rejects or mis-serves** headless clients that look automated or non-desktop: different **User-Agent** (including `HeadlessChrome` or missing platform tokens on some builds), combined with **Puppeteer-style Chrome flags** that headed `VisibleWindow` never strips but headless still inherits (`enable-features`, safe-browsing auto-update off, etc.).

`disable-background-networking` is **already unset** for headless in-tree (`Flag(..., false)`); repeating it in `-4` is **verification/idempotent** unless operator binary predates `-2`. New levers for this slug are **explicit desktop User-Agent** and unsetting **`safebrowsing-disable-auto-update`** and **`enable-features`** on headless only.

**Confidence**: **medium** for UA + remaining chromedp defaults as blockers; **low** until operator compares UA strings and live retest.

#### Proposed Remediation

**Preferred** (headless-only in `AllocatorOptions`):

1. **User-Agent** — Append `chromedp.UserAgent(...)` with a **stable desktop Chrome on Linux** string (constant in `internal/browser`, e.g. aligned to operator’s headed `navigator.userAgent` once captured). Avoid `HeadlessChrome` token. Optional v2: env `SUPERVISOR_HEADLESS_USER_AGENT` override for experiments without rebuild.

2. **Unset flags** (same `Flag(name, false)` pattern as `headlessUnsetBackgroundSuppression`):
   - `disable-background-networking` — **already** in `headlessUnsetBackgroundSuppression`; keep (no headed change).
   - `safebrowsing-disable-auto-update` — add to headless unset list.
   - `enable-features` — add `Flag("enable-features", false)` so chromedp’s `NetworkService,NetworkServiceInProcess` pair is **not** passed on headless (Chrome uses its own defaults). **Do not** remove Supervisor’s separate `disable-features=IsolateOrigins,site-per-process` (casino iframe requirement).

3. **Tests** — Extend `TestAllocatorOptionsHeadlessWindowSize`:
   - Assert `--user-agent=` present with expected constant prefix (`Chrome/`).
   - Assert absent: `safebrowsing-disable-auto-update`, `enable-features`, and (existing) `disable-background-networking`.
   - Headed argv **unchanged** (still has chromedp background + enable-features + safebrowsing flags per current test).

4. **Docs** — One line in `specs/007-enter-aviator-onewin/contracts/aviator-entry.md` headless section: fixed desktop UA + flag unset list.

**Alternatives**:

- CDP `Network.setUserAgentOverride` in `worker/run.go` after navigate — later override; allocator flag is simpler and affects first request.
- Copy UA from headed instance at runtime — complex; constant + env override sufficient for v1.

**Files likely to change**:

- `internal/browser/chromedp.go`
- `internal/browser/chromedp_test.go`
- `specs/007-enter-aviator-onewin/contracts/aviator-entry.md`

**Tests to add or update**:

- Unit: headless argv UA + three flags absent.
- Live: operator headless restart (not CI); document in bug-test.

**Out of scope for this slug** (unless bundled by fix implementer): further `game_config` / target probe work from `-3` failed test — recommend separate follow-up if `-4` loads game but false ready remains.

#### Risks & Considerations

- Removing `enable-features` on headless may affect Chrome networking stack; watch for regressions in blank `start --headless` integration tests.
- Hard-coded UA ages; document bump cadence or env override.
- Spribe may still block on other flags (`disable-extensions`, WebGL path); `-4` is one experiment, not guaranteed complete fix.
- Fake UA vs real Chrome version mismatch could trigger other checks — prefer UA matching operator’s headed string when known.

#### Open Questions

- [NEEDS CLARIFICATION: Headed vs headless `navigator.userAgent` on operator WSL2 Chrome.]
- [NEEDS CLARIFICATION: Does live config request return 403/blocked in Network tab when error shows?]
- [NEEDS CLARIFICATION: Should UA match Windows if 1win expects Windows clients despite WSL2 host?]

