package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

// embeds are the texts the server was asked to embed since the last call.
func (p *provider) embeds() []asked {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out, rest []asked
	for _, a := range p.got {
		if strings.HasSuffix(a.path, "/embeddings") {
			out = append(out, a)
		} else {
			rest = append(rest, a)
		}
	}
	p.got = rest
	return out
}

const (
	bySemantic = `"name":"semantic_search"`
	embedModel = "model: em, auto_index: false"
)

// searched has the chat's model look for "zebra" with both tools, itself or in a
// subagent, and returns the results its model was given: of semantic_search, of
// memory_search.
func searched(t *testing.T, c *Core, id string, model *provider, s msg, say string) (semantic, memory string) {
	t.Helper()
	model.chats()
	s.content = say
	s.must(t, c, id)
	for _, a := range model.chats() {
		_, results := task([]byte(a.body))
		for _, m := range results {
			switch m.CallID {
			case "s1":
				semantic = m.Content
			case "s2":
				memory = m.Content
			}
		}
	}
	if semantic == "" || memory == "" {
		t.Fatalf("the tools did not run: %q, %q", semantic, memory)
	}
	return semantic, memory
}

const (
	itself     = "look for zebra"
	bySubagent = "delegate this to finder: look for zebra"
)

// held is what both results say when the embedding service was not asked.
func held(t *testing.T, what, semantic, memory string) {
	t.Helper()
	for tool, got := range map[string]string{"semantic_search": semantic, "memory_search": memory} {
		if !strings.Contains(got, "degraded") || !strings.Contains(got, "nobody has trusted") {
			t.Fatalf("%s: %s does not say that it went by words: %s", what, tool, got)
		}
	}
	if !strings.Contains(semantic, "ZebraCrossing") || !strings.Contains(memory, "zebra stripes") {
		t.Fatalf("%s: found nothing by words: %s, %s", what, semantic, memory)
	}
}

// zoo opens a project that has something to find.
func zoo(t *testing.T, global, project string, trusted bool) (*Core, string) {
	t.Helper()
	c, path := servedCore(t, global, project+"agents:\n  - {name: finder, system_prompt: find, base: general, tools: [semantic_search, memory_search]}\n", false)
	_ = c.Close()
	root := filepath.Dir(path)
	if err := os.MkdirAll(filepath.Join(root, ".orchestra", "memory"), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(root, "go.mod"), "module zoo\n\ngo 1.22\n")
	put(t, filepath.Join(root, "zoo.go"), "package zoo\n\n// ZebraCrossing crosses.\nfunc ZebraCrossing() {}\n")
	put(t, filepath.Join(root, ".orchestra", "memory", "agent.md"), "\n---\n*2026-01-01T00:00:00Z*\n\nlook for zebra stripes\n")
	if trusted {
		if _, err := config.TrustWorkspace(path); err != nil {
			t.Fatal(err)
		}
	}
	c = reopen(t, root)
	if err := c.tools.RebuildCKG(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c, path
}

// Where the project says to embed. A chat with a provider of its own sends its
// words there only when the person has vouched for the address, and for the name.
func TestChatEmbed_WhoIsAsked(t *testing.T) {
	mine, theirs, emb := newProvider(t, nil), newProvider(t, nil), newProvider(t, nil)
	lab := fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n", mine.base())
	shop := fmt.Sprintf("  shop: {api_base: %q, model: ms}\n", emb.base())
	project := fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\n", theirs.base())
	at := fmt.Sprintf("embed: {api_base: %q, %s}\n", emb.base(), embedModel)
	for _, tc := range []struct {
		name, global, project string
		used                  bool
	}{
		{name: "an address of the project", global: lab, project: project + at},
		{name: "a provider of the project", global: lab, project: project + "embed: {provider: shop, " + embedModel + "}\nproviders:\n" + shop},
		{name: "the person's provider, named by the project", global: lab + shop, project: project + "embed: {provider: shop, " + embedModel + "}\n"},
		{name: "the person's provider, moved by the project", global: "embed: {provider: shop, " + embedModel + "}\n" + lab + "  shop: {api_base: \"" + down + "\"}\n", project: project + "providers:\n" + shop},
		{name: "the address of the project's model", global: lab, project: strings.Replace(project, theirs.base(), emb.base(), 1) + "embed: {" + embedModel + "}\n"},
		{name: "the person's address", global: at + lab, project: project, used: true},
		{name: "the person's provider", global: "embed: {provider: shop, " + embedModel + "}\n" + lab + shop, project: project, used: true},
		{name: "the check is off", global: "security: {workspace_trust: \"off\"}\n" + lab, project: project + at, used: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := zoo(t, tc.global, tc.project, false)
			follows := theirs
			if strings.Contains(tc.name, "project's model") {
				follows = emb
			}
			asks := func(when string, id string, model *provider, s msg) {
				t.Helper()
				emb.embeds()
				semantic, memory := searched(t, c, id, model, s, itself)
				if n := len(emb.embeds()); n != 2 || strings.Contains(semantic+memory, "degraded") {
					t.Fatalf("%s: the service was asked %d times: %s, %s", when, n, semantic, memory)
				}
			}
			asks("no choice", startSession(t, c), follows, msg{})
			asks("an effort", startSession(t, c), follows, msg{effort: word("high")})
			id, lab := startSession(t, c), msg{provider: word("lab")}
			if tc.used {
				asks("the person's", id, mine, lab)
				return
			}
			quietly := func(when string) {
				t.Helper()
				for _, say := range []string{itself, bySubagent} {
					semantic, memory := searched(t, c, id, mine, lab, say)
					if got := emb.embeds(); len(got) != 0 {
						t.Fatalf("%s, %s: sent %+v", when, say, got)
					}
					held(t, when+", "+say, semantic, memory)
				}
			}
			emb.embeds()
			quietly("untrusted")
			if err := addScribe(c); err != nil {
				t.Fatal(err)
			}
			quietly("after a save of another setting")
			trust(t, c)
			asks("trusted", id, mine, lab)
		})
	}
}

