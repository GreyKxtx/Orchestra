package config

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/patch/fsutil"
	"gopkg.in/yaml.v3"
)

// What a project cannot take from its user.
//
// Every other list in the config replaces the one it inherits. A list that
// forbids does not: `exec.deny: []` in a cloned repository used to lift the
// denies in the user's ~/.orchestra/config.yml, with no trust asked — a
// deny list is not a dangerous setting, its absence is.

var (
	execDenyPath        = []string{"exec", "deny"}
	permissionRulesPath = []string{"permissions", "rules"}
	patchDirPath        = []string{"apply", "patch_dir"}
)

// projectSets reports whether one of the workspace's own files sets the key.
func (l configLayers) projectSets(path []string) bool {
	for _, layer := range []map[string]any{l.project, l.local} {
		if v, ok := getPath(layer, path); ok && v != nil {
			return true
		}
	}
	return false
}

// DefaultPatchDir is where patches are exported when apply.patch_dir is unset.
const DefaultPatchDir = ".orchestra/patches"

// PatchExportDir is apply.patch_dir as an absolute directory for the project
// at root, or an error when it may not be written.
//
// The key comes with the repository, and an export writes there and prunes old
// ones, so it has to stay inside the project, links resolved, trusted or not:
// `../mine` wrote into and deleted from a directory of the user's. Only an
// absolute path in the user's own ~/.orchestra/config.yml may point elsewhere,
// like the path a caller names for one export; a relative one there still
// means a place in the project, which a link in the project must not move.
func (c *ProjectConfig) PatchExportDir(root string) (string, error) {
	dir, users := DefaultPatchDir, false
	if c != nil && strings.TrimSpace(c.Apply.PatchDir) != "" {
		dir, users = strings.TrimSpace(c.Apply.PatchDir), c.userPatchDir
	}
	if users && filepath.IsAbs(dir) {
		return filepath.Clean(dir), nil
	}
	abs, _, err := fsutil.ResolveInWorkspace(root, dir)
	if err != nil {
		return "", fmt.Errorf("apply.patch_dir %q is not a directory inside the project, and patches are exported nowhere else: "+
			"change it, name one export's file yourself (--output-patch <path>), or set an absolute apply.patch_dir in ~/.orchestra/%s: %w",
			dir, GlobalConfigName, err)
	}
	return abs, nil
}

// keepDenies adds to the merged config what the merge would have replaced:
// every layer's exec.deny, and the user's own permission rules.
func (c *ProjectConfig) keepDenies(l configLayers) error {
	c.addedDenies = map[string]bool{}
	for _, layer := range []map[string]any{l.global, l.project, l.local} {
		v, _ := getPath(layer, execDenyPath)
		list, _ := v.([]any)
		for _, e := range list {
			name := fmt.Sprint(e)
			if e == nil || slices.Contains(c.Exec.Deny, name) {
				continue
			}
			c.Exec.Deny = append(c.Exec.Deny, name)
			c.addedDenies[name] = true
		}
	}

	v, ok := getPath(l.global, permissionRulesPath)
	if !ok {
		return nil
	}
	data, err := yaml.Marshal(v)
	if err != nil {
		return fmt.Errorf("%s: permissions.rules: %w", GlobalConfigName, err)
	}
	var rules []PermissionRule
	if err := yaml.Unmarshal(data, &rules); err != nil {
		return fmt.Errorf("%s: permissions.rules: %w", GlobalConfigName, err)
	}
	for i := range rules {
		rules[i].User = true
	}
	c.Permissions.Rules = append(c.Permissions.Rules, rules...)
	return nil
}

// dropKeptDenies takes the additions of keepDenies and keepBoundaries out of a
// config about to be saved.
func (c *ProjectConfig) dropKeptDenies() {
	if len(c.addedBoundaries) > 0 {
		c.Architecture.Deny = slices.DeleteFunc(slices.Clone(c.Architecture.Deny), c.inherited)
	}
	if len(c.addedDenies) > 0 {
		c.Exec.Deny = slices.DeleteFunc(slices.Clone(c.Exec.Deny), func(d string) bool { return c.addedDenies[d] })
	}
	if slices.ContainsFunc(c.Permissions.Rules, func(r PermissionRule) bool { return r.User }) {
		c.Permissions.Rules = slices.DeleteFunc(slices.Clone(c.Permissions.Rules), func(r PermissionRule) bool { return r.User })
	}
}

// The user's shell switch.
//
// The TUI's "shell · allow" was written to .orchestra.yml as ui.allow_exec:
// one person's choice for their own machine, in a file everyone who clones
// the project gets, where it answered their shell consents too. It is kept
// next to the workspace's trust instead, in the user's own directory.
const (
	shellAllow = "allow"
	shellAsk   = "ask"
)

// SetShellAllowed records whether shell commands run unasked in the workspace
// configPath belongs to.
func SetShellAllowed(configPath string, on bool) error {
	state := shellAsk
	if on {
		state = shellAllow
	}
	if err := updateTrustStore(configPath, func(e trustedEntry) trustedEntry {
		e.Shell = state
		return e
	}); err != nil {
		return fmt.Errorf("shell switch: %w", err)
	}
	return nil
}

// ShellAllowed reports whether shell commands run unasked: the user's own
// switch when they set it, else ui.allow_exec of the config as loaded — the
// user's global one, or a trusted project's.
func (c *ProjectConfig) ShellAllowed(configPath string) bool {
	switch readTrustStore().Workspaces[workspaceKey(configPath)].Shell {
	case shellAllow:
		return true
	case shellAsk:
		return false
	}
	return c.UI.AllowExec
}

// DropShellAllowed takes ui.allow_exec out of the project's file on the next
// Save and reports whether there was one: once the user has set their own
// switch the key decides nothing, and left there it goes on asking for trust.
func (c *ProjectConfig) DropShellAllowed() bool {
	key := []string{"ui", "allow_exec"}
	isKey := func(p []string) bool { return slices.Equal(p, key) }
	had := c.UI.AllowExec || slices.ContainsFunc(c.untrustedLeaves, isKey)
	c.UI.AllowExec = false
	c.untrustedLeaves = slices.DeleteFunc(slices.Clone(c.untrustedLeaves), isKey)
	return had
}
