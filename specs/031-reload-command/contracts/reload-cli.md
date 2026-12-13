# Contract: `supervisor reload` Operator CLI

**Feature**: [spec.md](../spec.md) | **Plan**: [plan.md](../plan.md) | **Date**: 2026-12-13

## Command Signature

```text
supervisor reload <instance-id> [--force]
supervisor reload --force <instance-id>
supervisor reload --help
```

- **Positional arguments**: Exactly one required argument (`<instance-id>`). Trimmed empty/whitespace-only values or extra positional arguments are usage errors.
- **Flags**:
  - `--force` (boolean, default `false`): Bypass the activity-state safety refusal when the instance is currently in `careful` or `betting`. May appear before or after `<instance-id>`. Does **not** bypass usage checks, unknown-ID checks, or not-running checks.
  - `--help` / `-h`: Print command help and exit `0` without modifying any instance.
- **Standard input**: Never read; non-interactive.

## Success Contract

- **Exit code**: `0`
- **Standard output**: Exactly `<instance-id>\n` (the preserved instance ID).
- **Standard error**: Empty on ordinary runs (except the existing headless notice `headless ignores CHROME_PATH; using bundled chrome-headless-shell\n` when headless and `CHROME_PATH` is set, matching `supervisor start`).
- **Observable effects**:
  - Old owner process, old browser process tree, old isolated profile directory, and old capture socket are terminated/removed.
  - Any active `supervisor watch <instance-id>` session ends within 5 seconds.
  - Replacement detached worker starts under the exact same `<instance-id>` with a fresh isolated profile, preserved `CreatedAt`, new `ReloadedAt`, and all original startup options (`headless`, `lightweight`, `memory-limit`, `threshold`, and active session configuration if session-backed).
  - Instance log file (`<id>.log`) is preserved and receives a `NOTICE` entry noting reload without any cookie/secret values.
  - Command returns promptly once the replacement worker is launched and active session handoff succeeds (mirroring `supervisor start`).

## Failure Contract

On **every** non-zero exit:
- **Standard output**: **Empty** (`0` bytes).
- **Standard error**: Clear operator-readable error message (no cookie values, credentials, or secret file contents).

| Failure Condition | Exit Code | Error Message Pattern (stderr) | Existing Instance Impact |
| ----------------- | --------- | ------------------------------ | ------------------------ |
| Missing ID, blank/whitespace ID, extra positional arg, unknown flag | `2` | Usage error (`instance ID required`, `accepts 1 arg(s)`, `unknown flag`, etc.) + command usage | Unchanged |
| ID invalid path segment or absent from registry after reconciliation | `1` | `supervisor: instance not found: <id>` | Unchanged (no instance started) |
| Tracked row state is not `running` (`starting`, `stopping`, `stopped`) | `1` | `supervisor: instance not running: <id>` | Unchanged |
| Strategy activity state is `careful` or `betting` and `--force` is not set | `1` | `supervisor: cannot reload instance <id>: activity state is <state> (use --force to reload anyway)` | Unchanged (remains running) |
| Browser preflight failure (missing Chrome / headless shell) | `1` | `supervisor: <preflight error>` | Unchanged (remains running) |
| Active session configuration cannot be retrieved from running worker | `1` | `supervisor: reload failed: <id>: <reason>` | Unchanged (remains running) |
| Replacement worker spawn or session pipe handoff fails after teardown | `1` | `supervisor: reload failed: <id>: <reason>` | Old instance stopped; row & profile cleaned up (no ghost row or orphan processes) |

## Help Text Requirements (FR-016)

- **Root help (`supervisor --help`)**: Lists `reload` alongside `start`, `status`, `stop`, etc., with short description (e.g., `Completely restart a running instance to reset memory usage`).
- **Command help (`supervisor reload --help`)**: Documents:
  - Required `<instance-id>` positional argument (non-interactive).
  - Full browser and worker restart to reclaim accumulated RAM while preserving the same `<instance-id>`, startup options, and active session configuration.
  - Default refusal when activity state is `careful` or `betting`, and `--force` to override.
