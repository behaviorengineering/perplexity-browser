package mcptools_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/mxschmitt/playwright-go"

	"github.com/behaviorengineering/perplexity-browser/internal/config"
	"github.com/behaviorengineering/perplexity-browser/internal/mcptools"
	"github.com/behaviorengineering/perplexity-browser/internal/session"
)

func TestMCPClientDiagnoseWithoutBrowser(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cs, stop := startMCPClient(t, ctx, nil)
	defer stop()

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "perplexity_session",
		Arguments: map[string]any{
			"action":     "diagnose",
			"session_id": "mcp-client-test",
		},
	})
	if err != nil {
		t.Fatalf("CallTool diagnose: %v", err)
	}
	body := toolText(t, res)
	var out struct {
		Status         string   `json:"status"`
		Navigated      bool     `json:"navigated"`
		BrowserOpen    bool     `json:"browser_open"`
		Version        string   `json:"version"`
		ComposeVisible int      `json:"compose_visible"`
		Hints          []string `json:"hints"`
		Message        string   `json:"message"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode diagnose JSON: %v\n%s", err, body)
	}
	if out.Status != "ok" {
		t.Fatalf("status %q message %q body %s", out.Status, out.Message, body)
	}
	if out.Navigated {
		t.Fatal("diagnose navigated")
	}
	if out.BrowserOpen {
		t.Fatal("browser_open true with no page")
	}
	if out.Version != "test" {
		t.Fatalf("version %q want test", out.Version)
	}
	if !containsHint(out.Hints, "browser is not attached; diagnose does not launch Chrome or navigate") {
		t.Fatalf("missing no-browser hint: %v", out.Hints)
	}
	if !containsHint(out.Hints, "this report cannot see Cursor MCP Connection closed or a SIGKILL of the binary") {
		t.Fatalf("missing outside-process hint: %v", out.Hints)
	}
}

func TestMCPClientDiagnoseDoesNotNavigate(t *testing.T) {
	page, stopBrowser := startChromiumPage(t)
	defer stopBrowser()

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	fixtureDir := filepath.Join(filepath.Dir(thisFile), "..", "perplexity", "testdata")
	srv := httptest.NewServer(http.FileServer(http.Dir(fixtureDir)))
	defer srv.Close()

	fixtureURL := srv.URL + "/compose-home.html"
	if _, err := page.Goto(fixtureURL, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   playwright.Float(30_000),
	}); err != nil {
		t.Fatalf("goto fixture: %v", err)
	}
	before := page.URL()

	mgr := newTestManager(t)
	mgr.AttachPageForTest(page)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cs, stop := startMCPClient(t, ctx, mgr)
	defer stop()

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "perplexity_session",
		Arguments: map[string]any{
			"action":     "diagnose",
			"session_id": "mcp-client-test",
		},
	})
	if err != nil {
		t.Fatalf("CallTool diagnose: %v", err)
	}
	body := toolText(t, res)
	var out struct {
		Status         string   `json:"status"`
		Navigated      bool     `json:"navigated"`
		BrowserOpen    bool     `json:"browser_open"`
		ComposeVisible int      `json:"compose_visible"`
		WouldIdle      bool     `json:"would_idle"`
		WouldGoto      bool     `json:"would_goto"`
		URL            string   `json:"url"`
		LoggedIn       bool     `json:"logged_in"`
		Message        string   `json:"message"`
		Hints          []string `json:"hints"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode diagnose JSON: %v\n%s", err, body)
	}
	if out.Status != "ok" {
		t.Fatalf("status %q message %q body %s", out.Status, out.Message, body)
	}
	if out.Navigated {
		t.Fatal("diagnose navigated")
	}
	if !out.BrowserOpen {
		t.Fatal("browser_open false with attached page")
	}
	if out.ComposeVisible < 1 {
		t.Fatalf("compose_visible %d", out.ComposeVisible)
	}
	if out.WouldIdle {
		t.Fatal("localhost fixture should not be idle home")
	}
	if !out.WouldGoto {
		t.Fatal("localhost fixture should would_goto")
	}
	after := page.URL()
	if after != before {
		t.Fatalf("URL changed %q -> %q", before, after)
	}
	if !strings.Contains(after, "compose-home.html") {
		t.Fatalf("URL %q left the fixture", after)
	}
	if !containsHint(out.Hints, "compose is visible but Search would Goto or Reload this tab") {
		t.Fatalf("missing would-home hint: %v", out.Hints)
	}
}

func containsHint(hints []string, want string) bool {
	for _, h := range hints {
		if h == want {
			return true
		}
	}
	return false
}

