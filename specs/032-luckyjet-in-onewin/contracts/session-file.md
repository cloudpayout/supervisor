# Contract: Session File & Reload Snapshot (Amended for Mandatory `game`)

**Feature**: `032-luckyjet-in-onewin` | **Amends**: `004`, `007`, `020`, `024`, `027`, `030`, `031`

---

## 1. Operator Session JSON File (`supervisor start <path>`)

Every casino session file passed to `supervisor start` MUST now include top-level `"game"`. Unknown fields at the top level or inside `"data"` or `"cookies[]"` remain fatal parse errors (`DisallowUnknownFields`).

### Valid `onewin` + `luckyjet` Example
```json
{
  "casino": "onewin",
  "game": "luckyjet",
  "locale": "es-MX",
  "currency": "MXN",
  "demo": false,
  "data": {
    "auto_cashout": 2.0,
    "strategy": "threelow",
    "bet_amount": 5
  },
  "cookies": [
    {
      "name": "session-id",
      "value": "<runtime-secret>",
      "domain": ".1win.com",
      "path": "/",
      "secure": true
    }
  ]
}
```

### Valid `onewin` + `aviator` Example (Updated)
```json
{
  "casino": "onewin",
  "game": "aviator",
  "data": {
    "auto_cashout": 2.0,
    "strategy": "threelow",
    "bet_amount": 5
  },
  "cookies": [
    {
      "name": "session-id",
      "value": "<runtime-secret>",
      "domain": ".1win.com",
      "path": "/"
    }
  ]
}
```

### Valid `brazino` + `aviator` Example (Updated)
```json
{
  "casino": "brazino",
  "game": "aviator",
  "data": {
    "auto_cashout": 2.0,
    "strategy": "threelow",
    "bet_amount": 5
  },
  "cookies": [
    {
      "name": "session-id",
      "value": "<runtime-secret>",
      "domain": ".brazino777.mx",
      "path": "/"
    }
  ]
}
```

### Field Validation Matrix

| Field | `onewin` + `luckyjet` | `onewin` + `aviator` | `brazino` + `aviator` | Failure Behavior |
|-------|-----------------------|----------------------|-----------------------|------------------|
| `casino` | Required (`"onewin"`) | Required (`"onewin"`) | Required (`"brazino"`) | Parse error; no instance created |
| `game` | **Required** (`"luckyjet"`) | **Required** (`"aviator"`) | **Required** (`"aviator"`) | Parse error if omitted, `null`, empty, non-string, non-`^[a-z]+$`, or unsupported for `casino` |
| `cookies` | Required, `len >= 1` | Required, `len >= 1` | Required, `len >= 1` | Parse error; cookie values never echoed in errors |
| `locale` | Optional single path segment | Optional single path segment | **Disallowed** | Parse error if invalid or passed on `brazino` |
| `currency` | Optional `^[A-Z]{3}$` | Optional `^[A-Z]{3}$` | **Disallowed** | Parse error if invalid or passed on `brazino` |
| `demo` | Optional `bool` | Optional `bool` | **Disallowed** | Parse error if invalid or passed on `brazino` |
| `data` | **Required** object | **Required** object | **Required** object | Parse error if omitted, `null`, or contains unknown keys |
| `data.auto_cashout` | **Required** finite number `>= 0` | **Required** finite number `>= 0` | **Required** finite number `>= 0` | Parse error; no instance created |
| `data.strategy` | **Required** valid bundled strategy | **Required** valid bundled strategy | **Required** valid bundled strategy | Parse error; no instance created |
| `data.bet_amount` | **Required** finite number `> 0` | **Required** finite number `> 0` | **Required** finite number `> 0` | Parse error; no instance created |

### Blank Start (Unchanged)
- `supervisor start` with no session file path continues to open `about:blank` with `casino: null`, `game: null`, `strategy: null`, `state: null`, `balance: null`.

---

## 2. Internal Capture Socket `SESSION_CONFIG` Payload (Amended)

Over the worker's Unix domain capture socket (`SESSION_CONFIG\n` → `OK <len>\n<json>`), `session.Snapshot` now includes `"game"` alongside `"casino"`, `"cookies"`, `"prefs"`, and `"page_override"`:

```json
{
  "has_session": true,
  "casino": "onewin",
  "game": "luckyjet",
  "cookies": [ ... ],
  "prefs": {
    "Game": "luckyjet",
    "Currency": "MXN",
    "Demo": false,
    "Locale": "es-MX",
    "AutoCashout": 2.0,
    "Strategy": "threelow",
    "BetAmount": 5
  },
  "page_override": ""
}
```

- Transferred strictly in-memory over the Unix domain socket and `worker run --session-stdin` pipe; never written to disk.
- `reload` verifies `snap.Casino == inst.Casino` and `snap.Game == inst.ResolvedGame()` before tearing down the existing instance.

---

## 3. CLI Output Contracts

### `supervisor casinos`
```text
brazino
 - aviator
onewin
 - aviator
 - luckyjet
```

### `supervisor session info <instance-id>` (Running, Ready `onewin` `luckyjet`)
```text
casino: onewin
game: luckyjet
strategy: threelow
date: 2026-12-13 23:15
state: waiting
balance: 32.02
```
- While `entering`: `strategy: null`, `state: null`, `balance: null` (exits `0`, empty stderr).
- Zero balance (e.g., `0.00`) is preserved verbatim and never replaced with `null`.

### `supervisor game scores <instance-id>`
- Supported for both `aviator` and `luckyjet` when `state == running` and `entry == ready`.
- Outputs oldest-to-newest post-load multipliers, one per line (empty stdout if zero live rounds completed since `ready`).
- Exits non-zero with empty stdout when instance is not found, not running, has no supported crash game (blank start), or is still `entering` (`luckyjet not ready` / `aviator not ready`).
