# Quickstart: Historical Aviator Scores

Validation guide for [spec.md](./spec.md). Contracts: [cli.md](./contracts/cli.md), [scores-socket.md](./contracts/scores-socket.md), [aviator-scores-binding.md](./contracts/aviator-scores-binding.md).

## Prerequisites

- Linux or WSL2, Go 1.27.1+, Chrome/Chromium on `PATH` (or `CHROME_PATH`)
- Build: `go build -o ./supervisor ./cmd/supervisor`
- Isolated env (example):

```bash
export XDG_STATE_HOME="$(mktemp -d)"
export XDG_DATA_HOME="$(mktemp -d)"
export SUPERVISOR_PAGE_URL="http://127.0.0.1:<stand-in-port>/"
```

Use the existing onewin Aviator loopback stand-in from **007** (`tests/integration/onewin_helpers_test.go`), with **`frame=live`** extended to render `.payouts-block` and seeded `.payout` values (implementation task).

Automated: `go test ./tests/integration/ -run 'GameScores|AviatorScores' -count=1` (after tasks land).

## Scenario 1 — Non-empty history (headless)

1. Start stand-in with seeded history (e.g. `1.63x`, `1.37x`, `3.15x` in DOM order).
2. `supervisor start --headless <session-onewin-aviator.json>`
3. Wait until `supervisor status` shows `running` and `ready` entry phase.
4. `supervisor game scores <id>`

**Expect**: exit `0`; stdout one line per seeded multiplier, same text as `.payout` cells (trimmed); stderr empty; instance still `running`.

## Scenario 2 — Empty history

1. Stand-in `frame=live` with empty `.payouts-block` (no `.payout` children).
2. Reach **Aviator ready** as in Scenario 1.
3. `supervisor game scores <id>`

**Expect**: exit `0`; stdout empty; stderr empty.

## Scenario 3 — Usage and refuse paths

| Command | Expect |
|---------|--------|
| `supervisor game scores` | exit `2`, stdout empty |
| `supervisor game scores unknown-id` | exit `1`, `instance not found`, stdout empty |
| `supervisor stop <id>` then `game scores <id>` | exit `1`, `instance not running`, stdout empty |
| `game scores` while `entry` still `entering` | exit `1`, `aviator not ready`, stdout empty |
| Blank `start` (no aviator) + `game scores` | exit `1`, `not aviator` |

## Scenario 4 — Concurrency

1. Running Aviator instance with history.
2. Start `supervisor watch <id>` in background.
3. `supervisor game scores <id>`

**Expect**: scores succeed; watch continues until stopped.

## Scenario 5 — Help

```bash
supervisor help | grep -F 'game '
supervisor game --help
supervisor game scores --help
```

**Expect**: documents required ID, Aviator-only, one-shot stdout, `entry ready`, headed/headless, stand-in/live parity.

## Manual live check (optional, not CI)

1. Headed `start` with real `onewin` session (not `SUPERVISOR_PAGE_URL`).
2. Wait for `ready` in `status`.
3. `supervisor game scores <id>`

Compare stdout ordering to the visible strip in the browser (`.payouts-block` / `.payout`). Reference DOM captured 2026-11-29 from live Aviator shell.

**Expect**: same eligibility and line format as stand-in; failures follow [cli.md](./contracts/cli.md).