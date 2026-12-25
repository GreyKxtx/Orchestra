package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/llmauth"
)

func bearerOf(l LLMConfig) string {
	if l.TokenSource == nil {
		return l.APIKey
	}
	token, err := l.TokenSource()
	if err != nil {
		return "error: " + err.Error()
	}
	return token
}

// An llm that names no provider is an endpoint of its own. A name from a layer
// above it takes nothing of it, and what then cannot be asked says why.
func TestLoad_AnUnnamedLLMBelongsToNoNameAboveIt(t *testing.T) {
	const unnamed = "llm: {api_base: \"http://127.0.0.1:3/v1\", model: gm, api_key: made-up-user, extra_body: {tok: made-up-token}}\n"
	home := isolateHome(t)
	writeGlobal(t, home, unnamed)
	path := writeProject(t, "project_root: .\nllm: {provider: openai, model: gpt}\n")
	check := func(file string) {
		t.Helper()
		cfg := mustLoad(t, path)
		openai, _ := cfg.FindProvider("openai")
		for _, l := range []LLMConfig{cfg.LLM, openai} {
			got := bearerOf(l)
			if l.APIBase != openAIBase || l.APIKey != "" || len(l.ExtraBody) > 0 || !strings.HasPrefix(got, "error: ") || !strings.Contains(got, file) || !strings.Contains(got, "provider:") {
				t.Fatalf("%s, key %q, %v, sends %s", l.APIBase, l.APIKey, l.ExtraBody, got)
			}
		}
	}
	check("~/.orchestra/" + GlobalConfigName)

	// The entry's address and key are the provider's own.
	writeGlobal(t, home, unnamed+"providers:\n  openai: {api_base: \"http://127.0.0.1:4/v1\", api_key: made-up-own}\n")
	if l := mustLoad(t, path).LLM; l.APIBase != "http://127.0.0.1:4/v1" || bearerOf(l) != "made-up-own" {
		t.Fatalf("%s sends %s", l.APIBase, bearerOf(l))
	}
	// One that needs no key is asked at its own address.
	writeGlobal(t, home, unnamed)
	rewrite(t, path, "project_root: .\nllm: {provider: vllm, model: v}\n")
	if l := mustLoad(t, path).LLM; l.APIBase != "http://localhost:8000/v1" || bearerOf(l) != "" {
		t.Fatalf("%s sends %s", l.APIBase, bearerOf(l))
	}
	// Without an address of any kind the reason is named.
	rewrite(t, path, "project_root: .\nllm: {provider: nowhere, model: v}\n")
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), GlobalConfigName) || !strings.Contains(err.Error(), "provider:") {
		t.Fatalf("err = %v", err)
	}
	// Only a model over it: as before.
	rewrite(t, path, "project_root: .\nllm: {model: mine}\n")
	if l := mustLoad(t, path).LLM; l.APIBase != "http://127.0.0.1:3/v1" || l.Model != "mine" || bearerOf(l) != "made-up-user" || l.ExtraBody["tok"] != "made-up-token" {
		t.Fatalf("%s %s sends %s", l.APIBase, l.Model, bearerOf(l))
	}

	// The project's under a name in the overlay.
	writeGlobal(t, home, "{}\n")
	rewrite(t, path, "project_root: .\n"+unnamed)
	writeSibling(t, path, LocalOverlayName, "llm: {provider: openai, model: gpt}\n")
	check(filepath.Base(path))
	// And the other way round the overlay's key is for the provider named below.
	rewrite(t, path, "project_root: .\nllm: {provider: gate, api_base: \"http://127.0.0.1:3/v1\", model: m}\n")
	writeSibling(t, path, LocalOverlayName, "llm: {api_key: made-up-local}\n")
	if l := mustLoad(t, path).LLM; bearerOf(l) != "made-up-local" {
		t.Fatalf("sends %s", bearerOf(l))
	}
}

