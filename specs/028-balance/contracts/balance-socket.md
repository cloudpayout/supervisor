# Internal Contract: Balance on the Capture Socket (028)

Not an operator interface. Extends [003 capture-socket](../../003-screenshot-cli/contracts/capture-socket.md), [018 watch-socket](../../018-instance-watch/contracts/watch-socket.md), [022 HTML_SAVE](../../022-html-command/contracts/capture-socket.md), and [023 scores-socket](../../023-historical-scores-for-aviator/contracts/scores-socket.md). All existing socket commands (`CAPTURE`, `SCORES`, `HTML_SAVE`, `WATCH <fps>`, `WATCH_STATUS`, `WATCH_STOP`) are unchanged.

**Transport**: existing per-instance Unix domain socket `{XDG state}/supervisor/sockets/<instance-id>.sock`  
**Permissions**: directory `0700`, socket `0600`  
**Lifetime**: same as capture socket (from worker startup until worker shutdown)

## Request

One line per connection:

```text
BALANCE\n
```

## Response

### Success

```text
OK <nbytes>\n
<exactly nbytes of UTF-8 JSON>
```

JSON object:

```json
{"balance":"150.25 USD"}
```

- `balance` is a non-empty, whitespace-normalized single-line string containing the displayed amount and currency (for example `"150.25 USD"` or `"0.00 USD"`).
- Maximum payload size: `4096` bytes (`maxBalancePayload = 4 << 10`).

### Failure / Unavailable

```text
ERR <single-line reason>\n
```

Reasons include:
- `aviator not ready` — instance is not `onewin` / `aviator` or has not reached `entry=ready`
- `balance unavailable` — handler unset, `aviaport` context missing, DOM selectors empty, or read timeout/error

No body bytes follow an `ERR` line.

## Worker Rules

1. **Readiness gate**: Respond `ERR aviator not ready` immediately unless the worker has completed `onewin` Aviator entry (`balanceReady` flag set when `entry=ready` is recorded).
2. **Non-blocking concurrency**: Do **not** acquire the `CAPTURE`/`HTML_SAVE` mutex when serving `BALANCE`, so balance checks do not stall behind screenshots or HTML saves.
3. **Target & frame probe**:
   - Live `onewin`: probe `aviaport.spribegaming.com` only (`^https?://aviaport\.spribegaming\.com(?:[:/?#]|$)`).
     1. First matching CDP target (`Type` `"page"` or `"iframe"`) via ephemeral `WithTargetID` + `WithDetachOnCancel`.
     2. Preferred frame from `Page.getFrameTree` (`listPageFrames`): matched CDP target if available, else `evaluateInIsolatedWorld` with `WorldName: "supervisorBalance"` and `AwaitPromise: false`.
   - Loopback stand-in (`127.0.0.1` / `localhost`): match `frame=aviaport` (priority 1), then `frame=live` / `frame=1` (priority 2), then root loopback document as last resort.
   - Never evaluate `read-balance.js` on the live `1win.*` top document or `aviator-next.*`.
4. **DOM extraction (`internal/worker/scripts/read-balance.js`)**:
   - Query `.header`, then `.header__balance span:nth-child(1)` (amount) and `.header__balance span:nth-child(2)` (currency).
   - Collapse whitespace and trim each span; if amount is empty, return `""`.
   - Return `currency ? amount + " " + currency : amount`.
   - Strictly read-only (no clicks, input mutations, navigation, or timers).
5. **Budgets**:
   - Worker CDP budget: `8s` child context of `taskCtx` (cancelling timeout MUST NOT cancel `taskCtx` or close Chrome).
   - Socket deadline: `10s` (`BalanceSocketBudget`).
   - One request per connection, then close.
6. **Debug logging**: Optional `SUPERVISOR_BALANCE_DEBUG=1` writes diagnostic lines to instance logs (`supervisor logs <id>`); never logs cookies, session paths, or secrets.

## Client Rules (`supervisor session info`)

1. Dial socket **only** when the reconciled registry row has `state == running`, `casino == onewin`, catalog `game == aviator`, and `entry == ready`.
2. Outer CLI timeout: `12s` (`sessionBalanceBudget`, within the `15s` spec bound); transient `socketNotReady` retries capped to `1s`.
3. Send `BALANCE\n`, read response via `worker.ReadBalanceResponse` (validating `OK <nbytes>` and JSON `{"balance":"..."}`), and normalize via `worker.NormalizeBalance`.
4. On any error, `ERR`, timeout, malformed JSON, or empty balance, return `""` so `session info` prints `balance: null` and exits `0` with empty stderr.
