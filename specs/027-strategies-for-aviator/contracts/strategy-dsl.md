# Contract: Bundled strategy DSL (v1)

**Feature**: `specs/027-strategies-for-aviator`  
**Location**: `strategies/<name>.strategy` (repository root)

## Lexical

- Lines trimmed; empty lines ignored; `#` starts end-of-line comment.
- Names: `[a-z]+` only.
- Numbers: decimal (`2`, `2.00`, `10.5`); must be finite and `> 0` for comparisons.

## Grammar (v1)

A file is a **sequence of blocks**. Each block is the lines after the previous `bet` or `skip` (or from file start) up to and including the next `bet` or `skip`. Evaluation runs on each **new completed round** (scores history length increases).

**History order**: Rules use multipliers in **oldest→newest** order from the **025** accumulated session score log (`ScoresBinding.SnapshotJSON`, which retains all session rounds even after older pills leave `.payouts-block`).

| Statement | Syntax | Semantics |
|-----------|--------|-----------|
| Wait | `wait rounds <n>` | Within the **current block**, do not evaluate `when`/`bet`/`skip` until `<n>` additional completed rounds observed since the block became active. `1 <= n <= 100`. |
| Condition (all) | `when last <k> below <x>` | After normalization, the trailing `<k>` multipliers exist and each is **strictly** `< x`. `1 <= k <= 20`. |
| | `when last <k> above <x>` | Trailing `<k>` multipliers exist and each is **strictly** `> x`. `1 <= k <= 20`. |
| | `when last <k> atleast <x>` | Trailing `<k>` multipliers exist and each is `>= x`. `1 <= k <= 20`. |
| | `when last <k> atmost <x>` | Trailing `<k>` multipliers exist and each is `<= x`. `1 <= k <= 20`. |
| Condition (newest) | `when newest below <x>` | Newest (last) multiplier `< x` |
| | `when newest above <x>` | Newest `> x` |
| | `when newest atleast <x>` | Newest `>= x` |
| | `when newest atmost <x>` | Newest `<= x` |
| | `when newest equals <x>` | abs(newest - x) <= 0.011 (same tolerance spirit as 024 multiplier) |
| Action | `bet` | If the block’s wait is satisfied and every `when` in the block is true, attempt **one** bet on the first pane, then advance to the **next** block (round counter resets). Multiple `bet` lines per file are allowed (sequential blocks). |
| | `skip` | If the block’s wait is satisfied and every `when` in the block is true, advance to the **next** block (round counter resets) **without** placing a bet. |
| Repeat | `loop` | Optional trailing directive after the final `bet` or `skip`. When present, firing the final block wraps back to the first block (`Block = 0`, `Rounds = 0`) instead of ending the program. No statements may follow `loop`. |

All `when` lines within a block are **AND**ed. An empty `when` list with only `wait` + `bet` fires after the wait when at least one round exists.

**Default example file `strategies/threelow.strategy`:**

```text
# Wait until three consecutive lows, then bet once.
when last 3 below 2.00
bet
```

**Wait + condition example:**

```text
wait rounds 2
when newest below 1.50
bet
```

## Validation errors

| Error | When |
|-------|------|
| unknown statement | token not in grammar |
| limit exceeded | `n` or `k` over cap |
| missing bet | file has no `bet` line |
| multiple bet | more than one `bet` line allowed in v1 but each fires only when its preceding block matches |

## Forbidden in v1

- Variables, user functions
- Stake or cashout changes
- Second pane references