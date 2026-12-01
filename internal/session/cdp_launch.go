package session

import (
	"context"
	"errors"
	"fmt"
	"strings"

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
		return nil
	}
	if !m.cfg.CDPAutoLaunch {
		return newErr("ConnectCDP", CodeUnavailable, "connect over CDP (set PERPLEXITY_BROWSER_CDP_AUTO_LAUNCH=1 or run scripts/chrome-cdp.sh)", err)
	}

	m.log.Info("CDP connect failed; attempting Chrome launch", "cdp_url", m.cfg.CDPURL, "err", err)

	if waitErr := m.waitCDP(ctx, m.cfg.CDPURL); waitErr == nil {
		if retryErr := m.tryConnectCDPLocked(); retryErr == nil {
			return nil
		}
	}

	if launchErr := m.launchChrome(ctx, m.cdpLaunchConfig()); launchErr != nil {
		return newErr("ConnectCDP", CodeUnavailable, "auto-launch failed (quit other Chrome using this profile, or run scripts/chrome-cdp.sh)", errors.Join(err, launchErr))
	}

	if waitErr := m.waitCDP(ctx, m.cfg.CDPURL); waitErr != nil {
		return newErr("ConnectCDP", CodeUnavailable, "Chrome launched but CDP not ready", errors.Join(err, waitErr))
	}

	if retryErr := m.tryConnectCDPLocked(); retryErr != nil {
		return newErr("ConnectCDP", CodeUnavailable, "connect over CDP after auto-launch", retryErr)
	}
	m.log.Info("connected over CDP after auto-launch", "cdp_url", m.cfg.CDPURL)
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
