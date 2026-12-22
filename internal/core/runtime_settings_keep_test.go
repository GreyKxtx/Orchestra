package core_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
)

func coreWithConfig(t *testing.T, edit func(*config.ProjectConfig)) (*core.Core, func() *config.ProjectConfig) {
	t.Helper()
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	cfg.ProjectRoot = root
	cfg.LLM.Provider, cfg.LLM.APIBase, cfg.LLM.Model = "vllm", "http://127.0.0.1:9/v1", "m"
	edit(cfg)
	path := filepath.Join(root, ".orchestra.yml")
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	c, err := core.New(root, core.Options{LLMClient: stubLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, func() *config.ProjectConfig {
		t.Helper()
		saved, err := config.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
}

// The settings panel edits a part of a server. What it has no field for used
// to be erased by its Save, and a server reached by URL could not be saved.
func TestMCPUpsert_KeepsWhatTheParamsCannotSay(t *testing.T) {
	remote := config.MCPServerConfig{
		Name: "remote", URL: "https://mcp.example.com/mcp", BearerTokenEnv: "REMOTE_TOKEN",
		Headers: map[string]string{"X-Team": "core"}, AllowElicitation: true, Disabled: true,
	}
	local := config.MCPServerConfig{Name: "local", Command: []string{"old"}, AllowSampling: true, Disabled: true}
	c, saved := coreWithConfig(t, func(cfg *config.ProjectConfig) {
		cfg.MCP.Servers = []config.MCPServerConfig{remote, local}
	})
	upsert := func(p core.MCPServerParams) *core.MCPUpsertResult {
		t.Helper()
		p.Disabled = true
		res, err := c.MCPUpsert(context.Background(), core.MCPUpsertParams{Server: p})
		if err != nil {
			t.Fatalf("upsert %s: %v", p.Name, err)
		}
		return res
	}

	res := upsert(core.MCPServerParams{Name: "remote", CallTimeoutS: 7, AllowedTools: []string{"search"}})
	if got := res.Servers[0].URL; got != remote.URL {
		t.Errorf("the view's url = %q", got)
	}
	upsert(core.MCPServerParams{Name: "local", Command: []string{"new", "--flag"}})

	remote.CallTimeoutS, remote.AllowedTools = 7, []string{"search"}
	local.Command = []string{"new", "--flag"}
	remote.Command = []string{} // as the file has it
	if got := saved().MCP.Servers; !reflect.DeepEqual(got, []config.MCPServerConfig{remote, local}) {
		t.Fatalf("saved servers:\n%#v\nwant\n%#v", got, []config.MCPServerConfig{remote, local})
	}

	// A command given to a server that had an address replaces the address.
	upsert(core.MCPServerParams{Name: "remote", Command: []string{"run-it"}})
	want := config.MCPServerConfig{
		Name: "remote", Command: []string{"run-it"}, AllowedTools: []string{"search"}, AllowElicitation: true, Disabled: true,
	}
	if got := saved().MCP.Servers[0]; !reflect.DeepEqual(got, want) {
		t.Fatalf("switched to a command:\n%#v\nwant\n%#v", got, want)
	}
}

func TestMCPUpsert_AServerNeedsACommandOrAnAddress(t *testing.T) {
	c, _ := coreWithConfig(t, func(cfg *config.ProjectConfig) {
		cfg.MCP.Servers = []config.MCPServerConfig{{Name: "local", Command: []string{"x"}, Disabled: true}}
	})
	for _, name := range []string{"new", "local"} {
		if _, err := c.MCPUpsert(context.Background(), core.MCPUpsertParams{Server: core.MCPServerParams{Name: name}}); err == nil {
			t.Errorf("%s was saved without a command", name)
		}
	}
}

// An empty "Max tokens" is the model's own limit; the old number stayed.
func TestRuntimeConfigureLLM_ClearsTheTokenLimit(t *testing.T) {
	c, saved := coreWithConfig(t, func(cfg *config.ProjectConfig) { cfg.LLM.MaxTokens = 1234 })
	none := 0
	if _, err := c.RuntimeConfigureLLM(context.Background(), core.RuntimeConfigureLLMParams{Provider: "vllm", Model: "m", MaxTokens: &none}); err != nil {
		t.Fatal(err)
	}
	if got := saved(); got.LLM.MaxTokens != 0 || got.Providers["vllm"].MaxTokens != 0 {
		t.Fatalf("max_tokens = %d, the provider's %d", got.LLM.MaxTokens, got.Providers["vllm"].MaxTokens)
	}
}
