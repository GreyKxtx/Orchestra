package core

import (
	"fmt"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/config"
)

// A project that signs in goes on to a provider whose key is in the user's own
// file, and that key is not looked for in the project's.
func TestSwitch_FromASignInToAKeyOfTheUsers(t *testing.T) {
	for name, auth := range map[string]string{
		"command": "auth: {token_command: [made-up-command]}",
		"oauth":   "auth: {oauth: {auth_url: \"https://a.example/a\", token_url: \"https://a.example/t\", client_id: made-up-client}}",
	} {
		for how, step := range map[string]func(*Core) error{
			"set_model":     setModel("lab", "x"),
			"configure_llm": configureLLM(RuntimeConfigureLLMParams{Provider: "lab", Model: "x"}),
		} {
			t.Run(name+" "+how, func(t *testing.T) {
				c, path := coreOver(t, "providers:\n  lab: {api_base: \"http://127.0.0.1:5/v1\", api_key: made-up-lab}\n", map[string]string{
					".orchestra.yml": "project_root: .\nllm: {provider: gate, model: g, api_base: \"https://gate.example/v1\", " + auth + "}\n"})
				if err := step(c); err != nil {
					t.Fatal(err)
				}
				holds(t, c, path)
				if got := inEffect(c.pinned().cfg); got != "lab http://127.0.0.1:5/v1 x made-up-lab map[]" || strings.Contains(text(t, path), "made-up-lab") {
					t.Fatalf("in effect %s\n%s", got, text(t, path))
				}
				if err := setModel("gate", "g")(c); err != nil {
					t.Fatal(err)
				}
				holds(t, c, path)
				if l := c.pinned().cfg.LLM; l.APIBase != "https://gate.example/v1" || l.Auth == nil || l.APIKey != "" {
					t.Fatalf("back: %s, auth %v", inEffect(c.pinned().cfg), l.Auth != nil)
				}
			})
		}
	}
}

// The user's file says how a provider signs in. A key typed for another one in
// between does not hide that on the way back, and no copy of it is made.
func TestSwitch_BackToASignInOfTheUsers(t *testing.T) {
	for name, auth := range map[string]string{
		"command": "auth: {token_command: [made-up-command]}",
		"oauth":   "auth: {oauth: {auth_url: \"https://a.example/a\", token_url: \"https://a.example/t\", client_id: made-up-client}}",
	} {
		for _, other := range []string{"openai", "lab"} {
			t.Run(name+" "+other, func(t *testing.T) {
				c, path := coreOver(t, "providers:\n  gate: {api_base: \"https://gate.example/v1\", "+auth+"}\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n",
					map[string]string{".orchestra.yml": "project_root: .\nllm: {provider: gate, model: g}\n"})
				if err := configureLLM(RuntimeConfigureLLMParams{Provider: other, Model: "x", APIKey: "made-up-typed"})(c); err != nil {
					t.Fatal(err)
				}
				holds(t, c, path)
				if err := setModel("gate", "g")(c); err != nil {
					t.Fatal(err)
				}
				holds(t, c, path)
				if l := c.pinned().cfg.LLM; l.APIBase != "https://gate.example/v1" || l.Auth == nil || l.APIKey != "" || strings.Contains(text(t, path), "auth") {
					t.Fatalf("back: %s, auth %v\n%s", inEffect(c.pinned().cfg), l.Auth != nil, text(t, path))
				}
				if err := setModel(other, "x")(c); err != nil {
					t.Fatal(err)
				}
				holds(t, c, path)
				if l := c.pinned().cfg.LLM; l.APIKey != "made-up-typed" || l.Auth != nil {
					t.Fatalf("the typed key is lost: %s", inEffect(c.pinned().cfg))
				}
			})
		}
	}
}

