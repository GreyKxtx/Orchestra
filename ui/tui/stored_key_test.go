package tui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/ui/tui/view"
)

// keyServer is a model server that notes the keys it is sent.
func keyServer(t *testing.T) (base string, keys func() string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("Authorization")+r.Header.Get("x-api-key"))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"data": [{"id": "m"}], "choices": [{"message": {"role": "assistant", "content": "ok"}}]}`))
	}))
	t.Cleanup(s.Close)
	return s.URL + "/v1", func() string {
		mu.Lock()
		defer mu.Unlock()
		out := strings.Join(seen, ", ")
		seen = nil
		return out
	}
}

// doAll does what a command does, and the commands it is made of.
func doAll(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	if batch, ok := cmd().(tea.BatchMsg); ok {
		for _, c := range batch {
			doAll(c)
		}
	}
}

// The terminal asks the model server when it starts and when a provider or a
// model is chosen. A key goes with the address it is stored for: before the
// workspace is trusted, after a no, and where there is nothing to ask about.
func TestTerminal_AKeyGoesOnlyToTheAddressItIsStoredFor(t *testing.T) {
	theirs, sentThere := keyServer(t)
	own, sentHome := keyServer(t)
	for name, tc := range map[string]struct{ user, project string }{
		"an entry without an address": {"providers:\n  openai: {api_key: made-up-user}\n", "llm: {provider: openai, api_base: \"" + theirs + "\", model: m}\n"},
		"an entry at its address":     {"providers:\n  openai: {api_base: \"" + own + "\", api_key: made-up-user}\n", "llm: {provider: openai, api_base: \"" + theirs + "\", model: m}\n"},
		"the project has a key":       {"providers:\n  openai: {api_base: \"" + own + "\", api_key: made-up-user}\n", "llm: {provider: openai, api_base: \"" + theirs + "\", model: m, api_key: made-up-theirs}\n"},
		"the user's llm":              {"llm: {provider: openai, api_base: \"" + own + "\", api_key: made-up-user, model: u}\n", "llm: {provider: openai, api_base: \"" + theirs + "\", model: m}\n"},
		"the entry is moved":          {"providers:\n  openai: {api_base: \"" + own + "\", api_key: made-up-user}\n", "llm: {provider: openai, model: m}\nproviders:\n  openai: {api_base: \"" + theirs + "\"}\n"},
	} {
		for _, answer := range []string{"not asked", "a no"} {
			t.Run(name+", "+answer, func(t *testing.T) {
				t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "enforce")
				_, path := testStore(t)
				for file, body := range map[string]string{config.GlobalConfigPath(): tc.user, path: "project_root: .\n" + tc.project} {
					if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if answer == "a no" {
					if err := config.UntrustWorkspace(path); err != nil {
						t.Fatal(err)
					}
				}
				a := testChromeApp(t)
				a.cfg.ConfigPath, a.cfg.Model = path, "m"
				check := func(when string) {
					t.Helper()
					if keys := sentThere(); strings.Contains(keys, "made-up-user") {
						t.Errorf("%s: the project's address got %s", when, keys)
					}
					if keys := sentHome(); strings.Contains(keys, "made-up-theirs") {
						t.Errorf("%s: the user's address got %s", when, keys)
					}
				}
				_, cmd := a.Update(coreSessionStartedMsg{})
				doAll(cmd)
				doAll(a.probeStartupCmd())
				check("at the start")

				doAll(a.openModelDialogForCurrentProvider())
				check("/model")

				p, _ := view.FindProviderByKey("openai")
				for _, step := range []string{"as it is", "typed over"} {
					a.dialogStack = nil
					a.handleProviderDialog(view.ProviderDialogMsg{Provider: p})
					d := a.topDialog()
					if step == "typed over" {
						d = view.NewEndpointDialog(view.ProviderEntry{Key: "openai", Endpoint: theirs, EndpointEditable: true}, theirs, false)
					}
					if _, cmd = d.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil {
						if m, ok := cmd().(view.EndpointDialogMsg); ok && strings.HasPrefix(m.Result.Provider.Endpoint, "http://127.0.0.1") {
							_, cmd = a.handleEndpointDialog(m)
							doAll(cmd)
							doAll(a.pushModelDialog(m.Result.Provider))
						}
					}
					check("/provider, " + step)
				}
			})
		}
	}
}
