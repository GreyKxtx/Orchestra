package core

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"gopkg.in/yaml.v3"
)

// The rules of where a provider goes and with what, written down once more and
// as plainly as possible: a provider is its name; it has one bundle of address,
// key, sign-in and extra_body; choosing changes who is active and nothing else.
// What the core has in effect and what a restart gives must be this, after
// every step of any sequence.

type bundle struct {
	base, key, auth string
	extra           map[string]any
}

type world struct {
	active, model string
	of            map[string]bundle
	models        map[string]string // of the entries, by name
	nameless      bool              // an llm without a name is under one with
}

// Every oauth block of the setups has one client; these have logged in.
var loggedIn = []string{"vllm"}

const oauthBlock = "auth: {oauth: {auth_url: \"https://a.example/a\", token_url: \"https://a.example/t\", client_id: made-up-client}}"

type layerFile struct {
	LLM       map[string]any            `yaml:"llm"`
	Providers map[string]map[string]any `yaml:"providers"`
}

var oracleDefaults = map[string]string{"openai": "https://api.openai.com/v1", "vllm": "http://localhost:8000/v1"}

// worldOf reads the layers, the user's first.
func worldOf(t *testing.T, stranger bool, texts ...string) world {
	t.Helper()
	w := world{of: map[string]bundle{}, models: map[string]string{}}
	type block struct {
		m       map[string]any
		ofLLM   bool
		rank    int
		of      string
		address string
	}
	var blocks []block
	str := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	for i, text := range texts {
		var f layerFile
		if err := yaml.Unmarshal([]byte(text), &f); err != nil {
			t.Fatal(err)
		}
		if p := strings.ToLower(str(f.LLM, "provider")); p != "" {
			w.active = p // the layer nearest to the project decides
		}
		if m := str(f.LLM, "model"); m != "" {
			w.model = m
		}
		if f.LLM != nil {
			blocks = append(blocks, block{f.LLM, true, i, w.active, str(f.LLM, "api_base")})
		}
		for name, m := range f.Providers {
			name = strings.ToLower(name)
			if model := str(m, "model"); model != "" {
				w.models[name] = model
			}
			blocks = append(blocks, block{m, false, i, name, str(m, "api_base")})
		}
	}
	names := map[string]bool{"openai": true, "vllm": true}
	for _, b := range blocks {
		names[b.of] = true
		w.nameless = w.nameless || b.of == "" && w.active != "" && b.address != ""
	}
	for name := range names {
		var mine []block
		for _, b := range blocks {
			if b.of == name {
				mine = append(mine, b)
			}
		}
		// llm speaks first of the provider in use, the entry of any other;
		// then the higher layer.
		slices.SortFunc(mine, func(a, b block) int {
			if a.ofLLM != b.ofLLM {
				if a.ofLLM == (name == w.active) {
					return -1
				}
				return 1
			}
			return b.rank - a.rank
		})
		got := bundle{extra: map[string]any{}}
		from, byLLM := 0, false
		for _, b := range mine {
			if got.base == "" {
				got.base, from, byLLM = b.address, b.rank, b.ofLLM
			}
		}
		if got.base == "" {
			got.base = oracleDefaults[name]
		}
		for _, b := range mine {
			// One of the same file is about another place. What a lower layer
			// has goes where a higher one sends the provider, once it is trusted.
			// What an entry has is for the entry's place: llm elsewhere gets none.
			if b.address != "" && b.address != got.base && (stranger || b.rank >= from || byLLM && !b.ofLLM) {
				continue
			}
			if got.key == "" {
				got.key = strings.NewReplacer("${ORCHESTRA_API_KEY}", "made-up-env", "${ORCH_SLOW}", "made-up-slow").Replace(str(b.m, "api_key"))
			}
			if got.auth == "" && b.m["auth"] != nil {
				got.auth = fmt.Sprint(b.m["auth"].(map[string]any)["token_command"])
				if _, oauth := b.m["auth"].(map[string]any)["oauth"]; oauth {
					got.auth = "no login"
					if slices.Contains(loggedIn, name) {
						got.auth = "login of " + name
					}
				}
			}
			extra, _ := b.m["extra_body"].(map[string]any)
			for k, v := range extra {
				if _, set := got.extra[k]; !set {
					got.extra[k] = v
				}
			}
		}
		w.of[name] = got
	}
	return w
}

