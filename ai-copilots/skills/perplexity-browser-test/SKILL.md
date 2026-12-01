---
name: perplexity-browser-test
description: >-
  Diagnose and regression-test Perplexity Browser MCP (Search, export markdown
  download, login, home navigation) with go test and an in-memory MCP client.
  Use when Search reloads home, export writes the wrong thread or no .md file,
  MCP connection closed, need_login is wrong, or the user asks for MCP tests
  without rebuilding the Cursor plugin.
---

# Perplexity Browser MCP tests

**Module:** `github.com/behaviorengineering/perplexity-browser`

Load this skill when Search, export, or MCP JSON looks wrong. Plugin binary install: skill `perplexity-browser-ops`. Live research tools: skill `perplexity-browser-research`.

## When to load

Load when the task is a failing Search, ⋯ markdown download, stale session URL, false `need_login`, or "test this without restarting MCP."

## Core constraints

**CONSTRAINT:** MUST verify Search and export with `go test` in this module before any headed Cursor MCP call.

- MUST: run the in-memory MCP client and fixture tests named below
- MUST NOT: ask the human to toggle the Cursor plugin to prove a fix
- MUST NOT: treat a live `perplexity_export` / `perplexity_research` call as the test suite

Enforcement: this turn's command log includes `go test ./internal/mcptools/ ./internal/perplexity/ ./internal/session/` (or a tighter package list that still includes the failing test)
Violation: STOP, run `go test`, then continue

CORRECT:
```bash
go test ./internal/mcptools/ ./internal/perplexity/ ./internal/session/
```

PROHIBITED:
```text
Rebuild plugin bin, ask the human to restart MCP, then call perplexity_export
```

**CONSTRAINT:** MUST drive MCP tools through `mcp.NewInMemoryTransports` plus `mcptools.Register`, not through Cursor's plugin process.

- MUST: use `TestMCPClientExportSavesMarkdown` / `TestMCPClientListsExportTool` / `TestMCPClientDiagnoseWithoutBrowser` as the client pattern
- MUST NOT: `cp` a workspace binary into `~/.cursor/plugins/local/perplexity-browser/bin` to "run the tests"

Enforcement: new MCP-tool tests live under `internal/mcptools/` and call `CallTool`; grep the diff for `NewInMemoryTransports`
Violation: STOP, move the check into `internal/mcptools`, re-run `go test`

CORRECT:
```go
t1, t2 := mcp.NewInMemoryTransports()
mcptools.Register(server, mgr, log)
cs, err := client.Connect(ctx, t2, nil)
_, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "perplexity_export", Arguments: args})
```

PROHIBITED:
```text
GetDynamicTools on plugin-perplexity-browser, then CallTool, as the only proof
```

**CONSTRAINT:** MUST pin ⋯ markdown download to a local HTML fixture, not live perplexity.ai.

- MUST: serve `internal/perplexity/testdata/export-more-menu.html` and assert a `.md` file with fixture text
- MUST: fail the test when `method` is `scrape` for that fixture
- MUST NOT: require a signed-in Perplexity tab for `go test`

Enforcement: `TestTryUIExportMarkdownSavesFile` and `TestMCPClientExportSavesMarkdown` exist and pass locally when Chromium is installed
Violation: STOP, add or fix the fixture test, re-run

CORRECT:
```text
httptest FileServer testdata/export-more-menu.html
TryUIExportMarkdown or CallTool perplexity_export
status ok, method ui_export, body contains "fixture prompt"
```

PROHIBITED:
```text
make smoke-export against whatever thread is open in Chrome, then call that CI
```

**CONSTRAINT:** MUST skip Playwright tests when Chromium is missing; MUST NOT fail CI solely because the plugin Chrome is down.

- MUST: `t.Skip` on `playwright.Run` / `Chromium.Launch` errors
- MUST NOT: skip the in-memory `ListTools` test (no browser)

Enforcement: grep new tests for `t.Skipf("playwright` or `t.Skipf("chromium`
Violation: STOP, add skip on launch error, keep ListTools always-on

CORRECT:
```go
if err != nil {
    t.Skipf("chromium: %v", err)
}
```

PROHIBITED:
```go
t.Fatalf("chromium: %v", err) // breaks go test ./... without Playwright browsers
```

## Which check to run

Before choosing a test or a live MCP call, complete this gate in working memory:

```text
Candidate: [Search | export download | login | plugin Connection closed | diagnose]
Needs headed Cursor MCP: YES: [quote the user asking to drive the live tab] / NO
Decision: go test | live MCP after ops binary install | both
```

IF NO → MUST run `go test` only.
IF YES → MUST still run `go test` first, then skill `perplexity-browser-ops` for the plugin binary, then one live tool call.

## Steps

1. **Reproduce in tests:** add or run the smallest `go test` that fails the same way (home reload, no `.md`, stale `/search/` URL, `need_login` with compose visible). For a live headed tab, `perplexity_session action=diagnose` is inspect-only; it is not a substitute for `go test`.
2. **Fix the code under test:** Search plan, `shouldOpenSavedThread`, `TryUIExportMarkdown`, or login inference.
3. **Re-run:** `go test ./internal/mcptools/ ./internal/perplexity/ ./internal/session/`.
4. **Plugin (optional):** only if the human asked to use Cursor tools, load `perplexity-browser-ops`.

## Pre-completion checklist

- [ ] **go test ran:** Search/export change has a failing-then-passing test
      Method: command log shows `go test` on mcptools, perplexity, or session
      Pass: tests listed, exit 0
      Fail: STOP, run tests
- [ ] **No plugin-as-test:** this turn did not use plugin restart as the verifier
      Method: scan the reply for "restart MCP" used as proof
      Pass: proof is `go test`
      Fail: STOP, run `go test`, drop the restart-as-proof
- [ ] **Fixture download:** ⋯ path asserts a file on disk
      Method: test reads the saved `.md`
      Pass: `os.ReadFile` on `path` / `out.Path`
      Fail: STOP, assert the file
