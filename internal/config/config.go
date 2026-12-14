// Package config loads env-based settings for the Perplexity browser MCP.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var userHomeDir = os.UserHomeDir

// Config holds runtime paths and timeouts.
type Config struct {
	UserDataDir string
	ExportDir   string
	SessionID   string
	SessionsDir string
	StatePath   string // legacy single-file state (migrated into sessions/default.json)
	BaseURL     string
	// WarmupURL is opened on browser cold-start before navigating to BaseURL
	// (helps some Cloudflare / bot walls). Empty disables warmup.
	WarmupURL        string
	Headless         bool
	DefaultTimeoutMS int
	SearchTimeoutMS  int
	PollMS           int
	PollFastMS       int
	StablePolls      int
	AnswerMaxChars   int
	Channel          string
	CDPURL           string
	CDPAutoLaunch    bool
	// SharedChromeDir holds, per CDP port, the slots of the servers using the shared Chrome and the record of
	// a Chrome a server launched, so the last server to leave can stop it.
	SharedChromeDir string
	ChromeApp       string
	LogPrompts      bool
}

func envUnset(key string) bool {
	return strings.TrimSpace(os.Getenv(key)) == ""
}

func needsHomeDir() bool {
	return envUnset("PERPLEXITY_BROWSER_USER_DATA_DIR") ||
		envUnset("PERPLEXITY_BROWSER_EXPORT_DIR") ||
		envUnset("PERPLEXITY_BROWSER_SESSIONS_DIR") ||
		envUnset("PERPLEXITY_BROWSER_STATE_PATH") ||
		envUnset("PERPLEXITY_BROWSER_SHARED_CHROME_DIR")
}

// Load reads environment variables with defaults from the technical appendix.
func Load() (Config, error) {
	home, err := userHomeDir()
	if err != nil && needsHomeDir() {
		return Config{}, fmt.Errorf("config: user home directory: %w", err)
	}
	root := filepath.Join(home, ".perplexity-browser-mcp")

	return Config{
		UserDataDir:      envOr("PERPLEXITY_BROWSER_USER_DATA_DIR", filepath.Join(root, "profile")),
		ExportDir:        envOr("PERPLEXITY_BROWSER_EXPORT_DIR", filepath.Join(root, "exports")),
		StatePath:        envOr("PERPLEXITY_BROWSER_STATE_PATH", filepath.Join(root, "state.json")),
		SessionID:        sanitizeSessionIDEnv(envOr("PERPLEXITY_BROWSER_SESSION_ID", "default")),
		SessionsDir:      envOr("PERPLEXITY_BROWSER_SESSIONS_DIR", filepath.Join(root, "sessions")),
		BaseURL:          envOr("PERPLEXITY_BROWSER_BASE_URL", "https://www.perplexity.ai"),
		WarmupURL:        loadWarmupURL(),
		Headless:         envBool("PERPLEXITY_BROWSER_HEADLESS", false),
		DefaultTimeoutMS: envInt("PERPLEXITY_BROWSER_DEFAULT_TIMEOUT_MS", 900_000),
		SearchTimeoutMS:  envInt("PERPLEXITY_BROWSER_SEARCH_TIMEOUT_MS", 180_000),
		PollMS:           envInt("PERPLEXITY_BROWSER_POLL_MS", 800),
		PollFastMS:       envInt("PERPLEXITY_BROWSER_POLL_FAST_MS", 350),
		StablePolls:      envInt("PERPLEXITY_BROWSER_STABLE_POLLS", 2),
		AnswerMaxChars:   envInt("PERPLEXITY_BROWSER_ANSWER_MAX_CHARS", 120_000),
		Channel:          strings.TrimSpace(os.Getenv("PERPLEXITY_BROWSER_CHANNEL")),
		CDPURL:           strings.TrimSpace(os.Getenv("PERPLEXITY_BROWSER_CDP_URL")),
		CDPAutoLaunch:    envBool("PERPLEXITY_BROWSER_CDP_AUTO_LAUNCH", true),
		SharedChromeDir:  envOr("PERPLEXITY_BROWSER_SHARED_CHROME_DIR", filepath.Join(root, "shared-chrome")),
		ChromeApp:        envOr("PERPLEXITY_BROWSER_CHROME_APP", defaultChromeApp()),
		LogPrompts:       envBool("PERPLEXITY_BROWSER_LOG_PROMPTS", false),
	}, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// loadWarmupURL defaults to Google. Set PERPLEXITY_BROWSER_WARMUP_URL to off/none/0/false to disable.
func loadWarmupURL() string {
	v := strings.TrimSpace(os.Getenv("PERPLEXITY_BROWSER_WARMUP_URL"))
	if v == "" {
		return "https://www.google.com"
	}
	switch strings.ToLower(v) {
	case "0", "false", "no", "off", "none", "disable", "disabled":
		return ""
	default:
		return v
	}
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	switch strings.ToLower(v) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func sanitizeSessionIDEnv(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "default"
	}
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "._-")
	if out == "" {
		return "default"
	}
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}
