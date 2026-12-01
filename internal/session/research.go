package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/behaviorengineering/perplexity-browser/internal/observability"
	"github.com/behaviorengineering/perplexity-browser/internal/perplexity"
	"github.com/behaviorengineering/perplexity-browser/internal/result"
	"github.com/behaviorengineering/perplexity-browser/internal/session/pagewatch"
)

func (m *Manager) stampSession(out *result.Base, sessionID string) {
	if out == nil {
		return
	}
	out.SessionID = sessionID
	out.ActiveSessionID = m.activeSession()
}

// Research starts a new thread, sets mode, submits prompt, waits, extracts answer.
// Caller must already hold TryBegin / End around this call.
func (m *Manager) Research(ctx context.Context, prompt, mode, titleHint, sessionID string, timeoutMS int) (out result.Turn, err error) {
	ctx, span := observability.Start(ctx, "session.Research")
	defer observability.End(span, &err)

	sessionID = m.resolveSessionID(sessionID)
	m.setActiveSession(sessionID)

	start := time.Now()
	out = result.Turn{Base: result.Base{Busy: true}}
	m.stampSession(&out.Base, sessionID)

	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return result.Turn{}, newErr("Research", CodeInvalid, "prompt is required", nil)
	}
	normalized, err := perplexity.NormalizeMode(mode)
	if err != nil {
		return result.Turn{}, newErr("Research", CodeInvalid, "mode", err)
	}
	mode = normalized
	timeoutMS = m.resolveTimeout(mode, timeoutMS)

	page, login, err := m.preparePage(ctx)
	if err != nil {
		return result.Turn{}, err
	}
	if login != nil {
		login.Mode = mode
		login.ElapsedMS = time.Since(start).Milliseconds()
		login.Busy = false
		m.stampSession(&login.Base, sessionID)
		return *login, nil
	}

	if err := perplexity.EnsureCompose(page); err != nil {
		return m.mapFlowErr(out, err, mode, start, page, sessionID, nil)
	}
	if err := perplexity.SetMode(page, mode); err != nil {
		return m.mapFlowErr(out, err, mode, start, page, sessionID, nil)
	}
	if err := perplexity.SubmitPrompt(page, prompt); err != nil {
		return m.mapFlowErr(out, err, mode, start, page, sessionID, nil)
	}

	w := m.attachWatch(page)
	defer func() {
		if w != nil {
			_ = w.Stop()
		}
	}()

	threadID := newThreadID()
	m.mu.Lock()
	m.threadID = threadID
	m.mode = mode
	m.activeSessionID = sessionID
	runCtx := m.runCtx
	m.mu.Unlock()

	waitCtx, stopWait := mergeCancel(ctx, runCtx)
	defer stopWait()
	waitErr := perplexity.WaitComplete(waitCtx, page, m.waitSettings(timeoutMS))
	return m.finishTurn(ctx, out, page, sessionID, threadID, mode, start, waitErr, titleHint, w)
}

// Continue sends a follow-up on the active thread and waits for the next answer.
// Caller must already hold TryBegin / End.
func (m *Manager) Continue(ctx context.Context, message, threadID, sessionID string, timeoutMS int) (out result.Turn, err error) {
	ctx, span := observability.Start(ctx, "session.Continue")
	defer observability.End(span, &err)

	sessionID = m.resolveSessionID(sessionID)
	start := time.Now()
	out = result.Turn{Base: result.Base{Busy: true}}
	m.stampSession(&out.Base, sessionID)

	message = strings.TrimSpace(message)
	if message == "" {
		return result.Turn{}, newErr("Continue", CodeInvalid, "message is required", nil)
	}

	st, err := m.activateSession(ctx, sessionID)
	if err != nil {
		return result.Turn{}, err
	}

	m.mu.Lock()
	page := m.page
	active := m.threadID
	mode := m.mode
	runCtx := m.runCtx
	m.mu.Unlock()

	if threadID != "" && active != "" && threadID != active {
		return result.Turn{}, newErr("Continue", CodeInvalid, fmt.Sprintf("thread_id mismatch: session %q has %s, requested %s", sessionID, active, threadID), nil)
	}
	if threadID != "" && st.ThreadID != "" && threadID != st.ThreadID {
		return result.Turn{}, newErr("Continue", CodeInvalid, fmt.Sprintf("thread_id does not belong to session %q", sessionID), nil)
	}

	if page == nil {
		return result.Turn{}, newErr("Continue", CodeFailedPrecondition, "browser not open; call perplexity_research first", nil)
	}
	if active == "" {
		return result.Turn{}, newErr("Continue", CodeFailedPrecondition, fmt.Sprintf("no active thread for session %q; call perplexity_research first", sessionID), nil)
	}
	if mode == "" {
		mode = perplexity.ModeSearch
	}
	timeoutMS = m.resolveTimeout(mode, timeoutMS)

	if err := perplexity.SubmitPrompt(page, message); err != nil {
		return m.mapFlowErr(out, err, mode, start, page, sessionID, nil)
	}

	w := m.attachWatch(page)
	defer func() {
		if w != nil {
			_ = w.Stop()
		}
	}()

	waitCtx, stopWait := mergeCancel(ctx, runCtx)
	defer stopWait()
	waitErr := perplexity.WaitComplete(waitCtx, page, m.waitSettings(timeoutMS))
	return m.finishTurn(ctx, out, page, sessionID, active, mode, start, waitErr, "", w)
}

