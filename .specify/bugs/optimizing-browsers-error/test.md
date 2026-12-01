# Bug Verification: CI default-checks fail on headless integration tests

- **Slug**: optimizing-browsers-error
- **Tested**: 2026-11-25T00:16:00Z
- **Assessment**: ./assessment.md
- **Fix**: ./fix.md
- **Result**: partial

## Summary

With `bin/chrome-headless-shell` present, the full local suite including `tests/integration` passes; the preflight `chrome-headless-shell missing` failures from run 45506868219 do not reproduce. The workflow step in `.github/workflows/default-checks.yml` is present locally but was not executed on a fresh GitHub Actions runner in this validation.

## Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | `go test ./tests/integration/ -count=1 -run 'TestStartStatusStop\|TestStartRegistersAndReachesRunning\|TestStartRecordsHeadless\|TestStartHeadlessFailsWithoutBundledShell'` with existing `bin/chrome-headless-shell` | pass | Subset mirrors former CI failures; no missing-shell preflight errors |
| Full integration (post-fix) | `go test ./... -count=1 -timeout 10m` | pass | `tests/integration` ~148s; all packages ok |
| New / updated tests | N/A (workflow-only fix per fix.md) | skipped | — |
| Regression suite | `go test ./... -count=1 -timeout 10m` | pass | Same run as full integration |
| Lint / type-check | `go test ./internal/browser/ -run Headless` | pass | Headless allocator unit tests |
| CI workflow step | GitHub Actions `default-checks` on PR #16 after push | not-run | Requires push + network fetch on `ubuntu-latest` |

## Output Excerpts

```text
$ test -x bin/chrome-headless-shell && echo SHELL_OK
SHELL_OK

$ go test ./tests/integration/ -count=1 -timeout 5m -run 'TestStartStatusStop|...'
ok  	github.com/cloudpayout/supervisor/tests/integration	5.704s

$ go test ./... -count=1 -timeout 10m  (tail)
ok  	github.com/cloudpayout/supervisor/tests/integration	148.315s
```

Workflow fix (verified in tree, not executed on Actions):

```yaml
      - name: Provision chrome-headless-shell
        run: |
          sudo apt-get install -y unzip curl
          ...
          ./scripts/fetch-chrome-headless-shell.sh
          test -x bin/chrome-headless-shell
```

## Residual Risks

- Next `default-checks` run on GitHub has not been observed green in this session.
- CfT CDN fetch could flake CI despite local success with a pre-provisioned shell.
- Unrelated allocator failures (`single-process`, `no-sandbox`) remain possible if they appear only on CI runners.

## Recommendation

Treat the missing-shell root cause as fixed for local parity: provision the shell, then run `go test ./...`. Push the workflow change (if not already on the remote branch) and confirm run **default-checks** on `017-optimizing-browsers-4` / PR #16 is green; upgrade to **verified** once Actions passes. If CI still fails after the fetch step, rerun `/speckit-bug-assess` with the new log.

## Loop 1 — 2026-11-25T00:16:00Z

- **Trigger**: new report
- **Formerly**: `optimizing-browsers-error-2`

### Bug Verification: default-checks fails internal/browser on headless CI runner

#### Summary

The assessment reproduction (`DISPLAY` and `WAYLAND_DISPLAY` unset on Linux) no longer fails: headed argv probes pass under parallel load and the full `go test ./...` suite passes locally. The fix is not yet on the remote branch, so GitHub **default-checks** has not been re-run with this change.

#### Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | `env -u DISPLAY -u WAYLAND_DISPLAY go test ./internal/browser/ -count=1` | pass | Matches assessment steps 1–3 |
| Former CI failures | Same env; `-run` subset (`TestAllocatorOptionsHeadlessWindowSize`, `TestLightweightAllocatorTiers`, …) | pass | No `allocator did not build command` |
| Parallel stress | `env -u DISPLAY -u WAYLAND_DISPLAY go test ./internal/browser/ -parallel=16 -count=1` | pass | All package tests green |
| Regression suite | `go test ./... -count=1 -timeout 10m` | pass | `internal/browser` ~0.05s; integration ~149s |
| New / updated tests | N/A (helper change only per fix.md) | skipped | — |
| Lint / type-check | Covered by `go test` compile | pass | — |
| GitHub default-checks | Run after push on PR #16 | not-run | Fix uncommitted locally as of verification |

#### Output Excerpts

```text
$ env -u DISPLAY -u WAYLAND_DISPLAY go test ./internal/browser/ -count=1 -parallel=16
--- PASS: TestAllocatorOptionsHeadlessWindowSize (0.01s)
--- PASS: TestLightweightAllocatorTiers (0.03s)
--- PASS: TestHeadlessPhase3AllocatorFlags (0.03s)
PASS
ok  	github.com/cloudpayout/supervisor/internal/browser	0.042s

$ go test ./... -count=1 -timeout 10m  (tail)
ok  	github.com/cloudpayout/supervisor/internal/browser	0.051s
ok  	github.com/cloudpayout/supervisor/tests/integration	148.990s
```

#### Residual Risks

- `chromedp_test.go` change is local only; last Actions failure remains [run 45513391668](https://github.com/cloudpayout/supervisor/actions/runs/45513391668).
- Mutex + process-wide `DISPLAY` is safe for current callers but serializes argv probes (acceptable for unit runtime).

#### Recommendation

Commit and push the `internal/browser/chromedp_test.go` fix (and optional `.specify/bugs/optimizing-browsers-error/` docs), then confirm **default-checks** green on PR #16. After a green run, treat the bug as closed end-to-end. If CI still fails, rerun `/speckit-bug-assess` with the new log.

