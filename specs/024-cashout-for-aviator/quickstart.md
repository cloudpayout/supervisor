# Quickstart: Aviator Auto Cashout (024)

**Feature**: `specs/024-cashout-for-aviator`

## Prerequisites

- Linux or WSL2, Go 1.27.1+, Chrome headless shell as in [013](../../013-optimizing-browsers/quickstart.md)
- Built `./supervisor`
- Session contract: [contracts/session-file.md](./contracts/session-file.md)
- Script contract: [contracts/aviator-autocashout.md](./contracts/aviator-autocashout.md)

## Default CI validation

```bash
go test -timeout 45m ./...
```

The integration package needs more than Go’s default **10m** per-package timeout.

After implementation, this includes:

1. Loopback Aviator stand-in with bet-pane DOM for `setting-autocashout.js`
2. `start` with `onewin` session including mandatory `data.auto_cashout`
3. `status` shows `ready` only after auto-cashout succeeds
4. Negative parse cases (missing `data`, negative multiplier, extra `data` keys)
5. No live `1win.com` requests

## Stand-in session example

```json
{
  "casino": "onewin",
  "data": { "auto_cashout": 1.21 },
  "cookies": [{ "name": "session-id", "value": "<generated>", "domain": "127.0.0.1", "path": "/" }]
}
```

Use integration helper `casinoSessionFile*` updated to always include `data` for `onewin`.

## Manual live check (operator, not CI)

1. Session file with real cookies and `data.auto_cashout` (e.g. `2.35`).
2. Do **not** set `SUPERVISOR_PAGE_URL`.
3. `start /path/to/session.json` (headed if verifying UI).
4. Poll `status` until `ready` or instance disappears.
5. `screenshot <id>` — first pane should show auto mode and auto cashout at requested multiplier.
6. `stop <id>`.

## Negative cases (stand-in / parse)

| Case | Session | Expected |
|------|---------|----------|
| Missing `data` | `onewin` without `data` | `start` parse/usage error, no instance |
| Missing `auto_cashout` | `"data": {}` | Parse error |
| Negative | `"auto_cashout": -1` | Parse error |
| Extra key | `"data": { "auto_cashout": 2, "pane": 1 }` | Parse error |
| UI reject | Stand-in disables input | Instance removed; no `ready` |

## Related

- [spec.md](./spec.md)
- [plan.md](./plan.md)
- [data-model.md](./data-model.md)
- [research.md](./research.md)