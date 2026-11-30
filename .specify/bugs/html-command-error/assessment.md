# Bug Assessment: CI fails TestHTMLFramesAndAssets (Chrome sandbox)

- **Slug**: html-command-error
- **Created**: 2026-11-30T01:30:00Z
- **Source**: https://github.com/cloudpayout/supervisor/actions/runs/46334253278/job/141570816186 (host: `github.com`, policy: **allowlisted**, fetched via `gh`)
- **Verdict**: valid
- **Severity**: medium

## Report (verbatim or summarized)

**URL trust**

| Field | Value |
|-------|-------|
| User URL | `https://github.com/cloudpayout/supervisor/actions/runs/46334253278/job/141570816186` |
| Parsed host | `github.com` |
| Policy branch | **allowlisted** |

**Run**: [Actions run 46334253278](https://github.com/cloudpayout/supervisor/actions/runs/46334253278), job `default-checks` (job id `141570816186`), event `push`, commit `10f93e9` — `feat(cli): add html command to save page bundles (spec 022)`, **conclusion: failure**.

**Failed step**: `Run the default checks once` (`go test -json ./...`). Package `tests/integration` failed after ~176s; **only one subtest failed**: `TestHTMLFramesAndAssets` (18.64s).

**Error excerpt** (from CI log):

```text
html_fixture_test.go:43: chrome failed to start:
[FATAL:content/browser/zygote_host/zygote_host_impl_linux.cc:144] No usable sandbox! If you are running on Ubuntu 23.10+ or another Linux distro that has disabled unprivileged user namespaces with AppArmor, ...
Otherwise ... you can try using --no-sandbox.
--- FAIL: TestHTMLFramesAndAssets (18.64s)
```

Other html-related tests (`TestHTMLDefaultBundle`, `TestHTMLDisambiguatedFolder`, `TestHTMLOutputParent`, html unit tests) **passed** in the same run.

## Symptom

After merging spec 022 (`html` command), GitHub Actions **default-checks** fails because `TestHTMLFramesAndAssets` launches Chrome via `chromedp.DefaultExecAllocatorOptions` plus `Headless` only, so the browser tries to use the normal Linux sandbox. On `ubuntu-latest` (AppArmor user-namespace restrictions), Chrome aborts before navigation.

**Expected**: Integration tests that need a headless browser in CI use the same allocator flags as the product (including `no-sandbox` on headless lightweight) and the bundled `chrome-headless-shell`, so `go test ./...` passes on the push to `main`.

## Reproduction

1. Check out `main` at `10f93e9` (or any tree containing `tests/integration/html_fixture_test.go` as written).
2. Install Go, `google-chrome-stable`, and provision `bin/chrome-headless-shell` (as in `.github/workflows/default-checks.yml`).
3. Run `go test ./tests/integration/ -run TestHTMLFramesAndAssets -count=1` on Ubuntu 24.x with default AppArmor (or match CI with `ubuntu-latest`).
4. Observe failure at `chromedp.Navigate` with `No usable sandbox!` and `html_fixture_test.go:43`.

**Local note**: The same test may pass on a developer machine where unprivileged user namespaces are allowed; CI is the reported environment.

## Suspected Code Paths

- `tests/integration/html_fixture_test.go:36-43` — uses `chromedp.NewExecAllocator(..., append(chromedp.DefaultExecAllocatorOptions[:], chromedp.Headless)...)` instead of project allocator; **does not** pass `no-sandbox` or `chrome-headless-shell` exec path.
- `internal/browser/chromedp.go` — `AllocatorOptions(...)` and `headlessExperimentalLightweightOptions()` set `no-sandbox`, `no-zygote`, `single-process`, and `HeadlessShellPath()` for real instances/tests via CLI.
- `internal/worker/run.go` — worker uses `browser.AllocatorOptions` (passes on CI for other html CLI tests).
- `tests/integration/html_test.go`, `html_output_test.go` — exercise `supervisor html` through CLI + headless worker (pass on CI).
- `.github/workflows/default-checks.yml` — provisions headless shell; workflow is not the root cause for this failure.

## Root Cause Hypothesis

`TestHTMLFramesAndAssets` was added (T021, spec 022) to call `worker.CollectHTMLBundle` directly against a local `httptest` page, bypassing `supervisor start`. It is the **only** integration test that allocates chromedp with default sandbox options. CI Ubuntu blocks the sandbox, so Chrome never starts; the test fatals on navigation. Product code and other integration tests are unaffected. **Confidence: high.**

## Proposed Remediation

**Preferred**: In `tests/integration/html_fixture_test.go`, build the allocator from `browser.AllocatorOptions(t.TempDir(), true, true)` (or `true, false` if the test needs full headless argv—lightweight `true` matches default `start --headless`). Keep `requireChrome(t)` and add `requireHeadlessShell(t)` if that helper exists elsewhere in `tests/integration`, so behavior matches other headless tests. Replace the `DefaultExecAllocatorOptions` + `Headless` slice.

This reuses the same `no-sandbox` / headless-shell path as production workers and avoids duplicating flag lists in tests.

**Alternatives**:

- **Minimal flag patch**: Append only `chromedp.Flag("no-sandbox", true)` (and `chromedp.ExecPath` from `browser.HeadlessShellPath()`) to the existing options — smaller diff but drifts from `AllocatorOptions` over time.
- **Refactor test to CLI-only**: Start a headless instance navigated to the fixture via evaluate/URL injection, then run `supervisor html` — heavier and slower; duplicative with other html integration tests but removes in-test chromedp allocation entirely.
- **Skip on sandbox failure** — CI would pass but SC-007/SC-008 fixture coverage would be lost on the platform that matters; not recommended.

**Files likely to change**:

- `tests/integration/html_fixture_test.go`
- Optionally `tests/integration/harness_test.go` — small shared helper `chromedpAllocatorForTest(t)` if direct chromedp tests are expected to grow

**Tests to add or update**:

- Re-run `go test ./tests/integration/ -run TestHTMLFramesAndAssets` locally with sandbox-restricted Linux (or rely on CI).
- No new test file required if the fixture test is fixed; existing `html_test.go` coverage remains.

## Risks & Considerations

- `no-sandbox` in tests matches existing product stance for headless lightweight (spec 017 amendment); acceptable for CI/test only when scoped through `AllocatorOptions`.
- Using full `AllocatorOptions` may slightly change timing or disable-features vs bare defaults; assertions on bundle layout should remain stable.
- Do not loosen CI workflow; fix belongs in the test allocator alignment.

## Open Questions

- None blocking fix. Optional: document in spec 022 quickstart that direct chromedp integration tests must use `browser.AllocatorOptions`, not raw defaults.