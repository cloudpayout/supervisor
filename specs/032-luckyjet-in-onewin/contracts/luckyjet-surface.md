# Contract: Lucky Jet Single-Frame Game Surface (`1play.gamedev-tech.cc`)

**Feature**: `032-luckyjet-in-onewin` | **Date**: 2026-12-13

This contract defines how the Supervisor worker locates and interacts with the Lucky Jet game document on `onewin` (and on the local loopback stand-in).

---

## 1. Document Stack & CDP Probe Order

```text
1win play tab (CDP target, type=page)     https://1win.com/[<locale>/]casino/play/v_1wingames:luckyjet
  └── outer page controls                 onewin currency modal + Play / Demo buttons (shared with Aviator)
  └── iframe 1play.gamedev-tech.cc        SINGLE game context: bet panel, history strip, bet button, balance
```

### Target / Frame Matching Rules (`internal/worker/luckyjet_probe.go`)
- **Live target/frame**: HTTP(S) URL whose hostname equals `1play.gamedev-tech.cc` (case-insensitive).
- **Stand-in target/frame**: Loopback HTTP(S) URL (`127.0.0.1`, `localhost`, `::1`) with query `frame=luckyjet` (or `frame=live` / `frame=1`).
- **Outer shell exclusion**: The `1win.com/.../v_1wingames:luckyjet` outer tab is NEVER matched as the in-game DOM document.

### Shared Probe Order (All In-Game Operations)
1. **CDP Target**: First `page` or `iframe` target in `chromedp.Targets` matching `luckyJetCDPTargetURL`, evaluated via a fresh `WithTargetID` + `WithDetachOnCancel` context.
2. **Frame Tree**: `Page.getFrameTree` on the worker root tab → first frame matching `luckyJetGameFrameURL` → try `matchTargetForFrameURL` target context first, then `evaluateInIsolatedWorld` (named worlds: `supervisorLuckyJetReady`, `supervisorAutoCashout`, `supervisorBetAmount`, `supervisorScores`, `supervisorBalance`).
3. **Loopback Root Fallback**: Only when the root tab URL is loopback (`isLoopbackURL`).

---

## 2. Entry & Readiness Contract

1. **Outer-Page Modal**: Identical to `onewin` Aviator (`playCardShowsCurrency`, `openCurrency`, `chooseCurrency`, `activatePlay`, and `InstallDemoModeDismiss` when `demo: true`). Missing requested `currency` fails fast with `currency`.
2. **Lucky Jet Ready Check** (60-second budget):
   - Evaluated inside the `1play.gamedev-tech.cc` frame (or stand-in `?frame=luckyjet` frame).
   - Ready iff `div[data-slot-id="0"]` is visible (`width > 8 && height > 8`) AND at least one of `button[data-bet-button]`, `div[data-history-strip]`, or `span[data-balance]` exists.

---

## 3. Primary Bet Panel Controls (`div[data-slot-id="0"]`)

Second panel (`div[data-slot-id="1"]` or any other slot) MUST NEVER be modified.

### Auto-Cashout (`internal/worker/scripts/luckyjet-autocashout.js`)
- Panel: `div[data-slot-id="0"]`
- Toggle checkbox: `label[data-bet-toggle="autoCashOut"] input`
  - If `!checkbox.checked`, invoke `checkbox.click()` and wait until `checkbox.checked === true`. Never click if already checked.
- Multiplier input: `div[data-bet-auto-cash-out] input`
  - Focus, set value (native `HTMLInputElement.prototype` value setter + fallback) to formatted multiplier (`toFixed(2)` when 2-decimal exact), dispatch `keydown`, `keypress`, `input` (`bubbles: true, composed: true`), `change` (`bubbles: true`), `keyup`, `blur` (`bubbles: true`).
  - Wait briefly (~150ms) and verify `checkbox.checked === true` and `Math.abs(parsedValue - wantNum) <= 0.011`.
  - Return JSON `{"ok":true,"multiplier":"..."}` or `{"ok":false,"step":"..."}`.

