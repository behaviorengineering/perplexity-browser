package session

import (
	"context"
	"strings"

	"github.com/behaviorengineering/perplexity-browser/internal/perplexity"
	"github.com/behaviorengineering/perplexity-browser/internal/result"
)

const (
	hintOutsideProcess    = "this report cannot see Cursor MCP Connection closed or a SIGKILL of the binary"
	hintNoBrowser         = "browser is not attached; diagnose does not launch Chrome or navigate"
	hintPageDead          = "Playwright page is dead; diagnose did not relaunch"
	hintComposeIdle       = "compose is visible and Search would leave this tab (home_nav idle)"
	hintComposeWouldHome  = "compose is visible but Search would Goto or Reload this tab"
	hintNoCompose         = "no compose box; logged_in is false from compose count, not from a Sign in label"
	hintAuth              = "URL is a login or auth path"
	hintBot               = "bot or security verification chrome is visible"
	hintVisibleThreadWins = "visible thread URL differs from the saved session URL; export should keep this tab"
	hintWouldGotoSaved    = "no visible thread URL; export would Goto the saved session URL"
	hintLastScrape        = "last export used scrape fallback, not ui_export"
	hintReset             = "last turn page_watch.reset_detected is true (tab was sent home or reloaded)"
	hintTestingProfile    = "CDP is configured but user_data_dir is the default Playwright profile, not profile-chrome"
	hintBundledChromium   = "launch backend has no CHANNEL=chrome; this is bundled Chromium for Testing"
	diagnoseOKMessage     = "read-only snapshot; no Goto or Reload"
	backendCDP            = "cdp"
	backendLaunch         = "launch"
	profileChromeDir      = "profile-chrome"
	exportMethodScrape    = "scrape"
)

// diagnoseSnap is the inspect-only facts used to build hints.
type diagnoseSnap struct {
	Version          string
	SessionID        string
	ActiveSessionID  string
	Busy             bool
	BrowserOpen      bool
	PageDead         bool
	CDPConfigured    bool
	CDPURL           string
	CDPConnected     bool
	Channel          string
	UserDataDir      string
	ExportDir        string
	SessionsDir      string
	URL              string
	ComposeCount     int
	BotWall          bool
	LoggedIn         bool
	HomeNav          perplexity.HomeNav
	SavedURL         string
	SavedThreadID    string
	LastExportMethod string
	LastExportPath   string
	LastExportStatus string
	ResetDetected    bool
	InspectErr       string
}

// Diagnose inspects the current tab without Goto, Reload, or launching Chrome.
func (m *Manager) Diagnose(ctx context.Context, sessionID string) (result.Diagnose, error) {
	if ctx == nil {
		return result.Diagnose{}, newErr("Diagnose", CodeInvalid, "context is required", nil)
	}
	sessionID = m.resolveSessionID(sessionID)
	st, err := m.ensureThreadFromState(ctx, sessionID)
	if err != nil {
		return result.Diagnose{Base: result.Base{SessionID: sessionID}}, err
	}
	snap := m.gatherDiagnoseSnap(sessionID, st)
	out := snap.toResult()
	out.PageWatch = m.copyLastWatch()
	if snap.InspectErr != "" {
		return out, newErr("Diagnose", CodeUnavailable, snap.InspectErr, nil)
	}
	return out, nil
}

