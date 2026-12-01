package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/behaviorengineering/perplexity-browser/internal/bootstrap"
)

func newInitCommand() *cobra.Command {
	var (
		project  string
		workflow string
		layout   string
		pack     string
		mode     string
		force    bool
		dryRun   bool
		yes      bool
	)
	cmd := &cobra.Command{
		Use:   "init [dir]",
		Short: "Scaffold .cursor/perplexity overlay (or docs/perplexity)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			repo := "."
			if len(args) > 0 {
				repo = args[0]
			}
			res, err := bootstrap.Init(bootstrap.Options{
				RepoRoot:    repo,
				ProjectName: project,
				WorkflowID:  workflow,
				Layout:      layout,
				PackSlug:    pack,
				Mode:        mode,
				Force:       force || yes,
				DryRun:      dryRun,
			})
			if err != nil {
				return exitErr(1, fmt.Errorf("init: %w", err))
			}
			out := cmd.OutOrStdout()
			if out == nil {
				out = os.Stdout
			}
			bootstrap.WriteHandoff(out, res)
			return nil
		},
	}
	cmd.Flags().StringVar(&project, "project", "", "project display name (default: repo directory name)")
	cmd.Flags().StringVar(&workflow, "workflow", "", "workflow id (default: <repo>-perplexity-research)")
	cmd.Flags().StringVar(&layout, "layout", bootstrap.LayoutCursor, "output layout: cursor (default) or docs")
	cmd.Flags().StringVar(&pack, "pack", "deep-research", "initial pack filename slug")
	cmd.Flags().StringVar(&mode, "mode", "deep", "Perplexity mode for the pack: deep or search")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite existing workflow and pack files")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print planned files without writing")
	cmd.Flags().BoolVar(&yes, "yes", false, "non-interactive confirm; overwrite existing files")
	return cmd
}
