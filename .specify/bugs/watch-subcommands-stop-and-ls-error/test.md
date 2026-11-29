# Bug Verification: CI watch ls/stop tests race on starting instances

- **Slug**: watch-subcommands-stop-and-ls-error
- **Tested**: 2026-11-29T05:19:00-06:00
- **Assessment**: ./assessment.md
- **Fix**: ./fix.md
- **Result**: verified

## Summary

The four tests that failed in GitHub Actions run 46255206170 now pass locally with headless Chrome. They wait for registry `running` before `watch` or `watch stop all`, so the previous timeout, EOF, and `No instances are running.` failures did not reproduce. Related unit Watch tests and `go vet` also passed.

## Checks Performed

| Check | Command / Action | Result | Notes |
|-------|------------------|--------|-------|
| Reproduction (post-fix) | `go test ./tests/integration/ -count=1 -timeout 180s -v -run 'TestWatchLsTwoActive\|TestWatchStopRemote\|TestWatchStopAllTwo\|TestWatchStopAllNoWatches'` | pass | Same four tests as the CI failure; none skipped |
| New / updated tests | same command | pass | Covers the tests updated in `fix.md` |
| Regression suite | `go test ./tests/unit/ -count=1 -timeout 120s -run 'Watch'` | pass | Admin socket and fps unit tests |
| Lint / type-check | `go vet ./tests/integration/` | pass | `gofmt -l` still lists both test files for a missing final newline; CI does not run gofmt |

## Output Excerpts

```text
--- PASS: TestWatchLsTwoActive (1.98s)
--- PASS: TestWatchStopRemote (0.78s)
--- PASS: TestWatchStopAllTwo (1.23s)
--- PASS: TestWatchStopAllNoWatches (1.14s)
PASS
ok  	github.com/cloudpayout/supervisor/tests/integration	5.135s
```

```text
ok  	github.com/cloudpayout/supervisor/tests/unit	0.054s
```

## Residual Risks

- This run did not re-execute the GitHub Actions job. Confirmation there still depends on pushing the change and letting default-checks run.
- Both edited test files lack a trailing newline. That predates the `waitRunning` logic and is outside the CI `go test` gate.
- The full `go test ./...` suite was not repeated here. It is the CI job, and it includes unrelated casino tests.

## Recommendation

Close the bug locally. The assessed reproduction command passes. Push the branch and let PR #24 default-checks confirm the same four tests on GitHub Actions.
