# Implementation Plan: Aviator Auto Cashout (session data)

**Branch**: `024-cashout-for-aviator` | **Feature directory**: `specs/024-cashout-for-aviator` | **Date**: 2026-12-02 (plan revised 2026-12-03) | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/024-cashout-for-aviator/spec.md` (slug: `cashout-for-aviator`). Planning note: the worker script that turns on auto cashout mode MUST be `internal/worker/scripts/setting-autocashout.js`.

## Summary

Require `data.auto_cashout` on every `onewin` session file. After **`EnterAviator` succeeds** (007 “Aviator ready” — game shell reached, registry still `entering`), the worker runs embedded **`setting-autocashout.js`** in the **same CDP probe order as `scores.Refresh`** (one **aviator-next** page target via regex, then `Page.getFrameTree` + `pickPreferredGameFrame` + isolated-world evaluate), then sets registry `entry=ready`, then starts the 023 scores observer in a background goroutine. No new operator commands. Stand-in game-frame HTML gains bet-pane controls matching script selectors. Parse failures and configuration failures follow existing silent teardown rules for entry; a non-fatal scores-observer failure after `ready` does not tear down the instance.

**Post–MVP delivery (2026-12-03)**: Live 1win OOPIF (aviaport loader vs `aviator-next` game doc) required MutationObserver-based script waits, `EvalAwaitPromise`, aviator-next-only CDP/frame selection (regex host), and detach-safe target contexts; background scores install was aligned with `Refresh` so `game scores` and instance logs stay consistent. See [contracts/aviator-autocashout.md](./contracts/aviator-autocashout.md) and **Post-implementation design** below.

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, constitution)

**Primary Dependencies**: chromedp v0.23.0 (frame evaluate, same target rules as `aviator.go` / `scores.go`); existing `internal/session`, `internal/worker`, `internal/registry`

**Storage**: Session file on disk only; multiplier not stored in registry

**Testing**: `go test -timeout 45m ./...` (integration package needs well over the Go default 10m per-package timeout); extend `tests/integration/onewin_*` and `casino_helpers_test.go` session builders; unit tests for `data` parse; stand-in DOM in `onewin_helpers_test.go` game frames. CI: [`.github/workflows/default-checks.yml`](../../.github/workflows/default-checks.yml).

**Target Platform**: Linux / WSL2

**Project Type**: CLI (`cmd/supervisor`)

**Performance Goals**: **Stand-in**: 007 entry budget + auto-cashout within **≤ 120s** to registry `entry=ready` (original SLO). **As-built (live-tolerant)**: outer `SetAutoCashout` poll budget **90s**; per-evaluate DOM wait up to **55s** via injected `AUTO_CASHOUT_DOM_WAIT_MS`; **250ms** between retryable CDP polls. Scores socket `Refresh` remains **10s** per `game scores` request (023).

**Constraints**: chromedp only; no secrets in errors; no in-round play; script path fixed at `internal/worker/scripts/setting-autocashout.js`; first bet pane only

**Scale/Scope**: `onewin` + `aviator`; amends 007 session contract and worker entry tail

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Spec Before Implementation | Pass | Spec `024-cashout-for-aviator` |
| II. CLI as the Operator Interface | Pass | Still `start` / `status` / `screenshot` / `stop` |
| III. Multiple Browser Instances | Pass | Per-instance worker entry unchanged |
| IV. Supervisor Owns the Run | Pass | Embedded script runs inside worker lifecycle |
| V. Named Casinos and Games Only | Pass | `onewin` + `aviator` only |
| Technical: Go, chromedp, secrets | Pass | Multiplier not a secret; cookies unchanged |
| Delivery: default tests off live | Pass | [quickstart.md](./quickstart.md) |

**Gate result**: Pass.

**Post–Phase 1 re-check**: Pass. [research.md](./research.md), [data-model.md](./data-model.md), and [contracts/](./contracts/) keep registry free of secrets; stand-in-only default tests.

## Project Structure

### Documentation (this feature)

```text
specs/024-cashout-for-aviator/
├── plan.md
├── spec.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── session-file.md
│   └── aviator-autocashout.md
├── checklists/
│   └── requirements.md
└── tasks.md             # /speckit-tasks — not created here
```

### Source Code (repository root)

```text
internal/worker/
├── scripts/
│   └── setting-autocashout.js   # authoritative UI automation; async IIFE + MutationObserver
├── spribe_probe.go              # aviator-next CDP URL regex, pickFirstAviatorNextCDPTarget, frame tree, isolated-world evaluate (023 + 024)
├── autocashout.go               # go:embed, SetAutoCashout; calls spribe_probe (one target / one frame per poll, AwaitPromise)
├── autocashout_test.go          # URL helpers, retryable step mapping
├── scores.go                    # Refresh / observer (023); same aviator-next probe family as 024
├── aviator.go                   # entry; supplemental aviator-next CDP probe (007)
└── run.go                       # SetAutoCashout before entry=ready; SUPERVISOR_AUTOCASHOUT_DEBUG

