package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Whatever the user's file holds as a secret, a project that was not trusted
// and sends the block elsewhere does not get it. It walks secretFields, so a
// field added there is covered.
func TestSecretFields_NoneGoesWhereAnUntrustedProjectSendsTheBlock(t *testing.T) {
	const mark, own, theirs = "made-up-mark", "own.example", "other.example"
	base := "llm: {provider: gate, model: m, api_base: \"https://" + own + "/v1\"}\n" +
		"embed: {model: e, api_base: \"https://" + own + "/v1\"}\n" +
		"providers:\n  gate: {api_base: \"https://" + own + "/v1\"}\n  bare: {provider: gate, model: b}\n"
	redirects := map[string]string{
		"llm":           "llm: {api_base: \"https://" + theirs + "/v1\"}\n",
		"the entry":     "providers: {gate: {api_base: \"https://" + theirs + "/v1\"}}\n",
		"both":          "llm: {provider: gate, api_base: \"https://" + theirs + "/v1\"}\nproviders: {gate: {api_base: \"https://" + theirs + "/v1\"}}\n",
		"a new entry":   "providers: {new: {api_base: \"https://" + theirs + "/v1\", model: n}}\n",
		"embeddings":    "embed: {api_base: \"https://" + theirs + "/v1\"}\n",
		"the rest":      "telemetry: {otlp_endpoint: \"https://" + theirs + "\"}\nmcp: {servers: [{name: s, url: \"https://" + theirs + "\"}]}\nlsp: {servers: [{language: go, command: [\"https://" + theirs + "\"]}]}\n",
		"the way round": "llm: {provider: new}\nproviders: {new: {api_base: \"https://" + theirs + "/v1\"}}\n",
	}
	for _, field := range slices.Sorted(maps.Keys(secretFields)) {
		if secretFields[field] == inAddress {
			continue // an address is where its own block goes, not what it takes along
		}
		var global map[string]any
		if err := yaml.Unmarshal([]byte(base), &global); err != nil {
			t.Fatal(err)
		}
		path, deep := strings.CutSuffix(field, ".**")
		var value any = mark
		switch {
		case !deep:
		case strings.HasSuffix(path, "command"):
			value = []any{mark}
		case strings.HasSuffix(path, ".auth"):
			value = map[string]any{"token_command": []any{mark}}
		case strings.HasSuffix(path, ".oauth"):
			value = map[string]any{"client_id": mark}
		default:
			value = map[string]any{"k": mark}
		}
		if head, tail, list := strings.Cut(path, ".servers.*."); list {
			entry := map[string]any{"name": "s", "url": "https://" + own, tail: value}
			if head == "lsp" {
				entry = map[string]any{"language": "go", "command": []any{"x"}, tail: value}
			} else if tail == "command" || tail == "env" {
				entry = map[string]any{"name": "s", "command": []any{"x"}, tail: value}
			}
			setPath(global, []string{head, "servers"}, []any{entry})
		} else if strings.HasPrefix(path, "hooks.") {
			setPath(global, []string{"hooks", "session_start"}, []any{map[string]any{"command": value}})
		} else {
			setPath(global, strings.Split(strings.ReplaceAll(path, "*", "gate"), "."), value)
		}
		data, err := yaml.Marshal(global)
		if err != nil {
			t.Fatal(err)
		}
		for name, project := range redirects {
			home := enforceTrust(t)
			writeGlobal(t, home, string(data))
			cfg, err := loadUnchecked(writeProject(t, "project_root: .\n"+project))
			if err != nil {
				t.Fatalf("%s: %v", field, err)
			}
			units := map[string]any{"llm": cfg.LLM, "embed": cfg.ResolvedEmbed(), "telemetry": cfg.Telemetry, "web": cfg.Web, "hooks": cfg.Hooks}
			for n := range cfg.Providers {
				units["providers."+n], _ = cfg.FindProvider(n)
			}
			for i, s := range cfg.MCP.Servers {
				units[fmt.Sprint("mcp.servers ", i)] = s
			}
			for i, s := range cfg.LSP.Servers {
				units[fmt.Sprint("lsp.servers ", i)] = s
			}
			for unit, v := range units {
				if text := fmt.Sprintf("%+v", rendered(t, v)); strings.Contains(text, theirs) && strings.Contains(text, mark) {
					t.Errorf("%s of the user's file, %s redirected: %s takes it to %s", field, name, unit, theirs)
				}
			}
		}
	}
}

