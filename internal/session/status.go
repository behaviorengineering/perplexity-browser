package session

import (
	"context"

	"github.com/behaviorengineering/perplexity-browser/internal/result"
)

const (
	msgBotWall      = "bot / security verification page detected; complete it in Chrome (CDP), then retry status"
	msgCDPNeedLogin = "not logged in on the CDP Chrome tab; sign in there, then retry status or wait_for_login"
	msgNeedLogin    = "sign in in the headed browser window, then call wait_for_login or retry"
	msgBrowserShut  = "browser not open"
)

// Status returns session JSON fields without requiring the write lock long.
func (m *Manager) Status(ctx context.Context, openBrowser bool, sessionID string) (result.Session, error) {
	sessionID = m.resolveSessionID(sessionID)
	st, err := m.ensureThreadFromState(ctx, sessionID)
	if err != nil {
		return m.statusSkeleton(sessionID), err
	}
	out := m.statusOKBase(sessionID)
	out.PageWatch = m.copyLastWatch()

	m.mu.Lock()
	defer m.mu.Unlock()

	out.ThreadID = st.ThreadID
	if st.URL != "" {
		out.URL = st.URL
	}
	if done, liveErr := m.statusFromLivePageLocked(ctx, &out); done {
		return out, liveErr
	}
	if !openBrowser {
		out.BrowserOpen = false
		out.Message = msgBrowserShut
		return out, nil
	}
	err = m.statusOpenLocked(ctx, &out)
	return out, err
}

func (m *Manager) statusSkeleton(sessionID string) result.Session {
	return result.Session{
		Base: result.Base{
			Busy:            m.IsBusy(),
			SessionID:       sessionID,
			ActiveSessionID: m.activeSession(),
		},
		UserDataDir: m.cfg.UserDataDir,
		ExportDir:   m.cfg.ExportDir,
		SessionsDir: m.sessionsDir(),
	}
}

func (m *Manager) statusOKBase(sessionID string) result.Session {
	out := m.statusSkeleton(sessionID)
	out.Status = result.StatusOK
	return out
}

func (m *Manager) statusFromLivePageLocked(ctx context.Context, out *result.Session) (bool, error) {
	if m.page == nil {
		return false, nil
	}
	if !m.pageAliveLocked() {
		m.log.Info("status: dead page; will relaunch persistent profile")
		m.dropContextLocked()
		return false, nil
	}
	if m.cdpMode && m.browser != nil {
		if best := pickBestPage(m.browser.Pages()); best != nil {
			m.page = best
		}
	}
	if m.cdpMode && needsPerplexityHome(m.pageURLLocked()) {
		if err := m.gotoHomeLocked(ctx); err != nil {
			out.BrowserOpen = m.page != nil
			out.URL = m.pageURLLocked()
			return true, err
		}
	}
	out.BrowserOpen = true
	out.URL = m.page.URL()
	return m.finishLoginInspectLocked(out, true)
}

func (m *Manager) statusOpenLocked(ctx context.Context, out *result.Session) error {
	if err := m.ensureBrowserLocked(ctx); err != nil {
		return err
	}
	// Non-CDP: always land on home. CDP: only navigate when the tab is blank /
	// off-site (Chrome session restore often ignores the startup URL). Leave an
	// already-open Perplexity tab alone to avoid extra Cloudflare hits.
	if m.cfg.CDPURL == "" || needsPerplexityHome(m.pageURLLocked()) {
		if err := m.gotoHomeRecoveringLocked(ctx, out); err != nil {
			return err
		}
	}
	out.BrowserOpen = true
	out.URL = m.page.URL()
	_, err := m.finishLoginInspectLocked(out, false)
	return err
}

func (m *Manager) gotoHomeRecoveringLocked(ctx context.Context, out *result.Session) error {
	if err := m.gotoHomeLocked(ctx); err == nil {
		return nil
	} else if !isTargetClosed(err) {
		out.BrowserOpen = m.page != nil
		return err
	}
	m.dropContextLocked()
	if err2 := m.ensureBrowserLocked(ctx); err2 != nil {
		return err2
	}
	if err2 := m.gotoHomeLocked(ctx); err2 != nil {
		out.BrowserOpen = m.page != nil
		return err2
	}
	return nil
}

func (m *Manager) finishLoginInspectLocked(out *result.Session, dropOnClosed bool) (bool, error) {
	loggedIn, err := detectLogin(m.page)
	if err != nil {
		if dropOnClosed && isTargetClosed(err) {
			m.dropContextLocked()
			return false, nil
		}
		out.LoggedIn = false
		return true, err
	}
	out.LoggedIn = loggedIn
	if !loggedIn {
		m.applyNeedLoginLocked(out)
	}
	return true, nil
}

func (m *Manager) applyNeedLoginLocked(out *result.Session) {
	out.Status = result.StatusNeedLogin
	if botWall(m.page) {
		out.Message = msgBotWall
		return
	}
	if m.cfg.CDPURL != "" {
		out.Message = msgCDPNeedLogin
		return
	}
	out.Message = msgNeedLogin
}
