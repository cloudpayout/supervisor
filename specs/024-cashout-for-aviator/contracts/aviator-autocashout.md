# Contract: Aviator auto-cashout script

**Feature**: `024-cashout-for-aviator`  
**Source**: `internal/worker/scripts/setting-autocashout.js`  
**Amends**: [007 aviator entry](../../007-enter-aviator-onewin/contracts/aviator-entry.md) (post-ready phase only)

## When it runs

1. Worker completed `EnterAviator` ( **Aviator ready** ).
2. Worker completed demo-mode dismiss when `demo: true`.
3. Before registry `entry` is set to `ready`.
4. Before Aviator scores observer installation (023 ordering preserved after config).

Failure removes instance and profile (same as failed entry).

## Execution context

- **Document**: Live Spribe game on **aviator-next** (real) or **aviator-demo** (demo) hosts only, plus loopback stand-ins. **Live URL** (case-insensitive): `^https?://aviator-(?:next|demo)\.spribegaming(?:\d+\.click|\.com)(?:[:/?#]|$)` (e.g. `https://aviator-next.spribegaming.com/`, `https://aviator-next.spribegaming115.click/`, `https://aviator-demo.spribegaming.com/`). **`autocashoutGameFrameURL`** is that regex **or** stand-in query markers `frame=1` / `frame=live`. CDP helpers are `internal/worker/spribe_probe.go`, shared with `scores.Refresh`:
  1. `pickFirstAviatorNextCDPTarget` — one `type=page` target per poll when listed.
  2. Root tab `listPageFrames` + `pickPreferredGameFrame` + `evaluateInIsolatedWorld` (world `supervisorAutoCashout`, await the script Promise); optional `WithTargetID` when frame URL matches a listed target (`matchTargetForFrameURL`).
  The 1win play tab, **aviaport** loader, and other Spribe URLs outside the regex are not evaluated on the CDP target pass.
- **Delivery**: Go embeds the file, prefixes `AUTO_CASHOUT_MULTIPLIER` and `AUTO_CASHOUT_DOM_WAIT_MS`, evaluates with `chromedp.EvalAwaitPromise`. The script uses `MutationObserver` (no busy-poll) to wait through the Spribe loader until bet panes and controls exist.

## DOM expectations (live)

Script targets the **first** `app-bet-control` under `.controls`:

| Step token | Meaning |
|------------|---------|
| `no_pane` | No `.controls app-bet-control` |
| `no_auto_tab` | Automatic tab missing |
| `automatic_row_hidden` | Tab click did not show automatic row before DOM wait budget |
| `no_cashout_block` | `.cashout-block` missing |
| `no_cashout_switch` | Switch control missing |
| `switch_still_off` | Toggle still `off` after click |
| `no_spinner` | `.cashout-spinner` missing |
| `spinner_disabled` | Spinner has `disabled` class |
| `no_input` | Multiplier input missing |
| `input_disabled` | Input disabled |
| `invalid_multiplier` | Injected value not finite or `< 0` |
| `value_mismatch` | Input value differs from requested by more than `0.011` |

## Return value

Stringified JSON on success:

```json
{"ok": true, "multiplier": "2.35"}
```

On failure:

```json
{"ok": false, "step": "no_pane"}
```

Go MUST parse this string; `ok: false` MUST fail the worker entry without printing the multiplier on stderr in a way that leaks session secrets (multiplier is not secret but treat errors like other entry errors).

## Stand-in contract

Loopback game frame HTML MUST implement the same selectors so the script succeeds when `data.auto_cashout` is set. See [quickstart.md](../quickstart.md).

## Out of scope

- Second bet pane
- Placing bets or in-round cash-out
- Persisting multiplier in registry