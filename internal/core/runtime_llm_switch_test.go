package core_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
)

const openAIProject = "project_root: .\nllm:\n  provider: openai\n  api_base: https://api.openai.com/v1\n  model: gpt-5\n  api_key: ${OPENAI_API_KEY}\n"

func switchCore(t *testing.T, yml string) (*core.Core, string) {
	t.Helper()
	for _, name := range []string{"ORCHESTRA_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "VLLM_API_KEY"} {
		t.Setenv(name, "") // restored after the test
		_ = os.Unsetenv(name)
	}
	root := t.TempDir()
	path := filepath.Join(root, ".orchestra.yml")
	for name, body := range map[string]string{".orchestra.yml": yml, config.EnvFileName: "OPENAI_API_KEY=sk-openai\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := config.TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	c, err := core.New(root, core.Options{LLMClient: stubLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, path
}

// Choosing Anthropic in a project on OpenAI, the way the panel does it: the
// OpenAI key stays where it was, and nothing of OpenAI's goes to Anthropic.
func TestSwitchingProvidersKeepsEachKeyWithItsProvider(t *testing.T) {
	ctx := context.Background()
	const entry = "providers:\n  anthropic:\n    provider: anthropic\n    api_base: https://api.anthropic.com\n    api_key: ${ANTHROPIC_API_KEY}\n"
	cases := map[string]struct {
		yml    string
		choose func(c *core.Core) error
		key    string
	}{
		"key typed with the model": {openAIProject, func(c *core.Core) error {
			_, err := c.RuntimeConfigureLLM(ctx, core.RuntimeConfigureLLMParams{Provider: "anthropic", APIKey: "sk-ant", Model: "claude-opus-5-5"})
			return err
		}, "sk-ant"},
		"key first, model after": {openAIProject, func(c *core.Core) error {
			if _, err := c.RuntimeConfigureLLM(ctx, core.RuntimeConfigureLLMParams{Provider: "anthropic", APIKey: "sk-ant"}); err != nil {
				return err
			}
			_, err := c.RuntimeSetModel(ctx, core.RuntimeSetModelParams{Provider: "anthropic", Model: "claude-opus-5-5"})
			return err
		}, "sk-ant"},
		"no key yet, set model": {openAIProject + entry, func(c *core.Core) error {
			_, err := c.RuntimeSetModel(ctx, core.RuntimeSetModelParams{Provider: "anthropic", Model: "claude-opus-5-5"})
			return err
		}, ""},
		"no key yet, configure": {openAIProject + entry, func(c *core.Core) error {
			_, err := c.RuntimeConfigureLLM(ctx, core.RuntimeConfigureLLMParams{Provider: "anthropic", Model: "claude-opus-5-5"})
			return err
		}, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c, path := switchCore(t, tc.yml)
			if err := tc.choose(c); err != nil {
				t.Fatal(err)
			}
			live, err := c.RuntimeGetLLM(core.RuntimeGetLLMParams{})
			if err != nil {
				t.Fatal(err)
			}
			if live.APIKeySet != (tc.key != "") || live.APIBase != "https://api.anthropic.com" {
				t.Errorf("running: key set %v (%s), base %s", live.APIKeySet, live.APIKeyHint, live.APIBase)
			}
			env, _ := os.ReadFile(filepath.Join(filepath.Dir(path), config.EnvFileName))
			if !strings.Contains(string(env), "OPENAI_API_KEY=sk-openai\n") {
				t.Errorf("the OpenAI key is gone:\n%s", env)
			}
			got, err := config.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if got.LLM.Provider != "anthropic" || got.LLM.APIBase != "https://api.anthropic.com" || got.LLM.APIKey != tc.key || got.Providers["anthropic"].APIKey != tc.key {
				t.Errorf("reloaded: %s %s %q, entry %q", got.LLM.Provider, got.LLM.APIBase, got.LLM.APIKey, got.Providers["anthropic"].APIKey)
			}
		})
	}
}

// Going back to the first provider does not ask for its key again.
func TestSwitchingBackFindsTheKeyAgain(t *testing.T) {
	ctx := context.Background()
	c, path := switchCore(t, openAIProject)
	if _, err := c.RuntimeConfigureLLM(ctx, core.RuntimeConfigureLLMParams{Provider: "anthropic", APIKey: "sk-ant", Model: "claude-opus-5-5"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RuntimeSetModel(ctx, core.RuntimeSetModelParams{Provider: "openai", Model: "gpt-5"}); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.LLM.APIKey != "sk-openai" || got.LLM.APIBase != "https://api.openai.com/v1" {
		t.Fatalf("reloaded: %s %q", got.LLM.APIBase, got.LLM.APIKey)
	}
	env, _ := os.ReadFile(filepath.Join(filepath.Dir(path), config.EnvFileName))
	if string(env) != "OPENAI_API_KEY=sk-openai\nANTHROPIC_API_KEY=sk-ant\n" {
		t.Fatalf("%s:\n%s", config.EnvFileName, env)
	}
}

// A provider that cannot be used is refused before anything changes.
func TestConfigureLLM_ARefusedSwitchChangesNothing(t *testing.T) {
	c, _ := switchCore(t, openAIProject)
	_, err := c.RuntimeConfigureLLM(context.Background(), core.RuntimeConfigureLLMParams{Provider: "nowhere", Model: "m"})
	if err == nil {
		t.Fatal("a provider without an address was accepted")
	}
	live, err := c.RuntimeGetLLM(core.RuntimeGetLLMParams{})
	if err != nil {
		t.Fatal(err)
	}
	if live.Provider != "openai" || live.APIBase != "https://api.openai.com/v1" || live.Model != "gpt-5" {
		t.Fatalf("running: %+v", live)
	}
}