// The project gives llm another address than the user's entry of the provider
// has. A key typed for another provider is not that provider's, before the
// workspace is trusted (again) and after.
func TestSwitch_ATypedKeyStaysAwayFromAMovedProvider(t *testing.T) {
	const at9 = "http://127.0.0.1:9/v1"
	for name, own := range map[string]string{
		"a key": "api_key: made-up-gate", "a sign-in": "auth: {token_command: [made-up-command]}", "nothing": "model: g",
		"a key and tuning":   "api_key: made-up-gate, extra_body: {num_ctx: 20000}",
		"a key and a secret": "api_key: made-up-gate, extra_body: {tok: made-up-token}",
	} {
		for _, how := range []string{"trusted", "asked after each step", "not trusted"} {
			t.Run(name+", "+how, func(t *testing.T) {
				c, path := coreOver(t, "providers:\n  gate: {api_base: \"https://gate.example/v1\", "+own+"}\n",
					map[string]string{".orchestra.yml": "project_root: .\nllm: {provider: gate, model: g, api_base: \"" + at9 + "\"}\n"})
				if how == "not trusted" {
					if err := config.UntrustWorkspace(path); err != nil {
						t.Fatal(err)
					}
					put(t, path, text(t, path))
					c.RefreshConfigIfChanged()
				}
				for i, step := range []func(*Core) error{
					configureLLM(RuntimeConfigureLLMParams{Provider: "openai", Model: "x", APIKey: "made-up-typed"}), setModel("gate", "g"), setModel("openai", "x"), setModel("gate", "g"),
				} {
					if err := step(c); err != nil {
						t.Fatalf("step %d: %v\n%s", i, err, text(t, path))
					}
					t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "off")
					yes, err := config.Load(path)
					t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "")
					if err != nil {
						t.Fatal(err)
					}
					fresh, err := config.Load(path)
					if err != nil {
						t.Fatal(err)
					}
					for when, cfg := range map[string]*config.ProjectConfig{"now": c.pinned().cfg, "after a restart": fresh, "after a yes": yes} {
						gate, _ := cfg.FindProvider("gate")
						want := "openai https://api.openai.com/v1 made-up-typed"
						if i%2 == 1 {
							want = "gate " + at9 + " "
						} else if when == "after a restart" && !cfg.Trust().Trusted {
							want = "openai https://api.openai.com/v1 "
						}
						if l := cfg.LLM; l.Provider+" "+l.APIBase+" "+l.APIKey != want || gate.APIKey == "made-up-typed" || gate.APIBase != at9 {
							t.Fatalf("step %d, %s: llm %s %s %q, gate %s %q\n%s", i, when, l.Provider, l.APIBase, l.APIKey, gate.APIBase, gate.APIKey, text(t, path))
						}
					}
					if how == "asked after each step" {
						if _, err := config.TrustWorkspace(path); err != nil {
							t.Fatal(err)
						}
						put(t, path, text(t, path))
						c.RefreshConfigIfChanged()
					}
				}
			})
		}
	}
}

// A key that waits for trust is still there when trust is given, whatever was
// saved meanwhile.
func TestSave_AKeyThatWaitsForTrustIsNotWrittenAway(t *testing.T) {
	c, path := coreOver(t, "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm, api_key: made-up-user}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n",
		map[string]string{".orchestra.yml": "project_root: .\nllm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:9/v1\"}\n"})
	if err := config.UntrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	put(t, path, text(t, path))
	c.RefreshConfigIfChanged()
	for i, step := range []func(*Core) error{setModel("vllm", "b"), setModel("lab", "l"), setModel("vllm", "c")} {
		if err := step(c); err != nil {
			t.Fatal(err)
		}
		if l := c.pinned().cfg.LLM; l.APIKey != "" {
			t.Fatalf("step %d: not trusted, and in effect %s", i, inEffect(c.pinned().cfg))
		}
	}
	if _, err := config.TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := inEffect(cfg); got != "vllm http://127.0.0.1:9/v1 c made-up-user map[]" {
		t.Errorf("trusted, in effect %s\n%s", got, text(t, path))
	}
}

// What cannot be saved is not in effect either: the core stays with the
// provider the files name.
func TestSwitch_ARefusedOneChangesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		user, project, local string
		step                 func(*Core) error
		want                 []string
	}{
		"the overlay names the provider": {"", "llm: {provider: vllm, model: m, api_base: \"http://127.0.0.1:3/v1\"}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n",
			"llm: {provider: vllm, api_key: made-up-local}\n", setModel("lab", "x"), []string{config.LocalOverlayName, "llm.provider"}},
		"and the user its address": {usersHost, "providers:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n",
			"llm: {provider: vllm, api_key: made-up-local}\n", setModel("lab", "x"), []string{config.LocalOverlayName, "llm.provider"}},
		"no name to be kept under": {"", "llm: {model: m, api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-mine}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n",
			"", setModel("lab", "x"), []string{".orchestra.yml", "provider:"}},
		"only an address": {"", "llm: {model: m, api_base: \"http://127.0.0.1:3/v1\"}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n",
			"", configureLLM(RuntimeConfigureLLMParams{Provider: "lab", Model: "x"}), []string{".orchestra.yml", "provider:"}},
		"a sign-in": {"", "llm: {model: m, api_base: \"http://127.0.0.1:3/v1\", auth: {token_command: [made-up-command]}}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n",
			"", configureLLM(RuntimeConfigureLLMParams{Provider: "lab", Model: "x", APIKey: "made-up-typed"}), []string{".orchestra.yml", "provider:"}},
		"in the overlay": {"", "llm: {model: m}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n",
			"llm: {api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-local}\n", setModel("lab", "x"), []string{config.LocalOverlayName, "provider:"}},
		"the overlay signs in": {usersHost, "", "providers:\n  lab: {api_base: \"http://127.0.0.1:5/v1\", auth: {token_command: [made-up-command]}}\n",
			configureLLM(RuntimeConfigureLLMParams{Provider: "lab", Model: "x", APIBase: "http://127.0.0.1:6/v1"}), []string{"the sign-in of lab", "type a key for that address"}},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{".orchestra.yml": "project_root: .\n" + tc.project}
			if tc.local != "" {
				files[config.LocalOverlayName] = tc.local
			}
			c, path := coreOver(t, tc.user, files)
			was, before := inEffect(c.pinned().cfg), text(t, path)
			err := tc.step(c)
			if err == nil || strings.Contains(err.Error(), "made-up") {
				t.Fatalf("err = %v\n%s", err, text(t, path))
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("%q is not in: %v", w, err)
				}
			}
			if now := inEffect(c.pinned().cfg); now != was || text(t, path) != before {
				t.Fatalf("in effect %s, was %s\n%s", now, was, text(t, path))
			}
			holds(t, c, path)
		})
	}
}