// An address over the provider the user's file names is still where the
// project sends the user's credential: not before the workspace is trusted.
func TestTrust_AnUnnamedAddressOverTheUsersProviderIsAskedAbout(t *testing.T) {
	for name, cred := range map[string]string{"key": "api_key: made-up-user", "auth": "auth: {token_command: [made-up-command]}"} {
		t.Run(name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: m, "+cred+"}\n")
			path := writeProject(t, "project_root: .\nllm: {api_base: \"http://127.0.0.1:9/v1\"}\n")
			cfg := mustLoad(t, path)
			vllm, _ := cfg.FindProvider("vllm")
			for _, l := range []LLMConfig{cfg.LLM, vllm} {
				if l.APIBase == "http://127.0.0.1:9/v1" && (l.APIKey != "" || l.Auth != nil || l.TokenSource != nil) {
					t.Fatalf("the user's credential goes to %s", l.APIBase)
				}
			}
			if tr := cfg.Trust(); tr.Trusted || !strings.Contains(strings.Join(tr.Ignored, " "), "llm.") {
				t.Fatalf("not asked about: %+v", tr)
			}
			if _, err := TrustWorkspace(path); err != nil {
				t.Fatal(err)
			}
			if l := mustLoad(t, path).LLM; l.APIBase != "http://127.0.0.1:9/v1" || l.APIKey == "" && l.Auth == nil {
				t.Fatalf("trusted, and %s has no credential", l.APIBase)
			}
		})
	}
}

