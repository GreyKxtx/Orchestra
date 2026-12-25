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
	"github.com/orchestra/orchestra/internal/skillrun"
	"github.com/orchestra/orchestra/internal/workflow"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// down is an address where nobody can listen.
const down = "http://127.0.0.1:0/v1"

// told collects the switches a chat hears of.
type told struct {
	mu  sync.Mutex
	got []wire.ProviderSwitched
}

func (l *told) on(_ string, p any) {
	if ev, ok := p.(wire.AgentEvent); ok && ev.Type == wire.EventProviderSwitched {
		l.mu.Lock()
		l.got = append(l.got, ev.Data.(wire.ProviderSwitched))
		l.mu.Unlock()
	}
}

func (l *told) take() []wire.ProviderSwitched {
	l.mu.Lock()
	defer l.mu.Unlock()
	got := l.got
	l.got = nil
	return got
}

// wantsTrust is the answer to a chat whose provider is down and whose fallback
// nobody has vouched for.
func wantsTrust(t *testing.T, what string, err error, chosen, fallback string) {
	t.Helper()
	pe, ok := protocol.AsError(err)
	if !ok || pe.Code != protocol.InvalidParams {
		t.Fatalf("%s: got %v", what, err)
	}
	if data, _ := pe.Data.(map[string]any); data["reason"] != "provider_unavailable" || data["provider"] != chosen || data["fallback"] != fallback || data["needs_trust"] != true {
		t.Fatalf("%s: data %v", what, pe.Data)
	}
	for _, w := range []string{`"` + chosen + `"`, `"` + fallback + `"`, "Trust this project"} {
		if !strings.Contains(pe.Message, w) {
			t.Fatalf("%s: %q does not say %s", what, pe.Message, w)
		}
	}
}

func trust(t *testing.T, c *Core) {
	t.Helper()
	if _, err := c.WorkspaceTrust(context.Background(), WorkspaceTrustParams{}); err != nil {
		t.Fatal(err)
	}
}

