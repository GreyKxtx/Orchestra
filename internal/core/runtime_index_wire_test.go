package core_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
)

// coreWithEmbed is a project whose embeddings have an endpoint and a key of
// their own, with auto-explore off.
func coreWithEmbed(t *testing.T) (*core.Core, string) {
	t.Helper()
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	cfg.ProjectRoot = root
	cfg.LLM.APIBase = "http://127.0.0.1:9/v1"
	cfg.LLM.Model = "m"
	cfg.Limits.MaxFiles = 30
	off := false
	cfg.Embed = config.EmbedConfig{
		APIBase:             "http://127.0.0.1:8/v1",
		APIKey:              "embed-only-key",
		Model:               "embed-model",
		BatchSize:           7,
		SemanticAutoExplore: &off,
	}
	path := filepath.Join(root, ".orchestra.yml")
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	c, err := core.New(root, core.Options{LLMClient: stubLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, path
}

func rawResult(t *testing.T, v any) map[string]any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The clients read these names; asserting on the Go struct would not see them.
func TestIndexResultsUseTheNamesTheClientsRead(t *testing.T) {
	c, _ := coreWithEmbed(t)
	status, err := c.IndexStatus(core.IndexStatusParams{})
	if err != nil {
		t.Fatal(err)
	}
	persist := false
	configured, err := c.IndexConfigure(context.Background(), core.IndexConfigureParams{Persist: &persist})
	if err != nil {
		t.Fatal(err)
	}
	for name, result := range map[string]any{"index.status": status, "index.configure": configured} {
		raw := rawResult(t, result)
		limits, _ := raw["limits"].(map[string]any)
		if limits["max_files"] != float64(30) {
			t.Errorf("%s limits = %v", name, limits)
		}
		embed, _ := raw["embed"].(map[string]any)
		if embed["model"] != "embed-model" || embed["batch_size"] != float64(7) {
			t.Errorf("%s embed = %v", name, embed)
		}
		if on, ok := embed["semantic_auto_explore"].(bool); !ok || on {
			t.Errorf("%s semantic_auto_explore = %v, want false", name, embed["semantic_auto_explore"])
		}
		if _, ok := embed["api_key"]; ok {
			t.Errorf("%s carries an api_key field", name)
		}
	}
}

func TestSavingRolesAndIndexKeepsTheEmbedEndpoint(t *testing.T) {
	on, off, n := true, false, 4
	cases := map[string]func(c *core.Core) error{
		"verify":       orchestra(core.RuntimeConfigureOrchestraParams{WorkerVerifyEnabled: &off}),
		"llm verify":   orchestra(core.RuntimeConfigureOrchestraParams{WorkerLLMVerifyEnabled: &on}),
		"retries":      orchestra(core.RuntimeConfigureOrchestraParams{MaxWorkerRetries: &n}),
		"verify retry": orchestra(core.RuntimeConfigureOrchestraParams{MaxWorkerVerifyRetries: &n}),
		"default tier": orchestra(core.RuntimeConfigureOrchestraParams{DefaultTier: "micro"}),
		"embed as is": orchestra(core.RuntimeConfigureOrchestraParams{
			Roles: []core.RuntimeOrchestraRole{{Key: "embed", Model: "embed-model"}},
		}),
		"planner": orchestra(core.RuntimeConfigureOrchestraParams{
			Roles: []core.RuntimeOrchestraRole{{Key: "planner", Model: "planner-model"}},
		}),
		"context limit":      index(core.IndexConfigureParams{ContextLimitKB: &n}),
		"limits context":     index(core.IndexConfigureParams{LimitsContextKB: &n}),
		"max files":          index(core.IndexConfigureParams{LimitsMaxFiles: &n}),
		"excluded folders":   index(core.IndexConfigureParams{ExcludeDirs: []string{"vendor"}}),
		"batch size":         index(core.IndexConfigureParams{EmbedBatchSize: &n}),
		"embed timeout":      index(core.IndexConfigureParams{EmbedTimeoutS: &n}),
		"auto-explore":       index(core.IndexConfigureParams{SemanticAutoExplore: &on}),
		"auto-explore top k": index(core.IndexConfigureParams{SemanticAutoExploreTopK: &n}),
	}
	// Worker tiers replace one another, so the page sends all of them: once
	// with each one changed.
	tiers := []string{"lead", "complex", "focused", "micro"}
	for _, changed := range tiers {
		var rows []core.RuntimeOrchestraRole
		for _, tier := range tiers {
			row := core.RuntimeOrchestraRole{Key: tier}
			if tier == changed {
				row.Model = "tier-model"
			}
			rows = append(rows, row)
		}
		cases["tier "+changed] = orchestra(core.RuntimeConfigureOrchestraParams{Roles: rows})
	}

	for name, save := range cases {
		t.Run(name, func(t *testing.T) {
			c, path := coreWithEmbed(t)
			if err := save(c); err != nil {
				t.Fatal(err)
			}
			loaded, err := config.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if loaded.Embed.APIKey != "embed-only-key" || loaded.Embed.APIBase != "http://127.0.0.1:8/v1" {
				t.Fatalf("embed endpoint = %q, key kept = %v", loaded.Embed.APIBase, loaded.Embed.APIKey != "")
			}
			if name == "default tier" && loaded.Orchestra.DefaultTier != "micro" {
				t.Fatalf("default tier = %q", loaded.Orchestra.DefaultTier)
			}
		})
	}
}

// Another model is another service: the old endpoint does not go with it.
func TestAnotherEmbedModelDropsTheOldEndpoint(t *testing.T) {
	c, path := coreWithEmbed(t)
	if err := orchestra(core.RuntimeConfigureOrchestraParams{
		Roles: []core.RuntimeOrchestraRole{{Key: "embed", Model: "another-model"}},
	})(c); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Embed.APIKey != "" || loaded.Embed.APIBase != "" {
		t.Fatalf("embed = %q", loaded.Embed.APIBase)
	}
}

func orchestra(params core.RuntimeConfigureOrchestraParams) func(c *core.Core) error {
	return func(c *core.Core) error {
		_, err := c.RuntimeConfigureOrchestra(context.Background(), params)
		return err
	}
}

func index(params core.IndexConfigureParams) func(c *core.Core) error {
	return func(c *core.Core) error {
		_, err := c.IndexConfigure(context.Background(), params)
		return err
	}
}
