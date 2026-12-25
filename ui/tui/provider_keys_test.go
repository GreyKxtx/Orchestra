package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/ui/tui/view"
)

// openAIStore is a project on OpenAI, its key in .orchestra.env.
func openAIStore(t *testing.T) (*configStore, string) {
	t.Helper()
	store, path := testStore(t)
	for _, name := range []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY"} {
		t.Setenv(name, "") // restored after the test
		_ = os.Unsetenv(name)
	}
	yml := "project_root: .\nllm:\n  provider: openai\n  api_base: https://api.openai.com/v1\n  model: gpt-5\n  api_key: ${OPENAI_API_KEY}\n"
	for name, body := range map[string]string{".orchestra.yml": yml, config.EnvFileName: "OPENAI_API_KEY=sk-openai\n"} {
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := config.TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	return store, path
}

func anthropicChoice(key string) view.SettingsDialogResult {
	return view.SettingsDialogResult{
		Provider: view.ProviderEntry{Key: "anthropic", Endpoint: "https://api.anthropic.com"},
		Model:    view.ModelEntry{ID: "claude-opus-5-5"},
		APIKey:   key,
	}
}

// The settings dialog for one provider offered the active one's key, and
// Enter saved it as the new provider's. It says whether one is saved, and has none.
func TestSettingsDialogDoesNotOfferAnotherProvidersKey(t *testing.T) {
	_, path := openAIStore(t)
	for provider, saved := range map[string]bool{"anthropic": false, "openai": true} {
		a := &App{cfg: Config{ConfigPath: path}}
		a.pushDialog(view.NewModelDialog(view.ProviderEntry{Key: provider}, false))
		a.handleModelDialog(view.ModelDialogMsg{Model: view.ModelEntry{ID: "m"}})
		_, cmd := a.topDialog().Update(tea.KeyMsg{Type: tea.KeyEnter})
		m, ok := cmd().(view.SettingsDialogMsg)
		if !ok {
			t.Fatal("Enter did not save the settings")
		}
		if shown := strings.Contains(a.topDialog().Render(100, 40), "(saved)"); m.Result.APIKey != "" || shown != saved {
			t.Errorf("%s: the dialog has the key %q, says that one is saved: %v", provider, m.Result.APIKey, shown)
		}
	}
}

