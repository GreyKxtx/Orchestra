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

// writeLayer writes a file the config is layered from while the core runs, so
// that the core's own copy does not have it.
func writeLayer(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

const unloadableLayer = "orchestra:\n  default_tier: nowhere\n"

// A fault that was there before a change is not the change's: the save is
// taken, and what the file had beside the change stays.
func TestAFaultThatWasThereDoesNotRefuseAChange(t *testing.T) {
	c, path := coreWithTiers(t, "focused", "complex", "focused")
	was, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeLayer(t, path, "# the team's note\n"+string(was))
	writeLayer(t, filepath.Join(filepath.Dir(path), config.LocalOverlayName), unloadableLayer)
	_, err = c.RuntimeConfigureOrchestra(context.Background(), core.RuntimeConfigureOrchestraParams{
		ProviderPatches: []core.RuntimeConfigureOrchestraProviderPatch{{Key: "spare", APIBase: "http://127.0.0.1:9/v1", Model: "added"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "added") || !strings.Contains(string(data), "# the team's note") {
		t.Fatalf("not written as a change to the file:\n%s", data)
	}
}

// The parser names the line of a fault, and a change that adds a key above it
// moves it.
func TestAFaultThatMovedDownTheFileIsTheSameFault(t *testing.T) {
	c, path := coreWithTiers(t, "focused", "complex", "focused")
	writeLayer(t, filepath.Join(filepath.Dir(path), config.LocalOverlayName), "web:\n  fetch_timeout_s: soon\n")
	if _, err := c.RuntimeConfigureOrchestra(context.Background(), core.RuntimeConfigureOrchestraParams{
		ProviderPatches: []core.RuntimeConfigureOrchestraProviderPatch{{Key: "spare", APIBase: "http://127.0.0.1:9/v1", Model: "added"}},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAFaultThatWasThereDoesNotHideANewOne(t *testing.T) {
	c, path := coreWithTiers(t, "focused", "complex", "focused")
	writeLayer(t, filepath.Join(filepath.Dir(path), config.LocalOverlayName), unloadableLayer)
	wantNothingWritten(t, c, path, core.RuntimeConfigureOrchestraParams{DefaultTier: "micro"})
}

// rows are tier rows as the settings window saves them.
func rows(keys ...string) core.RuntimeConfigureOrchestraParams {
	p := core.RuntimeConfigureOrchestraParams{}
	for _, key := range keys {
		p.Roles = append(p.Roles, core.RuntimeOrchestraRole{Key: key, Model: "x"})
	}
	return p
}

// A change that clashes with what another layer says is refused, and the
// reason names that layer's file without saying where it is.
func TestARefusalNamesTheLayerThatClashes(t *testing.T) {
	const micro = "orchestra:\n  default_tier: micro\n"
	refused := func(t *testing.T, c *core.Core, path, shown, home string) {
		t.Helper()
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.RuntimeConfigureOrchestra(context.Background(), rows("lead", "complex", "focused"))
		if err == nil {
			t.Fatal("saved")
		}
		if !strings.Contains(err.Error(), shown) {
			t.Fatalf("the reason does not name %s: %v", shown, err)
		}
		for _, dir := range []string{filepath.Dir(path), home} {
			if strings.Contains(err.Error(), dir) || strings.Contains(err.Error(), filepath.ToSlash(dir)) {
				t.Fatalf("the reason says where the file is: %v", err)
			}
		}
		after, err := os.ReadFile(path)
		if err != nil || string(after) != string(before) {
			t.Fatalf("the file was written (%v):\n%s", err, after)
		}
	}
	ownHome := func(t *testing.T) string {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		return home
	}
	t.Run("the machine's overlay", func(t *testing.T) {
		home := ownHome(t)
		c, path := coreWithTiers(t, "complex", "lead", "complex", "focused", "micro")
		writeLayer(t, filepath.Join(filepath.Dir(path), config.LocalOverlayName), micro)
		refused(t, c, path, config.LocalOverlayName, home)
	})
	t.Run("the user's own file", func(t *testing.T) {
		home := ownHome(t)
		writeLayer(t, config.GlobalConfigPath(), micro)
		c, path := coreWithTiers(t, "", "lead", "complex", "focused", "micro")
		refused(t, c, path, "~/.orchestra/config.yml", home)
	})
}

// With nothing to persist there is no file to check, but a value that is wrong
// in itself is still refused.
func TestAChangeThatIsNotKeptIsCheckedByItselfOnly(t *testing.T) {
	keep := false
	t.Run("no file check", func(t *testing.T) {
		c, path := coreWithTiers(t, "complex", "lead", "complex", "focused", "micro")
		writeLayer(t, filepath.Join(filepath.Dir(path), config.LocalOverlayName), "orchestra:\n  default_tier: micro\n")
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		params := rows("lead", "complex", "focused")
		params.Persist = &keep
		if _, err := c.RuntimeConfigureOrchestra(context.Background(), params); err != nil {
			t.Fatal(err)
		}
		after, err := os.ReadFile(path)
		if err != nil || string(after) != string(before) {
			t.Fatalf("the file was written (%v):\n%s", err, after)
		}
	})
	t.Run("a wrong value", func(t *testing.T) {
		c, path := coreWithTiers(t, "focused", "complex", "focused")
		wantNothingWritten(t, c, path, core.RuntimeConfigureOrchestraParams{DefaultTier: "micro", Persist: &keep})
	})
}

// The prompt's family and the override file are saved over a fault that was
// there before.
func TestAPromptSaveIsTakenOverAFaultThatWasThere(t *testing.T) {
	c, path := coreWithTiers(t, "focused", "complex", "focused")
	root := filepath.Dir(path)
	writeLayer(t, filepath.Join(root, config.LocalOverlayName), unloadableLayer)
	text, family := "as written", "local"
	got, err := c.RuntimeSetSystemPrompt(context.Background(), core.RuntimeSetSystemPromptParams{Content: &text, PromptFamily: &family})
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(root, ".orchestra", "system.txt"))
	if err != nil || !got.Persisted || !strings.Contains(string(after), text) {
		t.Fatalf("persisted = %v, override %q (%v)", got.Persisted, after, err)
	}
}

// A provider added while the core runs has no timeout of its own yet: the load
// would give it one, so taking it up is no fault of the change.
func TestAProviderAddedWhileRunningCanBeTakenUp(t *testing.T) {
	added := core.RuntimeConfigureOrchestraParams{ProviderPatches: []core.RuntimeConfigureOrchestraProviderPatch{
		{Key: "spare", APIBase: "http://127.0.0.1:9/v1", Model: "added"},
	}}
	for name, keep := range map[string]bool{"kept": true, "not kept": false} {
		t.Run(name, func(t *testing.T) {
			for how, take := range map[string]func(*core.Core) error{
				"set_model": func(c *core.Core) error {
					_, err := c.RuntimeSetModel(context.Background(), core.RuntimeSetModelParams{Provider: "spare", Model: "added", Persist: &keep})
					return err
				},
				"configure_llm": func(c *core.Core) error {
					_, err := c.RuntimeConfigureLLM(context.Background(), core.RuntimeConfigureLLMParams{Provider: "spare", Model: "added", Persist: &keep})
					return err
				},
			} {
				t.Run(how, func(t *testing.T) {
					c, _ := coreWithTiers(t, "")
					if _, err := c.RuntimeConfigureOrchestra(context.Background(), added); err != nil {
						t.Fatal(err)
					}
					if err := take(c); err != nil {
						t.Fatal(err)
					}
				})
			}
		})
	}
}

// A refused save of the prompt's family takes the override file with it. The
// refusal: another program rewrote the file with a tier the overlay names and a
// fault of its own, so the edit starts from the core's older copy, and saving it
// would take the tier away.
func TestARefusedPromptSaveLeavesTheOverrideAlone(t *testing.T) {
	c, path := coreWithTiers(t, "complex", "complex", "focused")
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
	theirs, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	theirs.Orchestra.Tiers = append(theirs.Orchestra.Tiers, config.OrchestraTier{Name: "micro"})
	theirs.Agents = []config.AgentDefinition{{Name: "twin"}, {Name: "twin"}}
	if err := config.Save(path, theirs); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	writeLayer(t, filepath.Join(root, config.LocalOverlayName), "orchestra:\n  default_tier: micro\n")
	other := "something else"
	for name, params := range map[string]core.RuntimeSetSystemPromptParams{
		"content": {Content: &other, PromptFamily: &family},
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
