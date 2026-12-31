---
name: perplexity-browser-ops
description: >-
  Build, smoke, and install the Perplexity Browser MCP binary, including the
  Cursor plugin clone under ~/.cursor/plugins/local/perplexity-browser. Use when
  installing Chromium, make build, plugin Connection closed, MCP error -32000,
  SIGKILL 137, or copying bin/perplexity-browser-mcp into the plugin.
---

# Perplexity Browser MCP ops

**Module:** `github.com/behaviorengineering/perplexity-browser`

Regression tests (in-memory MCP client, ⋯ download fixture): skill `perplexity-browser-test`. Research tools: skill `perplexity-browser-research`.

## Commands

MCP clients MUST invoke `perplexity-browser-mcp serve` (bare binary prints agent guide only).

```bash
make bootstrap   # go mod tidy + Playwright Chromium
make build       # bin/perplexity-browser-mcp
make test
make smoke       # session status smoke
make install     # copy binary to GOBIN
make ci          # tidy + gofmt + vet + race + build
```

## Plugin binary

Cursor's plugin MCP runs `scripts/mcp-serve.sh` from the **plugin clone**, which execs that clone's `bin/perplexity-browser-mcp` when the name is not on PATH.

**CONSTRAINT:** MUST resolve which git tree Cursor will exec before writing a plugin binary.

- MUST: compare `realpath` of this workspace with `~/.cursor/plugins/local/perplexity-browser`
- MUST NOT: assume they are the same clone

Enforcement: `realpath` both roots; quote the paths in the gate below
Violation: STOP, resolve trees, then continue

Before the first plugin-bin write, complete this gate in working memory:

```text
Candidate: [workspace root]
Plugin clone: YES: [quote realpath ~/.cursor/plugins/local/perplexity-browser] / NO
Same directory as this workspace: YES: [quote] / NO
Decision: build in this tree | install into plugin bin with new name then mv
```

CORRECT:
```text
workspace /Users/YOU/src/perplexity-browser
plugin    /Users/YOU/.cursor/plugins/local/perplexity-browser
Decision: install into plugin bin with new name then mv
```

PROHIBITED:
```text
make build in the workspace, then tell the human to restart MCP
```

**CONSTRAINT:** MUST NOT copy or overwrite an existing plugin `bin/perplexity-browser-mcp` Mach-O with `cp`.

- MUST: `go build -o <plugin>/bin/<new-name>` from the tree that has the fix, then `mv` onto `perplexity-browser-mcp`
- MUST: run `<plugin>/bin/perplexity-browser-mcp version` after the mv (exit 0)
- MUST NOT: `cp` workspace `bin/` onto the plugin `bin/` path (macOS SIGKILL, MCP error -32000 Connection closed)

Enforcement: the install command is `go build -o .../pb-mcp` then `mv`; `version` prints
Violation: STOP, rebuild under a new filename, `mv`, re-verify `version`

CORRECT:
```bash
GOWORK=off go build -o "$PLUGIN/bin/pb-mcp" ./cmd/perplexity-browser-mcp
"$PLUGIN/bin/pb-mcp" version
mv "$PLUGIN/bin/pb-mcp" "$PLUGIN/bin/perplexity-browser-mcp"
"$PLUGIN/bin/perplexity-browser-mcp" version
```

PROHIBITED:
```bash
cp bin/perplexity-browser-mcp ~/.cursor/plugins/local/perplexity-browser/bin/perplexity-browser-mcp
```

**CONSTRAINT:** MUST tell the human that the running Cursor MCP process still has the old image until they toggle the plugin. MUST NOT call live tools as proof that the new binary loaded.

- MUST: ask them to turn perplexity-browser off and on after a plugin-bin change
- MUST NOT: use plugin restart as the Search/export test (that is skill `perplexity-browser-test`)

Enforcement: reply names the toggle; verification of code is `go test` or `version`
Violation: STOP, run `go test` / `version`, do not claim live tools picked up the file

CORRECT:
```text
Plugin bin version prints. Toggle perplexity-browser off and on. Proof of Search/export is go test.
```

PROHIBITED:
```text
I copied the binary; Search should work now.
```

## Pre-completion checklist

- [ ] **Tree resolved:** plugin clone path quoted
      Method: `realpath` workspace vs plugin
      Pass: both paths in the reply or log
      Fail: STOP, resolve
- [ ] **No cp:** plugin bin was built to a new name then moved, or built inside that clone
      Method: command log has `go build -o` a name other than the live Mach-O, then `mv`
      Pass: `version` exit 0
      Fail: STOP, rebuild under a new name
- [ ] **Tests elsewhere:** Search/export behavior was not proven by plugin restart
      Method: skill `perplexity-browser-test` ran, or no Search/export change
      Pass: `go test` or N/A
      Fail: STOP, run `go test`
