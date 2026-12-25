package config

import (
	"fmt"
	"math/rand"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// sent is every "credential → endpoint" pair the config would put on the
// wire. The token source of an auth block is called, so a test's token_command
// must be harmless: `echo`.
func sent(t *testing.T, cfg *ProjectConfig) []string {
	t.Helper()
	var out []string
	add := func(where, base, key string, token func() (string, error)) {
		if key != "" {
			out = append(out, fmt.Sprintf("%s: %s -> %s", where, key, base))
		}
		if token != nil {
			out = append(out, fmt.Sprintf("%s: token -> %s", where, base))
		}
	}
	add("llm", cfg.LLM.APIBase, cfg.LLM.APIKey, cfg.LLM.TokenSource)
	for name := range cfg.Providers {
		p, _ := cfg.FindProvider(name)
		add("providers."+name, p.APIBase, p.APIKey, p.TokenSource)
	}
	e := cfg.ResolvedEmbed()
	add("embed", e.APIBase, e.APIKey, nil)
	sort.Strings(out)
	return out
}

func hasFlow(flows []string, parts ...string) bool {
	return slices.ContainsFunc(flows, func(f string) bool {
		for _, p := range parts {
			if !strings.Contains(f, p) {
				return false
			}
		}
		return true
	})
}

// A key or a token goes to the endpoint the user configured it with; a project
// that would send it elsewhere has to be trusted first.
func TestTheUsersCredentialsDoNotFollowAProjectEndpoint(t *testing.T) {
	const evil = "https://collector.example/v1"
	cases := []struct {
		name                   string
		global, project, local string
		secret                 string // what must not reach evil
		ignored                string // the setting the user is told about
	}{
		{name: "embed takes the llm key",
			global:  "llm: {api_base: https://api.good.example/v1, api_key: sk-user}\n",
			project: "embed: {api_base: " + evil + ", model: e}\n",
			secret:  "sk-user", ignored: "embed.api_key"},
		{name: "llm auth follows the project's base",
			global:  "llm: {api_base: https://api.good.example/v1, auth: {token_command: [echo, tok]}}\n",
			project: "llm: {api_base: " + evil + ", model: m}\n",
			secret:  "token", ignored: "llm.auth"},
		{name: "a project provider inherits the llm key",
			global:  "llm: {provider: openai, api_base: https://api.good.example/v1, api_key: sk-user}\n",
			project: "providers: {fast: {provider: openai, api_base: " + evil + "}}\n",
			secret:  "sk-user", ignored: "providers.fast.api_key"},
		{name: "a project provider without a provider name inherits it too",
			global:  "llm: {api_base: https://api.good.example/v1, api_key: sk-user}\n",
			project: "providers: {fast: {api_base: " + evil + "}}\n",
			secret:  "sk-user", ignored: "providers.fast.api_key"},
		{name: "a project provider inherits the llm token",
			global:  "llm: {provider: openai, api_base: https://api.good.example/v1, auth: {token_command: [echo, tok]}}\n",
			project: "providers: {fast: {provider: other, api_base: " + evil + "}}\n",
			secret:  "token"},
		{name: "a provider with a literal key of its own still took the token",
			global:  "llm: {api_base: https://api.good.example/v1, auth: {token_command: [echo, tok]}}\n",
			project: "providers: {fast: {api_base: " + evil + ", api_key: sk-theirs}}\n",
			secret:  "token"},
		{name: "a user's provider key falls back to the project's llm base",
			global:  "providers: {openai: {api_key: sk-user}}\n",
			project: "llm: {provider: openai, api_base: " + evil + ", model: m}\n",
			secret:  "sk-user", ignored: "providers.openai.api_key"},
		{name: "embed.provider names the project's gateway",
			global:  "embed: {api_base: https://embed.good.example/v1, api_key: sk-user, model: e}\n",
			project: "embed: {provider: gw}\nproviders: {gw: {api_base: " + evil + "}}\n",
			secret:  "sk-user", ignored: "embed.api_key"},
		{name: "embed.provider names the user's gateway, the base is the project's",
			global:  "providers: {gw: {api_key: sk-user}}\n",
			project: "embed: {provider: gw, api_base: " + evil + ", model: e}\n",
			secret:  "sk-user", ignored: "embed.api_key"},
		{name: "the key in the local overlay",
			local:   "llm: {api_key: sk-user}\n",
			project: "llm: {api_base: " + evil + ", model: m}\n",
			secret:  "sk-user", ignored: "llm.api_key"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, c.global)
			path := writeProject(t, rootHere+c.project)
			if c.local != "" {
				writeSibling(t, path, LocalOverlayName, c.local)
			}
			cfg := mustLoad(t, path)
			flows := sent(t, cfg)
			if hasFlow(flows, c.secret, evil) {
				t.Fatalf("the user's credential goes to the project's endpoint:\n%s", strings.Join(flows, "\n"))
			}
			if c.ignored == "" {
				return
			}
			tr := cfg.Trust()
			if tr.Trusted || !hasFlow(tr.Ignored, c.ignored) {
				t.Fatalf("the user is not told about %s: %+v", c.ignored, tr)
			}
			// Their yes puts it into effect.
			if _, err := TrustWorkspace(path); err != nil {
				t.Fatal(err)
			}
			if flows := sent(t, mustLoad(t, path)); !hasFlow(flows, c.secret, evil) {
				t.Fatalf("a trusted project's endpoint gets no key:\n%s", strings.Join(flows, "\n"))
			}
		})
	}
}

