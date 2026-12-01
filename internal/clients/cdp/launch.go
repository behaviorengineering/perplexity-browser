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

// LaunchChrome starts Chrome with remote debugging for the given profile.
func LaunchChrome(ctx context.Context, cfg LaunchConfig, log Logger) error {
	if err := outbound.RequireBound(ctx); err != nil {
		if errors.Is(err, outbound.ErrContextRequired) {
			return newErr("LaunchChrome", CodeInvalid, "context is required", err)
		}
		return newErr("LaunchChrome", CodeFailedPrecondition, "missing deadline", err)
	}
	if log == nil {
		return newErr("LaunchChrome", CodeInvalid, "log is required", nil)
	}
	if err := os.MkdirAll(cfg.UserDataDir, 0o700); err != nil {
		return newErr("LaunchChrome", CodeUnavailable, "create user data dir", err)
	}
	if cfg.ChromeApp == "" {
		return newErr("LaunchChrome", CodeInvalid, "chrome binary path is empty", nil)
	}
	if _, err := os.Stat(cfg.ChromeApp); err != nil {
		return newErr("LaunchChrome", CodeUnavailable, fmt.Sprintf("chrome binary %q", cfg.ChromeApp), err)
	}

	port, err := PortFromURL(cfg.CDPURL)
	if err != nil {
		return err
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
	if err := outbound.StartProcess(ctx, cmd); err != nil {
		return newErr("LaunchChrome", CodeUnavailable, "start chrome", err)
	}
	log.Info("launched Chrome for CDP", "chrome", cfg.ChromeApp, "port", port, "profile", cfg.UserDataDir, "start_url", startURL)
	return nil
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
