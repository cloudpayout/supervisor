# Bug Verification: Headless Aviator shows Spribe “Retry limit of app config exceeded!”

- **Slug**: try-limit-of-app-config-exceeded
- **Tested**: 2026-11-23T00:25:00-07:00
- **Assessment**: ./assessment.md
- **Fix**: ./fix.md
- **Result**: verified

The original slug directory had no `test.md`. Verification starts at Loop 1.

## Loop 1 — 2026-11-22T23:58:00-07:00

- **Trigger**: new report
- **Formerly**: `try-limit-of-app-config-exceeded-2`

### Bug Verification: Headless Spribe config retry — chromedp background suppression flags

#### Summary

Automated checks confirm headless Chrome no longer receives the four background-suppression flags and related Aviator/headless integration tests pass. Live headless reproduction on 1win was **not** run in this environment, so whether the Spribe “Retry limit of app config exceeded” symptom is gone remains **operator-unverified**.

#### Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | `./supervisor start <session> --headless` on live 1win Aviator | skipped | Requires operator session, live casino; not run in workspace |
| New / updated tests | `go test ./internal/browser/... -count=1 -v` | pass | `TestAllocatorOptionsHeadlessWindowSize` passes |
| Regression suite (browser/worker/unit) | `go test ./internal/worker/... ./tests/unit/... -count=1` | pass | No regressions in adjacent packages |
| Regression suite (integration Aviator/headless) | `go test ./tests/integration/ -run 'TestHeadlessViewport\|TestAviator' -count=1 -timeout 5m` | pass | ~99s; includes stand-in Aviator paths |
| Lint / type-check | `go test` compile via above | pass | Go 1.27 module |

#### Output Excerpts

```text
--- PASS: TestAllocatorOptionsHeadlessWindowSize (0.00s)
PASS
ok  	github.com/cloudpayout/supervisor/internal/browser	0.008s

ok  	github.com/cloudpayout/supervisor/tests/integration	98.787s
```

#### Residual Risks

- Fix only removes four chromedp flags; Spribe may still fail headless for other defaults (`disable-extensions`, provider bot checks, WSL2 GPU).
- Headed vs headless behavioral parity was not re-tested live.
- Prior slug `try-limit-of-app-config-exceeded` changes (WebGL, `game_config`) are assumed still in tree; this verification does not re-run that slug’s live checklist.

#### Recommendation

Hold full closure until the operator confirms on the same machine that failed before:

1. `go build -o supervisor ./cmd/supervisor/main.go`
2. `./supervisor start ~/.supervisor/data.json --headless`
3. Expect game UI (not config retry banner) and worker log `entry ready` (not `ERROR game_config`).

If live still fails, capture logs and re-run `/speckit-bug-assess` with network/HAR evidence or the next flag suspects from the assessment.


## Loop 2 — 2026-11-23T00:12:00-07:00

- **Trigger**: new report
- **Formerly**: `try-limit-of-app-config-exceeded-3`

### Bug Verification: Headless Spribe config error — false `entry ready` + next Chrome flags

#### Summary

After rebuilding with the `-3` fix, live headless 1win **still** shows **Retry limit of app config exceeded!** in screenshots, and the worker still logs **`entry ready`** without `ERROR game_config`. Automated tests pass. The primary symptom (broken game) and the false-ready defect **both persist** on instance `iwquviyzougi2`.

#### Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | `go build`; `./supervisor start ~/.supervisor/data.json --headless`; `screenshot iwquviyzougi2` | **fail** | Same Spribe error badge in PNG `screenshot-iwquviyzougi2-20261122-180812.png` |
| Registry / logs | `status`, `logs iwquviyzougi2` | **fail** | `entry ready` at 00:07:33 (~18s after entering); no `game_config` |
| New / updated tests | `go test ./internal/browser/... ./internal/worker/... -count=1` | pass | |
| Regression suite | `go test ./tests/integration/ -run 'TestAviator\|TestAllocatorOptions' -count=1 -timeout 5m` | pass | ~98s |
| Lint / type-check | via `go test` | pass | |

#### Output Excerpts