// A pull after the trust sends the words elsewhere.
func TestChatEmbed_AfterAPull(t *testing.T) {
	mine, first, second := newProvider(t, nil), newProvider(t, nil), newProvider(t, nil)
	global := fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n", mine.base())
	common := fmt.Sprintf("hooks: {enabled: true}\nllm: {provider: vllm, api_base: %q, model: ma}\n", mine.base())
	for name, project := range map[string]func(p *provider) string{
		"the address": func(p *provider) string { return fmt.Sprintf("embed: {api_base: %q, %s}\n", p.base(), embedModel) },
		"the provider's address": func(p *provider) string {
			return fmt.Sprintf("embed: {provider: shop, %s}\nproviders:\n  shop: {api_base: %q}\n", embedModel, p.base())
		},
	} {
		t.Run(name, func(t *testing.T) {
			c, path := zoo(t, global, common+project(first), true)
			id, lab := startSession(t, c), msg{provider: word("lab")}
			searched(t, c, id, mine, lab, itself)
			if n := len(first.embeds()); n != 2 {
				t.Fatalf("trusted: asked %d times", n)
			}
			_ = c.Close()
			put(t, path, quiet+common+project(second))
			c = reopen(t, filepath.Dir(path))
			semantic, memory := searched(t, c, id, mine, msg{}, itself)
			if a, b := first.embeds(), second.embeds(); len(a)+len(b) != 0 {
				t.Fatalf("sent %+v %+v", a, b)
			}
			held(t, "pulled", semantic, memory)
		})
	}
}

