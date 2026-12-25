package core

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/mcp"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// ReplaceMCP hot-swaps the MCP manager and rebinds tools.Runner. The caller
// holds runMu exclusively: a turn calls the servers this closes. mcp.list
// goes on answering while the new ones start.
func (c *Core) ReplaceMCP(ctx context.Context, mcpCfg config.MCPConfig) []string {
	if c == nil {
		return nil
	}
	old := c.mcpServers()
	c.setMCPServers(nil, nil)
	if old != nil {
		old.Close()
	}
	if len(mcpCfg.Servers) == 0 {
		if c.tools != nil {
			c.tools.SetMCPCaller(nil)
		}
		return nil
	}
	mgr, startErrs := mcp.NewManager(ctx, mcpCfg, c.workspaceRoot, c.mcpHooks())
	var warnings []string
	for _, err := range startErrs {
		warnings = append(warnings, err.Error())
	}
	c.setMCPServers(mgr, mcp.StartErrorsByServer(startErrs))
	if c.tools != nil {
		if mgr != nil && !mgr.IsEmpty() {
			c.tools.SetMCPCaller(c.mcpCaller(mgr))
		} else {
			c.tools.SetMCPCaller(nil)
		}
	}
	return warnings
}

func (c *Core) setMCPServers(mgr *mcp.Manager, startErrs map[string]string) {
	c.mcpMu.Lock()
	defer c.mcpMu.Unlock()
	c.mcpManager, c.mcpStartErrs = mgr, startErrs
}

