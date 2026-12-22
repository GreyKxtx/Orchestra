package mcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

// StartError is why one configured server is not running.
type StartError struct {
	Server string
	Err    error
}

func (e *StartError) Error() string { return fmt.Sprintf("mcp server %q: %v", e.Server, e.Err) }
func (e *StartError) Unwrap() error { return e.Err }

// StartErrorsByServer is what NewManager's errors say, by server name.
func StartErrorsByServer(errs []error) map[string]string {
	out := map[string]string{}
	for _, err := range errs {
		var se *StartError
		if errors.As(err, &se) {
			out[se.Server] = err.Error()
		}
	}
	return out
}

// ServerReport is one configured server as Probe found it.
type ServerReport struct {
	Name     string
	Disabled bool
	// Tools are its tools as the agent sees them, named mcp:<server>:<tool>.
	Tools []llm.ToolDef
	// Err is why it did not start.
	Err error
}

// Probe starts the configured servers, asks each for its tools and stops
// them. The reports are in the config's order: `orchestra mcp list-tools` and
// the TUI's test of a server both read them.
func Probe(ctx context.Context, cfg config.MCPConfig, workDir string) []ServerReport {
	mgr, errs := NewManager(ctx, cfg, workDir)
	defer mgr.Close()

	failed := map[string]error{}
	for _, err := range errs {
		var se *StartError
		if errors.As(err, &se) {
			failed[se.Server] = se.Err
		}
	}
	tools := map[string][]llm.ToolDef{}
	for _, def := range mgr.ListToolDefs() {
		if server, _, err := parseMCPToolName(def.Function.Name); err == nil {
			tools[server] = append(tools[server], def)
		}
	}
	out := make([]ServerReport, 0, len(cfg.Servers))
	for _, srv := range cfg.Servers {
		r := ServerReport{Name: srv.Name, Disabled: srv.Disabled}
		if !srv.Disabled {
			r.Tools, r.Err = tools[srv.Name], failed[srv.Name]
		}
		out = append(out, r)
	}
	return out
}