// The chat's provider is down. What it is told to fall back on gets the chat's
// text only when the person named it, and its address, or vouched for both.
func TestChatFallback_OnlyOneThePersonVouchedFor(t *testing.T) {
	theirs, other := newProvider(t, nil), newProvider(t, nil)
	keyless := fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n", down)
	keyed := fmt.Sprintf("providers:\n  lab: {api_base: %q, api_key: made-up-key, model: mb}\n", down)
	shop := func(base string) string { return fmt.Sprintf("  shop: {api_base: %q, model: ms}\n", base) }
	names := fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma, fallback_provider: shop}\n", other.base())
	plain := fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\n", other.base())
	for _, tc := range []struct {
		name, global, project, local string
		off, used                    bool
	}{
		{name: "named and addressed by the project", global: keyless, project: names + "providers:\n" + shop(theirs.base())},
		{name: "with a key", global: keyed, project: names + "providers:\n" + shop(theirs.base())},
		{name: "named by the project, at the person's address", global: keyless + shop(theirs.base()), project: names},
		{name: "named by the person, moved by the project", global: "llm: {fallback_provider: shop}\n" + keyless + shop(other.base()), project: plain + "providers:\n" + shop(theirs.base())},
		{name: "named by the local file", global: keyless + shop(theirs.base()), project: plain, local: "llm: {fallback_provider: shop}\n"},
		{name: "the person's", global: "llm: {fallback_provider: shop}\n" + keyless + shop(theirs.base()), project: plain, used: true},
		{name: "the check is off", global: "security: {workspace_trust: \"off\"}\n" + keyless, project: names + "providers:\n" + shop(theirs.base()), off: true, used: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, path := servedCore(t, tc.global, tc.project, false)
			if tc.local != "" {
				_ = c.Close()
				put(t, filepath.Join(filepath.Dir(path), config.LocalOverlayName), tc.local)
				c = reopen(t, filepath.Dir(path))
			}
			theirs.chats()
			other.chats()
			id := startSession(t, c)
			var heard told
			answered := func(when string) {
				t.Helper()
				for i, want := range []int{1, 0} {
					s := msg{on: heard.on}
					if i == 0 {
						s.provider = word("lab")
					}
					s.must(t, c, id)
					if got := heard.take(); len(got) != want || want > 0 && got[0] != (wire.ProviderSwitched{From: "lab", To: "shop", Reason: wire.SwitchUnreachable}) {
						t.Fatalf("%s, message %d: told %+v", when, i, got)
					}
				}
				if got := modelsOf(theirs.chats()); got != "ms" {
					t.Fatalf("%s: the fallback was asked for %q", when, got)
				}
				if _, err := c.SessionCompact(context.Background(), SessionCompactParams{SessionID: id}); err != nil {
					t.Fatal(err)
				}
				if got := modelsOf(theirs.chats()); got != "ms" {
					t.Fatalf("%s: compacted by %q", when, got)
				}
			}
			if tc.used {
				answered("at once")
				return
			}
			held := func(when string) {
				t.Helper()
				wantsTrust(t, when, msg{provider: word("lab"), on: heard.on}.in(c, id), "lab", "shop")
				wantsTrust(t, when+", the next message", msg{on: heard.on}.in(c, id), "lab", "shop")
				_, err := c.SessionCompact(context.Background(), SessionCompactParams{SessionID: id})
				wantsTrust(t, when+", compaction", err, "lab", "shop")
				if a, b, n := theirs.chats(), other.chats(), heard.take(); len(a)+len(b)+len(n) != 0 {
					t.Fatalf("%s: asked %+v %+v, told %+v", when, a, b, n)
				}
			}
			held("untrusted")
			// A save of another setting is not about the fallback.
			if err := addScribe(c); err != nil {
				t.Fatal(err)
			}
			held("after a save")
			trust(t, c)
			answered("trusted")
		})
	}
}

// A pull changes the name of the fallback, or its address, after the trust.
func TestChatFallback_AfterAPull(t *testing.T) {
	theirs, other := newProvider(t, nil), newProvider(t, nil)
	project := func(name, base string) string {
		return fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma, fallback_provider: %s}\nproviders:\n  shop: {api_base: %q, model: ms}\n  mall: {api_base: %q, model: mm}\n",
			other.base(), name, base, other.base())
	}
	c, path := servedCore(t, fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n", down), project("shop", theirs.base()), true)
	id := startSession(t, c)
	msg{provider: word("lab")}.must(t, c, id)
	if got := modelsOf(theirs.chats()); got != "ms" {
		t.Fatalf("asked for %q", got)
	}
	for _, pulled := range []struct{ name, base string }{{"mall", theirs.base()}, {"shop", other.base()}} {
		_ = c.Close()
		put(t, path, quiet+project(pulled.name, pulled.base))
		c = reopen(t, filepath.Dir(path))
		theirs.chats()
		other.chats()
		wantsTrust(t, pulled.name, msg{}.in(c, id), "lab", pulled.name)
		if a, b := theirs.chats(), other.chats(); len(a)+len(b) != 0 {
			t.Fatalf("%+v: asked %+v %+v", pulled, a, b)
		}
	}
	trust(t, c)
	msg{}.must(t, c, id)
	if got := modelsOf(other.chats()); got != "ms" {
		t.Fatalf("trusted again: asked for %q", got)
	}
}

