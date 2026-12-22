package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
	"github.com/orchestra/orchestra/llm"
)

type silentLLM struct{}

func (silentLLM) Complete(context.Context, llm.CompleteRequest) (*llm.CompleteResponse, error) {
	return &llm.CompleteResponse{}, nil
}
func (silentLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

// noProbe is a context for initProject that is already over: the one thing
// init does with it is look for a model server on this machine.
func noProbe() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

// The other side of the trust check: someone who sets up their own project
// and goes on changing it is never asked to trust it. Each step saves the way
// the clients do, and the project is opened again after it.
func TestTheOrdinaryFlowAsksForTrustNever(t *testing.T) {
	ctx := context.Background()
	homes := map[string]string{
		"nothing set up yet":      "",
		"a key of the user's":     "llm:\n  provider: openai\n  api_base: https://api.openai.com/v1\n  model: gpt-5\n  api_key: sk-user-openai\n",
		"providers of the user's": "providers:\n  anthropic:\n    provider: anthropic\n    api_base: https://api.anthropic.com\n    api_key: sk-user-ant\n  openai:\n    provider: openai\n    api_base: https://api.openai.com/v1\n    api_key: sk-user-openai\n",
	}
	configure := func(p core.RuntimeConfigureLLMParams) func(*core.Core, string) error {
		return func(c *core.Core, _ string) error { _, err := c.RuntimeConfigureLLM(ctx, p); return err }
	}
	steps := []struct {
		name string
		do   func(c *core.Core, path string) error
	}{
		{"open", func(*core.Core, string) error { return nil }},
		{"a local model", configure(core.RuntimeConfigureLLMParams{Provider: "lmstudio", APIBase: "http://127.0.0.1:1234/v1", Model: "qwen3"})},
		{"a server in the network", configure(core.RuntimeConfigureLLMParams{Provider: "vllm", APIBase: "http://192.168.1.20:8000/v1", Model: "qwen2.5-coder-7b"})},
		{"a provider with a key", configure(core.RuntimeConfigureLLMParams{Provider: "anthropic", APIKey: "sk-typed-ant", Model: "claude-opus-5-5"})},
		{"another model of it", func(c *core.Core, _ string) error {
			_, err := c.RuntimeSetModel(ctx, core.RuntimeSetModelParams{Provider: "anthropic", Model: "claude-sonnet-5-5"})
			return err
		}},
		{"another provider with a key", configure(core.RuntimeConfigureLLMParams{Provider: "openrouter", APIBase: "https://openrouter.ai/api/v1", APIKey: "sk-or-v1-typed", Model: "x/y"})},
		{"shell on", func(_ *core.Core, path string) error { return config.SetShellAllowed(path, true) }},
		{"a timeout", func(_ *core.Core, path string) error {
			cfg, err := config.Load(path)
			if err != nil {
				return err
			}
			cfg.Exec.TimeoutS = 99
			return config.Save(path, cfg)
		}},
		{"an MCP server", func(_ *core.Core, path string) error {
			return config.SetMCPServer(path, config.MCPServerConfig{Name: "notes", Command: []string{"no-such-program"}, Disabled: true})
		}},
		{"commands without asking", func(_ *core.Core, path string) error {
			cfg, err := config.Load(path)
			if err != nil {
				return err
			}
			no := false
			cfg.Exec.Confirm, cfg.Exec.Allow = &no, []string{"go"}
			return config.Save(path, cfg)
		}},
		{"back to the local model", configure(core.RuntimeConfigureLLMParams{Provider: "lmstudio", APIBase: "http://127.0.0.1:1234/v1", Model: "qwen3"})},
		{"shell off", func(_ *core.Core, path string) error { return config.SetShellAllowed(path, false) }},
	}
	for name, global := range homes {
		t.Run(name, func(t *testing.T) {
			enforceTrust(t)
			t.Setenv("ORCHESTRA_LSP_AUTO_INSTALL", "false")
			for _, v := range []string{"ORCHESTRA_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "OPENROUTER_API_KEY", "VLLM_API_KEY", "LMSTUDIO_API_KEY"} {
				t.Setenv(v, "") // restored after the test
				_ = os.Unsetenv(v)
			}
			if global != "" {
				p := filepath.Join(os.Getenv("HOME"), ".orchestra", "config.yml")
				if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(global), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := initProject(noProbe(), root, InitOptions{}); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, ".orchestra.yml")
			for _, step := range steps {
				c, err := core.New(root, core.Options{LLMClient: silentLLM{}})
				if err != nil {
					t.Fatalf("%s: %v", step.name, err)
				}
				err = step.do(c, path)
				_ = c.Close()
				if err != nil {
					t.Fatalf("%s: %v", step.name, err)
				}
				cfg, err := config.Load(path)
				if err != nil {
					t.Fatalf("after %s: %v", step.name, err)
				}
				if tr := cfg.Trust(); !tr.Trusted || len(tr.Ignored) > 0 {
					t.Fatalf("after %q the user is asked to trust their own project: %+v", step.name, tr)
				}
			}
			cfg, err := config.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Exec.TimeoutS != 99 || cfg.Exec.Confirm == nil || *cfg.Exec.Confirm || len(cfg.MCP.Servers) != 1 {
				t.Errorf("settings were lost on the way: %+v, %d servers", cfg.Exec, len(cfg.MCP.Servers))
			}
			if cfg.LLM.Provider != "lmstudio" || cfg.LLM.APIBase != "http://127.0.0.1:1234/v1" || cfg.LLM.APIKey != "" {
				t.Errorf("the model in the end: %s %s, key set %v", cfg.LLM.Provider, cfg.LLM.APIBase, cfg.LLM.APIKey != "")
			}
		})
	}
}
