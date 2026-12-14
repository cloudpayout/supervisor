# Research: Lucky Jet on Onewin

**Feature**: `032-luckyjet-in-onewin` | **Date**: 2026-12-13

This document resolves all technical design decisions for adding `luckyjet` to `onewin` with full Aviator crash-game parity, grounded in the existing codebase (`internal/casino`, `internal/session`, `internal/registry`, `internal/cli`, `internal/worker`, `tests/integration`) and the five operator-provided live Lucky Jet reference scripts.

---

## Decision 1: Multi-Game Casino Catalog Representation

- **Decision**: Extend `internal/casino/catalog.go` so each `Casino` holds a slice of structured `GameSpec` entries (`ID`, `PlayPath`, `PlayPage`) rather than a single `Game string` + `PlayPage string`. Add `IsValidGameID(id string) bool` (`^[a-z]+$`), `(Casino).SupportsGame(gameID string) bool`, `(Casino).GameSpec(gameID string) (GameSpec, bool)`, and `StartURLForGame(casinoID, gameID, locale string) (string, error)` / `PlayURLForGame(gameID, locale string) (string, error)`.
- **Rationale**:
  - `onewin` now registers two games with distinct play paths under `https://1win.com/`:
    - `aviator` → `casino/play/v_spribe:aviator` (`https://1win.com/[<locale>/]casino/play/v_spribe:aviator`)
    - `luckyjet` → `casino/play/v_1wingames:luckyjet` (`https://1win.com/[<locale>/]casino/play/v_1wingames:luckyjet`)
  - `brazino` registers one game with a fixed non-locale URL:
    - `aviator` → `https://www.brazino777.mx/game/aviator`
  - `Casino.AvailableGames()` continues to return the sorted, deduplicated game list (`["aviator", "luckyjet"]` for `onewin`, `["aviator"]` for `brazino`), so `supervisor casinos` automatically prints the exact alphabetical tree with zero duplicate catalog lists.
  - Keeping `StartURL(casinoID, locale)` as a thin wrapper (returning the casino's single game URL when unambiguous, or delegating to `StartURLForGame`) avoids unnecessary churn while all session-driven paths use `StartURLForGame(casinoID, gameID, locale)`.
- **Alternatives considered**:
  - Separate hardcoded `switch` statements in `worker/run.go` and `session/file.go` — rejected because it splits game metadata away from the single authoritative catalog (`029-list-casinos-command` FR-007).
  - Keeping `Casino.Game` as `"aviator"` and appending `"luckyjet"` to `Casino.Games` without per-game play URLs — rejected because play URL resolution needs per-game `PlayPath`/`PlayPage` cleanly attached to each registered game.

---

## Decision 2: Mandatory Top-Level `"game"` Field Across Session Files, Snapshots, and Registry

- **Decision**:
  - Add mandatory top-level `"game"` (`json.RawMessage`) to `session.Parse` (`internal/session/file.go`), validated strictly against `^[a-z]+$` (Constitution Principle V) and `found.SupportsGame(gameID)`. Store the validated identifier in `PlayPreferences.Game` (and `Snapshot.Game` + `Snapshot.Prefs.Game`).
  - Add `Game string` (`json:"game,omitempty"`) to `registry.Instance` (`internal/registry/types.go`) plus a helper `ResolvedGame() string` that returns `inst.Game` when present and falls back to the casino's single legacy game (`"aviator"`) only for legacy pre-032 registry rows that lack `game` on disk.
  - Persist `inst.Game` during `supervisor start` (`internal/cli/start.go`) and preserve it across `supervisor reload` (`internal/cli/reload.go`) via `SESSION_CONFIG` (`session.Snapshot.Game`).
- **Rationale**:
  - Operator explicitly selected mandatory `"game"` on all casino session files (`onewin` and `brazino`) with no implicit default, eliminating accidental wrong-game launches.
  - Storing `inst.Game` directly on `registry.Instance` lets `session info`, `game scores`, `reload`, and the worker know which game an instance runs without re-reading the session file (which may be deleted after `start`, per `031-reload-command`).
  - Keeping `ResolvedGame()` fallback for legacy rows with empty `Game` ensures pre-032 unit/integration tests that manually seed `registry.Instance{Casino: "brazino"}` or `Casino: "onewin"` continue working seamlessly while new runs always write `Game`.
- **Alternatives considered**:
  - Changing `session.Parse` return arity from 4 values to 5 — rejected as unnecessary churn across callers because `PlayPreferences` already carries all per-run game preferences (`Currency`, `Demo`, `Locale`, `AutoCashout`, `Strategy`, `BetAmount`); adding `Game string` to `PlayPreferences` keeps callers clean while still exposing `prefs.Game` everywhere.
  - Deriving `game` only from `SESSION_CONFIG` socket calls — rejected because `session info` must work offline on `starting`, `entering`, `stopping`, and `stopped` rows without requiring a live socket.

---

## Decision 3: Single-Context `1play.gamedev-tech.cc` OOPIF Probing (`internal/worker/luckyjet_probe.go`)

- **Decision**: Implement a dedicated Lucky Jet CDP probe (`internal/worker/luckyjet_probe.go`) that reuses the proven `spribe_probe.go` primitives (`listPageFrames`, `evaluateInIsolatedWorld`, `matchTargetForFrameURL`, `WithTargetID` + `WithDetachOnCancel`) but targets **only** the single Lucky Jet game context:
  - Live host: `https://1play.gamedev-tech.cc` (hostname exact case-insensitive match `1play.gamedev-tech.cc`, matching both `page` and `iframe` CDP target types as well as `Page.getFrameTree` child frames).
  - Stand-in host: loopback URL (`127.0.0.1`, `localhost`, `::1`) with query `frame=luckyjet` (or `frame=live` / `frame=1`), plus loopback root document fallback when running single-document stand-in tests.
  - Never probe the outer `1win.com` play shell (`v_1wingames:luckyjet`) for in-game DOM scripts.
- **Rationale**:
  - Operator confirmed Lucky Jet has **just one game context** (`1play.gamedev-tech.cc`) hosting all in-game UI: bet panel (`div[data-slot-id="0"]`), history strip (`div[data-history-strip]`), bet button (`button[data-bet-button]`), and balance (`span[data-balance]`).
  - Unlike Spribe Aviator (which separates `aviaport.spribegaming.com` for balance from `aviator-next.spribegaming*.click` for controls/scores), Lucky Jet needs only one target/frame matcher shared across readiness, auto-cashout, bet amount, drift verification, bet placement, scores, and balance.
  - Using the same 3-step probe order (`chromedp.Targets` → `Page.getFrameTree` + `evaluateInIsolatedWorld` → loopback root fallback) protects against Chrome omitting OOPIF iframes from `chromedp.Targets` (the exact failure mode documented in `.agents/skills/aviator-oopif/SKILL.md`).
- **Alternatives considered**:
  - Mixing `1play.gamedev-tech.cc` into `aviatorNextCDPTargetRE` — rejected because Aviator and Lucky Jet have completely different DOM selectors, balance frames, and error checks; keeping game-specific frame matchers cleanly parameterized prevents cross-game selector mismatches.

---

## Decision 4: Lucky Jet Entry Flow & Readiness Detection

- **Decision**:
  - Reuse `onewin`'s existing outer-page entry sequence (`playCardShowsCurrency`, `openCurrency`, `chooseCurrency`, `activatePlay`, and `InstallDemoModeDismiss` when `prefs.Demo` is true) unchanged — operator confirmed `onewin`'s outer-page currency modal, `locale` prefix, and Play/Demo toggle are identical to Aviator.
  - After `activatePlay` and a brief settle delay (750ms), poll up to `luckyJetEntryBudget` (60s) for **Lucky Jet ready** inside the `1play.gamedev-tech.cc` frame (or loopback Lucky Jet stand-in frame):
    - Ready predicate: `div[data-slot-id="0"]` is present and visible (`rect.width > 8 && rect.height > 8`), AND at least one secondary game element (`button[data-bet-button]`, `div[data-history-strip]`, or `span[data-balance]`) is present.
    - Check via: (a) direct same-origin iframe inspection on root tab (stand-in fast path), (b) `Page.getFrameTree` + `evaluateInIsolatedWorld` on the `1play.gamedev-tech.cc` / stand-in frame, and (c) `chromedp.Targets` probe for `1play.gamedev-tech.cc`.
- **Rationale**:
  - Checking `div[data-slot-id="0"]` inside the Lucky Jet game frame guarantees the outer `1win.com` page cannot falsely satisfy readiness after modal dismissal, and directly confirms the primary bet panel is mounted before post-ready configuration begins.
- **Alternatives considered**:
  - Checking only for `<canvas>` or generic `.main-loading` — rejected because Lucky Jet's verified primary control (`div[data-slot-id="0"]`) is unambiguous and specific to the mounted Lucky Jet game UI.

---

## Decision 5: Lucky Jet Auto-Cashout, Bet Amount, and Per-Round Drift Verification

- **Decision**: Create two dedicated embedded JS scripts plus per-round verification for Lucky Jet (`internal/worker/scripts/luckyjet-autocashout.js`, `internal/worker/scripts/luckyjet-bet-amount.js`, and `verifyLuckyJetBetPaneExpr` in `internal/worker/luckyjet_controls.go`) directly faithfully translating the operator's reference scripts with async `MutationObserver` DOM waits and numeric verification:
  1. **Auto-cashout** (`luckyjet-autocashout.js`):
     - Wait up to `AUTO_CASHOUT_DOM_WAIT_MS` for `const control = document.querySelector('div[data-slot-id="0"]')`.
     - Wait for `const autoCashoutCheckbox = control.querySelector('label[data-bet-toggle="autoCashOut"] input')`.
     - **Idempotent toggle**: Only click `autoCashoutCheckbox` if `!autoCashoutCheckbox.checked`, then wait/verify `autoCashoutCheckbox.checked === true` (if still false → `switch_still_off`).
     - Wait for `const autoCashoutInput = control.querySelector('div[data-bet-auto-cash-out] input')` and `!autoCashoutInput.disabled`.
     - Format target multiplier (`wantNum.toFixed(2)` when 2-decimal exact, matching `'5.00'` in the reference script, or `String(wantNum)`), focus input, set value via native `HTMLInputElement.prototype` value setter (falling back to `.value = want`), and dispatch the exact event sequence from `setting-autocashout-in-luckyjet.js`: `keydown`, `keypress`, `input` (`bubbles: true, composed: true`), `change` (`bubbles: true`), `keyup`, `blur` (`bubbles: true`).
     - Wait briefly (~150ms for UI clamping/formatting) and verify numeric equivalence (`Math.abs(gotNum - wantNum) <= 0.011`) and `autoCashoutCheckbox.checked === true`. Failure returns `value_mismatch` / `switch_still_off` (non-retryable → immediate teardown).
  2. **Bet amount** (`luckyjet-bet-amount.js`):
     - Wait up to `BET_AMOUNT_DOM_WAIT_MS` for `div[data-slot-id="0"]` → `div[data-bet-amount-controller] div[data-bet-amount] input` and `!betAmountInput.disabled`.
     - Format target stake (`wantNum.toFixed(2)` when 2-decimal exact, matching `'5.00'`, else `String(wantNum)`), set value via native setter + exact keyboard/input/change/blur event sequence from `setting-bet-amount-in-luckyjets.js`.
     - Wait briefly (~150ms) and verify numeric equivalence via locale-aware `parseNumericAmount(input.value, wantNum)` within `1e-6`. Failure returns `bet_amount_mismatch` (non-retryable → immediate teardown).
  3. **Per-round drift verification** (`VerifyLuckyJetBetPane`):
     - Evaluates synchronously inside `1play.gamedev-tech.cc`: checks `div[data-slot-id="0"]`, `label[data-bet-toggle="autoCashOut"] input` (`.checked === true`, else `switch_still_off`), `div[data-bet-auto-cash-out] input` numeric equivalence within `0.011` (else `value_mismatch`), and `div[data-bet-amount-controller] div[data-bet-amount] input` numeric equivalence within `1e-6` (else `bet_amount_mismatch`).
     - Any hard mismatch returns `strategy:pane_drift:<step>`, causing `RunStrategy` to stop the instance immediately and delete browser data.
- **Rationale**:
  - Checking `!autoCashoutCheckbox.checked` before calling `.click()` avoids toggling auto-cashout OFF if a Lucky Jet session starts with it already checked.
  - Using native value setter + the full keyboard/input/change/blur event sequence handles React/Vue/Svelte controlled inputs as well as plain HTML inputs in stand-in tests.
  - Reusing the exact numeric equivalence tolerances (`0.011` for auto-cashout, `1e-6` for bet amount) and 90-second post-ready config budget ensures identical operator semantics to Aviator (`024` + `031`).
- **Alternatives considered**:
  - Blindly calling `autoCashoutCheckbox.click()` — rejected because if the toggle is already on, clicking turns it off!

---

## Decision 6: Lucky Jet Score History Observation & `"?"` Filtering

- **Decision**: Extend `ScoresBinding` (`internal/worker/scores.go`) with game-aware configuration (`Game string` / `NewScoresBinding(game string)`):
  - For `"aviator"`, keep existing `.payouts-block` / `.payout` scripts and Spribe target/frame probing 100% unchanged.
  - For `"luckyjet"`, use Lucky Jet-specific observer and read scripts targeting `div[data-history-strip]` inside `1play.gamedev-tech.cc` (or loopback stand-in):
    - **Read script (`readLuckyJetScoresJS`)**: Finds `div[data-history-strip]`, iterates its direct element children (`[...history.children]`), trims `el.textContent`, and filters out empty strings and `"?"`. Returns JSON array of remaining score strings (or `""` if `div[data-history-strip]` is absent).
    - **Observer script (`installLuckyJetScoresObserverJS`)**: Mirrors `observing-score-history-in-luckyjet.js` — attaches a `MutationObserver` with `{ childList: true }` on `div[data-history-strip]` (with a bootstrap observer if the strip is not mounted yet); whenever a `childList` mutation adds an `ELEMENT_NODE` whose trimmed `textContent` is non-empty and `!== "?"`, publishes a full filtered snapshot `[...history.children]` via `supervisorAviatorScores` (`{v:1, kind:"snapshot", scores:[...]}`).
  - Both observer snapshots AND background `pollScores` / on-demand `Refresh` reads feed the **same** `mergeVisibleIntoSession` pipeline (baseline seed on `BeginSessionRecording` excludes pre-load history; `visibleDelta` + `subsequenceInsertAlign` handles both prepended and appended new pills chronologically oldest→newest without double-counting).
  - Update `ScoresBinding.noteTarget` to record `luckyJetCDPTargetURL` when `b.game == "luckyjet"` and `aviatorNextCDPTargetURL` when `b.game == "aviator"`.
- **Rationale**:
  - Live cross-origin OOPIFs frequently reject `Runtime.addBinding`, making `pollScores` (via `evaluateInIsolatedWorld`) essential alongside the `MutationObserver`.
  - Filtering `"?"` out of both the observer trigger and the full strip snapshot ensures in-flight rounds never leak into `lastVisible`, `session`, `game scores`, or strategy evaluation, AND ensures push + pull updates are 100% deduplicated through one merge engine.
  - Existing `strategy.ParseMultipliers` already strips trailing `x`/`X` and whitespace, handling both `"1.52x"` and `"1.52"`.
- **Alternatives considered**:
  - Pushing only single-element deltas from the `MutationObserver` separately from polling — rejected because combining push-only deltas with snapshot polling risks double-counting rounds if both fire on the same round completion.

---

## Decision 7: Lucky Jet Bet Placement & Single-Click-Per-Round Invariant

- **Decision**:
  - Create `internal/worker/scripts/luckyjet-place-bet.js` based directly on `bet-button-in-luckyjets.js`:
    - Find `const control = document.querySelector('div[data-slot-id="0"]')` (`no_pane` if absent).
    - Wait up to 800ms for `const button = control.querySelector('button[data-bet-button]')` (`no_bet_button` if absent).
    - Click `button.click()` inside `try/catch` (`click_failed` on exception) and return `{ok: true}`.
    - Do **not** reject based on disabled attributes as a betting-phase check since the operator confirmed Lucky Jet's bet button is never disabled.
  - In `internal/worker/strategy.go`:
    - Parameterize `RunStrategyForGame` (or pass game-specific `verify` and `placeBet` functions into `runStrategyWithDeps`) so `aviator` uses `VerifyBetPane` / `PlaceBet` and `luckyjet` uses `VerifyLuckyJetBetPane` / `PlaceLuckyJetBet`.
    - Add an explicit `lastBetRoundLen int` guard inside `runStrategyWithDeps`: once `placeBet` succeeds at score log length `L`, no second `placeBet` can execute until `len(msg.Scores) > L` (i.e., a subsequent new round has completed).
- **Rationale**:
  - Directly honors the operator's live observation: *"Bet button is never disabled, once clicked you have to wait until next round to click it again"*.
  - `RunStrategy` already only ticks on `len(msg.Scores) > lastLen` and fires at most one block per round transition; the explicit `lastBetRoundLen` invariant makes single-click-per-round provable and unit-testable.
- **Alternatives considered**:
  - Polling for button disabled/enabled transitions like Aviator — rejected because Lucky Jet's button never disables.

---

## Decision 8: Lucky Jet Live Balance Extraction

- **Decision**:
  - Create `internal/worker/scripts/luckyjet-read-balance.js` based directly on `balance-in-luckyjets.js`:
    ```js
    (() => {
      const el = document.querySelector('span[data-balance]');
      if (!el) return '';
      if (el.children && el.children.length >= 3) {
        const integer = (el.children[0].textContent || '').replace(/\s+/g, ' ').trim();
        const decimal = (el.children[2].textContent || '').replace(/\s+/g, ' ').trim();
        if (integer !== '' && decimal !== '') {
          const extra = [...el.children]
            .slice(3)
            .map((c) => (c.textContent || '').replace(/\s+/g, ' ').trim())
            .filter(Boolean)
            .join(' ');
          return extra ? integer + '.' + decimal + ' ' + extra : integer + '.' + decimal;
        }
      }
      return (el.textContent || '').replace(/\s+/g, ' ').trim();
    })();
    ```
  - Implement `ReadLuckyJetBalance(ctx context.Context) ([]byte, error)` probing the single `1play.gamedev-tech.cc` context (CDP target → `Page.getFrameTree` isolated world `supervisorBalance` → loopback root fallback) and reusing `NormalizeBalance` and `encodeBalancePayload`.
  - Dispatch `ReadBalanceForGame(ctx, gameID)` in `worker/run.go` (`"luckyjet"` → `ReadLuckyJetBalance`, `"aviator"` → `ReadBalance`).
- **Rationale**:
  - Faithfully extracts `integer + '.' + decimal` (e.g., `32.02` or `0.00`) from `span[data-balance]`'s child spans, preserves an optional currency child if present in `children[3+]`, falls back cleanly to normalized text if a simplified balance node has fewer than 3 children, and preserves zero balances (`0.00`) without collapsing them to `null`.
- **Alternatives considered**:
  - Using `el.textContent` directly without children indexing — rejected because the operator specifically noted `balanceText.children[0]` and `balanceText.children[2]` (e.g., when `children[1]` may hold a localized comma or styled separator).

---

## Decision 9: Shared Local Loopback Stand-In Extension & Existing Test Fixture Updates

- **Decision**:
  - Extend `standIn` in `tests/integration/onewin_helpers_test.go` with a `luckyJet bool` mode:
    - Reuses `onewin`'s outer-page currency modal and Play/Demo buttons (`[data-supervisor-currency-open]`, `[data-supervisor-currency]`, `[data-supervisor-play]`, `[data-supervisor-demo]`), and launches an iframe at `?frame=luckyjet`.
    - The `?frame=luckyjet` document renders the exact Lucky Jet DOM:
      - `div[data-slot-id="0"]` containing `label[data-bet-toggle="autoCashOut"] input[type="checkbox"]`, `div[data-bet-auto-cash-out] input`, `div[data-bet-amount-controller] div[data-bet-amount] input` (with min/max clamping and drift polling via `/supervisor-pane-state`), and `button[data-bet-button]` (never disabled, posts `/supervisor-event?kind=bet`).
      - `div[data-history-strip]` polling `/supervisor-history`, optionally including `"?"` in-flight placeholder nodes alongside multiplier pills.
      - `span[data-balance]` rendering `<span>INT</span><span>.</span><span>DEC</span>` (with dynamic updates for live balance and `0.00` zero-balance tests).
      - A second panel `div[data-slot-id="1"]` so tests can verify the second panel is never modified.
  - Update existing Aviator session JSON literals in unit and integration tests to include mandatory `"game": "aviator"` (fast unit tests + `//go:build slow` integration tests).
  - Add fast (no-browser) unit & CLI tests covering catalog listing, mandatory `"game"` parse rules across `onewin` and `brazino`, `Snapshot` validation, `FormatSessionInfo`, `game scores` eligibility/refusal, Lucky Jet probe matchers, and strategy single-bet-per-round behavior, PLUS `//go:build slow` browser integration tests covering full `onewin` `luckyjet` end-to-end flows and concurrent `onewin` `luckyjet` + `onewin` `aviator` isolation.
- **Rationale**:
  - Preserves Constitution's fast default gate (`go test ./...` launches zero browsers and hits zero live hosts) while giving complete browser integration coverage under `go test -tags slow ./tests/integration/`.
- **Alternatives considered**:
  - Building a separate HTTP stand-in server package from scratch — rejected because extending `standIn` in `tests/integration/onewin_helpers_test.go` reuses all existing currency/demo/locale/history/drift/balance test harnesses with minimal code duplication.