// Nothing is said of a fallback nobody needs, and a chat that has chosen no
// model has the project's, fallback and all.
func TestChatFallback_WhoIsNotConcerned(t *testing.T) {
	mine, theirs := newProvider(t, nil), newProvider(t, nil)
	c, _ := servedCore(t, fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n", mine.base()),
		fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma, fallback_provider: shop}\nproviders:\n  shop: {api_base: %q, model: ms}\n", down, theirs.base()), false)
	var heard told
	msg{provider: word("lab"), on: heard.on}.must(t, c, startSession(t, c))
	if a, b, n := modelsOf(mine.chats()), theirs.chats(), heard.take(); a != "mb" || len(b)+len(n) != 0 {
		t.Fatalf("a provider that answers: asked %q and %+v, told %+v", a, b, n)
	}
	for name, s := range map[string]msg{"no choice": {}, "an effort": {effort: word("high")}} {
		s.on = heard.on
		id := startSession(t, c)
		s.must(t, c, id)
		if got, n := modelsOf(theirs.chats()), heard.take(); got != "ms" || len(n) != 1 || n[0].Reason != wire.SwitchUnreachable {
			t.Fatalf("%s: asked for %q, told %+v", name, got, n)
		}
		if _, err := c.SessionCompact(context.Background(), SessionCompactParams{SessionID: id}); err != nil {
			t.Fatal(err)
		}
		if got := modelsOf(theirs.chats()); got != "ms" {
			t.Fatalf("%s: compacted by %q", name, got)
		}
	}
	// A model of the project's own provider is a choice too.
	wantsTrust(t, "a model alone", msg{model: word("m2")}.in(c, startSession(t, c)), "vllm", "shop")
	if got := theirs.chats(); len(got) != 0 {
		t.Fatalf("asked %+v", got)
	}
}

// helped is a launch of the chat's turn, for the helpers that only a model
// calls.
func helped(t *testing.T, c *Core, id string, on func(string, any)) *agentLaunch {
	t.Helper()
	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, id)
	if err != nil {
		t.Fatal(err)
	}
	sess.Lock()
	choice := sess.ModelChoice()
	sess.Unlock()
	view, err := c.pinned().forChat(context.Background(), chosenModel{choice: choice}, false)
	if err != nil {
		t.Fatal(err)
	}
	l, err := view.prepareAgentLaunch(context.Background(), agentLaunchSpec{Mode: "build", SessionID: id, Session: sess, OnEvent: on})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	return l
}

