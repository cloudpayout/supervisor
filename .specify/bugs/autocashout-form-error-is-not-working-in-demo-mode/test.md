# Bug Verification: Match `aviator-demo.spribegaming.com` in Spribe CDP target and frame probes

- **Slug**: autocashout-form-error-is-not-working-in-demo-mode
- **Tested**: 2026-12-12T21:54:00-06:00
- **Assessment**: ./assessment.md
- **Fix**: ./fix.md
- **Result**: partial

## Summary

All unit tests (including the new `aviator-demo.spribegaming.com` host-matching, frame-selection, and priority tests), the full fast Go test suite, and `go vet ./...` pass with zero regressions. The result is marked `partial` because live reproduction against 1win in demo mode (`aviator-demo.spribegaming.com`) requires network access and a live casino session, which cannot be executed from this sandboxed test run.

## Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | Live `onewin` demo session with `SUPERVISOR_AUTOCASHOUT_DEBUG=1` | skipped | Requires live 1win session and network access |
| New / updated tests | `go test -v ./internal/worker/...` | pass | 47/47 tests passed (`0.602s`) |
| Regression suite | `go test ./...` | pass | All fast packages passed |
| Lint / type-check | `go vet ./...` | pass | Exit code 0, no warnings |

## Output Excerpts

```text
ok  	github.com/cloudpayout/supervisor/internal/browser	0.060s
ok  	github.com/cloudpayout/supervisor/internal/cli	0.013s
ok  	github.com/cloudpayout/supervisor/internal/strategy	0.004s
ok  	github.com/cloudpayout/supervisor/internal/worker	0.896s
ok  	github.com/cloudpayout/supervisor/tests/integration	3.493s
ok  	github.com/cloudpayout/supervisor/tests/unit	0.599s
```

## Residual Risks

- Live 1win demo mode has not yet been re-run post-fix to confirm `SetAutoCashout` and `entry=ready` complete end-to-end on `aviator-demo.spribegaming.com`.

## Recommendation

Hold — unit tests and `go vet` pass; run a live `onewin` demo session with `SUPERVISOR_AUTOCASHOUT_DEBUG=1` to confirm `aviator-demo.spribegaming.com` reaches `entry=ready`, then re-run `/speckit-bug-test slug=autocashout-form-error-is-not-working-in-demo-mode` (or `/speckit-bug-fix slug=autocashout-form-error-is-not-working-in-demo-mode` if any new error appears).
