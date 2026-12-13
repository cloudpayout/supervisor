# Implementation Plan: Enter and Configure Aviator on Brazino

**Branch**: `030-enter-aviator-brazino` | **Date**: 2026-12-13 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/030-enter-aviator-brazino/spec.md`

## Summary

Register game `aviator` for casino `brazino` in Supervisor's authoritative catalog (`https://www.brazino777.mx/game/aviator`) and extend full `onewin` Aviator parity to `brazino`: direct-launch Spribe Aviator entry without an outer-page currency/demo modal, mandatory `data.auto_cashout` first-pane setup, cumulative post-load `game scores` (excluding pre-load history), mandatory `data.strategy` wait-and-bet execution with `waiting`/`careful`/`betting` activity states and drift/bet safety stops, live `session info` `balance`, and `supervisor casinos` listing `brazino` → ` - aviator`. Because Brazino is always Spanish, offers real-money play only, and launches directly in the account's active currency, `brazino` session files strictly reject `demo`, `locale`, and `currency` at parse time, direct-launch readiness strictly requires an inner Spribe game-ready marker (including via `Page.getFrameTree` isolated-world probing for OOPIFs, never matching an outer wrapper div), and numeric/balance helpers handle Spanish comma decimals and direct `aviator-next` balance fallback while preserving 100% of existing `onewin` and blank-start behavior.

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, module `github.com/cloudpayout/supervisor`)

**Primary Dependencies**: `github.com/chromedp/chromedp v0.23.0`, `github.com/chromedp/cdproto v0.159.0`, `github.com/spf13/cobra v1.10.2`, `github.com/shirou/gopsutil/v4 v4.26.10`

**Storage**: Local XDG JSON instance registry (`instances.json` via `internal/registry`), per-instance ephemeral Chrome profile directories (`$XDG_DATA_HOME/supervisor/profiles/<id>/`), per-instance Unix domain capture socket (`CAPTURE`, `SCORES`, `BALANCE`, `HTML_SAVE`, `WATCH`), and per-instance log files (`$XDG_STATE_HOME/supervisor/logs/<id>.log`). No registry schema changes.

**Testing**: Go standard `testing` package split into fast default suite (`go test ./...`, zero browser launches — Constitution v1.4.0 gate) and explicit browser integration suite (`go test -tags slow -timeout 45m ./tests/integration/` using repo `bin/chrome-headless-shell` and the single shared loopback HTTP stand-in).

**Target Platform**: Linux and WSL2 CLI environments (headed Chrome and bundled `chrome-headless-shell`).

**Project Type**: CLI (`cmd/supervisor` + `internal/*` packages).

**Performance Goals**: `start` non-blocking after registration; Aviator ready within 60s; total configured entry (entry + first-pane auto-cashout) within 2 minutes (`autocashoutBudget` = 90s); `game scores`, `screenshot`, and `session info` within 15s (balance socket CLI budget 12s, worker handler 8s); `casinos` offline in <1s.

**Constraints**: Zero new top-level commands or flags; strict runtime-only session cookies never exposed in argv, logs, errors, registry, screenshot filenames, or repo files; zero live casino network calls in automated tests; reject `demo`/`locale`/`currency` for `brazino` at parse time; no regression to `onewin` or blank starts.

**Scale/Scope**: Single-host multi-instance CLI supervising isolated `onewin` and `brazino` browser instances concurrently without cross-instance leakage.

## Constitution Check

*GATE: Evaluated before Phase 0 research and re-checked post-Phase 1 design.*

