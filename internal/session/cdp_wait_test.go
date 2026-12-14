package session

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
)

func TestWaitForStartingChromeIsBoundedByItsOwnLimit(t *testing.T) {
	mgr := New(Options{
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now: time.Now,
		WaitCDP: func(ctx context.Context, _ string) error {
			<-ctx.Done() // no Chrome answers
			return ctx.Err()
		},
	})
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute) // a research call's budget
	defer cancel()
	start := time.Now()
	if mgr.waitForStartingChrome(ctx) {
		t.Fatal("reported a Chrome when none answered")
	}
	if took := time.Since(start); took > cdpStartingWait+2*time.Second {
		t.Fatalf("waited %s, want about %s", took, cdpStartingWait)
	}
}
