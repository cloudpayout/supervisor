# Contract: `supervisor session info <instance-id>` (Amended)

**Feature**: `specs/029-states` (amends `specs/019-session-data` and `specs/027-strategies-for-aviator`)  
**Date**: 2026-12-12

## Invocation

```text
supervisor session info <instance-id>
```

- Positional arguments: exactly one non-blank `<instance-id>` (unchanged from `019`).
- Stdin: never read; never prompts.
- Side effects: reconciles registry per standard rules, otherwise strictly read-only.

## Success Output (Exit Code `0`)

Standard output MUST contain **exactly five** plain-text `label: value` lines in fixed order, ending with a single trailing newline (`\n`). Standard error MUST be empty. Output MUST NOT be JSON.

```text
casino: <casino-id | null>
game: <game-id | null>
strategy: <strategy-name | null>
date: <YYYY-MM-DD HH:MM>
state: <waiting | careful | betting | null>
```

### Field Rules

| Line | Label | Allowed Values |
| ---- | ----- | -------------- |
| 1 | `casino` | Lowercase registered casino identifier (e.g., `onewin`, `brazino`) or `null` |
| 2 | `game` | Lowercase registered game identifier (e.g., `aviator`) or `null` |
| 3 | `strategy` | Lowercase bundled strategy name (e.g., `fivelow`) or `null` |
| 4 | `date` | Registration timestamp in UTC formatted as `YYYY-MM-DD HH:MM` |
| 5 | `state` | `waiting`, `careful`, `betting`, or `null` |

### Examples

Blank start or pre-ready (`starting` / `entering`):

```text
casino: null
game: null
strategy: null
date: 2026-12-12 17:15
state: null
```

Strategy-backed `onewin` / `aviator` run observing rounds (0 qualifying rounds):

```text
casino: onewin
game: aviator
strategy: fivelow
date: 2026-12-12 17:15
state: waiting
```

Strategy-backed run with `>= 1` qualifying round achieved (e.g., 1–4 low rounds on `fivelow`):

```text
casino: onewin
game: aviator
strategy: fivelow
date: 2026-12-12 17:15
state: careful
```

Strategy-backed run after placing a bet (until next completed round is observed):

```text
casino: onewin
game: aviator
strategy: fivelow
date: 2026-12-12 17:15
state: betting
```

## Error Behavior (Non-Zero Exit)

Unchanged from `019`:
- Usage errors (missing ID, extra args, blank ID): exit code `2`, error message on stderr, **stdout empty**.
- Unknown / removed instance ID: exit code `1`, `instance not found: <id>` on stderr, **stdout empty**.
- Registry I/O error: exit code `1`, error on stderr, **stdout empty**.
- Secrets (cookies, credentials, session file paths) MUST NEVER appear on stdout or stderr.

## Help Text (`supervisor session info --help`)

MUST document:
- All five lines (`casino`, `game`, `strategy`, `date`, `state`) in the example block.
- Meaning of `state` values: `waiting`, `careful`, `betting`, and `null`.

## Unchanged Commands

- `supervisor status` (and `status --follow`) columns and formatting are **unchanged** by this feature.