| Principle / Constraint | Pre-Design Status | Post-Design Status | Evidence |
|---|---|---|---|
| **I. Spec Before Implementation** | PASS | PASS | `specs/030-enter-aviator-brazino/spec.md` complete with 3 operator clarifications resolved and 16/16 quality checklist items passing; all changes trace to FR-001–FR-019 and SC-001–SC-006. |
| **II. CLI as the Operator Interface** | PASS | PASS | Uses existing `start`, `status`, `stop`, `screenshot`, `session info`, `game scores`, `casinos`, `logs`; no non-CLI surface or new top-level commands added. |
| **III. Multiple Browser Instances** | PASS | PASS | Each `brazino` run launches an isolated `chromedp` instance with its own profile directory; concurrent `brazino` and `onewin` runs stay fully isolated. |
| **IV. Supervisor Owns the Run** | PASS | PASS | Worker owns launch, direct Aviator entry, auto-cashout, strategy runner, and teardown; `stop`, safety stops, and entry failures kill Chrome and remove the profile directory. |
| **V. Named Casinos and Games Only** | PASS | PASS | Uses lowercase ASCII identifiers `brazino` and `aviator` only; rejects `Brazino`, `brazino777`, `www.brazino777.mx`, and `brazino777.bet.br`. |
| **Technical Constraints** | PASS | PASS | Go 1.27.1 (`go.mod`), `github.com/cloudpayout/supervisor`, `chromedp`, sequential spec dir `030-enter-aviator-brazino`, runtime-only cookies never committed or logged. |
| **Fast Default Tests (v1.4.0)** | PASS | PASS | `go test ./...` launches zero browsers and verifies catalog, session validation, worker/strategy helpers, `casinos`, `session info` (with mock socket), `game scores` CLI gating, and help text. Browser stand-in tests remain tagged `//go:build slow`. |
| **Plan Artifact Hygiene** | PASS | PASS | `research.md` (4 design decisions), `data-model.md` (catalog & session contract changes), `contracts/` (2 amended operator contracts), and `quickstart.md` (manual live Brazino verification guide beyond default tests) each meet `.specify/memory/workflow.md` criteria. |

## Project Structure

### Documentation (this feature)

```text
specs/030-enter-aviator-brazino/
├── spec.md                              # Feature specification (clarified & validated)
├── plan.md                              # This file (/speckit-plan output)
├── research.md                          # Phase 0 design decisions
├── data-model.md                        # Phase 1 catalog & session entity updates
├── quickstart.md                        # Phase 1 fast, slow, and manual live validation guide
├── contracts/
│   ├── brazino-session-file.md          # Amended Brazino session JSON contract
│   └── cli-surface.md                   # Amended CLI contracts (casinos, start, session info, game scores)
├── checklists/
│   └── requirements.md                  # Spec quality checklist (16/16 passed)
└── tasks.md                             # Phase 2 output (/speckit-tasks - not created here)
```

### Source Code (repository root)

