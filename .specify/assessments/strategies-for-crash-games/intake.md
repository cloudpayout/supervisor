# Idea Intake: Strategies for crash games

- **Slug**: strategies-for-crash-games
- **Created**: 2026-12-02
- **Source**: pasted text
- **Type**: new-capability

## Idea (as captured)

> betting strategies exist for crash games like Aviator or Spaceman; for this, I'm planning to create a type of pseudocode that tells the instance when to bet.

## Restated

A kind of pseudocode would tell an instance when to bet on crash games such as Aviator or Spaceman.

## Origin & Context

- **Raised by**: the person who submitted this intake in the current session
- **Trigger**: improve how operators run automated sessions
- **Initial wording (2026-12-02)**: The first paste also mentioned a JSON structure; the submitter clarified (2026-12-03) that JSON is not the proposal — only the pseudocode approach for when to bet.

## Clarifications (2026-12-03)

Answers from intake Q&A; downstream assess/spec stages may still refine details.

| Topic | Answer |
|-------|--------|
| **Games in scope** | Aviator first, then Spaceman when supported, and other crash catalog games over time |
| **What the program controls** | Whether to bet each round; auto cash-out must be turned on for the session (strategy works alongside autocashout) |
| **“The instance”** | The running Supervisor worker / browser for one `supervisor start` id |
| **How strategy is supplied** | Repo-bundled named strategies; the session picks one by name |
| **Pseudocode meaning** | Declarative rules (conditions + actions), not general-purpose code |
| **Operator visibility** | Operator-visible (e.g. `session info` should reflect the active strategy) |
| **Authoring & storage** | Maintainers ship examples/templates in the repo; operators select a bundled name per session |

## First-Glance Unknowns

- [NEEDS CLARIFICATION: exact syntax and semantics of the declarative pseudocode]
- [NEEDS CLARIFICATION: how session picks a bundled strategy name — session file field, start flag, or other]
- [NEEDS CLARIFICATION: interaction between “whether to bet” rules and existing autocashout prefs (024 / session auto cash-out)]
- [NEEDS CLARIFICATION: minimum viable game order — Aviator-only ship vs multi-game from day one]