### Bet Amount (`internal/worker/scripts/luckyjet-bet-amount.js`)
- Panel: `div[data-slot-id="0"]`
- Stake input: `div[data-bet-amount-controller] div[data-bet-amount] input`
  - Focus, set value (native setter + fallback) to formatted amount (`toFixed(2)` when 2-decimal exact, else `String(wantNum)`), dispatch `keydown`, `keypress`, `input`, `change`, `keyup`, `blur`.
  - Wait ~150ms for UI clamping/formatting and verify locale-aware `parseNumericAmount(input.value, wantNum)` within `1e-6`.
  - Return JSON `{"ok":true,"bet_amount":"..."}` or `{"ok":false,"step":"bet_amount_mismatch"}`.

### Per-Round Verification (`VerifyLuckyJetBetPane`)
Runs before strategy evaluation on every newly completed round:
- `div[data-slot-id="0"]` present (retryable `no_pane` if temporarily absent)
- `label[data-bet-toggle="autoCashOut"] input` `.checked === true` (else hard drift `switch_still_off`)
- `div[data-bet-auto-cash-out] input` numeric match within `0.011` (else hard drift `value_mismatch`)
- `div[data-bet-amount-controller] div[data-bet-amount] input` numeric match within `1e-6` (else hard drift `bet_amount_mismatch`)
- Hard drift stops the instance immediately and removes browser data.

### Bet Placement (`internal/worker/scripts/luckyjet-place-bet.js`)
- Panel: `div[data-slot-id="0"]`
- Button: `button[data-bet-button]`
- Wait up to 800ms for `button[data-bet-button]` (`no_bet_button` if missing), invoke `button.click()` inside `try/catch` (`click_failed` on error), return `{"ok":true}`.
- **Never-disabled semantics**: Because Lucky Jet's bet button is never disabled after a click, `RunStrategy` enforces `lastBetRoundLen` so `PlaceLuckyJetBet` executes **at most once per newly completed round** (`len(scores) > lastBetRoundLen`) and waits for the next newly completed round before any subsequent strategy block can fire.

---

## 4. Score History (`div[data-history-strip]`)

- **Container**: `div[data-history-strip]`
- **Pill extraction**: Direct element children (`[...history.children]`) whose `(el.textContent || "").trim()` is non-empty and `!== "?"`.
- **Push observer**: `MutationObserver` observing `history` with `{ childList: true }` (plus bootstrap observer if `div[data-history-strip]` is not yet mounted). When `mutation.addedNodes` includes any `Node.ELEMENT_NODE` with trimmed text `!== ""` and `!== "?"`, emits a full filtered snapshot `{v:1, kind:"snapshot", scores:[...]}` to the CDP binding.
- **Pull refresh**: `readLuckyJetScoresJS` returns the exact same filtered JSON array for initial baseline seeding (`BeginSessionRecording` + `Refresh`), background polling (`pollScores`), and on-demand `SCORES` socket requests.
- **Deduplication & ordering**: All push and pull snapshots pass through `ScoresBinding.mergeVisibleIntoSession`, excluding initial pre-load pills, ignoring `"?"`, and appending live rounds chronologically oldest-to-newest regardless of whether the strip prepends or appends new pills.

---

## 5. Live Account Balance (`span[data-balance]`)

- **Element**: `span[data-balance]` inside `1play.gamedev-tech.cc`
- **Extraction (`internal/worker/scripts/luckyjet-read-balance.js`)**:
  - When `el.children.length >= 3`: `integer = el.children[0].textContent.trim()`, `decimal = el.children[2].textContent.trim()` → `integer + "." + decimal` (appending any non-empty trailing currency text from `el.children[3+]` if present).
  - Fallback when `el.children.length < 3`: normalized `el.textContent`.
- **Normalization**: `NormalizeBalance` collapses whitespace to a single line, preserves zero balances (`0.00`), and treats empty or literal `"null"` as unavailable (causing `session info` to print `balance: null` with exit `0`).