```text
internal/
├── casino/
│   └── catalog.go                       # Register brazino Game="aviator", PlayURL/StartURL, capability flags
├── session/
│   └── file.go                          # Generalize data validation by Game=="aviator"; reject demo/locale/currency for brazino
├── strategy/
│   └── parse.go                         # Harden ParseMultipliers for Spanish comma decimals ("1,63x")
├── cli/
│   ├── session_info.go                  # Generalize sessionBalanceEligible to any aviator casino; update --help wording
│   └── game_scores.go                   # Update --help wording from onewin-only to aviator-enabled casinos
└── worker/
    ├── run.go                           # Replace inst.Casino=="onewin" gates with catalog Game=="aviator"; call EnterAviatorForCasino
    ├── aviator.go                       # Add EnterAviatorForCasino, EnterAviatorDirect, strict direct iframe + frame-tree ready probe
    ├── balance.go                       # Keep aviaport Priority 0; add fallback to aviator-next only when aviaport is absent
    ├── strategy.go                      # Harden VerifyAutoCashout parseFloat for Spanish comma decimals ("2,35")
    ├── scripts/
    │   ├── setting-autocashout.js       # Harden parseFloat for Spanish comma decimals ("2,35")
    │   └── read-balance.js              # Keep .header .header__balance primary; add safe fallback for direct aviator-next header balance
    ├── aviator_target_test.go           # Unit test brazino play URL rejected as game doc; direct-launch target helpers
    ├── balance_test.go                  # Unit tests for direct aviator-next fallback when aviaport is absent & brazino shell rejection
    └── strategy_test.go                 # Unit test Spanish comma-decimal multiplier parsing & brazino strategy state isolation

tests/
├── unit/
│   ├── catalog_test.go                  # Update brazino Game=="aviator", StartURL("brazino",""), capability flags, casinos order
│   ├── casinos_format_test.go           # Update expected catalog output: brazino -> - aviator, onewin -> - aviator
│   └── session_file_test.go             # Update brazino tests: require data.auto_cashout & data.strategy; reject demo/locale/currency
└── integration/
    ├── onewin_helpers_test.go           # Extend shared standIn with directLaunch mode (no currency/play modal, outer wrapper div)
    ├── casino_helpers_test.go           # Include mandatory data for brazino in sessionData(); helper for directLaunch stand-in
    ├── casino_start_test.go             # Update brazino run to use directLaunch stand-in & wait for entry=ready
    ├── casino_screenshot_test.go        # Update brazino run to use directLaunch stand-in & wait for entry=ready
    ├── casino_stop_test.go              # Update brazino run to use directLaunch stand-in
    ├── casino_secrets_test.go           # Update brazino run to use directLaunch stand-in & verify secret hygiene
    ├── casinos_test.go                  # Update expected stdout: brazino\n - aviator\nonewin\n - aviator\n
    ├── session_info_test.go             # Update brazino seeded rows: game: aviator (instead of game: null)
    ├── session_info_balance_test.go     # Extend fast mock-socket tests: brazino running+ready queries balance; brazino entering/starting skips dial
    ├── session_info_help_test.go        # Verify updated session info --help wording
    ├── game_scores_help_test.go         # Verify updated game scores --help wording
    ├── game_scores_refuse_test.go       # Add fast CLI test verifying brazino running+entering refuses as aviator not ready
    └── brazino_aviator_test.go          # New //go:build slow end-to-end stand-in suite for brazino direct entry, auto-cashout, post-load scores, strategy wait-and-bet + states + drift/bet stop, live balance, blocked-iframe timeout cleanup, and concurrent onewin+brazino isolation
```

**Structure Decision**: Single Go CLI repository using the existing `internal/{casino,session,strategy,cli,worker}` and `tests/{unit,integration}` layout. No new packages, binaries, sockets, or stand-in servers are introduced; all `brazino` Aviator behavior plugs into the existing catalog-driven pipeline and the single shared loopback `standIn` helper.

## Architecture & Implementation Design

### 1. Catalog & Play URL Dispatch (`internal/casino/catalog.go`)
- Update `brazino` catalog entry to `{ID: "brazino", Page: "https://www.brazino777.mx/", Game: "aviator"}` along with explicit per-casino play URL and capability metadata:
  - `onewin`: `StartURL("onewin", locale)` → `PlayURL(locale)` (`https://1win.com/[<locale>/]casino/play/v_spribe:aviator`); `SupportsLocale: true`, `SupportsDemo: true`, `SupportsCurrencyModal: true`.
  - `brazino`: `StartURL("brazino", "")` → `https://www.brazino777.mx/game/aviator`; `SupportsLocale: false`, `SupportsDemo: false`, `SupportsCurrencyModal: false`.
- Keep exported `PlayURL(locale string) string` unchanged so existing callers/tests remain compatible.
- `List()` and `AvailableGames()` automatically yield `brazino` (`["aviator"]`) followed by `onewin` (`["aviator"]`), so `supervisor casinos` updates from the single source of truth with zero code change in `internal/cli/casinos.go`.

