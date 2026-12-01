package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/behaviorengineering/perplexity-browser/internal/config"
)

func TestEnsureBrowserUsesInjectedPlaywrightStart(t *testing.T) {
	t.Parallel()
	called := false
	mgr := New(Options{
		Config: config.Config{UserDataDir: t.TempDir(), ExportDir: t.TempDir()},
		Log:    testLogger(),
		Now:    testNow(),
		StartPlaywright: func() (*playwright.Playwright, error) {
			called = true
			return nil, errors.New("launcher seam")
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := mgr.EnsureBrowser(ctx)
	if err == nil {
		t.Fatal("expected launcher error")
	}
	if !called {
		t.Fatal("StartPlaywright was not called")
	}
	if CodeOf(err) != CodeUnavailable {
		t.Fatalf("code %q err=%v", CodeOf(err), err)
	}
}
