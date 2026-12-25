package core

import (
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/tools"
)

// runnerSettings is what the config says of the tools' runner, for a new one
// and for the one that runs (tools.Runner.Reconfigure).
func runnerSettings(cfg *config.ProjectConfig) tools.RunnerSettings {
	return tools.RunnerSettings{
		ExecTimeout:        time.Duration(cfg.Exec.TimeoutS) * time.Second,
		ExecOutputLimit:    cfg.Exec.OutputLimitKB * 1024,
		ExecEnvPassthrough: cfg.Exec.EnvPassthrough,
		ShadowExec:         cfg.Exec.ShadowEnabled(),
		WebFetchTimeout:    time.Duration(cfg.Web.FetchTimeoutS) * time.Second,
		WebMaxContentBytes: cfg.Web.MaxContentBytes,
		WebSearch:          cfg.Web.Search,
		LSP:                cfg.LSP,
		Browser:            cfg.Browser,
		ArchLayers:         cfg.Architecture.Layers,
	}
}

// turnSettings are the ones a turn keeps to its end: of the config it is pinned
// to.
func turnSettings(cfg *config.ProjectConfig) *tools.RunnerSettings {
	s := runnerSettings(cfg)
	return &s
}

// noteRunnerSettings gives the tools' runner what a published config says of
// it. The turns have settings of their own, so only the language servers and
// the browser wait until none runs (toolsStale).
func (c *Core) noteRunnerSettings(cfg *config.ProjectConfig) {
	if c.tools != nil {
		c.toolsStale.Store(c.tools.Adopt(runnerSettings(cfg)))
	}
}

// runnerStale reports that the last change of the language servers or of the
// browser waits: turns are running, and each uses the ones there are.
func (c *Core) runnerStale() bool {
	return c != nil && c.coreState != nil && c.toolsStale.Load()
}

// applyToolsRuntime hands the tools' runner everything of the config that it
// keeps. The caller holds runMu exclusively: no turn is running.
func (c *Core) applyToolsRuntime() {
	c.applyEmbedRuntime()
	if c == nil || c.tools == nil || c.cfg == nil {
		return
	}
	c.tools.Reconfigure(runnerSettings(c.cfg))
	c.toolsStale.Store(false)
}