### 2. Strict Session Validation (`internal/session/file.go`)
- Update `preferences` to accept `found casino.Casino` plus raw presence checks (e.g., using `json.RawMessage` or helper decoding for `currency`, `demo`, `locale` so even `"demo": false`, `"demo": null`, `"locale": ""`, or `"currency": ""` on `brazino` is caught and rejected clearly):
  - When `!found.SupportsCurrencyModal` and `currency` key is present → `currency is not supported for <casino>`.
  - When `!found.SupportsDemo` and `demo` key is present → `demo is not supported for <casino>`.
  - When `!found.SupportsLocale` and `locale` key is present → `locale is not supported for <casino>`.
- Update `sessionData(found casino.Casino, raw json.RawMessage)`:
  - When `found.Game != "aviator"`: reject `data` if present (`data is not supported`).
  - When `found.Game == "aviator"` (`onewin` and `brazino`): enforce required `data.auto_cashout` (non-negative finite float) and required `data.strategy` (valid bundled strategy via `strategy.Load`), rejecting unknown keys.

### 3. Direct-Launch Entry & OOPIF Readiness (`internal/worker/aviator.go`, `internal/worker/run.go`)
- In `internal/worker/run.go`:
  - Replace the three `inst.Casino == "onewin"` checks (lines 133, 142, 200) with a catalog helper `casinoHasAviator(inst.Casino)` (`casino.Lookup(id)` with `found.Game == "aviator"`).
  - Replace `EnterAviator(taskCtx, prefs)` with `EnterAviatorForCasino(taskCtx, inst.Casino, prefs)`.
  - Only call `InstallDemoModeDismiss` when `prefs.Demo` is true (never true for `brazino`).
  - All subsequent steps—`SetAutoCashout`, `strategy.Load`, `scores.BeginSessionRecording`, `scores.Refresh` baseline seed, `Entry = "ready"`, `Strategy`, `ActivityState`, `balanceReady.Store(true)`, scores observer + pollers, and `RunStrategy`—run identically for both `onewin` and `brazino`.
- In `internal/worker/aviator.go`:
  - Add `EnterAviatorForCasino(ctx context.Context, casinoID string, prefs session.PlayPreferences) error`: dispatches to `EnterAviator(ctx, prefs)` when the casino uses a currency modal (`onewin`), and `EnterAviatorDirect(ctx)` when direct launch (`brazino`).
  - Implement `EnterAviatorDirect(ctx context.Context) error`: waits directly via `waitReadyDirect(ctx, time.Now().Add(aviatorEntryBudget))` and verifies `rejectIfGameConfigFailed(ctx)`.
  - Implement `waitReadyDirect(ctx, deadline)` using:
    1. `aviatorReadyDirectEvaluate`: identical iframe `innerReady` check as `aviatorReadyEvaluate`, **without** the outer-page `onGameSurface` `[class*="aviator"]` fallback (so an outer Brazino wrapper div cannot trigger false readiness when the Spribe iframe is missing or unauthenticated).
    2. `gameReadyInChildFrames(ctx)`.
    3. `gameReadyInFrameTree(ctx)`: `listPageFrames` → `pickPreferredGameFrame(frames, aviatorTargetURL)` → `evaluateInIsolatedWorld(frameID, aviatorFrameBodyReady, isolatedWorldEval{WorldName: "supervisorAviatorReady"})` (plus `aviatorConfigErrorScript` check) so cross-origin Spribe OOPIFs missing from `chromedp.Targets` still pass readiness.
    4. `gameReadyInAviatorTargets(ctx)` every 2s.
  - Ensure `aviatorTargetURL("https://www.brazino777.mx/game/aviator")` returns `false` (outer casino shell is never probed as the game frame).

