package config

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const gateAuth = "    auth:\n      oauth: {auth_url: \"https://gate.example/a\", token_url: \"https://gate.example/t\", client_id: made-up-client, client_secret: made-up-secret}\n"

// What is written together with a key or an address is the project's own or
// the change's, never a block of the user's file.
func TestSave_WritesNoAuthBlockOfAnotherLayer(t *testing.T) {
	const gate = "providers:\n  gate:\n    api_base: https://gate.example/v1\n"
	typeKey := func(c *ProjectConfig) {
		p := c.Providers["gate"]
		p.APIKey = "made-up-key"
		c.Providers["gate"] = p
	}
	for name, tc := range map[string]struct {
		global, project, hand, overlay string
		change                         func(*ProjectConfig)
		want                           string
	}{
		"another address by hand, a key typed": {
			global: gate + gateAuth, project: oneHost + "  gate:\n    api_base: https://gate.example/v1\n",
			hand: oneHost + "  gate:\n    api_base: https://other.example/v1\n", change: typeKey,
			want: oneHost + "  gate:\n    api_base: https://gate.example/v1\n    api_key: ${GATE_API_KEY}\n",
		},
		"an overlay with a mistake, a key typed": {
			global: gate + gateAuth, project: oneHost, hand: oneHost, overlay: "web: {fetch_timeout_s: soon}\n", change: typeKey,
			want: oneHost + "  gate:\n    api_key: ${GATE_API_KEY}\n",
		},
		"another provider by hand, an address typed": {
			global: "llm:\n" + strings.ReplaceAll(gateAuth, "    auth:\n      oauth:", "  auth:\n    oauth:"), project: oneHost,
			hand: strings.Replace(oneHost, "provider: vllm", "provider: another", 1), change: func(c *ProjectConfig) { c.LLM.APIBase = "http://127.0.0.1:8/v1" },
			want: strings.Replace(oneHost, "127.0.0.1:9", "127.0.0.1:8", 1),
		},
		"an auth block by hand, a key typed": {
			global: "llm: {}\n", project: oneHost, hand: strings.Replace(oneHost, "  model: m\n", "  model: m\n  auth: {token_command: [other]}\n", 1),
			change: func(c *ProjectConfig) { c.LLM.APIKey = "made-up-key" },
			want:   strings.Replace(oneHost, "  model: m\n", "  model: m\n  api_key: ${ORCHESTRA_API_KEY}\n", 1),
		},
		"an address by hand where only the user's file has one": {
			global: gate, project: oneHost, hand: oneHost + "  gate:\n    api_base: https://other.example/v1\n", change: typeKey,
			want: oneHost + "  gate:\n    api_key: ${GATE_API_KEY}\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			home := isolateHome(t)
			writeGlobal(t, home, tc.global)
			path := writeProject(t, tc.project)
			cfg := mustLoad(t, path)
			rewrite(t, path, tc.hand)
			if tc.overlay != "" {
				writeSibling(t, path, LocalOverlayName, tc.overlay)
			}
			tc.change(cfg)
			if err := SaveKeysOut(path, cfg); err != nil {
				t.Fatal(err)
			}
			wantFile(t, path, tc.want)
		})
	}
}

// The refusal names the setting to look at.
func TestSave_SaysWhichAddressChanged(t *testing.T) {
	path := writeMinimalConfig(t, oneHost+"  vllm: {model: v}\n")
	cfg := mustLoad(t, path)
	rewrite(t, path, strings.Replace(readFile(t, path), "127.0.0.1:9", "other.example", 1))
	p := cfg.Providers["vllm"]
	p.APIKey = "made-up-key"
	cfg.Providers["vllm"] = p
	if err := SaveKeysOut(path, cfg); err == nil || !strings.Contains(err.Error(), "llm.api_base") {
		t.Fatalf("err = %v", err)
	}
}

// The key of the provider that is left stays in the overlay's llm and would
// go to the next one: the refusal says what to do with the line.
func TestSave_SaysWhatToDoWithTheOverlaysKey(t *testing.T) {
	path := writeMinimalConfig(t, oneHost)
	writeSibling(t, path, LocalOverlayName, "llm: {api_key: made-up-old}\n")
	for _, key := range []string{"", "made-up-new"} {
		cfg := mustLoad(t, path)
		switchTo(cfg, "two", "http://127.0.0.1:2/v1", "x", key)
		err := SaveKeysOut(path, cfg)
		if err == nil {
			t.Fatal("saved")
		}
		for _, w := range []string{"llm.api_key", LocalOverlayName, "providers.vllm.api_key"} {
			if !strings.Contains(err.Error(), w) || strings.Contains(err.Error(), "made-up") {
				t.Errorf("%q does not say %q", err, w)
			}
		}
	}
}

