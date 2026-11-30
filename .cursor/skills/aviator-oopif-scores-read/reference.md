# Reference: OOPIF scores read (Supervisor / chromedp)

## `readScoresJS` behavior

Returns `""` when no `.payouts-block` in the evaluated document; otherwise JSON string of trimmed `.payout` texts. Same-tab iframe loop only helps when `contentDocument` is accessible.

## Socket and CLI (023)

- Client: `SCORES\n` on per-instance capture unix socket; 15s budget (`internal/cli/game_scores.go`).
- Worker: `ScoresSocketBudget` 15s; handler calls `RequestSnapshot` → `Refresh` → `SnapshotJSON`.
- Success: `OK <n>\n` + `{"scores":["1.50x",…]}`.
- No snapshot: `ERR aviator not ready` (not opaque hang).

## Deadlock (reason 1, for contrast)

`SnapshotJSON` previously logged while holding `mu` and re-entered the same mutex → SCORES never replied → CLI `read unix … i/o timeout`. Fix: copy fields under lock, unlock, then continue.

## `CreateIsolatedWorld` params (worker)

```go
page.CreateIsolatedWorldParams{
    FrameID:   frameID,  // cdp.FrameID from getFrameTree
    WorldName: "supervisorScores",
}
```

Then `runtime.EvaluateParams` with `ContextID: world.ExecutionContextID`, `ReturnByValue: true`, expression = `readScoresJS`.

**Limitation:** Isolated world runs in the **target that owns the frame tree** (root tab). For some OOPIFs the child document may still not expose game DOM to that world; then **`WithTargetID` on the OOPIF’s own target** (once listed) is the reliable path.

## Example debug tail (failure mode 3)

```text
NOTICE scores refresh begin target_count=2
NOTICE scores refresh merged target_count=2
NOTICE target url=https://1win.com/es-MX/casino/play/v_spribe:aviator type=page aviator_match=false
NOTICE target url=https://1win.com/sw.W88ycTO7.js type=service_worker aviator_match=false
NOTICE scores frame url=https://aviaport.spribegaming114.click/aviator.html aviator_match=true
NOTICE scores frame url=https://aviator-next.spribegaming114.click/... aviator_match=true
NOTICE scores frame evaluate id=<frameId> raw=["2.50x","4.00x"]
NOTICE scores refresh hit source=frame count=2
```

(success path after frame-tree implementation)

## Code map

| Concern | File |
|---------|------|
| Refresh, frame tree, RequestSnapshot | `internal/worker/scores.go` |
| URL filter / entry readiness | `internal/worker/aviator.go` |
| SCORES socket | `internal/worker/capture.go`, `internal/worker/run.go` |
| Chrome flags | `internal/browser/chromedp.go` |
| CLI | `internal/cli/game_scores.go` |