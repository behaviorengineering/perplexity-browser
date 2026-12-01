package session

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/behaviorengineering/perplexity-browser/internal/observability"
)

// threadState is persisted per logical session under sessions/<id>.json.
type threadState struct {
	SessionID string    `json:"session_id"`
	ThreadID  string    `json:"thread_id"`
	URL       string    `json:"url,omitempty"`
	Mode      string    `json:"mode,omitempty"`
	TitleHint string    `json:"title_hint,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Store writes and reads per-session thread JSON.
type Store struct {
	dir        string
	legacyPath string
	now        func() time.Time
	log        *slog.Logger
}

// NewStore panics if now or log is nil.
func NewStore(dir, legacyPath string, now func() time.Time, log *slog.Logger) *Store {
	if now == nil {
		panic("session store: Now clock is required")
	}
	if log == nil {
		panic("session store: log is required")
	}
	return &Store{dir: dir, legacyPath: legacyPath, now: now, log: log}
}

func (s *Store) persistPath(sessionID string) string {
	return filepath.Join(s.dir, sanitizeSessionID(sessionID)+".json")
}

// Save writes thread state. Empty threadID is a no-op.
func (s *Store) Save(ctx context.Context, sessionID, threadID, mode, pageURL, titleHint string) (err error) {
	if s == nil {
		return newErr("Save", CodeInvalid, "nil store", nil)
	}
	if ctx == nil {
		return newErr("Save", CodeInvalid, "context is required", nil)
	}
	if err := ctx.Err(); err != nil {
		return newErr("Save", CodeUnavailable, "canceled", err)
	}
	ctx, span := observability.Start(ctx, "session.persist.Save")
	defer observability.End(span, &err)
	sessionID = sanitizeSessionID(sessionID)
	threadID = strings.TrimSpace(threadID)
	if threadID == "" {
		return nil
	}
	st := threadState{
		SessionID: sessionID,
		ThreadID:  threadID,
		URL:       strings.TrimSpace(pageURL),
		Mode:      strings.TrimSpace(mode),
		TitleHint: strings.TrimSpace(titleHint),
		UpdatedAt: s.now().UTC(),
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		s.log.Error("persist thread state: mkdir", "err", err, "session_id", sessionID)
		return newErr("Save", CodeUnavailable, "mkdir", err)
	}
	path := s.persistPath(sessionID)
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		s.log.Error("persist thread state: marshal", "err", err, "session_id", sessionID)
		return newErr("Save", CodeUnavailable, "marshal", err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		s.log.Error("persist thread state: write", "err", err, "path", path, "session_id", sessionID)
		return newErr("Save", CodeUnavailable, "write", err)
	}
	return nil
}

// Load returns stored state. Missing files are (zero, false, nil).
func (s *Store) Load(ctx context.Context, sessionID string) (st threadState, ok bool, err error) {
	if s == nil {
		return threadState{}, false, newErr("Load", CodeInvalid, "nil store", nil)
	}
	if ctx == nil {
		return threadState{}, false, newErr("Load", CodeInvalid, "context is required", nil)
	}
	if err := ctx.Err(); err != nil {
		return threadState{}, false, newErr("Load", CodeUnavailable, "canceled", err)
	}
	ctx, span := observability.Start(ctx, "session.persist.Load")
	defer observability.End(span, &err)
	sessionID = sanitizeSessionID(sessionID)
	path := s.persistPath(sessionID)
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if sessionID == defaultSessionID {
				return s.loadLegacyStateFile()
			}
			return threadState{}, false, nil
		}
		s.log.Error("load thread state: read", "err", err, "path", path, "session_id", sessionID)
		return threadState{}, false, newErr("Load", CodeUnavailable, "read", err)
	}
	decoded, decErr := decodeThreadState(b, sessionID)
	if decErr != nil {
		s.log.Error("load thread state: unmarshal", "err", decErr, "path", path, "session_id", sessionID)
		return threadState{}, false, newErr("Load", CodeUnavailable, "unmarshal", decErr)
	}
	st = decoded
	err = nil
	if strings.TrimSpace(st.ThreadID) == "" {
		return threadState{}, false, nil
	}
	return st, true, nil
}

func (s *Store) loadLegacyStateFile() (threadState, bool, error) {
	path := strings.TrimSpace(s.legacyPath)
	if path == "" {
		return threadState{}, false, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return threadState{}, false, nil
		}
		return threadState{}, false, newErr("Load", CodeUnavailable, "legacy read", err)
	}
	st, err := decodeThreadState(b, defaultSessionID)
	if err != nil {
		return threadState{}, false, newErr("Load", CodeUnavailable, "legacy unmarshal", err)
	}
	if strings.TrimSpace(st.ThreadID) == "" {
		return threadState{}, false, nil
	}
	return st, true, nil
}

func decodeThreadState(b []byte, sessionID string) (threadState, error) {
	var st threadState
	if err := json.Unmarshal(b, &st); err != nil {
		return threadState{}, err
	}
	if st.SessionID == "" {
		st.SessionID = sessionID
	}
	return st, nil
}

func (m *Manager) saveThreadState(ctx context.Context, sessionID, threadID, mode, pageURL, titleHint string) error {
	return m.store.Save(ctx, sessionID, threadID, mode, pageURL, titleHint)
}

func (m *Manager) loadThreadState(ctx context.Context, sessionID string) (threadState, bool, error) {
	return m.store.Load(ctx, sessionID)
}

func (m *Manager) ensureThreadFromState(ctx context.Context, sessionID string) (threadState, error) {
	sessionID = m.resolveSessionID(sessionID)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeSessionID == sessionID && m.threadID != "" {
		return threadState{
			SessionID: sessionID,
			ThreadID:  m.threadID,
			Mode:      m.mode,
			URL:       m.pageURLLocked(),
		}, nil
	}
	st, ok, err := m.loadThreadState(ctx, sessionID)
	if err != nil {
		return threadState{SessionID: sessionID}, err
	}
	if !ok {
		return threadState{SessionID: sessionID}, nil
	}
	m.threadID = st.ThreadID
	if st.Mode != "" {
		m.mode = st.Mode
	}
	m.activeSessionID = sessionID
	return st, nil
}

func (m *Manager) activateSession(ctx context.Context, sessionID string) (threadState, error) {
	sessionID = m.resolveSessionID(sessionID)
	st, ok, err := m.loadThreadState(ctx, sessionID)
	if err != nil {
		return threadState{SessionID: sessionID}, err
	}
	if !ok {
		return threadState{SessionID: sessionID}, newErr("Activate", CodeNotFound, "no thread for session; run perplexity_research with this session_id first", nil)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.threadID = st.ThreadID
	if st.Mode != "" {
		m.mode = st.Mode
	}
	m.activeSessionID = sessionID
	if err := m.openThreadURLLocked(ctx, st.URL); err != nil {
		return st, err
	}
	return st, nil
}

func (m *Manager) openPersistedThreadURL(ctx context.Context, sessionID string) error {
	sessionID = m.resolveSessionID(sessionID)
	st, err := m.ensureThreadFromState(ctx, sessionID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(st.URL) == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.openThreadURLLocked(ctx, st.URL)
}

// shouldOpenSavedThread reports whether export/continue should Goto savedURL.
// A visible Perplexity thread stays put so a stale November session URL cannot
// replace the chat the operator is looking at.
func shouldOpenSavedThread(currentURL, savedURL string) bool {
	saved := strings.TrimSpace(savedURL)
	if saved == "" {
		return false
	}
	cur := strings.TrimSpace(currentURL)
	if cur == "" {
		return true
	}
	if cur == saved || strings.HasPrefix(cur, saved) {
		return false
	}
	return !isPerplexityThreadURL(cur)
}

func isPerplexityThreadURL(pageURL string) bool {
	u := strings.ToLower(strings.TrimSpace(pageURL))
	if !strings.Contains(u, "perplexity.ai") {
		return false
	}
	return strings.Contains(u, "/search/") || strings.Contains(u, "/session/")
}

func (m *Manager) openThreadURLLocked(ctx context.Context, url string) error {
	if ctx == nil {
		return newErr("GotoThread", CodeInvalid, "context is required", nil)
	}
	url = strings.TrimSpace(url)
	if url == "" {
		return nil
	}
	if err := m.ensureBrowserLocked(ctx); err != nil {
		return err
	}
	if m.page == nil {
		return newErr("GotoThread", CodeUnavailable, "no page", nil)
	}
	cur := strings.TrimSpace(m.page.URL())
	if cur == url || strings.HasPrefix(cur, url) {
		return nil
	}
	if _, err := m.page.Goto(url, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   playwright.Float(60_000),
	}); err != nil {
		return newErr("GotoThread", CodeUnavailable, "goto thread url", err)
	}
	time.Sleep(1200 * time.Millisecond)
	return nil
}