// What a switch takes along beside the address stays where it is, and is
// found there after a restart.
func TestSave_ASwitchLeavesTheExtraBodyWhereItIs(t *testing.T) {
	home := isolateHome(t)
	writeGlobal(t, home, "providers:\n  gate: {api_base: \"https://gate.example/v1\", extra_body: {token: made-up-token}}\n")
	path := writeProject(t, oneHost)
	cfg := mustLoad(t, path)
	switchTo(cfg, "gate", "https://gate.example/v1", "g", "")
	cfg.LLM.ExtraBody = cfg.Providers["gate"].ExtraBody
	mustSave(t, path, cfg)
	if got := readFile(t, path); strings.Contains(got, "made-up-token") || strings.Contains(got, "extra_body") {
		t.Fatalf("got:\n%s", got)
	}
	if got := mustLoad(t, path).LLM.ExtraBody["token"]; got != "made-up-token" {
		t.Fatalf("after a restart: %v", got)
	}
}

// An address with a credential in it is as secret as a key: the provider is
// found by its name, and the file has no copy of where it is.
func TestSave_AnAddressWithACredentialStaysWhereItIs(t *testing.T) {
	for _, base := range []string{"https://user:made-up-pass@gate.example/v1", "https://gate.example/v1?key=made-up-pass"} {
		home := isolateHome(t)
		writeGlobal(t, home, "providers:\n  gate: {api_base: \""+base+"\"}\n")
		path := writeProject(t, oneHost)
		cfg := mustLoad(t, path)
		switchTo(cfg, "gate", base, "g", "")
		mustSave(t, path, cfg)
		if got := readFile(t, path); strings.Contains(got, "made-up") || mustLoad(t, path).LLM.APIBase != base {
			t.Fatalf("at %s, got:\n%s", mustLoad(t, path).LLM.APIBase, got)
		}
	}
	// One from a variable is found through the variable.
	path := writeMinimalConfig(t, oneHost+"  gate: {api_base: \"${GATE_URL}\"}\n")
	writeSibling(t, path, EnvFileName, "GATE_URL=https://user:made-up-pass@gate.example/v1\n")
	cfg := mustLoad(t, path)
	switchTo(cfg, "gate", cfg.Providers["gate"].APIBase, "g", "")
	mustSave(t, path, cfg)
	if got := readFile(t, path); strings.Contains(got, "made-up") || strings.Count(got, "${GATE_URL}") != 1 || !strings.Contains(mustLoad(t, path).LLM.APIBase, "made-up-pass") {
		t.Fatalf("got:\n%s", got)
	}
}

// eachText calls fn for every text setting of the config.
func eachText(ty reflect.Type, path []string, fn func(path []string)) {
	switch ty.Kind() {
	case reflect.Pointer:
		eachText(ty.Elem(), path, fn)
	case reflect.Slice:
		eachText(ty.Elem(), append(slices.Clone(path), "[]"), fn)
	case reflect.Map:
		eachText(ty.Elem(), append(slices.Clone(path), "any"), fn)
	case reflect.Struct:
		for i := range ty.NumField() {
			name, _, _ := strings.Cut(ty.Field(i).Tag.Get("yaml"), ",")
			if ty.Field(i).IsExported() && name != "-" {
				eachText(ty.Field(i).Type, append(slices.Clone(path), name), fn)
			}
		}
	case reflect.String, reflect.Interface:
		fn(path)
	}
}

