package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// BacklogConfig is where the project keeps its own tasks (internal/backlog).
// The person chooses the place once for a project; a model does not change it.
//
// Validate does not judge the values: a project opens whatever is written
// here, with its tasks in the folder they have until a place is chosen. It
// works in a workspace that is not trusted too, for it starts nothing and leads
// nowhere out of the project.
type BacklogConfig struct {
	Dir    string `yaml:"dir,omitempty"`    // empty: no place has been chosen yet
	Prefix string `yaml:"prefix,omitempty"` // of a task's number; empty: worked out
}

// ReadBacklog is the backlog section as Load would give it, read from the files
// as they are now and at a fraction of its cost: another window may have moved
// the tasks since this one loaded its settings. A fault in some other setting
// is no error here.
func ReadBacklog(configPath string) (BacklogConfig, error) {
	merged := map[string]any{}
	for _, path := range []string{GlobalConfigPath(), configPath, localOverlayPath(configPath)} {
		if path == "" {
			continue
		}
		data, err := readFileRetry(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return BacklogConfig{}, fmt.Errorf("read %s: %w", filepath.Base(path), err)
		}
		layer, err := parseLayer(filepath.Base(path), data)
		if err != nil {
			return BacklogConfig{}, err
		}
		if section, ok := layer["backlog"]; ok {
			deepMergeMaps(merged, map[string]any{"backlog": section})
		}
	}
	data, err := yaml.Marshal(merged)
	if err != nil {
		return BacklogConfig{}, err
	}
	var out struct {
		Backlog BacklogConfig `yaml:"backlog"`
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return BacklogConfig{}, fmt.Errorf("the backlog settings cannot be read: %w", err)
	}
	return out.Backlog, nil
}
