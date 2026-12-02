# `.grok` layout (Grok CLI)

This repository uses **native Grok** project config only (no repo-root `AGENTS.md`, no `.cursor/` tree).

| Path | Purpose |
|------|---------|
| `rules/` | Project rules (`*.md`) loaded at session start |
| `skills/` | Slash commands and auto-invokable skills |
| `agents/` | Project subagent definitions (optional; none yet) |
| `hooks/` | Lifecycle hooks (optional; none yet) |
| `config.toml` | Project MCP, plugins, permissions (optional) |

## Spec Kit install

Speckit skills are vendored under `skills/speckit-*` (see `.specify/integrations/cursor-agent.manifest.json` for pinned hashes). Assess and bug extensions add `speckit-assess-*` and `speckit-bug-*`. Scripts and templates live in `.specify/`.

Spec Kit’s `cursor-agent` integration historically installed into `.cursor/skills/`; this repo keeps skills under `.grok/skills/` for Grok CLI. After a Spec Kit upgrade, copy or reconcile new skill files here and refresh the manifest paths.

## Verify

```bash
grok inspect   # rules under .grok/rules/, skills under .grok/skills/
```

Trust the repo once if you add project hooks: `grok --trust` or `/hooks-trust`.