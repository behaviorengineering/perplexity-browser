package mcptools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/behaviorengineering/perplexity-browser/internal/observability"
	"github.com/behaviorengineering/perplexity-browser/internal/result"
	"github.com/behaviorengineering/perplexity-browser/internal/session"
)

// Register attaches v1 tools to the MCP server.
func Register(server *mcp.Server, mgr *session.Manager, log *slog.Logger) {
	if server == nil {
		panic("mcptools: server is required")
	}
	if mgr == nil {
		panic("mcptools: manager is required")
	}
	if log == nil {
		panic("mcptools: log is required")
	}
	h := &handlers{mgr: mgr, log: log}

	mcp.AddTool(server, &mcp.Tool{
		Name:        "perplexity_session",
		Description: "Check login/browser status, diagnose a read-only snapshot (no Goto/Reload), wait for human login, cancel an in-flight wait, or close the browser (keeps the profile).",
	}, h.session)

	mcp.AddTool(server, &mcp.Tool{
		Name: "perplexity_research",
		Description: "Start a new Perplexity thread, select modality (default Search compose), " +
			"submit a prepared prompt, and wait for the answer. Omit mode or pass mode=search for ordinary Search. " +
			"mode=deep types `/` then chooses Deep Research (Use). Agents should Search first and only use deep after the user confirms.",
	}, h.research)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "perplexity_continue",
		Description: "Send a follow-up message in the active Perplexity thread and wait for the next answer.",
	}, h.continueTurn)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "perplexity_export",
		Description: "Export the active thread as markdown: ⋯ menu → Export as Markdown (ExpectDownload+SaveAs), then Deep Research download, then scrape fallback. Returns export_manual only if all paths fail.",
	}, h.export)
}

type handlers struct {
	mgr *session.Manager
	log *slog.Logger
}

type sessionIn struct {
	Action    string `json:"action" jsonschema:"status, diagnose, wait_for_login, close, or cancel"`
	SessionID string `json:"session_id,omitempty" jsonschema:"optional override; default is Cursor workspace folder name from MCP roots"`
	TimeoutMS int    `json:"timeout_ms,omitempty" jsonschema:"timeout for wait_for_login in milliseconds"`
}

type researchIn struct {
	Prompt    string `json:"prompt" jsonschema:"full prepared prompt text"`
	Mode      string `json:"mode,omitempty" jsonschema:"search (default; ordinary Search compose) or deep (compose / modality menu then Deep Research)"`
	TitleHint string `json:"title_hint,omitempty" jsonschema:"optional thread title hint without case PII"`
	SessionID string `json:"session_id,omitempty" jsonschema:"optional override; default is Cursor workspace folder name from MCP roots"`
	TimeoutMS int    `json:"timeout_ms,omitempty" jsonschema:"override wait timeout in milliseconds"`
}

type continueIn struct {
	Message   string `json:"message" jsonschema:"follow-up message"`
	ThreadID  string `json:"thread_id,omitempty" jsonschema:"optional thread id; defaults to active for session"`
	SessionID string `json:"session_id,omitempty" jsonschema:"optional override; default is Cursor workspace folder name from MCP roots"`
	TimeoutMS int    `json:"timeout_ms,omitempty"`
}

type exportIn struct {
	ThreadID  string `json:"thread_id,omitempty"`
	SessionID string `json:"session_id,omitempty" jsonschema:"optional override; default is Cursor workspace folder name from MCP roots"`
	Format    string `json:"format,omitempty" jsonschema:"markdown or text"`
	SaveDir   string `json:"save_dir,omitempty"`
}

func boundCtx(ctx context.Context, timeoutMS int, fallback time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	d := fallback
	if timeoutMS > 0 {
		d = time.Duration(timeoutMS) * time.Millisecond
	}
	return context.WithTimeout(ctx, d)
}

func jsonResult(v any) (*mcp.CallToolResult, any, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("mcptools: marshal result: %w", err)
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(b)}},
	}, v, nil
}

