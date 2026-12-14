//go:build !windows

package cdp

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

type discardLog struct{}

func (discardLog) Info(string, ...any) {}

func TestLaunchChromeRunsInItsOwnProcessGroup(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "chrome")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexec sleep 30\n"), 0o700); err != nil {
		t.Fatalf("write fake chrome: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	pid, err := LaunchChrome(ctx, LaunchConfig{
		UserDataDir: filepath.Join(dir, "profile"),
		ChromeApp:   fake,
		CDPURL:      "http://127.0.0.1:9333",
	}, discardLog{})
	if err != nil {
		t.Fatalf("LaunchChrome: %v", err)
	}
	t.Cleanup(func() {
		if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && err != syscall.ESRCH {
			t.Logf("kill fake chrome: %v", err)
		}
	})
	pgid, err := syscall.Getpgid(pid)
	if err != nil {
		t.Fatalf("Getpgid: %v", err)
	}
	if pgid != pid {
		t.Fatalf("Chrome's process group is %d, want its own (%d)", pgid, pid)
	}
	if own := syscall.Getpgrp(); pgid == own {
		t.Fatalf("Chrome shares the server's process group %d", own)
	}
}
