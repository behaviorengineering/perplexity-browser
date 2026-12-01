package session

import (
	"strings"
	"testing"

	"github.com/behaviorengineering/perplexity-browser/internal/config"
	"github.com/behaviorengineering/perplexity-browser/internal/perplexity"
	"github.com/behaviorengineering/perplexity-browser/internal/result"
)

func TestDiagnoseNilContext(t *testing.T) {
	t.Parallel()
	mgr := New(config.Config{SessionID: "test", UserDataDir: t.TempDir()}, nil)
	out := mgr.Diagnose(nil, "test")
	if out.Status != result.StatusError {
		t.Fatalf("status %q want error", out.Status)
	}
	if !strings.Contains(out.Message, "context is required") {
		t.Fatalf("message %q", out.Message)
	}
	if out.Navigated {
		t.Fatal("navigated must stay false")
	}
}

func TestDiagnoseHints(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		snap diagnoseSnap
		want []string
		skip []string
	}{
		{
			name: "no browser",
			snap: diagnoseSnap{},
			want: []string{hintOutsideProcess, hintNoBrowser, hintBundledChromium},
		},
		{
			name: "compose on home idle",
			snap: diagnoseSnap{
				BrowserOpen:  true,
				URL:          "https://www.perplexity.ai/",
				ComposeCount: 1,
				HomeNav:      perplexity.PlanHomeNavigation("https://www.perplexity.ai/", "", "https://www.perplexity.ai"),
			},
			want: []string{hintOutsideProcess, hintComposeIdle},
			skip: []string{hintComposeWouldHome, hintNoCompose, hintNoBrowser},
		},
		{
			name: "compose off site would home",
			snap: diagnoseSnap{
				BrowserOpen:  true,
				URL:          "https://www.google.com/",
				ComposeCount: 1,
				HomeNav:      perplexity.PlanHomeNavigation("https://www.google.com/", "https://www.google.com", "https://www.perplexity.ai"),
			},
			want: []string{hintComposeWouldHome},
			skip: []string{hintComposeIdle},
		},
		{
			name: "no compose not a sign-in false positive",
			snap: diagnoseSnap{
				BrowserOpen: true,
				URL:         "https://www.perplexity.ai/",
			},
			want: []string{hintNoCompose},
			skip: []string{hintAuth},
		},
		{
			name: "auth path",
			snap: diagnoseSnap{
				BrowserOpen:  true,
				URL:          "https://www.perplexity.ai/login",
				ComposeCount: 1,
			},
			want: []string{hintAuth},
		},
		{
			name: "bot wall",
			snap: diagnoseSnap{
				BrowserOpen: true,
				URL:         "https://www.perplexity.ai/",
				BotWall:     true,
			},
			want: []string{hintBot},
			skip: []string{hintNoCompose},
		},
		{
			name: "visible thread wins over saved",
			snap: diagnoseSnap{
				BrowserOpen: true,
				URL:         "https://www.perplexity.ai/search/ok-thread",
				SavedURL:    "https://www.perplexity.ai/search/november-stale",
			},
			want: []string{hintVisibleThreadWins},
			skip: []string{hintWouldGotoSaved},
		},
		{
			name: "export would goto saved",
			snap: diagnoseSnap{
				BrowserOpen: true,
				URL:         "https://www.perplexity.ai/",
				SavedURL:    "https://www.perplexity.ai/search/saved",
			},
			want: []string{hintWouldGotoSaved},
		},
		{
			name: "last scrape",
			snap: diagnoseSnap{LastExportMethod: exportMethodScrape},
			want: []string{hintLastScrape},
		},
		{
			name: "reset detected",
			snap: diagnoseSnap{ResetDetected: true},
			want: []string{hintReset},
		},
		{
			name: "cdp default profile",
			snap: diagnoseSnap{
				CDPConfigured: true,
				UserDataDir:   "/tmp/.perplexity-browser-mcp/profile",
			},
			want: []string{hintTestingProfile},
			skip: []string{hintBundledChromium},
		},
		{
			name: "cdp profile-chrome",
			snap: diagnoseSnap{
				CDPConfigured: true,
				UserDataDir:   "/tmp/.perplexity-browser-mcp/profile-chrome",
			},
			skip: []string{hintTestingProfile, hintBundledChromium},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := diagnoseHints(tc.snap)
			for _, w := range tc.want {
				if !containsHint(got, w) {
					t.Fatalf("missing %q in %v", w, got)
				}
			}
			for _, s := range tc.skip {
				if containsHint(got, s) {
					t.Fatalf("unexpected %q in %v", s, got)
				}
			}
		})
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
