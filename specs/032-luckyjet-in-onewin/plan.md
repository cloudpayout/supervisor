# Implementation Plan: Lucky Jet on Onewin

**Branch**: `032-luckyjet-in-onewin` | **Date**: 2026-12-13 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/032-luckyjet-in-onewin/spec.md` plus operator live-site reference scripts (`observing-score-history-in-luckyjet.js`, `setting-autocashout-in-luckyjet.js`, `setting-bet-amount-in-luckyjets.js`, `bet-button-in-luckyjets.js`, `balance-in-luckyjets.js`) targeting single game context `1play.gamedev-tech.cc`.

## Summary

Add `luckyjet` as a second registered game on casino `onewin` with **full crash-game parity** alongside `aviator` across entry, first-panel `data.auto_cashout` and `data.bet_amount` setup, cumulative post-load `game scores` (ignoring `?` placeholders), bundled wait-and-bet `data.strategy` execution with per-round drift stops and single-click-per-round bet placement, activity `state` (`waiting`, `careful`, `betting`), live `session info` `balance`, `supervisor casinos`, `screenshot`, `reload`, and `stop`.

Because `onewin` now supports multiple games, amend the casino catalog (`internal/casino`), session parser & reload snapshot (`internal/session`), and instance registry (`internal/registry`) to make top-level `"game"` mandatory on every casino session file (`onewin` and `brazino`), route play URLs per `(casino, game, locale)` (`https://1win.com/[<locale>/]casino/play/v_1wingames:luckyjet` for `onewin` `luckyjet`), reuse `onewin`'s outer-page currency modal and Play/Demo entry flow, and introduce a dedicated Lucky Jet single-context (`1play.gamedev-tech.cc`) OOPIF probe and embedded JS script suite under `internal/worker/`.

## Technical Context

**Language/Version**: Go 1.27.1 (matching `go.mod`, module `github.com/cloudpayout/supervisor`)

**Primary Dependencies**: `github.com/chromedp/chromedp` (v0.23.0), `github.com/chromedp/cdproto`, `github.com/spf13/cobra` (v1.10.2), `github.com/shirou/gopsutil/v4`

**Storage**: JSON instance registry file under XDG runtime/state dirs (`internal/registry`), per-instance ephemeral Chrome profile directories, and per-instance redacted log files. Session credentials/snapshots remain strictly in memory (Unix domain socket + stdin pipe on `reload`), never written to disk.

**Testing**: Go standard `testing` package. Default fast suite (`go test ./...`) runs offline without launching browsers. Browser integration suite (`//go:build slow`, run via `go test -tags slow -timeout 45m ./tests/integration/`) uses local loopback HTTP stand-ins and isolated `XDG_*` directories.

**Target Platform**: Linux and WSL2 (operator CLI environments)

**Project Type**: CLI (`cmd/supervisor` + `internal/*` packages)

**Performance Goals**:
- `supervisor start` remains non-blocking after registration; **Lucky Jet ready** within 60s; full configured entry (`auto_cashout` + `bet_amount`) within 120s (90s post-ready config budget).
- `supervisor game scores` and `supervisor screenshot` complete within 15s; `supervisor session info` live balance completes within 12s (8s worker probe, non-fatal `null` fallback).
- `supervisor casinos` completes offline in <1s.

**Constraints**:
- Zero new top-level CLI commands or CLI flags.
- Mandatory top-level `"game"` on all casino session files (`onewin` and `brazino`); lowercase ASCII `a-z` identifiers only.
- Single Lucky Jet game context (`1play.gamedev-tech.cc`) hosts controls, history strip, bet button, and balance; never evaluate in-game scripts on outer `1win.com`.
- Lucky Jet bet button (`button[data-bet-button]`) is never disabled; strategy runner must click at most once per newly completed round transition.
- Second bet panel (`div[data-slot-id="1"]`) must remain untouched.
- Zero live network requests in default tests; zero secret leakage in CLI output, logs, errors, registry, or filenames.