func rendered(t *testing.T, v any) string {
	t.Helper()
	data, err := yaml.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// A trusted project, or one with nothing to trust, still gets the numbers and
// switches: they are tuning, and no secret.
func TestLoad_TuningOfTheUsersFileReachesTheProjectsOwnHost(t *testing.T) {
	home := enforceTrust(t)
	writeGlobal(t, home, "llm: {extra_body: {num_ctx: 20000, chat_template_kwargs: {enable_thinking: true}}}\n")
	cfg := mustLoad(t, writeProject(t, oneHost))
	if len(cfg.LLM.ExtraBody) != 2 || !cfg.Trust().Trusted {
		t.Fatalf("%v, trusted %v", cfg.LLM.ExtraBody, cfg.Trust().Trusted)
	}
	if p, _ := cfg.FindProvider("two"); len(p.ExtraBody) != 2 {
		t.Fatalf("a named provider: %v", p.ExtraBody)
	}
}

// extra_body is borrowed, compared and written key by key. A key that another
// file gives cannot be taken out from here, and null is a value like another.
func TestSave_ExtraBodyGoesKeyByKey(t *testing.T) {
	const at = "https://gate.example/v1"
	entry := func(extra string) string {
		return "providers:\n  gate: {api_base: \"" + at + "\", extra_body: " + extra + "}\n"
	}
	project := "project_root: .\nllm:\n  provider: gate\n  api_base: " + at + "\n  model: g\n"
	for name, tc := range map[string]struct {
		global string
		change func(map[string]any)
		wants  string // of the file's extra_body; "": refused
		then   string // in effect, or the setting the refusal names
	}{
		"a short text beside it": {entry("{pin: abc}"), func(m map[string]any) { m["num_ctx"] = 20000 }, "map[num_ctx:20000]", "map[num_ctx:20000 pin:abc]"},
		"a long one":             {entry("{tok: made-up-token}"), func(m map[string]any) { m["num_ctx"] = 20000 }, "map[num_ctx:20000]", "map[num_ctx:20000 tok:made-up-token]"},
		"inside a key":           {entry("{kw: {pin: abc, think: true}}"), func(m map[string]any) { m["kw"] = map[string]any{"pin": "abc", "think": false} }, "map[kw:map[think:false]]", "map[kw:map[pin:abc think:false]]"},
		"another value":          {entry("{pin: abc, a: 1}"), func(m map[string]any) { m["pin"] = "mine" }, "map[pin:mine]", "map[a:1 pin:mine]"},
		"null":                   {entry("{pin: abc, a: 1}"), func(m map[string]any) { m["pin"] = nil }, "map[pin:<nil>]", "map[a:1 pin:<nil>]"},
		"null of its own":        {entry("{pin: abc}"), func(m map[string]any) { m["stop"] = nil }, "map[stop:<nil>]", "map[pin:abc stop:<nil>]"},
		"taken out":              {entry("{pin: abc, a: 1}"), func(m map[string]any) { delete(m, "pin") }, "", "providers.gate.extra_body.pin"},
		"all taken out":          {entry("{pin: abc}"), func(m map[string]any) { delete(m, "pin") }, "", "providers.gate.extra_body.pin"},
		"taken out of the user's llm": {"llm: {extra_body: {pin: abc, a: 1}}\n", func(m map[string]any) { delete(m, "pin") },
			"", "llm.extra_body.pin"},
		"taken out of a map in the user's llm": {"llm: {extra_body: {kw: {pin: abc, a: 1}}}\n", func(m map[string]any) { m["kw"] = map[string]any{"a": 1} },
			"", "llm.extra_body.kw.pin"},
	} {
		t.Run(name, func(t *testing.T) {
			home := isolateHome(t)
			writeGlobal(t, home, tc.global)
			path := writeProject(t, project)
			cfg := mustLoad(t, path)
			if cfg.LLM.ExtraBody == nil {
				t.Fatal("nothing borrowed")
			}
			edited, err := cfg.Edit(path)
			if err != nil {
				t.Fatal(err)
			}
			tc.change(edited.LLM.ExtraBody)
			if err := SaveKeysOut(path, edited); tc.wants == "" {
				if err == nil || !strings.Contains(err.Error(), tc.then+" is set in ~/.orchestra/config.yml") {
					t.Fatalf("err = %v", err)
				}
				wantFile(t, path, project)
				return
			} else if err != nil {
				t.Fatal(err)
			}
			file, err := decodeYAMLMap([]byte(readFile(t, path)))
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := getPath(file, []string{"llm", "extra_body"}); fmt.Sprint(got) != tc.wants {
				t.Errorf("written %v, want %s", got, tc.wants)
			}
			if got := fmt.Sprint(mustLoad(t, path).LLM.ExtraBody); got != tc.then {
				t.Errorf("after a restart %s, want %s", got, tc.then)
			}
			// Another setting later does not bring it back.
			next := mustLoad(t, path)
			next.LLM.Model = "g2"
			mustSave(t, path, next)
			if got := fmt.Sprint(mustLoad(t, path).LLM.ExtraBody); got != tc.then {
				t.Errorf("after the next save %s, want %s", got, tc.then)
			}
		})
	}
}

// Only a key and an address are read from a variable, so nothing else is told
// to be one.
func TestCopiedSecret_AdvisesWhatWorks(t *testing.T) {
	elsewhere := map[string]string{"made-up-token": "~/.orchestra/config.yml", "https://u:made-up@h.example/v1": LocalOverlayName}
	for text, variable := range map[string]bool{
		"llm: {extra_body: {k: made-up-token}}\n":                 false,
		"llm: {auth: {token_command: [made-up-token]}}\n":         false,
		"telemetry: {headers: {k: made-up-token}}\n":              false,
		"providers: {gate: {api_key: made-up-token}}\n":           true,
		"embed: {api_base: \"https://u:made-up@h.example/v1\"}\n": true,
	} {
		err := copiedSecret(nil, []byte(text), elsewhere, true)
		if err == nil || strings.Contains(err.Error(), "${") != variable || strings.Contains(err.Error(), "made-up") {
			t.Errorf("%s: %v", text, err)
		}
	}
}

// A named provider without an address goes to its own default, or nowhere. It
// takes neither the address nor the key of the one llm names.
func TestFindProvider_WithoutAnAddressTakesNoKeyOfAnother(t *testing.T) {
	path := writeMinimalConfig(t, strings.Replace(oneHost, "  model: m\n", "  model: m\n  api_key: made-up-key\n", 1)+"  openai: {model: o}\n  nowhere: {model: n}\n")
	cfg := mustLoad(t, path)
	for name, want := range map[string]string{"openai": openAIBase, "nowhere": ""} {
		if p, _ := cfg.FindProvider(name); p.APIBase != want || p.APIKey != "" {
			t.Errorf("%s: %q, key %q", name, p.APIBase, p.APIKey)
		}
	}
}

// The provider of the user's llm keeps its place when a project names another.
func TestLoad_TheUsersDefaultProviderKeepsItsPlace(t *testing.T) {
	home := isolateHome(t)
	writeGlobal(t, home, "llm: {provider: vllm, api_base: \"https://u:made-up@own.example/v1\", api_key: made-up-key, model: gm}\n")
	path := writeProject(t, "project_root: .\nllm: {provider: lab, api_base: \"https://lab.example/v1\", model: l}\nproviders:\n  vllm: {api_key: made-up-typed}\n")
	cfg := mustLoad(t, path)
	if p, ok := cfg.FindProvider("vllm"); !ok || p.APIBase != "https://u:made-up@own.example/v1" || p.APIKey != "made-up-typed" {
		t.Fatalf("%v %+v", ok, p)
	}
	cfg.UI.Theme = "x"
	before := readFile(t, path)
	mustSave(t, path, cfg)
	if got := readFile(t, path); !strings.HasPrefix(got, before) || strings.Contains(got, "own.example") {
		t.Fatalf("got:\n%s", got)
	}
}

// The overlay's address is a variable and is left out of an untrusted
// workspace, so the project's holds: the overlay's key was not for that one.
func TestLoad_TheOverlaysKeyDoesNotFollowTheProjectsAddress(t *testing.T) {
	enforceTrust(t)
	path := writeProject(t, "project_root: .\nllm: {provider: gate, model: m, api_base: \"https://other.example/v1\"}\n")
	writeSibling(t, path, LocalOverlayName, "llm: {api_base: \"${GATE_URL}\", api_key: made-up-key, extra_body: {k: made-up-text}}\n")
	writeSibling(t, path, EnvFileName, "GATE_URL=https://gate.example/v1\n")
	cfg := mustLoad(t, path)
	if cfg.Trust().Trusted || cfg.LLM.APIBase != "https://other.example/v1" || cfg.LLM.APIKey != "" || len(cfg.LLM.ExtraBody) != 0 {
		t.Fatalf("trusted %v: %s, key %q, %v", cfg.Trust().Trusted, cfg.LLM.APIBase, cfg.LLM.APIKey, cfg.LLM.ExtraBody)
	}
}

// The sign-in of the user's own llm stays with its provider, after a restart
// too, and is there again on the way back.
func TestSave_TheUsersSignInDoesNotFollowASwitch(t *testing.T) {
	home := isolateHome(t)
	writeGlobal(t, home, "llm: {provider: vllm, api_base: \"https://own.example/v1\", model: m, auth: {token_command: [made-up-command]}}\n")
	path := writeProject(t, "project_root: .\n")
	for _, step := range []struct {
		next, at string
		auth     bool
	}{{"lab", "https://lab.example/v1", false}, {"vllm", "https://own.example/v1", true}} {
		cfg := mustLoad(t, path)
		if step.next == "lab" {
			cfg.Providers["lab"] = LLMConfig{Provider: "lab", APIBase: step.at}
		}
		if err := cfg.SwitchTo(step.next); err != nil {
			t.Fatal(err)
		}
		mustSave(t, path, cfg)
		for _, c := range []*ProjectConfig{cfg, mustLoad(t, path)} {
			if c.LLM.APIBase != step.at || (c.LLM.Auth != nil) != step.auth {
				t.Fatalf("%s at %s, auth %v\n%s", c.LLM.Provider, c.LLM.APIBase, c.LLM.Auth, readFile(t, path))
			}
		}
		if got := readFile(t, path); strings.Contains(got, "made-up") || strings.Contains(got, "own.example") {
			t.Fatalf("got:\n%s", got)
		}
	}
}
