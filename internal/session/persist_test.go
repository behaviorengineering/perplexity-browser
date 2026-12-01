package session

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/behaviorengineering/perplexity-browser/internal/config"
)

func testCtx() context.Context {
	return context.Background()
}

func TestSaveAndLoadThreadStatePerSession(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := config.Config{
		UserDataDir: filepath.Join(dir, "profile"),
		SessionsDir: filepath.Join(dir, "sessions"),
		SessionID:   "default",
	}
	m := testManager(cfg)
	if err := m.saveThreadState(testCtx(), "cr-case", "thr_a", "deep", "https://www.perplexity.ai/search/a", "pack A"); err != nil {
		t.Fatal(err)
	}
	if err := m.saveThreadState(testCtx(), "other", "thr_b", "search", "https://www.perplexity.ai/search/b", "pack B"); err != nil {
		t.Fatal(err)
	}

	a, ok, err := m.loadThreadState(testCtx(), "cr-case")
	if err != nil || !ok || a.ThreadID != "thr_a" || a.URL == "" {
		t.Fatalf("cr-case state %+v ok=%v err=%v", a, ok, err)
	}
	if !a.UpdatedAt.Equal(testNow()()) {
		t.Fatalf("UpdatedAt %v", a.UpdatedAt)
	}
	b, ok, err := m.loadThreadState(testCtx(), "other")
	if err != nil || !ok || b.ThreadID != "thr_b" {
		t.Fatalf("other state %+v ok=%v err=%v", b, ok, err)
	}
}

func TestSaveThreadStateReturnsErrorOnBadDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	blocker := filepath.Join(dir, "sessions")
	if err := os.WriteFile(blocker, []byte("not a dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		UserDataDir: filepath.Join(dir, "profile"),
		SessionsDir: blocker,
		SessionID:   "default",
	}
	m := testManager(cfg)
	err := m.saveThreadState(testCtx(), "cr-case", "thr_a", "deep", "https://www.perplexity.ai/search/a", "")
	if err == nil {
		t.Fatal("expected save error")
	}
	if CodeOf(err) != CodeUnavailable {
		t.Fatalf("code %q", CodeOf(err))
	}
}

func TestLoadThreadStateUnmarshalError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sessions := filepath.Join(dir, "sessions")
	if err := os.MkdirAll(sessions, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessions, "cr-case.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := testManager(config.Config{
		UserDataDir: filepath.Join(dir, "profile"),
		SessionsDir: sessions,
		SessionID:   "default",
	})
	_, _, err := m.loadThreadState(testCtx(), "cr-case")
	if err == nil {
		t.Fatal("expected unmarshal error")
	}
	if CodeOf(err) != CodeUnavailable {
		t.Fatalf("code %q", CodeOf(err))
	}
}

func TestNewStorePanicsWithoutClock(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	NewStore(t.TempDir(), "", nil, testLogger())
}

func TestEnsureThreadFromStateHydratesMemory(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := config.Config{
		UserDataDir: filepath.Join(dir, "profile"),
		SessionsDir: filepath.Join(dir, "sessions"),
		SessionID:   "cr-case",
	}
	m1 := testManager(cfg)
	if err := m1.saveThreadState(testCtx(), "cr-case", "thr_hydrate", "search", "https://www.perplexity.ai/search/hydrate", ""); err != nil {
		t.Fatal(err)
	}

	m2 := testManager(cfg)
	st, err := m2.ensureThreadFromState(testCtx(), "cr-case")
	if err != nil {
		t.Fatal(err)
	}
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

func TestSavedJSONUsesInjectedClock(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sessions := filepath.Join(dir, "sessions")
	m := testManager(config.Config{
		UserDataDir: filepath.Join(dir, "profile"),
		SessionsDir: sessions,
	})
	if err := m.saveThreadState(testCtx(), "s", "thr_x", "search", "https://www.perplexity.ai/search/x", ""); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(sessions, "s.json"))
	if err != nil {
		t.Fatal(err)
	}
	var st threadState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	if !st.UpdatedAt.Equal(testNow()()) {
		t.Fatalf("UpdatedAt %v", st.UpdatedAt)
	}
}
