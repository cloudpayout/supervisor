# Cloudpayout Supervisor

Official Go CLI for casino-game automations (Aviator, Spaceman, Dino, etc.) via isolated **chromedp** browser instances. Operators use `start`, `status`, and `stop` only.

## Spec Kit and governance

- **Constitution:** `.specify/memory/constitution.md` (v1.3.0 — spec-before-code, bug loop, CLI-only operator surface).
- **Which command to run:** `.specify/memory/workflow.md` (feature vs follow-up vs bug vs assess vs docs-only).
- **Feature specs:** `specs/<NNN>-<slug>/` with `spec.md`, `plan.md`, `tasks.md`. Follow-ups edit the same stem; defects use **one** `.specify/bugs/<slug>/` loop, not new numbered specs.
- **Assessments:** `.specify/assessments/<slug>/` when an idea might be killed before specify.

Product behavior that operators can observe MUST trace to a spec scenario, task id, or bug slug before merge.

## Project skills (Grok CLI)

Slash commands live under `.grok/skills/` (native Grok project skills — `grok inspect` lists them as `project`, not Cursor compat).

| Slash | Skill directory |
|-------|-----------------|
| `/speckit-specify` … `/speckit-implement`, `/speckit-converge` | `speckit-*` (bundled Spec Kit) |
| `/speckit-assess-intake` … `/speckit-assess-decide` | assess extension skills |
| `/speckit-bug-assess`, `/speckit-bug-fix`, `/speckit-bug-test` | bug extension skills |
| `/casino-support` | `casino-support/` |
| `/aviator-oopif-scores-read` | `aviator-oopif-scores-read/` (slash-only; `disable-model-invocation`) |

Extension hook commands in skills use hyphens: `speckit.git.commit` → `/speckit-git-commit`. Invoke nested skills the way your session exposes them (`/speckit-...` or `/skill:speckit-...`).

See `.grok/README.md` for agents, hooks, and Spec Kit install paths.

## Development and tests

- Module: `github.com/cloudpayout/supervisor` (Go version in `go.mod`).
- Default headless runs need repo **`bin/chrome-headless-shell`**: `./scripts/fetch-chrome-headless-shell.sh` (see `specs/013-optimizing-browsers/quickstart.md`).
- Default `go test` must not hit live casino hosts; integration tests use local stand-ins and isolated `XDG_*` dirs.
- Do not commit session files, live screenshots, or runtime secrets.

## Git

- Conventional commits with scopes (`feat(cli):`, `docs(specs):`, `fix(test):`, etc.).
- Do not commit or push unless the user asks; do not force-push or skip hooks.
- When the user asks for commits from **Grok CLI**, add  
  `Co-Authored-By: Grok 4.7 <noreply@x.ai>`  
  (adjust version if known).