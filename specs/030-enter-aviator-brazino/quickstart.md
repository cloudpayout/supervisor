# Quickstart Validation: Enter and Configure Aviator on Brazino (`030-enter-aviator-brazino`)

**Contracts**: [brazino-session-file.md](./contracts/brazino-session-file.md) | [cli-surface.md](./contracts/cli-surface.md)  
**Data Model**: [data-model.md](./data-model.md)

## 1. Fast Default Verification (No Browsers, No Live Casino)

Runs unit tests and fast CLI/mock-socket integration tests (Constitution v1.4.0 default gate):

```bash
go test ./...
```

Expected outcomes:
- Catalog lists `brazino` with `Game: "aviator"` and `StartURL("brazino", "") == "https://www.brazino777.mx/game/aviator"`.
- `session.Parse` requires `data.auto_cashout` and `data.strategy` for `brazino`, and rejects `demo`, `locale`, and `currency` for `brazino` while preserving all `onewin` session rules.
- `supervisor casinos` prints `brazino\n - aviator\nonewin\n - aviator\n`.
- `supervisor session info` prints `casino: brazino`, `game: aviator`, active `strategy`, `state`, and live `balance` (via mock socket) for ready `brazino` rows, and `balance: null` / `state: null` for pre-ready or failed-read cases.
- `supervisor game scores` accepts ready `brazino` rows and refuses `entering` / not-running rows.
- Spanish comma-decimal inputs (`2,35`, `1,63x`) parse accurately without breaking dot decimals.
- All existing `onewin` and blank-start fast tests pass unchanged.

## 2. Browser Integration Verification (Local Shared Stand-In, Zero Live Casino)

Requires bundled headless shell (`./scripts/fetch-chrome-headless-shell.sh`):

```bash
go test -tags slow -timeout 45m ./tests/integration/ -run 'TestBrazino|TestCasino|TestSessionInfo|TestGameScores|TestStrategy|TestOneWin'
```

Expected outcomes:
- Shared loopback stand-in runs `brazino` in direct-launch mode (no currency modal, no Play/Demo buttons) and reaches `entry=ready` with first-pane auto-cashout set.
- `brazino` stand-in with blocked iframe (`blockReady: true`) does NOT falsely pass readiness on an outer wrapper div, times out / fails, removes the instance from `status`, and deletes its profile dir.
- `game scores` starts empty on initial pre-load history, accumulates live rounds after scroll-off, and drives bundled wait-and-bet strategies (`waiting` → `careful` → `betting`), stopping hard on pane drift or bet-window failure.
- `session info` reports live `balance` (including updates and `0.00 MXN`) and `state` on `brazino` without interrupting strategies.
- `screenshot` captures the active Aviator page within 15 seconds while leaving the instance running.
- Zero live requests to `www.brazino777.mx` or `1win.com`, zero cookie secrets in logs/registry/filenames, and complete profile removal after `stop` or failure.

## 3. Manual Live Brazino Verification (Operator Machine Only, Outside CI)

> Never commit live session files or live screenshots to the repository.

1. Prepare a private runtime session file (e.g. `/tmp/brazino-session.json`) matching [brazino-session-file.md](./contracts/brazino-session-file.md) with valid `www.brazino777.mx` cookies, `data.auto_cashout`, and `data.strategy` (no `demo`, `locale`, or `currency` keys).
2. Build and start a headed (or `--headless`) run:
   ```bash
   go build -o /tmp/supervisor ./cmd/supervisor
   /tmp/supervisor casinos
   ID=$(/tmp/supervisor start /tmp/brazino-session.json)
   ```
3. Verify lifecycle and live inspection:
   ```bash
   /tmp/supervisor status
   /tmp/supervisor session info "$ID"
   /tmp/supervisor game scores "$ID"
   /tmp/supervisor screenshot "$ID"
   /tmp/supervisor logs "$ID"
   ```
4. End the run and verify cleanup:
   ```bash
   /tmp/supervisor stop "$ID"
   /tmp/supervisor status
   ```
   Optional debug diagnostics (in `supervisor logs "$ID"`): `SUPERVISOR_AUTOCASHOUT_DEBUG=1`, `SUPERVISOR_SCORES_DEBUG=1`, `SUPERVISOR_BALANCE_DEBUG=1`, `SUPERVISOR_STRATEGY_DEBUG=1`.