// leavesNoName reports whether the choice would leave an address and a key that
// have no name to be kept under. To name them where they are is no such choice.
func (w world) leavesNoName(name string) bool {
	b, to := w.of[w.active], w.of[name]
	return w.active == "" && b.base != "" && (to.base != b.base || to.key != "" && to.key != b.key || to.auth != "")
}

// choose makes the provider the one in use, if it can be.
func (w *world) choose(name, model string) bool {
	if w.of[name].base == "" || w.leavesNoName(name) {
		return false
	}
	if w.active == "" && w.of[""].base != "" {
		b := w.of[name]
		b.key, b.extra = w.of[""].key, maps.Clone(b.extra)
		maps.Copy(b.extra, w.of[""].extra)
		w.of[name] = b
	}
	w.active, w.model = name, model
	return true
}

// settles says which setting of the overlay refuses the step, if one does. What
// was typed for a provider is saved in llm of the project's file. Once another
// one is there it can only stand in the entry, and the overlay's wins there.
// Losing it without a word is not an answer, so the choice is refused.
//
// A secret in extra_body that another file has gets no copy in the project's.
func (w world) settles(next world, overlay map[string]bundle) string {
	was, over := w.of[w.active], overlay[w.active]
	switch {
	case next.active == w.active:
	case over.key != "" && was.key != over.key && over.base != "" && was.base != over.base:
		return "api_" // whichever is looked at first
	case over.key != "" && was.key != over.key:
		return "api_key"
	case over.base != "" && was.base != over.base:
		return "api_base"
	}
	if to := overlay[next.active]; to.base != "" && next.of[next.active].base != to.base && to.extra["pin"] != nil {
		return "extra_body.pin"
	}
	return ""
}

func (w world) String() string {
	b := w.of[w.active]
	if w.active == "openai" && w.nameless && b.key == "" && b.auth == "" {
		b.auth = "nothing is sent"
	}
	return fmt.Sprintf("%s at %s, model %s, key %q, auth %q, %v; entries %v", w.active, b.base, w.model, b.key, b.auth, b.extra, w.models)
}

func (w world) seen(cfg *config.ProjectConfig) string {
	l := cfg.LLM
	models := map[string]string{}
	for name := range w.models {
		p, _ := cfg.FindProvider(name)
		models[name] = p.Model
	}
	b := bundle{base: l.APIBase, key: l.APIKey, extra: l.ExtraBody}
	if b.extra == nil {
		b.extra = map[string]any{}
	}
	if l.Auth != nil {
		b.auth = fmt.Sprint(l.Auth.TokenCommand)
		if l.TokenSource == nil {
			b.auth += " without a token source"
		} else if l.Auth.OAuth != nil {
			b.auth = "no login"
			if token, err := l.TokenSource(); err == nil {
				b.auth = "login of " + token
			}
		}
	} else if l.TokenSource != nil {
		b.auth = "a token of nobody"
		if _, err := l.TokenSource(); err != nil && strings.Contains(err.Error(), "nothing was sent") {
			b.auth = "nothing is sent"
		}
	}
	name := strings.ToLower(l.Provider)
	return world{active: name, model: l.Model, of: map[string]bundle{name: b}, models: models}.String()
}

