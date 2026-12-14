package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"github.com/behaviorengineering/perplexity-browser/internal/config"
	"github.com/behaviorengineering/perplexity-browser/internal/mcptools"
	"github.com/behaviorengineering/perplexity-browser/internal/observability"
	"github.com/behaviorengineering/perplexity-browser/internal/session"
)

func newServeCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "serve",
		Aliases: []string{"mcp"},
		Short:   "Start MCP stdio server",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMCP()
		},
	}
}

func runMCP() error {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	shutdown, err := observability.Init()
	if err != nil {
		return exitErr(1, fmt.Errorf("otel init: %w", err))
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdown(ctx)
	}()

	cfg, err := config.Load()
	if err != nil {
		return exitErr(1, err)
	}
	mgr := session.New(session.Options{Config: cfg, Log: log, Now: time.Now})
	mgr.SetVersion(Version)

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "perplexity-browser",
		Version: Version,
		Title:   "Perplexity Browser MCP",
	}, nil)
	mcptools.Register(server, mgr, log)

	log.Info("starting", "version", Version, "user_data_dir", cfg.UserDataDir, "session_id", cfg.SessionID, "sessions_dir", cfg.SessionsDir)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runErr := server.Run(ctx, &mcp.StdioTransport{})
	if closeErr := mgr.CloseBrowser(); closeErr != nil {
		log.Error("close browser", "err", closeErr)
		if runErr == nil {
			runErr = closeErr
		}
	}
	if leaveErr := leaveSharedChrome(mgr); leaveErr != nil {
		log.Error("leave shared Chrome", "err", leaveErr)
		if runErr == nil {
			runErr = leaveErr
		}
	}
	if runErr != nil {
		return exitErr(1, runErr)
	}
	return nil
}

// leaveSharedChrome gives the shared Chrome hand-off its own short budget, because the serve context has
// already ended by the time the server exits.
func leaveSharedChrome(mgr *session.Manager) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return mgr.LeaveSharedChrome(ctx)
}
