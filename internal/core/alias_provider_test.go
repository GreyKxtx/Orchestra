package core

import (
	"context"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

// An entry under a name of its own stands for a provider: chosen by that name,
// it is left by the provider's, for the place the provider has of its own.
func TestSetModel_AnAliasIsLeftForTheProviderItStandsFor(t *testing.T) {
	const (
		fast = "providers:\n  fast: {provider: vllm, api_base: \"http://127.0.0.1:5/v1\", api_key: made-up-fast}\n"
		at5  = "vllm http://127.0.0.1:5/v1 x made-up-fast map[]"
	)
	for name, tc := range map[string]struct{ user, project, own string }{
		"its own address":            {"", "project_root: .\nllm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:3/v1\", api_key: \"${VLLM_API_KEY}\"}\n" + fast, "vllm http://127.0.0.1:3/v1 x made-up-vllm map[]"},
		"the user's":                 {"llm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-user}\n", "project_root: .\n" + fast, "vllm http://127.0.0.1:3/v1 x made-up-user map[]"},
		"the user's, and a variable": {"llm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-user}\n", "project_root: .\n" + strings.Replace(fast, "made-up-fast", "\"${FAST_KEY}\"", 1), "vllm http://127.0.0.1:3/v1 x made-up-user map[]"},
		"the user's entry, the same": {"providers:\n  vllm: {api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-user}\n", "project_root: .\nllm: {provider: vllm, model: a}\n" + strings.Replace(fast, "made-up-fast", "\"${FAST_KEY}\"", 1), "vllm http://127.0.0.1:3/v1 x made-up-user map[]"},
		"the default one":            {"", "project_root: .\nllm: {provider: vllm, model: a}\n" + fast, "vllm http://localhost:8000/v1 x  map[]"},
		"an entry's":                 {"", "project_root: .\nllm: {provider: gate, model: a, api_base: \"http://127.0.0.1:9/v1\"}\n" + fast + "  vllm: {api_base: \"http://127.0.0.1:3/v1\"}\n", "vllm http://127.0.0.1:3/v1 x  map[]"},
		"a key and no base":          {"", "project_root: .\nllm: {provider: gate, model: a, api_base: \"http://127.0.0.1:9/v1\"}\n" + fast + "  vllm: {api_key: \"${VLLM_API_KEY}\"}\n", "vllm http://localhost:8000/v1 x made-up-vllm map[]"},
	} {
		for _, restart := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				c, path := coreOver(t, tc.user, map[string]string{".orchestra.yml": tc.project, config.EnvFileName: "VLLM_API_KEY=made-up-vllm\nFAST_KEY=made-up-fast\n"})
				for i, step := range []struct{ provider, want string }{
					{"fast", at5}, {"", at5}, {"fast", at5}, {"vllm", tc.own}, {"", tc.own}, {"vllm", tc.own}, {"fast", at5},
				} {
					if err := setModel(step.provider, "x")(c); err != nil {
						t.Fatalf("step %d, %q: %v\n%s", i, step.provider, err, text(t, path))
					}
					if got := inEffect(c.pinned().cfg); got != step.want {
						t.Fatalf("step %d, %q: in effect %s, want %s\n%s", i, step.provider, got, step.want, text(t, path))
					}
					holds(t, c, path)
					if restart {
						again, err := New(c.pinned().workspaceRoot, Options{LLMClient: idleLLM{}})
						if err != nil {
							t.Fatal(err)
						}
						t.Cleanup(func() { _ = again.Close() })
						c = again
					}
				}
			})
		}
	}
}

// While an alias is in use, a key typed for the provider itself is the
// provider's: it does not go to the alias's address.
func TestConfigureLLM_AKeyForTheProviderBesideItsAlias(t *testing.T) {
	c, path := coreOver(t, "", map[string]string{".orchestra.yml": "project_root: .\nllm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:5/v1\", api_key: \"${FAST_KEY}\"}\n" +
		"providers:\n  fast: {provider: vllm, api_base: \"http://127.0.0.1:5/v1\", api_key: \"${FAST_KEY}\"}\n  vllm: {api_base: \"http://127.0.0.1:3/v1\"}\n",
		config.EnvFileName: "FAST_KEY=made-up-fast\n"})
	list, err := c.RuntimeListProviders(context.Background(), RuntimeListProvidersParams{})
	if err != nil || list.ActiveProvider != "fast" {
		t.Errorf("active %v, %v", list, err)
	}
	if err := configureLLM(RuntimeConfigureLLMParams{Provider: "vllm", APIKey: "made-up-typed"})(c); err != nil {
		t.Fatal(err)
	}
	if got := inEffect(c.pinned().cfg); got != "vllm http://127.0.0.1:5/v1 a made-up-fast map[]" {
		t.Errorf("in effect %s", got)
	}
	holds(t, c, path)
	if p, _ := c.pinned().cfg.FindProvider("vllm"); p.APIKey != "made-up-typed" || !strings.HasSuffix(p.APIBase, ":3/v1") {
		t.Errorf("vllm: %s at %s", p.APIKey, p.APIBase)
	}
	// One typed for the alias is in effect at once.
	if err := configureLLM(RuntimeConfigureLLMParams{Provider: "fast", APIKey: "made-up-new"})(c); err != nil {
		t.Fatal(err)
	}
	if got := inEffect(c.pinned().cfg); got != "vllm http://127.0.0.1:5/v1 a made-up-new map[]" {
		t.Errorf("in effect %s\n%s", got, text(t, path))
	}
	holds(t, c, path)
}
