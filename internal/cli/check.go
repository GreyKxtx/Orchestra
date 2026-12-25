package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/projectcheck"
	"github.com/spf13/cobra"
)

var checkFlags struct {
	json, all bool
	accept    string
	reason    string
}

var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "Show the project's state: what is wrong with it, by criterion",
	Long: `Checks the project by algorithms alone — no model is asked and nothing of the
project is run — and shows what it found: circles of dependencies and which
import is cheapest to break, modules everything goes through, functions too
heavy to change, dependencies against architecture.layers of .orchestra.yml or
across a boundary of its architecture.deny.

The first check is what later ones are compared with, so what a change made
worse stands apart as new. --accept <id> marks a finding as meant. Of a crossing
that was seen before and whose file is gone it says that it was deleted.`,
	Args: cobra.NoArgs,
	RunE: runCheck,
}

func init() {
	checkCmd.Flags().BoolVar(&checkFlags.json, "json", false, "Print the report as JSON")
	checkCmd.Flags().BoolVar(&checkFlags.all, "all", false, "Print every finding, not the worst ten of a kind")
	checkCmd.Flags().StringVar(&checkFlags.accept, "accept", "", "Mark the finding with this id as meant")
	checkCmd.Flags().StringVar(&checkFlags.reason, "reason", "", "Why the finding is meant (with --accept)")
	rootCmd.AddCommand(checkCmd)
}

func runCheck(cmd *cobra.Command, _ []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cfg, err := config.Load(filepath.Join(cwd, ".orchestra.yml"))
	if err != nil {
		return fmt.Errorf("config: %w (run 'orchestra init' first)", err)
	}
	if checkFlags.accept != "" {
		if err := projectcheck.Accept(cfg.ProjectRoot, checkFlags.accept, checkFlags.reason); err != nil {
			return err
		}
		_, err := fmt.Fprintf(cmd.OutOrStdout(), "Accepted %s.\n", checkFlags.accept)
		return err
	}
	if checkFlags.reason != "" {
		return fmt.Errorf("--reason goes with --accept")
	}
	rules, err := projectcheck.RulesFor(cfg.ProjectRoot, cfg.Architecture)
	if err != nil {
		return err
	}
	store, err := openGraph(cfg.ProjectRoot, cmd.ErrOrStderr())
	if err != nil {
		return err
	}
	defer store.Close()
	r, err := projectcheck.Run(cmd.Context(), projectcheck.Options{
		Graph: ckg.NewOrchestratorWithIgnores(store, cfg.ProjectRoot, cfg.ExcludeDirs),
		Root:  cfg.ProjectRoot,
		Rules: rules,
	})
	if err != nil {
		return err
	}
	if checkFlags.json {
		enc := json.NewEncoder(cmd.OutOrStdout())
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	}
	most := 10
	if checkFlags.all {
		most = 0
	}
	return projectcheck.WriteText(cmd.OutOrStdout(), r, most)
}
