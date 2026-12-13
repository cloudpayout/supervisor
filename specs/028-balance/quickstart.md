# Quickstart Validation: Session Info Account Balance (028-balance)

**Spec**: [spec.md](./spec.md)  
**Contracts**: [cli.md](./contracts/cli.md), [balance-socket.md](./contracts/balance-socket.md)

## 1. Default Fast Verification (No Browser)

Runs unit tests (`NormalizeBalance`, `aviaport` URL/frame matching, `FormatSessionInfo`, `BALANCE` socket framing) and fast integration tests (real `supervisor` CLI binary against seeded registry rows + mock capture socket):

```bash
go test ./...
```

Expected:
- All tests pass with zero Chrome/headless-shell launches and zero live casino requests.
- `TestSessionInfoBalanceFast` proves live balance (`150.25 USD`), updated balance on consecutive calls, zero balance (`0.00 USD`), fallback to `balance: null` on socket errors/timeouts, and skipped socket dials for blank/`brazino`/`entering`/`stopped` rows.

## 2. Browser Stand-In Integration Verification (`-tags slow`)

Requires `bin/chrome-headless-shell` (`./scripts/fetch-chrome-headless-shell.sh`) and Chrome/Chromium available locally:

```bash
go test -tags slow -v -run 'TestSessionInfo' ./tests/integration/
```

Expected:
- Running `onewin` Aviator stand-in with nested `aviaport` balance header returns `balance: <amount> <currency>` on line 5.
- Updating stand-in balance via `/supervisor-balance-set` causes the next `supervisor session info <id>` call to print the updated balance without restarting the instance.
- Zero balance (`0.00 USD`) prints `balance: 0.00 USD`, not `balance: null`.
- Blank start and `brazino` print `balance: null` with exit `0` and empty stderr.

## 3. Manual Live Verification (External — Not Part of `go test`)

Against a live `onewin` Aviator session (with operator-supplied runtime session file; never commit session files):

```bash
# Start instance (optionally with SUPERVISOR_BALANCE_DEBUG=1 to inspect aviaport probe logs)
SUPERVISOR_BALANCE_DEBUG=1 supervisor start --headless --session /path/to/onewin-session.json

# Wait until status shows running and entry ready
supervisor status

# Query session info (expect 5 lines, with live balance + currency from aviaport.spribegaming.com)
supervisor session info <instance-id>

# After a bet/round completes, re-run and verify balance updates while instance stays running
supervisor session info <instance-id>

# Stop instance
supervisor stop <instance-id>
```
