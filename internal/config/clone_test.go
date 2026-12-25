package config

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/orchestra/orchestra/llm"
)

// What a settings change does to a clone — every write of the core's settings
// RPCs, and the save — leaves the original as it was: turns read it meanwhile.
func TestClone_ChangesDoNotReachTheOriginal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("USERPROFILE", filepath.Join(dir, "home"))
	t.Setenv("CLONE_TEST_KEY", "secret")
	path := filepath.Join(dir, ".orchestra.yml")
	if err := os.WriteFile(path, []byte(`project_root: .
exclude_dirs: [dist]
llm:
  provider: vllm
  api_base: http://127.0.0.1:9/v1
  api_key: ${CLONE_TEST_KEY}
  model: m
  extra_body: {num_ctx: 20000}
  model_presets: {m: {num_ctx: 20000}}
providers:
  other: {provider: vllm, api_base: "http://127.0.0.1:9/v1", model: o, extra_body: {num_ctx: 8000}}
agents:
  - {name: reviewer, system_prompt: review}
architecture:
  layers: [web, store]
  deny: [{from: web, to: store}]
orchestra:
  tiers: [{name: focused, provider: other, model: o}]
`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MCP.Servers = []MCPServerConfig{{Name: "docs", Command: []string{"x"}}}
	before, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	refs := len(cfg.envRefs)

	next := cfg.Clone()
	if got, _ := yaml.Marshal(next); string(got) != string(before) {
		t.Fatalf("the clone differs from the original:\n%s\n---\n%s", got, before)
	}
	next.ExcludeDirs[0] = "vendor"
	next.LLM.Model = "n"
	llm.ApplyDiscoveredLimits(&next.LLM, llm.ModelLimits{ContextTokens: 4096})
	p := next.Providers["other"]
	p.APIKey = "typed"
	llm.ApplyDiscoveredLimits(&p, llm.ModelLimits{ContextTokens: 4096})
	next.Providers["other"] = p
	next.Providers["new"] = LLMConfig{Provider: "new"}
	next.Agents[0].SystemPrompt = "changed"
	next.MCP.Servers[0].Disabled = true
	next.Orchestra.Tiers[0].Model = "changed"
	next.Architecture.Layers[0] = "changed"
	next.Architecture.Deny[0].Why = "changed"
	if err := next.MoveKeysToEnvFile(); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, next); err != nil {
		t.Fatal(err)
	}

	after, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("changing the clone changed the original:\n%s\n--- was\n%s", after, before)
	}
	if len(cfg.envRefs) != refs {
		t.Fatalf("the original has %d env references, had %d", len(cfg.envRefs), refs)
	}
	// The clone still knows which keys came from the environment.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		LLM struct {
			APIKey string `yaml:"api_key"`
		} `yaml:"llm"`
	}
	if err := yaml.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.LLM.APIKey != "${CLONE_TEST_KEY}" {
		t.Fatalf("the clone saved the key as %q, want the reference", saved.LLM.APIKey)
	}
}
