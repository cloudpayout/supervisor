# Validation Quickstart: Aviator Bet Amount (`data.bet_amount`)

**Feature**: `031-bet-amount-for-aviator` | **Spec**: [spec.md](./spec.md) | **Contracts**: [aviator-session-file.md](./contracts/aviator-session-file.md), [bet-amount-script.md](./contracts/bet-amount-script.md)

## 1. Default Fast Verification Suite (Zero Browsers — Constitution Gate)

Run the fast suite after every change:

```bash
go test ./...
```

Verifies:
- `internal/session` unit tests (`tests/unit/session_file_test.go`): valid integer/decimal `data.bet_amount` on `onewin` and `brazino`; parse refusal on omitted `bet_amount`, `null`, `0`, negative, non-numeric, and extra `data` keys; zero secret leakage.
- `internal/worker` unit tests (`internal/worker/betamount_test.go`, `internal/worker/strategy_test.go`): retryable vs terminal `bet_amount` steps, locale-aware numeric parsing & `1e-6` tolerance, expression builder, and `RunStrategy` immediate stop when `verify` reports `strategy:pane_drift:bet_amount_mismatch`.
- Fast CLI integration tests (`tests/integration/`): `supervisor start` refuses missing/zero/negative/string `data.bet_amount` without creating a registry row or printing cookie secrets.

## 2. Browser Integration Suite (Local Loopback Stand-In Only)

Ensure bundled headless shell is present (`./scripts/fetch-chrome-headless-shell.sh`), then run:

```bash
go test -tags slow -timeout 45m ./tests/integration/ -run 'TestOnewinAviatorBetAmount|TestBrazinoAviatorBetAmount|TestBrazinoParity|TestBrazinoFailures|TestStrategyStops'
```

And full slow suite before merge:

```bash
go test -tags slow -timeout 45m ./tests/integration/
```

Verifies against the loopback stand-in (zero live casino traffic):
- Custom `data.bet_amount` (integer, decimal, and Spanish comma-formatted UI echo) is applied to `.spinner.big .input input` on the first bet pane for both `onewin` (headed/headless, real/demo) and `brazino`.
- Out-of-range stakes clamped by the stand-in (`minBet` / `maxBet`) or UI-rejected stakes fail configuration before `entry=ready`, terminate Chrome, remove the instance from `status`, and delete the profile directory.
- Post-ready bet amount drift (`breakBetAmount`) on a running strategy-backed instance stops the instance on the next completed round without placing further bets and deletes the profile directory.
- Zero regressions across existing `onewin`, `brazino`, and blank-start tests.

## 3. Manual Operator Live Check (External — Never in CI)

> Keep runtime session files outside the repository. Do not commit session files, cookies, or live screenshots.

1. Prepare a runtime session JSON per [aviator-session-file.md](./contracts/aviator-session-file.md) with `"bet_amount"` set to an allowed stake different from the game's default (e.g. `5` or `10.5`).
2. Start an instance (optional `SUPERVISOR_BETAMOUNT_DEBUG=1` to inspect step logs):
   ```bash
   SUPERVISOR_BETAMOUNT_DEBUG=1 supervisor start /path/to/session.json
   ```
3. Confirm `supervisor status` lists the instance as `running` and `supervisor screenshot <id>` shows automatic mode on, auto-cashout enabled at `data.auto_cashout`, and the first pane's bet amount set to `data.bet_amount` within 2 minutes of registration.
4. Optional drift check (headed): manually change the first pane's bet amount in the browser and wait for the next round to complete; confirm Supervisor stops the instance and cleans up its profile directory.
5. Clean up with `supervisor stop <id>` if still running.
