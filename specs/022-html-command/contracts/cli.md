# CLI Contract: supervisor html (022)

**Version**: v22 (022-html-command) — adds a command; does not change [002](../../002-status-stop-cli/contracts/cli.md) `start`, `status`, or `stop`, or [003](../../003-screenshot-cli/contracts/cli.md) `screenshot`

**Binary**: `supervisor`

**Module**: `github.com/cloudpayout/supervisor`

**Internal peer**: [capture-socket.md](./capture-socket.md) (`HTML_SAVE`)

## Delta summary

| Command | Before | v22 |
|---------|--------|-----|
| `html` | Absent | **New**. Required `<instance-id>`. Optional `--output` / `-o` parent directory |
| `screenshot`, `watch`, `start`, `status`, `stop` | Prior specs | Unchanged |

## `supervisor html`

| Property | Value |
|----------|-------|
| Args | Exactly one: `<instance-id>` |
| Flags | `--output` / `-o` parent directory (optional). Relative or absolute |
| Interaction | None. Standard input is ignored |
| Success stdout | One line: path to the **bundle directory** (not `index.html`) |
| Success exit | `0` |
| Default parent | Current working directory when `--output` is omitted |
| Bundle layout | `<parent>/<host-dir>/index.html`, `frames/`, `assets/`, `manifest.json` |
| Host directory name | Lowercase host from page URL; port encoded when non-default; unsafe chars sanitized; fallback `document`. Collision: `-YYYYMMDD-HHMMSS` suffix, then numeric suffix if needed |
| Default stdout | Relative or absolute path to created bundle directory (normalized per OS) |
| `--output` stdout | Path to bundle directory under the given parent |
| Missing / extra args | Usage error; exit `2`; no bundle |
| Blank ID | Usage error `instance ID required`; exit `2` |
| Blank `--output` | Usage error; exit `2` |
| Unknown ID | stderr `instance not found: <id>`; exit `1` |
| State other than `running` | stderr `instance not running: <id>`; exit `1` |
| Save or unpack failure | stderr `html failed: <id>: <reason>`; exit `1`; no final host directory; existing directories unchanged |
| Parent missing, not a directory, or not writable | `html failed` before or after dial; exit `1` |
| Host directory already exists | New disambiguated directory; exit `0`; prior directory untouched |
| Registry read | `View` only |
| Side effect on instance | None beyond reading document/resources (FR-007) |
| Asset failures | Omitted silently; exit `0` if bundle complete (FR-005a) |
| Deadline | Exit success or failure within 15 seconds on a typical page |

**Invocation**:

```text
supervisor html <instance-id>
supervisor html <instance-id> --output ./captures
supervisor html <instance-id> -o /tmp/bundles
```

**Help** (`html --help`) must describe: required ID, `-o` / `--output` as parent directory, default parent, host-based folder naming, bundle layout, disambiguated folders, best-effort assets, and that cross-origin frames/assets may be omitted.

## Exit codes (v22 delta)

| Code | Meaning |
|------|---------|
| 0 | Bundle directory created. Stdout is its path |
| 1 | Not found, not running, worker error, parent path error, unpack/rename failure, timeout |
| 2 | Usage: arity, blank ID, blank `--output`, unknown flag |

## Environment / platform

Same as 001 (`XDG_STATE_HOME`, etc.). Linux and WSL2 only (spec).

## Compatibility

- `screenshot` and `watch` on the same instance serialize through the shared capture socket; see [capture-socket.md](./capture-socket.md).
- Workers built before v22 return `ERR bad request` for `HTML_SAVE` while row is `running`; operators restart instances after upgrade.