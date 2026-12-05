# Idea Research: Strategies for crash games

- **Slug**: strategies-for-crash-games
- **Created**: 2026-12-03
- **Revised**: 2026-12-03 (second pass — repo now includes merged **024** auto-cashout on `feature/strategies` at `2d3084f`)
- **Evidence confidence (overall)**: medium

## Users & Demand

- The submitter wants to improve **operator automated workflows**: a repo-bundled, declarative rules program (pseudocode) that a **Supervisor worker** applies so each round can **bet or skip**, with **auto cash-out enabled** on the session; operators should see the active strategy (e.g. via `session info`). — [source: `.specify/assessments/strategies-for-crash-games/intake.md` clarifications (2026-12-03)] (confidence: high)
- **Stated demand in-repo is still thin**: this assessment intake and clarifications are the only dedicated trace; no issues, metrics, or second operator quotes tie bundled strategies to observed usage. — [source: repository search] (confidence: high for absence in repo)
- **Adjacent prior demand (entry, not betting)**: Assessment **aviator-in-onewin** records an engineering stakeholder who needed Aviator entry “to explore strategies and workflow”; that work non-goal’d in-round bets and injected strategy scripts. — [source: `.specify/assessments/aviator-in-onewin/problem.md`] (confidence: high)
- **Observed operator tooling today** still centers on lifecycle and observation plus **pre-round** auto-cashout setup (**024**), not round-by-round bet decisions. — [source: `internal/cli/root.go`; spec **024** scope] (confidence: high)

## Prior Art

- **Internal — deliberate `strategy` placeholder (spec 019)**: `supervisor session info` prints `strategy: null` until a future feature defines values. **024 explicitly leaves this unchanged** (`strategy` stays `null`; `data` is not echoed on CLI success). — [source: `specs/019-session-data/spec.md` FR-008; `specs/024-cashout-for-aviator/spec.md` edge cases] (confidence: high)
- **Internal — in-round automation still forbidden (007 + 024)**: Spec **007** **FR-015** forbids automating in-round gameplay. Spec **024** **FR-012** states the product MUST NOT place bets, change stake fields, or execute in-round cash-out; it only configures **pre-round** auto-cashout on the **first** bet pane. Bet/skip per round remains a **new** boundary. — [source: `specs/007-enter-aviator-onewin/spec.md`; `specs/024-cashout-for-aviator/spec.md` lines 13, 80, 99–101, 121] (confidence: high)
- **Internal — session `data` object exists but is not a strategy hook (024)**: `onewin` Aviator session files **require** top-level `data` with **only** `auto_cashout` (unknown keys under `data` fail parse). `PlayPreferences.AutoCashout` is wired in `internal/session/file.go`. A bundled strategy name cannot be selected today without a new spec field (and parse rules). — [source: `specs/024-cashout-for-aviator/spec.md` clarifications; `internal/session/file.go`] (confidence: high)
- **Internal — shipped auto-cashout automation (024, merged)**: Worker runs embedded `internal/worker/scripts/setting-autocashout.js` after `EnterAviator`, before `entry=ready`, using the **same CDP probe order as historical scores** (`chromedp.Targets` + `Page.getFrameTree` + isolated worlds / `EvalAwaitPromise`). This turns **automatic mode** on, enables auto cash-out, and sets multiplier from session data — matching intake’s “autocashout turned on” prerequisite. — [source: `specs/024-cashout-for-aviator/plan.md`; commit `1b16545`; `.grok/skills/aviator-oopif/SKILL.md`] (confidence: high)
- **Internal — bet-pane DOM precedent**: **024** already automates `.controls app-bet-control` (first pane only). A future “place bet / skip round” feature would likely share OOPIF framing, `MutationObserver` waits, and step tokens (`no_pane`, …) — but **024** deliberately stops after configuration. — [source: `specs/024-cashout-for-aviator/contracts/aviator-autocashout.md`; `internal/worker/autocashout.go`] (confidence: high)
- **Internal — Aviator historical multipliers (023)**: Worker scores cache + `SCORES` on the capture socket; declarative strategies might consume round history, but nothing in the worker applies history to betting today. — [source: `specs/023-historical-scores-for-aviator/spec.md`; `internal/worker/scores.go`] (confidence: high)
- **Internal — game catalog**: Only `onewin` → `aviator` is runnable; Spaceman / Dino not registered. — [source: `internal/casino/catalog.go`] (confidence: high)
- **Internal — live OOPIF complexity is documented**: Project skill **aviator-oopif** records aviaport vs `aviator-next`, detached targets, and shared probe order for scores + autocashout; integration tests passing on loopback **do not** prove live OOPIF. Any in-round betting automation inherits this operational risk. — [source: `.grok/skills/aviator-oopif/SKILL.md`] (confidence: high)
- **External — in-game automation (Spribe UI)**: Aviator exposes Auto Bet, Auto Cash Out, dual panes, phased betting windows. Community tools use skip-round patterns and stake formulas; Supervisor **024** now configures auto cash-out pre-round but not round loops. — [source: Web search summary; direct fetch skipped for non-allowlisted hosts] (confidence: medium)
- **External — open-source autobet agent (GitHub)**: `dinethlive/aviator-autobet-agent` implements skip modes and stake/cashout bands via browser user-script techniques, not repo-bundled declarative rules in a lifecycle CLI. — [source: `https://github.com/dinethlive/aviator-autobet-agent` (host: `github.com`, policy: allowlisted)] (confidence: medium)