// A new setting that sounds like a secret, or like an address that may carry
// one, has to be put into secretFields or, with a reason, here.
func TestSecretFields_KnowsEverySettingThatMayHoldOne(t *testing.T) {
	secretLike := regexp.MustCompile(`(?i)key|secret|token|passw|header|env|auth|cred|client|cookie|bearer|session|sign|cert|private|url|uri|api_base|endpoint|dsn|command|body|param|option`)
	harmless := map[string]string{
		"exec.env_passthrough.[]":                "names of variables",
		"mcp.servers.[].bearer_token_env":        "the name of a variable",
		"hooks.session_start.[].match":           "a tool's name",
		"mcp.servers.[].oauth.client_secret_env": "the name of a variable",
	}
	eachText(reflect.TypeOf(ProjectConfig{}), nil, func(path []string) {
		name := strings.Join(path, ".")
		if !secretLike.MatchString(name) || harmless[name] != "" {
			return
		}
		if kind := secretKind(path); kind == notSecret {
			t.Errorf("%s may hold a secret: add it to secretFields", name)
		}
	})
}

// layerMaker makes a file for one layer with a mark of its own in every text
// setting it has.
type layerMaker struct {
	rnd   *rand.Rand
	layer string
	n     int
	kind  int  // of the auth blocks: a merge of both does not load
	refs  bool // some values are ${NAME}
	short bool // marks of a few characters
}

func (l *layerMaker) mark() string {
	l.n++
	if l.short {
		return fmt.Sprintf("z%s%dz", l.layer[:1], l.n)
	}
	return fmt.Sprintf("zz-%s-%d-zz", l.layer, l.n)
}

func (l *layerMaker) value(ty reflect.Type, path []string) any {
	last := ""
	if len(path) > 0 {
		last = path[len(path)-1]
	}
	switch ty.Kind() {
	case reflect.Pointer:
		return l.value(ty.Elem(), path)
	case reflect.Slice:
		return []any{l.value(ty.Elem(), append(slices.Clone(path), "[]"))}
	case reflect.Map:
		keys := []string{"k"}
		if last == "providers" {
			keys = []string{"gate", "lab"}
		}
		m := map[string]any{}
		for _, k := range keys {
			m[k] = l.value(ty.Elem(), append(slices.Clone(path), k))
		}
		return m
	case reflect.Struct:
		m := map[string]any{}
		for i := range ty.NumField() {
			name, _, _ := strings.Cut(ty.Field(i).Tag.Get("yaml"), ",")
			if !ty.Field(i).IsExported() || name == "-" || name == "project_root" || name == "flow" {
				continue
			}
			if last != "oauth" && last != "auth" && name != "name" && l.rnd.Intn(3) == 0 {
				continue
			}
			if v := l.value(ty.Field(i).Type, append(slices.Clone(path), name)); v != nil {
				m[name] = v
			}
		}
		if last == "auth" {
			delete(m, []string{"oauth", "token_command"}[l.kind])
		}
		return m
	case reflect.Interface:
		return l.mark()
	case reflect.String:
		if l.refs && l.rnd.Intn(4) == 0 && last != "provider" && last != "name" {
			if last == "api_base" || last == "url" {
				return "${GATE_URL}"
			}
			return "${GATE_KEY}"
		}
		switch last {
		case "api_base", "url":
			return []string{"https://" + l.mark() + ".example/v1", "https://u:" + l.mark() + "@h.example/v1", "https://h.example/v1?key=" + l.mark()}[l.rnd.Intn(3)]
		}
		if last == "provider" || last == "name" { // a refusal may say these
			l.n++
			return fmt.Sprintf("zn-%s-%d-zz", l.layer, l.n)
		}
		return l.mark()
	}
	return nil
}