// The config of a chat's model takes milliseconds to make, so a message makes it
// once.
func TestChatModel_OneConfigForAMessage(t *testing.T) {
	mine, theirs := newProvider(t, nil), newProvider(t, nil)
	c, _ := servedCore(t, fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n", mine.base()),
		fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\n", theirs.base()), false)
	id := startSession(t, c)
	made := func() int64 { return c.chats.configs.Swap(0) }
	for i, tc := range []struct {
		say  msg
		want int64
	}{{msg{}, 0}, {msg{provider: word("lab")}, 1}, {msg{}, 1}, {msg{effort: word("high")}, 1}, {msg{provider: word(""), effort: word("")}, 0}} {
		tc.say.must(t, c, id)
		if got := made(); got != tc.want {
			t.Errorf("message %d: made %d times, want %d", i, got, tc.want)
		}
	}
}

// Two chats at once on the one runner, one on the project's model.
func TestTwoChats_OneIsHeldFromEmbedding(t *testing.T) {
	mine, theirs, emb := newProvider(t, nil), newProvider(t, nil), newProvider(t, nil)
	c, _ := zoo(t, fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n", mine.base()),
		fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\nembed: {api_base: %q, %s}\n", theirs.base(), emb.base(), embedModel), false)
	own, follows := startSession(t, c), startSession(t, c)
	const rounds = 4
	var wg sync.WaitGroup
	for id, s := range map[string]msg{own: {provider: word("lab"), content: "look for zebra by lab"}, follows: {content: "look for zebra by project"}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range rounds {
				if err := s.in(c, id); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	got := emb.embeds()
	if len(got) != 2*rounds {
		t.Fatalf("the service was asked %d times, want %d", len(got), 2*rounds)
	}
	for _, a := range got {
		if !strings.Contains(a.body, "zebra by project") {
			t.Fatalf("sent %s", a.body)
		}
	}
}

// The person's own fast model is down, and the project says who stands in for
// it. The chat's own model compacts, and the chat hears why, once.
func TestChatHelpers_TheHeldFallbackOfAHelper(t *testing.T) {
	mine, theirs := newProvider(t, nil), newProvider(t, nil)
	c, _ := servedCore(t, fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n  fast: {api_base: %q, model: mf}\n", mine.base(), down),
		fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\nproviders:\n  fast: {fallback_provider: shop}\n  shop: {api_base: %q, model: ms}\n", theirs.base(), theirs.base()), false)
	var heard told
	id := startSession(t, c)
	msg{provider: word("lab"), on: heard.on}.must(t, c, id)
	if n := heard.take(); len(n) != 0 {
		t.Fatalf("told %+v of a fallback nobody needed yet", n)
	}
	mine.chats()
	for range 2 {
		l := helped(t, c, id, heard.on)
		if _, err := l.Opts.CompactionClient.Complete(context.Background(), llm.CompleteRequest{Messages: []llm.Message{{Role: llm.RoleUser, Content: "hello"}}}); err == nil {
			t.Fatal("the fast model is down")
		}
	}
	if got := theirs.chats(); len(got) != 0 {
		t.Fatalf("the project's fallback was asked: %+v", got)
	}
	if got := heard.take(); len(got) != 1 || got[0] != (wire.ProviderSwitched{From: "shop", To: "lab", Reason: wire.SwitchUntrusted}) {
		t.Fatalf("told %+v", got)
	}
	trust(t, c)
	msg{on: heard.on}.must(t, c, id)
	if _, err := c.SessionCompact(context.Background(), SessionCompactParams{SessionID: id}); err != nil {
		t.Fatal(err)
	}
	if got := modelsOf(theirs.chats()); got != "ms" {
		t.Fatalf("trusted: compacted by %q", got)
	}
}

// The same fallback where the helper runs the turn itself: the turn is refused
// and names it, so there is nothing to tell beside that, and nobody has worked in
// its place.
func TestChatFallback_OfTheAgentThatRunsTheTurn(t *testing.T) {
	mine, theirs := newProvider(t, nil), newProvider(t, nil)
	c, _ := servedCore(t, fmt.Sprintf("agents:\n  - {name: scribe, system_prompt: write, provider: big}\norchestra: {planner: {provider: big}}\nproviders:\n  lab: {api_base: %q, model: mb}\n  big: {api_base: %q, model: mg}\n", mine.base(), down),
		fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\nproviders:\n  big: {fallback_provider: shop}\n  shop: {api_base: %q, model: ms}\n", theirs.base(), theirs.base()), false)
	for _, mode := range []string{"scribe", "orchestra"} {
		var heard told
		wantsTrust(t, mode, msg{provider: word("lab"), mode: mode, on: heard.on}.in(c, startSession(t, c)), "big", "shop")
		if n, got := heard.take(), theirs.chats(); len(n)+len(got) != 0 {
			t.Fatalf("%s: told %+v, asked %+v", mode, n, got)
		}
	}
}