// The block without a name is given one: nothing has to be left.
func TestSwitch_NamingTheProviderAtTheSameAddress(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": "project_root: .\nllm: {model: m, api_base: \"http://localhost:8000/v1\", api_key: made-up-mine}\n"})
	if err := setModel("vllm", "x")(c); err != nil {
		t.Fatal(err)
	}
	holds(t, c, path)
	if got := inEffect(c.pinned().cfg); got != "vllm http://localhost:8000/v1 x made-up-mine map[]" {
		t.Fatalf("in effect %s\n%s", got, text(t, path))
	}
}

// The model of an entry is what an agent that names the provider asks for. The
// one chosen for the conversation is llm's.
func TestSwitch_KeepsTheModelOfAnEntry(t *testing.T) {
	const lab, twin = "  lab: {api_base: \"http://127.0.0.1:5/v1\", model: own}\n", "  twin: {api_base: \"http://127.0.0.1:4/v1\", model: twins}\n"
	for name, files := range map[string][2]string{
		"the project's": {"", "providers:\n" + lab + twin},
		"the user's":    {"providers:\n" + lab + twin, ""},
	} {
		t.Run(name, func(t *testing.T) {
			c, path := coreOver(t, files[0], map[string]string{".orchestra.yml": "project_root: .\nllm: {provider: vllm, model: m, api_base: \"http://127.0.0.1:3/v1\"}\n" + files[1]})
			for _, step := range []func(*Core) error{
				setModel("lab", "x"), setModel("lab", "x2"), setModel("vllm", "y"), setModel("lab", "own"), setModel("vllm", "own"),
				configureLLM(RuntimeConfigureLLMParams{Provider: "lab", Model: "z", APIKey: "made-up-typed"}),
				configureLLM(RuntimeConfigureLLMParams{Provider: "twin", APIKey: "made-up-typed"}), setModel("twin", "t"), setModel("vllm", "y"),
			} {
				if err := step(c); err != nil {
					t.Fatal(err)
				}
				fresh, err := config.Load(path)
				if err != nil {
					t.Fatal(err)
				}
				for _, cfg := range []*config.ProjectConfig{c.pinned().cfg, fresh} {
					for name, want := range map[string]string{"lab": "own", "twin": "twins"} {
						if _, l, err := app.ClientFor(cfg, name, "", nil); err != nil || l.Model != want {
							t.Fatalf("%s asks for %q, %v\n%s", name, l.Model, err, text(t, path))
						}
					}
				}
			}
		})
	}
}

