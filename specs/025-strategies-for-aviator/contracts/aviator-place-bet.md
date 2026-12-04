# Contract: Aviator place-bet script

**Feature**: `specs/025-strategies-for-aviator`  
**Source (planned)**: `internal/worker/scripts/place-bet.js`  
**Amends**: [024 aviator-autocashout](../../024-cashout-for-aviator/contracts/aviator-autocashout.md) (sibling script; same frame policy)

## When it runs

1. Registry `entry=ready`, strategy runner active.
2. DSL evaluation decided `bet`.
3. Betting window observable on stand-in / live (primary bet button enabled).

Failure **stops** the instance (spec FR-012).

## Execution context

- Same game frame rules as **024** / **023**: `aviator-next` preferred over `aviaport`; `evaluateInFrame` + `EvalAwaitPromise` pattern.
- Mutex: do not run concurrently with capture socket handlers holding the worker evaluate lock (serialize with scores binding policy).

## DOM expectations (v1)

Scope: first `.controls app-bet-control` in the Spribe game frame (same as **024**).

| Step | Selector / rule |
|------|-----------------|
| Pane | `.controls app-bet-control` |
| Bet control | **`.btn.btn-success.bet`** inside that pane |
| Wait | `MutationObserver` up to **800 ms** for the bet control to appear |
| Click | `element.click()` when enabled |

| Step token | Meaning |
|------------|---------|
| `no_pane` | Missing `.controls app-bet-control` |
| `no_bet_button` | No `.btn.btn-success.bet` in the pane within wait budget |
| `bet_disabled` | Control present but `disabled`, `aria-disabled="true"`, or class `disabled` |
| `click_failed` | Click threw |

Success: stringified JSON `{"ok":true}`.

**Go wrapper** (`PlaceBet`): **8 s** outer retry loop via `evalAutoCashout` probe order; `bet_disabled` and `click_failed` are **terminal** (no silent skip to next round).

## Stand-in

- Stand-in frame HTML MUST expose the same classes: `button.btn.btn-success.bet` inside `app-bet-control`.
- `ping('bet-placed')` on click for integration tests.
- Disabled bet tests use the native `disabled` attribute only (no custom betting-phase attributes).

## Out of scope

- Stake entry
- Cancelling queued bets
- Pane 2