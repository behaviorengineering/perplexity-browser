package session

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// startStandIn starts a long sleep that stands in for Chrome, and reaps it when the test ends.
func startStandIn(t *testing.T) (*exec.Cmd, <-chan error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("stand-in uses sleep")
	}
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start stand-in: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Logf("kill stand-in: %v", err)
		}
	})
	return cmd, done
}

// exited reports whether the stand-in ended within wait.
func exited(done <-chan error, wait time.Duration) bool {
	select {
	case <-done:
		return true
	case <-time.After(wait):
		return false
	}
}

func shareCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestShareLastServerStopsLaunchedChrome(t *testing.T) {
	ctx := shareCtx(t)
	dir := t.TempDir()
	chrome, done := startStandIn(t)

	first := newChromeShare(dir, 9222)
	second := newChromeShare(dir, 9222)
	if err := first.hold(ctx); err != nil {
		t.Fatalf("first hold: %v", err)
	}
	if err := first.recordLaunch(ctx, chrome.Process.Pid); err != nil {
		t.Fatalf("record launch: %v", err)
	}
	if err := second.hold(ctx); err != nil {
		t.Fatalf("second hold: %v", err)
	}

	stopped, err := first.leave(ctx)
	if err != nil || stopped {
		t.Fatalf("first leave = %v, %v; want false, nil while the second server holds a slot", stopped, err)
	}
	select {
	case <-done:
		t.Fatal("Chrome stopped while another server was still using it")
	default:
	}

	stopped, err = second.leave(ctx)
	if err != nil || !stopped {
		t.Fatalf("second leave = %v, %v; want true, nil for the last server", stopped, err)
	}
	if !exited(done, 2*time.Second) {
		t.Fatal("Chrome still running after the last server left")
	}
	if _, err := os.Stat(filepath.Join(dir, "9222", launchRecordName)); !os.IsNotExist(err) {
		t.Fatalf("launch record still there after the stop: %v", err)
	}
}

func TestShareLeavesHandStartedChromeRunning(t *testing.T) {
	ctx := shareCtx(t)
	_, done := startStandIn(t)
	only := newChromeShare(t.TempDir(), 9222)
	if err := only.hold(ctx); err != nil {
		t.Fatalf("hold: %v", err)
	}
	stopped, err := only.leave(ctx)
	if err != nil || stopped {
		t.Fatalf("leave = %v, %v; want false, nil with no launch record", stopped, err)
	}
	if exited(done, 500*time.Millisecond) {
		t.Fatal("a Chrome no server launched was stopped")
	}
}

func TestShareSkipsReusedPID(t *testing.T) {
	ctx := shareCtx(t)
	dir := t.TempDir()
	chrome, done := startStandIn(t)
	only := newChromeShare(dir, 9222)
	if err := only.hold(ctx); err != nil {
		t.Fatalf("hold: %v", err)
	}
	stale := []byte(`{"pid":` + strconv.Itoa(chrome.Process.Pid) + `,"create_time_ms":1}`)
	if err := os.WriteFile(filepath.Join(dir, "9222", launchRecordName), stale, 0o600); err != nil {
		t.Fatalf("write stale record: %v", err)
	}
	stopped, err := only.leave(ctx)
	if err != nil || stopped {
		t.Fatalf("leave = %v, %v; want false, nil when the pid belongs to another process", stopped, err)
	}
	if exited(done, 500*time.Millisecond) {
		t.Fatal("a process that reused Chrome's pid was stopped")
	}
	if _, err := os.Stat(filepath.Join(dir, "9222", launchRecordName)); !os.IsNotExist(err) {
		t.Fatalf("stale launch record kept: %v", err)
	}
}

func TestShareServerThatNeverConnectedStopsNothing(t *testing.T) {
	ctx := shareCtx(t)
	dir := t.TempDir()
	chrome, done := startStandIn(t)
	launcher := newChromeShare(dir, 9222)
	if err := launcher.recordLaunch(ctx, chrome.Process.Pid); err != nil {
		t.Fatalf("record launch: %v", err)
	}
	idle := newChromeShare(dir, 9222)
	stopped, err := idle.leave(ctx)
	if err != nil || stopped {
		t.Fatalf("leave = %v, %v; want false, nil for a server that never held a slot", stopped, err)
	}
	if exited(done, 500*time.Millisecond) {
		t.Fatal("a server that never used Chrome stopped it")
	}
}

func TestShareRequiresContext(t *testing.T) {
	s := newChromeShare(t.TempDir(), 9222)
	//nolint:staticcheck // a nil context is the case under test
	if err := s.hold(nil); err == nil {
		t.Fatal("hold(nil) returned no error")
	}
	//nolint:staticcheck // a nil context is the case under test
	if _, err := s.leave(nil); err == nil {
		t.Fatal("leave(nil) returned no error")
	}
}