internal/session/
└── file.go                      # parse data.auto_cashout for onewin

.grok/skills/aviator-oopif/       # operational OOPIF/CDP triage (entry, scores, auto-cashout)

tests/unit/
└── session_file_test.go         # data required, validation, unknown keys

tests/integration/
├── onewin_helpers_test.go       # bet-pane DOM in frame=live / frame=1
├── casino_helpers_test.go       # session JSON includes data for onewin
├── onewin_aviator_confirmation_test.go  # update session + assert ready
└── onewin_aviator_autocashout_test.go   # optional focused tests (new)
```

**Structure Decision**: Keep UI logic in the checked-in JS file; Go owns orchestration, embed, frame selection, and error mapping.

## Design

### Session parse

1. When `casino` resolves to `onewin`, decode required `data` object with `DisallowUnknownFields` on a dedicated struct.
2. Validate `auto_cashout` is `json.Number` or float64, finite, `>= 0`.
3. Extend return type: add `AutoCashout float64` alongside `PlayPreferences` (or embed in preferences) for worker wiring.
4. Update every integration helper that builds `onewin` session JSON.

### Worker entry (`run.go`)

Current block (simplified):

```text
EnterAviator → [demo dismiss] → entry=ready → scores observer
```

New block:

```text
EnterAviator → [demo dismiss] → SetAutoCashout(script, AutoCashout) → entry=ready → scores observer
```

Any failure in `SetAutoCashout` returns error from worker task → instance teardown (existing path).

### `SetAutoCashout` (`autocashout.go`) — as built

1. `//go:embed scripts/setting-autocashout.js`
2. Prefix evaluate expression: `AUTO_CASHOUT_DOM_WAIT_MS` (capped, derived from poll deadline) + `AUTO_CASHOUT_MULTIPLIER` (JSON number) + embedded script body.
3. **Probe order** (helpers in `internal/worker/spribe_probe.go`, same family as `ScoresBinding.Refresh`): `pickFirstAviatorNextCDPTarget` on `chromedp.Targets` when a page URL matches `^https?://aviator-next\.spribegaming(?:\d+\.click|\.com)`; else root tab `listPageFrames` (`Page.getFrameTree`), **`pickPreferredGameFrame`** with `autocashoutGameFrameURL` (regex or stand-in `frame=1` / `frame=live`), and `evaluateInIsolatedWorld` with isolated world **`supervisorAutoCashout`** and `AwaitPromise`.
4. **Frame / target scope**: at most **one** aviator-next CDP page target and **one** matching frame per poll. **Aviaport** loader and the 1win play tab are not evaluated on the target pass (OOPIF fallbacks use frame tree + isolated world).
5. Target contexts use **`chromedp.WithDetachOnCancel`** (same detach-safe pattern as scores) so probe cancellation does not detach OOPIF targets.
6. Script is an **async IIFE** returning a **Promise**; Go uses **`chromedp.EvalAwaitPromise`** (frame path: `runtime.Evaluate` + `AwaitPromise`). DOM readiness uses **MutationObserver** in JS—not fixed busy-poll loops through the Spribe loader.
7. Outer loop: **90s** `autocashoutBudget`; retryable `step` tokens (e.g. `no_pane`) re-poll every **250ms**; non-retryable steps fail immediately (`autocashout:<step>`).
8. Optional instance-log trace: `SUPERVISOR_AUTOCASHOUT_DEBUG=1` → `NOTICE autocashout: …` via `BindAutoCashoutDebug` (no cookie values).

