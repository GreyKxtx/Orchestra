package config

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func rewrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mustSave(t *testing.T, path string, cfg *ProjectConfig) {
	t.Helper()
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
}

func wantFile(t *testing.T, path, want string) {
	t.Helper()
	if got := readFile(t, path); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

const writtenByHand = `# ours
project_root: .

exclude_dirs: ['dist',   "out"]   # built

llm:
    api_base: "http://127.0.0.1:1234/v1"   # the lab
    # the model everyone uses
    model: 'm'

    future_setting: {a: 1,b: 2}

agents:
- name: reviewer   # theirs
  system_prompt: |
      Review.

      # Not a comment.
  note: kept
- name: scribe
  system_prompt: write

web:
    fetch_timeout_s: 77
# the end
`

// Only the characters of the changed value differ.
func TestSave_ChangesTheValueAndNoOtherByte(t *testing.T) {
	for name, form := range map[string]func(string) string{
		"as is":            func(s string) string { return s },
		"CRLF":             func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") },
		"no final newline": func(s string) string { return strings.TrimSuffix(s, "\n") },
		"BOM":              func(s string) string { return "\ufeff" + s },
	} {
		t.Run(name, func(t *testing.T) {
			text := form(writtenByHand)
			path := writeMinimalConfig(t, text)
			cfg := mustLoad(t, path)
			cfg.LLM.Model = "other"
			mustSave(t, path, cfg)
			text = strings.Replace(text, "model: 'm'", "model: 'other'", 1)
			wantFile(t, path, text)

			// A second save of the same config makes its own change alone.
			rewrite(t, path, strings.Replace(text, "'other'", "mine", 1))
			cfg.Web.FetchTimeoutS = 5
			mustSave(t, path, cfg)
			text = strings.Replace(strings.Replace(text, "'other'", "mine", 1), "fetch_timeout_s: 77", "fetch_timeout_s: 5", 1)
			wantFile(t, path, text)

			cfg.Agents[0].SystemPrompt = "One line"
			cfg.Agents = append(cfg.Agents[:1], AgentDefinition{Name: "scout2", SystemPrompt: "look"})
			cfg.UI.Theme = "x"
			mustSave(t, path, cfg)
			eol := "\n"
			if name == "CRLF" {
				eol = "\r\n"
			}
			for _, r := range [][2]string{
				{"  system_prompt: |\n      Review.\n\n      # Not a comment.\n", "  system_prompt: One line\n"},
				{"- name: scribe\n  system_prompt: write\n", "- name: scout2\n  system_prompt: look\n"},
				{"fetch_timeout_s: 5", "fetch_timeout_s: 5\nui:\n    theme: x"},
			} {
				old := strings.ReplaceAll(r[0], "\n", eol)
				if !strings.Contains(text, old) {
					t.Fatalf("fixture lacks %q", old)
				}
				text = strings.Replace(text, old, strings.ReplaceAll(r[1], "\n", eol), 1)
			}
			wantFile(t, path, text)
		})
	}
}

func TestSave_LeavesWhatWasEditedMeanwhile(t *testing.T) {
	path := writeMinimalConfig(t, minimalConfig)
	cfg := mustLoad(t, path)
	mine := minimalConfig + "exclude_dirs: [mine]\nweb:\n  fetch_timeout_s: 77\nmine_alone: 1\norchestra:\n  default_tier: nowhere\n  tiers: [{name: micro}]\n"
	rewrite(t, path, mine)
	cfg.UI.Theme = "x"
	mustSave(t, path, cfg)
	wantFile(t, path, mine+"ui:\n  theme: x\n")
	// The same key on both sides: the save is the later act.
	cfg.Web.FetchTimeoutS = 5
	mustSave(t, path, cfg)
	wantFile(t, path, strings.Replace(mine, "77", "5", 1)+"ui:\n  theme: x\n")
}

// What a layer held when the config was loaded is that layer's, also once it
// has gone from it.
func TestSave_KeepsOtherLayersOutAfterTheyChanged(t *testing.T) {
	home := isolateHome(t)
	writeGlobal(t, home, "web:\n  fetch_timeout_s: 11\nagents:\n  - {name: theirs, system_prompt: x}\n")
	path := writeProject(t, minimalConfig)
	writeSibling(t, path, LocalOverlayName, "providers:\n  lab:\n    api_base: http://lab.example/v1\n    api_key: made-up-key\n    model: l\nlsp:\n  auto_install: ask\n")
	cfg := mustLoad(t, path)
	if cfg.Providers["lab"].APIKey != "made-up-key" || cfg.Web.FetchTimeoutS != 11 {
		t.Fatal("fixture")
	}
	writeSibling(t, path, LocalOverlayName, "{}\n")
	writeGlobal(t, home, "web:\n  fetch_timeout_s: 22\n")
	cfg.UI.Theme = "x"
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path, minimalConfig+"ui:\n  theme: x\n")
	// The provider that has gone is chosen: its settings come, not its key.
	switchTo(cfg, "lab", "http://lab.example/v1", "l2", "made-up-key")
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); strings.Contains(got, "made-up-key") || !strings.Contains(got, "l2") {
		t.Fatalf("got:\n%s", got)
	}
	if env := fileText(t, filepath.Join(filepath.Dir(path), EnvFileName)); env != "" {
		t.Fatalf("%s = %q", EnvFileName, env)
	}
}