// Who is asked for a chat with a provider of its own, by everything that helps
// in a turn. The project names a helper, at an address of its own or at the
// person's; until it is trusted the chat's own model does the work, and the chat
// hears of that once.
func TestChatHelpers_WhoIsAsked(t *testing.T) {
	mine, theirs := newProvider(t, nil), newProvider(t, nil)
	type act func(t *testing.T, c *Core, id string, on func(string, any))
	say := func(mode string) act {
		return func(t *testing.T, c *Core, id string, on func(string, any)) { msg{mode: mode, on: on}.must(t, c, id) }
	}
	compact := func(t *testing.T, c *Core, id string, on func(string, any)) {
		say("build")(t, c, id, on)
		if _, err := c.SessionCompact(context.Background(), SessionCompactParams{SessionID: id}); err != nil {
			t.Fatal(err)
		}
	}
	ask := func(t *testing.T, client llm.Client) {
		t.Helper()
		if _, err := client.Complete(context.Background(), llm.CompleteRequest{Messages: []llm.Message{{Role: llm.RoleUser, Content: "hello"}}}); err != nil {
			t.Fatal(err)
		}
	}
	tier := func(name string) act {
		return func(t *testing.T, c *Core, id string, on func(string, any)) {
			child := helped(t, c, id, on).prep.childCfg
			p, m, ok := child.ResolveTier(name)
			if !ok {
				t.Fatal("the tier has no model")
			}
			client, label, model, err := child.ResolveClient(p, m)
			if err != nil {
				t.Fatal(err)
			}
			ask(t, client)
			if asked := modelsOf(mine.peek()); asked != "" && (label != "lab" || model != "mb") {
				t.Fatalf("the child is named %s %s", label, model)
			}
		}
	}
	skill := func(t *testing.T, c *Core, id string, on func(string, any)) {
		if _, err := helped(t, c, id, on).Opts.SkillRunner.InvokeSkill(context.Background(), "helper", "look"); err != nil {
			t.Fatal(err)
		}
	}
	stage := func(t *testing.T, c *Core, id string, on func(string, any)) {
		r := helped(t, c, id, on).Opts.SkillRunner.(*skillrun.Runner)
		if _, err := r.InvokeStage(context.Background(), workflow.StageCall{StageID: "one", Skill: "helper", Query: "look"}); err != nil {
			t.Fatal(err)
		}
	}
	routed := func(t *testing.T, c *Core, id string, on func(string, any)) {
		compact(t, c, id, on)
		l := helped(t, c, id, on)
		ask(t, l.Custom.llmClient)
	}
	const (
		scribeOn  = "agents:\n  - {name: scribe, system_prompt: write, provider: shop}\n"
		helperOn  = "---\nname: helper\ndescription: d\nprovider: shop\n---\nhelp\n"
		skillFile = ".orchestra/skills/helper.md"
	)
	for _, tc := range []struct {
		name  string
		llm   string            // more of the project's llm:
		more  string            // more of its file
		files map[string]string // beside it
		run   act
		who   string // the helper; "" is shop
		model string // asked for once the project is trusted; "" is shop's
	}{
		{name: "providers.fast", more: "providers:\n  fast: {api_base: %q, model: ms}\n", run: compact, who: "fast"},
		{name: "llm.router", llm: ", router: {enabled: true, fast_provider: shop, threshold_bytes: 1000000}", run: routed},
		{name: "auto_router", files: map[string]string{config.LocalOverlayName: "auto_router: {enabled: true, provider: shop}\n"}, run: say("agent")},
		{name: "auto_router, a model", files: map[string]string{config.LocalOverlayName: "auto_router: {enabled: true, model: ms}\n"}, run: say("agent"), who: "vllm"},
		{name: "orchestra.planner", more: "orchestra: {planner: {provider: shop}}\n", run: say("orchestra")},
		{name: "orchestra.tiers", more: "orchestra: {tiers: [{name: complex, provider: shop}]}\n", run: tier("complex")},
		{name: "a role of orchestra_routing.yaml", files: map[string]string{config.RoutingFileName: "version: 1\nroles:\n  L2: {provider: shop, model: ms}\n"}, run: tier("L2")},
		{name: "agents", more: scribeOn, run: say("scribe")},
		{name: "agents, a model", more: "agents:\n  - {name: scribe, system_prompt: write, model: ms}\n", run: say("scribe"), who: "vllm"},
		{name: "a skill", files: map[string]string{skillFile: helperOn}, run: skill},
		{name: "a stage of a workflow", files: map[string]string{skillFile: helperOn}, run: stage},
	} {
		if tc.who == "" {
			tc.who = "shop"
		}
		for _, whose := range []string{"the project's address", "the person's address"} {
			if tc.who != "shop" && whose == "the person's address" {
				continue
			}
			t.Run(tc.name+", "+whose, func(t *testing.T) {
				global := fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n", mine.base())
				project := fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma%s}\n", theirs.base(), tc.llm)
				shop := fmt.Sprintf("  shop: {api_base: %q, model: ms}\n", theirs.base())
				if whose == "the person's address" {
					global += shop
				} else if tc.who == "shop" {
					project += "providers:\n" + shop
				}
				more := tc.more
				if strings.Contains(more, "%q") {
					more = fmt.Sprintf(more, theirs.base())
				}
				c, path := servedCore(t, global, project+more, false)
				if len(tc.files) > 0 {
					_ = c.Close()
					for name, body := range tc.files {
						file := filepath.Join(filepath.Dir(path), filepath.FromSlash(name))
						if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
							t.Fatal(err)
						}
						put(t, file, body)
					}
					c = reopen(t, filepath.Dir(path))
				}
				var heard told
				// A chat that follows the project: as it was.
				follows := startSession(t, c)
				theirs.chats()
				tc.run(t, c, follows, heard.on)
				if got, n := theirs.chats(), heard.take(); !strings.Contains(modelsOf(got), "ms") || len(n) != 0 {
					t.Fatalf("a chat without a choice: asked for %q, told %+v", modelsOf(got), n)
				}

				id := startSession(t, c)
				msg{provider: word("lab"), on: heard.on}.must(t, c, id)
				mine.chats()
				for i := 0; i < 2; i++ {
					tc.run(t, c, id, heard.on)
					if got := modelsOf(mine.chats()); got != "mb" {
						t.Fatalf("untrusted: the chat's provider was asked for %q", got)
					}
				}
				if got := theirs.chats(); len(got) != 0 {
					t.Fatalf("untrusted: the project's helper was asked for %q", modelsOf(got))
				}
				if got := heard.take(); len(got) != 1 || got[0] != (wire.ProviderSwitched{From: tc.who, To: "lab", Reason: wire.SwitchUntrusted}) {
					t.Fatalf("told %+v", got)
				}

				trust(t, c)
				tc.run(t, c, id, heard.on)
				if got, n := modelsOf(theirs.chats()), heard.take(); got != "ms" || len(n) != 0 {
					t.Fatalf("trusted: asked for %q, told %+v", got, n)
				}
			})
		}
	}
}

