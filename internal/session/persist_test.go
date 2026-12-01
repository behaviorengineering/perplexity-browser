package session

import (
	"path/filepath"
	"testing"

	"github.com/behaviorengineering/perplexity-browser/internal/config"
)

func TestSaveAndLoadThreadStatePerSession(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := config.Config{
		UserDataDir: filepath.Join(dir, "profile"),
		SessionsDir: filepath.Join(dir, "sessions"),
		SessionID:   "default",
	}
	m := New(cfg, nil)
	m.saveThreadState("cr-case", "thr_a", "deep", "https://www.perplexity.ai/search/a", "pack A")
	m.saveThreadState("other", "thr_b", "search", "https://www.perplexity.ai/search/b", "pack B")

	a, ok := m.loadThreadState("cr-case")
	if !ok || a.ThreadID != "thr_a" || a.URL == "" {
		t.Fatalf("cr-case state %+v ok=%v", a, ok)
	}
	b, ok := m.loadThreadState("other")
	if !ok || b.ThreadID != "thr_b" {
		t.Fatalf("other state %+v ok=%v", b, ok)
	}
}

func TestEnsureThreadFromStateHydratesMemory(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := config.Config{
		UserDataDir: filepath.Join(dir, "profile"),
		SessionsDir: filepath.Join(dir, "sessions"),
		SessionID:   "cr-case",
	}
	m1 := New(cfg, nil)
	m1.saveThreadState("cr-case", "thr_hydrate", "search", "https://www.perplexity.ai/search/hydrate", "")

	m2 := New(cfg, nil)
	st := m2.ensureThreadFromState("cr-case")
	if st.ThreadID != "thr_hydrate" || m2.threadID != "thr_hydrate" {
		t.Fatalf("got %+v threadID=%q", st, m2.threadID)
	}
}

func TestShouldOpenSavedThread(t *testing.T) {
	t.Parallel()
	const visible = "https://www.perplexity.ai/session/a2a378a8-a8a4-4141-b09e-b7b0e323fd42"
	const saved = "https://www.perplexity.ai/search/november-invoice"
	cases := []struct {
		name    string
		current string
		saved   string
		want    bool
	}{
		{name: "visible thread wins over stale saved", current: visible, saved: saved, want: false},
		{name: "search thread wins over other search", current: "https://www.perplexity.ai/search/live", saved: saved, want: false},
		{name: "home opens saved thread", current: "https://www.perplexity.ai/", saved: saved, want: true},
		{name: "blank opens saved thread", current: "", saved: saved, want: true},
		{name: "same url stays", current: saved, saved: saved, want: false},
		{name: "empty saved never navigates", current: visible, saved: "", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldOpenSavedThread(tc.current, tc.saved); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestSanitizeSessionID(t *testing.T) {
	t.Parallel()
	if sanitizeSessionID("cr-case-intake") != "cr-case-intake" {
		t.Fatal("expected safe id")
	}
	if sanitizeSessionID("bad id!") != "bad_id" {
		t.Fatalf("got %q", sanitizeSessionID("bad id!"))
	}
}
