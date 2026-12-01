package perplexity_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/behaviorengineering/perplexity-browser/internal/perplexity"
)

func TestTryUIExportMarkdownSavesFile(t *testing.T) {
	page, stop := startChromiumPage(t)
	defer stop()

	srv := httptest.NewServer(http.FileServer(http.Dir("testdata")))
	defer srv.Close()

	if _, err := page.Goto(srv.URL+"/export-more-menu.html", playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   playwright.Float(30_000),
	}); err != nil {
		t.Fatalf("goto fixture: %v", err)
	}

	dir := t.TempDir()
	path, err := perplexity.TryUIExportMarkdown(page, dir, "thr_fixture")
	if err != nil {
		t.Fatalf("TryUIExportMarkdown: %v", err)
	}
	if path == "" {
		t.Fatal("empty export path")
	}
	if !strings.HasPrefix(path, dir) && !strings.HasPrefix(path, filepath.Clean(dir)) {
		absDir, _ := filepath.Abs(dir)
		if !strings.HasPrefix(path, absDir) {
			t.Fatalf("path %q is not under %q", path, dir)
		}
	}
	if !strings.HasSuffix(path, ".md") {
		t.Fatalf("expected .md, got %s", path)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read export: %v", err)
	}
	if !strings.Contains(string(body), "fixture prompt") {
		t.Fatalf("export body missing fixture text:\n%s", body)
	}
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
	ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{
		AcceptDownloads: playwright.Bool(true),
	})
	if err != nil {
		_ = browser.Close()
		_ = pw.Stop()
		t.Fatalf("browser context: %v", err)
	}
	page, err := ctx.NewPage()
	if err != nil {
		_ = ctx.Close()
		_ = browser.Close()
		_ = pw.Stop()
		t.Fatalf("new page: %v", err)
	}
	return page, func() {
		_ = ctx.Close()
		_ = browser.Close()
		_ = pw.Stop()
	}
}
