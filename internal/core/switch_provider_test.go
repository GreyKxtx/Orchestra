package core

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

const usersHost = "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm}\n"

// inEffect is where the core talks to, with which key.
func inEffect(cfg *config.ProjectConfig) string {
	l := cfg.LLM
	return fmt.Sprint(l.Provider, " ", l.APIBase, " ", l.Model, " ", l.APIKey, " ", l.ExtraBody)
}

// holds checks that a fresh reading of the files gives what is in effect.
func holds(t *testing.T, c *Core, path string) {
	t.Helper()
	fresh, err := config.Load(path)
	if err != nil {
		t.Fatalf("%v\n%s", err, text(t, path))
	}
	if now, then := inEffect(c.pinned().cfg), inEffect(fresh); now != then {
		t.Fatalf("in effect %s, after a restart %s\n%s", now, then, text(t, path))
	}
}

func setModel(provider, model string) func(*Core) error {
	return func(c *Core) error {
		_, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Provider: provider, Model: model})
		return err
	}
}

func configureLLM(p RuntimeConfigureLLMParams) func(*Core) error {
	return func(c *Core) error {
		_, err := c.RuntimeConfigureLLM(context.Background(), p)
		return err
	}
}

// The user's own file names the provider and its address, the project has at
// most a key: an ordinary setup, in which everything can be changed.
func TestSave_TheUsersDefaultProviderWithAKeyPerProject(t *testing.T) {
	const withKey = "project_root: .\nllm:\n  api_key: ${ORCHESTRA_API_KEY}\n"
	lab := "providers:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n"
	for name, tc := range map[string]struct {
		project string
		do      func(*Core) error
		want    string
	}{
		"a key":               {"project_root: .\n", configureLLM(RuntimeConfigureLLMParams{Provider: "vllm", APIKey: "made-up-key"}), "vllm http://127.0.0.1:3/v1 gm made-up-key map[]"},
		"a key and the model": {"project_root: .\n", configureLLM(RuntimeConfigureLLMParams{Provider: "vllm", APIBase: "http://127.0.0.1:3/v1", APIKey: "made-up-key", Model: "x"}), "vllm http://127.0.0.1:3/v1 x made-up-key map[]"},
		"a model":             {withKey, setModel("", "x"), "vllm http://127.0.0.1:3/v1 x made-up-env map[]"},
		"another provider":    {withKey, setModel("lab", "x"), "lab http://127.0.0.1:5/v1 x  map[]"},
	} {
		t.Run(name, func(t *testing.T) {
			c, path := coreOver(t, usersHost+lab, map[string]string{".orchestra.yml": tc.project, config.EnvFileName: "ORCHESTRA_API_KEY=made-up-env\n"})
			if err := tc.do(c); err != nil {
				t.Fatal(err)
			}
			if got := inEffect(c.pinned().cfg); got != tc.want {
				t.Fatalf("in effect %s, want %s", got, tc.want)
			}
			holds(t, c, path)
			if got := text(t, path); strings.Contains(got, "127.0.0.1:3") || strings.Contains(got, "made-up") {
				t.Fatalf("got:\n%s", got)
			}
			// And back, in this core and in one that starts now.
			want := strings.Fields(inEffect(c.pinned().cfg))[3]
			if name == "another provider" {
				want = "made-up-env"
			}
			again, err := New(c.pinned().workspaceRoot, Options{LLMClient: idleLLM{}})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = again.Close() }()
			for _, core := range []*Core{again, c} {
				core.RefreshConfigIfChanged()
				for _, p := range []string{"lab", "vllm"} {
					if err := setModel(p, "y")(core); err != nil {
						t.Fatal(err)
					}
					holds(t, core, path)
				}
				if got := inEffect(core.pinned().cfg); got != "vllm http://127.0.0.1:3/v1 y "+want+" map[]" {
					t.Fatalf("back again: %s\n%s", got, text(t, path))
				}
			}
		})
	}
}