Do not log multiplier on operator stderr at info level; debug env is for triage only.

### Scores observer (023) after `entry=ready`

Ordering unchanged: **`InstallAviatorScoresObserver`** and `pollKnownTargets` start only after registry `entry=ready` (cashout remains on the critical path).

**Post-implementation alignment**: Binding-only observer install often missed `aviator-next` when `chromedp.Targets` listed only the 1win play tab. The background goroutine now calls **`Refresh`** on a **2s** throttle (same frame-tree pull as `game scores`) to seed `hasSnapshot`; residual binding-only failure logs **`NOTICE scores observer: …`**, not `ERROR`, because `RequestSnapshot` / `game scores` already uses `Refresh` and does not depend on push binding.

### Operational knowledge

Live OOPIF framing (when DevTools shows panes but the worker reports `no_pane` / `evaluate exception`) is documented in `.grok/skills/aviator-oopif/` (replaces slash-only `aviator-oopif-scores-read`).

### Stand-in

Amend `frame=live` and `frame=1` responses in `onewin_helpers_test.go` to include:

- `.controls` / `app-bet-control` (one pane)
- Automatic tab + `.second-row` toggling via `.d-none`
- `.cashout-block`, switch `div.off`, `.cashout-spinner` input

Optional `ping('autocashout', multiplier)` on success for event-based tests.

### CLI / registry

No changes. `entry=ready` semantics tightened: implies auto-cashout configured for `onewin` sessions subject to 024.

### Complexity Tracking

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| Breaking 007 session files | Product mandate: every run specifies cashout | Optional `data` rejected in spec clarify |
| External JS file | User-required script path; DOM churn isolated | All-inline Go strings duplicate user-owned script |

## Phase 0 / Phase 1 outputs

| Artifact | Status |
|----------|--------|
| [research.md](./research.md) | Complete — no NEEDS CLARIFICATION |
| [data-model.md](./data-model.md) | Complete |
| [contracts/session-file.md](./contracts/session-file.md) | Complete |
| [contracts/aviator-autocashout.md](./contracts/aviator-autocashout.md) | Complete |
| [quickstart.md](./quickstart.md) | Complete |
| Post–MVP implementation notes | This document **§ Post-implementation design** (2026-12-03) |
| [contracts/aviator-autocashout.md](./contracts/aviator-autocashout.md) | Updated for MutationObserver, `EvalAwaitPromise`, scores-aligned probes |

## Post-implementation design (2026-12-03)

Delivered after tasks T001–T023 and live validation on 1win Aviator:

| Original plan assumption | As-built change | Rationale |
|--------------------------|-----------------|-----------|
| Single `evaluateInFrame`, **60s** budget | Poll loop **90s**, per-eval DOM wait up to **55s**, **250ms** retry interval | Loader → `aviator-next`; `no_pane` on aviaport until game doc mounts |
| Static script / tight JS busy-wait | **MutationObserver** + **Promise**; Go **EvalAwaitPromise** | Rapid re-eval caused `evaluate exception`; panes appear asynchronously |
| Broad `aviatorTargetURL` / sorted multi-target probe | **Single aviator-next host** via regex + `pickFirstAviatorNextCDPTarget`; frame tree uses same matcher | Avoids aviaport CDP noise; aligns 007 / 023 / 024 (2026-12 follow-up) |
| Scores observer binding only | Throttled **`Refresh`** in `InstallAviatorScoresObserver`; non-fatal **NOTICE** on timeout | `game scores` already succeeds via `Refresh`; background `ERROR scores unavailable` was misleading |
| Default `go test ./...` **10m** | **45m** package timeout in CI | Integration suite runtime >> 10 minutes |

Script authority remains `internal/worker/scripts/setting-autocashout.js`; Go owns embed, probes, budgets, and error mapping only.