// The user's file says the same of the provider as the project's own does. The
// lines are the project's all the same: a colleague has no such file.
func TestSwitch_AndBackKeepsWhatTheProjectSaysItself(t *testing.T) {
	for name, tc := range map[string]struct{ user, project string }{
		"the same":              {"llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm, api_key: made-up-user}\n", "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm} # ours\n"},
		"in an entry":           {"llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm}\n", "llm: {provider: vllm, model: gm}\nproviders:\n  vllm: {api_base: \"http://127.0.0.1:3/v1\"}\n"},
		"the user has an entry": {"providers:\n  vllm: {api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-user}\n", "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm}\n"},
		"by a variable":         {"llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm}\n", "llm: {provider: vllm, api_base: \"${GATE_URL}\", model: gm, api_key: \"${GATE_KEY}\"}\n"},
		"the user signs in":     {"llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm, auth: {token_command: [made-up-command]}, extra_body: {tok: made-up-token}}\n", "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm}\n"},
		"it signs in itself":    {"llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm, api_key: made-up-user}\n", "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm, auth: {token_command: [the-projects]}}\n"},
		"another case":          {"llm: {provider: VLLM, api_base: \"http://127.0.0.1:3/v1\", model: gm}\n", "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm}\n"},
	} {
		for how, back := range map[string]func(*Core) error{
			"set_model":     setModel("vllm", "y"),
			"configure_llm": configureLLM(RuntimeConfigureLLMParams{Provider: "vllm", Model: "y"}),
			"its address":   configureLLM(RuntimeConfigureLLMParams{Provider: "vllm", Model: "y", APIBase: "http://127.0.0.1:3/v1"}),
		} {
			t.Run(name+" "+how, func(t *testing.T) {
				lab := "  lab: {api_base: \"http://127.0.0.1:5/v1\", api_key: made-up-lab}\n"
				if !strings.Contains(tc.user, "providers:") {
					lab = "providers:\n" + lab
				}
				c, path := coreOver(t, tc.user+lab, map[string]string{".orchestra.yml": "project_root: . # here\n" + tc.project,
					config.EnvFileName: "GATE_URL=http://127.0.0.1:3/v1\nGATE_KEY=made-up-env\n"})
				bundle := func() string {
					l := c.pinned().cfg.LLM
					return fmt.Sprint(l.APIBase, l.APIKey, l.Auth, l.ExtraBody, l.TokenSource != nil)
				}
				first := bundle()
				for range 2 {
					for _, step := range []func(*Core) error{setModel("lab", "x"), back} {
						if err := step(c); err != nil {
							t.Fatal(err)
						}
						holds(t, c, path)
					}
				}
				if back := bundle(); back != first {
					t.Fatalf("back with %s, was %s\n%s", back, first, text(t, path))
				}
				if got := text(t, path); strings.Contains(tc.project, "GATE_URL") == strings.Contains(got, "127.0.0.1:3") || strings.Contains(got, "127.0.0.1:5") || strings.Contains(got, "made-up") || !strings.Contains(got, "# here") {
					t.Fatalf("got:\n%s", got)
				}
				put(t, config.GlobalConfigPath(), "{}\n")
				alone, err := config.Load(path)
				if err != nil || !strings.EqualFold(alone.LLM.Provider, "vllm") || alone.LLM.APIBase != "http://127.0.0.1:3/v1" {
					t.Fatalf("without the user's file: %v\n%s", err, text(t, path))
				}
			})
		}
	}
}

// A key typed for the provider the project names settles what an llm without a
// name in the user's file left open.
func TestSave_ATypedKeySettlesAnUnnamedLLM(t *testing.T) {
	c, path := coreOver(t, "llm: {api_base: \"http://127.0.0.1:3/v1\", model: gm, api_key: made-up-user}\n", map[string]string{".orchestra.yml": "project_root: .\nllm: {provider: openai, model: gpt}\n"})
	bearer := func(l config.LLMConfig) (string, error) {
		if l.TokenSource != nil {
			return l.TokenSource()
		}
		return l.APIKey, nil
	}
	if _, err := bearer(c.pinned().cfg.LLM); err == nil || !strings.Contains(err.Error(), "~/.orchestra/config.yml") || !strings.Contains(err.Error(), "provider:") {
		t.Fatalf("err = %v", err)
	}
	if err := configureLLM(RuntimeConfigureLLMParams{Provider: "openai", APIKey: "made-up-openai"})(c); err != nil {
		t.Fatal(err)
	}
	holds(t, c, path)
	fresh, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []*config.ProjectConfig{c.pinned().cfg, fresh} {
		if key, err := bearer(cfg.LLM); err != nil || key != "made-up-openai" || cfg.LLM.APIBase != "https://api.openai.com/v1" {
			t.Fatalf("%q, %v, at %s", key, err, cfg.LLM.APIBase)
		}
	}
}

// The first address of a config comes with a name, also when the client gives
// none.
func TestConfigureLLM_TheFirstAddressHasAName(t *testing.T) {
	for base, want := range map[string]string{"http://localhost:11434/v1": "ollama", "http://127.0.0.1:9/v1": "custom"} {
		c, path := coreOver(t, "", map[string]string{".orchestra.yml": "project_root: .\n"})
		if err := configureLLM(RuntimeConfigureLLMParams{APIBase: base, Model: "m"})(c); err != nil {
			t.Fatal(err)
		}
		holds(t, c, path)
		if l := c.pinned().cfg.LLM; l.Provider != want || l.APIBase != base || !strings.Contains(text(t, path), "provider: "+want) {
			t.Fatalf("%s at %s\n%s", l.Provider, l.APIBase, text(t, path))
		}
	}
}