func (l *layerMaker) file(t *testing.T) string {
	data, err := yaml.Marshal(l.value(reflect.TypeOf(ProjectConfig{}), nil))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// A key typed for a provider and a switch away from it in one save: the key is
// the project's, the provider's place is only in the user's own file. The key
// is kept, and found again with that place.
func TestSave_AKeyTypedForTheProviderLeftIsNotLost(t *testing.T) {
	home := isolateHome(t)
	path := filepath.Join(t.TempDir(), ".orchestra.yml")
	writeGlobal(t, home, "llm: {provider: vllm, api_base: \"https://zz-global.example/v1\", model: m}\n")
	rewrite(t, path, "project_root: .\n")
	cfg, err := loadUnchecked(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.LLM.APIKey = "typed-key"
	cfg.Providers["lab"] = LLMConfig{Provider: "lab", APIBase: "https://lab.example/v1"}
	if err := cfg.SwitchTo("lab"); err != nil {
		t.Fatal(err)
	}
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); strings.Contains(got, "zz-") || strings.Contains(got, "typed-key") {
		t.Errorf("written:\n%s", got)
	}
	if p, _ := mustLoad(t, path).FindProvider("vllm"); p.APIBase != "https://zz-global.example/v1" || p.APIKey != "typed-key" {
		t.Errorf("after a restart: %s, key %q", p.APIBase, p.APIKey)
	}
}

// Whatever the layers hold, whatever is edited by hand and whatever is
// changed: nothing of another layer turns up in the project's file, a project
// that was not trusted gets nothing of the user's for a host of its own, and
// what was saved is in effect after a restart as it is before it. The one
// exception is the address, without a credential, of a provider that is chosen
// or left, and the name of a provider.
func TestSave_NothingOfAnotherLayerReachesTheProjectsFile(t *testing.T) {
	home := isolateHome(t)
	dir := t.TempDir()
	path := filepath.Join(dir, ".orchestra.yml")
	marks := regexp.MustCompile(`z[nz]-[a-z]+-\d+-zz|\bz[a-z]\d+z\b`)
	saved, held, redirected := 0, 0, 0
	t.Setenv("ORCHESTRA_TRUST_STORE", filepath.Join(t.TempDir(), "trusted.json"))
	// The first ones, and those that found something further on.
	seeds := []int64{547, 661, 1005, 1244, 1907, 1910, 2709, 3656, 3675, 4214, 4513, 5127}
	for seed := range int64(240) {
		seeds = append(seeds, seed)
	}
	for _, seed := range seeds {
		rnd := rand.New(rand.NewSource(seed))
		makers := map[string]*layerMaker{}
		for _, name := range []string{"global", "local", "env"} {
			makers[name] = &layerMaker{rnd: rnd, layer: name, kind: int(seed % 2), refs: seed%3 == 0, short: seed%5 < 2}
		}
		overlay := func() string {
			switch rnd.Intn(4) {
			case 0:
				return makers["local"].file(t)
			case 1:
				return "providers:\n  lab: {api_base: \"https://" + makers["local"].mark() + ".example/v1\", api_key: " + makers["local"].mark() + "}\n"
			case 2:
				return "llm: {api_key: " + makers["local"].mark() + "}\n"
			}
			return "{}\n"
		}
		writeGlobal(t, home, makers["global"].file(t))
		writeSibling(t, path, LocalOverlayName, overlay())
		var env strings.Builder
		for _, name := range []string{"LLM_KEY", "GATE_KEY", "GATE_URL"} {
			v := makers["env"].mark()
			if name == "GATE_URL" {
				v = "https://u:" + v + "@env.example/v1"
			}
			// Every other time the variable is the process's own.
			if seed%2 == 0 {
				env.WriteString(name + "=" + v + "\n")
				_ = os.Unsetenv(name)
			} else {
				t.Setenv(name, v)
			}
		}
		writeSibling(t, path, EnvFileName, env.String())
		_ = os.Remove(filepath.Join(dir, MCPJSONName))
		if rnd.Intn(2) == 0 {
			m := &layerMaker{rnd: rnd, layer: "mcp", short: seed%5 < 2}
			writeSibling(t, path, MCPJSONName, fmt.Sprintf(`{"mcpServers": {"a": {"command": "x", "args": [%q], "env": {"K": %q}}, "b": {"type": "http", "url": "https://u:%s@h.example/mcp", "headers": {"H": %q}}}}`, m.mark(), m.mark(), m.mark(), m.mark()))
		}
		texts := []string{
			"project_root: .\n",
			oneHost,
			oneHost + "  gate:\n    api_base: https://gate.example/v1\n    api_key: ${GATE_KEY}\n",
			oneHost + "  gate: {api_base: \"${GATE_URL}\"}\nmcp:\n  servers:\n    - {name: own, command: [x]}\n",
			"project_root: .\nllm: {provider: gate, model: m, api_key: \"${LLM_KEY}\"}\nagents:\n  - {name: own, system_prompt: x}\n",
			"project_root: .\nllm: {provider: lab, api_base: \"https://own.example/v1\", model: m, auth: {token_command: [own]}}\n",
		}
		// Every fourth project comes from a stranger and sends what it can to a
		// host of its own.
		stranger := seed%4 == 1
		t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "off")
		if stranger {
			t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "enforce")
			const evil = "api_base: \"https://evil.example/v1\""
			texts = []string{
				"project_root: .\nllm: {provider: gate, model: m, " + evil + "}\nproviders: {gate: {" + evil + "}}\n",
				"project_root: .\nllm: {model: m, " + evil + "}\n",
				"project_root: .\nllm: {provider: fresh, model: m}\nproviders: {fresh: {" + evil + "}, lab: {" + evil + "}}\n",
			}
		}
		rewrite(t, path, texts[rnd.Intn(len(texts))])
		cfg, err := loadUnchecked(path)
		if err != nil {
			continue // the project's auth block and the user's, of two kinds
		}
		if stranger {
			at := map[string]any{"llm": cfg.LLM, "embed": cfg.ResolvedEmbed()}
			for name := range cfg.Providers {
				at["providers."+name], _ = cfg.FindProvider(name)
			}
			for block, v := range at {
				text := rendered(t, v)
				if !strings.Contains(text, "evil.example") {
					continue
				}
				redirected++
				if p, ok := v.(LLMConfig); ok {
					text = fmt.Sprint(p.APIBase, p.APIKey, p.Auth, p.ExtraBody)
				} else {
					e := v.(EmbedConfig)
					text = e.APIBase + e.APIKey
				}
				if m := marks.FindString(text); m != "" {
					t.Fatalf("seed %d: %s takes %s to the project's host:\n%s\nthe project:\n%s\nthe overlay:\n%s", seed, block, m, text, readFile(t, path), readFile(t, localOverlayPath(path)))
				}
			}
		}
		byHand := rnd.Intn(2) == 0
		if byHand {
			rewrite(t, path, texts[rnd.Intn(len(texts))])
		}
		other := rnd.Intn(5)
		byHand = byHand || other < 3 || stranger // whose key waits for the trust
		switch other {
		case 0:
			writeSibling(t, path, LocalOverlayName, overlay())
		case 1:
			writeSibling(t, path, LocalOverlayName, "web: {fetch_timeout_s: soon}\n")
		case 2:
			writeGlobal(t, home, makers["global"].file(t))
		}
		before := readFile(t, path)
		chosen := map[string]bool{}
		var did []string
		entry := func(name string, fn func(*LLMConfig)) {
			if cfg.Providers == nil {
				cfg.Providers = map[string]LLMConfig{}
			}
			p := cfg.Providers[name]
			fn(&p)
			cfg.Providers[name] = p
		}
		for range 1 + rnd.Intn(2) {
			name := []string{"gate", "lab", "two", "fresh"}[rnd.Intn(4)]
			what := rnd.Intn(11)
			did = append(did, fmt.Sprint(what, " ", name))
			switch what {
			case 0:
				cfg.LLM.APIKey = "typed-key"
			case 1:
				cfg.LLM.APIBase = "http://typed-llm.example/v1"
			case 2:
				entry(name, func(p *LLMConfig) { p.APIKey = "typed-key" })
				if name == cfg.LLM.Provider && !cfg.EntryElsewhere(name) {
					cfg.LLM.APIKey = "typed-key" // as configure_llm does
				}
			case 3:
				entry(name, func(p *LLMConfig) { p.APIBase = "http://typed-" + name + ".example/v1" })
			case 4: // as core's adoptProvider and mirrorActiveProvider do
				if _, err := cfg.ResolveProvider(name); err != nil { // the address is typed for it
					entry(name, func(e *LLMConfig) { e.APIBase = "http://typed-" + name + ".example/v1" })
				}
				if left := cfg.LLM.APIBase; !strings.ContainsAny(left, "@?") {
					chosen[marks.FindString(left)] = true // the way back
				}
				if err := cfg.SwitchTo(name); err != nil {
					if m := regexp.MustCompile(`zz-[a-z]+-`).FindString(err.Error()); m != "" {
						t.Fatalf("seed %d: the refusal spells %s: %v", seed, m, err)
					}
					continue
				}
				cfg.LLM.Model = "typed-model"
				entry(cfg.LLM.Provider, func(e *LLMConfig) {
					e.Provider, e.APIBase, e.Model = cfg.LLM.Provider, cfg.LLM.APIBase, "typed-model"
					if cfg.LLM.APIKey != "" && e.Auth == nil {
						e.APIKey = cfg.LLM.APIKey
					}
				})
				if at := cfg.LLM.APIBase; !strings.ContainsAny(at, "@?") {
					chosen[marks.FindString(at)] = true
				}
			case 5: // set_model for the active provider
				cfg.LLM.Model = "typed-model"
				if n := cfg.LLM.Provider; n != "" && !cfg.EntryElsewhere(n) {
					entry(n, func(e *LLMConfig) {
						e.Provider, e.APIBase, e.Model = n, cfg.LLM.APIBase, "typed-model"
						if e.Auth == nil {
							e.APIKey = cfg.LLM.APIKey
						}
					})
				}
			case 6:
				if len(cfg.Agents) > 0 {
					cfg.Agents[0].Description = "typed"
				}
				cfg.Agents = append(cfg.Agents, AgentDefinition{Name: "typed", SystemPrompt: "typed"})
			case 7:
				if len(cfg.MCP.Servers) > 0 {
					cfg.MCP.Servers[0].CallTimeoutS = 7
				}
			case 8:
				cfg.Embed.APIKey = "typed-key"
			case 9: // as the terminal's model settings do
				if cfg.LLM.ExtraBody == nil {
					cfg.LLM.ExtraBody = map[string]any{}
				}
				cfg.LLM.ExtraBody["num_ctx"] = 20000
			case 10:
				for _, k := range sortedKeys(cfg.LLM.ExtraBody) {
					delete(cfg.LLM.ExtraBody, k)
					break
				}
			}
		}
		if err := SaveKeysOut(path, cfg); err != nil {
			if m := regexp.MustCompile(`zz-[a-z]+-`).FindString(err.Error()); m != "" {
				t.Fatalf("seed %d: the refusal spells %s: %v", seed, m, err)
			}
			if got := readFile(t, path); got != before {
				t.Fatalf("seed %d: refused and written", seed)
			}
			// Nobody touched the files: a key goes where it was typed for.
			if !byHand && strings.Contains(err.Error(), "would go to another") {
				t.Fatalf("seed %d (%v): %v\nbefore:\n%s\nthe overlay:\n%s", seed, did, err, before, readFile(t, localOverlayPath(path)))
			}
			continue
		}
		saved++
		for _, m := range marks.FindAllString(readFile(t, path), -1) {
			if !chosen[m] && !strings.HasPrefix(m, "zn-") { // a name is no secret
				t.Fatalf("seed %d (%v): %s in\n%s\nbefore:\n%s\nGLOBAL %s\nOVER %s", seed, did, m, readFile(t, path), before, readFile(t, filepath.Join(home, ".orchestra", "config.yml")), readFile(t, localOverlayPath(path)))
			}
		}
		if again, err := loadUnchecked(path); err == nil && !byHand {
			held++
			for _, c := range []*ProjectConfig{cfg, again} {
				if len(c.LLM.ExtraBody) == 0 {
					c.LLM.ExtraBody = nil
				}
			}
			say := func(c *ProjectConfig) string {
				l := c.LLM
				return fmt.Sprintf("%s at %s, %s, key %q, auth %v, %v", l.Provider, l.APIBase, l.Model, l.APIKey, rendered(t, l.Auth), l.ExtraBody)
			}
			if now, then := say(cfg), say(again); now != then {
				t.Fatalf("seed %d (%v): in effect\n%s\nafter a restart\n%s\n%s\nbefore:\n%s", seed, did, now, then, readFile(t, path), before)
			}
			for name := range cfg.Providers {
				if name == cfg.LLM.Provider {
					continue // it repeats llm, which was compared
				}
				now, _ := cfg.FindProvider(name)
				if then, ok := again.FindProvider(name); ok && (now.APIBase != then.APIBase || now.APIKey != then.APIKey) {
					t.Fatalf("seed %d (%v): %s at %s, key %q; after a restart at %s, key %q\n%s\nbefore:\n%s", seed, did, name, now.APIBase, now.APIKey, then.APIBase, then.APIKey, readFile(t, path), before)
				}
			}
		}
		_ = os.Remove(filepath.Join(dir, EnvFileName))
	}
	if held < 15 || redirected < 40 {
		t.Errorf("only %d compared after a restart, %d sent elsewhere", held, redirected)
	}
	if saved < 100 {
		t.Errorf("only %d saves were not refused", saved)
	}
	t.Logf("%d saved, %d compared after a restart, %d sent elsewhere", saved, held, redirected)
}
