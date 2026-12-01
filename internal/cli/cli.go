// Package cli is the perplexity-browser-mcp command entry (thin main wires here).
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// Version is set by GoReleaser via -ldflags -X github.com/behaviorengineering/perplexity-browser/internal/cli.Version=...
var Version = "dev"

type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	if e == nil {
		return "cli: <nil>"
	}
	if e.err != nil {
		return e.err.Error()
	}
	return fmt.Sprintf("exit %d", e.code)
}

func (e *exitError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func exitErr(code int, err error) error {
	return &exitError{code: code, err: err}
}

// Run dispatches Cobra commands. Bare invoke prints the agent operating guide.
func Run(args []string) int {
	return Execute(args, os.Stdout, os.Stderr)
}

// Execute runs the Cobra tree with injectable stdout/stderr.
func Execute(args []string, stdout, stderr io.Writer) int {
	root := newRoot(stdout, stderr)
	if len(args) > 1 {
		root.SetArgs(args[1:])
	} else {
		root.SetArgs(nil)
	}
	if err := root.Execute(); err != nil {
		fmt.Fprintf(stderr, "perplexity-browser-mcp: %v\n", err)
		var ee *exitError
		if errors.As(err, &ee) && ee != nil {
			return ee.code
		}
		if isUnknownCommand(err) {
			_ = root.Usage()
			return 2
		}
		return 1
	}
	return 0
}

func newRoot(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "perplexity-browser-mcp",
		Short:         "Headed Playwright MCP for Perplexity Pro",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, _ = fmt.Fprint(cmd.OutOrStdout(), agentOperatingGuide())
			return nil
		},
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetHelpCommand(&cobra.Command{
		Use:   "help [command]",
		Short: "Show help for a command",
		RunE: func(c *cobra.Command, args []string) error {
			return root.Help()
		},
	})
	root.AddCommand(newServeCommand())
	root.AddCommand(newInitCommand())
	root.AddCommand(newVersionCommand())
	return root
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "perplexity-browser-mcp %s\n", Version)
			return nil
		},
	}
}

func isUnknownCommand(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "unknown command") || strings.Contains(s, "unknown flag")
}
