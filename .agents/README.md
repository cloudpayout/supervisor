# `.agents` layout (Antigravity CLI)

This repository uses **Antigravity CLI (`agy`)** project customizations: repo-root `AGENTS.md` for always-on project rules and `.agents/` for skills and optional configs.

| Path | Purpose |
|------|---------|
| `../AGENTS.md` | Always-on project rules loaded at session start (portable across agent tools) |
| `skills/` | Project skills (`<name>/SKILL.md`), auto-discovered with progressive disclosure |
| `rules/` | Additional modular rules (`*.md`, optional; none yet) |
| `hooks.json` | Lifecycle hooks (optional; none yet) |
| `mcp_config.json` | Project MCP servers (optional; none yet) |
| `plugins/` | Bundled plugins (`<name>/plugin.json`, optional; none yet) |

## Spec Kit install

Spec Kit skills are vendored under `.agents/skills/speckit-*` (see `.specify/integrations/cursor-agent.manifest.json` for pinned hashes). Assess and bug extensions add `speckit-assess-*` and `speckit-bug-*`. Scripts and templates live in `.specify/`.

Spec Kit's `cursor-agent` integration historically installed into `.cursor/skills/`; this repo keeps skills under `.agents/skills/` for Antigravity CLI. After a Spec Kit upgrade, copy or reconcile new skill files here and refresh the manifest paths.

## Verify

Start a new `agy` session at the repository root and confirm that `AGENTS.md` and the skills under `.agents/skills/` are available.
