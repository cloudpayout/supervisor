# Bug Fix: Headless Aviator shows Spribe “Retry limit of app config exceeded!”

- **Slug**: try-limit-of-app-config-exceeded
- **Fixed**: 2026-11-23T00:20:00-07:00
- **Assessment**: ./assessment.md
- **Status**: applied

## Summary

Hardened headless Chrome allocation for embedded Spribe (`headless=new`, no automation infobar, WebGL via SwiftShader) and taught Aviator entry to fail fast with `game_config` when the Spribe config retry error is visible, instead of treating a broken game shell as ready.

## Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/browser/chromedp.go` | modified | Headless-only Chrome flags for casino embeds |
| `internal/browser/chromedp_test.go` | modified | Assert `headless=new`, no `enable-automation` |
| `internal/worker/aviator.go` | modified | Config error probe; narrowed ready heuristics |
| `tests/integration/onewin_helpers_test.go` | modified | Stand-in `?frame=configerr` fixture |
| `tests/integration/onewin_aviator_game_config_test.go` | added | Integration regression for `game_config` |
| `specs/007-enter-aviator-onewin/contracts/aviator-entry.md` | modified | Document `game_config` + headless allocator |
| `specs/012-headless-mode-viewport/quickstart.md` | modified | Live headless Aviator verification scenario |

## Diff Highlights (optional)

Headless allocator append:

- `--headless=new`, `enable-automation` disabled, `AutomationControlled` blink feature off, `enable-webgl` + `use-angle=swiftshader`.

`waitReady` polls `aviatorConfigErrorScript` and returns `game_config` before timeout when the Spribe message is visible in the page or same-origin iframes.

## Tests Added or Updated

- `internal/browser/chromedp_test.go::TestAllocatorOptionsHeadlessWindowSize` — headless=new and no automation flag.
- `tests/integration/onewin_aviator_game_config_test.go::TestAviatorGameConfigErrorRemovesInstance` — stand-in config error → log `ERROR game_config`, instance removed.

## Local Verification

- Commands run: `go test ./internal/browser/... ./internal/worker/... -count=1` → pass
- Commands run: `go test ./tests/integration/ -run 'TestAllocatorOptionsHeadlessWindowSize|TestAviatorGameConfigError|TestAviatorReadyOnStandIn' -count=1 -timeout 5m` → pass (~5s)
- Manual checks: none (live 1win headless not run in workspace)

## Deviations from Assessment

- Did not add optional gated live headless screenshot test (assessment listed as optional / off in CI).
- GPU path uses `use-angle=swiftshader` only; no per-OS branching yet.

## Follow-ups

- Operator verification: `./supervisor start ~/.supervisor/data.json --headless` on WSL2 live 1win; confirm game loads and logs show `entry ready`.
- If `game_config` still appears live, capture failing config network requests via CDP for the next assess cycle.

## Loop 1 — 2026-11-22T23:54:00-07:00

- **Trigger**: hypothesis changed
- **Formerly**: `try-limit-of-app-config-exceeded-2`

### Bug Fix: Headless Spribe config retry — chromedp background suppression flags

#### Summary

For headless instances only, Supervisor now clears chromedp’s four background-suppression Chrome flags so Spribe’s config requests and timers are not throttled while the game iframe loads.

#### Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/browser/chromedp.go` | modified | `headlessUnsetBackgroundSuppression` |
| `internal/browser/chromedp_test.go` | modified | Assert four flags absent (headless) / present (headed) |
| `specs/007-enter-aviator-onewin/contracts/aviator-entry.md` | modified | Document headless background policy |

#### Diff Highlights (optional)

Headless-only allocator overrides (chromedp `Flag(name, false)` → flag omitted from argv):

- `disable-background-networking`
- `disable-background-timer-throttling`
- `disable-backgrounding-occluded-windows`
- `disable-renderer-backgrounding`

#### Tests Added or Updated

- `internal/browser/chromedp_test.go::TestAllocatorOptionsHeadlessWindowSize` — pins headless vs headed background flag behavior.

#### Local Verification

- Commands run: `go test ./internal/browser/... ./tests/integration/ -run 'TestAllocatorOptionsHeadlessWindowSize|TestAviatorGameConfig|TestAviatorReadyOnStandIn' -count=1` → pass
- Manual checks: live headless 1win not run in workspace

#### Deviations from Assessment

- Assessment written in-repo for this slug (no prior `/speckit-bug-assess` run); content matches user-supplied root-cause flags.
- No additional chromedp defaults changed beyond the four named flags.

#### Follow-ups

- Operator: rebuild and `./supervisor start <session> --headless`; confirm game loads and `entry ready`.
- If error persists, compare full headless vs headed argv and consider `disable-extensions` next.


