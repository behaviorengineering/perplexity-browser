package session

import (
	"io"
	"log/slog"
	"time"

	"github.com/behaviorengineering/perplexity-browser/internal/config"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testNow() func() time.Time {
	return func() time.Time {
		return time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)
	}
}

func testManager(cfg config.Config) *Manager {
	return New(Options{Config: cfg, Log: testLogger(), Now: testNow()})
}
