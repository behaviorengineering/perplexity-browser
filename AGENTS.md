# Agents

This module is the Perplexity Browser MCP (headed Playwright). Humans read [README.md](README.md).

**Load these skills:**

1. [ai-copilots/skills/perplexity-browser-ops/SKILL.md](ai-copilots/skills/perplexity-browser-ops/SKILL.md) (build / plugin binary)
2. [ai-copilots/skills/perplexity-browser-test/SKILL.md](ai-copilots/skills/perplexity-browser-test/SKILL.md) (go test / in-memory MCP client)
3. [ai-copilots/skills/perplexity-browser-research/SKILL.md](ai-copilots/skills/perplexity-browser-research/SKILL.md) (MCP research workflow)

Install via the **perplexity-browser** plugin ([docs/PLUGIN.md](docs/PLUGIN.md)), or wire with [ai-copilots/BOOTSTRAP.md](ai-copilots/BOOTSTRAP.md) when the plugin is unavailable. Resolve:

`go list -m -f '{{.Dir}}' github.com/behaviorengineering/perplexity-browser`

## Wire host discovery

Read skills by path under `ai-copilots/skills/` even when IDE links are missing.

IF `.cursor/skills/perplexity-browser-ops/SKILL.md` (Cursor) or `.github/skills/perplexity-browser-ops/SKILL.md` (Copilot Chat) is missing: execute [ai-copilots/BOOTSTRAP.md](ai-copilots/BOOTSTRAP.md) in wire mode, then continue.

## SonarCloud

This repository is scanned by SonarCloud. The SonarCloud organization is `behaviorengineering`. The project key is `behaviorengineering_perplexity-browser`.

SonarCloud uses Autoscan (automatic analysis) on `main` and on pull requests. The quality gate requires new-code security rating A.

This repository has no `providers/switchyard` submodule, so the Switchyard `sonar.exclusions` entry does not apply.
