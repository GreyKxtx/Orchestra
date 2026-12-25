package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// What a chat is refused for want of trust and what workspace.trust_status says
// are one answer: where something is held back the project is not called
// trusted, and what is held is named; where it is called trusted nothing is
// held; and trusting it always ends there.
func TestTrustStatus_NeverContradictsAChat(t *testing.T) {
	const theirs = " (the project chose where it goes)"
	mine, brought := newProvider(t, nil), newProvider(t, nil)
	at := strings.NewReplacer("MINE", mine.base(), "THEIRS", brought.base(), "DOWN", down).Replace
	const (
		lab  = "providers:\n  lab: {api_base: \"MINE\", model: mb}\n"
		vllm = "llm: {provider: vllm, api_base: \"THEIRS\", model: ma}\n"
		shop = "providers:\n  shop: {api_base: \"THEIRS\", model: ms}\n"
	)
	type does func(*testing.T, *Core, func(string, any)) error
	turn := func(s msg) does {
		return func(t *testing.T, c *Core, on func(string, any)) error {
			s.on = on
			return s.in(c, startSession(t, c))
		}
	}
	// chosen is a turn of a chat with a provider of its own.
	chosen := func(mode string) does { return turn(msg{provider: word("lab"), mode: mode}) }
	invoke := func(t *testing.T, c *Core, on func(string, any)) error {
		id := startSession(t, c)
		msg{provider: word("lab"), on: on}.must(t, c, id)
		_, err := helped(t, c, id, on).Opts.SkillRunner.InvokeSkill(context.Background(), "helper", "look")
		return err
	}
	for _, tc := range []struct {
		name, global, project string
		files                 map[string]string
		do                    does
		held                  []string // nil: nothing is
		unheard               bool     // this chat does not come to what is held
	}{
		{name: "the project's own llm", project: vllm, do: turn(msg{})},
		{name: "and chosen by name", project: vllm, do: turn(msg{provider: word("vllm")})},
		{name: "the person's provider", global: lab, project: vllm, do: chosen("build")},
		{name: "an llm without a name", project: "llm: {api_base: \"THEIRS\", model: ma}\n", do: turn(msg{})},
		{name: "a new provider", project: vllm + shop, do: turn(msg{provider: word("shop")}), held: []string{"providers.shop.api_base" + theirs}},
		{name: "a provider moved", global: lab, project: vllm + "providers:\n  lab: {api_base: \"THEIRS\"}\n", do: chosen("build"), held: []string{"providers.lab.api_base" + theirs}},
		{name: "a provider moved by its llm", global: "providers:\n  vllm: {api_base: \"MINE\", model: ma}\n", project: vllm, do: turn(msg{provider: word("vllm")}), held: []string{"llm.api_base" + theirs}},
		{name: "a provider beside other settings", global: lab, project: "hooks: {enabled: true}\n" + vllm + "providers:\n  lab: {api_base: \"THEIRS\"}\n", do: chosen("build"),
			held: []string{"hooks", "providers.lab.api_base" + theirs}},
		{name: "a key of the person's", global: "providers:\n  lab: {api_base: \"MINE\", api_key: made-up, model: mb}\n", project: vllm + "providers:\n  lab: {api_base: \"THEIRS\"}\n", do: chosen("build"),
			held: []string{"providers.lab.api_base" + theirs, "providers.lab.api_key" + theirs}},
		{name: "a fallback", global: "providers:\n  lab: {api_base: \"DOWN\", model: mb}\n", project: "llm: {provider: vllm, api_base: \"THEIRS\", model: ma, fallback_provider: shop}\n" + shop, do: chosen("build"),
			held: []string{"llm.fallback_provider", "providers.shop.api_base" + theirs}},
		{name: "a fallback at the person's address", global: "providers:\n  lab: {api_base: \"DOWN\", model: mb}\n  spare: {api_base: \"MINE\", model: mc}\n",
			project: "llm: {provider: vllm, api_base: \"THEIRS\", model: ma, fallback_provider: spare}\n", do: chosen("build"), held: []string{"llm.fallback_provider"}},
		{name: "the person's fallback", global: "llm: {provider: vllm, api_base: \"MINE\", model: ma, fallback_provider: spare}\nproviders:\n  lab: {api_base: \"DOWN\", model: mb}\n  spare: {api_base: \"MINE\", model: mc}\n",
			project: "llm: {model: mz}\n", do: chosen("build")},
		{name: "a planner", global: lab, project: vllm + shop + "orchestra: {planner: {provider: shop}}\n", do: chosen("orchestra"),
			held: []string{"orchestra.planner.provider", "providers.shop.api_base" + theirs}},
		{name: "an agent", global: lab, project: vllm + shop + "agents:\n  - {name: scribe, system_prompt: write, provider: shop}\n", do: chosen("scribe"),
			held: []string{"agents.scribe.provider", "providers.shop.api_base" + theirs}},
		{name: "a model of an agent", global: lab, project: vllm + "agents:\n  - {name: scribe, system_prompt: write, model: ms}\n", do: chosen("scribe"),
			held: []string{"llm.api_base" + theirs, "llm.provider"}},
		{name: "a skill", global: lab + "  spare: {api_base: \"MINE\", model: mc}\n", project: vllm,
			files: map[string]string{".orchestra/skills/helper.md": "---\nname: helper\ndescription: d\nprovider: spare\n---\nhelp\n"}, do: invoke, held: []string{".orchestra/skills/helper.md"}},
		{name: "a model of a skill, of the person's llm", global: "llm: {provider: vllm, api_base: \"MINE\", model: ma}\n" + lab,
			files: map[string]string{".orchestra/skills/helper.md": "---\nname: helper\ndescription: d\nmodel: mc\n---\nhelp\n"}, do: invoke},
		{name: "a fallback nobody has", global: lab, project: "llm: {provider: vllm, api_base: \"THEIRS\", model: ma, fallback_provider: nobody}\n", do: chosen("build")},
		{name: "the embeddings", global: lab, project: vllm + "embed: {api_base: \"THEIRS\", model: em}\n", do: chosen("build"), held: []string{"embed.api_base" + theirs}, unheard: true},
		{name: "a role of the routing file", global: lab, project: vllm + shop,
			files: map[string]string{config.RoutingFileName: "version: 1\nroles:\n  L2: {provider: shop, model: ms}\n"}, do: chosen("build"), unheard: true,
			held: []string{"orchestra_routing.yaml.l2", "providers.shop.api_base" + theirs}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, path := servedCore(t, at(tc.global), at(tc.project), false)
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
			// check is one chat and the status beside it.
			check := func(when string, held []string) {
				t.Helper()
				st, err := c.WorkspaceTrustStatus()
				if err != nil {
					t.Fatal(err)
				}
				if st.Trusted != (len(held) == 0) || !slices.Equal(st.Ignored, held) {
					t.Fatalf("%s: the status is %+v, held is %q", when, st.WorkspaceTrust, held)
				}
				var heard told
				err = tc.do(t, c, heard.on)
				wants := wantsTrusting(err) || slices.ContainsFunc(heard.take(), func(e wire.ProviderSwitched) bool { return e.Reason == wire.SwitchUntrusted })
				if st.Trusted && (wants || err != nil && !strings.Contains(at(tc.global), down)) || !st.Trusted && !wants && !tc.unheard {
					t.Fatalf("%s: trusted is %v, and the chat was answered %v", when, st.Trusted, err)
				}
			}
			check("before", tc.held)
			res, err := c.WorkspaceTrust(context.Background(), WorkspaceTrustParams{})
			if err != nil || !res.Trusted || len(res.Ignored) > 0 {
				t.Fatalf("trust: %+v %v", res, err)
			}
			check("trusted", nil)
			_ = c.Close()
			c = reopen(t, filepath.Dir(path))
			check("trusted, another core", nil)
			res, err = c.WorkspaceTrust(context.Background(), WorkspaceTrustParams{Revoke: true})
			if err != nil || res.Trusted != (tc.held == nil) || !slices.Equal(res.Ignored, tc.held) {
				t.Fatalf("revoke: %+v %v", res, err)
			}
			check("revoked", tc.held)

			t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "off")
			_ = c.Close()
			c = reopen(t, filepath.Dir(path))
			check("not asked about", nil)
		})
	}
}