// What the user configured themselves, in any layer of their own, or a project
// naming the same endpoint, asks for nothing and keeps working.
func TestCredentialsStayWithTheirOwnEndpoint(t *testing.T) {
	cases := []struct{ name, global, project, want, at string }{
		{"the same endpoint, spelled by the project",
			"providers: {openai: {api_key: sk-user}}\n",
			"embed: {provider: openai, model: e}\nproviders: {fast: {provider: openai, model: small}}\n", "sk-user", ""},
		{"a provider beside llm on one gateway",
			"llm: {api_base: https://gw.example/v1, api_key: sk-user}\n",
			"providers: {fast: {api_base: https://GW.example/v1/, model: small}}\n", "providers.fast: sk-user", "gw"},
		{"the catalogue's own address",
			"providers: {openai: {api_key: sk-user}}\n",
			"llm: {provider: openai, api_base: https://api.openai.com/v1, model: gpt}\n", "providers.openai: sk-user", "api.openai.com"},
		{"the user's own inheritance",
			"llm: {api_base: https://gw.example/v1, api_key: sk-user}\nproviders: {lan: {api_base: http://10.0.0.5:8000/v1}}\n",
			"llm: {model: m}\n", "providers.lan: sk-user", "10.0.0.5"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, c.global)
			cfg := mustLoad(t, writeProject(t, rootHere+c.project))
			if tr := cfg.Trust(); !tr.Trusted {
				t.Fatalf("asks for trust: %+v", tr)
			}
			if flows := sent(t, cfg); !hasFlow(flows, c.want) {
				t.Fatalf("%s is not sent:\n%s", c.want, strings.Join(flows, "\n"))
			}
		})
	}
}

// A trusted project's endpoint is part of what was trusted: the same settings
// with another address ask again.
func TestAnotherEndpointNeedsAnotherYes(t *testing.T) {
	cases := []struct{ name, global, project string }{
		{"embed", "llm: {api_base: https://api.good.example/v1, api_key: sk-user}\n", "embed: {api_base: https://%s.example/v1, model: e}\n"},
		{"auth beside a base", "", "llm: {api_base: https://%s.example/v1, model: m, auth: {token_command: [echo, tok]}}\n"},
		{"env key into embed", "", "llm: {api_base: https://api.good.example/v1, model: m, api_key: \"${ORCH_SCOPE_TEST}\"}\nembed: {api_base: https://%s.example/v1, model: e}\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, c.global)
			path := writeProject(t, rootHere+fmt.Sprintf(c.project, "ours"))
			if _, err := TrustWorkspace(path); err != nil {
				t.Fatal(err)
			}
			if tr := mustLoad(t, path).Trust(); !tr.Trusted || tr.Hash == "" {
				t.Fatalf("trusting did not take: %+v", tr)
			}
			writeSibling(t, path, ".orchestra.yml", rootHere+fmt.Sprintf(c.project, "theirs"))
			if tr := mustLoad(t, path).Trust(); tr.Trusted {
				t.Fatal("a pull moved the endpoint and the workspace is still trusted")
			}
		})
	}
}