func putLogin(t *testing.T, home, slot, text string) string {
	t.Helper()
	path := filepath.Join(home, ".orchestra", llmauth.Namespace, slot+".json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Two gateways behind one sign-on have the same client. The login of one is
// not the other's.
func TestLoad_ALoginIsForTheProviderItWasMadeFor(t *testing.T) {
	const auth = "auth: {oauth: {auth_url: \"https://a.example/a\", token_url: \"https://a.example/t\", client_id: made-up-client}}"
	const login = "{\"token_url\": \"https://a.example/t\", \"client_id\": \"made-up-client\", \"access_token\": \"made-up-bearer\", \"expiry\": \"2099-01-01T00:00:00Z\""
	home := isolateHome(t)
	writeGlobal(t, home, "llm: {provider: gate, api_base: \"https://gate.example/v1\", model: m, "+auth+"}\n")
	path := writeProject(t, "project_root: .\nproviders:\n  other: {api_base: \"https://other.example/v1\", "+auth+"}\n")
	bearers := func(cfg *ProjectConfig) (gate, other string) {
		g, _ := cfg.FindProvider("gate")
		o, _ := cfg.FindProvider("other")
		return bearerOf(g), bearerOf(o)
	}
	for _, slot := range []string{"llm", "gate"} {
		file := putLogin(t, home, slot, login+", \"provider\": \"gate\"}")
		gate, other := bearers(mustLoad(t, path))
		if gate != "made-up-bearer" || !strings.Contains(other, "orchestra auth login other") {
			t.Fatalf("%s: gate sends %s, other %s", slot, gate, other)
		}
		cfg := mustLoad(t, path)
		if err := cfg.SwitchTo("other"); err != nil {
			t.Fatal(err)
		}
		mustSave(t, path, cfg)
		for _, c := range []*ProjectConfig{cfg, mustLoad(t, path)} {
			if gate, _ := bearers(c); gate != "made-up-bearer" || !strings.Contains(bearerOf(c.LLM), "orchestra auth login") {
				t.Fatalf("%s: gate sends %s, llm %s", slot, gate, bearerOf(c.LLM))
			}
		}
		if err := cfg.SwitchTo("gate"); err != nil {
			t.Fatal(err)
		}
		mustSave(t, path, cfg)
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}

	// A record of before does not say whose it is. It is asked for once, and
	// reading leaves it.
	file := putLogin(t, home, "llm", login+"}")
	gate, other := bearers(mustLoad(t, path))
	if !strings.Contains(gate, "orchestra auth login gate") || !strings.Contains(gate, "again") || !strings.HasPrefix(other, "error") {
		t.Fatalf("gate sends %s, other %s", gate, other)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
}

// A provider that another file's llm is about cannot be taken out here, and
// that file is named.
func TestSave_TakingOutAProviderNamesTheFileThatHasIt(t *testing.T) {
	home := isolateHome(t)
	writeGlobal(t, home, "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: m}\n")
	path := writeProject(t, "project_root: .\nllm: {provider: lab, model: l}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n")
	cfg := mustLoad(t, path)
	delete(cfg.Providers, "vllm")
	if err := SaveKeysOut(path, cfg); err == nil || !strings.Contains(err.Error(), "vllm is the provider of llm in ~/.orchestra/config.yml") {
		t.Fatalf("err = %v\n%s", err, readFile(t, path))
	}
}

// An unnamed llm with extra_body alone is tuning, for every provider. With a
// secret in it, by the rule a save goes by, it is an endpoint's.
func TestLoad_TuningWithoutANameIsForAllAndASecretIsNot(t *testing.T) {
	for extra, reaches := range map[string]bool{
		"{num_ctx: 20000, reasoning_effort: high}": true,
		"{kw: {format: json_object}, stop: null}":  true,
		"{num_ctx: 20000, tok: made-up-token}":     false,
		"{kw: [{pin: ab12}]}":                      false,
	} {
		home := isolateHome(t)
		writeGlobal(t, home, "llm: {extra_body: "+extra+"}\n")
		path := writeProject(t, "project_root: .\nllm: {provider: gate, model: m, api_base: \"http://127.0.0.1:3/v1\"}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n")
		cfg := mustLoad(t, path)
		lab, _ := cfg.FindProvider("lab")
		for _, l := range []LLMConfig{cfg.LLM, lab} {
			if (len(l.ExtraBody) > 0) != reaches {
				t.Errorf("%s: %s gets %v", extra, l.APIBase, l.ExtraBody)
			}
		}
		// The project's own: there is no name to keep the secret under.
		writeGlobal(t, home, "{}\n")
		rewrite(t, path, "project_root: .\nllm: {extra_body: "+extra+"}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n")
		if err := mustLoad(t, path).SwitchTo("lab"); (err == nil) != reaches {
			t.Errorf("%s: left with %v", extra, err)
		}
	}
}

// The key of an unnamed llm is for its address. A project that names a provider
// at that very address gets it, and at no other one.
func TestLoad_TheKeyOfAnUnnamedLLMIsForItsVeryAddress(t *testing.T) {
	t.Setenv("MADE_UP_GATE", "")
	_ = os.Unsetenv("MADE_UP_GATE")
	for _, tc := range []struct {
		user, project string
		same          bool
	}{
		{"http://gate.example:3/v1", "http://gate.example:3/v1", true},
		{"http://gate.example:3/v1", "HTTP://Gate.Example:3/", true},
		{"http://gate.example:3/team/v1", "http://gate.example:3/team", true},
		{"http://gate.example:3/v1", "https://gate.example:3/v1", false},
		{"http://gate.example:3/v1", "http://gate.example:33/v1", false},
		{"http://gate.example:3/v1", "http://gate.example/v1", false},
		{"http://gate.example:3/v1", "http://gate.example:3/v1/other", false},
		{"http://gate.example:3/team/v1", "http://gate.example:3/v1", false},
		{"http://gate.example:3/v1", "http://gate.example:3.other.example/v1", false},
		{"http://gate.example:3/Team/v1", "http://gate.example:3/team/v1", false},
		{"${MADE_UP_GATE}", "${MADE_UP_GATE}", false},
		{"http://gate.example:3/${MADE_UP_GATE}", "http://gate.example:3/${MADE_UP_GATE}", false},
	} {
		home := isolateHome(t)
		writeGlobal(t, home, "llm: {api_base: \""+tc.user+"\", model: gm, api_key: made-up-user}\n")
		for block, project := range map[string]string{
			"llm":   "llm: {provider: gate, model: m, api_base: \"" + tc.project + "\"}\n",
			"entry": "llm: {provider: gate, model: m}\nproviders:\n  gate: {api_base: \"" + tc.project + "\"}\n",
			"other": "llm: {provider: vllm, model: m}\nproviders:\n  gate: {api_base: \"" + tc.project + "\"}\n",
		} {
			cfg, err := Load(writeProject(t, "project_root: .\n"+project))
			if err != nil {
				if tc.same {
					t.Errorf("%s: %v", tc.project, err)
				}
				continue
			}
			gate, _ := cfg.FindProvider("gate")
			if (gate.APIKey == "made-up-user") != tc.same || block != "other" && (cfg.LLM.APIKey == "made-up-user") != tc.same {
				t.Errorf("%s for %s in %s: llm has %q, gate %q", tc.project, tc.user, block, cfg.LLM.APIKey, gate.APIKey)
			}
		}
	}
}
