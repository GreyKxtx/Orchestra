package core_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
)

// Only the provider's own cloud address needs a key: at an address of one's
// own the provider is connected without one.
func TestAProviderAtItsOwnAddressNeedsNoKey(t *testing.T) {
	for name, tc := range map[string]struct {
		provider, base string
		needs          bool
	}{
		"own address":                  {"openai", "http://127.0.0.1:9/v1", false},
		"the cloud":                    {"openai", "https://api.openai.com/v1", true},
		"the cloud, written otherwise": {"openai", "https://API.openai.com", true},
		"a service of one's own name":  {"azure", "https://mine.openai.azure.com", true},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("OPENAI_API_KEY", "")
			root := t.TempDir()
			cfg := config.DefaultConfig(root)
			cfg.ProjectRoot = root
			cfg.LLM.Provider, cfg.LLM.APIBase, cfg.LLM.APIKey, cfg.LLM.Model = tc.provider, tc.base, "", "fake-model"
			if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
				t.Fatal(err)
			}
			c, err := core.New(root, core.Options{LLMClient: stubLLM{}})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = c.Close() })
			list, err := c.RuntimeListProviders(context.Background(), core.RuntimeListProvidersParams{})
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, p := range list.Providers {
				if p.Key != tc.provider {
					continue
				}
				found = true
				if p.NeedsKey != tc.needs || p.Ready == tc.needs || !p.Configured {
					t.Fatalf("needs_key %v, ready %v, configured %v", p.NeedsKey, p.Ready, p.Configured)
				}
			}
			if !found {
				t.Fatal("not listed")
			}
			orch, err := c.RuntimeGetOrchestra(core.RuntimeGetOrchestraParams{})
			if err != nil {
				t.Fatal(err)
			}
			if got := orch.Named[tc.provider]; got.NeedsKey != tc.needs {
				t.Fatalf("roles say needs_key %v", got.NeedsKey)
			}
		})
	}
}

// A providers: entry without an address of its own is asked at the main one, and
// the roles judge the key by that address, as the provider list does.
func TestTheRolesJudgeAKeyByTheAddressTheEntryResolvesTo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("OPENAI_API_KEY", "")
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	cfg.ProjectRoot = root
	cfg.LLM.Provider, cfg.LLM.APIBase, cfg.LLM.APIKey, cfg.LLM.Model = "openai", "http://127.0.0.1:9/v1", "", "fake-model"
	cfg.Providers = map[string]config.LLMConfig{"openai": {Model: "fake-model"}}
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	c, err := core.New(root, core.Options{LLMClient: stubLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	orch, err := c.RuntimeGetOrchestra(core.RuntimeGetOrchestraParams{})
	if err != nil {
		t.Fatal(err)
	}
	if orch.Named["openai"].NeedsKey {
		t.Fatalf("roles say a key is needed: %+v", orch.Named["openai"])
	}
}
