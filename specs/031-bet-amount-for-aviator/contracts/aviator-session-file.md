# Contract: Aviator Session File (`data.bet_amount`)

**Feature**: `031-bet-amount-for-aviator` | **Amends**: `specs/024-cashout-for-aviator`, `specs/027-strategies-for-aviator`, `specs/030-enter-aviator-brazino`

## Scope

Applies to all session files supplied to `supervisor start <session-file>` whose `casino` has registered game `aviator` (`onewin` and `brazino`).

## Schema

### `onewin` Example

```json
{
  "casino": "onewin",
  "locale": "es-MX",
  "currency": "MXN",
  "demo": true,
  "data": {
    "auto_cashout": 2.35,
    "strategy": "fivelow",
    "bet_amount": 5
  },
  "cookies": [
    { "name": "session-id", "value": "<runtime-secret>", "domain": ".1win.com", "path": "/" }
  ]
}
```

### `brazino` Example

```json
{
  "casino": "brazino",
  "data": {
    "auto_cashout": 2.35,
    "strategy": "fivelow",
    "bet_amount": 12.5
  },
  "cookies": [
    { "name": "session-id", "value": "<runtime-secret>", "domain": ".brazino777.mx", "path": "/" }
  ]
}
```

## Validation Rules (`session.Parse`)

1. Top-level `data` MUST be a non-null JSON object containing **exactly** the three keys:
   - `auto_cashout`: finite JSON number `>= 0`
   - `strategy`: non-empty lowercase ASCII string resolving to a bundled strategy
   - `bet_amount`: finite JSON number **`> 0`** (integer or decimal, e.g. `5`, `10.5`, `25.75`)
2. Parse MUST fail before instance creation (exit non-zero, zero registry rows written, zero cookie values echoed) when:
   - `data` is missing or `null` → `session file: data is required`
   - `data.bet_amount` is missing or `null` → `session file: bet_amount is required`
   - `data.bet_amount` is `0`, negative, or non-finite → `session file: bet_amount must be a positive number`
   - `data.bet_amount` is a string, boolean, array, or object → JSON decode type error
   - `data` contains any key other than `auto_cashout`, `strategy`, and `bet_amount` → unknown field error
3. Existing casino-specific rules remain unchanged:
   - `brazino` continues to reject `demo`, `locale`, and `currency`.
   - `onewin` continues to accept optional `demo`, `locale`, and `currency`.
   - Blank starts (`supervisor start` with no session file) remain unaffected.
   - `supervisor session info <id>` output remains unchanged (six lines: `casino`, `game`, `strategy`, `date`, `state`, `balance`).
