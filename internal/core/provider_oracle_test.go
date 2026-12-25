package core

import (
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
}

type layerFile struct {
	LLM       map[string]any            `yaml:"llm"`
	Providers map[string]map[string]any `yaml:"providers"`
}

var oracleDefaults = map[string]string{"openai": "https://api.openai.com/v1", "vllm": "http://localhost:8000/v1"}

// worldOf reads the layers, the user's first.
func worldOf(t *testing.T, stranger bool, texts ...string) world {
	t.Helper()
	w := world{of: map[string]bundle{}}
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
		if p := str(f.LLM, "provider"); p != "" {
			w.active = p // the layer nearest to the project decides
		}
		if m := str(f.LLM, "model"); m != "" {
			w.model = m
		}
		if f.LLM != nil {
			blocks = append(blocks, block{f.LLM, true, i, w.active, str(f.LLM, "api_base")})
		}
		for name, m := range f.Providers {
			blocks = append(blocks, block{m, false, i, name, str(m, "api_base")})
		}
	}
	names := map[string]bool{"openai": true}
	for _, b := range blocks {
		names[b.of] = true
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
		from := 0
		for _, b := range mine {
			if got.base == "" {
				got.base, from = b.address, b.rank
			}
		}
		if got.base == "" {
			got.base = oracleDefaults[name]
		}
		for _, b := range mine {
			// One of the same file is about another place. What a lower layer
			// has goes where a higher one sends the provider, once it is trusted.
			if b.address != "" && b.address != got.base && (stranger || b.rank >= from) {
				continue
			}
			if got.key == "" {
				got.key = strings.NewReplacer("${ORCHESTRA_API_KEY}", "made-up-env").Replace(str(b.m, "api_key"))
			}
			if got.auth == "" && b.m["auth"] != nil {
				got.auth = fmt.Sprint(b.m["auth"].(map[string]any)["token_command"])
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

func (w world) String() string {
	b := w.of[w.active]
	return fmt.Sprintf("%s at %s, model %s, key %q, auth %q, %v", w.active, b.base, w.model, b.key, b.auth, b.extra)
}

func seen(cfg *config.ProjectConfig) string {
	l := cfg.LLM
	b := bundle{base: l.APIBase, key: l.APIKey, extra: l.ExtraBody}
	if b.extra == nil {
		b.extra = map[string]any{}
	}
	if l.Auth != nil {
		b.auth = fmt.Sprint(l.Auth.TokenCommand)
		if l.TokenSource == nil {
			b.auth += " without a token source"
		}
	}
	return world{l.Provider, l.Model, map[string]bundle{l.Provider: b}}.String()
}

type oracleStep struct {
	name string
	do   func(*Core) error
	// then is what the step does to the world; false: it must be refused.
	then func(*world) bool
}

func oracleSteps() []oracleStep {
	choose := func(name, model string) oracleStep {
		return oracleStep{"set_model " + name, setModel(name, model), func(w *world) bool {
			if w.of[name].base == "" {
				return false
			}
			w.active, w.model = name, model
			return true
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
				if model != "" {
					w.active, w.model = name, model
				}
				return true
			}}
	}
	at := func(name, base, model string) oracleStep {
		return oracleStep{fmt.Sprintf("configure_llm %s at %s model %q", name, base, model),
			configureLLM(RuntimeConfigureLLMParams{Provider: name, APIBase: base, Model: model}), func(w *world) bool {
				b := w.of[name]
				b.base = base
				w.of[name] = b
				if model != "" {
					w.active, w.model = name, model
				}
				return true
			}}
	}
	return []oracleStep{
		choose("vllm", "v1"), choose("lab", "l1"), choose("twin", "t1"), choose("openai", "o1"),
		typed("lab", "", "l2"), typed("openai", "made-up-typed-o", "o2"), typed("openai", "made-up-typed-p", ""),
		typed("vllm", "made-up-typed-v", ""), typed("twin", "made-up-typed-t", "t2"),
		at("vllm", "http://127.0.0.1:8/v1", ""), at("lab", "http://127.0.0.1:6/v1", "l3"),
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
		lab   = "  lab: {api_base: \"http://127.0.0.1:5/v1\", api_key: made-up-lab, extra_body: {pin: ab12}}\n"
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
		"an entry of the user's":      {"providers:\n  vllm: {api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-user, extra_body: {tok: made-up-token}}\n" + lab + twin, bare + "llm: {provider: vllm, model: a}\n", "", false},
		"an entry that signs in":      {"providers:\n  vllm: {api_base: \"http://127.0.0.1:3/v1\", auth: {token_command: [made-up-command]}, extra_body: {tok: made-up-token}}\n" + lab + twin, bare + "llm: {provider: vllm, model: a}\n", "", false},
		"the rest in the overlay":     {users + "}\n", bare + "llm: {provider: vllm, model: a}\n", "providers:\n" + lab + twin, false},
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
	setups := oracleSetups()
	for n, name := range slices.Sorted(maps.Keys(setups)) {
		setup := setups[name]
		t.Run(name, func(t *testing.T) {
			runs := runs
			if os.Getenv("ORCHESTRA_TEST_ALL_SEQUENCES") == "" {
				// Each setup takes its share, so that together they have all.
				var some [][]int
				for i := n; i < len(runs); i += len(setups) {
					some = append(some, runs[i])
				}
				runs = some
			}
			files := map[string]string{".orchestra.yml": setup.project, config.EnvFileName: "ORCHESTRA_API_KEY=made-up-env\n"}
			if setup.local != "" {
				files[config.LocalOverlayName] = setup.local
			}
			c, path := coreOver(t, setup.user, files)
			failed := 0
			for i, run := range runs {
				if failed >= 3 {
					t.Logf("%s: no more shown", name)
					break
				}
				reload := i%3 == 0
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
				if got := seen(c.pinned().cfg); got != w.String() {
					bad("at the start %s\nwant %s", got, w)
					break
				}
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
					// The overlay has twin's key. One typed over it is llm's while
					// twin is in use, and has no place once it is left.
					if setup.local != "" && w.active == "twin" && next.active != "twin" && w.of["twin"].key == "made-up-typed-t" && !strings.HasPrefix(s.name, "configure_llm lab at") {
						if err == nil || !strings.Contains(err.Error(), "providers.twin.api_key is set in "+config.LocalOverlayName) {
							bad("the overlay hides the typed key, and nobody says so: %v", err)
							break
						}
						taken = false
					}
					// It has lab's address too, and that one cannot be changed here.
					if setup.local != "" && strings.HasPrefix(s.name, "configure_llm lab at") {
						if err == nil || !strings.Contains(err.Error(), "providers.lab.api_base is set in "+config.LocalOverlayName) {
							bad("the overlay has another address, and nobody says so: %v", err)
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
					// A key typed where the workspace's files say the address, or
					// an address typed for the user's key, is in effect now, and
					// asked about by name after a restart.
					if tr := fresh.Trust(); (strings.Contains(s.name, "made-up") || strings.Contains(s.name, " at ")) && !tr.Trusted && (setup.stranger || setup.local != "") {
						if !slices.ContainsFunc(tr.Ignored, func(name string) bool { return strings.Contains(name, ".api_key") }) {
							bad("the typed key is not asked about: %v", tr.Ignored)
						}
						if !reload && seen(c.pinned().cfg) != w.String() {
							bad("in effect %s\nwant      %s", seen(c.pinned().cfg), w)
						}
						break
					}
					// Only a key somebody typed is their word for where it goes.
					if tr := fresh.Trust(); setup.stranger && tr.Trusted && tr.Hash != "" && !strings.Contains(strings.Join(did, ""), "made-up") {
						bad("a save has vouched for the stranger's files")
						break
					}
					if now, then := seen(c.pinned().cfg), seen(fresh); now != w.String() || then != w.String() {
						bad("in effect       %s\nafter a restart %s\nwant            %s", now, then, w)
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

// foreignSecret is a secret of the other layers in the project's file.
func foreignSecret(file, others string) string {
	for _, m := range []string{"made-up-user", "made-up-users-o", "made-up-command", "made-up-token", "made-up-lab", "made-up-twin", "ab12"} {
		if strings.Contains(others, m) && strings.Contains(file, m) {
			return m
		}
	}
	return ""
}
