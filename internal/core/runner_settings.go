package core

import (
	"reflect"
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

// noteRunnerSettings marks the tools' settings as changed, if the two configs
// differ in them.
func (c *Core) noteRunnerSettings(was, is *config.ProjectConfig) {
	if !reflect.DeepEqual(runnerSettings(was), runnerSettings(is)) {
		c.toolsStale.Store(true)
	}
}

// runnerStale reports that the tools still work with settings from before the
// last change: a turn is running, and the next one gets the new ones.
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
}
