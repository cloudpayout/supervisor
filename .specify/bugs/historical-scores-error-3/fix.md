# Bug Fix: Listen for scores bindings on the Spribe target

- **Slug**: historical-scores-error-3
- **Fixed**: 2026-11-30T05:34:00-06:00
- **Assessment**: ./assessment.md
- **Status**: applied

## Summary

`Runtime.bindingCalled` from the Aviator game iframe is now received on a long-lived CDP context for that target. The root-tab listener remains for same-origin stand-in pages, but it is no longer the only path.

## Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/worker/scores.go` | modified | `gameContext` keeps `WithTargetID` + `WithDetachOnCancel`, `Listen`, and `AddBinding` for the instance lifetime |
| `specs/023-historical-scores-for-aviator/contracts/aviator-scores-binding.md` | modified | Game-target session is required for cross-origin iframes |

## Diff Highlights (optional)

```go
ctx, cancel := chromedp.NewContext(parent, chromedp.WithTargetID(id), chromedp.WithDetachOnCancel())
chromedp.Listen(ctx, b.onBinding)
enableScoresBinding(ctx)
```

Cancelling that context detaches the debugger session and does not `CloseTarget` the game iframe. The old loop cancelled a context after every 2s probe, which both dropped the listener and could close the iframe.

## Tests Added or Updated

- Existing `TestGameScoresDelayedPayoutsBlock`, `TestGameScoresDelayedPayoutChildren`, and `TestGameScoresHeadlessSeeded` still pass.
- No new Chrome-free unit test: the failure is session routing inside chromedp, not payload parsing.

## Local Verification

- Commands run: `go test ./internal/worker/` → pass
- Commands run: `go test ./tests/integration/ -run 'TestGameScoresDelayed|TestGameScoresHeadlessSeeded'` → pass
- Manual checks: none (live 1win not run here)

## Deviations from Assessment

- Did not use `ListenBrowser`. `bindingCalled` is a target-session event; a per-target `Listen` matches chromedp’s own iframe example.
- Did not add a NOTICE log on the first event.

## Follow-ups

- `/speckit-bug-test slug=historical-scores-error-3`
- Rebuild and live-smoke: `entry ready` after `.payouts-block` appears on `aviator-next.spribegaming*.click`.
