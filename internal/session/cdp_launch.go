package session

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/behaviorengineering/perplexity-browser/internal/clients/cdp"
	"github.com/behaviorengineering/perplexity-browser/internal/observability"
)

func (m *Manager) connectCDPLocked(ctx context.Context) (err error) {
	if ctx == nil {
		return newErr("ConnectCDP", CodeInvalid, "context is required", nil)
	}
	ctx, span := observability.Start(ctx, "session.ConnectCDP")
	defer observability.End(span, &err)
	if _, ok := ctx.Deadline(); !ok {
		return newErr("ConnectCDP", CodeFailedPrecondition, "missing deadline", nil)
	}
	err = m.tryConnectCDPLocked()
	if err == nil {
		return m.holdShareLocked(ctx)
	}
	if !m.cfg.CDPAutoLaunch {
		return newErr("ConnectCDP", CodeUnavailable, "connect over CDP (set PERPLEXITY_BROWSER_CDP_AUTO_LAUNCH=1 or run scripts/chrome-cdp.sh)", err)
	}

	m.log.Info("CDP connect failed; attempting Chrome launch", "cdp_url", m.cfg.CDPURL, "err", err)

	if m.waitForStartingChrome(ctx) {
		if retryErr := m.tryConnectCDPLocked(); retryErr == nil {
			return m.holdShareLocked(ctx)
		}
	}

	pid, launchErr := m.launchChrome(ctx, m.cdpLaunchConfig())
	if launchErr != nil {
		return newErr("ConnectCDP", CodeUnavailable, "auto-launch failed (quit other Chrome using this profile, or run scripts/chrome-cdp.sh)", errors.Join(err, launchErr))
	}
	share, shareErr := m.shareLocked()
	if shareErr != nil {
		return shareErr
	}
	if recErr := share.recordLaunch(ctx, pid); recErr != nil {
		return newErr("ConnectCDP", CodeUnavailable, "record the launched Chrome", recErr)
	}

	if waitErr := m.waitCDP(ctx, m.cfg.CDPURL); waitErr != nil {
		return newErr("ConnectCDP", CodeUnavailable, "Chrome launched but CDP not ready", errors.Join(err, waitErr))
	}

	if retryErr := m.tryConnectCDPLocked(); retryErr != nil {
		return newErr("ConnectCDP", CodeUnavailable, "connect over CDP after auto-launch", retryErr)
	}
	m.log.Info("connected over CDP after auto-launch", "cdp_url", m.cfg.CDPURL)
	return m.holdShareLocked(ctx)
}

// cdpStartingWait is how long a server waits for a Chrome that another server may be starting right now,
// before it launches one itself. The call's own budget can be minutes long, and spending it here made every
// cold start wait that long for a Chrome nobody was starting.
const cdpStartingWait = 3 * time.Second

// waitForStartingChrome reports whether a Chrome answered on the CDP port within cdpStartingWait.
func (m *Manager) waitForStartingChrome(ctx context.Context) bool {
	waitCtx, cancel := context.WithTimeout(ctx, cdpStartingWait)
	defer cancel()
	return m.waitCDP(waitCtx, m.cfg.CDPURL) == nil
}

// shareLocked returns the share for this server's CDP port, creating it on first use.
func (m *Manager) shareLocked() (*chromeShare, error) {
	if m.share != nil {
		return m.share, nil
	}
	port, err := cdp.PortFromURL(m.cfg.CDPURL)
	if err != nil {
		return nil, newErr("shareLocked", CodeInvalid, "CDP port", err)
	}
	m.share = newChromeShare(m.cfg.SharedChromeDir, port)
	return m.share, nil
}

// holdShareLocked marks this server as a user of the shared Chrome until it leaves.
func (m *Manager) holdShareLocked(ctx context.Context) error {
	share, err := m.shareLocked()
	if err != nil {
		return err
	}
	if err := share.hold(ctx); err != nil {
		return newErr("ConnectCDP", CodeUnavailable, "join the shared Chrome", err)
	}
	return nil
}

// LeaveSharedChrome ends this server's use of the shared Chrome. When it was the last server using a Chrome
// that a server launched, it stops that Chrome, and the profile stays on disk. Call it once, as the process
// exits; the close tool action only disconnects, so Chrome stays open for a sign-in.
func (m *Manager) LeaveSharedChrome(ctx context.Context) error {
	if ctx == nil {
		return newErr("LeaveSharedChrome", CodeInvalid, "context is required", nil)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.share == nil {
		return nil
	}
	stopped, err := m.share.leave(ctx)
	if err != nil {
		return newErr("LeaveSharedChrome", CodeUnavailable, "leave the shared Chrome", err)
	}
	if stopped {
		m.log.Info("stopped the shared Chrome: no other server is using it", "cdp_url", m.cfg.CDPURL)
	}
	return nil
}

func (m *Manager) tryConnectCDPLocked() error {
	b, err := m.pw.Chromium.ConnectOverCDP(m.cfg.CDPURL)
	if err != nil {
		return err
	}
	m.cdpBrowser = b
	m.cdpMode = true
	contexts := b.Contexts()
	if len(contexts) == 0 {
		_ = b.Close()
		m.cdpBrowser = nil
		m.cdpMode = false
		return fmt.Errorf("CDP browser has no contexts")
	}
	m.browser = contexts[0]
	pages := m.browser.Pages()
	if len(pages) > 0 {
		m.page = pickBestPage(pages)
	} else {
		page, err := m.browser.NewPage()
		if err != nil {
			_ = b.Close()
			m.cdpBrowser = nil
			m.browser = nil
			m.cdpMode = false
			return fmt.Errorf("new page over CDP: %w", err)
		}
		m.page = page
	}
	m.log.Info("connected over CDP", "cdp_url", m.cfg.CDPURL, "pages", len(m.browser.Pages()))
	return nil
}

func (m *Manager) cdpLaunchConfig() cdp.LaunchConfig {
	startURL := strings.TrimSpace(m.cfg.WarmupURL)
	if startURL == "" {
		startURL = m.cfg.BaseURL
	}
	return cdp.LaunchConfig{
		UserDataDir: m.cfg.UserDataDir,
		ChromeApp:   m.cfg.ChromeApp,
		CDPURL:      m.cfg.CDPURL,
		StartURL:    startURL,
	}
}
