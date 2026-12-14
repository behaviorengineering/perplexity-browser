package cdp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/behaviorengineering/perplexity-browser/internal/clients/outbound"
)

// LaunchConfig is the Chrome CDP auto-launch surface.
type LaunchConfig struct {
	UserDataDir string
	ChromeApp   string
	CDPURL      string
	StartURL    string
}

// Logger is the Info-only log surface LaunchChrome needs.
type Logger interface {
	Info(msg string, args ...any)
}

// LaunchChrome starts Chrome with remote debugging for the given profile, and returns its process id.
// Chrome runs in a process group of its own, because many MCP servers share it: a supervisor that stops
// the launching server's group must not take the shared Chrome with it.
func LaunchChrome(ctx context.Context, cfg LaunchConfig, log Logger) (int, error) {
	if err := outbound.RequireBound(ctx); err != nil {
		if errors.Is(err, outbound.ErrContextRequired) {
			return 0, newErr("LaunchChrome", CodeInvalid, "context is required", err)
		}
		return 0, newErr("LaunchChrome", CodeFailedPrecondition, "missing deadline", err)
	}
	if log == nil {
		return 0, newErr("LaunchChrome", CodeInvalid, "log is required", nil)
	}
	if err := os.MkdirAll(cfg.UserDataDir, 0o700); err != nil {
		return 0, newErr("LaunchChrome", CodeUnavailable, "create user data dir", err)
	}
	if cfg.ChromeApp == "" {
		return 0, newErr("LaunchChrome", CodeInvalid, "chrome binary path is empty", nil)
	}
	if _, err := os.Stat(cfg.ChromeApp); err != nil {
		return 0, newErr("LaunchChrome", CodeUnavailable, fmt.Sprintf("chrome binary %q", cfg.ChromeApp), err)
	}

	port, err := PortFromURL(cfg.CDPURL)
	if err != nil {
		return 0, err
	}

	args := []string{
		fmt.Sprintf("--remote-debugging-port=%d", port),
		fmt.Sprintf("--user-data-dir=%s", cfg.UserDataDir),
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-features=Translate",
	}
	startURL := strings.TrimSpace(cfg.StartURL)
	if startURL != "" {
		args = append(args, startURL)
	}

	cmd := exec.Command(cfg.ChromeApp, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	ownProcessGroup(cmd)
	if err := outbound.StartProcess(ctx, cmd); err != nil {
		if cmd.Process != nil {
			// The start reported an error after Chrome began, such as the budget running out mid-start.
			// Nothing would track this Chrome, so stop it now.
			err = errors.Join(err, cmd.Process.Kill())
		}
		return 0, newErr("LaunchChrome", CodeUnavailable, "start chrome", err)
	}
	pid := cmd.Process.Pid
	go func() {
		// Reap Chrome when it exits, so it never lingers as a zombie under this server.
		waitErr := cmd.Wait()
		log.Info("Chrome for CDP exited", "pid", pid, "err", waitErr)
	}()
	log.Info("launched Chrome for CDP", "chrome", cfg.ChromeApp, "pid", pid, "port", port, "profile", cfg.UserDataDir, "start_url", startURL)
	return pid, nil
}

// PortFromURL returns the remote-debugging port encoded in a CDP websocket/HTTP URL.
func PortFromURL(raw string) (int, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return 0, newErr("PortFromURL", CodeInvalid, fmt.Sprintf("parse CDP URL %q", raw), err)
	}
	host := u.Host
	if host == "" {
		return 0, newErr("PortFromURL", CodeInvalid, fmt.Sprintf("CDP URL %q has no host", raw), nil)
	}
	_, portStr, err := net.SplitHostPort(host)
	if err != nil {
		if strings.Contains(err.Error(), "missing port") {
			return 9222, nil
		}
		return 0, newErr("PortFromURL", CodeInvalid, fmt.Sprintf("CDP host %q", host), err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return 0, newErr("PortFromURL", CodeInvalid, fmt.Sprintf("invalid CDP port %q", portStr), nil)
	}
	return port, nil
}
