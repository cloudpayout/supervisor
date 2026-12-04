# Cloudpayout Supervisor Constitution

## Core Principles

### I. Spec Before Implementation

Product behavior that operators can observe MUST have a Spec Kit trace
before the change merges.

- **New operator-visible behavior** (a new command, casino, game, protocol,
  or session lifecycle) MUST be specified, planned, and tasked in a Spec Kit
  feature directory before implementation starts, then implemented from that
  task list.
- **A follow-up that stays inside an existing feature** MUST update that
  feature's spec and tasks, and the plan if design changes. It MUST NOT open
  a new numbered feature directory.
- **A defect, test failure, CI break, or operator-visible bug** MUST use
  the bug extension on **one** slug. It MUST NOT open a new feature spec.
  It MUST NOT open a second bug directory for the same problem. Loop
  assess → fix → test on that slug until verification records `verified`.
  A new feature spec is allowed only when the fix is new operator-visible
  behavior that no existing spec covers.
- **Non-product edits** (docs, comments, skills, constitution, and CI
  plumbing that does not change operator behavior) have no spec requirement.

Code that lands MUST cite the spec scenario, task, or bug slug it satisfies.
A product behavior change with no spec or bug trace MUST NOT merge.

Rationale: Specs remain the source of truth for what Supervisor does. The
full cycle is for new behavior, not for every diff.

### II. CLI as the Operator Interface

Supervisor MUST be operated through its command-line interface. Starting
automations, observing their statuses, and stopping them MUST be possible from that
CLI. No other interface is the supported operator surface.

Rationale: Cloudpayout Supervisor is the official CLI for running game
automations.

### III. Multiple Browser Instances

Supervisor MUST run an isolated browser instance using `chromedp` to ensure 
isolation, privacy and monitoring about the resources being in real-time.

Rationale: Supervisor monitor automations which contains credentials and
it has to monitor the resources being expent in real-time.

### IV. Supervisor Owns the Run

Supervisor MUST start, monitor, and stop each automation run. 
Automations (sessions) MUST live in automation scripts, not in Supervisor's process
control. When Supervisor stops a run, script control of the session MUST end
with it.

Rationale: Supervisor is the monitor and lifecycle owner. Scripts control the
session only for the life of a run Supervisor started.

### V. Named Casinos and Games Only

Supervisor MUST start automations only for casinos and games it explicitly supports.
A casino MAY be explicitly supported before any of its games can be run. Each casino
identifier and each game identifier MUST be one or more lowercase ASCII letters (`a-z`).
Digits, punctuation, and uppercase letters MUST NOT appear in an identifier. A host or
a URL MUST NOT be used as an identifier.

Rationale: The product runs automations on registered games from casinos. Supporting a
casino does not require one of its games to be runnable in the same change. Running a
game remains its own explicit decision. One lowercase spelling makes the registered name
unambiguous. `onewin` is an identifier. `1win.com` is a URL.

## Technical Constraints

- The module path MUST remain `github.com/cloudpayout/supervisor`.
- Implementation language MUST be Go. The Go version MUST match `go.mod`
  (Go 1.27.1 at ratification) unless a spec amends it.
- Browser control MUST use chromedp.
- Feature directories MUST use sequential numbering, and the Spec Kit
  integration MUST remain cursor-agent, as set in `.specify/init-options.json`,
  unless a constitution amendment changes that.
- Credentials, session cookies, and other secrets MUST be supplied at runtime.
  They MUST NOT be committed to the repository.

## Delivery Workflow

Command choice MUST follow `.specify/memory/workflow.md`.

- **Feature** (new operator-visible behavior) MUST follow Spec Kit in order:
  specify, plan, tasks, then implement.
- **Uncertain idea**: the assess pipeline is opt-in. It MUST be used only
  when the idea might be killed or still needs evidence. A go verdict hands
  off to specify. Assess MUST NOT run for a change already decided.
- **Bug**: work MUST use the bug extension under one
  `.specify/bugs/<slug>/` directory and MUST follow the Bug loop in
  `.specify/memory/workflow.md`. Assess once (or append a `## Loop`
  section). Then fix and test. If verification is not `verified`, append
  evidence to the same files and fix again. A numbered suffix (`-2`,
  `-3`) or a new feature spec MUST NOT be created to continue the work.
- **Clarify** MUST run when the spec still contains `[NEEDS CLARIFICATION]`.
  It MUST NOT run as a default step otherwise.
- **Checklist** MUST run only when a review needs a feature-specific checklist.
- **Analyze** MUST run only when spec, plan, and tasks may be inconsistent.
- **Converge** MUST run only after implement when remaining gaps are
  suspected. It MUST NOT be a default closing step.
- A plan MUST NOT add `research.md` when there are no alternatives or
  unresolved unknowns (fold the choice into Technical Context).
- A plan MUST NOT add `data-model.md` when no entities or registry fields
  change.
- `contracts/` MUST contain only new or changed operator, socket, or binding
  interfaces, preferably one file per interface.
- A plan MUST NOT add `quickstart.md` when default tests already prove the
  feature.
- A review MUST block a change that violates a MUST principle in this
  constitution. The spec, plan, tasks, or bug report MUST change to comply.
  The principle MUST NOT be reinterpreted to fit the change.
- Automated tests MUST cover CLI start, status, and stop, and the session
  lifecycle those commands control, before that behavior is complete.
- Default tests MUST run without a live casino site. A check that drives a
  real game MUST be marked external and MUST NOT gate the default test run.
- **Default verification for agents, pre-commit, and CI MUST use a fast test
  run that does not launch browsers.** The ordinary command is `go test ./...`
  (or the repository’s equivalent default-checks invocation). Integration
  tests that start Chrome, chromedp, or the bundled headless shell MUST NOT
  run in that default selection. Those tests MUST be excluded with the
  `slow` build tag (for example `//go:build slow` on their files) or an
  equivalent mechanism documented in the repo.
- Agents and operators performing routine verification (implement, bug-test,
  converge, local sanity checks) MUST run the default fast suite first and
  MUST treat it as the performance gate. They MUST NOT substitute a full
  browser integration run when the task only requires default verification.
- When browser integration coverage is required before merge, it MUST be run
  explicitly—for example `go test -tags slow -timeout 45m ./tests/integration/`
  or the documented slow-suite command—with Chrome and
  `bin/chrome-headless-shell` available. That run MUST NOT be implied by
  `go test ./...` alone.

## Governance

This constitution supersedes informal practice, README wording, and examples
left in Spec Kit templates. Templates are read at runtime and MUST NOT be
edited to carry principle changes. Runtime command choice lives in
`.specify/memory/workflow.md` and MUST stay consistent with this Delivery
Workflow.

Amendments MUST be made in `.specify/memory/constitution.md` and MUST bump
**Version** using semantic versioning:

- MAJOR: a principle is removed or redefined so existing specs no longer comply.
- MINOR: a principle or section is added, or guidance is materially expanded.
- PATCH: wording is clarified without changing an obligation.

Each amendment MUST set **Last Amended** to the amendment date in
`YYYY-MM-DD`. **Ratified** stays the original adoption date. The Sync Impact
Report at the top of the file is review scratch and MUST be removed before the
amendment is committed.

Plans, tasks, and reviews MUST check compliance with this constitution. A MUST
violation is a blocking defect. Extra complexity beyond these principles MUST
be justified in the feature plan.

**Version**: 1.4.0 | **Ratified**: 2026-10-29 | **Last Amended**: 2026-12-03
