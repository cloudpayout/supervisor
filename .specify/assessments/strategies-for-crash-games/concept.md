# Concept: Bundled wait-and-bet rules for supervised Aviator

- **Slug**: strategies-for-crash-games
- **Created**: 2026-12-03
- **Recommended option**: Option B — Bundled worker strategies (Aviator v1)

## Options

### Option A — Do nothing (status quo + operator workarounds)
- **Sketch**: Supervisor stops at **024**: entry, auto cash-out setup, observation (`game scores`, `watch`, `screenshot`). Operators time bets manually or use **external** browser scripts/agents and the game’s own **Auto Bet** UI. The `strategy` line on instance info stays unused.
- **Appetite**: small (zero product build; operator time ongoing)
- **Trade-offs**: **Wins**: no new in-round liability, no OOPIF betting risk, no spec boundary fight with **007**/**024**. **Sacrifices**: problem statement unsolved—no named, repo-governed rule sets; repeatability and visibility goals fail; motivation from prior Aviator assessment (“explore strategies”) stays manual.
- **Rabbit holes**: None in product—operators absorb inconsistency and untested private tooling (research cites external agents as prior art).

### Option B — Bundled worker strategies (Aviator v1)
- **Sketch**: After a run reaches **Aviator ready** with session **auto cash-out** configured, the **worker** loads a **maintainer-shipped, named rule set** selected in session **`data`** (strategy name). While the instance stays running, the worker **watches round outcomes** (newest crash multiplier and, where needed, recent history), can **wait N rounds**, and **places a bet when rules say so**—without the operator clicking each round. Operators see **which rule set is active** on the instance. If the bet UI isn’t ready in time, or the pane no longer matches the configured auto-cash-out setup, the run **stops**. Rule definitions live as **versioned files in the repo** (custom DSL), not ad hoc operator paste.
- **Appetite**: medium (weeks — new feature spec, session amend, worker loop, stand-in round simulation, amends **019**/**024**; builds on **023**/**024** OOPIF patterns per research)
- **Trade-offs**: **Wins**: matches stated goals (named rules, worker-internal history, visibility, demo+real same semantics, hard stop on drift/missed window); closes cost-of-inaction gap without external polling. **Sacrifices**: crosses **007**/**024** in-round boundary—requires explicit new feature trace; live 1win reliability risk beyond stand-in CI; single-intake demand (user accepted “sole for now”); operator-responsibility for casino terms only.
- **Rabbit holes**: **OOPIF** bet clicks and betting-window timing; **stand-in** must simulate **rounds + history**, not just static pane (**024**); **mutex** between scores/capture/watch and continuous evaluation + pane re-verify; **DSL** scope creep (stake, Martingale, pane 2); **constitution Principle IV** narrative (worker owns in-round loop vs “scripts control session”).

### Option C — External orchestrator (Supervisor observe-only)
- **Sketch**: Supervisor remains setup-and-observe. A **separate long-running script** polls `game scores`, decides when to bet, and triggers actions via a **new operator affordance** (future command or socket) or raw chromedp outside the worker. Session files unchanged beyond today.
- **Appetite**: medium–large (weeks–months — new protocol, lifecycle/split-brain with worker, still needs bet automation somewhere)
- **Trade-offs**: **Wins**: keeps in-round logic out of the worker on paper. **Sacrifices**: conflicts with user choice **worker-only** and problem **non-goal** of external polling as primary driver; two processes per instance; harder “which strategy is active” story unless registry extended anyway.
- **Rabbit holes**: Who stops the browser on failure; credential/session lifetime; race with worker teardown; duplicating OOPIF work already done for **024**/**023**.

## Recommendation

**Option B — Bundled worker strategies (Aviator v1).**

It is the only option that meets the defined goals without pushing core wait-and-bet logic outside the worker: **named, repo-bundled rules**, **internal** access to the **last crash multiplier** and history-style conditions, **operator-visible strategy identity**, **stop on missed window or pane drift**, and **stand-in-testable** behavior. Research shows **024** already validated pre-round pane automation and **023** validated history reads—the incremental leap is a **bounded in-round loop** and **DSL**, not greenfield browser integration.

Option A leaves the problem intact. Option C fights clarified preferences and adds split ownership for modest governance gain.

Demand is thin but **explicitly accepted** for now; appetite **medium** is honest given OOPIF + new spec surface + stand-in rounds.

## Out of Scope (for the recommended option)

- Games other than **Aviator / onewin** in v1
- Changing **stake**, **auto_cashout** mid-run, **second pane**, manual in-round cash-out
- RTP claims, predictors, or “winning strategy” marketing
- Live-casino gating in default CI
- Operator-supplied arbitrary code at runtime (maintainer-bundled names only)
- Full programming language; **v1** limited to **history conditions**, **wait N rounds**, **newest crash multiplier**, and **place bet when true** (exact grammar deferred to specify)
- Extra CLI legal gates beyond **operator-responsibility** documentation

## Assumptions to Validate

- The Spribe **bet control** can be clicked reliably within the betting window using the same **aviator-next** framing approach as **024**, on both stand-in and live 1win.
- The worker scores path exposes **newest crash multiplier** and enough **recent history** for rules like “last 3 below 2.00×” without a separate external poll loop.
- Session **`data`** can gain a **strategy name** field without breaking **024** `auto_cashout` requirements (spec amendment path).
- **Pane re-verification** can run on a cadence that does not routinely starve **023**/**003**/**018** capture traffic (budget TBD in specify).
- Stand-in HTML can advance **synthetic rounds** and history so default tests prove **wait → bet** without live hosts.
- Stake remains **operator-set in the game UI** (or default stake); strategy does not set amount in v1.
- Operators accept **hard stop** on missed bet window rather than silent skip-a-round.