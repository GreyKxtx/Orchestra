package config

import (
	"errors"
	"fmt"

	"gopkg.in/yaml.v3"
)

// GatedBlock names settings that act only in a trusted project.
type GatedBlock string

const (
	GatedHooks       GatedBlock = "hooks"
	GatedLSPServers  GatedBlock = "lsp.servers"
	GatedAllowRules  GatedBlock = "permissions.allow"
	GatedBrowserEval GatedBlock = "browser.allow_eval"
)

// ErrNotTrusted is why a gated block cannot be changed.
var ErrNotTrusted = errors.New("this project is not trusted: look at what it wants to run and trust it first (orchestra trust)")

// MayChange says whether the block may be changed here. In a project that is
// not trusted what the user set would wait with what the repository brought,
// and trusting the one would trust the other. A project with nothing to trust
// is trusted: the save records the user's first hook with it.
func (c *ProjectConfig) MayChange(b GatedBlock) error {
	if !c.trust.Enforced || c.trust.Trusted {
		return nil
	}
	return fmt.Errorf("%s cannot be changed: %w", b, ErrNotTrusted)
}

// ProjectBlocks are the hooks, language servers and permission rules the
// project's own files have, in effect or not. They are for display: what is in
// effect is the config Load gives.
type ProjectBlocks struct {
	Hooks   HooksConfig
	Servers []LSPServerConfig
	Rules   []PermissionRule
}

// ReadProjectBlocks reads .orchestra.yml with .orchestra.local.yml over it, as
// they are written: no variable is read and nothing is started. A file that is
// not there has nothing.
func ReadProjectBlocks(configPath string) (ProjectBlocks, error) {
	l, err := readLayers(configPath)
	if err != nil {
		return ProjectBlocks{}, err
	}
	data, err := mergeLocalOverlay(l.localData, l.projectData, false)
	if err != nil {
		return ProjectBlocks{}, err
	}
	var file struct {
		Hooks HooksConfig `yaml:"hooks"`
		LSP   struct {
			Servers []LSPServerConfig `yaml:"servers"`
		} `yaml:"lsp"`
		Permissions PermissionsConfig `yaml:"permissions"`
	}
	if err := yaml.Unmarshal(data, &file); err != nil {
		return ProjectBlocks{}, fmt.Errorf("failed to parse config file: %w", err)
	}
	return ProjectBlocks{Hooks: file.Hooks, Servers: file.LSP.Servers, Rules: file.Permissions.Rules}, nil
}