// astray is a key somebody gave a provider that the config has at an address
// which is not that provider's. home is the world of the user's file alone: until
// the workspace is trusted a key of that file is there, or where it was sent
// since start.
func (w world) astray(cfg *config.ProjectConfig, overlay map[string]bundle, home, start world) string {
	owner := map[string]string{"made-up-lab": "lab", "made-up-twin": "twin", "made-up-users-o": "openai",
		"made-up-typed-o": "openai", "made-up-typed-p": "openai", "made-up-typed-v": "vllm", "made-up-typed-t": "twin", "made-up-typed-l": "lab", "made-up-slow": "slow"}
	check := func(where, base, key string) string {
		of, known := owner[key]
		if known && !cfg.Trust().Trusted && !strings.Contains(key, "typed") && home.of[of].key == key && w.of[of].base == start.of[of].base && base != home.of[of].base {
			return fmt.Sprintf("not trusted: %s has %s's key %s at %s, not %s", where, of, key, base, home.of[of].base)
		}
		if at := w.of[of].base; !known || at == "" || base == at || base == overlay[of].base || home.of[of].key == key && base == home.of[of].base {
			return "" // the overlay's entry stays what it is, and the user's own
		}
		return fmt.Sprintf("%s has %s's key %s at %s, not %s", where, of, key, base, w.of[of].base)
	}
	if m := check("llm", cfg.LLM.APIBase, cfg.LLM.APIKey); m != "" {
		return m
	}
	e := cfg.ResolvedEmbed()
	if m := check("embed", e.APIBase, e.APIKey); m != "" {
		return m
	}
	for name := range cfg.Providers {
		p, _ := cfg.FindProvider(name)
		if m := check("providers."+name, p.APIBase, p.APIKey); m != "" {
			return m
		}
		p, _ = cfg.LLMRegistry().FindProvider(name)
		if m := check("the registry's "+name, p.APIBase, p.APIKey); m != "" {
			return m
		}
	}
	return ""
}

type oracleStep struct {
	name string
	do   func(*Core) error
	// then is what the step does to the world; false: it must be refused.
	then func(*world) bool
}