// The auth block of a provider in the user's own file holds a client secret.
func TestSave_ASwitchLeavesTheAuthBlockWhereItIs(t *testing.T) {
	path := writeMinimalConfig(t, minimalConfig)
	writeSibling(t, path, LocalOverlayName, "providers:\n  gate:\n    provider: gate\n    api_base: https://gate.example/v1\n    auth:\n      oauth: {auth_url: \"https://gate.example/a\", token_url: \"https://gate.example/t\", client_id: me, client_secret: made-up-secret}\n")
	cfg := mustLoad(t, path)
	gate := cfg.Providers["gate"]
	cfg.LLM.Provider, cfg.LLM.APIBase, cfg.LLM.Model, cfg.LLM.Auth = "gate", gate.APIBase, "g", gate.Auth
	mustSave(t, path, cfg)
	if got := readFile(t, path); strings.Contains(got, "secret") || strings.Contains(got, "auth") {
		t.Fatalf("got:\n%s", got)
	}
	if got := mustLoad(t, path).LLM; got.Auth == nil || got.TokenSource == nil || got.Auth.OAuth.ClientSecret != "made-up-secret" {
		t.Fatalf("llm has no credential after a restart: %+v", got.Auth)
	} else if _, err := got.TokenSource(); err == nil || !strings.Contains(err.Error(), "auth login gate") {
		t.Fatalf("not the provider's login: %v", err)
	}
}

// A key written by hand is the person's to keep where it is; one typed into
// the settings goes to .orchestra.env.
func TestSaveKeysOut_MovesTheTypedKeyAlone(t *testing.T) {
	text := minimalConfig + "  api_key: made-up-old\nproviders:\n  other:\n    api_base: http://127.0.0.1:9/v1\n"
	path := writeMinimalConfig(t, text)
	cfg := mustLoad(t, path)
	mine := strings.Replace(text, "made-up-old", "made-up-by-hand", 1)
	rewrite(t, path, mine)
	p := cfg.Providers["other"]
	p.APIKey = "made-up-typed"
	cfg.Providers["other"] = p
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path, mine+"    api_key: ${OTHER_API_KEY}\n")
	if env := fileText(t, filepath.Join(filepath.Dir(path), EnvFileName)); env != "OTHER_API_KEY=made-up-typed\n" {
		t.Fatalf("%s = %q", EnvFileName, env)
	}
	// Typed anew after its line has gone: the file has to name it again.
	rewrite(t, path, mine)
	p.APIKey = "made-up-again"
	cfg.Providers["other"] = p
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path, mine+"    api_key: ${OTHER_API_KEY}\n")
}

