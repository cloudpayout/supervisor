# Contract: Worker `SESSION_CONFIG` Socket & `--session-stdin` Handoff

**Feature**: [spec.md](../spec.md) | **Plan**: [plan.md](../plan.md) | **Date**: 2026-12-13

## 1. Worker Unix Socket Command: `SESSION_CONFIG`

Served on the existing per-instance Unix domain socket (`$XDG_STATE_HOME/supervisor/sockets/<id>.sock`, directory mode `0700`, socket mode `0600`) in `internal/worker/capture.go`, alongside `CAPTURE`, `SCORES`, `BALANCE`, `HTML_SAVE`, `WATCH_STATUS`, `WATCH_STOP`, and `WATCH <fps>`.

### Request

Single ASCII line terminated by `\n`:

```text
SESSION_CONFIG\n
```

### Response

- **Success**:
  ```text
  OK <byte-length>\n<raw UTF-8 JSON bytes>
  ```
  - `<byte-length>` is the exact byte length of the JSON payload (`1 <= byte-length <= 4 MiB`).
  - JSON schema (`session.Snapshot`):
    ```json
    {
      "has_session": true,
      "casino": "onewin",
      "cookies": [
        {
          "Name": "...",
          "Value": "...",
          "Domain": "...",
          "Path": "...",
          "Expires": "2027-01-01T00:00:00Z",
          "Secure": true,
          "HTTPOnly": true,
          "SameSite": "Lax",
          "Partitioned": false
        }
      ],
      "prefs": {
        "Currency": "USD",
        "Demo": true,
        "Locale": "en",
        "AutoCashout": 2.0,
        "Strategy": "threelow"
      },
      "page_override": ""
    }
    ```
  - For a blank-page instance (`has_session: false`), `cookies` is omitted/empty and `casino` is empty.
- **Error**:
  ```text
  ERR <single-line reason>\n
  ```
  - Returned if the handler is not configured (`ERR session config unavailable`) or serialization fails (`ERR session config failed`), never including cookie values in `<reason>`.

### Budget & Retry

- Socket connection deadline: `5s` server-side; CLI dial retry budget: `5s` total (retrying only `ENOENT`/`ECONNREFUSED` socket-not-ready errors, matching `CAPTURE`/`BALANCE`).
- Older workers without `SESSION_CONFIG` return `ERR bad request`; CLI treats this as a pre-teardown failure (FR-013) leaving the running instance untouched.

## 2. Internal Worker `--session-stdin` Flag

Added to the hidden internal command `supervisor worker run` (`internal/cli/worker.go`):

```text
supervisor worker run --id <id> --log-path <log-path> [--headless] [--session-file <path> | --session-stdin] [--reloaded]
```

- `--session-file` and `--session-stdin` are mutually exclusive; passing both returns an error immediately.
- When `--session-stdin` is set:
  1. `supervisor reload` creates an anonymous `os.Pipe()`, passes the read end as `cmd.Stdin` to the detached worker, starts the worker, writes the JSON `session.Snapshot` bytes (up to `4 MiB`) to the write end, and closes the write end.
  2. At the very beginning of `worker.Run` (before opening the log file or launching Chrome), the worker reads all bytes from `os.Stdin` (capped at `4 MiB + 1`), closes `os.Stdin`, and decodes `session.Snapshot`.
  3. Cookie values from `Snapshot.Cookies` are immediately passed to `logfmt.Open(logPath, cookieValues)` so all subsequent worker logs redact every cookie value.
  4. `worker.Run` validates `Snapshot.Casino == inst.Casino` and resolves the target URL via `casino.StartURL(snap.Casino, snap.Prefs.Locale)` (applying `snap.PageOverride` or `SUPERVISOR_PAGE_URL` when non-empty in stand-in tests).
- When `--reloaded` is set:
  - Worker logs `NOTICE: instance reloaded` on startup (in addition to normal `worker started` notice) so `supervisor logs <id>` records reload events clearly without secrets.

## Security Invariants (FR-015)

- No cookie value or `session.Snapshot` JSON is ever written to `instances.json`, temporary files, log files, CLI stdout/stderr, process argv, or environment variables.
- Socket permissions remain `0600` in a `0700` directory; stdin pipe is an unlinked kernel pipe readable only by the spawned worker child process.