func (m *Manager) preparePage(ctx context.Context) (playwright.Page, *result.Turn, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ensureBrowserLocked(ctx); err != nil {
		return nil, nil, err
	}
	if err := m.gotoHomeLocked(ctx); err != nil {
		return nil, nil, err
	}
	loggedIn, err := detectLogin(m.page)
	if err != nil {
		return nil, nil, newErr("PreparePage", CodeUnavailable, "detect login", err)
	}
	if !loggedIn {
		return nil, &result.Turn{Base: result.Base{
			Status:  result.StatusNeedLogin,
			Message: "sign in in the headed browser window, then call wait_for_login or retry",
			URL:     m.page.URL(),
		}}, nil
	}
	return m.page, nil, nil
}

func (m *Manager) resolveTimeout(mode string, timeoutMS int) int {
	if timeoutMS <= 0 {
		if mode == perplexity.ModeSearch {
			timeoutMS = m.cfg.SearchTimeoutMS
		} else {
			timeoutMS = m.cfg.DefaultTimeoutMS
		}
	}
	if timeoutMS > 30*60*1000 {
		timeoutMS = 30 * 60 * 1000
	}
	return timeoutMS
}

func (m *Manager) waitSettings(timeoutMS int) perplexity.WaitSettings {
	return perplexity.WaitSettings{
		IdlePollMS:  m.cfg.PollMS,
		FastPollMS:  m.cfg.PollFastMS,
		StablePolls: m.cfg.StablePolls,
		TimeoutMS:   timeoutMS,
	}
}

func (m *Manager) finishTurn(ctx context.Context, out result.Turn, page playwright.Page, sessionID, threadID, mode string, start time.Time, waitErr error, titleHint string, w *pagewatch.Watch) (result.Turn, error) {
	ans, _ := perplexity.ExtractAnswerText(page)
	ans, trunc := perplexity.Truncate(ans, m.cfg.AnswerMaxChars)
	out.ThreadID = threadID
	out.Mode = mode
	out.URL = page.URL()
	out.Answer = ans
	out.AnswerTruncated = trunc
	out.Citations = perplexity.ExtractCitations(page)
	out.ElapsedMS = time.Since(start).Milliseconds()
	out.Busy = false
	m.stampSession(&out.Base, sessionID)
	switch {
	case waitErr == nil:
		out.Status = result.StatusOK
		out.Message = "ok"
	case errors.Is(waitErr, context.Canceled):
		out.Status = result.StatusCancelled
		out.Message = "cancelled"
	case errors.Is(waitErr, context.DeadlineExceeded):
		out.Status = result.StatusTimeout
		out.Message = "timed out; partial answer returned if any"
	default:
		return m.mapFlowErr(out, waitErr, mode, start, page, sessionID, w)
	}
	out.PageWatch = m.finishWatch(w)
	if err := m.persistTurn(ctx, page, sessionID, threadID, mode, titleHint, waitErr); err != nil {
		return out, err
	}
	return out, nil
}

func (m *Manager) persistTurn(ctx context.Context, page playwright.Page, sessionID, threadID, mode, titleHint string, waitErr error) error {
	if page == nil || threadID == "" {
		return nil
	}
	hint := ""
	if waitErr == nil {
		_ = perplexity.ApplyTitleHint(page, titleHint)
		hint = titleHint
	}
	return m.saveThreadState(ctx, sessionID, threadID, mode, page.URL(), hint)
}

func (m *Manager) mapFlowErr(out result.Turn, err error, mode string, start time.Time, page playwright.Page, sessionID string, w *pagewatch.Watch) (result.Turn, error) {
	out.Mode = mode
	out.ElapsedMS = time.Since(start).Milliseconds()
	out.Busy = false
	out.PageWatch = m.finishWatch(w)
	if page != nil {
		out.URL = page.URL()
	}
	m.mu.Lock()
	out.ThreadID = m.threadID
	m.mu.Unlock()
	m.stampSession(&out.Base, sessionID)
	var ui *perplexity.ErrUIChanged
	if errors.As(err, &ui) {
		out.Status = result.StatusUIChanged
		out.Message = ui.Error()
		return out, nil
	}
	return out, newErr("Turn", CodeUnavailable, "flow", err)
}

func mergeCancel(parent, run context.Context) (context.Context, context.CancelFunc) {
	if run == nil {
		ctx, cancel := context.WithCancel(parent)
		return ctx, cancel
	}
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(run, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

func newThreadID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "thr_" + hex.EncodeToString(b[:])
}