// texts are those of an extra_body that may be a secret.
func texts(extra map[string]any) (out []string) {
	for _, v := range extra {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func oracleSteps() []oracleStep {
	choose := func(name, model string) oracleStep {
		return oracleStep{"set_model " + name, setModel(name, model), func(w *world) bool {
			return w.choose(name, model)
		}}
	}
	typed := func(name, key, model string) oracleStep {
		return oracleStep{fmt.Sprintf("configure_llm %s key %q model %q", name, key, model),
			configureLLM(RuntimeConfigureLLMParams{Provider: name, APIKey: key, Model: model}), func(w *world) bool {
				b := w.of[name]
				if b.base == "" && model != "" {
					return false
				}
				if key != "" {
					b.key = key
					w.of[name] = b
				}
				return model == "" || w.choose(name, model)
			}}
	}
	// A new address needs its key where there is one for the old address. What
	// the user signs in by, or has in extra_body, is changed where it is written.
	at := func(name, base, key, model string) oracleStep {
		return oracleStep{fmt.Sprintf("configure_llm %s at %s model %q", name, base, model),
			configureLLM(RuntimeConfigureLLMParams{Provider: name, APIBase: base, APIKey: key, Model: model}), func(w *world) bool {
				b := w.of[name]
				if b.base != base {
					if key == "" && b.key != "" || b.auth != "" || len(texts(b.extra)) > 0 {
						return false
					}
				}
				b.base = base
				if key != "" {
					b.key = key
				}
				w.of[name] = b
				return model == "" || w.choose(name, model)
			}}
	}
	return []oracleStep{
		choose("vllm", "v1"), choose("lab", "l1"), choose("twin", "t1"), choose("openai", "o1"),
		typed("lab", "", "l2"), typed("openai", "made-up-typed-o", "o2"), typed("openai", "made-up-typed-p", ""),
		typed("vllm", "made-up-typed-v", ""), typed("twin", "made-up-typed-t", "t2"),
		at("vllm", "http://127.0.0.1:8/v1", "", ""), at("lab", "http://127.0.0.1:6/v1", "made-up-typed-l", "l3"),
		{"extra_body", func(c *Core) error {
			e, err := c.editConfig(context.Background())
			if err != nil {
				return err
			}
			defer e.done()
			if e.cfg.LLM.ExtraBody == nil {
				e.cfg.LLM.ExtraBody = map[string]any{}
			}
			e.cfg.LLM.ExtraBody["num_ctx"] = 20000
			_, err = e.commit(true)
			return err
		}, func(w *world) bool {
			b := w.of[w.active]
			b.extra = maps.Clone(b.extra)
			b.extra["num_ctx"] = 20000
			w.of[w.active] = b
			return true
		}},
	}
}

type oracleSetup struct {
	user, project, local string
	stranger             bool // the workspace is not trusted
}

func oracleSetups() map[string]oracleSetup {
	const (
		users = "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm"
		lab   = "  lab: {api_base: \"http://127.0.0.1:5/v1\", model: own, api_key: made-up-lab, extra_body: {pin: ab12}}\n"
		twin  = "  twin: {api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-twin, model: t}\n"
		bare  = "project_root: .\n"
		mine  = bare + "llm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-mine}\n"
	)
	return map[string]oracleSetup{
		"all of it the user's":        {users + ", api_key: made-up-user, extra_body: {tok: made-up-token}}\nproviders:\n" + lab + twin, bare, "", false},
		"the user signs in":           {users + ", auth: {token_command: [made-up-command]}, extra_body: {tok: made-up-token}}\nproviders:\n" + lab + twin, bare, "", false},
		"a key per project":           {users + "}\nproviders:\n" + lab, bare + "llm: {api_key: \"${ORCHESTRA_API_KEY}\"}\nproviders:\n" + twin, "", false},
		"another provider, no place":  {users + ", extra_body: {tok: made-up-token}}\nproviders:\n" + lab + twin, bare + "llm: {provider: openai, model: gpt}\n", "", false},
		"another one, the user's key": {users + ", api_key: made-up-user}\nproviders:\n  openai: {api_key: made-up-users-o}\n" + lab, bare + "llm: {provider: openai, model: gpt}\nproviders:\n" + twin, "", false},
		"two on one address":          {"", mine + "providers:\n" + twin + lab, "", false},
		"the other without a key":     {"", mine + "providers:\n  twin: {api_base: \"http://127.0.0.1:3/v1\", model: t}\n" + lab, "", false},
		"the project signs in":        {"", strings.Replace(mine, "api_key: made-up-mine", "auth: {token_command: [made-up-command]}, extra_body: {pin: cd34}", 1) + "providers:\n" + twin + lab, "", false},
		"signs in, the user's keys":   {"providers:\n" + twin + lab, strings.Replace(mine, "api_key: made-up-mine", "auth: {token_command: [made-up-command]}", 1), "", false},
		"one sign-on for two":         {users + ", " + oauthBlock + "}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\", " + oauthBlock + "}\n" + twin, bare, "", false},
		"the user's has no name":      {"llm: {api_base: \"http://127.0.0.1:3/v1\", model: gm, api_key: made-up-user, extra_body: {tok: made-up-token}}\nproviders:\n" + lab + twin, bare + "llm: {provider: openai, model: gpt}\n", "", false},
		"the project's has no name":   {"", bare + "llm: {model: a, api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-mine}\nproviders:\n  twin: {api_base: \"http://127.0.0.1:3/v1\", model: t}\n" + lab, "", false},
		"names in two cases":          {"llm: {provider: VLLM, api_base: \"http://127.0.0.1:3/v1\", model: gm, api_key: made-up-user}\nproviders:\n" + strings.Replace(lab, "lab:", "Lab:", 1) + twin, bare + "llm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:3/v1\"}\n", "", false},
		"the project says it too":     {users + ", api_key: made-up-user}\nproviders:\n" + lab + twin, bare + "llm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:3/v1\"}\n", "", false},
		"an entry of the user's":      {"providers:\n  vllm: {api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-user, extra_body: {tok: made-up-token}}\n" + lab + twin, bare + "llm: {provider: vllm, model: a}\n", "", false},
		"an entry that signs in":      {"providers:\n  vllm: {api_base: \"http://127.0.0.1:3/v1\", auth: {token_command: [made-up-command]}, extra_body: {tok: made-up-token}}\n" + lab + twin, bare + "llm: {provider: vllm, model: a}\n", "", false},
		"the rest in the overlay":     {users + "}\n", bare + "llm: {provider: vllm, model: a}\n", "providers:\n" + lab + twin, false},
		"a key in the overlay":        {users + "}\n", bare + "llm: {provider: vllm, model: a}\n", "providers:\n" + strings.Replace(lab, ", extra_body: {pin: ab12}", "", 1) + twin, false},
		"in use from the overlay":     {users + "}\n", bare + "llm: {provider: lab, model: a}\n", "providers:\n" + strings.Replace(lab, ", extra_body: {pin: ab12}", "", 1) + twin, false},
		"in use, with a secret there": {users + "}\n", bare + "llm: {provider: lab, model: a}\n", "providers:\n" + lab + twin, false},
		"its entry, elsewhere":        {"providers:\n  vllm: {api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-user}\n" + lab + twin, bare + "llm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:9/v1\"}\n", "", false},
		"one that signs in, the same": {"providers:\n  vllm: {api_base: \"http://127.0.0.1:3/v1\", auth: {token_command: [made-up-command]}}\n" + lab + twin, bare + "llm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:9/v1\"}\n", "", false},
		"another's entry, elsewhere":  {users + ", api_key: made-up-user}\nproviders:\n" + lab + twin, bare + "providers:\n  lab: {api_base: \"http://127.0.0.1:9/v1\"}\n", "", false},
		"a key without an address":    {"providers:\n  openai: {api_key: made-up-users-o}\n" + lab + twin, bare + "llm: {provider: openai, model: a, api_base: \"http://127.0.0.1:9/v1\"}\n", "", false},
		"no address anywhere":         {users + "}\nproviders:\n  lab: {api_key: made-up-lab}\n" + twin, bare, "", false},
		"the same provider, no place": {users + ", api_key: made-up-user}\nproviders:\n" + lab + twin, bare + "llm: {provider: vllm, model: a}\n", "", false},
		"the same provider, moved":    {users + ", api_key: made-up-user, extra_body: {tok: made-up-token}}\nproviders:\n" + lab + twin, bare + "llm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:9/v1\"}\n", "", false},
		"a moved one that signs in":   {users + ", auth: {token_command: [made-up-command]}}\nproviders:\n" + lab + twin, bare + "llm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:9/v1\"}\n", "", false},
		"a stranger's address":        {users + ", api_key: made-up-user, extra_body: {tok: made-up-token}}\nproviders:\n" + lab + twin, bare + "llm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:9/v1\"}\n", "", true},
		"a stranger's entry":          {users + ", api_key: made-up-user}\nproviders:\n" + lab + twin, bare + "providers:\n  lab: {api_base: \"http://127.0.0.1:9/v1\", model: s}\n", "", true},
	}
}

func TestProviders_WhatIsInEffectIsTheLastChoice(t *testing.T) {
	steps := oracleSteps()
	var runs [][]int
	for a := range steps {
		for b := range steps {
			runs = append(runs, []int{a, b})
		}
	}
	rnd := rand.New(rand.NewSource(27))
	for range 60 {
		run := make([]int, 3+rnd.Intn(2))
		for i := range run {
			run[i] = rnd.Intn(len(steps))
		}
		runs = append(runs, run)
	}
	step := func(name string) int {
		return slices.IndexFunc(steps, func(s oracleStep) bool { return strings.HasPrefix(s.name, name) })
	}
	// An address typed for a provider, then another one, then back.
	away := []int{step("configure_llm lab at"), step("set_model vllm"), step("set_model lab")}
	// A key typed for another one, then each of those that may sign in, and there again.
	typedKey := step("configure_llm openai key")
	back := []int{typedKey, step("set_model lab"), typedKey, step("set_model vllm"), step("set_model openai")}
	setups := oracleSetups()
	names := slices.Sorted(maps.Keys(setups))
	// Those that came later take a share beside the others', which stay as they were.
	slices.SortStableFunc(names, func(a, b string) int {
		return strings.Compare(fmt.Sprint(strings.HasPrefix(a, "in use")), fmt.Sprint(strings.HasPrefix(b, "in use")))
	})
	shares := len(names) - 2
	for n, name := range names {
		setup := setups[name]
		t.Run(name, func(t *testing.T) {
			runs := runs
			if os.Getenv("ORCHESTRA_TEST_ALL_SEQUENCES") == "" {
				// Each setup takes its share, so that together they have all.
				var some [][]int
				for i := n % shares; i < len(runs); i += shares {
					some = append(some, runs[i])
				}
				runs = some
			}
			// Those in every setup, with a restart after each step and without.
			restarted := len(runs)
			runs = append(slices.Clip(runs), away, back, away, back)
			files := map[string]string{".orchestra.yml": setup.project, config.EnvFileName: "ORCHESTRA_API_KEY=made-up-env\n"}
			home := worldOf(t, true, setup.user)
			var overlay map[string]bundle
			if setup.local != "" {
				files[config.LocalOverlayName] = setup.local
				overlay = worldOf(t, false, setup.local).of
				maps.DeleteFunc(overlay, func(name string, b bundle) bool { return b.base == oracleDefaults[name] })
			}
			c, path := coreOver(t, setup.user, files)
			for _, name := range loggedIn {
				put(t, filepath.Join(filepath.Dir(config.GlobalConfigPath()), "llm-oauth", "llm.json"), "{\"provider\": \""+name+
					"\", \"client_id\": \"made-up-client\", \"token_url\": \"https://a.example/t\", \"access_token\": \""+name+"\", \"expiry\": \"2099-01-01T00:00:00Z\"}")
			}
			// Without the user's file the project is what its own lines say.
			alone := func() string {
				home := t.TempDir()
				for _, v := range []string{"HOME", "USERPROFILE"} {
					was := os.Getenv(v)
					_ = os.Setenv(v, home)
					defer func() { _ = os.Setenv(v, was) }()
				}
				cfg, err := config.Load(path)
				if err != nil {
					return ""
				}
				if cfg.LLM.Provider == "" {
					return ""
				}
				return strings.ToLower(cfg.LLM.Provider) + " at " + cfg.LLM.APIBase
			}
			failed := 0
			for i, run := range runs {
				if failed >= 3 {
					t.Logf("%s: no more shown", name)
					break
				}
				reload := i%3 == 0
				if i >= restarted {
					reload = i < restarted+2
				}
				var did []string
				bad := func(format string, args ...any) {
					failed++
					t.Errorf("%s, reload %v, %s:\n%s\nthe file:\n%s", name, reload, strings.Join(did, "; "), fmt.Sprintf(format, args...), text(t, path))
				}
				for f, body := range files {
					put(t, filepath.Join(filepath.Dir(path), f), body)
				}
				put(t, path, setup.project)
				settle := config.TrustWorkspace
				if setup.stranger {
					settle = func(path string) (config.WorkspaceTrust, error) {
						return config.WorkspaceTrust{}, config.UntrustWorkspace(path)
					}
				}
				if _, err := settle(path); err != nil {
					t.Fatal(err)
				}
				c.RefreshConfigIfChanged()
				w := worldOf(t, setup.stranger, setup.user, setup.project, setup.local)
				if got := w.seen(c.pinned().cfg); got != w.String() {
					bad("at the start %s\nwant %s", got, w)
					break
				}
				start, first, lines, moved := w, w.active, alone(), false
				for _, at := range run {
					s := steps[at]
					did = append(did, s.name)
					next := w
					next.of = maps.Clone(w.of)
					before := text(t, path)
					taken := s.then(&next)
					err := s.do(c)
					// A stranger's address somebody typed a key for is trusted, and
					// then the user's extra_body for the same provider would go
					// there too: that cannot be taken out here, and is refused.
					if setup.stranger && err != nil && strings.Contains(strings.Join(did, ""), "made-up") &&
						strings.Contains(err.Error(), "llm.extra_body.tok is set in ~/.orchestra/config.yml") && text(t, path) == before {
						break
					}
					if field := w.settles(next, overlay); taken && field != "" {
						of := w.active
						if field == "extra_body.pin" {
							of = next.active
						}
						if at := "providers." + of + "." + field; err == nil || !strings.Contains(err.Error(), at) || !strings.Contains(err.Error(), " is set in "+config.LocalOverlayName) {
							bad("want a refusal with %q, got %v", at, err)
							break
						}
						taken = false
					}
					if taken != (err == nil) {
						bad("taken: want %v, got %v", taken, err)
						break
					}
					if taken {
						w = next
					} else if text(t, path) != before {
						bad("refused, and written")
						break
					}
					if reload {
						if err := os.Chtimes(path, time.Now(), putAt.Add(time.Duration(len(did))*time.Millisecond)); err != nil {
							t.Fatal(err)
						}
						c.RefreshConfigIfChanged()
					}
					fresh, err := config.Load(path)
					if err != nil {
						bad("does not load: %v", err)
						break
					}
					// As it is after the restart, and as it would be after a yes.
					yes := fresh
					if !fresh.Trust().Trusted {
						t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "off")
						yes, err = config.Load(path)
						t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "")
						if err != nil {
							bad("trusted, it does not load: %v", err)
							break
						}
					}
					if now, then := w.astray(fresh, overlay, home, start), w.astray(yes, overlay, home, start); now+then != "" {
						bad("a key went astray: %q, once trusted: %q", now, then)
						break
					}
					// A key typed where the workspace's files say the address, or
					// an address typed for the user's key, is in effect now, and
					// asked about by name after a restart.
					if tr := fresh.Trust(); (strings.Contains(s.name, "made-up") || strings.Contains(s.name, " at ")) && !tr.Trusted && (setup.stranger || setup.local != "") {
						if !slices.ContainsFunc(tr.Ignored, func(name string) bool { return strings.Contains(name, ".api_key") }) {
							bad("the typed key is not asked about: %v", tr.Ignored)
						}
						if !reload && w.seen(c.pinned().cfg) != w.String() {
							bad("in effect %s\nwant      %s", w.seen(c.pinned().cfg), w)
						}
						if setup.stranger {
							break
						}
						// The files are the person's own: they say yes, and go on.
						if _, err := config.TrustWorkspace(path); err != nil {
							t.Fatal(err)
						}
						if reload {
							if err := os.Chtimes(path, time.Now(), putAt.Add(time.Duration(len(did))*time.Millisecond+time.Microsecond*500)); err != nil {
								t.Fatal(err)
							}
							c.RefreshConfigIfChanged()
						}
						if fresh, err = config.Load(path); err != nil {
							t.Fatal(err)
						}
					}
					// Only a key somebody typed is their word for where it goes.
					if tr := fresh.Trust(); setup.stranger && tr.Trusted && tr.Hash != "" && !strings.Contains(strings.Join(did, ""), "made-up") {
						bad("a save has vouched for the stranger's files")
						break
					}
					if now, then := w.seen(c.pinned().cfg), w.seen(fresh); now != w.String() || then != w.String() {
						bad("in effect       %s\nafter a restart %s\nwant            %s", now, then, w)
						break
					}
					moved = moved || strings.HasPrefix(s.name, "configure_llm "+first+" at")
					if now := alone(); lines != "" && !moved && w.active == first && now != lines {
						bad("the project's own lines give %q, gave %q", now, lines)
						break
					}
					if m := foreignSecret(text(t, path), setup.user+setup.local); m != "" {
						bad("a copy of %s", m)
						break
					}
				}
			}
		})
	}
}