**Scale/Scope**: Multi-instance concurrent runs on one host (e.g., concurrent `onewin` `luckyjet`, `onewin` `aviator`, `brazino` `aviator`, and blank starts) with full profile/log/socket isolation.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle / Gate | Pre-Design Status | Post-Design Status | Notes |
|------------------|-------------------|--------------------|-------|
| **I. Spec Before Implementation** | PASS | PASS | `specs/032-luckyjet-in-onewin/spec.md` amended to full Aviator parity and validated (16/16 checklist checks passed, zero `[NEEDS CLARIFICATION]`) before Phase 0/1 design. |
| **II. CLI as the Operator Interface** | PASS | PASS | Uses existing `start`, `status`, `stop`, `casinos`, `session info`, `game scores`, `screenshot`, `reload`; zero new top-level commands or flags. |
| **III. Multiple Browser Instances** | PASS | PASS | Each `onewin` `luckyjet` run gets an isolated `chromedp` browser, profile dir, capture socket, and log file; concurrent `luckyjet` + `aviator` isolation verified. |
| **IV. Supervisor Owns the Run** | PASS | PASS | Worker owns entry, setup, strategy loop, drift stops, teardown, and profile cleanup. |
| **V. Named Casinos and Games Only** | PASS | PASS | Lowercase ASCII `a-z` identifiers (`onewin`, `brazino`, `aviator`, `luckyjet`); mandatory `"game"` field rejects hosts, URLs, mixed case, punctuation, and casino/game mismatches. |
| **Technical Constraints** | PASS | PASS | Go 1.27.1, `github.com/cloudpayout/supervisor`, `chromedp`, sequential spec dir `032-luckyjet-in-onewin`, runtime-only secrets. |
| **Delivery Workflow & Fast Default Tests** | PASS | PASS | `research.md`, `data-model.md`, `contracts/` justified by new game provider, registry/session schema changes, and DOM/socket contracts; `quickstart.md` documents slow/live verification beyond `go test ./...`. All browser tests gated behind `//go:build slow`. |

## Project Structure

### Documentation (this feature)

```text
specs/032-luckyjet-in-onewin/
├── spec.md                       # Feature specification (amended to full Aviator parity)
├── plan.md                       # This file (/speckit-plan output)
├── research.md                   # Phase 0 decisions & 5-script analysis
├── data-model.md                 # Multi-game catalog, session, snapshot, and registry schemas
├── quickstart.md                 # Fast, slow-browser, and manual live verification guide
├── checklists/
│   └── requirements.md           # Spec quality checklist
├── contracts/
│   ├── session-file.md           # Amended session JSON, SESSION_CONFIG snapshot, and CLI output contracts
│   └── luckyjet-surface.md       # Single-frame 1play.gamedev-tech.cc CDP/DOM contract
└── tasks.md                      # Phase 2 output (/speckit-tasks — not created by /speckit-plan)
```

### Source Code (repository root)

