# Contract: Casino Session File & CLI Help (`033-disable-betting`)

**Scope**: Operator-facing JSON session file contract for `supervisor start <path>`, CLI help (`supervisor start --help`), and in-memory reload snapshot preservation.

## 1. Top-Level Session JSON Contract

Every casino session JSON file passed to `supervisor start <path>` MUST include top-level `"disable_betting"` as a JSON boolean alongside mandatory `"casino"`, `"game"`, `"cookies"`, and `"data"`:

```json
{
  "casino": "onewin",
  "game": "aviator",
  "disable_betting": true,
  "data": {
    "auto_cashout": 2.35,
    "strategy": "fivelow",
    "bet_amount": 5
  },
  "cookies": [
    { "name": "session-id", "value": "<runtime-secret>" }
  ]
}
```

### Validation Rules (`session.Parse`)

| Input Case | Expected Outcome | Error Pattern |
|---|---|---|
| `"disable_betting": true` | Accepted (`prefs.DisableBetting = true`) | — |
| `"disable_betting": false` | Accepted (`prefs.DisableBetting = false`) | — |
| Key omitted | Refused at parse time (zero instances created) | `session file: disable_betting is required` |
| `"disable_betting": null` | Refused at parse time (zero instances created) | `session file: disable_betting is required` |
| Non-boolean (`"true"`, `"false"`, `0`, `1`, `[]`, `{}`) | Refused at parse time (zero instances created) | `session file: disable_betting must be a boolean` |
| Unknown top-level key (e.g., `"betting": false`) | Refused at parse time (`DisallowUnknownFields`) | `session file: json: unknown field ...` |

### Applicability
- Enforced uniformly for all registered casinos (`onewin`, `brazino`) and all registered games (`aviator`, `luckyjet`).
- Applies identically whether `"demo"` is omitted, `false`, or `true` on `onewin`.
- Blank start (`supervisor start` with no path) does not parse a session file and is unaffected.
- Cookie secret values MUST NEVER appear in any parse error message or CLI output.

## 2. CLI Help Contract (`supervisor start --help`)

`supervisor start --help` MUST remain free of new flags while updating its `Long` description to document:
- Session files must declare a registered `"game"` (such as `aviator` or `luckyjet`) and a mandatory boolean `"disable_betting"` (`true` ignores strategy `bet` directives; `false` executes strategy `bet` directives normally).

## 3. Reload Snapshot Contract (`session.Snapshot`)

- `session.Snapshot.Prefs` (`session.PlayPreferences`) carries `DisableBetting bool`.
- `EncodeSnapshot` and `DecodeSnapshot` round-trip `Prefs.DisableBetting` identically across the Unix reload socket and worker stdin pipe.
- After `supervisor reload <id>` (manual or automatic), the restarted worker uses the preserved `Prefs.DisableBetting` value even if the original session file was moved, modified, or deleted after `start`.