Operator log (`iwquviyzougi2`, post-rebuild):

```text
2026-11-23T00:07:14Z NOTICE worker started
2026-11-23T00:07:15Z NOTICE entry entering
2026-11-23T00:07:33Z NOTICE entry ready
```

```text
ok  	github.com/cloudpayout/supervisor/internal/browser	0.007s
ok  	github.com/cloudpayout/supervisor/internal/worker	0.004s
ok  	github.com/cloudpayout/supervisor/tests/integration	98.204s
```

#### Residual Risks

- Config error text may render in a CDP target whose URL does not match `aviatorTargetURL`, so `aviatorGameConfigFailedInTargets` never runs there.
- Error may be canvas/shadow-only (not in `body.innerText`), evading regex probe while looser ready paths still match.
- Headless Chrome flag unsetting did not restore Spribe config load; further argv diff vs headed required.
- Stale instance `p7csnu2sphg4g` also showed `ready` in `status` during operator session (pre-fix instance still running).

#### Recommendation

**Reopen** — run `/speckit-bug-assess` (e.g. slug `try-limit-of-app-config-exceeded`) with: (1) CDP `Target.getTargets` / URL list during error state; (2) screenshot-based or frame-target selector probe for Spribe error node; (3) block `entry ready` until inner game markers pass **and** config probe in **every** child target attached to the game iframe. Stop operator `p7csnu2sphg4g` when testing to avoid confusion. Consider headed argv dump vs headless for next flag experiments (`disable-extensions`, etc.).


## Loop 3 — 2026-11-23T00:25:00-07:00

- **Trigger**: new report
- **Formerly**: `try-limit-of-app-config-exceeded-4`

### Bug Verification: Headless Spribe config — User-Agent + unset safebrowsing / enable-features

#### Summary

After the `-4` fix (desktop **User-Agent**, unset `safebrowsing-disable-auto-update` and `enable-features`), live headless 1win Aviator **loads and shows playable UI** (bet panels, multiplier history). The Spribe **Retry limit of app config exceeded!** badge no longer appears on instance `jwbghxipdo7h2`. Automated tests pass.

#### Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | `go build`; `./supervisor start ~/.supervisor/data.json --headless`; `screenshot jwbghxipdo7h2` | **pass** | Game UI visible in `screenshot-jwbghxipdo7h2-20261122-230909.png` |
| Registry / logs | `logs jwbghxipdo7h2`, `status` | pass | `entry ready` ~18s after entering |
| New / updated tests | `go test ./internal/browser/... -run TestAllocatorOptionsHeadlessWindowSize -v` | pass | UA + flag assertions |
| Regression suite | `go test ./tests/integration/ -run 'TestHeadlessViewport\|TestAviator' -count=1 -timeout 5m` | pass | ~122s |
| Lint / type-check | via `go test` | pass | |

#### Output Excerpts

Operator log (`jwbghxipdo7h2`):

```text
2026-11-23T05:08:07Z NOTICE worker started
2026-11-23T05:08:11Z NOTICE entry entering
2026-11-23T05:08:29Z NOTICE entry ready
```

```text
--- PASS: TestAllocatorOptionsHeadlessWindowSize (0.00s)
ok  	github.com/cloudpayout/supervisor/internal/browser	0.009s
ok  	github.com/cloudpayout/supervisor/tests/integration	122.459s
```

Live screenshot: Aviator play surface with **Apuesta** controls and multiplier strip (not config retry error).

#### Residual Risks

- 1win notification modal still overlays the page; unrelated to Spribe config.
- Hard-coded UA Chrome/131 may drift from operator Chrome; use `SUPERVISOR_HEADLESS_USER_AGENT` if regressions appear after browser upgrade.
- Prior Loop 2 false-ready concerns should be spot-checked on future builds; this run shows **legitimate** ready aligned with visible game UI.

#### Recommendation

**Close Loop 3 for live headless load** on operator WSL2 session tested. Optionally treat earlier loops as historical only, or archive the failed Loop 2 test as the pre-Loop 3 baseline. Re-verify after major Chrome upgrades.

