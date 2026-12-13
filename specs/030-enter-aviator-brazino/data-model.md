# Data Model: Enter and Configure Aviator on Brazino (`030-enter-aviator-brazino`)

**Date**: 2026-12-13  
**Spec**: [spec.md](./spec.md)

## Entities Changed

### 1. `casino.Casino` (`internal/casino/catalog.go`)

Represents one explicitly supported casino in the authoritative catalog.

| Field / Capability | Type | `onewin` | `brazino` (Amended) | Validation / Rules |
|---|---|---|---|---|
| `ID` | `string` | `"onewin"` | `"brazino"` | Lowercase ASCII letters `[a-z]+` only (Constitution V). Never a host or URL. |
| `Page` | `string` | `"https://1win.com/"` | `"https://www.brazino777.mx/"` | Registered casino home page URL. |
| `Game` | `string` | `"aviator"` | `"aviator"` | Registered runnable game identifier (`[a-z]+`, empty only when a casino has no runnable games). Amended from `""` to `"aviator"` for `brazino` (FR-001). |
| `Games` | `[]string` | `nil` | `nil` | Optional additional games (`AvailableGames()` merges and sorts `Game` + `Games`). |
| `PlayPage` (or per-casino play URL rule) | `string` / method | `https://1win.com/[<locale>/]casino/play/v_spribe:aviator` | `https://www.brazino777.mx/game/aviator` | Returned by `StartURL(casinoID, locale)` when `Game != ""` (FR-002). |
| `SupportsLocale` | `bool` | `true` | `false` | Whether session `locale` is allowed and applied to play URL (FR-004). |
| `SupportsDemo` | `bool` | `true` | `false` | Whether session `demo` is allowed (FR-004). |
| `SupportsCurrencyModal` | `bool` | `true` | `false` | Whether session `currency` is allowed and outer-page currency modal automation runs (FR-004, FR-005). |

**Authoritative Catalog Output (`supervisor casinos`)**:
```text
brazino
 - aviator
onewin
 - aviator
```

---

### 2. Brazino Session File (`internal/session/file.go`)

Runtime JSON file supplied by path to `supervisor start <path>`. Never copied into the repository, registry, logs, or CLI errors.

| Field | Type | Required (`brazino`) | Required (`onewin`) | Validation Rules |
|---|---|---|---|---|
| `casino` | `string` | Yes (`"brazino"`) | Yes (`"onewin"`) | Must match a catalog `ID` via `casino.Lookup`. Rejects mixed-case, digits, or hostnames (`Brazino`, `brazino777`, `www.brazino777.mx`). |
| `cookies` | `[]Cookie` | Yes (`len >= 1`) | Yes (`len >= 1`) | Non-empty cookie array; each cookie has non-empty `name` and `value` plus optional standard browser cookie attributes (`domain`, `path`, `expires`, `maxAge`, `secure`, `httpOnly`, `sameSite`, `partitioned`). |
| `data` | `object` | **Yes** (Amended) | Yes | Mandatory whenever `casino.Game == "aviator"`. Unknown keys under `data` fail parse (FR-003). |
| `data.auto_cashout` | `number` | **Yes** | Yes | Non-negative finite JSON number (`>= 0`, not NaN/Inf, not string). |
| `data.strategy` | `string` | **Yes** | Yes | Non-empty lowercase `[a-z]+` name resolving to a bundled strategy via `strategy.Load`. |
| `currency` | `string` | **Forbidden** | Optional (`^[A-Z]{3}$`) | Presence on `brazino` MUST fail parse (`currency is not supported for brazino`, FR-004). |
| `demo` | `boolean` | **Forbidden** | Optional (`bool`) | Presence on `brazino` (including `false` or `true`) MUST fail parse (`demo is not supported for brazino`, FR-004). |
| `locale` | `string` | **Forbidden** | Optional (single path segment) | Presence on `brazino` MUST fail parse (`locale is not supported for brazino`, FR-004). |
| *(any unknown top-level key)* | — | Forbidden | Forbidden | Fails parse via strict JSON decoding (`DisallowUnknownFields`). |

---

### 3. `registry.Instance` (`internal/registry/types.go`) — Unchanged Schema

No new registry fields or file-format changes are required. Existing fields serve `brazino` Aviator identically to `onewin`:

| Field | Lifecycle for `brazino` Aviator |
|---|---|
| `Casino` | `"brazino"` (set at `start`). |
| `State` | `starting` → `running` → `stopping` / removed on `stop`, safety stop, browser exit, or failed entry. |
| `Entry` | `""` (`starting`) → `"entering"` (when browser opens `https://www.brazino777.mx/game/aviator`) → `"ready"` (after direct **Aviator ready** + first-pane auto-cashout + initial score baseline seed). |
| `Strategy` | `""` (until `entry == "ready"`) → resolved bundled strategy name (`prog.Name`). |
| `ActivityState` | `""` (until `entry == "ready"`) → `"waiting"` / `"careful"` / `"betting"` updated by `RunStrategy` callback. |

**State Transitions (`brazino` Aviator)**:
```text
start (session.Parse ok)
  └─▶ State=starting, Entry="", Strategy="", ActivityState=""
        └─▶ browser opens https://www.brazino777.mx/game/aviator with cookies
              └─▶ State=running, Entry="entering", Strategy="", ActivityState=""
                    ├─▶ [direct entry or auto-cashout fails / times out]
                    │     └─▶ browser killed, profile deleted, row removed from registry
                    └─▶ [Aviator ready + SetAutoCashout ok + baseline seeded]
                          └─▶ State=running, Entry="ready", Strategy=<name>, ActivityState=waiting|careful
                                ├─▶ [live rounds advance] ─▶ ActivityState transitions (waiting/careful/betting) + NOTICE log
                                ├─▶ [pane drift or bet window failure] ─▶ safety stop, profile deleted, row removed
                                └─▶ [supervisor stop / browser exit] ─▶ browser killed, profile deleted, row removed
```

---

### 4. Ephemeral Runtime Views (Unchanged Wire Schemas)

- **Session Info View (`supervisor session info <id>`)**: Six plain-text `label: value` lines (`casino`, `game`, `strategy`, `date`, `state`, `balance`). Now eligible for live `balance` socket queries when `State == running && found.Game == "aviator" && Entry == "ready"` (both `onewin` and `brazino`).
- **Session Score Log (`ScoresBinding`)**: In-memory chronological list of live post-load multipliers for the running worker, shared by `SCORES` socket (`supervisor game scores <id>`) and `RunStrategy`.
