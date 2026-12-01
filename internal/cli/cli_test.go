package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecuteBareInvokePrintsAgentGuide(t *testing.T) {
	t.Parallel()
	var stdout, stderr strings.Builder
	code := Execute([]string{"perplexity-browser-mcp"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"AGENT OPERATING GUIDE",
		"serve",
		"version",
		"--dry-run",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.TrimSpace(stderr.String()) != "" {
		t.Fatalf("stderr %q", stderr.String())
	}
}

func TestExecuteVersion(t *testing.T) {
	t.Parallel()
	var stdout, stderr strings.Builder
	code := Execute([]string{"perplexity-browser-mcp", "version"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "perplexity-browser-mcp") {
		t.Fatalf("stdout %q", stdout.String())
	}
}

func TestExecuteUnknownCommand(t *testing.T) {
	t.Parallel()
	var stdout, stderr strings.Builder
	code := Execute([]string{"perplexity-browser-mcp", "nope"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit %d want 2 stderr %q stdout %q", code, stderr.String(), stdout.String())
	}
}

func TestExecuteInitDryRun(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var stdout, stderr strings.Builder
	code := Execute([]string{"perplexity-browser-mcp", "init", root, "--dry-run"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d stderr %q stdout %q", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "Would write:") {
		t.Fatalf("stdout %q", stdout.String())
	}
	persona := filepath.Join(root, ".cursor", "perplexity", "project-persona.md")
	if _, err := os.Stat(persona); !os.IsNotExist(err) {
		t.Fatalf("dry-run wrote %s: %v", persona, err)
	}
}
