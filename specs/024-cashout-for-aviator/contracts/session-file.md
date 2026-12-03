# Contract: Session file (024 amendment)

**Feature**: `024-cashout-for-aviator`  
**Amends**: [007 session file](../../007-enter-aviator-onewin/contracts/session-file.md)

Applies when `casino` is `onewin`.

```json
{
  "casino": "onewin",
  "currency": "MXN",
  "demo": false,
  "locale": "es-MX",
  "data": {
    "auto_cashout": 2.35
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
| `data` | **Required** for `onewin`. Parse error if absent. |
| `data.auto_cashout` | **Required**. JSON number, finite, `>= 0` (e.g. `1.21`, `2.35`, `10.25`). |
| Other keys under `data` | Parse error. |
| `currency`, `demo`, `locale`, `cookies` | Unchanged from 007. |

**Breaking change**: Session documents valid under 007 without `data` are **no longer** valid for `onewin` after 024.

Casinos other than `onewin`: `data` not defined by this feature (no auto-cashout step).

Example `secret` must not be committed.