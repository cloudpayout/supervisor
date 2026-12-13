# Implementation Plan: Session Info Account Balance

**Branch**: `028-balance` | **Date**: 2026-12-12 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/028-balance/spec.md` and operator platform context: live balance is available exclusively in `aviaport.spribegaming.com` via `.header` → `.header__balance span:nth-child(1)` (amount) and `.header__balance span:nth-child(2)` (currency).

## Summary

Amend `supervisor session info <instance-id>` to output a fifth plain-text line (`balance: <value>`) displaying the current account balance and currency for running, Aviator-ready `onewin` instances, or `balance: null` whenever unavailable. The worker serves a new `BALANCE\n` request on the existing per-instance Unix capture socket by probing the `aviaport.spribegaming.com` OOPIF context (CDP target with `WithDetachOnCancel`, then `Page.getFrameTree` + isolated world `supervisorBalance`, plus loopback stand-in frames for automated tests) using an embedded read-only script (`internal/worker/scripts/read-balance.js`). No registry fields change; `session info` skips the socket for ineligible states and falls back to `balance: null` (exit `0`, empty stderr) on any read error or timeout.

## Technical Context

**Language/Version**: Go 1.27.1 (`go.mod`, module `github.com/cloudpayout/supervisor`)  
**Primary Dependencies**: `github.com/chromedp/chromedp` v0.23.0 (`cdproto/page`, `cdproto/runtime`, `cdproto/target`), `github.com/spf13/cobra` v1.10.2  
**Storage**: Existing registry file (`instances.json`) read/reconciled as today; **no** registry schema changes (balance is ephemeral and never persisted to disk)  
**Testing**: Default fast suite (`go test ./...`, zero browser launches: unit tests + fast CLI integration tests against mock Unix socket); browser stand-in tests (`go test -tags slow ./tests/integration/`, gated by `slowTestsEnabled()`)  
**Target Platform**: Linux and WSL2  
**Project Type**: CLI (`supervisor` binary with internal background worker per browser instance)  
**Performance Goals**: `session info` completes in ≤ 12s CLI budget (≤ 15s spec ceiling) when querying live balance (`8s` worker CDP budget, `10s` socket deadline); instant (<50ms) for ineligible states where socket dialing is skipped  
**Constraints**: Strictly read-only CDP evaluation; `WithDetachOnCancel` on ephemeral target contexts; child timeout contexts off `taskCtx` so timeout never closes Chrome; never probe `1win.*` top document or `aviator-next.*` for live balance; never print or log cookies, session paths, or secrets; stdout plain text only (no JSON), empty stdout on non-zero exits  
**Scale/Scope**: Single-instance on-demand query for `onewin` / `aviator` (`state=running`, `entry=ready`) only; non-`onewin` casinos (`brazino`), blank starts, pre-ready, and stopped instances return `balance: null`

## Constitution Check

*GATE: Evaluated before Phase 0 research and re-checked after Phase 1 design.*

| Principle / Gate | Pre-Design | Post-Design | Notes |
| --- | --- | --- | --- |
| **I. Spec Before Implementation** | PASS | PASS | `specs/028-balance/spec.md` complete with 0 `[NEEDS CLARIFICATION]` markers and 16/16 checklist pass before planning. |
| **II. CLI as Operator Interface** | PASS | PASS | Extends existing CLI command `supervisor session info <instance-id>`; no non-CLI operator surface added. |
| **III. Multiple Browser Instances** | PASS | PASS | Queries the targeted instance's isolated `chromedp` worker over its per-instance `0600` Unix socket. |
| **IV. Supervisor Owns the Run** | PASS | PASS | Read-only worker probe; never places/cancels bets or alters lifecycle ownership. |
| **V. Named Casinos and Games Only** | PASS | PASS | Live balance gated strictly on registered lowercase identifiers `onewin` and `aviator`. |
| **Technical Constraints** | PASS | PASS | Go 1.27.1, `chromedp`, sequential `specs/028-balance`, zero secrets stored or logged. |
| **Delivery Workflow — Skip Empty Artifacts** | PASS | PASS | `data-model.md` intentionally **omitted** (no entities or registry fields change). `research.md`, `contracts/cli.md`, `contracts/balance-socket.md`, and `quickstart.md` each carry concrete decisions/interfaces. |
| **Delivery Workflow — Fast Default Tests** | PASS | PASS | `go test ./...` launches zero browsers; fast unit + mock-socket CLI integration tests cover all FRs; Chrome stand-in tests remain under `-tags slow` (`slowTestsEnabled()`). |

## Project Structure

### Documentation (this feature)

```text
specs/028-balance/
├── spec.md                       # Feature specification (028-balance)
├── checklists/
│   └── requirements.md           # Spec quality checklist (16/16 passed)
├── plan.md                       # This file (/speckit-plan output)
├── research.md                   # Phase 0 decisions: aviaport probe, DOM script, socket, test split
├── contracts/
│   ├── cli.md                    # Amended 5-line operator CLI contract for session info
│   └── balance-socket.md         # Internal BALANCE capture-socket & read-balance.js contract
├── quickstart.md                 # Fast-suite, slow-suite, and live manual verification steps
└── tasks.md                      # Phase 2 output (/speckit-tasks — NOT created by /speckit-plan)
```

*(Per Constitution v1.4.0, `data-model.md` is omitted because no registry fields or persisted entities change.)*

### Source Code (repository root)

```text
internal/
├── cli/
│   └── session_info.go                       # Amend FormatSessionInfo (5 lines), gate & dial BALANCE socket with null fallback, update --help
└── worker/
    ├── scripts/
    │   └── read-balance.js                   # New embedded read-only DOM script (.header .header__balance spans 1 & 2)
    ├── balance.go                            # New: aviaport CDP/frame-tree probe, NormalizeBalance, ReadBalance, ReadBalanceResponse, debug hook
    ├── balance_test.go                       # New fast unit tests: URL/frame matching, NormalizeBalance, socket framing
    ├── capture.go                            # Add Balance handler to CaptureHandlers and BALANCE\n dispatch (non-blocking w.r.t. CAPTURE mu)
    └── run.go                                # Wire balanceReady atomic gate (set at entry=ready for onewin) and Balance handler into ServeCapture

tests/
├── unit/
│   └── session_info_format_test.go           # Update to 5-line contract (blank, onewin with balance, zero balance, null fallback)
└── integration/
    ├── onewin_helpers_test.go                # Extend stand-in with balance/currency, /supervisor-balance endpoints, and nested frame=aviaport option
    ├── session_info_test.go                  # Update seeded rows and assertSessionLines to 5-line contract
    ├── session_info_help_test.go             # Update help assertions to include balance documentation
    ├── session_info_balance_test.go          # New fast (no-browser) CLI + mock-socket integration tests for all FRs/SCs
    └── session_info_balance_slow_test.go     # New slow browser stand-in tests (aviaport iframe, live updates, zero balance, non-interference)

.agents/skills/aviator-oopif/
├── SKILL.md                                  # Document aviaport.spribegaming.com as the live balance context (.header__balance)
└── reference.md                              # Add balance probe, supervisorBalance world, and BALANCE socket to code map
```

**Structure Decision**: Reuse the existing single Go module layout (`internal/cli`, `internal/worker`, `internal/worker/scripts`, `tests/unit`, `tests/integration`) and the shared capture socket / `spribe_probe.go` helpers (`listPageFrames`, `matchTargetForFrameURL`, `evaluateInIsolatedWorld`). No new packages or binaries are needed.

## Complexity Tracking

No Constitution Check violations. No extra complexity beyond existing Supervisor worker/CLI patterns.
