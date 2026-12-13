# Reference: Aviator OOPIF / CDP (Supervisor)

## Code map

| Concern | File |
|---------|------|
| Play URL entry, shell ready | `internal/worker/aviator.go` |
| `aviatorTargetURL`, `aviatorTargetPriority` | `internal/worker/aviator.go` |
| Shared frame tree, target sort, isolated-world eval, preferred-frame pick | `internal/worker/spribe_probe.go` |
| Scores refresh, binding | `internal/worker/scores.go` |
| Auto-cashout eval (calls the probe) | `internal/worker/autocashout.go` |
| Bet pane script (Promise + observers) | `internal/worker/scripts/setting-autocashout.js` |
| Balance probe & script (`aviaport.spribegaming.com`) | `internal/worker/balance.go`, `internal/worker/scripts/read-balance.js` |
| SCORES / BALANCE socket | `internal/worker/capture.go`, `internal/worker/run.go` |
| Chrome / site isolation flags | `internal/browser/chromedp.go` |
| `game scores` / `session info` CLI | `internal/cli/game_scores.go`, `internal/cli/session_info.go` |

## Isolated world evaluate (scores + autocashout)

```go
page.CreateIsolatedWorldParams{
    FrameID:   frameID,
    WorldName: "supervisorScores", // or "supervisorAutoCashout" for 024
}
runtime.EvaluateParams{
    ContextID:     world.ExecutionContextID,
    ReturnByValue: &true,
    AwaitPromise:  &true, // required for setting-autocashout.js
}
```

## `readScoresJS`

Returns `""` when no `.payouts-block` in the evaluated document; else JSON array of `.payout` texts.

## Auto-cashout script

- Injected: `AUTO_CASHOUT_MULTIPLIER`, `AUTO_CASHOUT_DOM_WAIT_MS` (cap 55_000).
- Go: `buildAutocashoutExpr`, `autocashoutBudget` 90s, `EvalAwaitPromise`.
- Skip **aviaport** in `pickPreferredGameFrame` when **aviator-next** is present.

## Example log (success path)

```text
NOTICE autocashout: frame_tree count=4 pick=https://aviator-next.spribegaming114.click/...
NOTICE autocashout: ok url=https://aviator-next.spribegaming114.click/...
NOTICE entry ready
```

## Example log (wrong frame)

```text
NOTICE autocashout: step=no_pane url=https://aviaport.spribegaming114.click/aviator?...
```

→ switch pick order to aviator-next (already default); wait for loader via observers, not 3s busy poll.

## Socket (scores & balance)

Client sends `SCORES\n` on instance unix socket; worker `RequestSnapshot` → `Refresh` → `SnapshotJSON`. Success `OK <n>\n` + JSON; no data `ERR aviator not ready`.

Client sends `BALANCE\n` on instance unix socket (when `running`, `onewin`/`aviator`, `entry=ready`); worker `ReadBalance` probes `aviaport.spribegaming.com` (target with `WithDetachOnCancel` or isolated world `supervisorBalance`). Success `OK <n>\n{"balance":"<val>"}`; unavailable `ERR aviator not ready` or `ERR balance unavailable`.