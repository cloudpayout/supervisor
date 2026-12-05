# CLI Contract: session info (025 amendment)

**Feature**: `specs/025-strategies-for-aviator`  
**Amends**: [019 session info](../../019-session-data/contracts/cli.md)

## Delta

| Line | Before (024) | After (025) |
|------|----------------|-------------|
| `strategy` | Always `null` | Registry `strategy` for strategy-backed `onewin` runs; else `null` |

### Success example (strategy-backed)

```text
casino: onewin
game: aviator
strategy: threelow
date: 2026-12-03 11:30
```

Rules unchanged: four lines, UTC date, no JSON, stderr empty on success.

## Registry dependency

`strategy` value is set when worker records `entry=ready` after 024 configuration for instances with parsed `data.strategy`. Blank starts omit field → `null`.