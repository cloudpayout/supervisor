# Bug Fix: Match `aviator-demo.spribegaming.com` in Spribe CDP target and frame probes

- **Slug**: autocashout-form-error-is-not-working-in-demo-mode
- **Fixed**: 2026-12-12T21:52:00-06:00
- **Assessment**: ./assessment.md
- **Status**: applied

## Summary

Updated Supervisor's shared Spribe game-host matching and priority ranking so `aviator-demo.spribegaming.com` (and rotating `.spribegamingNNN.click` demo hosts) are recognized alongside `aviator-next` across CDP target selection, `Page.getFrameTree` selection, auto-cashout, scores, readiness/config checks, drift verification, and bet placement.

## Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/worker/spribe_probe.go` | modified | Updated `aviatorNextCDPTargetRE` to match `aviator-(?:next\|demo)\.spribegaming(?:\d+\.click\|\.com)(?:[:/?#]\|$)` and updated `pickPreferredGameFrame` to treat `aviator-demo` as a primary game frame that skips `aviaport.` |
| `internal/worker/aviator.go` | modified | Updated `aviatorTargetPriority` to rank `aviator-demo` at priority `0` alongside `aviator-next` |
| `internal/worker/spribe_probe_test.go` | modified | Added `aviator-demo` positive/negative cases to `TestAviatorNextCDPTargetURL`, `TestPickFirstAviatorNextCDPTarget`, `TestSortTargetsByAviatorPriority`, and added `TestPickPreferredGameFrameSkipsAviaportWhenDemoPresent` |
| `internal/worker/autocashout_test.go` | modified | Added `aviator-demo.spribegaming.com` / `.click` positive and `.com.evil` negative cases to `TestAutocashoutExecURL` |
| `internal/worker/aviator_target_test.go` | modified | Added `aviator-demo.spribegaming.com` to `TestAviatorTargetURL` and `TestAviatorTargetPriority` |
| `specs/024-cashout-for-aviator/contracts/aviator-autocashout.md` | modified | Documented `aviator-demo` alongside `aviator-next` in Execution context |
| `.agents/skills/aviator-oopif/SKILL.md` | modified | Documented `aviator-demo` alongside `aviator-next` in Document stack and Shared CDP probe order |

## Diff Highlights (optional)

```go
var aviatorNextCDPTargetRE = regexp.MustCompile(`(?i)^https?://aviator-(?:next|demo)\.spribegaming(?:\d+\.click|\.com)(?:[:/?#]|$)`)
```

```go
func aviatorTargetPriority(raw string) int {
	u := strings.ToLower(raw)
	switch {
	case strings.Contains(u, "aviator-next"), strings.Contains(u, "aviator-demo"):
		return 0
```

## Tests Added or Updated

- `internal/worker/spribe_probe_test.go::TestPickPreferredGameFrameSkipsAviaportWhenDemoPresent` — verifies `aviaport.` is skipped when `aviator-demo.spribegaming.com` is present.
- `internal/worker/spribe_probe_test.go::TestAviatorNextCDPTargetURL` — verifies `aviator-demo.spribegaming.com` and `.click` match while `.example` / `.com.evil` do not.
- `internal/worker/spribe_probe_test.go::TestPickFirstAviatorNextCDPTarget` — verifies `aviator-demo.spribegaming.com` is selected over `aviaport.`.
- `internal/worker/spribe_probe_test.go::TestSortTargetsByAviatorPriority` — verifies `aviator-demo` sorts ahead of `aviaport.`.
- `internal/worker/autocashout_test.go::TestAutocashoutExecURL` — verifies `autocashoutExecURL` accepts `aviator-demo.spribegaming.com`.
- `internal/worker/aviator_target_test.go::TestAviatorTargetURL`, `TestAviatorTargetPriority` — verifies `aviator-demo` target acceptance and priority `0` over `aviaport.`.

## Local Verification

- Commands run: `go test -v ./internal/worker/...` → PASS (all 47 tests in `internal/worker`, 0.602s)
- Commands run: `go test ./...` → PASS (`internal/browser`, `internal/cli`, `internal/strategy`, `internal/worker`, `tests/integration`, `tests/unit`)

## Deviations from Assessment

None.

## Follow-ups

- Run `/speckit-bug-test slug=autocashout-form-error-is-not-working-in-demo-mode` (and live 1win demo verification) to confirm `SetAutoCashout` and `entry=ready` succeed end-to-end on `aviator-demo.spribegaming.com`.
