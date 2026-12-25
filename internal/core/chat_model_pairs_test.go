package core

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/llm"
)

// A chat's model is put into a config of its own, which no load has looked at.
// The person has a key for a provider and has written no address beside it; the
// project has a server under that provider's name, or under another name for it.
// Whatever a chat chooses, the key does not come to that server, and nothing a
// turn builds a client from has the two together.
func TestChatModel_AKeyWithoutAnAddressStaysAway(t *testing.T) {
	const key = "made-up-person"
	for _, name := range []string{"corp", "openai"} { // unknown to the catalogue, and known
		for _, setup := range []struct{ what, project string }{
			{"the project's llm goes elsewhere", "llm: {provider: %[1]s, api_base: %[2]q, model: ma}\n"},
			{"the project has another name for it", "llm: {provider: vllm, api_base: %[3]q, model: ma}\nproviders:\n  slow: {provider: %[1]s, api_base: %[2]q, api_key: made-up-project, model: ms}\n"},
			{"another name, and no key", "llm: {provider: vllm, api_base: %[3]q, model: ma}\nproviders:\n  slow: {provider: %[1]s, api_base: %[2]q, model: ms}\n"},
		} {
			for _, trusted := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s, %s, trusted %v", name, setup.what, trusted), func(t *testing.T) {
					mine, theirs := newProvider(t, nil), newProvider(t, nil)
					c, _ := servedCore(t, fmt.Sprintf("providers:\n  %s: {api_key: %s, model: mk}\n  lab: {api_base: %q, model: mb}\n", name, key, mine.base()),
						fmt.Sprintf(setup.project+"# %[3]s\n", name, theirs.base(), mine.base()), false)
					before := together(t, c.pinned().cfg, key, theirs.base())
					if trusted {
						trust(t, c)
						before = together(t, c.pinned().cfg, key, theirs.base())
					}
					for _, choice := range []sessionfile.ModelChoice{
						{Provider: name, Model: "m"}, {Provider: "slow", Model: "m"}, {Provider: "lab", Model: "mb"}, {Provider: "vllm", Model: "m"}, {Model: "m"}, {ReasoningEffort: "high"},
					} {
						what := fmt.Sprintf("%+v", choice)
						if p, _ := c.pinned().cfg.EndpointOf(choice.Provider); !strings.Contains(p.APIBase, "127.0.0.1") {
							continue // the provider's own cloud, which no test asks
						}
						view, err := c.pinned().forChat(context.Background(), chosenModel{choice: choice}, false)
						if err != nil {
							continue // refused, so no turn has it
						}
						for _, pair := range together(t, view.cfg, key, theirs.base()) {
							if !slices.Contains(before, pair) {
								t.Errorf("%s: the key goes with the project's address in %s", what, pair)
							}
						}
						_, _ = view.llmClient.Complete(context.Background(), llm.CompleteRequest{Messages: []llm.Message{{Role: llm.RoleUser, Content: "hello"}}})
					}
					theirs.mu.Lock()
					defer theirs.mu.Unlock()
					if theirs.keys[key] && len(before) == 0 {
						t.Error("the key came to the project's server")
					}
				})
			}
		}
	}
}

// together are the places that have the key at base, of all that a turn builds
// its clients from. FindProvider of a chat's own config is none of them: the
// registry and the helpers ask the project's.
func together(t *testing.T, cfg *config.ProjectConfig, key, base string) []string {
	t.Helper()
	var out []string
	note := func(where string, l llm.LLMConfig) {
		if l.APIKey == key && config.NormalizeAPIBase(l.APIBase) == base {
			out = append(out, where)
		}
	}
	note("llm", cfg.LLM)
	reg := app.Registry(cfg)
	for name := range cfg.Providers {
		p, _ := reg.FindProvider(name)
		note("the registry "+name, p)
		if m, err := app.ModelFor(cfg, nil, app.Named{Provider: name, Model: "m"}, nil); err == nil {
			note("a helper "+name, m.LLM)
		}
	}
	e := cfg.ResolvedEmbed()
	note("embed", llm.LLMConfig{APIBase: e.APIBase, APIKey: e.APIKey})
	return out
}
