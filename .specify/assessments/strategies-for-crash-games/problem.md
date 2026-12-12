# Problem Definition: When to bet on supervised Aviator runs

- **Slug**: strategies-for-crash-games
- **Created**: 2026-12-03
- **Inputs used**: intake.md | research.md | user clarifications (2026-12-03 Q&A in session)

## Problem Statement

Operators who run supervised **onewin Aviator** sessions can reach a configured table (entry plus fixed auto cash-out) but must still **decide each round whether and when to place a bet**, including patterns that depend on **recent round results** (for example, waiting until several multipliers were below a threshold). They cannot **name, reuse, and run** those wait-and-bet rules as part of the Supervisor workflow, nor see which rule set is active on a running instance.

## Affected Users & Stakeholders

- **Users**: **Supervisor operators** — run `start` with a session file, rely on automated entry and cash-out setup, but remain on the hook for round-by-round betting discipline or ad hoc external tooling.
- **Users**: **Maintainers / strategy authors** — want shipped, reviewable examples of wait-and-bet logic operators can select per session without one-off scripts.
- **Stakeholders**: **Engineering owner** — prior Aviator work targeted entry and observation; stated interest in “exploring strategies” was explicitly scoped away from in-round play (research cites **aviator-in-onewin**).
- **Stakeholders**: **Legal / platform** — automated betting on third-party casinos may implicate site terms and responsible-gambling expectations; not verified in research (medium confidence).

## Goals

- After a successful supervised start on **Aviator (v1 scope)**, the run applies a **chosen, named rule set** that can **wait** and **place a bet when conditions are met** (e.g. history-based thresholds), without the operator clicking each round.
- **Auto cash-out target** for the session stays whatever was configured at start; the rule set governs **timing of bet placement**, not changing that multiplier mid-run.
- Operators can tell **which rule set is active** on an instance without guessing from screenshots alone.
- **Demo and real** sessions follow the **same** rule semantics when auto cash-out is configured.
- Failures are **visible and safe**: if the table state no longer matches what entry configured, the run **stops** rather than betting blind.
- Rule sets are **maintainer-curated and versioned with the product** (not one-off operator paste).

## Non-Goals

- **Spaceman, Dino, or other catalog games** in the first delivery (Aviator only for v1; broader crash games later per intake).
- Changing **stake amounts**, **cash-out multiplier during play**, **manual in-round cash-out**, or **second bet pane** behavior.
- Proving or improving **financial outcomes** (RTP, “winning strategies,” predictors); independence of rounds is assumed.
- **Login, deposits, KYC**, or obtaining session cookies inside Supervisor.
- Mandatory **live-casino** proof in default automated tests (same constraint as entry and scores features).
- Requiring operators to **poll** CLI commands from outside the run as the primary way to drive bet timing (research records a preference for **internal** round history access).
- Replacing the game’s own **Auto Bet** product surface as the whole solution without defining Supervisor’s obligation for **when** to bet (clarified: wait, then bet when rules fire—e.g. after N low multipliers).

## Success Metrics

- **Repeatability (qualitative)**: An operator can start two runs with the same session strategy name and observe the same **class** of behavior on the stand-in (wait until conditions, then bet) without manual clicks between rounds. (baseline: **none**—Supervisor does not orchestrate per-round bets today; research.)
- **Visibility**: When a strategy-backed run is active, operator-facing instance summary shows a **non-null strategy identity** matching the session choice. (baseline: **`strategy: null` always**—spec **019** / **024**.)
- **Traceability**: Product changes for this problem cite a Spec Kit feature trace before merge. (baseline: in-round play explicitly **out of scope** in **007** / **024**.)
- **Default CI**: At least one automated scenario on the loopback Aviator stand-in proves **condition → bet** without live casino hosts. (baseline: stand-in proves auto-cashout setup only—**024**.)
- **Corroborated demand**: [NEEDS CLARIFICATION: second operator or production usage signal beyond this intake] (baseline: **single stated request**—research.)

## Cost of Inaction

Operators keep **manually** timing bets or maintain **private** browser scripts and agents outside Supervisor. The product stays a **setup-and-observe** tool: entry, auto cash-out configuration, scores, screenshots—but not **programmed wait-and-bet discipline**. The **`strategy` placeholder** on instance info stays unused, and the gap between “explore strategies” motivation (prior assessment) and delivered CLI scope remains. Competitive or scam **third-party** automation fills the void without repo governance, testing, or operator-visible naming.

## Clarifications (2026-12-03, problem Q&A)

| Topic | Answer |
|-------|--------|
| **v1 rule language** | Round **history** conditions; **wait N rounds** without history; access the **newest score** (the **last crash multiplier** Aviator reported for the most recent completed round) |
| **Pane drift** | Periodically **re-verify** pane matches session setup (automatic mode, auto cash-out on, multiplier per `auto_cashout`) |
| **Where evaluation runs** | **Inside the Supervisor worker** for the instance |
| **Terms / RG** | **Operator responsibility** documented; no extra CLI gates beyond normal use |
| **Missed betting window** | **Stop the instance** (hard failure) |
| **Demand** | **This intake is sufficient for now** — no second operator signal in repo yet |

## Open Questions

- [NEEDS CLARIFICATION: how often and with what budget pane re-verification runs without fighting capture/scores]
- [NEEDS CLARIFICATION: formal limits on v1 (max N for wait-rounds, which comparison operators on multipliers)]
- [NEEDS CLARIFICATION: whether v1 also needs older history entries (e.g. “last 3 scores &lt; 2.00×”) beyond the newest score alone]