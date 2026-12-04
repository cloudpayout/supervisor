# Decision: Wait-and-bet strategies for supervised Aviator

- **Slug**: strategies-for-crash-games
- **Decided**: 2026-12-03
- **Verdict**: go
- **Artifacts reviewed**: intake.md | research.md | problem.md | concept.md

## Scorecard

| Criterion | Rating | Justification |
|-----------|--------|---------------|
| Problem validity | **strong** | `problem.md` states a concrete gap after **024**: configured table but no named, repeatable wait-and-bet discipline or operator visibility; aligns with post-entry operator workflow. |
| Evidence strength | **adequate** | `research.md` (overall **medium**): high-confidence repo facts (**007**/**024** boundaries, **023** history, **024** pane automation, OOPIF). **Demand** is thin (single intake) but **acknowledged by the submitter** in problem clarifications—not assumed away. |
| Value vs. inaction | **adequate** | Cost of inaction: manual bets or ungoverned external agents; unused `strategy` placeholder; prior “explore strategies” motivation unmet. Option B closes that at bounded medium appetite. |
| Feasibility / appetite | **adequate** | `concept.md` Option B reuses **023**/**024** patterns; medium (weeks) credible with stand-in-first CI; rabbit holes named (OOPIF, stand-in rounds, mutex). |
| Strategic fit | **adequate** | Matches CLI-owned runs and operator-visible behavior (constitution I/II); requires **new feature spec** to amend in-round non-goals—expected, not disqualifying. Principle IV tension documented; worker-only choice is explicit in problem clarifications. |
| Risk posture | **adequate** | Major risks listed (OOPIF timing, live vs stand-in, terms, scope creep); mitigations chosen: **hard stop** on missed window/drift, Aviator-only v1, operator-responsibility docs, no live in default CI, maintainer-bundled DSL only. |

## Verdict & Rationale

**Go.** The problem is well defined, the shaped concept (Option B) directly addresses goals and submitter clarifications (worker-internal history, `data` strategy name, bundled DSL, pane re-verify, stop on failure), and repository evidence shows the hard integration work is **incremental** on shipped **023**/**024** rather than speculative. Evidence is not broad market proof, but it is **adequate** for an operator-facing CLI with a clear owner and documented risks; a `kill` or indefinite `needs-clarification` would leave a validated product gap (post-auto-cashout manual betting) without a spec path. Remaining unknowns (DSL limits, re-verify cadence, multi-score history in v1) belong in **specify**, not another assess loop.

## If go — Handoff to `/speckit-specify`

- **Problem**: Supervised onewin Aviator runs reach auto-cashout setup but operators cannot run a **named, repo-bundled wait-and-bet rule set** inside the workflow or see it on the instance.
- **Chosen approach**: **Option B — Bundled worker strategies (Aviator v1)** (`concept.md`).
- **In scope / out of scope**:
  - **In**: Worker evaluates bundled rules after `entry=ready`; session `data` selects strategy name alongside required `auto_cashout`; rules use **newest crash multiplier**, **recent history**, **wait N rounds**; bet placement when conditions hold; `session info` shows strategy; periodic pane re-verify vs session setup; **stop instance** on drift or missed betting window; `strategies/` repo catalog + DSL; demo/real same semantics; stand-in proves wait→bet in default tests.
  - **Out**: Non-Aviator games v1; stake/cashout changes mid-run; pane 2; predictors/RTP claims; operator-supplied arbitrary code; external poll-orchestrated betting; extra legal CLI gates beyond operator-responsibility documentation.
- **Success metrics** (from `problem.md`): repeatable stand-in behavior for same strategy name; non-null strategy on instance info; Spec Kit trace; CI scenario without live casino.
- **Carried-forward open questions**:
  - Pane re-verify cadence vs capture/scores mutex budgets
  - Formal v1 DSL limits (operators on multipliers, max wait N)
  - Whether v1 must support **multi-round history** predicates (e.g. last 3 &lt; 2.00×) vs newest-only rules
  - Constitution Principle IV wording in spec (worker in-round loop vs script automation)