// A key typed into a dialog goes into .orchestra.env under its provider's
// name; the committed config names the variable.
func TestSettingsKeysGoToTheEnvFile(t *testing.T) {
	store, path := openAIStore(t)
	if err := store.Mutate(func(cfg *config.ProjectConfig) error {
		applySettingsResult(cfg, anthropicChoice("sk-ant"))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	yml, _ := os.ReadFile(path)
	if strings.Contains(string(yml), "sk-") {
		t.Fatalf("a key is in the committed config:\n%s", yml)
	}
	env, _ := os.ReadFile(filepath.Join(filepath.Dir(path), config.EnvFileName))
	if string(env) != "OPENAI_API_KEY=sk-openai\nANTHROPIC_API_KEY=sk-ant\n" {
		t.Fatalf("%s:\n%s", config.EnvFileName, env)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LLM.APIKey != "sk-ant" {
		t.Fatalf("reloaded %q", cfg.LLM.APIKey)
	}
}

// In a folder without a config the first save makes both files there, not in
// the directory the process runs in.
func TestSettingsKeysOfANewConfigGoBesideIt(t *testing.T) {
	store, path := testStore(t)
	if err := store.Mutate(func(cfg *config.ProjectConfig) error {
		applySettingsResult(cfg, anthropicChoice("sk-ant"))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LLM.APIKey != "sk-ant" {
		t.Fatalf("reloaded %q", cfg.LLM.APIKey)
	}
	if yml, _ := os.ReadFile(path); strings.Contains(string(yml), "sk-ant") {
		t.Fatalf("the key is in the committed config:\n%s", yml)
	}
}

// Left empty, the key field means "none yet" for a provider switched to, not
// the key of the one before.
func TestApplySettingsResult_ASwitchTakesNoKeyAlong(t *testing.T) {
	cfg := config.DefaultConfig(t.TempDir())
	cfg.LLM.Provider, cfg.LLM.APIBase, cfg.LLM.APIKey = "openai", "https://api.openai.com/v1", "sk-openai"
	applySettingsResult(cfg, anthropicChoice(""))
	if cfg.LLM.APIKey != "" || cfg.Providers["anthropic"].APIKey != "" {
		t.Fatalf("Anthropic got llm %q, entry %q", cfg.LLM.APIKey, cfg.Providers["anthropic"].APIKey)
	}
	if cfg.Providers["openai"].APIKey != "sk-openai" {
		t.Fatalf("the OpenAI key is lost: %+v", cfg.Providers["openai"])
	}

	// Its own, if it has one.
	cfg.Providers["anthropic"] = config.LLMConfig{Provider: "anthropic", APIBase: "https://api.anthropic.com", APIKey: "sk-ant"}
	cfg.LLM.Provider, cfg.LLM.APIBase, cfg.LLM.APIKey = "openai", "https://api.openai.com/v1", "sk-openai"
	applySettingsResult(cfg, anthropicChoice(""))
	if cfg.LLM.APIKey != "sk-ant" {
		t.Fatalf("llm.api_key = %q", cfg.LLM.APIKey)
	}
}

// The first run of a project of somebody who has a provider of their own: the
// one chosen here is another, and gets neither its key nor its extra_body.
func TestOnboarding_TheUsersOwnKeyStaysWithItsProvider(t *testing.T) {
	store, path := testStore(t)
	global := config.GlobalConfigPath()
	if err := os.MkdirAll(filepath.Dir(global), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(global, []byte("llm: {provider: openai, model: g, api_key: made-up-key, extra_body: {tok: made-up-token}}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("project_root: .\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ob := view.NewOnboardingView(80, 24)
	for ob.SelectedProvider().Key != "vllm" {
		before := ob.ProviderCursor
		if ob.ProviderCursorDown(); ob.ProviderCursor == before {
			t.Fatal("no vllm to choose")
		}
	}
	ob.EndpointURL = "http://127.0.0.1:8/v1"
	a := &App{cfg: Config{ConfigPath: path}, cfgStore: store, onboarding: ob}
	m := a.saveOnboardingConfig()()
	if _, ok := m.(onboardingDoneMsg); !ok {
		t.Fatalf("%#v", m)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if l := cfg.LLM; l.Provider != "vllm" || l.APIBase != "http://127.0.0.1:8/v1" || l.APIKey != "" || l.ExtraBody["tok"] != nil {
		t.Fatalf("%s at %s, key %q, %v", l.Provider, l.APIBase, l.APIKey, l.ExtraBody)
	}
	if p, _ := cfg.FindProvider("openai"); p.APIKey != "made-up-key" {
		t.Fatalf("openai has the key %q", p.APIKey)
	}
	if yml, _ := os.ReadFile(path); strings.Contains(string(yml), "made-up") {
		t.Fatalf("got:\n%s", yml)
	}
}

// The dialog has one switch for the model's template. What the user's own file
// says beside it is neither taken out nor a reason to refuse the save.
func TestApplySettingsResult_SetsItsOwnKeyOfTheTemplate(t *testing.T) {
	store, path := testStore(t)
	home, _ := os.UserHomeDir()
	for name, body := range map[string]string{
		filepath.Join(home, ".orchestra", "config.yml"): "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: m, extra_body: {chat_template_kwargs: {enable_thinking: true, preserve: true}}}\n",
		path: "project_root: .\n",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Mutate(func(cfg *config.ProjectConfig) error {
		return applySettingsResult(cfg, view.SettingsDialogResult{Provider: view.ProviderEntry{Key: "vllm", Endpoint: "http://127.0.0.1:3/v1"}, Model: view.ModelEntry{ID: "m"}})
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := cfg.LLM.ExtraBody["chat_template_kwargs"].(map[string]any); got["enable_thinking"] != false || got["preserve"] != true {
		t.Fatalf("got %v", cfg.LLM.ExtraBody)
	}
}