### 4. Spanish-Locale Resilience & Live Balance (`internal/worker/scripts/`, `internal/worker/balance.go`, `internal/worker/strategy.go`, `internal/strategy/parse.go`)
- Normalize comma decimals (`2,35` → `2.35`, `1,63x` → `1.63`) in `setting-autocashout.js`, `VerifyAutoCashout`, and `strategy.ParseMultipliers` without altering `game scores` UI-faithful output.
- In `internal/worker/scripts/read-balance.js`: keep `.header .header__balance span:nth-child(1)/(2)` as the primary extraction path (unchanged for `aviaport.spribegaming.com`), and only when absent fall back to Spribe `aviator-next` header balance selectors (`app-header .balance-amount` / `.balance .amount` + `.currency`).
- In `internal/worker/balance.go`: keep `aviaport.spribegaming.com` Priority 0 and existing `balanceFrameURL` rules untouched; add a strictly lower-priority fallback probing `aviator-next` (CDP target or frame-tree isolated world `supervisorBalance`) ONLY when no `aviaport` target/frame exists in the page. Never probe `1win.*` or `brazino777.mx` top documents.

### 5. CLI Gating & Help Updates (`internal/cli/session_info.go`, `internal/cli/game_scores.go`)
- In `internal/cli/session_info.go`:
  - Update `sessionBalanceEligible(inst)` to remove `inst.Casino != "onewin"` and gate strictly on `inst.State == registry.StateRunning && inst.Entry == "ready"` plus `casino.Lookup(inst.Casino)` having `found.Game == "aviator"`.
  - Update `--help` Long description line for `balance` from *"running, Aviator-ready onewin instance"* to *"running, Aviator-ready instance"* (keeping `"casino: onewin"` in the six-line example so existing help checks remain green).
- In `internal/cli/game_scores.go`:
  - `runGameScores` already checks `found.Game == "aviator"` and `inst.Entry == "ready"`, so `brazino` works automatically!
  - Update `--help` Long description from *"(for onewin, registry entry ready, not entering)"* to *"(registry entry ready, not entering)"*.

### 6. Shared Stand-In & Verification Plan (`tests/`)
- **Fast default suite (`go test ./...`, zero browsers)**:
  - Update `tests/unit/catalog_test.go`, `tests/unit/casinos_format_test.go`, `tests/unit/session_file_test.go`, `internal/worker/aviator_target_test.go`, `internal/worker/balance_test.go`, and `internal/worker/strategy_test.go` (plus `internal/strategy` unit test for comma decimals).
  - Update `tests/integration/casinos_test.go`, `tests/integration/session_info_test.go`, `tests/integration/session_info_balance_test.go` (testing `brazino` ready → live balance socket read, `brazino` starting/entering → zero socket dial & `balance: null`), `tests/integration/game_scores_refuse_test.go` (`brazino` entering → `aviator not ready`), `tests/integration/session_info_help_test.go`, and `tests/integration/game_scores_help_test.go`.
- **Slow browser suite (`go test -tags slow -timeout 45m ./tests/integration/`)**:
  - Extend `standIn` in `tests/integration/onewin_helpers_test.go` with `directLaunch bool` (no currency modal or Play/Demo buttons, includes outer `<div class="aviator-shell">` to prove no false ready on `blockReady: true`, auto-reveals iframe unless `blockReady`).
  - Update `casino_helpers_test.go`, `casino_start_test.go`, `casino_screenshot_test.go`, `casino_stop_test.go`, and `casino_secrets_test.go` so `brazino` uses `directLaunch: true` and mandatory `data`.
  - Add `tests/integration/brazino_aviator_test.go` (`//go:build slow`) verifying: direct-launch entry + auto-cashout + `screenshot` + `stop`, blocked-iframe timeout cleanup (no false ready on outer wrapper div), post-load `game scores` + bundled wait-and-bet strategy (`waiting` → `careful` → `betting`) + live `session info` `balance` (including `0.00 MXN` and updates), pane-drift & bet-window safety stops, and concurrent `onewin` + `brazino` isolation.

## Complexity Tracking

No constitution violations — no complexity waivers required.