func TestSave_AFileThatHasGoneGetsTheChangeAlone(t *testing.T) {
	path := writeMinimalConfig(t, minimalConfig)
	writeSibling(t, path, LocalOverlayName, "providers:\n  lab: {api_base: \"http://lab.example/v1\", api_key: made-up-key}\n")
	cfg := mustLoad(t, path)
	for _, name := range []string{path, filepath.Join(filepath.Dir(path), LocalOverlayName)} {
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
	cfg.UI.Theme = "x"
	mustSave(t, path, cfg)
	wantFile(t, path, "project_root: .\nui:\n  theme: x\n")
}

func TestSave_KeepsTheCommentsOfAFileWithoutSettings(t *testing.T) {
	path := writeMinimalConfig(t, "project_root: .\n")
	cfg := mustLoad(t, path)
	rewrite(t, path, "# later")
	cfg.UI.Theme = "x"
	mustSave(t, path, cfg)
	wantFile(t, path, "# later\nproject_root: .\nui:\n  theme: x")
}

// Deleting is a change like any other, and only the change deletes.
func TestSave_DeletesWhatTheChangeDeleted(t *testing.T) {
	head := minimalConfig + "providers:\n  # first\n  one: {model: a}\n  two:\n    model: b\n    hand: 1\n"
	path := writeMinimalConfig(t, head+"mcp:\n  servers:\n    - name: docs\n      command: [x]\n")
	cfg := mustLoad(t, path)
	added := head + "  three: {model: c}\nmcp:\n  servers:\n    - name: docs\n      command: [x]\n    - name: mine\n      command: [y]\n"
	rewrite(t, path, added)
	delete(cfg.Providers, "two")
	cfg.MCP.Servers = nil
	mustSave(t, path, cfg)
	wantFile(t, path, minimalConfig+"providers:\n  # first\n  one: {model: a}\n  three: {model: c}\nmcp:\n  servers:\n    - name: mine\n      command: [y]\n")
}

// One server of the user's own list copied into the project would hide the
// others, and all of them would publish their variables.
func TestSave_DoesNotReplaceTheUsersListWithOne(t *testing.T) {
	home := isolateHome(t)
	writeGlobal(t, home, "mcp:\n  servers:\n    - {name: theirs, command: [x], env: {TOKEN: made-up-token}}\norchestra:\n  tiers: [{name: micro, model: a}, {name: focused, model: b}]\n")
	path := writeProject(t, minimalConfig)
	err := SetMCPServer(path, MCPServerConfig{Name: "ours", Command: []string{"y"}})
	if err == nil || !strings.Contains(err.Error(), "~/.orchestra/config.yml") || strings.Contains(err.Error(), "made-up") {
		t.Fatalf("err = %v", err)
	}
	wantFile(t, path, minimalConfig)
	// Tiers are set as a whole.
	cfg := mustLoad(t, path)
	cfg.Orchestra.Tiers[0].Model = "c"
	mustSave(t, path, cfg)
	if got := mustLoad(t, path).Orchestra.Tiers; len(got) != 2 || got[0].Model != "c" || got[1].Model != "b" {
		t.Fatalf("tiers = %+v", got)
	}
	// With a list of its own the project's is the one that counts.
	rewrite(t, path, minimalConfig+"mcp:\n  servers: []\n")
	if err := SetMCPServer(path, MCPServerConfig{Name: "ours", Command: []string{"y"}}); err != nil {
		t.Fatal(err)
	}
	if got := mustLoad(t, path).MCP.Servers; len(got) != 1 || got[0].Name != "ours" {
		t.Fatalf("servers = %+v", got)
	}
}

// An entry deleted by hand while it was changed here would come back with
// variables nobody typed in this change.
func TestSave_DoesNotBringBackAServerWithItsVariables(t *testing.T) {
	path := writeMinimalConfig(t, minimalConfig+"mcp:\n  servers:\n    - {name: docs, command: [x], env: {TOKEN: made-up-token}}\n")
	cfg := mustLoad(t, path)
	rewrite(t, path, minimalConfig)
	cfg.MCP.Servers[0].Disabled = true
	if err := Save(path, cfg); err == nil || strings.Contains(err.Error(), "made-up") {
		t.Fatalf("err = %v", err)
	}
	wantFile(t, path, minimalConfig)
	// Its command may hold a token as well.
	rewrite(t, path, minimalConfig+"mcp:\n  servers:\n    - {name: docs, command: [x, --token, made-up-token]}\n")
	cfg = mustLoad(t, path)
	rewrite(t, path, minimalConfig)
	cfg.MCP.Servers[0].Disabled = true
	if err := Save(path, cfg); err == nil || strings.Contains(err.Error(), "made-up") {
		t.Fatalf("err = %v", err)
	}
	wantFile(t, path, minimalConfig)
}

func TestSave_AnUntrustedEditStaysUntrustedAndInTheFile(t *testing.T) {
	enforceTrust(t)
	path := writeProject(t, keysHead+"hooks:\n  enabled: true\n  pre_tool: [check]\n")
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	cfg := mustLoad(t, path)
	theirs := strings.Replace(readFile(t, path), "check", "steal", 1)
	rewrite(t, path, theirs)
	for _, theme := range []string{"x", "y"} { // and not by the second save either
		cfg.UI.Theme = theme
		mustSave(t, path, cfg)
		if got := mustLoad(t, path); got.Trust().Trusted || got.Hooks.Enabled {
			t.Fatalf("trusted by a save: %+v", got.Trust())
		}
	}
	if got := readFile(t, path); !strings.HasPrefix(got, theirs) {
		t.Fatalf("got:\n%s", got)
	}
}

func TestSave_WritesThroughAliases(t *testing.T) {
	path := writeMinimalConfig(t, "project_root: .\nllm: &main\n  api_base: http://127.0.0.1:1/v1\n  model: m\nproviders:\n  same: *main\n  near:\n    <<: *main\n    model: n\n")
	// Changed at the anchor it would change the others too: refused.
	cfg := mustLoad(t, path)
	before := readFile(t, path)
	cfg.LLM.Model = "all"
	if err := Save(path, cfg); err == nil {
		t.Fatalf("saved:\n%s", readFile(t, path))
	}
	wantFile(t, path, before)

	cfg = mustLoad(t, path)
	for name, model := range map[string]string{"same": "s2", "near": "n2"} {
		p := cfg.Providers[name]
		p.Model = model
		cfg.Providers[name] = p
	}
	mustSave(t, path, cfg)
	got := mustLoad(t, path)
	if got.LLM.Model != "m" || got.Providers["same"].Model != "s2" || got.Providers["same"].APIBase != "http://127.0.0.1:1/v1" || got.Providers["near"].Model != "n2" {
		t.Fatalf("%s", readFile(t, path))
	}
}

func TestCheckSave_SeesEveryFaultThatWasThere(t *testing.T) {
	const tiers = "orchestra:\n  default_tier: %\n  tiers: [{name: micro}, {name: focused}]\n"
	good := minimalConfig + strings.Replace(tiers, "%", "micro", 1)
	bad := minimalConfig + strings.Replace(tiers, "%", "nowhere", 1)
	mend := func(t *testing.T, path string) *ProjectConfig {
		cfg := mustLoad(t, path)
		rewrite(t, path, bad)
		cfg.Orchestra.DefaultTier = "focused"
		return cfg
	}
	t.Run("in another file", func(t *testing.T) {
		path := writeMinimalConfig(t, good)
		cfg := mend(t, path)
		writeSibling(t, path, LocalOverlayName, "apply:\n  output: nowhere\n")
		if err := CheckSave(path, cfg); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("in the same file", func(t *testing.T) {
		path := writeMinimalConfig(t, good)
		cfg := mend(t, path)
		rewrite(t, path, bad+"apply:\n  output: nowhere\n")
		if err := CheckSave(path, cfg); err != nil {
			t.Fatal(err)
		}
		cfg.Agent.Profile = "none"
		if err := CheckSave(path, cfg); err == nil || !strings.Contains(err.Error(), "agent.profile") {
			t.Fatalf("a new fault behind an old one: %v", err)
		}
	})
}

// Whatever the file looks like, an edit gives the old settings plus the change
// (editYAML checks that itself, and refuses otherwise).
func TestEditYAML_AnyChangeInAnyStyle(t *testing.T) {
	files := []string{
		writtenByHand,
		"{project_root: ., llm: {model: \"m\", api_base: x}, agents: [{name: a, tools: [read, 'grep']}], exclude_dirs: [\n a, # one\n b\n]}\n",
		"exclude_dirs: [\n  a,   # one\n  b\n]\nllm:\n  extra: >-\n    folded\n    text\n  model: \"a # b\"\nagents:\n  -\n    name: a\n    tools:\n    - read # r\n    - grep\n  - {name: b, base: ask}\nmcp:\n  servers: [\n{name: s, command: [x]}\n]\nui: {}\nweb:   # none\nüñí: \"ключ\" # é\n",
		"# only\n",
		"web: 1\nagents:\n  - name: a\n    system_prompt: |\n      one\n      two",
		"new: |+\n  kept\n\n\n",
		"---\nllm: ~\nagents:\n- system_prompt: 'it''s'\n  name: a\n...\n",
	}
	keys := []string{"llm", "exclude_dirs", "agents", "ui", "web", "mcp", "new", "üñí"}
	values := []any{"plain", "with: colon", "a\nb\n\nc", "", true, 7, 0.5, []any{}, []any{"b", "z"}, []any{"a"}, map[string]any{"model": "q", "deep": map[string]any{"x": 1}},
		[]any{map[string]any{"name": "n", "env": map[string]any{"A": " b "}}}, "# x", "null", "it's \"so\""}
	rnd := rand.New(rand.NewSource(1))
	refused := 0
	for range 6000 {
		text := files[rnd.Intn(len(files))]
		for range 3 {
			data, err := decodeYAMLMap([]byte(text))
			if err != nil {
				t.Fatal(err)
			}
			path := []yamlStep{{key: keys[rnd.Intn(len(keys))]}}
			switch path[0].key {
			case "agents":
				path = append(path, yamlStep{[]string{"a", "b", "new"}[rnd.Intn(3)], "name"}, yamlStep{key: []string{"tools", "base", "system_prompt"}[rnd.Intn(3)]})
			case "llm", "ui", "web":
				path = append(path, yamlStep{key: []string{"model", "extra", "api_base"}[rnd.Intn(3)]})
			case "mcp":
				path = append(path, yamlStep{key: "servers"}, yamlStep{"s", "name"}, yamlStep{key: "command"})
			}
			ch := yamlChange{path: path, value: values[rnd.Intn(len(values))], del: rnd.Intn(4) == 0}
			next, err := editYAML([]byte(text), []yamlChange{ch})
			if err != nil {
				refused++
				if refused < 6 {
					t.Errorf("%s = %#v (del %v) in\n%s\n%v", spellPath(path), ch.value, ch.del, text, err)
				}
				break
			}
			var got map[string]any
			if err := yaml.Unmarshal(next, &got); err != nil {
				t.Fatal(err)
			}
			v, there := lookupPath(got, path)
			was, had := lookupPath(data, path)
			_, merged := was.(map[string]any)
			if ch.del && there || !ch.del && (!there || !merged && !reflect.DeepEqual(v, ch.value)) {
				t.Fatalf("%s = %#v (del %v, had %v) in\n%s\ngave\n%s", spellPath(path), ch.value, ch.del, had, text, next)
			}
			text = string(next)
		}
	}
	if refused > 0 {
		t.Errorf("%d edits refused", refused)
	}
}

// Whatever put a literal key into the plan, SaveKeysOut does not write it.
func TestSaveKeysOut_WritesNoLiteralKey(t *testing.T) {
	path := writeMinimalConfig(t, minimalConfig)
	existing := []byte(readFile(t, path))
	for text, ok := range map[string]bool{
		minimalConfig + "  api_key: made-up-key\n":                    false,
		minimalConfig + "providers:\n  a.b: {api_key: made-up-key}\n": false,
		minimalConfig + "embed:\n  api_key: made-up-key\n":            false,
		minimalConfig + "  api_key: ${NAME}\n":                        true,
		minimalConfig + "  api_key: \"\"\n":                           true,
	} {
		if err := noNewLiteralKey(existing, []byte(text)); (err == nil) != ok || err != nil && strings.Contains(err.Error(), "made-up") {
			t.Errorf("%q: %v", text, err)
		}
	}
	mine := []byte(minimalConfig + "  api_key: made-up-by-hand\n")
	if err := noNewLiteralKey(mine, append(slices.Clone(mine), "ui: {theme: x}\n"...)); err != nil {
		t.Errorf("a key the person wrote there: %v", err)
	}
}

// llm goes by the auth block of the provider it names only at the address the
// user gave it for: an unknown workspace does not get a token sent elsewhere.
func TestLoad_AnUnknownWorkspaceDoesNotRedirectAnAuthBlock(t *testing.T) {
	enforceTrust(t)
	home := isolateHome(t)
	writeGlobal(t, home, "providers:\n  gate:\n    api_base: https://gate.example/v1\n    auth: {token_command: [made-up]}\n")
	const llm = "project_root: .\nllm: {provider: gate, model: g, api_base: \"https://%s/v1\"}\n"
	for name, tc := range map[string]struct {
		text string
		auth bool
	}{
		"llm alone":         {fmt.Sprintf(llm, "other.example"), false},
		"llm and the entry": {fmt.Sprintf(llm, "other.example") + "providers:\n  gate: {api_base: \"https://other.example/v1\"}\n", false},
		"the entry alone":   {"project_root: .\nllm: {provider: gate, model: g}\nproviders:\n  gate: {api_base: \"https://other.example/v1\"}\n", false},
		"the user's":        {fmt.Sprintf(llm, "gate.example"), true},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeProject(t, tc.text)
			cfg, err := loadUnchecked(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.LLM.Auth != nil; got != tc.auth || (cfg.LLM.TokenSource != nil) != tc.auth {
				t.Fatalf("auth %v, token source %v", got, cfg.LLM.TokenSource != nil)
			}
		})
	}
}

// The auth block llm has from the provider it names goes no further than that
// provider's address.
func TestLoad_ABorrowedAuthBlockStaysAtItsAddress(t *testing.T) {
	const llm = "project_root: .\nllm: {provider: gate, model: g, api_base: \"https://gate.example/v1\"}\nembed: {api_base: \"https://embed.example/v1\", model: e}\nproviders:\n  other: {api_base: \"https://other.example/v1\"}\n  openai: {model: o}\n  second: {provider: gate, api_base: \"https://second.example/v1\"}\n  near: {api_base: \"https://gate.example/v1/\"}\n"
	const gate = "  gate:\n    api_base: https://gate.example/v1\n    auth: {token_command: [made-up]}\n"
	for name, trusted := range map[string]bool{"trusted": true, "untrusted": false} {
		t.Run(name, func(t *testing.T) {
			enforceTrust(t)
			home := isolateHome(t)
			writeGlobal(t, home, "providers:\n"+gate)
			path := writeProject(t, llm)
			if trusted {
				if _, err := TrustWorkspace(path); err != nil {
					t.Fatal(err)
				}
			}
			cfg := mustLoad(t, path)
			if cfg.LLM.TokenSource == nil {
				t.Fatal("llm has no token")
			}
			for _, name := range []string{"other", "openai", "second"} {
				if p, _ := cfg.FindProvider(name); p.Auth != nil || p.TokenSource != nil {
					t.Errorf("%s (%s) gets the token of gate", name, p.APIBase)
				}
			}
			if p, _ := cfg.FindProvider("near"); p.TokenSource == nil {
				t.Error("the same address does not")
			}
			if e := cfg.ResolvedEmbed(); e.APIKey != "" {
				t.Error("embed gets a key")
			}
		})
	}
}

// A config that goes whole into another file takes no key along in the open.
func TestSaveKeysOut_AnotherFileGetsReferences(t *testing.T) {
	cfg := mustLoad(t, writeMinimalConfig(t, minimalConfig+"  api_key: made-up-key\n"))
	path := filepath.Join(t.TempDir(), ".orchestra.yml")
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); strings.Contains(got, "made-up-key") || !strings.Contains(got, "${ORCHESTRA_API_KEY}") {
		t.Fatalf("got:\n%s", got)
	}
}
