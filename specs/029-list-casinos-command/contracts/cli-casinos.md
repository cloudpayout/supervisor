# CLI Contract: `supervisor casinos`

**Feature**: [spec.md](../spec.md) (`029-list-casinos-command`)  
**Scope**: New top-level operator CLI command `supervisor casinos`.

## Invocation

```text
supervisor casinos
```

- **Positional arguments**: None (`0` accepted). Any positional argument is a usage error.
- **Flags**: Only standard Cobra help (`--help`, `-h`). Any unknown flag or shorthand is a usage error.

## Output (Standard Output)

### Non-empty catalog (normal case)

Plain-text tree with Unix newlines (`\n`), no ANSI escape codes, no header row, and no interactive prompts:

- Casinos sorted in ascending alphabetical order by lowercase ASCII identifier (`a-z`).
- Each casino printed on its own unindented line: `<casino>\n`.
- Each available game for that casino printed on an indented line immediately beneath its casino: ` - <game>\n`, sorted in ascending alphabetical order by lowercase ASCII identifier (`a-z`).
- Casinos with zero available games print only `<casino>\n` with no child lines beneath them.

For the currently supported catalog (`brazino` with no games, `onewin` with `aviator`), exact standard output is:

```text
brazino
onewin
 - aviator
```

For a hypothetical casino with multiple available games (`aviator`, `crash`, `spaceman`), exact rendering for that entry is:

```text
example
 - aviator
 - crash
 - spaceman
```

### Empty catalog (defensive fallback)

If zero casinos are registered in the catalog:

```text
No casinos are supported.
```

## Streams and Exit Codes

| Condition | Exit Code | Standard Output | Standard Error |
|---|---|---|---|
| Success (catalog listed, including empty catalog) | `0` | Plain-text tree (or empty-catalog message) | Empty (0 bytes) |
| Help (`supervisor casinos --help` / `supervisor help casinos`) | `0` | Help text | Empty (0 bytes) |
| Usage error (extra positional argument or unknown flag) | `2` | Empty (0 bytes) | Error message and usage text |

## Help Text Requirements (`FR-010`)

- Root help (`supervisor`, `supervisor help`, `supervisor --help`) MUST list `casinos` with a concise summary (e.g., `List supported casinos and available games`).
- `supervisor casinos --help` MUST document:
  - Purpose: lists all supported casinos and their available games.
  - Output format: plain-text tree with each casino identifier on its own line and each available game indented beneath it as ` - <game>`, sorted alphabetically, with no child lines when a casino has no available games yet.
  - Arguments: accepts no positional arguments.
  - Side effects: offline and read-only.

## Side-Effect and Environment Guarantees (`FR-007`, `FR-008`)

- Reads from the single authoritative catalog in `internal/casino` used by `start` and `session info`.
- Performs zero filesystem reads/writes to `XDG_STATE_HOME` / `XDG_DATA_HOME` or `instances.json`.
- Launches zero browser processes and does not require Chrome or `bin/chrome-headless-shell`.
- Performs zero network requests.
- Does not affect any running supervised instance.