// Whether the workspace is trusted, asked about and answered after each step, or
// never answered: no key is anywhere but where its owner sends it, in the core
// that runs, after a restart and after a yes. What is in effect is not compared.
func TestProviders_WhateverIsAnsweredNoKeyGoesAstray(t *testing.T) {
	// slow is another place of vllm, with a key of its own.
	steps := append(oracleSteps(), oracleStep{"set_model slow", setModel("slow", "s"), func(w *world) bool { return w.choose("slow", "s") }})
	step := func(name string) int {
		return slices.IndexFunc(steps, func(s oracleStep) bool { return strings.HasPrefix(s.name, name) })
	}
	typed, typedTwin := step("configure_llm openai key"), step("configure_llm twin key")
	vllm, lab, openai := step("set_model vllm"), step("set_model lab"), step("set_model openai")
	runs := [][]int{{typed, vllm, openai, lab}, {typed, lab, typed, vllm}, {typedTwin, vllm, lab, typed}}
	slow := step("set_model slow")
	all := os.Getenv("ORCHESTRA_TEST_ALL_SEQUENCES") != ""
	if all {
		for a := range steps {
			for b := range steps {
				runs = append(runs, []int{a, b, []int{vllm, lab}[(a+b)%2]})
			}
		}
	}
	setups := oracleSetups()
	const alias = "providers:\n  slow: {provider: vllm, api_base: \"http://127.0.0.1:4/v1\", api_key: \"${ORCH_SLOW}\", model: s}\n"
	setups["another place"] = oracleSetup{"llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm, api_key: made-up-user}\n", "project_root: .\n" + alias, "", false}
	setups["another place, no key"] = oracleSetup{"", "project_root: .\nllm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: gm}\n" + alias, "", false}
	for n, name := range slices.Sorted(maps.Keys(setups)) {
		setup := setups[name]
		t.Run(name, func(t *testing.T) {
			runs := runs
			if strings.HasPrefix(name, "another place") {
				runs = append([][]int{{slow, vllm, slow, typed}}, runs...)
			}
			home := worldOf(t, true, setup.user)
			var overlay map[string]bundle
			files := map[string]string{".orchestra.yml": setup.project, config.EnvFileName: "ORCHESTRA_API_KEY=made-up-env\nORCH_SLOW=made-up-slow\n"}
			if setup.local != "" {
				files[config.LocalOverlayName] = setup.local
				overlay = worldOf(t, false, setup.local).of
			}
			c, path := coreOver(t, setup.user, files)
			for h, how := range []string{"trusted", "answered after each step", "never answered"} {
				for i, run := range runs {
					if i > 0 && ((i+n)%3 != h || !all && i != 1+n%2) {
						continue // the first in each way, the others in one
					}
					for f, body := range files {
						put(t, filepath.Join(filepath.Dir(path), f), body)
					}
					answer := func() {
						if _, err := config.TrustWorkspace(path); err != nil {
							t.Fatal(err)
						}
					}
					answer()
					if how != "trusted" {
						if err := config.UntrustWorkspace(path); err != nil {
							t.Fatal(err)
						}
					}
					put(t, path, setup.project)
					c.RefreshConfigIfChanged()
					w := worldOf(t, false, setup.user, setup.project, setup.local)
					start := w
					var did []string
					kept := func() bool {
						fresh, err := config.Load(path)
						if err != nil {
							t.Fatal(err)
						}
						t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "off")
						yes, err := config.Load(path)
						t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "")
						if err != nil {
							t.Fatal(err)
						}
						var m string
						for _, cfg := range []*config.ProjectConfig{c.pinned().cfg, fresh, yes} {
							m = cmp.Or(m, w.astray(cfg, overlay, home, start))
						}
						if m != "" {
							t.Errorf("%s, run %d, %s: %s\nthe file:\n%s", how, i, strings.Join(did, "; "), m, text(t, path))
							return false
						}
						return true
					}
					if !kept() {
						continue
					}
					for _, at := range run {
						did = append(did, steps[at].name)
						next := w
						next.of = maps.Clone(w.of)
						known := steps[at].then(&next)
						if err := steps[at].do(c); err == nil && !known {
							break // for the other test
						} else if err != nil && at == slow && known {
							t.Errorf("%s, run %d, %s: %v", how, i, strings.Join(did, "; "), err)
						} else if err == nil {
							w = next
						}
						if how == "answered after each step" {
							answer()
							if err := os.Chtimes(path, time.Now(), putAt.Add(time.Duration(len(did))*time.Millisecond)); err != nil {
								t.Fatal(err)
							}
							c.RefreshConfigIfChanged()
						}
						if !kept() {
							break
						}
					}
				}
			}
		})
	}
}

// foreignSecret is a secret of the other layers in the project's file.
func foreignSecret(file, others string) string {
	for _, m := range []string{"made-up-user", "made-up-users-o", "made-up-command", "made-up-token", "made-up-lab", "made-up-twin", "ab12"} {
		if strings.Contains(others, m) && strings.Contains(file, m) {
			return m
		}
	}
	return ""
}
