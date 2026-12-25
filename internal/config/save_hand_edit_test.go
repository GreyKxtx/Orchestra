package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const oneHost = "project_root: .\nllm:\n  provider: vllm\n  api_base: http://127.0.0.1:9/v1\n  model: m\nembed:\n  api_base: http://127.0.0.1:7/v1\n  model: e\nproviders:\n  two:\n    api_base: http://127.0.0.1:2/v1\n"

// The key, the provider and the address of a block are confirmed together, so
// a typed key is not left beside an address written by hand meanwhile.
func TestSave_ATypedKeyKeepsTheAddressItWasTypedFor(t *testing.T) {
	setKey := map[string]func(*ProjectConfig){
		"llm":   func(c *ProjectConfig) { c.LLM.APIKey = "made-up-key" },
		"embed": func(c *ProjectConfig) { c.Embed.APIKey = "made-up-key" },
		"providers.two": func(c *ProjectConfig) {
			p := c.Providers["two"]
			p.APIKey = "made-up-key"
			c.Providers["two"] = p
		},
	}
	for name, tc := range map[string]struct{ block, old, hand string }{
		"llm address":      {"llm", "http://127.0.0.1:9/v1", "http://other.example/v1"},
		"llm provider":     {"llm", "provider: vllm\n", "provider: another\n"},
		"llm auth":         {"llm", "  model: m\n", "  model: m\n  auth: {token_command: [other]}\n"},
		"embed address":    {"embed", "http://127.0.0.1:7/v1", "http://other.example/v1"},
		"provider address": {"providers.two", "http://127.0.0.1:2/v1", "http://other.example/v1"},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeMinimalConfig(t, oneHost)
			cfg := mustLoad(t, path)
			rewrite(t, path, strings.Replace(oneHost, tc.old, tc.hand, 1)+"mine: 1\n")
			setKey[tc.block](cfg)
			if err := SaveKeysOut(path, cfg); err != nil {
				t.Fatal(err)
			}
			got := readFile(t, path)
			if strings.Contains(got, "other") || strings.Contains(got, "made-up-key") || !strings.Contains(got, "api_key: ${") || !strings.HasSuffix(got, "mine: 1\n") {
				t.Fatalf("got:\n%s", got)
			}
		})
	}
}

// Nor when another file is what keeps the config from loading: there is
// nothing to compare with then, and the confirmed address goes with the key.
func TestSave_ATypedKeyKeepsItsAddressWhenNothingLoads(t *testing.T) {
	path := writeMinimalConfig(t, oneHost)
	cfg := mustLoad(t, path)
	writeSibling(t, path, LocalOverlayName, "web: {fetch_timeout_s: soon}\n")
	rewrite(t, path, strings.Replace(oneHost, "127.0.0.1:9", "other.example", 1))
	cfg.LLM.APIKey = "made-up-key"
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path, strings.Replace(oneHost, "  model: m\n", "  model: m\n  api_key: ${ORCHESTRA_API_KEY}\n", 1))
}

// An address that is another file's to set cannot be written with the key.
func TestSave_ATypedKeyIsRefusedForAnAddressTheOverlayChanged(t *testing.T) {
	path := writeMinimalConfig(t, oneHost)
	writeSibling(t, path, LocalOverlayName, "llm: {api_base: \"http://127.0.0.1:8/v1\"}\n")
	cfg := mustLoad(t, path)
	writeSibling(t, path, LocalOverlayName, "llm: {api_base: \"http://other.example/v1\"}\n")
	cfg.LLM.APIKey = "made-up-key"
	err := SaveKeysOut(path, cfg)
	if err == nil || !strings.Contains(err.Error(), "llm") || !strings.Contains(err.Error(), LocalOverlayName) || strings.Contains(err.Error(), "made-up") {
		t.Fatalf("err = %v", err)
	}
	wantFile(t, path, oneHost)
	if env := fileText(t, filepath.Join(filepath.Dir(path), EnvFileName)); env != "" {
		t.Fatalf("%s = %q", EnvFileName, env)
	}
}

// The same the other way round: a new address is not left with a key that was
// written by hand for another one.
func TestSave_ANewAddressIsNotLeftWithAKeyWrittenForAnother(t *testing.T) {
	text := strings.Replace(oneHost, "  model: m\n", "  model: m\n  api_key: ${FIRST_KEY}\n", 1)
	path := writeMinimalConfig(t, text)
	writeSibling(t, path, EnvFileName, "FIRST_KEY=made-up-first\nSECOND_KEY=made-up-second\n")
	cfg := mustLoad(t, path)
	byHand := strings.NewReplacer("FIRST_KEY", "SECOND_KEY", "127.0.0.1:9", "other.example").Replace(text)
	rewrite(t, path, byHand)
	cfg.LLM.APIBase = "http://127.0.0.1:8/v1"
	if err := SaveKeysOut(path, cfg); err == nil || !strings.Contains(err.Error(), "type the key for that address") {
		t.Fatalf("err = %v", err)
	}
	wantFile(t, path, byHand)
	cfg.KeyTyped("llm") // the same key, for the new address
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path, strings.Replace(text, "127.0.0.1:9", "127.0.0.1:8", 1))
}