func (h *handlers) session(ctx context.Context, req *mcp.CallToolRequest, in sessionIn) (res *mcp.CallToolResult, v any, err error) {
	ctx, span := observability.Start(ctx, "mcp.perplexity_session")
	defer observability.End(span, &err)
	ctx, cancel := boundCtx(ctx, in.TimeoutMS, 90*time.Second)
	defer cancel()
	action := in.Action
	if action == "" {
		action = "status"
	}
	scope := h.mgr.ResolveSessionScope(ctx, in.SessionID, req.Session)
	switch action {
	case "status":
		s, statusErr := h.mgr.Status(ctx, true, scope)
		return jsonResult(mapSession(s, statusErr))
	case "diagnose":
		d, diagErr := h.mgr.Diagnose(ctx, scope)
		return jsonResult(mapDiagnose(d, diagErr))
	case "wait_for_login":
		if !h.mgr.TryBegin() {
			return jsonResult(result.Session{
				Base: result.Base{Status: result.StatusBusy, Message: "another tool is running", Busy: true},
			})
		}
		defer h.mgr.End()
		s, waitErr := h.mgr.WaitForLogin(ctx, in.TimeoutMS, scope)
		return jsonResult(mapSession(s, waitErr))
	case "cancel":
		h.mgr.Cancel()
		return jsonResult(result.Session{
			Base: result.Base{Status: result.StatusOK, Message: "cancel signalled", Busy: h.mgr.IsBusy()},
		})
	case "close":
		if closeErr := h.mgr.CloseBrowser(); closeErr != nil {
			return jsonResult(mapSession(result.Session{}, closeErr))
		}
		return jsonResult(result.Session{
			Base:        result.Base{Status: result.StatusOK, Message: "browser closed; profile kept"},
			UserDataDir: h.mgr.Config().UserDataDir,
			ExportDir:   h.mgr.Config().ExportDir,
			BrowserOpen: false,
		})
	default:
		return jsonResult(mapSession(result.Session{}, fmt.Errorf("unknown action %q (use status, diagnose, wait_for_login, close, cancel)", action)))
	}
}

func (h *handlers) research(ctx context.Context, req *mcp.CallToolRequest, in researchIn) (res *mcp.CallToolResult, v any, err error) {
	ctx, span := observability.Start(ctx, "mcp.perplexity_research")
	defer observability.End(span, &err)
	if strings.TrimSpace(in.Prompt) == "" {
		return jsonResult(mapTurn(result.Turn{}, fmt.Errorf("prompt is required")))
	}
	if !h.mgr.TryBegin() {
		return jsonResult(result.Turn{
			Base: result.Base{Status: result.StatusBusy, Message: "another tool is running", Busy: true},
		})
	}
	defer h.mgr.End()
	ctx, cancel := boundCtx(ctx, in.TimeoutMS, 15*time.Minute)
	defer cancel()
	scope := h.mgr.ResolveSessionScope(ctx, in.SessionID, req.Session)
	turn, researchErr := h.mgr.Research(ctx, in.Prompt, in.Mode, in.TitleHint, scope, in.TimeoutMS)
	return jsonResult(mapTurn(turn, researchErr))
}

func (h *handlers) continueTurn(ctx context.Context, req *mcp.CallToolRequest, in continueIn) (res *mcp.CallToolResult, v any, err error) {
	ctx, span := observability.Start(ctx, "mcp.perplexity_continue")
	defer observability.End(span, &err)
	if strings.TrimSpace(in.Message) == "" {
		return jsonResult(mapTurn(result.Turn{}, fmt.Errorf("message is required")))
	}
	if !h.mgr.TryBegin() {
		return jsonResult(result.Turn{
			Base: result.Base{Status: result.StatusBusy, Message: "another tool is running", Busy: true},
		})
	}
	defer h.mgr.End()
	ctx, cancel := boundCtx(ctx, in.TimeoutMS, 15*time.Minute)
	defer cancel()
	scope := h.mgr.ResolveSessionScope(ctx, in.SessionID, req.Session)
	turn, contErr := h.mgr.Continue(ctx, in.Message, in.ThreadID, scope, in.TimeoutMS)
	return jsonResult(mapTurn(turn, contErr))
}

func (h *handlers) export(ctx context.Context, req *mcp.CallToolRequest, in exportIn) (res *mcp.CallToolResult, v any, err error) {
	ctx, span := observability.Start(ctx, "mcp.perplexity_export")
	defer observability.End(span, &err)
	if !h.mgr.TryBegin() {
		return jsonResult(result.Export{
			Base: result.Base{Status: result.StatusBusy, Message: "another tool is running", Busy: true},
		})
	}
	defer h.mgr.End()
	ctx, cancel := boundCtx(ctx, 0, 90*time.Second)
	defer cancel()
	scope := h.mgr.ResolveSessionScope(ctx, in.SessionID, req.Session)
	exp, exportErr := h.mgr.Export(ctx, in.ThreadID, in.Format, in.SaveDir, scope)
	return jsonResult(mapExport(exp, exportErr))
}
