# Data Model: Lucky Jet on Onewin

**Feature**: `032-luckyjet-in-onewin` | **Date**: 2026-12-13

---

## 1. Casino Catalog (`internal/casino`)

### `GameSpec` (new)
Represents one explicitly supported game registered under a `Casino`.

| Field | Type | Constraints | Description |
|-------|------|-------------|-------------|
| `ID` | `string` | Required; `^[a-z]+$` (Constitution V) | Registered lowercase ASCII game identifier (`"aviator"`, `"luckyjet"`). |
| `PlayPath` | `string` | Non-empty for locale-prefixed casinos (`onewin`) | Relative path appended to `https://1win.com/[<locale>/]` (e.g., `"casino/play/v_spribe:aviator"`, `"casino/play/v_1wingames:luckyjet"`). |
| `PlayPage` | `string` | Non-empty for fixed-URL casinos (`brazino`) | Full play URL when the casino does not support `locale` prefixes (e.g., `"https://www.brazino777.mx/game/aviator"`). |

### `Casino` (amended)
| Field | Type | Description |
|-------|------|-------------|
| `ID` | `string` | Lowercase ASCII casino identifier (`"onewin"`, `"brazino"`). |
| `Page` | `string` | Casino home page URL (`"https://1win.com/"`, `"https://www.brazino777.mx/"`). |
| `Game` | `string` | Legacy single-game field (retained as `"aviator"` for single-game fallback on legacy registry rows; new multi-game lookups use `GameSpecs`). |
| `GameSpecs` | `[]GameSpec` | Authoritative list of registered games and play addresses for this casino. |
| `SupportsLocale` | `bool` | `true` for `onewin`, `false` for `brazino`. |
| `SupportsDemo` | `bool` | `true` for `onewin`, `false` for `brazino`. |
| `SupportsCurrencyModal` | `bool` | `true` for `onewin`, `false` for `brazino`. |

#### Authoritative Catalog Entries
- `onewin`:
  - `Page`: `"https://1win.com/"`
  - `GameSpecs`:
    - `{ID: "aviator", PlayPath: "casino/play/v_spribe:aviator"}`
    - `{ID: "luckyjet", PlayPath: "casino/play/v_1wingames:luckyjet"}`
  - `SupportsLocale: true`, `SupportsDemo: true`, `SupportsCurrencyModal: true`
- `brazino`:
  - `Page`: `"https://www.brazino777.mx/"`
  - `GameSpecs`:
    - `{ID: "aviator", PlayPage: "https://www.brazino777.mx/game/aviator"}`
  - `SupportsLocale: false`, `SupportsDemo: false`, `SupportsCurrencyModal: false`

#### Validation & Lookup Rules
- `IsValidGameID(id string) bool`: returns true iff `id` matches `^[a-z]+$`.
- `(c Casino) AvailableGames() []string`: returns sorted, deduplicated game IDs from `c.GameSpecs` (and legacy `c.Game` if set).
- `(c Casino) SupportsGame(gameID string) bool`: true iff `gameID` matches a `GameSpec.ID` in `c`.
- `StartURLForGame(casinoID, gameID, locale string) (string, error)`: validates casino + game registration; returns `spec.PlayPage` when fixed, or `https://1win.com/[<locale>/]<spec.PlayPath>` for locale-capable casinos.

---

## 2. Session Preferences & Runtime Snapshot (`internal/session`)