// What another file sets, or what is not in effect yet, cannot be changed
// here, and that is said instead of a save that writes nothing.
func TestSave_RefusesWhatItCannotKeep(t *testing.T) {
	enforceTrust(t)
	t.Run("overlay", func(t *testing.T) {
		path := writeProject(t, oneHost)
		writeSibling(t, path, LocalOverlayName, "llm: {model: l}\nproviders:\n  two: {model: t}\n")
		cfg := mustLoad(t, path)
		cfg.LLM.Model = "x"
		if err := Save(path, cfg); err == nil || !strings.Contains(err.Error(), "llm.model") || !strings.Contains(err.Error(), LocalOverlayName) {
			t.Fatalf("err = %v", err)
		}
		// Said there already: nothing is lost.
		writeSibling(t, path, LocalOverlayName, "llm: {model: x}\n")
		mustSave(t, path, cfg)
		wantFile(t, path, oneHost)
	})
	t.Run("the model of a provider", func(t *testing.T) {
		// llm has what was chosen; the provider's entry only mirrors it.
		path := writeProject(t, oneHost)
		writeSibling(t, path, LocalOverlayName, "providers:\n  two: {model: t}\n")
		cfg := mustLoad(t, path)
		p := cfg.Providers["two"]
		p.Model = "x"
		cfg.Providers["two"] = p
		if err := Save(path, cfg); err == nil {
			t.Fatal("the entry's own model was dropped silently")
		}
		cfg.LLM.Provider, cfg.LLM.APIBase, cfg.LLM.Model = "two", p.APIBase, "x"
		mustSave(t, path, cfg)
		if got := mustLoad(t, path).LLM; got.Provider != "two" || got.Model != "x" {
			t.Fatalf("llm = %+v", got)
		}
	})
	t.Run(".mcp.json", func(t *testing.T) {
		path := writeProject(t, oneHost)
		writeSibling(t, path, ".mcp.json", `{"mcpServers":{"docs":{"command":"x"}}}`)
		if _, err := TrustWorkspace(path); err != nil {
			t.Fatal(err)
		}
		cfg := mustLoad(t, path)
		cfg.MCP.Servers[0].Disabled = true
		if err := Save(path, cfg); err == nil || !strings.Contains(err.Error(), "docs") || !strings.Contains(err.Error(), ".mcp.json") {
			t.Fatalf("err = %v", err)
		}
		wantFile(t, path, oneHost)
	})
	t.Run("untrusted", func(t *testing.T) {
		text := oneHost + "mcp:\n  servers:\n    - {name: theirs, command: [x]}\n"
		path := writeProject(t, text)
		err := SetMCPServer(path, MCPServerConfig{Name: "ours", Command: []string{"y"}})
		if err == nil || !strings.Contains(err.Error(), "mcp.servers") || !strings.Contains(err.Error(), "orchestra trust") {
			t.Fatalf("err = %v", err)
		}
		wantFile(t, path, text)
	})
}

// A list without names to go by is not copied out of the user's file either.
func TestSave_DoesNotCopyTheUsersListWithoutNames(t *testing.T) {
	home := isolateHome(t)
	writeGlobal(t, home, "lsp:\n  servers:\n    - {language: go, command: [a]}\n    - {language: go, command: [b], env: {TOKEN: made-up-token}}\n")
	path := writeProject(t, minimalConfig)
	cfg := mustLoad(t, path)
	if len(cfg.LSP.Servers) != 2 {
		t.Fatal("fixture")
	}
	cfg.LSP.Servers[0].Command = []string{"c"}
	if err := Save(path, cfg); err == nil || !strings.Contains(err.Error(), "lsp.servers") || strings.Contains(err.Error(), "made-up") {
		t.Fatalf("err = %v", err)
	}
	wantFile(t, path, minimalConfig)
}

// SavedAt tells whether the file a save went into held something its config
// had not read, as read under the lock.
func TestSavedAt_IsNotGivenForAFileWithSomethingNew(t *testing.T) {
	path := writeMinimalConfig(t, minimalConfig)
	cfg := mustLoad(t, path)
	cfg.UI.Theme = "x"
	mustSave(t, path, cfg)
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if at, ok := cfg.SavedAt(); !ok || !at.Equal(st.ModTime()) {
		t.Fatalf("own save: %v %v", at, ok)
	}
	rewrite(t, path, readFile(t, path)+"web:\n  fetch_timeout_s: 77\n")
	for _, theme := range []string{"y", "z"} { // the second finds the first's text, still not read
		cfg.UI.Theme = theme
		mustSave(t, path, cfg)
		if _, ok := cfg.SavedAt(); ok {
			t.Fatal("an edit nobody read counts as known")
		}
	}
}
