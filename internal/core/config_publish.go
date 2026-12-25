package core

import (
	"fmt"
	"os"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/projectcheck"
)

// putConfig publishes cfg, and with it its rules about the project's structure:
// a turn that runs keeps its other settings, but is judged by these from its
// next call on. Every change of the published config goes through here. beside,
// if given, is what has to change in the same moment; it runs under cfgMu.
//
// The caller keeps other writers out. The rules are made before cfgMu is taken,
// which is held across no file I/O; handing them over takes no lock.
func (c *Core) putConfig(cfg *config.ProjectConfig, beside func()) {
	rules := architectureOf(c.tools.WorkspaceRoot(), cfg)
	c.cfgMu.Lock()
	defer c.cfgMu.Unlock()
	c.root.cfg = cfg
	c.tools.SetArchitecture(rules)
	c.tools.SetMovedRoot(!samePath(cfg.ProjectRoot, c.tools.WorkspaceRoot()))
	if beside != nil {
		beside()
	}
}

// architectureOf are the rules cfg brings. What could not be read is said and
// stops nothing: the settings' own rules hold.
func architectureOf(root string, cfg *config.ProjectConfig) arch.Rules {
	rules, err := projectcheck.RulesFor(root, cfg.Architecture)
	if err != nil {
		fmt.Fprintf(os.Stderr, "orchestra: the rules of the project's structure: %v\n", err)
	}
	return rules
}