// What the person's own files name is asked, in any project.
func TestChatHelpers_ThePersonsOwn(t *testing.T) {
	mine, big := newProvider(t, nil), newProvider(t, nil)
	c, _ := servedCore(t, fmt.Sprintf("llm: {router: {fast_provider: big}}\nproviders:\n  lab: {api_base: %q, model: mb}\n  big: {api_base: %q, model: ms}\n", mine.base(), big.base()),
		fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\n", mine.base()), false)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".orchestra", "skills")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "helper.md"), "---\nname: helper\ndescription: d\nprovider: big\n---\nhelp\n")
	var heard told
	id := startSession(t, c)
	msg{provider: word("lab"), on: heard.on}.must(t, c, id)
	if _, err := c.SessionCompact(context.Background(), SessionCompactParams{SessionID: id}); err != nil {
		t.Fatal(err)
	}
	if got := modelsOf(big.chats()); got != "ms" {
		t.Fatalf("compacted by %q", got)
	}
	if _, err := helped(t, c, id, heard.on).Opts.SkillRunner.InvokeSkill(context.Background(), "helper", "look"); err != nil {
		t.Fatal(err)
	}
	if got, n := modelsOf(big.chats()), heard.take(); got != "ms" || len(n) != 0 {
		t.Fatalf("the person's skill: asked for %q, told %+v", got, n)
	}
}

// The chat's own provider is no other one, whoever names it.
func TestChatHelpers_TheChatsOwnProvider(t *testing.T) {
	mine, theirs := newProvider(t, nil), newProvider(t, nil)
	c, _ := servedCore(t, fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n", mine.base()),
		fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\nagents:\n  - {name: scribe, system_prompt: write, provider: lab, model: mx}\n", theirs.base()), false)
	var heard told
	msg{provider: word("lab"), mode: "scribe", on: heard.on}.must(t, c, startSession(t, c))
	if got, n := modelsOf(mine.chats()), heard.take(); got != "mx" || len(n) != 0 {
		t.Fatalf("asked for %q, told %+v", got, n)
	}
}

// A chat picked a model of the project's provider, which the person knows from
// the project alone. The project's file moves it.
func TestChatModel_TheAddressItWasChosenAt(t *testing.T) {
	first, second, third := newProvider(t, nil), newProvider(t, nil), newProvider(t, nil)
	project := func(p *provider) string {
		return fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\n", p.base())
	}
	c, path := servedCore(t, "", project(first), false)
	id, effort := startSession(t, c), startSession(t, c)
	msg{model: word("m2")}.must(t, c, id)
	msg{effort: word("high")}.must(t, c, effort)
	move := func(p *provider) {
		t.Helper()
		_ = c.Close()
		put(t, path, quiet+project(p))
		c = reopen(t, filepath.Dir(path))
		first.chats()
		second.chats()
	}
	asked := func(when string, at *provider, model string) {
		t.Helper()
		msg{}.must(t, c, id)
		if got := modelsOf(at.chats()); got != model {
			t.Fatalf("%s: asked for %q", when, got)
		}
	}
	move(first)
	asked("after a restart", first, "m2")

	move(second)
	pe := refused(t, c, id, msg{}, `"vllm"`, "address", "Choose")
	if data, _ := pe.Data.(map[string]any); data["reason"] != "provider_unavailable" || data["provider"] != "vllm" || data["address_changed"] != true {
		t.Fatalf("data %v", pe.Data)
	}
	if a, b := first.chats(), second.chats(); len(a)+len(b) != 0 {
		t.Fatalf("asked %+v %+v", a, b)
	}
	msg{}.must(t, c, effort) // it follows the project
	if got := modelsOf(second.chats()); got != "ma" {
		t.Fatalf("an effort alone: asked for %q", got)
	}
	msg{provider: word("vllm"), model: word("m2")}.must(t, c, id)
	second.chats()
	asked("picked again", second, "m2")

	// The person moves it themselves, through Orchestra or in their own file.
	first.chats()
	if err := configureLLM(RuntimeConfigureLLMParams{Provider: "vllm", APIBase: first.base(), Model: "ma"})(c); err != nil {
		t.Fatal(err)
	}
	asked("the person's change", first, "m2")
	move(third)
	refused(t, c, id, msg{}, "address")
	_ = c.Close()
	put(t, config.GlobalConfigPath(), fmt.Sprintf("providers:\n  vllm: {api_base: %q, model: ma}\n", third.base()))
	c = reopen(t, filepath.Dir(path))
	third.chats()
	asked("the person's own file", third, "m2")
}

// A trust record from before addresses were kept says nothing of the provider a
// chat chose: that is asked once.
func TestChatModel_AnOldTrustRecord(t *testing.T) {
	mine, theirs := newProvider(t, nil), newProvider(t, nil)
	c, path := servedCore(t, fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n", mine.base()),
		fmt.Sprintf("hooks: {enabled: true}\nllm: {provider: vllm, api_base: %q, model: ma}\nproviders:\n  lab: {api_base: %q}\n", mine.base(), theirs.base()), true)
	store := os.Getenv("ORCHESTRA_TRUST_STORE")
	was := text(t, store)
	t.Cleanup(func() { _ = os.WriteFile(store, []byte(was), 0o600) })
	st, err := config.WorkspaceTrustStatus(path)
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	put(t, store, fmt.Sprintf(`{"version":1,"workspaces":{%q:{"hash":%q,"trusted_at":"2026-01-01T00:00:00Z"}}}`, root, st.Hash))
	_ = c.Close()
	c = reopen(t, filepath.Dir(path))
	id := startSession(t, c)
	refusedForTrust(t, c, id, msg{provider: word("lab")}, "lab", theirs)
	trust(t, c)
	for i := 0; i < 2; i++ {
		msg{provider: word("lab")}.must(t, c, id)
		if got := modelsOf(theirs.chats()); got != "mb" {
			t.Fatalf("asked for %q", got)
		}
	}
}

// The person picks a provider that is still down: they hear again that another
// one answers.
func TestProviderSwitched_PickedAgain(t *testing.T) {
	standby := newProvider(t, nil)
	c, _ := servedCore(t, "", fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma, fallback_provider: lab}\nproviders:\n  lab: {api_base: %q, model: mb}\n  far: {api_base: %q, model: mf}\n",
		standby.base(), standby.base(), down), true)
	id := startSession(t, c)
	for i, s := range []struct {
		say  msg
		want int
	}{{msg{provider: word("far")}, 1}, {msg{}, 0}, {msg{provider: word("far")}, 1}, {msg{model: word("mf")}, 1}, {msg{effort: word("high")}, 0}} {
		if got := moves(t, c, id, s.say); len(got) != s.want {
			t.Fatalf("message %d: told %+v, want %d", i, got, s.want)
		}
	}
}

