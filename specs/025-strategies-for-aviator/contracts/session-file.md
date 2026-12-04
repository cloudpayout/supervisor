# Contract: Session file (025 amendment)

**Feature**: `specs/025-strategies-for-aviator`  
**Amends**: [024 session file](../../024-cashout-for-aviator/contracts/session-file.md)

Applies when `casino` is `onewin`.

```json
{
  "casino": "onewin",
  "demo": true,
  "data": {
    "auto_cashout": 2.35,
    "strategy": "threelow"
  },
  "cookies": [
    {
      "name": "session-id",
      "value": "secret",
      "domain": "1win.com",
      "path": "/"
    }
  ]
}
```

| Field | Rule |
|-------|------|
| `data` | **Required** for `onewin` |
| `data.auto_cashout` | **Required**. Unchanged from 024 |
| `data.strategy` | **Required**. Lowercase letters `a-z` only; must resolve to `strategies/<name>.strategy` |
| Other keys under `data` | Parse error |
| Top-level | Unchanged from 007 except `data` shape |

**Breaking change**: Valid 024 `onewin` sessions without `data.strategy` **fail parse** after 025.

Example `secret` must not be committed.