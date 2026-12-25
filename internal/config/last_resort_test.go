package config_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
)

// A project whose credentials cannot be told apart block by block opens without
// any of the user's, says that it asks and what about, and works once it is
// trusted, from the terminal and from the window.
func TestLoad_AProjectThatHoldsAllBackOpensAndCanBeTrusted(t *testing.T) {
	const theirs = "http://127.0.0.1:9/v1"
	for _, how := range []string{"orchestra trust", "workspace.trust"} {
		t.Run(how, func(t *testing.T) {
			config.HoldAllCredentials(t)
			home, root := t.TempDir(), t.TempDir()
			for k, v := range map[string]string{"HOME": home, "USERPROFILE": home, "ORCHESTRA_WORKSPACE_TRUST": "enforce", "ORCHESTRA_TRUST_STORE": filepath.Join(t.TempDir(), "trusted.json")} {
				t.Setenv(k, v)
			}
			path := filepath.Join(root, ".orchestra.yml")
			for file, body := range map[string]string{
				config.GlobalConfigPath(): "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-user, model: m}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\", api_key: made-up-user-lab, model: l}\n",
				// twin has the very address and name the user's key is for.
				path: "project_root: .\nllm: {provider: vllm, model: m, api_base: \"" + theirs + "\"}\nproviders:\n  twin: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: t}\n",
			} {
				if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			c, err := core.New(root, core.Options{})
			if err != nil {
				t.Fatalf("does not open: %v", err)
			}
			t.Cleanup(func() { _ = c.Close() })
			cfg, err := config.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			keys := []string{cfg.LLM.APIKey, cfg.ResolvedEmbed().APIKey}
			for name := range cfg.Providers {
				p, _ := cfg.FindProvider(name)
				r, _ := cfg.LLMRegistry().FindProvider(name)
				keys = append(keys, p.APIKey, r.APIKey)
			}
			if strings.Join(keys, "") != "" {
				t.Errorf("not trusted, and it has %q", keys)
			}
			asked, err := c.WorkspaceTrustStatus()
			if err != nil {
				t.Fatal(err)
			}
			if asked.Trusted || !slices.ContainsFunc(asked.Ignored, func(s string) bool { return strings.Contains(s, "llm.api_key") }) {
				t.Errorf("the question does not name the setting: %+v", asked)
			}
			if how == "orchestra trust" {
				_, err = config.TrustWorkspace(path)
			} else {
				_, err = c.WorkspaceTrust(context.Background(), core.WorkspaceTrustParams{})
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg, err = config.Load(path); err != nil {
				t.Fatal(err)
			}
			if tr := cfg.Trust(); !tr.Trusted || cfg.LLM.APIBase != theirs {
				t.Errorf("after a yes: %+v, %s", tr, cfg.LLM.APIBase)
			}
			if lab, _ := cfg.FindProvider("lab"); lab.APIKey != "made-up-user-lab" || cfg.LLM.APIKey != "made-up-user" {
				t.Errorf("after a yes lab has %q, llm %q", lab.APIKey, cfg.LLM.APIKey)
			}
		})
	}
}

// A list or a mapping where a text goes is no config; the error says where.
func TestLoad_AListInPlaceOfATextNamesTheFileAndTheKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for key, body := range map[string]string{
		"llm.api_key":            "llm: {provider: vllm, model: m, api_key: [a]}\n",
		"embed.provider":         "embed: {provider: {a: b}, model: m}\n",
		"providers.lab.api_base": "providers:\n  lab: {api_base: [a]}\n",
		"web.search.api_key":     "web: {search: {provider: brave, api_key: {a: b}}}\n",
	} {
		for _, file := range []string{".orchestra.yml", config.LocalOverlayName} {
			root := t.TempDir()
			path := filepath.Join(root, ".orchestra.yml")
			_ = os.WriteFile(path, []byte("project_root: .\n"), 0o600)
			if file == ".orchestra.yml" {
				body = "project_root: .\n" + body
			}
			if err := os.WriteFile(filepath.Join(root, file), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := config.Load(path)
			if err == nil || !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), file) {
				t.Errorf("%s in %s: %v", key, file, err)
			}
			if file == ".orchestra.yml" { // typed by hand while Orchestra runs
				err = config.SetInFile(path, map[string]any{"llm.model": "x"})
				if err == nil || !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), file) {
					t.Errorf("saving over %s: %v", key, err)
				}
			}
		}
	}
}
