package config

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/authstore"
	"github.com/orchestra/orchestra/internal/llmauth"
)

func choose(t *testing.T, path, provider string) *ProjectConfig {
	t.Helper()
	cfg := mustLoad(t, path)
	if err := cfg.SwitchTo(provider); err != nil {
		t.Fatal(err)
	}
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

// The user's file and the project name two providers, and the project no
// address: the key typed there went to the address of the user's.
func TestLoad_AProviderWithoutAnAddressTakesNoneOfAnother(t *testing.T) {
	home := isolateHome(t)
	writeGlobal(t, home, "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: m}\n")
	path := writeProject(t, "project_root: .\nllm: {provider: openai, model: g}\n")
	cfg := mustLoad(t, path)
	if cfg.LLM.APIBase != openAIBase {
		t.Fatalf("openai goes to %s", cfg.LLM.APIBase)
	}
	if p, ok := cfg.FindProvider("vllm"); !ok || p.APIBase != "http://127.0.0.1:3/v1" {
		t.Fatalf("vllm: %v, at %s", ok, p.APIBase)
	}

	rewrite(t, path, "project_root: .\nllm: {provider: nowhere, model: g}\n")
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), `address for the provider "nowhere"`) {
		t.Fatalf("err = %v", err)
	}
	// The same provider in both goes on as before.
	rewrite(t, path, "project_root: .\nllm: {provider: vllm, model: g}\n")
	if cfg := mustLoad(t, path); cfg.LLM.APIBase != "http://127.0.0.1:3/v1" || cfg.LLM.Model != "g" {
		t.Fatalf("%s at %s", cfg.LLM.Model, cfg.LLM.APIBase)
	}
}

// Two providers at one address are two, each with a key and a variable of its
// own.
func TestSave_TwoProvidersAtOneAddressHaveAKeyEach(t *testing.T) {
	isolateHome(t)
	path := writeProject(t, "project_root: .\nllm: {provider: one, model: m, api_base: \"http://127.0.0.1:3/v1\"}\nproviders:\n  two: {api_base: \"http://127.0.0.1:3/v1\"}\n")
	for _, name := range []string{"one", "two"} {
		cfg := mustLoad(t, path)
		if err := cfg.SwitchTo(name); err != nil {
			t.Fatal(err)
		}
		if cfg.LLM.APIKey != "" {
			t.Fatalf("%s has the key %q", name, cfg.LLM.APIKey)
		}
		cfg.LLM.APIKey = "made-up-" + name
		if err := SaveKeysOut(path, cfg); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"one", "two", "one"} {
		choose(t, path, name)
		if cfg := mustLoad(t, path); cfg.LLM.APIKey != "made-up-"+name || cfg.LLM.APIBase != "http://127.0.0.1:3/v1" {
			t.Fatalf("%s: key %q at %s\n%s", name, cfg.LLM.APIKey, cfg.LLM.APIBase, readFile(t, path))
		}
	}
	env := readFile(t, filepath.Join(filepath.Dir(path), EnvFileName))
	if strings.Count(env, "made-up-one") != 1 || strings.Count(env, "made-up-two") != 1 {
		t.Fatalf("%s:\n%s", EnvFileName, env)
	}
}

