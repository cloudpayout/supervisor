# Internal Contract: Scores on the Capture Socket (023)

Not an operator interface. Extends [003 capture-socket](../../003-screenshot-cli/contracts/capture-socket.md), [018 watch-socket](../../018-instance-watch/contracts/watch-socket.md), and [022 HTML_SAVE](../../022-html-command/contracts/capture-socket.md). `CAPTURE`, `HTML_SAVE`, `WATCH <fps>`, `WATCH_STATUS`, and `WATCH_STOP` are unchanged.

**Transport**: same Unix domain socket `{XDG state}/supervisor/sockets/<instance-id>.sock`

**Permissions**: directory `0700`, socket `0600`

**When available**: Same lifetime as capture socket: from registry `running` until worker shutdown.

## Request

One line per connection:

```text
SCORES\n
```

Any other first line not handled by 003/018/021 remains `ERR bad request\n` unless already defined elsewhere.

## Response

Success:

```text
OK <nbytes>\n
<exactly nbytes of UTF-8 JSON>
```

JSON object (v1):

```json
{"scores":["1.63x","1.37x"]}
```

- `scores` is an array of strings in DOM order (oldest→newest).
- Empty history: `{"scores":[]}` with `nbytes` > 0.
- **025** amends this contract: `scores` is the session log (not the visible strip only) and there is no maximum JSON size. See [025 scores-socket](../../025-accumulated-aviator-scores/contracts/scores-socket.md).

Failure:

```text
ERR <single-line reason>\n
```

Reasons include `bad request`, `aviator not ready`, `scores unavailable`, `payload too large`, and short internal errors. No body after `ERR`.

## Worker rules

- Handle `SCORES` under the same mutex that serializes `CAPTURE` for the instance.
- Return the latest valid in-memory snapshot from the Aviator scores binding (see [aviator-scores-binding.md](./aviator-scores-binding.md)).
- If eligibility fails inside worker (e.g. entry not `ready`), respond `ERR aviator not ready` without printing stdout on the CLI path.
- Do not navigate, resize, stop screencast, or cancel the browser context from `SCORES`.
- Bound handler work so CLI 15s deadline is met (target **10s** worker budget for one `SCORES`).
- Connection: one request, then close (same pattern as `CAPTURE`).

## Client rules (`game scores` CLI)

- Dial only after registry checks pass (`running`, game `aviator`, `entry` `ready`).
- Parse `OK <n>` then read JSON; emit each `scores[i]` as one stdout line (`TrimSpace` only).
- Malformed JSON, short read, or `ERR` → exit `1`, stdout empty.
- Stop reading when the 15-second CLI deadline fires.