```text
internal/
├── casino/
│   ├── catalog.go                # Add GameSpec, multi-game onewin (aviator + luckyjet), StartURLForGame, IsValidGameID
│   └── catalog_test.go           # Unit tests for multi-game catalog, sorting, and URL resolution
├── registry/
│   ├── types.go                  # Add Instance.Game + ResolvedGame() helper
│   └── reconcile.go              # Unchanged reconciliation preserving Game field
├── session/
│   ├── file.go                   # Mandatory top-level "game" validation, PlayPreferences.Game, data enforcement for aviator + luckyjet
│   ├── snapshot.go               # Snapshot.Game field + validation (including BetAmount > 0)
│   └── *_test.go                 # Update existing fixtures with "game":"aviator" + add luckyjet & invalid-game parse tests
├── cli/
│   ├── start.go                  # Persist prefs.Game to registry.Instance.Game; update --help text
│   ├── session_info.go           # Use inst.ResolvedGame() for game line & balance eligibility; update --help text
│   ├── game_scores.go            # Allow both "aviator" and "luckyjet"; update error wording & --help text
│   ├── reload.go                 # Validate snap.Game == inst.ResolvedGame() and preserve Game across reload
│   └── casinos.go                # Automatically renders onewin -> aviator, luckyjet from catalog
└── worker/
    ├── run.go                    # Dispatch entry, config, scores, balance, and strategy by inst.ResolvedGame()
    ├── aviator.go                # Shared onewin outer-page modal helpers reused by EnterLuckyJet; Aviator entry unchanged
    ├── luckyjet.go               # EnterLuckyJet (outer modal + waitReadyLuckyJet on 1play.gamedev-tech.cc)
    ├── luckyjet_probe.go         # Single-context 1play.gamedev-tech.cc + loopback ?frame=luckyjet CDP target/frame probe
    ├── luckyjet_controls.go      # SetLuckyJetAutoCashout, SetLuckyJetBetAmount, VerifyLuckyJetBetPane, PlaceLuckyJetBet
    ├── luckyjet_probe_test.go    # Fast unit tests for 1play.gamedev-tech.cc host/frame matching & Lucky Jet helpers
    ├── scores.go                 # Game-aware ScoresBinding (Aviator .payouts-block vs Lucky Jet div[data-history-strip] minus "?")
    ├── scores_merge_test.go      # Add Lucky Jet "?" filtering and observer/poll deduplication tests
    ├── balance.go                # Add ReadLuckyJetBalance + ReadBalanceForGame dispatch
    ├── balance_test.go           # Add Lucky Jet balance normalization & target matcher unit tests
    ├── strategy.go               # Add RunStrategyForGame + single-click-per-round lastBetRoundLen guard
    ├── strategy_test.go          # Add unit test verifying single bet click per completed round
    └── scripts/
        ├── luckyjet-autocashout.js  # div[data-slot-id="0"] autoCashOut checkbox (idempotent) + multiplier input
        ├── luckyjet-bet-amount.js   # div[data-slot-id="0"] bet amount input + numeric verification
        ├── luckyjet-place-bet.js    # div[data-slot-id="0"] button[data-bet-button] click
        └── luckyjet-read-balance.js # span[data-balance] children[0] + '.' + children[2] (+ optional currency)

tests/
└── integration/
    ├── onewin_helpers_test.go       # Extend standIn with luckyJet mode (?frame=luckyjet with full Lucky Jet DOM + "?" + drift)
    ├── onewin_luckyjet_test.go      # //go:build slow end-to-end Lucky Jet entry, setup, scores, strategy, drift, balance, screenshot, reload, stop, isolation
    ├── luckyjet_parse_fast_test.go  # Fast (no-browser) CLI tests for mandatory "game", casinos tree, session info, game scores refusal
    └── *_test.go                    # Update existing Aviator session fixtures to include mandatory "game": "aviator"
```

**Structure Decision**: Retain the repository's single Go CLI architecture (`internal/casino`, `internal/registry`, `internal/session`, `internal/cli`, `internal/worker`, `tests/integration`). Keep Lucky Jet's single-context (`1play.gamedev-tech.cc`) probe, entry, controls, and embedded JS scripts cleanly separated in `internal/worker/luckyjet*.go` and `internal/worker/scripts/luckyjet-*.js` while reusing `onewin`'s outer-page modal helpers, `spribe_probe.go`'s generic CDP frame/isolated-world primitives, `ScoresBinding`'s merge engine, and `RunStrategy`'s evaluation engine.

## Design Architecture

### 1. Multi-Game Dispatch Across CLI, Session, Registry, and Worker
- **Catalog (`internal/casino/catalog.go`)**: `onewin` registers `aviator` (`casino/play/v_spribe:aviator`) and `luckyjet` (`casino/play/v_1wingames:luckyjet`); `brazino` registers `aviator` (`https://www.brazino777.mx/game/aviator`). `StartURLForGame(casinoID, gameID, locale)` resolves the exact play URL for every supported pair.
- **Session & Reload (`internal/session/file.go`, `snapshot.go`)**: `Parse` requires top-level `"game"` (`^[a-z]+$`, registered on `casino`) and enforces mandatory `data` (`auto_cashout`, `strategy`, `bet_amount`) for both `aviator` and `luckyjet`. `Snapshot` carries `Game` in-memory over `SESSION_CONFIG` / `--session-stdin` for `reload`.
- **Registry (`internal/registry/types.go`)**: `Instance.Game` is written on `start`, preserved on `reload`, and resolved via `ResolvedGame()` (with legacy fallback for pre-032 rows).
- **CLI (`start`, `session info`, `game scores`, `reload`, `casinos`)**:
  - `casinos` automatically renders `onewin` with ` - aviator` and ` - luckyjet`.
  - `session info` prints `game: luckyjet` and enables live `balance` polling for both `aviator` and `luckyjet` when `running` and `ready`.
  - `game scores` supports both `aviator` and `luckyjet` when `running` and `ready`, returning `luckyjet not ready` / `aviator not ready` while `entering`, and refusing non-crash / blank instances with empty stdout.
  - `reload` validates `snap.Game == inst.ResolvedGame()`, preserves `Game`, and enforces the `careful`/`betting` guard unless `--force` is provided.

