# Internal Contract: Capture Socket — HTML_SAVE (022)

**Amends**: [003 capture-socket.md](../../003-screenshot-cli/contracts/capture-socket.md) (CAPTURE, [023 SCORES](../../023-historical-scores-for-aviator/contracts/scores-socket.md), WATCH, admin lines unchanged)

Not an operator interface. Peers: `html` CLI and the instance worker.

**Transport / path / permissions / lifetime**: Same as 003.

## New request

The client writes one line:

```text
HTML_SAVE\n
```

Handled like other one-shot lines in `serveSocketConn`. Unknown lines remain `ERR bad request\n`.

## Success response

```text
OK <nbytes>\n
<exactly nbytes of tar archive>
```

- `<nbytes>` is a decimal integer, maximum **67108864** (64 MiB).
- Tar must include at minimum:
  - `index.html`
  - `manifest.json` (JSON object with string field `page_url`)
  - directories `frames/` and `assets/` (may be empty)
- Optional members: `frames/NNN.html`, `assets/<name>`

Tar format: POSIX ustar as produced by Go `archive/tar`. No compression.

## Failure response

```text
ERR <single-line reason>\n
```

Examples: `ERR bundle too large`, `ERR document unreadable`, `ERR timeout`. No payload after `ERR`.

## Worker rules (HTML_SAVE)

- Run on the worker's existing tab `taskCtx` via a **12 s** child context. Do not cancel `taskCtx`.
- Hold the same mutex used for `CAPTURE` while collecting and encoding the tar.
- Do not navigate, click, resize, stop, or open extra tabs.
- Skip cross-origin frames and failed asset fetches without failing the whole save when `index.html` can be written (spec FR-005a).
- Do not send a tar if `index.html` cannot be produced.

## Client rules (html command)

- Dial only after registry row is `running` and parent directory checks pass (where possible before dial).
- Enforce the command **15 s** deadline on dial, header read, and tar read.
- Unpack only after the full `<nbytes>` payload is read.
- Publish with temp directory under parent + atomic rename; never replace an existing host directory (022 FR-008, FR-011).
- Short read, oversize payload, invalid tar, or `ERR` → `html failed` exit **1**.

## Interaction with other verbs

| Verb | Interaction |
|------|-------------|
| `CAPTURE` | Serialized on mutex; either may wait |
| `WATCH` / `WATCH_STOP` / `WATCH_STATUS` | Admin/watch paths unchanged; html does not hold watch connection |