// wantsTrusting reports whether err is a refusal that trust would lift.
func wantsTrusting(err error) bool {
	pe, ok := protocol.AsError(err)
	if !ok {
		return false
	}
	data, _ := pe.Data.(map[string]any)
	return data["needs_trust"] == true
}

// A trusted project that moves a provider is asked about again, by the chat and
// by the status; an address saved through Orchestra is the person's word.
func TestTrustStatus_AfterTheTrust(t *testing.T) {
	mine, theirs, third := newProvider(t, nil), newProvider(t, nil), newProvider(t, nil)
	project := func(p *provider) string {
		return fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\nproviders:\n  lab: {api_base: %q}\n", mine.base(), p.base())
	}
	c, path := servedCore(t, fmt.Sprintf("providers:\n  lab: {api_base: %q, model: mb}\n", mine.base()), project(theirs), true)
	agree := func(when string, trusted bool) {
		t.Helper()
		st, err := c.WorkspaceTrustStatus()
		if err != nil || st.Trusted != trusted {
			t.Fatalf("%s: %+v %v", when, st, err)
		}
		if err := (msg{provider: word("lab")}).in(c, startSession(t, c)); wantsTrusting(err) == trusted || trusted && err != nil {
			t.Fatalf("%s: trusted is %v, and the chat was answered %v", when, trusted, err)
		}
	}
	agree("trusted", true)
	_ = c.Close()
	put(t, path, quiet+project(third))
	c = reopen(t, filepath.Dir(path))
	agree("moved since", false)
	trust(t, c)
	agree("trusted again", true)

	_ = c.Close()
	if err := config.UntrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	c = reopen(t, filepath.Dir(path))
	agree("revoked", false)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	lab := cfg.Providers["lab"]
	lab.APIBase = theirs.base()
	cfg.Providers["lab"] = lab
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
	c = reopen(t, filepath.Dir(path))
	agree("saved", true)
}