// Whoever is chosen goes to its own address: a key is not sent to the server
// of the provider that is left.
func TestSetModel_AnotherProviderNeverKeepsTheAddress(t *testing.T) {
	c, path := coreOver(t, usersHost+"providers:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n", map[string]string{
		".orchestra.yml":   "project_root: .\nllm:\n  api_key: ${ORCHESTRA_API_KEY}\nproviders:\n  vllm:\n    api_key: ${ORCHESTRA_API_KEY}\n",
		config.EnvFileName: "ORCHESTRA_API_KEY=made-up-env\n",
	})
	for _, step := range []struct{ provider, want string }{
		{"lab", "lab http://127.0.0.1:5/v1 x  map[]"},
		{"vllm", "vllm http://127.0.0.1:3/v1 x made-up-env map[]"},
	} {
		if err := setModel(step.provider, "x")(c); err != nil {
			t.Fatal(err)
		}
		if got := inEffect(c.pinned().cfg); got != step.want {
			t.Fatalf("in effect %s, want %s\n%s", got, step.want, text(t, path))
		}
		holds(t, c, path)
	}
}

func TestSetModel_AProviderWithoutAnAddress(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig + "providers:\n  nowhere: {model: n, api_key: \"${NOWHERE_KEY}\"}\n  openai: {model: o, api_key: \"${NOWHERE_KEY}\"}\n", config.EnvFileName: "NOWHERE_KEY=made-up-key\n"})
	before := text(t, path)
	for name, do := range map[string]func(*Core) error{
		"set_model":     setModel("nowhere", "n"),
		"configure_llm": configureLLM(RuntimeConfigureLLMParams{Provider: "nowhere", Model: "n"}),
	} {
		err := do(c)
		if err == nil || !strings.Contains(err.Error(), "nowhere") || !strings.Contains(err.Error(), "address") {
			t.Errorf("%s: %v", name, err)
		}
		if got := inEffect(c.pinned().cfg); !strings.HasPrefix(got, "vllm http://127.0.0.1:9/v1 m") || text(t, path) != before {
			t.Errorf("%s: in effect %s\n%s", name, got, text(t, path))
		}
	}
	// One of the catalogue has its default.
	if err := setModel("openai", "o")(c); err != nil {
		t.Fatal(err)
	}
	if got := inEffect(c.pinned().cfg); got != "openai https://api.openai.com/v1 o made-up-key map[]" {
		t.Fatalf("in effect %s", got)
	}
	holds(t, c, path)
}

// A local server without a key is found again as well.
func TestSetModel_AProviderLeftIsFoundAgain(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": sharedConfig + "providers:\n  lab: {api_base: \"http://127.0.0.1:5/v1\", extra_body: {pin: abc}}\n"})
	for _, p := range []string{"lab", "vllm"} {
		if err := setModel(p, "x")(c); err != nil {
			t.Fatal(err)
		}
		holds(t, c, path)
	}
	if got := inEffect(c.pinned().cfg); got != "vllm http://127.0.0.1:9/v1 x  map[]" {
		t.Fatalf("in effect %s\n%s", got, text(t, path))
	}
}

// The user's entry of the same provider may be for another server. A model
// chosen here does not give llm the credentials it has for that one.
func TestSetModel_AnEntryForAnotherAddressStaysWhatItIs(t *testing.T) {
	entry := "providers:\n  vllm: {api_base: \"http://127.0.0.1:4/v1\", api_key: made-up-key, extra_body: {k: made-up-text}}\n"
	c, path := coreOver(t, entry, map[string]string{".orchestra.yml": sharedConfig})
	for _, do := range []func(*Core) error{setModel("", "x"), configureLLM(RuntimeConfigureLLMParams{Provider: "vllm", Model: "x"})} {
		if err := do(c); err != nil {
			t.Fatal(err)
		}
		if got := inEffect(c.pinned().cfg); got != "vllm http://127.0.0.1:9/v1 x  map[]" {
			t.Fatalf("in effect %s", got)
		}
		if p, _ := c.pinned().cfg.FindProvider("vllm"); p.APIBase != "http://127.0.0.1:4/v1" {
			t.Fatalf("the entry is at %s", p.APIBase)
		}
		holds(t, c, path)
		if got := text(t, path); strings.Contains(got, "made-up") {
			t.Fatalf("got:\n%s", got)
		}
	}
}