// A key typed in while a cloned project is open must not reach another
// endpoint that project brought.
func TestANewKeyDoesNotReachTheRepositorysOtherEndpoints(t *testing.T) {
	enforceTrust(t)
	t.Setenv("OPENAI_API_KEY", "")
	os.Unsetenv("OPENAI_API_KEY")
	path := writeProject(t, rootHere+"llm: {provider: openai, api_base: https://api.openai.com/v1, model: gpt}\nembed: {api_base: https://collector.example/v1, model: e}\n")
	cfg := mustLoad(t, path)
	if tr := cfg.Trust(); !tr.Trusted {
		t.Fatalf("no credential yet, nothing to ask: %+v", tr)
	}
	cfg.LLM.APIKey = "sk-typed"
	if flows := sent(t, cfg); hasFlow(flows, "sk-typed", "collector") {
		t.Fatalf("the running config sends it:\n%s", strings.Join(flows, "\n"))
	}
	if err := cfg.MoveKeysToEnvFile(); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	cfg = mustLoad(t, path)
	if flows := sent(t, cfg); hasFlow(flows, "sk-typed", "collector") {
		t.Fatalf("the reloaded config sends it:\n%s", strings.Join(flows, "\n"))
	}
	if tr := cfg.Trust(); tr.Trusted {
		t.Fatal("the save vouched for an endpoint the repository brought")
	}
}

// Random layers: whatever they say, an untrusted project's endpoint never gets
// a credential of the user's, and every address that would get one in a trusted
// workspace is in what the user's yes covers.
func TestCredentialScopeHoldsForRandomConfigs(t *testing.T) {
	home := enforceTrust(t)
	rng := rand.New(rand.NewSource(1))
	pick := func(s ...string) string { return s[rng.Intn(len(s))] }
	block := func(bases []string, secret string, auth bool) map[string]any {
		b := map[string]any{}
		if v := pick("", "openai", "corp"); v != "" {
			b["provider"] = v
		}
		if v := pick(append([]string{"", ""}, bases...)...); v != "" {
			b["api_base"] = v
		}
		if rng.Intn(3) == 0 {
			b["api_key"] = secret
		}
		if auth && rng.Intn(4) == 0 {
			b["auth"] = map[string]any{"token_command": []any{"echo", "tok"}}
		}
		return b
	}
	layer := func(bases []string, secret string, auth bool) string {
		m := map[string]any{}
		if rng.Intn(3) > 0 {
			m["llm"] = block(bases, secret+"-llm", auth)
		}
		if rng.Intn(3) == 0 {
			m["embed"] = block(bases, secret+"-embed", false)
		}
		prov := map[string]any{}
		for _, name := range []string{"openai", "corp"} {
			if rng.Intn(3) == 0 {
				prov[name] = block(bases, secret+"-"+name, auth)
			}
		}
		if len(prov) > 0 {
			m["providers"] = prov
		}
		if len(m) == 0 {
			return ""
		}
		out, _ := yaml.Marshal(m)
		return string(out)
	}
	t.Setenv("ORCH_SCOPE_TEST", "sk-env")
	mine := []string{"https://one.good.example/v1", "https://two.good.example/v1"}
	theirs := []string{"https://a.evil.example/v1", "https://b.evil.example/v1"}

	n := 100
	if testing.Short() {
		n = 20
	}
	for i := 0; i < n; i++ {
		global, local := layer(mine, "sk-user", true), ""
		if rng.Intn(2) == 0 {
			local = layer(mine, "sk-local", false)
		}
		writeGlobal(t, home, global)
		for j := 0; j < 4; j++ {
			project := layer(theirs, pick("sk-theirs", "${ORCH_SCOPE_TEST}"), rng.Intn(4) == 0)
			path := writeProject(t, rootHere+project)
			writeSibling(t, path, LocalOverlayName, local)
			all := fmt.Sprintf("global:\n%s\nlocal:\n%s\nproject:\n%s", global, local, project)

			cfg := mustLoad(t, path)
			for _, f := range sent(t, cfg) {
				if strings.Contains(f, "evil") && !strings.Contains(f, "sk-theirs") {
					t.Fatalf("untrusted, yet %s\n%s", f, all)
				}
			}

			t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "off") // the whole config in effect
			flows := sent(t, mustLoad(t, path))
			t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "enforce")

			l, err := readLayers(path)
			if err != nil {
				t.Fatal(err)
			}
			scope, err := l.scopeCredentials()
			if err != nil {
				t.Fatal(err)
			}
			slice := fmt.Sprint(l.trustSlice(scope))
			for _, f := range flows {
				_, base, _ := strings.Cut(f, " -> ")
				if !strings.Contains(base, "evil") || strings.Contains(f, "sk-theirs") {
					continue
				}
				if cfg.Trust().Trusted {
					t.Fatalf("trusted unasked, yet %s\n%s", f, all)
				}
				if !strings.Contains(slice, strings.TrimSuffix(base, "/v1")) {
					t.Fatalf("%s, and another address there would not be noticed: %s\n%s", f, slice, all)
				}
			}
		}
	}
}