func (c *Core) mcpViews() []MCPServerView {
	c = c.pinned()
	c.mcpMu.RLock()
	mgr, startErrs := c.mcpManager, c.mcpStartErrs
	c.mcpMu.RUnlock()
	runtime := map[string]mcp.ServerStatus{}
	if mgr != nil {
		for _, s := range mgr.RuntimeStatuses() {
			runtime[s.Name] = s
		}
	}
	out := make([]MCPServerView, 0, len(c.cfg.MCP.Servers))
	for _, srv := range c.cfg.MCP.Servers {
		v := MCPServerView{
			Name:           srv.Name,
			Command:        append([]string(nil), srv.Command...),
			URL:            srv.URL,
			BearerTokenEnv: srv.BearerTokenEnv,
			OAuth:          srv.OAuth != nil,
			Env:            cloneStringMap(srv.Env),
			Disabled:       srv.Disabled,
			CallTimeoutS:   srv.CallTimeoutS,
			AllowedTools:   append([]string(nil), srv.AllowedTools...),
			MissingEnv:     missingEnv(srv),
			Status:         "stopped",
		}
		if srv.Disabled {
			v.Status = "disabled"
		} else if rs, ok := runtime[srv.Name]; ok {
			if rs.Dead {
				v.Status = "error"
				v.Error = "subprocess dead"
			} else {
				v.Status = "running"
				v.ToolCount = rs.ToolCount
				v.Tools = append([]string(nil), rs.Tools...)
			}
		} else if errMsg, ok := startErrs[srv.Name]; ok {
			v.Status = "error"
			v.Error = errMsg
		} else if len(srv.Command) == 0 && srv.URL == "" {
			v.Status = "error"
			v.Error = "command is empty"
		}
		out = append(out, v)
	}
	return out
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func serverFromParams(p MCPServerParams) config.MCPServerConfig {
	srv := config.MCPServerConfig{
		Name:           strings.TrimSpace(p.Name),
		Command:        append([]string(nil), p.Command...),
		URL:            strings.TrimSpace(p.URL),
		BearerTokenEnv: strings.TrimSpace(p.BearerTokenEnv),
		Headers:        cloneStringMap(p.Headers),
		Env:            cloneStringMap(p.Env),
		Disabled:       p.Disabled,
		CallTimeoutS:   p.CallTimeoutS,
		AllowedTools:   slices.Clone(p.AllowedTools), // nil when not sent, see updatedServer
	}
	if p.OAuth != nil && *p.OAuth {
		srv.OAuth = &config.MCPServerOAuthConfig{}
	}
	return srv
}

// updatedServer is old with what the params say. They have no word for what a
// server may ask of the user, and may leave out how a remote one is reached;
// that stays. A command takes the place of an address, and another address
// that of the old one with what opened it: a token is for the host it was
// given to. An allow-list that is not sent stays too: only an empty one
// allows every tool.
func updatedServer(old, params config.MCPServerConfig) config.MCPServerConfig {
	if params.AllowedTools == nil {
		params.AllowedTools = old.AllowedTools
	}
	if len(params.Command) > 0 || (params.URL != "" && params.URL != old.URL) {
		params.AllowSampling, params.AllowElicitation = old.AllowSampling, old.AllowElicitation
		return params
	}
	switch {
	case params.BearerTokenEnv != "" && params.OAuth != nil:
		// Both were asked for: the config's own check says why not.
		old.BearerTokenEnv, old.OAuth = params.BearerTokenEnv, params.OAuth
	case params.BearerTokenEnv != "":
		old.BearerTokenEnv, old.OAuth = params.BearerTokenEnv, nil
	case params.OAuth != nil:
		old.BearerTokenEnv = ""
		if old.OAuth == nil {
			old.OAuth = params.OAuth
		}
	}
	if len(params.Headers) > 0 {
		old.Headers = params.Headers
	}
	old.Env, old.Disabled = params.Env, params.Disabled
	old.CallTimeoutS, old.AllowedTools = params.CallTimeoutS, params.AllowedTools
	return old
}

func persistDefaultTrue(persist *bool) bool {
	if persist == nil {
		return true
	}
	return *persist
}

// mayStart is the one gate before a request makes an MCP server run or connect:
// none does in a workspace the user has not trusted, whoever asks. again
// lets through what such a workspace starts by itself, the servers of the
// user's own config, for a change that starts all of them again.
//
// It asks the files, not the config in effect: trust may have been taken back
// from outside meanwhile.
func (c *Core) mayStart(servers []config.MCPServerConfig, again bool) error {
	path := c.configFilePath()
	fail := func(err error) error { return protocol.NewError(protocol.ExecFailed, err.Error(), nil) }
	st, err := config.WorkspaceTrustStatus(path)
	if err != nil {
		return fail(err)
	}
	if st.Trusted {
		return nil
	}
	var own []config.MCPServerConfig
	if again {
		cfg, err := config.Load(path)
		if err != nil {
			return fail(err)
		}
		own = cfg.MCP.Servers
	}
	for _, srv := range servers {
		if !srv.Disabled && !slices.ContainsFunc(own, func(o config.MCPServerConfig) bool { return reflect.DeepEqual(o, srv) }) {
			return fail(fmt.Errorf("MCP server %q is not started: this workspace is not trusted. Trust it first, in the settings or with `orchestra trust`", srv.Name))
		}
	}
	return nil
}

// changeMCP is every change to the configured servers: edit works on a copy of
// the config, the servers restart on what it left, and the config is published
// and saved with them. A running turn is calling these servers, so the change
// is refused while there is one.
func (c *Core) changeMCP(ctx context.Context, persist *bool, edit func(cfg *config.ProjectConfig) error) (persisted bool, warnings []string, err error) {
	defer c.working()()
	release, err := c.exclusively(ctx, "change the MCP servers")
	if err != nil {
		return false, nil, err
	}
	defer release()
	e, err := c.newConfigEdit()
	if err != nil {
		return false, nil, err
	}
	if err := edit(e.cfg); err != nil {
		return false, nil, err
	}
	// Before the servers restart on it: a refused change leaves them as they are.
	if err := c.mayStart(e.cfg.MCP.Servers, true); err != nil {
		return false, nil, err
	}
	if err := e.check(persistDefaultTrue(persist)); err != nil {
		return false, nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	warnings = c.ReplaceMCP(ctx, e.cfg.MCP)
	persisted, err = e.commit(persistDefaultTrue(persist))
	if err != nil && c.pinned().cfg != e.cfg { // refused after all: the servers with it
		c.ReplaceMCP(ctx, e.was.cfg.MCP)
	}
	if err != nil {
		return false, nil, protocol.NewError(protocol.ExecFailed, "failed to persist mcp config: "+err.Error(), nil)
	}
	return persisted, warnings, nil
}

// MCPList returns configured servers with runtime status. Read-only, outside
// runMu: the settings UI lists servers while an agent turn is in flight.
func (c *Core) MCPList(_ MCPListParams) (*MCPListResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	return &MCPListResult{Servers: c.mcpViews()}, nil
}

// MCPUpsert adds/updates a server, persists, and hot-reloads MCP.
func (c *Core) MCPUpsert(ctx context.Context, params MCPUpsertParams) (*MCPUpsertResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	srv := serverFromParams(params.Server)
	if srv.Name == "" {
		return nil, protocol.NewError(protocol.InvalidParams, "server.name is required", nil)
	}
	if strings.Contains(srv.Name, ":") {
		return nil, protocol.NewError(protocol.InvalidParams, "server.name must not contain ':'", nil)
	}
	persisted, warnings, err := c.changeMCP(ctx, params.Persist, func(cfg *config.ProjectConfig) error {
		servers := cfg.MCP.Servers
		at := slices.IndexFunc(servers, func(s config.MCPServerConfig) bool { return s.Name == srv.Name })
		if len(srv.Command) == 0 && srv.URL == "" && (at < 0 || servers[at].URL == "") {
			return protocol.NewError(protocol.InvalidParams, "server.command or server.url is required", nil)
		}
		if at < 0 {
			cfg.MCP.Servers = append(servers, srv)
		} else {
			servers[at] = updatedServer(servers[at], srv)
			if said := params.Server.OAuth; said != nil && !*said {
				servers[at].OAuth = nil
			}
		}
		if err := cfg.ValidateMCPOnly(); err != nil {
			return protocol.NewError(protocol.InvalidParams, err.Error(), nil)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &MCPUpsertResult{Servers: c.mcpViews(), Persisted: persisted, Warnings: warnings}, nil
}

// MCPDelete removes a server by name.
func (c *Core) MCPDelete(ctx context.Context, params MCPDeleteParams) (*MCPDeleteResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return nil, protocol.NewError(protocol.InvalidParams, "name is required", nil)
	}
	persisted, warnings, err := c.changeMCP(ctx, params.Persist, func(cfg *config.ProjectConfig) error {
		next := make([]config.MCPServerConfig, 0, len(cfg.MCP.Servers))
		for _, s := range cfg.MCP.Servers {
			if s.Name != name {
				next = append(next, s)
			}
		}
		if len(next) == len(cfg.MCP.Servers) {
			return protocol.NewError(protocol.InvalidParams, "mcp server not found", map[string]any{"name": name})
		}
		cfg.MCP.Servers = next
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &MCPDeleteResult{Servers: c.mcpViews(), Persisted: persisted, Warnings: warnings}, nil
}

// MCPSetDisabled toggles disabled for a named server.
func (c *Core) MCPSetDisabled(ctx context.Context, params MCPSetDisabledParams) (*MCPSetDisabledResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return nil, protocol.NewError(protocol.InvalidParams, "name is required", nil)
	}
	persisted, warnings, err := c.changeMCP(ctx, params.Persist, func(cfg *config.ProjectConfig) error {
		for i := range cfg.MCP.Servers {
			if cfg.MCP.Servers[i].Name == name {
				cfg.MCP.Servers[i].Disabled = params.Disabled
				return nil
			}
		}
		return protocol.NewError(protocol.InvalidParams, "mcp server not found", map[string]any{"name": name})
	})
	if err != nil {
		return nil, err
	}
	return &MCPSetDisabledResult{Servers: c.mcpViews(), Persisted: persisted, Warnings: warnings}, nil
}

// MCPTest connects temporarily and lists the server's tools, those its
// allow-list leaves out too. It serves none of the server's own requests, so
// one that may ask for the model or for the user is not told that it can.
func (c *Core) MCPTest(ctx context.Context, params MCPTestParams) (*MCPTestResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	var srv config.MCPServerConfig
	if params.Server != nil {
		srv = serverFromParams(*params.Server)
	} else {
		name := strings.TrimSpace(params.Name)
		if name == "" {
			return nil, protocol.NewError(protocol.InvalidParams, "name or server is required", nil)
		}
		found := false
		for _, s := range c.cfg.MCP.Servers {
			if s.Name == name {
				srv = s
				found = true
				break
			}
		}
		if !found {
			return nil, protocol.NewError(protocol.InvalidParams, "mcp server not found", map[string]any{"name": name})
		}
	}
	if srv.Name == "" {
		return nil, protocol.NewError(protocol.InvalidParams, "server.name is required", nil)
	}
	if len(srv.Command) == 0 && strings.TrimSpace(srv.URL) == "" {
		return &MCPTestResult{OK: false, Name: srv.Name, Error: "command is empty"}, nil
	}

	asked := srv
	asked.Disabled = false // it is started all the same
	if err := c.mayStart([]config.MCPServerConfig{asked}, false); err != nil {
		return nil, err
	}

	missing := missingEnv(srv)
	start := time.Now()
	client, err := mcp.Connect(ctx, srv, c.workspaceRoot)
	if err != nil {
		return &MCPTestResult{
			OK:         false,
			Name:       srv.Name,
			Error:      err.Error(),
			Elapsed:    time.Since(start).Round(time.Millisecond).String(),
			MissingEnv: missing,
		}, nil
	}
	defer func() { _ = client.Close() }()
	return &MCPTestResult{
		OK:         true,
		Name:       srv.Name,
		Tools:      client.AllToolNames(),
		Elapsed:    time.Since(start).Round(time.Millisecond).String(),
		MissingEnv: missing,
	}, nil
}

// missingEnv names the variables srv refers to that are empty or not set here,
// sorted.
func missingEnv(srv config.MCPServerConfig) []string {
	var names []string
	look := func(name string) string {
		if strings.TrimSpace(os.Getenv(name)) == "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
		return ""
	}
	if srv.BearerTokenEnv != "" {
		look(srv.BearerTokenEnv)
	}
	if srv.URL == "" { // only a program is given env
		for _, value := range srv.Env {
			os.Expand(value, look)
		}
	}
	slices.Sort(names)
	return names
}

// The wire types of this file live in protocol/wire (ARCH-4); the aliases
// keep the package's names.
type (
	MCPDeleteParams      = wire.MCPDeleteParams
	MCPDeleteResult      = wire.MCPDeleteResult
	MCPListParams        = wire.MCPListParams
	MCPListResult        = wire.MCPListResult
	MCPServerParams      = wire.MCPServerParams
	MCPServerView        = wire.MCPServerView
	MCPSetDisabledParams = wire.MCPSetDisabledParams
	MCPSetDisabledResult = wire.MCPSetDisabledResult
	MCPTestParams        = wire.MCPTestParams
	MCPTestResult        = wire.MCPTestResult
	MCPUpsertParams      = wire.MCPUpsertParams
	MCPUpsertResult      = wire.MCPUpsertResult
)