## Loop 2 — 2026-11-23T00:10:00-07:00

- **Trigger**: hypothesis changed
- **Formerly**: `try-limit-of-app-config-exceeded-3`

### Bug Fix: Headless Spribe config error — false `entry ready` + next Chrome flags

#### Summary

Headless Chrome no longer passes `disable-remote-fonts` or `disable-reading-from-canvas`. Aviator entry probes Spribe config errors in CDP game targets and drops iframe-size-only ready heuristics, so `entry ready` cannot succeed while the retry-limit message is visible.

#### Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/browser/chromedp.go` | modified | `headlessUnsetCanvasAndFonts` |
| `internal/browser/chromedp_test.go` | modified | Assert font/canvas flags absent |
| `internal/worker/aviator.go` | modified | Target config probe; stricter `waitReady`; no shell fallback |
| `specs/007-enter-aviator-onewin/contracts/aviator-entry.md` | modified | Ready + headless flag policy |

#### Diff Highlights (optional)

- `aviatorGameConfigFailedInTargets` / `aviatorGameConfigFailedAny` — config regex in Spribe CDP targets.
- Removed `crossOriginGameShell`, large-iframe-only, and small-iframe-size ready paths from `aviatorReadyEvaluate`.
- `EnterAviator` final `aviatorGameConfigFailedAny` gate; removed timeout→shell→`return nil` bypass.
- Headless: `Flag("disable-remote-fonts", false)`, `Flag("disable-reading-from-canvas", false)`.

#### Tests Added or Updated

- `internal/browser/chromedp_test.go::TestAllocatorOptionsHeadlessWindowSize` — six unset headless flags.
- Regression: `TestAviatorGameConfigErrorRemovesInstance`, `TestAviatorReadyOnStandIn`, full `TestAviator*` suite.

#### Local Verification

- Commands run: `go test ./internal/browser/... ./internal/worker/... -count=1` → pass
- Commands run: `go test ./tests/integration/ -run 'TestAviator|TestAllocatorOptions' -count=1 -timeout 5m` → pass (~104s)
- Manual checks: live headless 1win not run in workspace

#### Deviations from Assessment

- `aviatorGameShellVisible` left defined but unused (no callers); removal deferred to avoid unrelated diff.

#### Follow-ups

- Operator: rebuild; headless `start` — expect `entry ready` only with playable UI, or `ERROR game_config` when badge visible.
- If config error persists without false ready, next assess: remaining chromedp defaults (`disable-extensions`, etc.).


## Loop 3 — 2026-11-23T00:20:00-07:00

- **Trigger**: hypothesis changed
- **Formerly**: `try-limit-of-app-config-exceeded-4`

### Bug Fix: Headless Spribe config — User-Agent + unset safebrowsing / enable-features

#### Summary

Headless runs now send a fixed desktop Linux Chrome **User-Agent** (with `SUPERVISOR_HEADLESS_USER_AGENT` override) and omit chromedp’s **`safebrowsing-disable-auto-update`** and **`enable-features`** flags, alongside existing headless Spribe allocator tuning.

#### Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/browser/chromedp.go` | modified | `DefaultHeadlessUserAgent`, `HeadlessUserAgent()`, `headlessUnsetChromedpDefaults` |
| `internal/browser/chromedp_test.go` | modified | UA + flag assertions |
| `specs/007-enter-aviator-onewin/contracts/aviator-entry.md` | modified | Headless UA + flag policy |

#### Diff Highlights (optional)

- `--user-agent=<DefaultHeadlessUserAgent>` on headless only.
- `Flag("safebrowsing-disable-auto-update", false)` and `Flag("enable-features", false)` in headless unset block.
- `disable-background-networking` remains unset via existing `headlessUnsetBackgroundSuppression` (no headed change).

#### Tests Added or Updated

- `internal/browser/chromedp_test.go::TestAllocatorOptionsHeadlessWindowSize` — desktop UA present; `enable-features` / safebrowsing absent on headless; headed keeps `enable-features`, no forced UA.
- Regression: `TestHeadlessViewport`, `TestAviator*` integration (~113s).

#### Local Verification

- Commands run: `go test ./internal/browser/... ./tests/integration/ -run 'TestAllocatorOptionsHeadlessWindowSize|TestHeadlessViewport|TestAviator' -count=1 -timeout 5m` → pass
- Manual checks: live headless 1win not run in workspace

#### Deviations from Assessment

- None.

#### Follow-ups

- Operator: `go build` and headless `start`; compare game screenshot and optional `navigator.userAgent` in headed vs headless.
- If still failing, set `SUPERVISOR_HEADLESS_USER_AGENT` to match headed `navigator.userAgent` exactly before next assess cycle.

