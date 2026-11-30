# Bug Fix: Bootstrap MutationObserver for late `.payouts-block`

- **Slug**: historical-scores-error-2
- **Fixed**: 2026-11-29T20:12:00-06:00
- **Assessment**: ./assessment.md
- **Status**: applied

## Summary

The scores installer now leaves a page-side `MutationObserver` in the game document that waits for `.payouts-block` to be inserted, then watches `.payout` children. `entry=ready` waits for the first binding snapshot for the full 60-second budget instead of failing a few seconds after a one-shot evaluate.

## Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/worker/scores.go` | modified | Bootstrap observer returns `pending`; install loop waits until snapshot or 60s |
| `specs/022-historical-scores-for-aviator/contracts/aviator-scores-binding.md` | modified | Documents bootstrap and child observation |
| `internal/worker/scores_budget_test.go` | modified | Dropped unused 15s snapshot-wait assertion |
| `tests/integration/onewin_helpers_test.go` | modified | `delayPills` mounts an empty block, then adds `.payout` nodes |
| `tests/integration/game_scores_delay_test.go` | modified | `TestGameScoresDelayedPayoutChildren` |

## Diff Highlights (optional)

```javascript
if (win.__supervisorScoresBootstrap) return "pending";
const boot = new MutationObserver(() => {
  const found = doc.querySelector(".payouts-block");
  if (!found) return;
  boot.disconnect();
  armBlock(doc, win, found);
});
boot.observe(root, {childList: true, subtree: true});
```

## Tests Added or Updated

- `tests/integration/game_scores_delay_test.go::TestGameScoresDelayedPayoutsBlock` — block appears 3s late, then `entry=ready` and scores match
- `tests/integration/game_scores_delay_test.go::TestGameScoresDelayedPayoutChildren` — empty block, then a `.payout` is added; scores catch up
- `tests/integration/game_scores_test.go::TestGameScoresHeadlessSeeded` — immediate strip still works
- `internal/worker/scores_budget_test.go::TestScoresObserverBudget` — 60s budget remains

## Local Verification

- Commands run: `go test ./internal/worker/ -run 'TestScoresObserverBudget|TestAviatorTargetURL'` → pass
- Commands run: `go test ./tests/integration/ -run 'TestGameScoresDelayed|TestGameScoresHeadlessSeeded'` → pass
- Manual checks: none

## Deviations from Assessment

- No separate unit test that evaluates the script and asserts the string `pending`. The stand-in delay tests cover the same behavior in Chrome.
- `entry=ready` still requires the first binding snapshot (including an empty `[]` once the block exists). It does not flip to ready on iframe load alone.

## Follow-ups

- `/speckit-bug-test slug=historical-scores-error-2`
- Live smoke: confirm `status` reaches `entry ready` after the history strip mounts inside the Spribe iframe.
