# Internal Contract: Watch Admin on the Capture Socket (021)

Amends [018 watch-socket](../018-instance-watch/contracts/watch-socket.md). `CAPTURE` and `WATCH <fps>` are unchanged.

**Transport**: same Unix socket `{XDG state}/supervisor/sockets/<instance-id>.sock`

## New requests (short-lived client)

Each request is one line; worker responds with one line and closes the connection (unless noted).

### `WATCH_STATUS`

```text
WATCH_STATUS\n
```

| Worker state | Response |
|--------------|----------|
| Active watch | `OK http://127.0.0.1:<port>/\n` |
| Idle | `OK none\n` |
| Error | `ERR <single-line reason>\n` |

### `WATCH_STOP`

```text
WATCH_STOP\n
```

| Worker state | Response |
|--------------|----------|
| Active watch | Close holder Unix conn, tear down HTTP/screencast, then `OK stopped\n` |
| Idle | `OK none\n` |
| Error | `ERR <single-line reason>\n` |

## Dispatch order (worker)

First line on connection:

1. `CAPTURE` → existing capture path
2. `WATCH <fps>` → existing watch session (long-lived)
3. `WATCH_STATUS` → admin status
4. `WATCH_STOP` → admin stop
5. else → `ERR bad request\n` and close

`WATCH ` prefix matching must not treat `WATCH_STATUS` or `WATCH_STOP` as fps lines (check exact tokens or order admin lines before `ParseWatchFPS`).

## Session registry (worker)

While a watch is active after `OK <url>`:

- Store the URL and a handle to close the **holder** connection (the client that issued `WATCH <fps>`).
- `WATCH_STOP` from a **different** connection closes the holder; idempotent if already idle.
- Do not cancel browser context from admin paths.
- `CAPTURE` during active watch unchanged (018 mutex rules).

## Client rules (CLI)

- `watch ls`: only `WATCH_STATUS`; do not keep connection open.
- `watch stop`: only `WATCH_STOP`; do not keep connection open.
- Timeouts: same class as watch dial budget (≤ 30s connect; status may use shorter per-ID budget in implementation).

## Compatibility

Sockets on workers built before 021 lack admin handlers → `ERR bad request`. Upgrade worker by restarting instance.