func (m *Manager) gatherDiagnoseSnap(sessionID string, st threadState) diagnoseSnap {
	snap := diagnoseSnap{
		SessionID:       sessionID,
		Busy:            m.IsBusy(),
		CDPConfigured:   strings.TrimSpace(m.cfg.CDPURL) != "",
		CDPURL:          strings.TrimSpace(m.cfg.CDPURL),
		Channel:         m.cfg.Channel,
		UserDataDir:     m.cfg.UserDataDir,
		ExportDir:       m.cfg.ExportDir,
		SessionsDir:     m.sessionsDir(),
		SavedURL:        st.URL,
		SavedThreadID:   st.ThreadID,
		ActiveSessionID: m.activeSession(),
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	snap.Version = m.version
	snap.LastExportMethod = m.lastExportMethod
	snap.LastExportPath = m.lastExportPath
	snap.LastExportStatus = m.lastExportStatus
	if m.lastWatch != nil {
		snap.ResetDetected = m.lastWatch.ResetDetected
	}
	snap.CDPConnected = m.cdpMode && m.page != nil

	if m.page == nil {
		return snap
	}
	if !m.pageAliveLocked() {
		snap.PageDead = true
		return snap
	}
	if m.cdpMode && m.browser != nil {
		if best := pickBestPage(m.browser.Pages()); best != nil {
			m.page = best
		}
	}
	snap.BrowserOpen = true
	snap.URL = m.pageURLLocked()
	sig, err := inspectPage(m.page)
	if err != nil {
		snap.InspectErr = err.Error()
		return snap
	}
	snap.URL = sig.URL
	snap.ComposeCount = sig.ComposeCount
	snap.BotWall = sig.BotWall
	snap.LoggedIn = inferLoggedIn(sig)
	snap.HomeNav = perplexity.PlanHomeNavigation(sig.URL, m.cfg.WarmupURL, m.cfg.BaseURL)
	return snap
}

func (s diagnoseSnap) toResult() result.Diagnose {
	backend := backendLaunch
	if s.CDPConfigured {
		backend = backendCDP
	}
	out := result.Diagnose{
		Base: result.Base{
			Status:          result.StatusOK,
			Message:         diagnoseOKMessage,
			Busy:            s.Busy,
			SessionID:       s.SessionID,
			ActiveSessionID: s.ActiveSessionID,
			URL:             s.URL,
			ThreadID:        s.SavedThreadID,
		},
		LoggedIn:         s.LoggedIn,
		BrowserOpen:      s.BrowserOpen,
		Navigated:        false,
		Version:          s.Version,
		BrowserBackend:   backend,
		CDPURL:           s.CDPURL,
		CDPConnected:     s.CDPConnected,
		Channel:          s.Channel,
		UserDataDir:      s.UserDataDir,
		ExportDir:        s.ExportDir,
		SessionsDir:      s.SessionsDir,
		ComposeVisible:   s.ComposeCount,
		BotWall:          s.BotWall,
		AuthPath:         perplexity.AuthPath(s.URL),
		OnHome:           perplexity.OnHome(s.URL),
		OnSite:           perplexity.OnSite(s.URL),
		WouldIdle:        s.HomeNav.Idle(),
		WouldWarmup:      s.HomeNav.Warmup,
		WouldGoto:        s.HomeNav.Goto,
		WouldReload:      s.HomeNav.Reload,
		SavedThreadURL:   s.SavedURL,
		SavedThreadID:    s.SavedThreadID,
		LastExportMethod: s.LastExportMethod,
		LastExportPath:   s.LastExportPath,
		LastExportStatus: s.LastExportStatus,
		Hints:            diagnoseHints(s),
	}
	return out
}

func diagnoseHints(s diagnoseSnap) []string {
	hints := []string{hintOutsideProcess}
	if !s.BrowserOpen {
		hints = append(hints, hintNoBrowser)
	}
	if s.PageDead {
		hints = append(hints, hintPageDead)
	}
	if s.BotWall {
		hints = append(hints, hintBot)
	}
	if perplexity.AuthPath(s.URL) {
		hints = append(hints, hintAuth)
	}
	if s.BrowserOpen && !s.PageDead && s.ComposeCount == 0 && !s.BotWall && !perplexity.AuthPath(s.URL) {
		hints = append(hints, hintNoCompose)
	}
	if s.ComposeCount > 0 && s.HomeNav.Idle() {
		hints = append(hints, hintComposeIdle)
	}
	if s.ComposeCount > 0 && !s.HomeNav.Idle() {
		hints = append(hints, hintComposeWouldHome)
	}
	if isPerplexityThreadURL(s.URL) && strings.TrimSpace(s.SavedURL) != "" &&
		s.URL != s.SavedURL && !strings.HasPrefix(s.URL, s.SavedURL) {
		hints = append(hints, hintVisibleThreadWins)
	}
	if shouldOpenSavedThread(s.URL, s.SavedURL) {
		hints = append(hints, hintWouldGotoSaved)
	}
	if s.LastExportMethod == exportMethodScrape {
		hints = append(hints, hintLastScrape)
	}
	if s.ResetDetected {
		hints = append(hints, hintReset)
	}
	if s.CDPConfigured && !strings.Contains(s.UserDataDir, profileChromeDir) {
		hints = append(hints, hintTestingProfile)
	}
	if !s.CDPConfigured && strings.TrimSpace(s.Channel) == "" {
		hints = append(hints, hintBundledChromium)
	}
	return hints
}