### `PlayPreferences` (amended)
| Field | Type | Validation | Description |
|-------|------|------------|-------------|
| `Game` | `string` | **Required**; `^[a-z]+$`; must be registered on `casino` | Target game identifier (`"aviator"` or `"luckyjet"`). |
| `Currency` | `string` | Optional on `onewin` (`^[A-Z]{3}$`); disallowed on `brazino` | Three-letter uppercase currency code for outer-page modal. |
| `Demo` | `bool` | Optional on `onewin`; disallowed on `brazino` | `true` activates demo play; `false`/omitted activates real play. |
| `Locale` | `string` | Optional on `onewin` (single path segment, no `/` or `\`); disallowed on `brazino` | Optional URL path prefix (e.g., `"es-MX"`). |
| `AutoCashout` | `float64` | **Required** for `aviator` and `luckyjet`; finite `>= 0` | Target auto-cashout multiplier (`data.auto_cashout`). |
| `Strategy` | `string` | **Required** for `aviator` and `luckyjet`; valid bundled strategy name | Bundled wait-and-bet strategy name (`data.strategy`). |
| `BetAmount` | `float64` | **Required** for `aviator` and `luckyjet`; finite `> 0` | Target stake on first bet panel (`data.bet_amount`). |

### `Snapshot` (amended, in-memory only for `supervisor reload`)
| Field | JSON Tag | Validation | Description |
|-------|----------|------------|-------------|
| `HasSession` | `has_session` | bool | `false` for blank starts; `true` for casino/game sessions. |
| `Casino` | `casino,omitempty` | Required when `HasSession` | Registered casino ID (`"onewin"` or `"brazino"`). |
| `Game` | `game,omitempty` | **Required** when `HasSession`; registered on `Casino` | Registered game ID (`"aviator"` or `"luckyjet"`). |
| `Cookies` | `cookies,omitempty` | `len >= 1` when `HasSession`; never persisted to disk | Active runtime cookies. |
| `Prefs` | `prefs,omitempty` | Validated per `Casino` + `Game` (`AutoCashout >= 0`, `Strategy` loadable, `BetAmount > 0`) | Active play preferences and `data` values. |
| `PageOverride` | `page_override,omitempty` | Optional | Loopback stand-in override captured at start (`SUPERVISOR_PAGE_URL`). |

---

## 3. Instance Registry (`internal/registry`)

### `Instance` (amended)
| Field | JSON Tag | Description |
|-------|----------|-------------|
| `Casino` | `casino,omitempty` | Registered casino identifier (`"onewin"`, `"brazino"`), omitted on blank starts. |
| `Game` | `game,omitempty` | **New**: Registered game identifier (`"aviator"`, `"luckyjet"`), omitted on blank starts. |
| `Entry` | `entry,omitempty` | `"entering"` while entry/configuration runs; `"ready"` after game ready + first-panel auto-cashout & bet-amount setup complete. |
| `Strategy` | `strategy,omitempty` | Active bundled strategy name set upon reaching `ready`. |
| `ActivityState` | `activity_state,omitempty` | `"waiting"`, `"careful"`, `"betting"`, or empty (`null` in `session info`). |
| *(all other fields)* | unchanged | `ID`, `State`, `CreatedAt`, `ReloadedAt`, `ProfileDir`, `OwnerPID`, `BrowserPID`, `LogPath`, `Headless`, `LastSeenAt`, `MemoryLimitBytes`, `MemoryThresholdPercent`, `Lightweight`. |

#### Resolution Helper
- `(inst Instance) ResolvedGame() string`:
  - If `inst.Game != ""`, returns `inst.Game`.
  - Else if `inst.Casino != ""`, falls back to `casino.Lookup(inst.Casino).Game` (backward compatibility for legacy pre-032 registry rows only).
  - Else returns `""`.

#### Lifecycle State Transitions (Lucky Jet on `onewin`)
1. `supervisor start <session-file>` validates `casino: "onewin"`, `game: "luckyjet"`, `cookies`, optional `locale`/`currency`/`demo`, and mandatory `data` (`auto_cashout`, `strategy`, `bet_amount`), writes `Instance{State: "starting", Casino: "onewin", Game: "luckyjet"}`, spawns detached worker, and prints `<instance-id>`.
2. Worker applies cookies, opens `https://1win.com/[<locale>/]casino/play/v_1wingames:luckyjet`, starts capture socket, and updates row to `State: "running", Entry: "entering"`.
3. Worker runs `EnterLuckyJet` (outer-page `onewin` currency modal + Play/Demo + wait up to 60s for `div[data-slot-id="0"]` in `1play.gamedev-tech.cc`), optional `InstallDemoModeDismiss` when `demo: true`, then `SetLuckyJetAutoCashout` and `SetLuckyJetBetAmount` within the 90s post-ready configuration budget (2-minute total configured-entry envelope).
4. On any entry/configuration failure or timeout, worker closes capture socket, exits browser, deletes profile directory, and removes the registry row.
5. On configuration success, worker calls `scores.BeginSessionRecording()` + `scores.Refresh(seedCtx)` (capturing initial `div[data-history-strip]` minus `"?"` as baseline only), updates row to `Entry: "ready", Strategy: prog.Name, ActivityState: initialState`, enables `balanceReady`, starts Lucky Jet scores observer + background poller, and launches `RunStrategyForGame` (with `VerifyLuckyJetBetPane`, `PlaceLuckyJetBet`, and single-click-per-round guard).
6. On per-round drift or bet-placement failure, `RunStrategyForGame` invokes `taskCancel()`, triggering browser shutdown, profile deletion, and registry row removal.
7. On `supervisor reload <id>`, CLI verifies activity guard (`careful`/`betting` refused without `--force`), fetches `SESSION_CONFIG` (carrying `Casino: "onewin"`, `Game: "luckyjet"`, cookies, prefs), tears down old worker/browser/profile, writes fresh `State: "starting"` row preserving `Casino`, `Game`, `CreatedAt`, and flags under the same `<id>`, and pipes snapshot via `--session-stdin`.
