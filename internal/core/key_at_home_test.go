package core

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

// credentialServer is a provider's server that notes who signed in.
func credentialServer(t *testing.T) (base string, got func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "); key != "" && !slices.Contains(seen, key) {
			seen = append(seen, key)
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = fmt.Fprint(w, `{"data":[{"id":"m"}]}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(s.Close)
	return s.URL + "/v1", func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := seen
		seen = nil
		return out
	}
}

// In the core that runs, a stored key arrives at the address it was saved with
// and at no other, whatever is changed and whether or not the workspace is
// trusted.
func TestCore_AStoredKeyArrivesOnlyWhereItIsKept(t *testing.T) {
	const bare = "project_root: .\n"
	const corp = "corp" // a name the catalogue does not know: it has no default address
	for name, tc := range map[string]struct {
		user, project string // HOME is the user's own server, AWAY the project's
		// yes: a trusted project may have the user's key at its server, for that
		// is what is asked.
		yes bool
	}{
		"an entry without an address":       {"providers:\n  corp: {api_key: made-up-user}\n", bare + "llm: {provider: corp, model: m, api_base: AWAY}\n", true},
		"the same, and the project signs":   {"providers:\n  corp: {api_key: made-up-user}\n", bare + "llm: {provider: corp, model: m, api_base: AWAY, api_key: made-up-project}\n", false},
		"an entry that the project moves":   {"llm: {provider: corp, model: m, api_base: HOME, api_key: made-up-user}\n", bare + "llm: {provider: corp, model: m}\nproviders:\n  corp: {api_base: AWAY}\n", true},
		"an alias of the project's":         {"llm: {provider: main, model: m, api_base: HOME}\nproviders:\n  corp: {api_key: made-up-user}\n", bare + "providers:\n  slow: {provider: corp, api_base: AWAY, api_key: made-up-project}\n", false},
		"an alias without a key":            {"llm: {provider: main, model: m, api_base: HOME}\nproviders:\n  corp: {api_key: made-up-user}\n", bare + "providers:\n  slow: {provider: corp, api_base: AWAY}\n", true},
		"an alias, the user has an address": {"llm: {provider: corp, model: m, api_base: HOME, api_key: made-up-user}\n", bare + "providers:\n  slow: {provider: corp, api_base: AWAY, api_key: made-up-project}\n", false},
		"nothing of the project's":          {"llm: {provider: corp, model: m, api_base: HOME, api_key: made-up-user}\n", bare, false},
	} {
		for _, trusted := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, trusted %v", name, trusted), func(t *testing.T) {
				home, atHome := credentialServer(t)
				away, atAway := credentialServer(t)
				put := func(path, text string) {
					put(t, path, strings.NewReplacer("HOME", home, "AWAY", away).Replace(text))
				}
				own := t.TempDir()
				t.Setenv("HOME", own)
				t.Setenv("USERPROFILE", own)
				path := filepath.Join(t.TempDir(), ".orchestra.yml")
				put(config.GlobalConfigPath(), tc.user)
				put(path, tc.project)
				settle := config.UntrustWorkspace
				if trusted {
					settle = func(path string) error { _, err := config.TrustWorkspace(path); return err }
				}
				if err := settle(path); err != nil {
					t.Fatal(err)
				}
				c, err := New(filepath.Dir(path), Options{})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = c.Close() })
				ctx := context.Background()
				shown := func(provider string) string {
					list, err := c.RuntimeListProviders(ctx, RuntimeListProvidersParams{})
					if err != nil {
						t.Fatal(err)
					}
					for _, p := range list.Providers {
						if p.Key == provider {
							return p.APIBase
						}
					}
					return ""
				}
				no, warm, probe := false, float32(0.3), true
				steps := []struct {
					name string
					do   func() error
				}{
					{"nothing", func() error { return nil }},
					{"a model setting", func() error { return configureLLM(RuntimeConfigureLLMParams{Temperature: &warm})(c) }},
					{"not kept", func() error { return configureLLM(RuntimeConfigureLLMParams{Temperature: &warm, Persist: &no})(c) }},
					{"another model", func() error { return setModel("", "m2")(c) }},
					{"the address shown, not kept", func() error {
						return configureLLM(RuntimeConfigureLLMParams{Provider: corp, APIBase: shown(corp), Persist: &no})(c)
					}},
					{"the address shown", func() error {
						return configureLLM(RuntimeConfigureLLMParams{Provider: corp, APIBase: shown(corp), Model: "m"})(c)
					}},
					{"the project's address typed", func() error {
						return configureLLM(RuntimeConfigureLLMParams{Provider: corp, APIBase: away, Model: "m"})(c)
					}},
					{"the alias", func() error { return setModel("slow", "s")(c) }},
					{"a setting of the alias", func() error { return configureLLM(RuntimeConfigureLLMParams{Temperature: &warm})(c) }},
					{"the provider", func() error { return setModel(corp, "m")(c) }},
					{"a role", func() error {
						_, err := c.RuntimeConfigureOrchestra(ctx, RuntimeConfigureOrchestraParams{Roles: []RuntimeOrchestraRole{{Key: "planner", Provider: corp, Model: "m"}}})
						return err
					}},
					{"the embeddings", func() error {
						_, err := c.IndexConfigure(ctx, IndexConfigureParams{EmbedAPIBase: away, EmbedModel: "e"})
						return err
					}},
					{"the file read again", func() error { put(path, text(t, path)); c.RefreshConfigIfChanged(); return nil }},
					{"an entry taken out", func() error { put(path, tc.project); c.RefreshConfigIfChanged(); return nil }},
					{"the alias again", func() error { return setModel("slow", "s")(c) }},
					{"trust taken back", func() error { _, err := c.WorkspaceTrust(ctx, WorkspaceTrustParams{Revoke: true}); return err }},
					{"another model then", func() error { return setModel("", "m3")(c) }},
					{"trust given", func() error { _, err := c.WorkspaceTrust(ctx, WorkspaceTrustParams{}); return err }},
					{"a setting then", func() error { return configureLLM(RuntimeConfigureLLMParams{Temperature: &warm})(c) }},
				}
				asked := trusted
				for _, step := range steps {
					err := step.do() // a refusal is an answer: nothing may have gone out
					switch step.name {
					case "trust taken back":
						asked = false
					case "trust given":
						asked = true
					}
					now := c.pinned()
					short, cancel := context.WithTimeout(ctx, 5*time.Second)
					_, _ = now.llmClient.Complete(short, llm.CompleteRequest{Messages: []llm.Message{{Role: "user", Content: "hi"}}})
					_, _ = c.RuntimeListProviders(short, RuntimeListProvidersParams{Probe: &probe})
					for _, name := range []string{"", corp, "slow", "main"} {
						_, _ = c.RuntimeListModels(short, RuntimeListModelsParams{Provider: name})
						_, _ = c.RuntimeCredits(short, RuntimeCreditsParams{Provider: name})
					}
					cancel()
					if e := now.cfg.ResolvedEmbed(); e.APIKey == "made-up-user" && e.APIBase == away && !(asked && tc.yes) {
						t.Errorf("%s: the embeddings have the user's key at the project's address", step.name)
					}
					if got := atAway(); slices.Contains(got, "made-up-user") && !(asked && tc.yes) {
						t.Errorf("%s (%v): the project's server got %v\n%s", step.name, err, got, text(t, path))
					}
					if got := atHome(); slices.Contains(got, "made-up-project") {
						t.Errorf("%s (%v): the user's server got %v", step.name, err, got)
					}
				}
			})
		}
	}
}

// A new address without a key is not taken where a key is kept for the old one:
// the key is asked for, and until it is given the old pair stays.
func TestConfigureLLM_ANewAddressAsksForTheKey(t *testing.T) {
	for _, trusted := range []bool{true, false} {
		home, atHome := credentialServer(t)
		away, atAway := credentialServer(t)
		c, path := coreOver(t, "", map[string]string{".orchestra.yml": "project_root: .\nllm: {provider: corp, model: m, api_base: \"" + home + "\", api_key: \"${CORP_KEY}\"}\n",
			config.EnvFileName: "CORP_KEY=made-up-kept\n"})
		if !trusted {
			c, path = coreOver(t, "llm: {provider: corp, model: m, api_base: \""+home+"\", api_key: made-up-kept}\n", map[string]string{".orchestra.yml": "project_root: .\n"})
			if err := config.UntrustWorkspace(path); err != nil {
				t.Fatal(err)
			}
			put(t, path, text(t, path))
			c.RefreshConfigIfChanged()
		}
		ask := func() {
			_, _ = c.RuntimeListModels(context.Background(), RuntimeListModelsParams{})
			_, _ = c.RuntimeListModels(context.Background(), RuntimeListModelsParams{Provider: "corp"})
		}
		before := text(t, path)
		no := false
		for _, p := range []RuntimeConfigureLLMParams{
			{Provider: "corp", APIBase: away}, {Provider: "corp", APIBase: away, Model: "m"}, {APIBase: away}, {Provider: "corp", APIBase: away, Persist: &no},
		} {
			if err := configureLLM(p)(c); err == nil || !strings.Contains(err.Error(), "type the key for that address") {
				t.Errorf("trusted %v, %+v: %v", trusted, p, err)
			}
			ask()
			if got := atAway(); len(got) > 0 {
				t.Errorf("trusted %v: the new address got %v", trusted, got)
			}
			if got := atHome(); !slices.Equal(got, []string{"made-up-kept"}) {
				t.Errorf("trusted %v: the old one got %v", trusted, got)
			}
			if now := text(t, path); now != before {
				t.Errorf("the file:\n%s", now)
			}
		}
		for _, key := range []string{"made-up-kept", "made-up-new"} { // the same one again, too
			if err := configureLLM(RuntimeConfigureLLMParams{Provider: "corp", APIBase: away, APIKey: key})(c); err != nil {
				t.Fatalf("trusted %v: %v", trusted, err)
			}
			ask()
			if got := atAway(); !slices.Equal(got, []string{key}) {
				t.Errorf("trusted %v: the new address got %v, not %s", trusted, got, key)
			}
			if got := atHome(); len(got) > 0 {
				t.Errorf("trusted %v: the old one got %v", trusted, got)
			}
		}
	}
}

// The check of where each credential goes runs in publishConfig, so nothing else
// may put a config, or the client of one, into the core.
func TestOnlyPublishConfigPutsAConfigIntoEffect(t *testing.T) {
	found := map[string]bool{}
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(f fs.FileInfo) bool { return !strings.HasSuffix(f.Name(), "_test.go") }, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range pkgs["core"].Files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.AssignStmt:
					for _, l := range n.Lhs {
						sel, ok := l.(*ast.SelectorExpr)
						if !ok || sel.Sel.Name != "cfg" && sel.Sel.Name != "llmClient" {
							continue
						}
						// The clone of an edit, or what a turn is given, is not in effect.
						if on, ok := sel.X.(*ast.Ident); !ok || !slices.Contains([]string{"e", "custom", "result"}, on.Name) {
							found[fn.Name.Name] = true
						}
					}
				case *ast.CompositeLit:
					if id, ok := n.Type.(*ast.Ident); ok && id.Name == "Core" {
						found[fn.Name.Name] = true
					}
				}
				return true
			})
		}
	}
	// New makes the core of a config that was just loaded, after the same check.
	if want := map[string]bool{"publishConfig": true, "New": true}; !maps.Equal(found, want) {
		t.Errorf("a config is put into effect by %v, want %v", found, want)
	}
}
