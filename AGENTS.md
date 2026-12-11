# Cloudpayout Supervisor

Official Go CLI for casino-game automations (Aviator, Spaceman, Dino, etc.) via isolated **chromedp** browser instances. Operators use `start`, `status`, and `stop` only.

## Spec Kit and governance

- **Constitution:** `.specify/memory/constitution.md` (v1.4.0 — spec-before-code, bug loop, CLI-only operator surface, fast default tests).
- **Which command to run:** `.specify/memory/workflow.md` (feature vs follow-up vs bug vs assess vs docs-only).
- **Feature specs:** `specs/<NNN>-<slug>/` with `spec.md`, `plan.md`, `tasks.md`. Follow-ups edit the same stem; defects use **one** `.specify/bugs/<slug>/` loop, not new numbered specs.
- **Assessments:** `.specify/assessments/<slug>/` when an idea might be killed before specify.

Product behavior that operators can observe MUST trace to a spec scenario, task id, or bug slug before merge.

## Project skills (Antigravity CLI)

Project skills live under `.agents/skills/` and are discovered automatically by Antigravity CLI (`agy`).

| Skill | Skill directory |
|-------|-----------------|
| `speckit-specify` … `speckit-implement`, `speckit-converge` | `.agents/skills/speckit-*` (bundled Spec Kit) |
| `speckit-assess-intake` … `speckit-assess-decide` | `.agents/skills/speckit-assess-*` (assess extension) |
| `speckit-bug-assess`, `speckit-bug-fix`, `speckit-bug-test` | `.agents/skills/speckit-bug-*` (bug extension) |
| `casino-support` | `.agents/skills/casino-support/` |
| `aviator-oopif` | `.agents/skills/aviator-oopif/` (live Spribe OOPIF: entry, scores, auto-cashout CDP) |

Extension hook commands in skills use hyphens: `speckit.git.commit` → `/speckit-git-commit`. Invoke nested skills the way your session exposes them.

See `.agents/README.md` for Antigravity layout, optional hooks/MCP configs, and Spec Kit install paths.

## Development and tests

- Module: `github.com/cloudpayout/supervisor` (Go version in `go.mod`).
- Default verification uses the fast suite (`go test ./...`), which excludes browser-launching tests (`//go:build slow`). Run browser integration tests explicitly with `go test -tags slow -timeout 45m ./tests/integration/`.
- Default headless runs need repo **`bin/chrome-headless-shell`**: `./scripts/fetch-chrome-headless-shell.sh` (see `specs/013-optimizing-browsers/quickstart.md`).
- Default `go test` must not hit live casino hosts; integration tests use local stand-ins and isolated `XDG_*` dirs.
- Do not commit session files, live screenshots, or runtime secrets.

## Git

- Conventional commits with scopes (`feat(cli):`, `docs(specs):`, `fix(test):`, etc.).
- Do not commit or push unless the user asks; do not force-push or skip hooks.
