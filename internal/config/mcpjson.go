package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// MCPJSONName is the file name of the cross-tool MCP server manifest: the
// format Claude Code, Cursor and other MCP clients already read and write.
// Honoring it means a server someone configured for another agent works
// here without retyping it into .orchestra.yml.
const MCPJSONName = ".mcp.json"

// mcpJSONFile is the on-disk shape of .mcp.json.
type mcpJSONFile struct {
	MCPServers map[string]mcpJSONServer `json:"mcpServers"`
}

// mcpJSONServer is one entry — the union of the stdio and remote shapes
// every MCP client in this ecosystem uses. Exactly one of Command/URL is
// expected to be set; validateMCPTransport enforces that the same way it
// does for .orchestra.yml servers, once merged.
type mcpJSONServer struct {
	Command  string            `json:"command,omitempty"`
	Args     []string          `json:"args,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
	URL      string            `json:"url,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
	Disabled bool              `json:"disabled,omitempty"`
}

// LoadMCPJSON reads <projectRoot>/.mcp.json and returns its servers as
// MCPServerConfig. Returns (nil, nil) when the file does not exist — most
// projects won't have one, and that is not an error. A malformed file *is*
// an error: unlike a log line, a hand-edited config the user believes is
// active deserves to fail loudly rather than be silently skipped.
func LoadMCPJSON(projectRoot string) ([]MCPServerConfig, error) {
	path := filepath.Join(projectRoot, MCPJSONName)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", MCPJSONName, err)
	}
	return parseMCPJSON(data)
}

func parseMCPJSON(data []byte) ([]MCPServerConfig, error) {
	var f mcpJSONFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", MCPJSONName, err)
	}
	if len(f.MCPServers) == 0 {
		return nil, nil
	}
	out := make([]MCPServerConfig, 0, len(f.MCPServers))
	for name, s := range f.MCPServers {
		cfg := MCPServerConfig{
			Name:     name,
			URL:      s.URL,
			Env:      s.Env,
			Headers:  s.Headers,
			Disabled: s.Disabled,
		}
		if s.Command != "" {
			cfg.Command = append([]string{s.Command}, s.Args...)
		}
		out = append(out, cfg)
	}
	return out, nil
}

// MergeMCPServers combines the project's own mcp.servers (from
// .orchestra.yml, which Orchestra itself reads and writes) with servers
// discovered in .mcp.json (someone else's file, honored but not owned). A
// name already defined in own wins outright — .orchestra.yml is what an
// Orchestra user edits when they want to change a server's settings, and a
// silently-overridden field there would be confusing.
func MergeMCPServers(own, fromMCPJSON []MCPServerConfig) []MCPServerConfig {
	if len(fromMCPJSON) == 0 {
		return own
	}
	seen := make(map[string]bool, len(own))
	for _, s := range own {
		seen[s.Name] = true
	}
	merged := append([]MCPServerConfig(nil), own...)
	for _, s := range fromMCPJSON {
		if seen[s.Name] {
			continue
		}
		merged = append(merged, s)
	}
	return merged
}

// maskMCPJSONServers strips mcp.servers entries that exist only because
// Load() merged them in from .mcp.json, before data is written to
// configPath. .mcp.json is a foreign file Orchestra reads but does not
// own — exactly like the local and global config layers — and without this,
// every programmatic Save() (mcp add/remove, the TUI/VS Code settings
// round-trip) would silently copy someone else's server list into the
// committed .orchestra.yml.
//
// A name already listed in .orchestra.yml before this save is explicit —
// the user (or a prior `mcp add`) put it there on purpose — and is kept
// even if .mcp.json also defines it.
//
// loaded names the servers the config got from .mcp.json when it was loaded:
// the file may have changed since, and they are still not this one's.
func maskMCPJSONServers(configPath string, data []byte, loaded map[string]bool) ([]byte, error) {
	var disk, doc map[string]any
	if raw, err := os.ReadFile(configPath); err == nil {
		_ = yaml.Unmarshal(raw, &disk)
	}
	foreign := mcpJSONOwned(configPath, disk, loaded)
	if len(foreign) == 0 {
		return data, nil
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return data, nil // best-effort, matches maskGlobalConfig/maskLocalOverlay
	}
	dropServers(doc, foreign)
	out, err := yaml.Marshal(doc)
	if err != nil {
		return data, nil
	}
	return out, nil
}

// mcpJSONOwned names the servers of .mcp.json, as it is now and as it was when
// a config was loaded, that disk, the project's own file, does not list.
func mcpJSONOwned(configPath string, disk map[string]any, loaded ...map[string]bool) map[string]bool {
	owned := map[string]bool{}
	for _, names := range loaded {
		for name := range names {
			owned[name] = true
		}
	}
	if fromJSON, err := LoadMCPJSON(filepath.Dir(configPath)); err == nil {
		for _, s := range fromJSON {
			owned[s.Name] = true
		}
	}
	for _, entry := range serverEntries(disk) {
		if m, ok := entry.(map[string]any); ok {
			name, _ := m["name"].(string)
			delete(owned, name)
		}
	}
	return owned
}

func serverEntries(m map[string]any) []any {
	v, _ := getPath(m, []string{"mcp", "servers"})
	list, _ := v.([]any)
	return list
}

// dropServers takes the named entries out of mcp.servers, and the list with
// the last of them.
func dropServers(m map[string]any, names map[string]bool) {
	servers := serverEntries(m)
	if servers == nil {
		return
	}
	kept := make([]any, 0, len(servers))
	for _, entry := range servers {
		if s, ok := entry.(map[string]any); ok {
			if name, _ := s["name"].(string); names[name] {
				continue
			}
		}
		kept = append(kept, entry)
	}
	mcp := m["mcp"].(map[string]any)
	if len(kept) > 0 {
		mcp["servers"] = kept
		return
	}
	delete(mcp, "servers")
	if len(mcp) == 0 {
		delete(m, "mcp")
	}
}
