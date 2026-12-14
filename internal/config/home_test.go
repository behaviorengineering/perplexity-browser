package config

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestLoadFailsWhenHomeMissingAndDefaultsNeeded(t *testing.T) {
	orig := userHomeDir
	t.Cleanup(func() { userHomeDir = orig })
	sent := errors.New("no home")
	userHomeDir = func() (string, error) { return "", sent }
	t.Setenv("PERPLEXITY_BROWSER_USER_DATA_DIR", "")
	t.Setenv("PERPLEXITY_BROWSER_EXPORT_DIR", "")
	t.Setenv("PERPLEXITY_BROWSER_SESSIONS_DIR", "")
	t.Setenv("PERPLEXITY_BROWSER_STATE_PATH", "")
	_, err := Load()
	if !errors.Is(err, sent) {
		t.Fatalf("err=%v", err)
	}
}

func TestLoadOKWhenHomeMissingAndPathsSet(t *testing.T) {
	orig := userHomeDir
	t.Cleanup(func() { userHomeDir = orig })
	userHomeDir = func() (string, error) { return "", errors.New("no home") }
	dir := t.TempDir()
	t.Setenv("PERPLEXITY_BROWSER_USER_DATA_DIR", filepath.Join(dir, "profile"))
	t.Setenv("PERPLEXITY_BROWSER_EXPORT_DIR", filepath.Join(dir, "exports"))
	t.Setenv("PERPLEXITY_BROWSER_SESSIONS_DIR", filepath.Join(dir, "sessions"))
	t.Setenv("PERPLEXITY_BROWSER_STATE_PATH", filepath.Join(dir, "state.json"))
	t.Setenv("PERPLEXITY_BROWSER_SHARED_CHROME_DIR", filepath.Join(dir, "shared-chrome"))
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UserDataDir != filepath.Join(dir, "profile") {
		t.Fatalf("UserDataDir %q", cfg.UserDataDir)
	}
	if cfg.SharedChromeDir != filepath.Join(dir, "shared-chrome") {
		t.Fatalf("SharedChromeDir %q", cfg.SharedChromeDir)
	}
}

func TestLoadFailsWhenHomeMissingAndSharedChromeDirUnset(t *testing.T) {
	orig := userHomeDir
	t.Cleanup(func() { userHomeDir = orig })
	sent := errors.New("no home")
	userHomeDir = func() (string, error) { return "", sent }
	dir := t.TempDir()
	t.Setenv("PERPLEXITY_BROWSER_USER_DATA_DIR", filepath.Join(dir, "profile"))
	t.Setenv("PERPLEXITY_BROWSER_EXPORT_DIR", filepath.Join(dir, "exports"))
	t.Setenv("PERPLEXITY_BROWSER_SESSIONS_DIR", filepath.Join(dir, "sessions"))
	t.Setenv("PERPLEXITY_BROWSER_STATE_PATH", filepath.Join(dir, "state.json"))
	t.Setenv("PERPLEXITY_BROWSER_SHARED_CHROME_DIR", "")
	if _, err := Load(); !errors.Is(err, sent) {
		t.Fatalf("err=%v", err)
	}
}
