# Bug Verification: TestHTMLFramesAndAssets Chrome sandbox on CI

- **Slug**: html-command-error
- **Tested**: 2026-11-30T01:39:00Z
- **Assessment**: ./assessment.md
- **Fix**: ./fix.md
- **Result**: partial

## Summary

The fixed test and all `TestHTML*` integration tests pass locally with `bin/chrome-headless-shell` present. The test no longer uses default chromedp sandbox options. The original failure environment (GitHub Actions `ubuntu-latest` AppArmor) was not re-executed in this session, so CI confirmation is still pending.

## Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | GitHub Actions job 141570816186 equivalent (ubuntu-latest sandbox) | not-run | Needs push + `default-checks` rerun |
| New / updated tests | `go test ./tests/integration/ -run TestHTMLFramesAndAssets -count=1 -timeout 120s -v` | pass | ~0.10s |
| HTML integration regression | `go test ./tests/integration/ -run 'TestHTML' -count=1 -timeout 300s -v` | pass | 6 tests, ~2.4s |
| HTML unit regression | `go test ./tests/unit/ -run 'HTML' -count=1` | pass | |
| Code contract | `grep` `html_fixture_test.go` for allocator | pass | Uses `browser.AllocatorOptions(..., true, true)` only |
| Lint / type-check | `go test -c ./tests/integration/` (compile) | pass | Implicit via `go test` |

## Output Excerpts

```text
=== RUN   TestHTMLFramesAndAssets
--- PASS: TestHTMLFramesAndAssets (0.10s)
...
PASS
ok  	github.com/cloudpayout/supervisor/tests/integration	2.357s
```

```text
ok  	github.com/cloudpayout/supervisor/tests/unit	0.049s
```

## Residual Risks

- Local WSL/dev host allows Chrome in ways that differ from `ubuntu-latest`; the pre-fix failure was **No usable sandbox** on CI, not locally.
- If `chrome-headless-shell` is missing, the test **skips** (`requireHeadlessShell`); CI provisions the shell in workflow, so this matches production CI expectations.
- Full `go test ./...` was not run in this verification pass (expensive); only html-scoped suites were exercised.

## Recommendation

Treat the fix as **ready to merge** from a code and targeted-test perspective, but mark closure **after** one green `default-checks` run on the commit containing `html_fixture_test.go` changes. If CI still fails, reopen and capture the new log in `/speckit-bug-assess`.