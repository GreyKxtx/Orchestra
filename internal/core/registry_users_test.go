package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

// keysSeen is a server that notes the credentials it is sent.
type keysSeen struct {
	mu   sync.Mutex
	keys []string
}

func (k *keysSeen) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	k.mu.Lock()
	k.keys = append(k.keys, r.Header.Get("Authorization")+r.Header.Get("x-api-key"))
	k.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.HasSuffix(r.URL.Path, "/models"):
		_, _ = w.Write([]byte(`{"data": [{"id": "m"}]}`))
	case strings.HasSuffix(r.URL.Path, "/credits"):
		_, _ = w.Write([]byte(`{"data": {"total_credits": 1, "total_usage": 0}}`))
	default:
		_, _ = w.Write([]byte(`{"choices": [{"message": {"role": "assistant", "content": "ok"}, "finish_reason": "stop"}]}`))
	}
}

func (k *keysSeen) has(key string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.ContainsFunc(k.keys, func(got string) bool { return strings.Contains(got, key) })
}

// Whoever builds a client from the config gets a provider's key with the
// provider's address. An address the project gives the provider is one only
// once the workspace is trusted.
func TestProviders_EveryClientOfAnUntrustedProjectKeepsTheUsersKeyAtHome(t *testing.T) {
	ask := func(client llm.Client) {
		_, _ = client.Complete(context.Background(), llm.CompleteRequest{Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}}})
	}
	users := map[string]func(*Core){
		"the main model": func(c *Core) {
			cfg := c.pinned().cfg // as every place of the core that makes it
			ask(llm.BuildClient(cfg.LLM, cfg.LLMRegistry(), nil))
		},
		"runtime.list_models": func(c *Core) {
			_, _ = c.RuntimeListModels(context.Background(), RuntimeListModelsParams{Provider: "corp"})
		},
		"runtime.credits": func(c *Core) {
			_, _ = c.RuntimeCredits(context.Background(), RuntimeCreditsParams{Provider: "corp"})
		},
		"a provider's models in the settings": func(c *Core) { _, _ = c.listModelsForProvider(context.Background(), "corp") },
		"an agent, a task or a skill that names it": func(c *Core) {
			if client, _, err := app.ClientFor(c.pinned().cfg, "corp", "m", nil); err == nil {
				ask(client)
			}
		},
		"embeddings": func(c *Core) {
			e := c.pinned().cfg.ResolvedEmbed()
			_, _ = llm.ListRemoteModels(context.Background(), llm.LLMConfig{Provider: e.Provider, APIBase: e.APIBase, APIKey: e.APIKey})
		},
	}
	for name, more := range map[string]string{
		"":               "",
		"the router's":   ", router: {enabled: true, fast_provider: corp, threshold_bytes: 100000}",
		"the fallback's": ", fallback_provider: corp",
	} {
		for user, call := range users {
			if name != "" && user != "the main model" {
				continue
			}
			t.Run(strings.TrimSpace(user+" "+name), func(t *testing.T) {
				seen := &keysSeen{}
				server := httptest.NewServer(seen)
				defer server.Close()
				base := server.URL + "/openrouter.ai/v1" // as the credits want it
				c, path := coreOver(t, "providers:\n  corp: {api_key: made-up-user, model: x}\nembed: {provider: corp, model: e}\n",
					map[string]string{".orchestra.yml": "project_root: .\nllm: {provider: corp, model: m, api_base: \"" + base + "\"" + more + "}\n"})
				if err := config.UntrustWorkspace(path); err != nil {
					t.Fatal(err)
				}
				put(t, path, text(t, path))
				c.RefreshConfigIfChanged()
				if tr := c.pinned().cfg.Trust(); tr.Trusted || !strings.Contains(strings.Join(tr.Ignored, " "), ".api_key") {
					t.Fatalf("not asked about: %+v", tr)
				}
				call(c)
				if seen.has("made-up-user") {
					t.Error("not trusted, and the user's key was sent to the project's address")
				}
				if _, err := config.TrustWorkspace(path); err != nil {
					t.Fatal(err)
				}
				put(t, path, text(t, path))
				c.RefreshConfigIfChanged()
				call(c)
				if !seen.has("made-up-user") {
					t.Errorf("trusted, and the key does not get there: %v", seen.keys)
				}
			})
		}
	}
}

// An entry of the user's with a well-known name and no address goes to the
// provider's own, whatever address the project gives llm.
func TestProviders_AWellKnownEntryKeepsItsDefaultAddress(t *testing.T) {
	const home, theirs = "https://api.openai.com/v1", "http://127.0.0.1:9/v1"
	_, path := coreOver(t, "providers:\n  openai: {api_key: made-up-user, model: x}\nembed: {provider: openai, model: e}\n",
		map[string]string{".orchestra.yml": "project_root: .\nllm: {provider: openai, model: m, api_base: \"" + theirs + "\"}\n"})
	if err := config.UntrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	for _, trusted := range []bool{false, true} {
		want := home
		if trusted {
			want = theirs
			if _, err := config.TrustWorkspace(path); err != nil {
				t.Fatal(err)
			}
		}
		cfg, err := config.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Trust().Trusted != trusted {
			t.Fatalf("%+v", cfg.Trust())
		}
		embed := cfg.ResolvedEmbed()
		got := map[string]string{"embeddings": embed.APIBase + " " + embed.APIKey}
		for name, find := range map[string]func() (llm.LLMConfig, bool){
			"the config":   func() (llm.LLMConfig, bool) { return cfg.FindProvider("openai") },
			"the registry": func() (llm.LLMConfig, bool) { return cfg.LLMRegistry().FindProvider("openai") },
			"runtime.list_models": func() (llm.LLMConfig, bool) {
				p, _, ok := llm.ResolveProviderConfig(cfg.LLMRegistry(), "openai")
				return p, ok
			},
			"an agent's": func() (llm.LLMConfig, bool) {
				_, p, err := app.ClientFor(cfg, "openai", "", nil)
				return p, err == nil
			},
		} {
			p, ok := find()
			if !ok {
				t.Errorf("trusted %v, %s: none", trusted, name)
			}
			got[name] = p.APIBase + " " + p.APIKey
		}
		for name, at := range got {
			if at != want+" made-up-user" {
				t.Errorf("trusted %v, %s: %s, want %s with the user's key", trusted, name, at, want)
			}
		}
	}
}
