package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mxschmitt/playwright-go"

	"github.com/behaviorengineering/perplexity-browser/internal/observability"
	"github.com/behaviorengineering/perplexity-browser/internal/perplexity"
	"github.com/behaviorengineering/perplexity-browser/internal/result"
)

const exportPreviewChars = 8000

const exportManualHint = "UI export failed: in the headed browser use ⋯ → Export as Markdown (or Deep Research Download), then paste or save the file for the assistant"

// Export writes the current thread via Perplexity UI export (⋯ menu / Deep Research download),
// falling back to page scrape when the download UI path fails.
func (m *Manager) Export(ctx context.Context, threadID, format, saveDir, sessionID string) (out result.Export, err error) {
	ctx, span := observability.Start(ctx, "session.Export")
	defer observability.End(span, &err)

	sessionID = m.resolveSessionID(sessionID)
	out = result.Export{
		Base:   result.Base{Busy: true},
		Format: "markdown",
	}
	m.stampSession(&out.Base, sessionID)

	norm, err := normalizeExportFormat(format)
	if err != nil {
		return result.Export{}, err
	}
	out.Format = norm

	page, threadID, saveDir, err := m.readyExportPage(ctx, threadID, saveDir, sessionID)
	if err != nil {
		return result.Export{}, err
	}
	out.ThreadID = threadID
	out.URL = page.URL()

	path, uiErr := perplexity.TryUIExportMarkdown(page, saveDir, threadID)
	if uiErr == nil && path != "" {
		return m.finishExportOK(out, path, "ui_export"), nil
	}
	return m.exportViaScrape(out, page, threadID, saveDir, uiErr)
}

func normalizeExportFormat(format string) (string, error) {
	if format == "" || strings.EqualFold(format, "markdown") {
		return "markdown", nil
	}
	if strings.EqualFold(format, "text") {
		return "text", nil
	}
	return "", newErr("Export", CodeInvalid, "format must be markdown or text", nil)
}

func (m *Manager) readyExportPage(ctx context.Context, threadID, saveDir, sessionID string) (playwright.Page, string, string, error) {
	st, _, err := m.loadThreadState(ctx, sessionID)
	if err != nil {
		return nil, "", "", err
	}
	if err := m.openExportThread(ctx, sessionID, st.URL); err != nil {
		return nil, "", "", err
	}

	m.mu.Lock()
	page := m.page
	active := m.threadID
	exportDir := m.cfg.ExportDir
	m.mu.Unlock()
	if page == nil {
		return nil, "", "", newErr("Export", CodeFailedPrecondition, "browser not open; run research first or attach CDP Chrome", nil)
	}
	if threadID != "" && active != "" && threadID != active {
		return nil, "", "", newErr("Export", CodeInvalid, fmt.Sprintf("thread_id mismatch: session %q has %s, requested %s", sessionID, active, threadID), nil)
	}
	if threadID == "" {
		threadID = active
	}
	if saveDir == "" {
		saveDir = exportDir
	}
	return page, threadID, saveDir, nil
}

func (m *Manager) openExportThread(ctx context.Context, sessionID, savedURL string) error {
	m.mu.Lock()
	cur := ""
	if m.page != nil {
		cur = m.page.URL()
	}
	m.mu.Unlock()
	if shouldOpenSavedThread(cur, savedURL) {
		_, err := m.activateSession(ctx, sessionID)
		return err
	}
	_, err := m.ensureThreadFromState(ctx, sessionID)
	return err
}

func (m *Manager) exportViaScrape(out result.Export, page playwright.Page, threadID, saveDir string, uiErr error) (result.Export, error) {
	conv, scrapeErr := perplexity.ScrapeConversation(page, threadID)
	if scrapeErr != nil {
		if uiErr != nil {
			uiErr = fmt.Errorf("scrape: %w", errors.Join(uiErr, scrapeErr))
		} else {
			uiErr = scrapeErr
		}
		return m.exportManual(out, uiErr), nil
	}
	return m.writeScrapeExport(out, conv, threadID, saveDir, uiErr)
}

func (m *Manager) writeScrapeExport(out result.Export, conv perplexity.Conversation, threadID, saveDir string, uiErr error) (result.Export, error) {
	md := perplexity.FormatMarkdown(conv)
	path, writeErr := perplexity.WriteExportFile(saveDir, threadID, md)
	if writeErr == nil && path != "" {
		out = m.finishExportOK(out, path, "scrape")
		if uiErr != nil {
			out.Message = "ok via scrape fallback (UI download failed: " + uiErr.Error() + ")"
		} else {
			out.Message = "ok via scrape fallback (UI download did not produce a file)"
		}
		return out, nil
	}
	if writeErr != nil {
		uiErr = fmt.Errorf("scrape write: %w", errors.Join(uiErr, writeErr))
	}
	return m.exportManual(out, uiErr), nil
}

func (m *Manager) exportManual(out result.Export, uiErr error) result.Export {
	m.recordExport("", "", result.StatusExportManual)
	out.Status = result.StatusExportManual
	out.Message = exportManualHint
	if uiErr != nil {
		out.Message = exportManualHint + " (" + uiErr.Error() + ")"
	}
	out.Busy = false
	out.PageWatch = m.copyLastWatch()
	return out
}

func (m *Manager) recordExport(method, path, status string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastExportMethod = method
	m.lastExportPath = path
	m.lastExportStatus = status
}

func (m *Manager) finishExportOK(out result.Export, path, method string) result.Export {
	m.recordExport(method, path, result.StatusOK)
	body, _ := os.ReadFile(path)
	preview, trunc := previewMarkdown(string(body), exportPreviewChars)
	out.Status = result.StatusOK
	out.Method = method
	out.Path = path
	out.MarkdownPreview = preview
	out.PreviewChars = len(preview)
	out.TurnCount = countTurns(string(body))
	out.Busy = false
	out.Message = "ok"
	if trunc {
		out.Message = "ok (preview truncated; full file on disk)"
	}
	out.PageWatch = m.copyLastWatch()
	return out
}

func previewMarkdown(s string, max int) (string, bool) {
	if max <= 0 || len(s) <= max {
		return s, false
	}
	return s[:max] + "\n…[truncated]", true
}

func countTurns(md string) int {
	n := 0
	for _, line := range strings.Split(md, "\n") {
		if strings.HasPrefix(line, "## Turn ") {
			n++
		}
	}
	return n
}