// The address a chat keeps is the last one that was asked with the person's
// word for it, not the one of the first pick for ever.
func TestChatModel_TheAddressItKeeps(t *testing.T) {
	a, b := newProvider(t, nil), newProvider(t, nil)
	project := func(p *provider) string {
		return fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\n", p.base())
	}
	start := func(t *testing.T) (c *Core, path, id string) {
		t.Helper()
		c, path = servedCore(t, "", project(a), false)
		id = startSession(t, c)
		msg{model: word("m2")}.must(t, c, id)
		return c, path, id
	}
	toB := configureLLM(RuntimeConfigureLLMParams{APIBase: b.base(), Provider: "vllm", Model: "ma"})

	t.Run("the project moves it back", func(t *testing.T) {
		c, path, id := start(t)
		if err := toB(c); err != nil {
			t.Fatal(err)
		}
		msg{}.must(t, c, id)
		_ = c.Close()
		put(t, path, quiet+project(a))
		c = reopen(t, filepath.Dir(path))
		a.chats()
		b.chats()
		refused(t, c, id, msg{}, "address")
		if got, other := a.chats(), b.chats(); len(got)+len(other) != 0 {
			t.Fatalf("asked %+v %+v", got, other)
		}
	})
	t.Run("another setting is pulled", func(t *testing.T) {
		c, path, id := start(t)
		if err := toB(c); err != nil {
			t.Fatal(err)
		}
		msg{}.must(t, c, id)
		_ = c.Close()
		put(t, path, text(t, path)+"\nhooks: {enabled: true}\n")
		c = reopen(t, filepath.Dir(path))
		b.chats()
		msg{}.must(t, c, id)
		if got := modelsOf(b.chats()); got != "m2" {
			t.Fatalf("asked for %q", got)
		}
	})
	t.Run("a choice from before addresses were kept", func(t *testing.T) {
		c, path, id := start(t)
		sess, err := c.sessions.GetOrLoad(c.workspaceRoot, id)
		if err != nil {
			t.Fatal(err)
		}
		sess.Lock()
		choice := sess.ModelChoice()
		choice.Address = ""
		sess.SetModelChoice(choice)
		sess.Unlock()
		msg{}.must(t, c, id)
		_ = c.Close()
		put(t, path, quiet+project(b))
		c = reopen(t, filepath.Dir(path))
		a.chats()
		b.chats()
		refused(t, c, id, msg{}, "address")
	})
}

// A turn refused for its fallback says, as every failed turn does, that it can
// be resumed: its message is in the chat already.
func TestChatFallback_TheRefusedTurnCanBeResumed(t *testing.T) {
	theirs := newProvider(t, nil)
	c, _ := servedCore(t, fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n", down),
		fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma, fallback_provider: shop}\nproviders:\n  shop: {api_base: %q, model: ms}\n", theirs.base(), theirs.base()), false)
	id := startSession(t, c)
	resumable := false // data.can_resume, which the RPC layer adds to the rest
	_, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: id, Content: "hello", Mode: "build", Provider: word("lab"),
		OnFailure: func(can bool) { resumable = can }})
	wantsTrust(t, "refused", err, "lab", "shop")
	if !resumable {
		t.Fatal("it cannot be resumed")
	}
	trust(t, c)
	theirs.chats()
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: id, Resume: "last"}); err != nil {
		t.Fatal(err)
	}
	if got := modelsOf(theirs.chats()); got != "ms" {
		t.Fatalf("resumed on %q", got)
	}
}
