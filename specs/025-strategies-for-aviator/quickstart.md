# Quickstart: Aviator strategies (025)

**Feature**: `specs/025-strategies-for-aviator`  
**Prerequisites**: Headless shell per [013 quickstart](../../013-optimizing-browsers/quickstart.md); 007/024 stand-in path.

## Artifacts

- Spec: [spec.md](./spec.md)
- Session: [contracts/session-file.md](./contracts/session-file.md)
- DSL: [contracts/strategy-dsl.md](./contracts/strategy-dsl.md)

## Default automated proof

```bash
go test ./tests/unit/ -run 'SessionFile|Strategy'
go test ./tests/integration/ -run 'Strategy|Onewin' -count=1
```

**Expect**: wait-then-bet scenario on loopback only; sessions without `data.strategy` fail parse; no live `1win.com` requests.

## Manual stand-in (after implement)

1. Build `./supervisor`.
2. Session file with `data.auto_cashout` and `data.strategy: threelow` (see contract).
3. `./supervisor start --headless --session-file /path/to/session.json`
4. `./supervisor session info <id>` → `strategy: threelow`
5. Wait for stand-in rounds to satisfy `threelow`; observe bet via stand-in ping or screenshot.
6. `./supervisor stop <id>`

## Live verification (operator, not CI)

Same session shape; confirm bet discipline and hard stop on pane change manually. In `supervisor logs <id>`, look for **`strategy bet placed`** (NOTICE) after a successful click; set **`SUPERVISOR_STRATEGY_DEBUG=1`** for per-round `strategy scores=...` lines.

## Operator responsibility

Automated bet placement may violate casino terms. Operators accept responsibility (spec FR-017).