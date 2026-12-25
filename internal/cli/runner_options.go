package cli

import (
	"os"
	"path/filepath"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
	"github.com/orchestra/orchestra/internal/projectcheck"
	"github.com/orchestra/orchestra/internal/tools"
)

// cliRunnerOptions is the Runner every CLI run builds from the project config.
// allowBrowser must be the run's --allow-browser: the browser client it adds is
// what lets the browser.* tools the agent offers on that flag actually run.
func cliRunnerOptions(cfg *config.ProjectConfig, dryRun, allowBrowser bool) (tools.RunnerOptions, error) {
	rules, err := projectcheck.RulesFor(cfg.ProjectRoot, cfg.Architecture)
	if err != nil {
		return tools.RunnerOptions{}, err
	}
	return tools.RunnerOptions{
		ExcludeDirs:        cfg.ExcludeDirs,
		ExecTimeout:        time.Duration(cfg.Exec.TimeoutS) * time.Second,
		ExecOutputLimit:    cfg.Exec.OutputLimitKB * 1024,
		ExecEnvPassthrough: cfg.Exec.EnvPassthrough,
		Architecture:       rules,
		ShadowExec:         cfg.Exec.ShadowEnabled(),
		WebFetchTimeout:    time.Duration(cfg.Web.FetchTimeoutS) * time.Second,
		WebMaxContentBytes: cfg.Web.MaxContentBytes,
		WebSearch:          cfg.Web.Search,
		LSP:                cfg.LSP,
		DryRun:             dryRun,
		Browser:            cfg.Browser,
		AllowBrowser:       allowBrowser,
		Embed:              cfg.ResolvedEmbed(),
	}, nil
}

// keepRecords has runner protect what only its own tool changes in the project
// cfg was loaded for: a run without a core protects what a core would.
func keepRecords(runner *tools.Runner, cfg *config.ProjectConfig) {
	dir, err := os.Getwd() // where the settings were loaded from
	if err != nil {
		dir = cfg.ProjectRoot
	}
	refresh := func() {
		runner.SetRecords(core.ProjectRecords(cfg.ProjectRoot, filepath.Join(dir, ".orchestra.yml"), cfg))
	}
	refresh()
	runner.OnRecordsDue(refresh)
}
