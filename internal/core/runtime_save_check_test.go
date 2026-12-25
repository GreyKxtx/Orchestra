package core_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
)

// coreWithTiers is a project whose worker tiers are the ones named.
func coreWithTiers(t *testing.T, def string, names ...string) (*core.Core, string) {
	t.Helper()
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	cfg.ProjectRoot = root
	cfg.LLM.APIBase = "http://127.0.0.1:9/v1"
	cfg.LLM.Model = "m"
	cfg.Orchestra.DefaultTier = def
	for _, name := range names {
		cfg.Orchestra.Tiers = append(cfg.Orchestra.Tiers, config.OrchestraTier{Name: name})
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

func wantNothingWritten(t *testing.T, c *core.Core, path string, params core.RuntimeConfigureOrchestraParams) {
	t.Helper()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	was, err := c.RuntimeGetOrchestra(core.RuntimeGetOrchestraParams{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.RuntimeConfigureOrchestra(context.Background(), params)
	if err == nil || !strings.Contains(err.Error(), "default_tier") {
		t.Fatalf("save = %v, want the reason it would not load", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("the file was written:\n%s", after)
	}
	now, err := c.RuntimeGetOrchestra(core.RuntimeGetOrchestraParams{})
	if err != nil {
		t.Fatal(err)
	}
	if now.DefaultTier != was.DefaultTier {
		t.Fatalf("in effect: default tier %q, was %q", now.DefaultTier, was.DefaultTier)
	}
}

func TestADefaultTierTheConfigDoesNotHaveIsNotSaved(t *testing.T) {
	c, path := coreWithTiers(t, "focused", "complex", "focused")
	wantNothingWritten(t, c, path, core.RuntimeConfigureOrchestraParams{DefaultTier: "micro"})
}

func TestTierRowsThatDropTheDefaultTierAreNotSaved(t *testing.T) {
	lead := core.RuntimeConfigureOrchestraParams{Roles: []core.RuntimeOrchestraRole{{Key: "lead", Model: "x"}}}
	t.Run("with tiers", func(t *testing.T) {
		c, path := coreWithTiers(t, "focused", "lead", "complex", "focused", "micro")
		wantNothingWritten(t, c, path, lead)
	})
	t.Run("with none", func(t *testing.T) {
		c, path := coreWithTiers(t, "")
		wantNothingWritten(t, c, path, lead)
	})
}

// A file that already does not load is no reason to refuse the save that
// makes it load again.
func TestASaveThatMendsAnUnloadableConfigIsTaken(t *testing.T) {
	c, path := coreWithTiers(t, "focused", "complex", "focused")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	broken := strings.Replace(string(data), "default_tier: focused", "default_tier: nowhere", 1)
	if broken == string(data) {
		t.Fatal("no default_tier in the file")
	}
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(path); err == nil {
		t.Fatal("the file still loads")
	}
	if _, err := c.RuntimeConfigureOrchestra(context.Background(), core.RuntimeConfigureOrchestraParams{DefaultTier: "complex"}); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Orchestra.DefaultTier != "complex" {
		t.Fatalf("default tier = %q", loaded.Orchestra.DefaultTier)
	}
}

func TestGetOrchestraNamesTheTiersTheConfigHas(t *testing.T) {
	c, _ := coreWithTiers(t, "focused", "complex", "focused")
	got, err := c.RuntimeGetOrchestra(core.RuntimeGetOrchestraParams{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got.Tiers, " ") != "complex focused" {
		t.Fatalf("tiers = %v", got.Tiers)
	}
}

// A role that was not changed does not set its provider's default model.
func TestOnlyAChangedRowSetsItsProvidersModel(t *testing.T) {
	c, path := coreWithTiers(t, "")
	save := func(rows ...core.RuntimeOrchestraRole) *config.ProjectConfig {
		t.Helper()
		if _, err := c.RuntimeConfigureOrchestra(context.Background(), core.RuntimeConfigureOrchestraParams{Roles: rows}); err != nil {
			t.Fatal(err)
		}
		loaded, err := config.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		return loaded
	}
	row := func(key, model string) core.RuntimeOrchestraRole {
		return core.RuntimeOrchestraRole{Key: key, Provider: "openai", Model: model}
	}
	planner := core.RuntimeOrchestraRole{Key: "planner", Provider: "openai", Model: "plan-1"}
	save(planner, row("focused", "work-1"))
	// The person gives the provider a default of its own.
	if _, err := c.RuntimeConfigureOrchestra(context.Background(), core.RuntimeConfigureOrchestraParams{
		ProviderPatches: []core.RuntimeConfigureOrchestraProviderPatch{{Key: "openai", Model: "my-default"}},
	}); err != nil {
		t.Fatal(err)
	}
	got := save(planner, row("focused", "work-1"), row("micro", ""))
	if got.Providers["openai"].Model != "my-default" {
		t.Fatalf("unchanged rows set the default: %q", got.Providers["openai"].Model)
	}
	got = save(planner, row("focused", "work-2"), row("micro", ""))
	if got.Providers["openai"].Model != "work-2" {
		t.Fatalf("a changed row did not: %q", got.Providers["openai"].Model)
	}
}

// A refused save of the prompt's family takes the override file with it.
func TestARefusedPromptSaveLeavesTheOverrideAlone(t *testing.T) {
	c, path := coreWithTiers(t, "focused", "complex", "focused")
	root := filepath.Dir(path)
	text, family := "as before", "local"
	if _, err := c.RuntimeSetSystemPrompt(context.Background(), core.RuntimeSetSystemPromptParams{Content: &text}); err != nil {
		t.Fatal(err)
	}
	override := filepath.Join(root, ".orchestra", "system.txt")
	before, err := os.ReadFile(override)
	if err != nil {
		t.Fatal(err)
	}
	// Another layer stops loading.
	local := filepath.Join(root, ".orchestra.local.yml")
	if err := os.WriteFile(local, []byte("orchestra:\n  default_tier: nowhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, params := range map[string]core.RuntimeSetSystemPromptParams{
		"content": {Content: &family, PromptFamily: &family},
		"clear":   {Clear: true, PromptFamily: &family},
	} {
		if _, err := c.RuntimeSetSystemPrompt(context.Background(), params); err == nil {
			t.Fatalf("%s: saved", name)
		}
		after, err := os.ReadFile(override)
		if err != nil || string(after) != string(before) {
			t.Fatalf("%s: the override changed to %q (%v)", name, after, err)
		}
	}
}
