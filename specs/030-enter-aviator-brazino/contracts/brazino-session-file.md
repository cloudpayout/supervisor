# Contract: Brazino Session File (`030-enter-aviator-brazino`)

**Amends**: `specs/020-open-brazino-page/contracts/session-file.md`, `specs/024-cashout-for-aviator/`, `specs/027-strategies-for-aviator/`  
**Applies to**: `supervisor start <session-file>` when `"casino": "brazino"`

## Format

UTF-8 JSON file on disk supplied by path to `supervisor start <path>`. Never pasted inline as a CLI argument, never copied into the repository, and cookie values are never printed in CLI output, logs, errors, registry files, or screenshot filenames.

### Valid Example

```json
{
  "casino": "brazino",
  "data": {
    "auto_cashout": 2.35,
    "strategy": "fivelow"
  },
  "cookies": [
    {
      "name": "session_token",
      "value": "<runtime-secret>",
      "domain": ".brazino777.mx",
      "path": "/",
      "secure": true,
      "httpOnly": true,
      "sameSite": "Lax"
    }
  ]
}
```

## Field Rules

| Field | Requirement | Rule |
|---|---|---|
| `casino` | Required | Exact lowercase string `"brazino"`. Mixed case (`"Brazino"`), digits (`"brazino777"`), or hosts (`"www.brazino777.mx"`, `"brazino777.bet.br"`) MUST fail parse. |
| `cookies` | Required | Non-empty JSON array (`>= 1` cookie). Each cookie requires non-empty `name` and `value`; optional attributes match `004`/`020` (`domain`, `path`, `expires` RFC3339, `maxAge` int seconds, `secure`, `httpOnly`, `sameSite` in `Strict\|Lax\|None`, `partitioned`). `expires` wins over `maxAge`. |
| `data` | Required | Non-null JSON object. Omission or `null` MUST fail parse (`session file: data is required`). Unknown keys inside `data` MUST fail parse. |
| `data.auto_cashout` | Required | Non-negative finite JSON number (`>= 0`). Strings, booleans, negative numbers, `NaN`, or `null` MUST fail parse. |
| `data.strategy` | Required | Non-empty lowercase ASCII (`[a-z]+`) name of a maintainer-bundled strategy shipped with Supervisor. Missing, malformed, or unknown names MUST fail parse. |
| `demo` | **Disallowed** | MUST NOT be present in `brazino` session files (whether `true`, `false`, or `null`). Presence MUST fail parse (`session file: demo is not supported for brazino`) to prevent accidental real-money play. |
| `locale` | **Disallowed** | MUST NOT be present in `brazino` session files. Presence MUST fail parse (`session file: locale is not supported for brazino`) because Brazino is always Spanish. |
| `currency` | **Disallowed** | MUST NOT be present in `brazino` session files. Presence MUST fail parse (`session file: currency is not supported for brazino`) because Brazino launches directly in the account's active currency without a currency modal. |
| Unknown top-level keys | Disallowed | MUST fail parse (`DisallowUnknownFields`). Trailing JSON tokens MUST fail parse. |

## Failure Behavior

Any parse error exits `supervisor start` non-zero with a clear diagnostic on standard error, writes zero bytes to standard output, creates no registry entry, launches no browser, and leaves no profile directory. Cookie values MUST NOT appear in parse errors.
