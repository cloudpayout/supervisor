# Quickstart Validation Guide: Lucky Jet on Onewin

**Feature**: `032-luckyjet-in-onewin` | **Date**: 2026-12-13

See [contracts/session-file.md](contracts/session-file.md), [contracts/luckyjet-surface.md](contracts/luckyjet-surface.md), and [data-model.md](data-model.md) for full field schemas, DOM selectors, and state transitions.

---

## 1. Fast Offline Verification (Default Gate — No Browsers, No Live Network)

Run the repository's default fast test suite:

```bash
go test ./...
```

**Expected outcomes**:
- `internal/casino`: `onewin` lists `aviator` and `luckyjet` sorted alphabetically; `brazino` lists `aviator` only; `StartURLForGame("onewin", "luckyjet", "")` returns `https://1win.com/casino/play/v_1wingames:luckyjet` and with `"es-MX"` returns `https://1win.com/es-MX/casino/play/v_1wingames:luckyjet`.
- `internal/session`: Mandatory top-level `"game"` enforced on all `onewin` and `brazino` session files; invalid spellings (`LuckyJet`, `lucky-jet`), missing `"game"`, `brazino` + `luckyjet`, and missing/invalid `data` (`auto_cashout`, `bet_amount`, `strategy`) fail parse; `Snapshot` encodes/decodes/validates `"game"`.
- `internal/worker`: `luckyJetCDPTargetURL` / `luckyJetGameFrameURL` match `1play.gamedev-tech.cc` and loopback `?frame=luckyjet` (never outer `1win.com`); `ScoresBinding` ignores `?` placeholders and preserves chronological post-load order; `RunStrategy` enforces single-click-per-round `lastBetRoundLen` guard.
- `internal/cli` & fast `tests/integration`: `supervisor casinos` prints `brazino` (` - aviator`) and `onewin` (` - aviator`, ` - luckyjet`); `session info`, `game scores` refusals, and `reload` preserve `game: luckyjet`.
- Zero browsers launched; zero live casino requests.

---

## 2. Browser Stand-In Integration Verification (`//go:build slow`)

Prerequisites: Chrome and bundled `bin/chrome-headless-shell` (`./scripts/fetch-chrome-headless-shell.sh`).

Run the Lucky Jet stand-in integration tests (plus Aviator regression tests):

```bash
go test -tags slow -v -timeout 15m ./tests/integration/ -run 'TestOnewinLuckyJet|TestCasinos|TestSessionInfo|TestGameScores|TestBrazino|TestReload'
```

Or run the full slow integration suite before merge:

```bash
go test -tags slow -timeout 45m ./tests/integration/
```

**Expected outcomes**:
- `onewin` `luckyjet` stand-in completes currency modal, Play/Demo, `locale`, **Lucky Jet ready**, first-panel auto-cashout (`data.auto_cashout`), and bet amount (`data.bet_amount`) setup while leaving `div[data-slot-id="1"]` untouched.
- `game scores` starts empty (ignoring pre-load history and `?` placeholders) and accumulates live rounds chronologically.
- Bundled wait-and-bet strategy transitions `waiting` → `careful` → `betting`, clicks `button[data-bet-button]` once per triggered round, and stops immediately on auto-cashout or bet-amount drift.
- `session info` prints `casino: onewin`, `game: luckyjet`, active `strategy`, UTC `date`, live `state`, and live `balance` (including `0.00` zero balance and `null` while entering).
- `screenshot` captures the page within 15 seconds; `reload` preserves `game: luckyjet` under the same instance ID even after the original session file is deleted and enforces the `careful`/`betting` guard unless `--force` is passed.
- Missing currency, entry timeout, and UI-clamped bet amount/auto-cashout tear down the instance and remove its profile directory.
- Concurrent `onewin` `luckyjet` and `onewin` `aviator` runs remain strictly isolated with zero secret leakage.

---

## 3. Manual Live Onewin Lucky Jet Verification (Operator Machine Only — Never Commit Secrets)

1. Verify catalog listing:
   ```bash
   supervisor casinos
   ```
   Confirm `onewin` shows ` - aviator` and ` - luckyjet`.

2. Prepare a private runtime session JSON file outside the repository (for example `/tmp/onewin-luckyjet.json`) with `"casino": "onewin"`, `"game": "luckyjet"`, valid `1win.com` cookies, `"demo": true` (recommended for initial verification), and `"data": {"auto_cashout": 2.0, "strategy": "threelow", "bet_amount": 5}`.

3. Start an instance (headed or `--headless`) and observe lifecycle:
   ```bash
   ID=$(supervisor start /tmp/onewin-luckyjet.json)
   supervisor status
   supervisor session info "$ID"
   supervisor game scores "$ID"
   supervisor screenshot "$ID"
   supervisor logs "$ID"
   supervisor reload "$ID"
   supervisor stop "$ID"
   ```

4. Optional live debugging env vars (diagnostics go to `supervisor logs "$ID"`, never containing cookies):
   - `SUPERVISOR_AUTOCASHOUT_DEBUG=1`
   - `SUPERVISOR_BETAMOUNT_DEBUG=1`
   - `SUPERVISOR_BALANCE_DEBUG=1`
   - `SUPERVISOR_STRATEGY_DEBUG=1`
