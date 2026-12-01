# BOOTSTRAP — perplexity-browser ai-copilots

**Preferred:** install the **perplexity-browser** Cursor or Claude plugin ([docs/PLUGIN.md](../docs/PLUGIN.md)). Skills load from `ai-copilots/skills/` without copying files.

**Fallback:** wire-only soft links when the plugin is not available (Copilot, Codex, clones without marketplace).

**Module path:** `github.com/behaviorengineering/perplexity-browser`

```bash
MOD="$(go list -m -f '{{.Dir}}' github.com/behaviorengineering/perplexity-browser)"
mkdir -p .cursor/skills
ln -snf "$MOD/ai-copilots/skills/perplexity-browser-ops" .cursor/skills/perplexity-browser-ops
ln -snf "$MOD/ai-copilots/skills/perplexity-browser-test" .cursor/skills/perplexity-browser-test
ln -snf "$MOD/ai-copilots/skills/perplexity-browser-research" .cursor/skills/perplexity-browser-research
```

Host overlays stay under `.cursor/perplexity/` (not inside the skill symlink).

```bash
test -f .cursor/skills/perplexity-browser-ops/SKILL.md
test -f .cursor/skills/perplexity-browser-test/SKILL.md
test -f .cursor/skills/perplexity-browser-research/SKILL.md
```
