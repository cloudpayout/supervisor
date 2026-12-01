# Internal Contract: Watch on the Capture Socket (018)

Not an operator interface. Extends [003 capture-socket](../../003-screenshot-cli/contracts/capture-socket.md). `CAPTURE` is unchanged.

**Transport**: existing Unix domain socket `{XDG state}/supervisor/sockets/<instance-id>.sock`

**Permissions**: parent directory `0700`, socket `0600`

## Request

One line, then the client waits:

```text
WATCH <fps>\n
```

`<fps>` is a decimal integer from 1 to 30. The CLI validates this before dialing. Any other first line that is not `CAPTURE` is an error response.

## Response

Success (connection stays open):

```text
OK http://127.0.0.1:<port>/\n
```

`<port>` is the port actually bound. The HTTP server is already accepting before this line is sent.

Failure (connection then closes):

```text
ERR <single-line reason>\n
```

Reasons include `already watching`, `bad request`, and a short capture/screencast failure string. No URL follows `ERR`.

## HTTP viewer

| Item | Rule |
|------|------|
| Bind | `127.0.0.1` only. First try port 8080, then 8081, … at most 64 tries |
| Method | `GET /` |
| Response | `200`, `Content-Type: multipart/x-mixed-replace; boundary=frame` |
| Part | `Content-Type: image/jpeg` then one JPEG, repeated |
| Rate | At most `<fps>` parts per second. Fewer parts when the page does not change is valid |
| Other paths | `404` |

## Worker rules

- Start screencast on the existing tab context. Do not navigate, resize, or close the target.
- Acknowledge each screencast frame on a goroutine that is not the CDP event callback.
- Stop screencast and close the HTTP listener when the Unix client disconnects or when the worker context is cancelled.
- Do not cancel the browser context from this path.
- `CAPTURE` during an active watch still returns one PNG under the existing mutex and 10-second child timeout.
- If the client disconnects before `OK` is written, do not leave the HTTP listener running.

## Client rules

- Dial only after the registry row is `running` and `--fps` is valid.
- Print the URL only after a full `OK` line.
- On interrupt, close the Unix connection and exit 0. Do not send a second command.
- Treat a closed connection after `OK` as exit 0 (instance ended).
- An absent socket, `ERR`, or a short read before `OK` is `watch failed` (exit 1).

## Amendment — formerly `specs/021-watch-subcommands-stop-and-ls`

- **Formerly**: `specs/021-watch-subcommands-stop-and-ls`
- **Folded**: 2026-12-01

### Internal Contract: Watch Admin on the Capture Socket (021)

Amends [018 watch-socket](./contracts/watch-socket.md). `CAPTURE` and `WATCH <fps>` are unchanged.

**Transport**: same Unix socket `{XDG state}/supervisor/sockets/<instance-id>.sock`

#### New requests (short-lived client)

Each request is one line; worker responds with one line and closes the connection (unless noted).

##### `WATCH_STATUS`

```text
WATCH_STATUS\n
```

| Worker state | Response |
|--------------|----------|
| Active watch | `OK http://127.0.0.1:<port>/\n` |
| Idle | `OK none\n` |
| Error | `ERR <single-line reason>\n` |

##### `WATCH_STOP`

```text
WATCH_STOP\n
```

| Worker state | Response |
|--------------|----------|
| Active watch | Close holder Unix conn, tear down HTTP/screencast, then `OK stopped\n` |
| Idle | `OK none\n` |
| Error | `ERR <single-line reason>\n` |

#### Dispatch order (worker)

First line on connection:

1. `CAPTURE` → existing capture path
2. `WATCH <fps>` → existing watch session (long-lived)
3. `WATCH_STATUS` → admin status
4. `WATCH_STOP` → admin stop
5. else → `ERR bad request\n` and close

`WATCH ` prefix matching must not treat `WATCH_STATUS` or `WATCH_STOP` as fps lines (check exact tokens or order admin lines before `ParseWatchFPS`).

#### Session registry (worker)

While a watch is active after `OK <url>`:

- Store the URL and a handle to close the **holder** connection (the client that issued `WATCH <fps>`).
- `WATCH_STOP` from a **different** connection closes the holder; idempotent if already idle.
- Do not cancel browser context from admin paths.
- `CAPTURE` during active watch unchanged (018 mutex rules).

#### Client rules (CLI)

- `watch ls`: only `WATCH_STATUS`; do not keep connection open.
- `watch stop`: only `WATCH_STOP`; do not keep connection open.
- Timeouts: same class as watch dial budget (≤ 30s connect; status may use shorter per-ID budget in implementation).

#### Compatibility

Sockets on workers built before 021 lack admin handlers → `ERR bad request`. Upgrade worker by restarting instance.
