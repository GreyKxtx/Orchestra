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

// An address with a credential in it is as secret as a key.
func TestSave_AnAddressWithACredentialStaysWhereItIs(t *testing.T) {
	for _, base := range []string{"https://user:made-up-pass@gate.example/v1", "https://gate.example/v1?key=made-up-pass"} {
		home := isolateHome(t)
		writeGlobal(t, home, "providers:\n  gate: {api_base: \""+base+"\"}\n")
		path := writeProject(t, oneHost)
		cfg := mustLoad(t, path)
		switchTo(cfg, "gate", base, "g", "")
		if err := Save(path, cfg); err == nil || !strings.Contains(err.Error(), "llm.api_base") || strings.Contains(err.Error(), "made-up") {
			t.Fatalf("err = %v", err)
		}
		wantFile(t, path, oneHost)
	}
	// One from a variable goes on as the variable.
	path := writeMinimalConfig(t, oneHost+"  gate: {api_base: \"${GATE_URL}\"}\n")
	writeSibling(t, path, EnvFileName, "GATE_URL=https://user:made-up-pass@gate.example/v1\n")
	cfg := mustLoad(t, path)
	switchTo(cfg, "gate", cfg.Providers["gate"].APIBase, "g", "")
	mustSave(t, path, cfg)
	if got := readFile(t, path); strings.Contains(got, "made-up") || strings.Count(got, "${GATE_URL}") != 2 {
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
}

func (l *layerMaker) mark() string { l.n++; return fmt.Sprintf("zz-%s-%d-zz", l.layer, l.n) }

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
			return strings.Replace(l.mark(), "zz-", "zn-", 1)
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

// A key typed for a provider and a switch away from it in one save: the
// provider's place is only in the user's own file, so the key is not lost in
// silence and the place is not copied.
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
	cfg.KeepLeftProvider()
	cfg.LLM.Provider, cfg.LLM.APIBase, cfg.LLM.APIKey = "lab", "https://lab.example/v1", ""
	err = SaveKeysOut(path, cfg)
	if err == nil || !strings.Contains(err.Error(), "providers.vllm") || strings.Contains(err.Error(), "zz-") {
		t.Errorf("err = %v", err)
	}
	if got := readFile(t, path); got != "project_root: .\n" {
		t.Errorf("written:\n%s", got)
	}
}

// Whatever the layers hold, whatever is edited by hand and whatever is
// changed: nothing of another layer turns up in the project's file. The one
// exception is what a person chooses: the address of a provider, without a
// credential, and the name of the provider an address is typed for.
func TestSave_NothingOfAnotherLayerReachesTheProjectsFile(t *testing.T) {
	home := isolateHome(t)
	dir := t.TempDir()
	path := filepath.Join(dir, ".orchestra.yml")
	marks := regexp.MustCompile(`z[nz]-[a-z]+-\d+-zz`)
	saved := 0
	// The last two are seeds that once failed.
	for seed := range 252 {
		seed := []int64{int64(seed), 254, 547}[max(0, seed-249)]
		rnd := rand.New(rand.NewSource(seed))
		makers := map[string]*layerMaker{}
		for _, name := range []string{"global", "local", "env"} {
			makers[name] = &layerMaker{rnd: rnd, layer: name, kind: int(seed % 2), refs: seed%3 == 0}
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
			m := &layerMaker{rnd: rnd, layer: "mcp"}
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
		rewrite(t, path, texts[rnd.Intn(len(texts))])
		cfg, err := loadUnchecked(path)
		if err != nil {
			continue // the project's auth block and the user's, of two kinds
		}
		if rnd.Intn(2) == 0 {
			rewrite(t, path, texts[rnd.Intn(len(texts))])
		}
		switch rnd.Intn(5) {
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
			what := rnd.Intn(9)
			did = append(did, fmt.Sprint(what, " ", name))
			switch what {
			case 0:
				cfg.LLM.APIKey = "typed-key"
			case 1:
				cfg.LLM.APIBase = "http://typed.example/v1"
				chosen[cfg.LLM.Provider] = true // the name the address is typed for
			case 2:
				entry(name, func(p *LLMConfig) { p.APIKey = "typed-key" })
			case 3:
				entry(name, func(p *LLMConfig) { p.APIBase = "http://typed.example/v1" })
			case 4: // as core's adoptProvider and mirrorActiveProvider do
				p, _ := cfg.FindProvider(name)
				if p.APIBase == "" {
					p.APIBase = "http://typed.example/v1"
				}
				if AnotherService(cfg.LLM, p) {
					cfg.KeepLeftProvider()
				}
				cfg.LLM.Provider, cfg.LLM.APIBase, cfg.LLM.Model = name, p.APIBase, "typed-model"
				cfg.LLM.APIKey, cfg.LLM.Auth, cfg.LLM.ExtraBody = p.APIKey, p.Auth, p.ExtraBody
				entry(name, func(e *LLMConfig) {
					e.Provider, e.APIBase, e.APIKey, e.Model = name, p.APIBase, p.APIKey, "typed-model"
				})
				if !strings.ContainsAny(p.APIBase, "@?") {
					chosen[marks.FindString(p.APIBase)] = true
				}
			case 5: // set_model for the active provider
				cfg.LLM.Model = "typed-model"
				if n := cfg.LLM.Provider; n != "" {
					entry(n, func(e *LLMConfig) {
						e.Provider, e.APIBase, e.APIKey, e.Model = n, cfg.LLM.APIBase, cfg.LLM.APIKey, "typed-model"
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
			}
		}
		if err := SaveKeysOut(path, cfg); err != nil {
			if m := regexp.MustCompile(`zz-[a-z]+-`).FindString(err.Error()); m != "" {
				t.Fatalf("seed %d: the refusal spells %s: %v", seed, m, err)
			}
			if got := readFile(t, path); got != before {
				t.Fatalf("seed %d: refused and written", seed)
			}
			continue
		}
		saved++
		for _, m := range marks.FindAllString(readFile(t, path), -1) {
			if !chosen[m] {
				t.Fatalf("seed %d (%v): %s in\n%s\nbefore:\n%s", seed, did, m, readFile(t, path), before)
			}
		}
		_ = os.Remove(filepath.Join(dir, EnvFileName))
	}
	if saved < 100 {
		t.Errorf("only %d saves were not refused", saved)
	}
	t.Logf("%d saved", saved)
}