### 2. Worker Lifecycle for `onewin` `luckyjet` (`internal/worker/run.go`)
1. `openTarget` / `openTargetFromSnapshot` resolves `StartURLForGame(inst.Casino, gameID, prefs.Locale)` (honoring `SUPERVISOR_PAGE_URL` stand-in override with `locale` path preservation).
2. `scores := NewScoresBinding(gameID)` registers the CDP binding and target watcher (`luckyJetCDPTargetURL` for `luckyjet`, `aviatorNextCDPTargetURL` for `aviator`).
3. Outer page opens with cookies; registry transitions to `StateRunning, Entry: "entering"`; capture socket starts with game-aware `Balance: ReadBalanceForGame(balCtx, gameID)` and `Scores: scores.RequestSnapshot(taskCtx)`.
4. **Entry**: `EnterLuckyJet(taskCtx, prefs)` runs `onewin`'s shared outer-page currency modal + Play/Demo flow, then waits up to 60s for `div[data-slot-id="0"]` (+ secondary game element) inside `1play.gamedev-tech.cc` (or loopback `?frame=luckyjet`). If `prefs.Demo`, installs `InstallDemoModeDismiss`.
5. **First-Panel Configuration** (within 90s post-ready `autocashoutBudget`):
   - `SetLuckyJetAutoCashout(configCtx, prefs.AutoCashout)`: idempotently enables `label[data-bet-toggle="autoCashOut"] input`, sets `div[data-bet-auto-cash-out] input` with native setter + keyboard/input/change/blur events, and verifies numeric equivalence (`<= 0.011`).
   - `SetLuckyJetBetAmount(configCtx, prefs.BetAmount)`: sets `div[data-bet-amount-controller] div[data-bet-amount] input` with native setter + keyboard/input/change/blur events, waits ~150ms, and verifies numeric equivalence (`<= 1e-6`).
   - Any failure/clamping/timeout closes capture socket, exits browser, deletes profile, and removes registry row.
6. **Ready & Active Automation**:
   - `scores.BeginSessionRecording()` + `scores.Refresh(seedCtx)` seeds initial `div[data-history-strip]` (filtering out `"?"`) as baseline only.
   - Registry transitions to `Entry: "ready", Strategy: prog.Name, ActivityState: initialState`; `balanceReady.Store(true)`.
   - Background goroutines start:
     - `InstallScoresObserverForGame(taskCtx, scores)` + `scores.pollScores(taskCtx)` + `scores.pollKnownTargets(taskCtx)`.
     - `RunStrategyForGame(taskCtx, gameID, prog, prefs.AutoCashout, prefs.BetAmount, scores, taskCancel, sink.Notice, onState)` using `VerifyLuckyJetBetPane`, `PlaceLuckyJetBet`, and `lastBetRoundLen` single-click-per-round invariant.

### 3. Verification Strategy
- **Fast suite (`go test ./...`)**: Unit tests for catalog, session parsing (all mandatory `"game"` & `data` combinations), snapshot validation, registry `ResolvedGame()`, Lucky Jet probe matchers, `"?"` score filtering & merge deduplication, balance normalization, strategy single-bet-per-round guard, and CLI fast integration tests (`casinos`, `session info`, `game scores` refusals, `reload` refusals, `start` parse refusals).
- **Slow browser suite (`go test -tags slow ./tests/integration/`)**: Extended `standIn` (`luckyJet: true`) proving full `onewin` `luckyjet` lifecycle, currency modal & fail-fast mismatch, Play/Demo & `locale`, first-panel auto-cashout & bet amount setup (plus UI clamping teardown & second-panel untouched), pre-load exclusion & `?` filtering in `game scores`, bundled `threelow`/`fivelow` strategy execution with `waiting`/`careful`/`betting` transitions & single-click-per-round bet placement, drift teardown, live `balance` (including `0.00` & `null` while entering), `screenshot`, `reload` (including deleted session file & `careful`/`betting` guard), `stop`, secret hygiene, and concurrent `onewin` `luckyjet` + `onewin` `aviator` isolation — plus full regression pass on all updated `onewin` `aviator`, `brazino` `aviator`, and blank-start tests.

## Complexity Tracking

No Constitution violations require justification. All changes stay within the existing Go packages and follow the repository's established OOPIF, registry, session, and fast/slow test patterns.
