package core

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/sessionfile"
)

// The person has a key for corp and no address: it goes wherever llm: sends
// corp, and that the project says. Two questions meet here. Whose key goes to
// which address is the config's (LLMRegistry, FindProvider), who may have the
// chat's text is the trust's (MayHelp, MayEmbed), and everything a chat with a
// provider of its own asks needs a yes to both.
func TestChatHelpers_AnEntryWithoutAnAddress(t *testing.T) {
	const key = "made-up-user"
	type act struct {
		name, project string
		run           func(t *testing.T, c *Core, id string, model *provider)
	}
	say := func(mode string) func(t *testing.T, c *Core, id string, _ *provider) {
		return func(t *testing.T, c *Core, id string, _ *provider) { msg{mode: mode}.must(t, c, id) }
	}
	compact := func(t *testing.T, c *Core, id string, _ *provider) {
		msg{}.must(t, c, id)
		if _, err := c.SessionCompact(context.Background(), SessionCompactParams{SessionID: id}); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"another provider", "another entry of the same provider"} {
		for _, a := range []act{
			{"router", ", router: {enabled: true, fast_provider: corp, threshold_bytes: 1000000}}\n", compact},
			{"an agent", "}\nagents:\n  - {name: scribe, system_prompt: write, provider: corp}\n", say("scribe")},
			{"the planner", "}\norchestra: {planner: {provider: corp}}\n", say("orchestra")},
			{"embeddings", "}\nembed: {provider: corp, " + embedModel + "}\n", func(t *testing.T, c *Core, id string, model *provider) { searched(t, c, id, model, msg{}, itself) }},
		} {
			for _, named := range []string{"by the project", "by the person too"} {
				t.Run(kind+", "+a.name+", named "+named, func(t *testing.T) {
					mine, theirs := newProvider(t, nil), newProvider(t, nil)
					as := "mine"
					if kind != "another provider" {
						as = "corp"
					}
					global := fmt.Sprintf("providers:\n  corp: {api_key: %s, model: mc}\n  mine: {provider: %s, api_base: %q, api_key: made-up-mine, model: mb}\n", key, as, mine.base())
					if named != "by the project" {
						_, more, _ := strings.Cut(a.project, "}\n")
						if a.name == "router" {
							more = "llm: {router: {fast_provider: corp}}\n"
						}
						global += more
					}
					open := servedCore
					if a.name == "embeddings" {
						open = zoo
					}
					c, _ := open(t, global, fmt.Sprintf("llm: {provider: corp, api_base: %q, model: ma%s", theirs.base(), a.project), false)
					id := startSession(t, c)
					ask := func(when string) (atTheirs []asked) {
						t.Helper()
						theirs.all()
						a.run(t, c, id, mine)
						if mine.sent(key) {
							t.Fatalf("%s: corp's key was sent to the address of mine", when)
						}
						return theirs.all()
					}
					msg{provider: word("mine")}.must(t, c, id)
					if got := ask("untrusted"); len(got) != 0 {
						t.Fatalf("untrusted: the project's address was asked %s with the key %q", got[0].path, got[0].key)
					}
					trust(t, c)
					got := ask("trusted")
					if len(got) == 0 {
						t.Fatal("trusted: corp was not asked")
					}
					for _, r := range got {
						if r.key != key {
							t.Fatalf("trusted: corp was asked %s with the key %q", r.path, r.key)
						}
					}
				})
			}
		}
	}
}

// What a chat's client may fall back on has a key only with the address the key
// is for, whatever the trust says of it.
func TestChatHelpers_TheRegistryOfAChat(t *testing.T) {
	c, _ := servedCore(t, "providers:\n  corp: {api_key: made-up-user, model: mc}\n  mine: {provider: corp, api_base: \"http://127.0.0.1:1/v1\", api_key: made-up-mine, model: mb}\n",
		"llm: {provider: corp, api_base: \"http://127.0.0.1:2/v1\", model: ma, fallback_provider: corp}\n", false)
	for _, trusted := range []bool{false, true} {
		if trusted {
			trust(t, c)
		}
		cfg, _, err := chatConfig(c.pinned().cfg, sessionfile.ModelChoice{Provider: "mine", Model: "mb"})
		if err != nil {
			t.Fatal(err)
		}
		p, ok := app.Registry(cfg).FindProvider("corp")
		if !ok || config.NormalizeAPIBase(p.APIBase) != "http://127.0.0.1:2/v1" || (p.APIKey == "made-up-user") != trusted {
			t.Errorf("trusted %v: corp is at %q with the key %q (%v)", trusted, p.APIBase, p.APIKey, ok)
		}
	}
}