func TestMCPClientListsExportTool(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cs, stop := startMCPClient(t, ctx, nil)
	defer stop()

	listed, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var saw bool
	for _, tool := range listed.Tools {
		if tool != nil && tool.Name == "perplexity_export" {
			saw = true
			break
		}
	}
	if !saw {
		t.Fatal("perplexity_export missing from MCP tool list")
	}
}

func TestMCPClientExportSavesMarkdown(t *testing.T) {
	page, stopBrowser := startChromiumPage(t)
	defer stopBrowser()

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	fixtureDir := filepath.Join(filepath.Dir(thisFile), "..", "perplexity", "testdata")
	srv := httptest.NewServer(http.FileServer(http.Dir(fixtureDir)))
	defer srv.Close()

	if _, err := page.Goto(srv.URL+"/export-more-menu.html", playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   playwright.Float(30_000),
	}); err != nil {
		t.Fatalf("goto fixture: %v", err)
	}

	mgr := newTestManager(t)
	mgr.AttachPageForTest(page)

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cs, stop := startMCPClient(t, ctx, mgr)
	defer stop()

	saveDir := t.TempDir()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "perplexity_export",
		Arguments: map[string]any{
			"session_id": "mcp-client-test",
			"thread_id":  "thr_mcp",
			"format":     "markdown",
			"save_dir":   saveDir,
		},
	})
	if err != nil {
		t.Fatalf("CallTool perplexity_export: %v", err)
	}
	body := toolText(t, res)
	var out struct {
		Status  string `json:"status"`
		Method  string `json:"method"`
		Path    string `json:"path"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode export JSON: %v\n%s", err, body)
	}
	if out.Status != "ok" {
		t.Fatalf("status %q message %q body %s", out.Status, out.Message, body)
	}
	if out.Method != "ui_export" {
		t.Fatalf("method %q want ui_export (got scrape or other)", out.Method)
	}
	if out.Path == "" {
		t.Fatal("empty export path")
	}
	raw, err := os.ReadFile(out.Path)
	if err != nil {
		t.Fatalf("read %s: %v", out.Path, err)
	}
	if !strings.Contains(string(raw), "fixture prompt") {
		t.Fatalf("file missing fixture text:\n%s", raw)
	}
}

func startMCPClient(t *testing.T, ctx context.Context, mgr *session.Manager) (*mcp.ClientSession, func()) {
	t.Helper()
	if mgr == nil {
		mgr = newTestManager(t)
	}
	mgr.SetVersion("test")
	server := mcp.NewServer(&mcp.Implementation{Name: "perplexity-browser", Version: "test"}, nil)
	mcptools.Register(server, mgr, slog.Default())
	t1, t2 := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("server.Connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		_ = ss.Close()
		t.Fatalf("client.Connect: %v", err)
	}
	return cs, func() {
		_ = cs.Close()
		_ = ss.Close()
		_ = mgr.CloseBrowser()
	}
}

func newTestManager(t *testing.T) *session.Manager {
	t.Helper()
	return session.New(session.Options{
		Config: testConfig(t),
		Log:    slog.Default(),
		Now:    time.Now,
	})
}

func testConfig(t *testing.T) config.Config {
	t.Helper()
	dir := t.TempDir()
	return config.Config{
		UserDataDir:      filepath.Join(dir, "profile"),
		ExportDir:        filepath.Join(dir, "exports"),
		SessionsDir:      filepath.Join(dir, "sessions"),
		SessionID:        "test",
		BaseURL:          "https://www.perplexity.ai",
		Headless:         true,
		DefaultTimeoutMS: 30_000,
		SearchTimeoutMS:  30_000,
		PollMS:           800,
		PollFastMS:       350,
		StablePolls:      2,
		AnswerMaxChars:   8000,
	}
}

func toolText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if res == nil || len(res.Content) == 0 {
		t.Fatal("empty tool result")
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content type %T", res.Content[0])
	}
	return text.Text
}

func startChromiumPage(t *testing.T) (playwright.Page, func()) {
	t.Helper()
	pw, err := playwright.Run()
	if err != nil {
		t.Skipf("playwright: %v", err)
	}
	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
	})
	if err != nil {
		_ = pw.Stop()
		t.Skipf("chromium: %v", err)
	}
	bctx, err := browser.NewContext(playwright.BrowserNewContextOptions{
		AcceptDownloads: playwright.Bool(true),
	})
	if err != nil {
		_ = browser.Close()
		_ = pw.Stop()
		t.Fatalf("browser context: %v", err)
	}
	page, err := bctx.NewPage()
	if err != nil {
		_ = bctx.Close()
		_ = browser.Close()
		_ = pw.Stop()
		t.Fatalf("new page: %v", err)
	}
	return page, func() {
		_ = bctx.Close()
		_ = browser.Close()
		_ = pw.Stop()
	}
}