// The login is stored under the block it was made for, and is its provider's
// wherever the block is: in llm, or in the entry after a switch.
func TestSwitch_TheStoredLoginStaysWithItsProvider(t *testing.T) {
	const auth = "auth: {oauth: {auth_url: \"https://a.example/a\", token_url: \"https://a.example/t\", client_id: made-up-client}}"
	const own = "llm: {provider: gate, api_base: \"https://gate.example/v1\", model: m, " + auth + "}\n"
	for name, files := range map[string][2]string{
		"the user's":    {own, "project_root: .\n"},
		"the project's": {"", "project_root: .\n" + own},
	} {
		t.Run(name, func(t *testing.T) {
			home := isolateHome(t)
			writeGlobal(t, home, files[0])
			path := writeProject(t, files[1])
			if err := authstore.Save(llmauth.Namespace, "llm", authstore.Token{
				AccessToken: "made-up-bearer", Expiry: time.Now().Add(time.Hour),
				ClientID: "made-up-client", TokenURL: "https://a.example/t",
			}); err != nil {
				t.Fatal(err)
			}
			bearer := func(l LLMConfig) string {
				if l.TokenSource == nil {
					return "none"
				}
				token, err := l.TokenSource()
				if err != nil {
					return err.Error()
				}
				return token
			}
			cfg := mustLoad(t, path)
			for _, step := range [][2]string{{"openai", "none"}, {"gate", "made-up-bearer"}, {"openai", "none"}} {
				if err := cfg.SwitchTo(step[0]); err != nil {
					t.Fatal(err)
				}
				mustSave(t, path, cfg)
				for _, c := range []*ProjectConfig{cfg, mustLoad(t, path)} {
					gate, _ := c.FindProvider("gate")
					if got := bearer(c.LLM); got != step[1] || bearer(gate) != "made-up-bearer" {
						t.Fatalf("%s sends %s, gate %s\n%s", step[0], got, bearer(gate), readFile(t, path))
					}
				}
			}
		})
	}
}

// An entry under a name of its own is chosen by it, and its bundle is still
// there after another one was.
func TestSwitch_AnEntryChosenByItsOwnName(t *testing.T) {
	home := isolateHome(t)
	writeGlobal(t, home, "providers:\n  fast: {provider: vllm, api_base: \"http://127.0.0.1:5/v1\", api_key: made-up-fast, extra_body: {tok: made-up-token}}\n")
	path := writeProject(t, "project_root: .\nllm: {provider: gate, model: m, api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-gate}\n")
	for _, step := range [][3]string{
		{"fast", "http://127.0.0.1:5/v1", "made-up-fast"}, {"gate", "http://127.0.0.1:3/v1", "made-up-gate"}, {"fast", "http://127.0.0.1:5/v1", "made-up-fast"},
	} {
		cfg := choose(t, path, step[0])
		for _, c := range []*ProjectConfig{cfg, mustLoad(t, path)} {
			if c.LLM.APIBase != step[1] || c.LLM.APIKey != step[2] || (len(c.LLM.ExtraBody) > 0) != (step[0] == "fast") {
				t.Fatalf("%s: %s, key %q, %v\n%s", step[0], c.LLM.APIBase, c.LLM.APIKey, c.LLM.ExtraBody, readFile(t, path))
			}
		}
		if got := readFile(t, path); strings.Contains(got, "made-up-fast") || strings.Contains(got, "made-up-token") {
			t.Fatalf("got:\n%s", got)
		}
	}
}

// Only what can be a secret asks, and the question names the setting.
func TestTrust_AsksForASecretInExtraBodyAndNotForAPlainWord(t *testing.T) {
	for extra, asks := range map[string]bool{
		"{reasoning_effort: high, num_ctx: 20000}": false,
		"{response_format: {type: json_object}}":   false,
		"{user: made-up-token-1}":                  true,
		"{pin: ab12}":                              true,
	} {
		home := enforceTrust(t)
		writeGlobal(t, home, "llm: {extra_body: "+extra+"}\n")
		cfg := mustLoad(t, writeProject(t, "project_root: .\nllm: {provider: gate, model: m, api_base: \"https://other.example/v1\"}\n"))
		tr := cfg.Trust()
		if tr.Trusted == asks || asks != strings.Contains(strings.Join(tr.Ignored, "\n"), "llm.extra_body") {
			t.Errorf("%s: trusted %v, asked about %v", extra, tr.Trusted, tr.Ignored)
		}
		if (len(cfg.LLM.ExtraBody) == 0) != asks {
			t.Errorf("%s: sent %v", extra, cfg.LLM.ExtraBody)
		}
	}
}