// The trust is given and taken back in a terminal while the core is open, and
// the project's file is edited. The next request goes by what is so now, as the
// status does.
func TestTrustStatus_ChangedOutsideAnOpenCore(t *testing.T) {
	mine, theirs := newProvider(t, nil), newProvider(t, nil)
	t.Setenv("MADE_UP_KEY", "made-up")
	project := fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\nproviders:\n  openai: {api_key: \"${MADE_UP_KEY}\", model: mo}\n", mine.base())
	c, path := servedCore(t, fmt.Sprintf("providers:\n  lab: {api_base: %[1]q, model: mb}\n  openai: {api_base: %[1]q}\n", mine.base()), project, false)
	agree := func(when, provider string, trusted bool) {
		t.Helper()
		c.RefreshConfigIfChanged() // as before every request
		st, err := c.WorkspaceTrustStatus()
		if err != nil || st.Trusted != trusted {
			t.Fatalf("%s: %+v %v", when, st, err)
		}
		if _, err := c.pinned().forChat(context.Background(), chosenModel{choice: sessionfile.ModelChoice{Provider: provider, Model: "m"}}, false); wantsTrusting(err) == trusted || trusted && err != nil {
			t.Fatalf("%s: trusted is %v, and the chat was answered %v", when, trusted, err)
		}
	}
	agree("at first", "openai", false)
	if _, err := config.TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	agree("trusted outside", "openai", true)
	if err := config.UntrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	agree("taken back outside", "openai", false)
	if _, err := config.TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	agree("trusted once more", "openai", true)
	put(t, path, quiet+project+fmt.Sprintf("  lab: {api_base: %q}\n", theirs.base()))
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	agree("the file was edited", "lab", false)
}
