# Bug Fix: TestHTMLFramesAndAssets uses product headless allocator

- **Slug**: html-command-error
- **Fixed**: 2026-11-30T01:37:00Z
- **Assessment**: ./assessment.md
- **Status**: applied

## Summary

`TestHTMLFramesAndAssets` now launches Chrome through `browser.AllocatorOptions` (headless, lightweight) and requires the bundled `chrome-headless-shell`, matching `supervisor start --headless`. That path includes `no-sandbox`, which CI Ubuntu needs when unprivileged user namespaces are blocked.

## Changes

| File | Change | Notes |
|------|--------|-------|
| `tests/integration/html_fixture_test.go` | modified | Replaced `chromedp.DefaultExecAllocatorOptions` + `Headless` with `browser.AllocatorOptions(t.TempDir(), true, true)`; call `requireHeadlessShell(t)` |

## Diff Highlights (optional)

```go
requireChrome(t)
requireHeadlessShell(t)
// ...
allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), browser.AllocatorOptions(t.TempDir(), true, true)...)
```

## Tests Added or Updated

- `tests/integration/html_fixture_test.go::TestHTMLFramesAndAssets` — same assertions (frames, assets, index); allocator now matches production headless lightweight flags so the test can start Chrome on `ubuntu-latest`.

## Local Verification

- Commands run: `go test ./tests/integration/ -run TestHTMLFramesAndAssets -count=1 -timeout 120s -v` → `PASS` (`TestHTMLFramesAndAssets` 0.11s).
- This host did not reproduce the CI sandbox abort; the change follows the assessment’s preferred allocator alignment. CI remains the environment that failed on default chromedp sandbox options.

## Deviations from Assessment

None. Optional shared helper in `harness_test.go` was not added; only one direct chromedp test exists.

## Follow-ups

- Push and confirm GitHub Actions `default-checks` on the next commit.
- Optional: note in spec 022 quickstart that direct chromedp tests must use `browser.AllocatorOptions`.
