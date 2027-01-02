# Agents

This module is the Perplexity Browser MCP (headed Playwright). Humans read [README.md](README.md).

**Load these skills:**

1. [.agents/skills/perplexity-browser-ops/SKILL.md](.agents/skills/perplexity-browser-ops/SKILL.md) (build / plugin binary)
2. [.agents/skills/perplexity-browser-test/SKILL.md](.agents/skills/perplexity-browser-test/SKILL.md) (go test / in-memory MCP client)
3. [.agents/skills/perplexity-browser-research/SKILL.md](.agents/skills/perplexity-browser-research/SKILL.md) (MCP research workflow)

Install via the **perplexity-browser** plugin ([docs/PLUGIN.md](docs/PLUGIN.md)), or link the skills with [.agents/BOOTSTRAP.md](.agents/BOOTSTRAP.md) when the plugin is unavailable. Resolve:

`go list -m -f '{{.Dir}}' github.com/behaviorengineering/perplexity-browser`

## Where agents find the skills

Skills live in `.agents/skills/`. Cursor and Codex read that folder themselves, and Claude Code finds each skill through a link in `.claude/skills/` that each computer makes for itself. Git doesn't track those links.

## SonarCloud

This repository is scanned by SonarCloud. The SonarCloud organization is `xynova-labs`. The project key is `xynova-labs_perplexity-browser`.

SonarCloud uses Autoscan (automatic analysis) on `main` and on pull requests. The quality gate requires new-code security rating A.

This repository has no `providers/switchyard` submodule, so the Switchyard `sonar.exclusions` entry does not apply.
