# `.cursor` layout (Cursor IDE + Grok CLI)

Both tools share this directory. Grok reads it when `[compat.cursor]` is on (default in `~/.grok/config.toml`).

| Path | Cursor | Grok CLI |
|------|--------|----------|
| `skills/` | Agent skills | Same paths; slash commands when `user-invocable` (default). Listed in `grok inspect` as `project [cursor]`. |
| `rules/*.mdc` | Project rules | Loaded via Cursor rules compat if present. |
| `commands/` | Slash commands | Same. |
| `agents/` | Subagents | Not loaded natively — symlink definitions under **`.grok/agents/`** (repo has none today). |
| `hooks.json` | `afterFileEdit`, `stop`, … | Add **`PostToolUse`**, **`Stop`**, **`PreToolUse`** matcher groups for Grok, or set `[features] cursor_hook_entries = true` (see Grok user guide *Cursor Hook Compatibility*). |

Repo root **`AGENTS.md`** is the short entry point for Grok project instructions (constitution, workflow, skills, tests).

## Spec Kit install

Speckit skills are vendored under `skills/speckit-*` (see `.specify/integrations/cursor-agent.manifest.json`). Assess and bug extensions add `speckit-assess-*` and `speckit-bug-*` skills. Scripts and templates live in `.specify/`.

## Verify (Grok)

```bash
grok inspect   # Skills, Project Instructions from AGENTS.md, agents if .grok/agents exists
```

Trust the repo once if you add project hooks: `grok --trust` or `/hooks-trust`.