## Market & Context

- **Cost of doing nothing (updated)**: Operators can `start` with mandatory `data.auto_cashout` and get automatic mode + auto cash-out on pane 1 without a strategy feature; they still must decide **whether to bet each round** manually or via the game’s own Auto Bet UI. Supervisor does not orchestrate skip/bet rules yet. — [source: `specs/024-cashout-for-aviator/spec.md` user story 1; intake] (confidence: high)
- **Constitution tension**: **Principle IV** — automations in scripts vs in-round interpreter in the worker — still unresolved for this idea. — [source: `.specify/memory/constitution.md` Principle IV] (confidence: high)
- **Delivery trace**: New operator-visible behavior still needs Spec Kit feature work (strategy name on `session info`, bundled catalog, in-round actions). — [source: `.specify/memory/constitution.md` Principle I] (confidence: high)
- **Platform / terms**: Prior assessment notes legal allowance as stated, not verified. — [source: `.specify/assessments/aviator-in-onewin/problem.md`] (confidence: medium)

## Data & Constraints

- **Session parse rigidity**: Top-level `DisallowUnknownFields`; `data` allows only `auto_cashout`. Strategy selection likely needs an explicit spec amendment (new top-level field or `data` key with versioned schema). — [source: `internal/session/file.go`; **024** clarifications] (confidence: high)
- **Automatic mode already on**: **024** **FR-004** requires automatic bet mode on at entry. Intake’s “whether to bet” may mean toggling **Auto Bet** start/stop or skipping stake placement while automatic mode stays enabled — semantics need define stage. — [source: `specs/024-cashout-for-aviator/spec.md` FR-004; intake] (confidence: medium)
- **Post-ready drift**: **024** does not re-apply pane settings if the operator changes UI; strategies that depend on stable auto-cashout state may see drift unless a future feature monitors or re-applies. — [source: `specs/024-cashout-for-aviator/spec.md` edge cases] (confidence: high)
- **Timings and budgets**: Auto-cashout uses up to **90s** outer poll and **55s** DOM waits on live OOPIF; in-round betting windows (~seconds per round per external descriptions) would need tighter, round-synchronized loops — unbenchmarked in repo. — [source: `specs/024-cashout-for-aviator/plan.md`; [ASSUMPTION] on round window length from external guides] (confidence: medium)
- **Test constraint**: Default tests remain on loopback stand-in with extended bet-pane DOM; in-round betting tests would need new stand-in round phases beyond **024**’s static pane assertions. — [source: `tests/integration/onewin_helpers_test.go`; **007**/**024**] (confidence: high)
- **Capture socket contention**: Scores, capture, watch, and HTML share a mutex; a continuous strategy loop competes with operator commands on the same chromedp context. — [source: `internal/worker/capture.go`] (confidence: high)
- **Second pane**: **024** configures pane 1 only; dual-bet strategies are out of scope for autocashout v1 and would expand strategy scope. — [source: `specs/024-cashout-for-aviator/spec.md`] (confidence: high)

## Evidence Against the Idea

- **Still a boundary leap**: **024** proves pre-round DOM automation but explicitly excludes placing bets (**FR-012**). Round-level bet/skip is net-new product scope, not a small extension of autocashout. — [source: `specs/024-cashout-for-aviator/spec.md`] (confidence: high)
- **Thin corroborated demand**: Unchanged — single clarified intake. — [source: intake] (confidence: high)
- **OOPIF operational risk**: Live autocashout required substantial CDP work; in-round actions multiply failure modes (`no_pane`, detach, timing). — [source: `.grok/skills/aviator-oopif/SKILL.md`; **024** plan “Post-implementation design”] (confidence: high)
- **Interpreter + catalog cost**: Repo-bundled declarative rules still need language design, validation, versioning, and CI fixtures regardless of autocashout landing. — [source: absence of strategy modules; intake clarifications] (confidence: medium)
- **Constitution IV / stop semantics**: Long-lived betting loops in the worker complicate lifecycle, logging, and financial UI exposure. — [source: constitution Principle IV] (confidence: medium)
- **Compliance / trust**: Crash “strategy” tooling adjacent to scam predictors remains a reputational risk. — [ASSUMPTION] (confidence: low)

## Gaps & Open Questions

- [NEEDS CLARIFICATION: declarative syntax, bundled strategy catalog layout, and validation in CI]
- [NEEDS CLARIFICATION: how session or `start` selects a bundled strategy name given `data` is `auto_cashout`-only today]
- [NEEDS CLARIFICATION: whether “bet or skip” means Supervisor clicks Auto Bet, cancels queued bets, or only enables/disables automation — especially now that **024** forces automatic mode on at entry]
- [NEEDS CLARIFICATION: whether rules read the worker scores cache in-process vs external script polling (`game scores`) — constitution Principle IV]
- [NEEDS CLARIFICATION: demo vs real play safeguards and refusal when pane state drifts from configured auto-cashout]
- [NEEDS CLARIFICATION: multi-game (Spaceman/Dino) vs Aviator-only MVP]

## Sources

- `.specify/assessments/strategies-for-crash-games/intake.md` (internal)
- `specs/007-enter-aviator-onewin/spec.md` (internal)
- `specs/019-session-data/spec.md` (internal)
- `specs/023-historical-scores-for-aviator/spec.md` (internal)
- `specs/024-cashout-for-aviator/spec.md`, `plan.md`, `contracts/aviator-autocashout.md` (internal)
- `.grok/skills/aviator-oopif/SKILL.md` (internal)
- `.specify/assessments/aviator-in-onewin/problem.md` (internal)
- `.specify/memory/constitution.md` (internal)
- `internal/session/file.go`, `internal/cli/session_info.go`, `internal/casino/catalog.go`, `internal/worker/autocashout.go`, `internal/worker/scripts/setting-autocashout.js` (internal)
- Git: `1b16545` feat(worker): mandatory onewin auto-cashout before Aviator ready (024); merge `2d3084f` (internal)
- `https://github.com/dinethlive/aviator-autobet-agent` (host: `github.com`, policy: allowlisted)
- Web search summaries for crash-game UI/strategy (non-allowlisted hosts — direct fetch auto-refused)