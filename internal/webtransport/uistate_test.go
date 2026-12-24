package webtransport

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/projects"
	"github.com/orchestra/orchestra/internal/uistate"
	"github.com/orchestra/orchestra/protocol/jsonrpc"
)

var unknownID = "sha256:" + strings.Repeat("0", 64)

func startUIStateServer(t *testing.T, opts Options) string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	opts.Token = "secret"
	opts.NewHandler = func() (jsonrpc.Handler, func(*jsonrpc.Server)) { return nil, nil }
	base, stop, err := Serve(ctx, opts)
	if err != nil {
		t.Fatalf("Serve: %v", err)
	}
	t.Cleanup(func() { _ = stop() })
	return base
}

func tempUIState(t *testing.T) *uistate.Store {
	t.Helper()
	return uistate.Open(filepath.Join(t.TempDir(), "ui.json"))
}

// ask makes an authenticated request; a header set to "" is removed.
func ask(t *testing.T, method, url, body string, headers ...string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer secret")
	for i := 0; i+1 < len(headers); i += 2 {
		if headers[i+1] == "" {
			req.Header.Del(headers[i])
		} else {
			req.Header.Set(headers[i], headers[i+1])
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, string(b)
}

func wantAnswer(t *testing.T, resp *http.Response, body string, status int, want string) {
	t.Helper()
	if resp.StatusCode != status || strings.TrimSpace(body) != want {
		t.Fatalf("answer = %d %s, want %d %s", resp.StatusCode, body, status, want)
	}
}

func wantErrorCode(t *testing.T, resp *http.Response, body string, status int, code string) {
	t.Helper()
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal([]byte(body), &e)
	if resp.StatusCode != status || e.Error != code {
		t.Fatalf("answer = %d %s, want %d %q", resp.StatusCode, body, status, code)
	}
}

const scriptPrefix = "window.ORCH_UI_STATE = "

func TestUIState_AValueWrittenToOneServerIsServedByAnotherOnAnotherPort(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	first := startUIStateServer(t, Options{UIState: uistate.Open(path)})
	second := startUIStateServer(t, Options{UIState: uistate.Open(path)})
	if first == second {
		t.Fatal("both servers on one address")
	}

	resp, body := ask(t, http.MethodGet, first+"/api/ui-state?scope=app", "")
	wantAnswer(t, resp, body, http.StatusOK, `{}`)

	resp, body = ask(t, http.MethodPatch, first+"/api/ui-state?scope=app", `{"theme":"dark","scale":125}`)
	wantAnswer(t, resp, body, http.StatusOK, `{"scale":125,"theme":"dark"}`)
	resp, body = ask(t, http.MethodPatch, second+"/api/ui-state?scope=app", `{"scale":null,"lang":"ru"}`)
	wantAnswer(t, resp, body, http.StatusOK, `{"lang":"ru","theme":"dark"}`)

	resp, body = ask(t, http.MethodGet, first+"/api/ui-state?scope=app", "")
	wantAnswer(t, resp, body, http.StatusOK, `{"lang":"ru","theme":"dark"}`)
	if got := resp.Header.Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	resp, body = ask(t, http.MethodGet, second+"/ui-state.js", "")
	wantAnswer(t, resp, body, http.StatusOK, scriptPrefix+`{"lang":"ru","theme":"dark"};`)
}

// Every route: who may not ask it.
func TestUIState_OnlyThisServersOwnPageMayAsk(t *testing.T) {
	base := startUIStateServer(t, Options{UIState: tempUIState(t)})
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/api/ui-state?scope=app", ""},
		{http.MethodPatch, "/api/ui-state?scope=app", `{"theme":"dark"}`},
		{http.MethodGet, "/ui-state.js", ""},
	}
	refused := map[string]struct {
		status  int
		headers []string
	}{
		"no token":                    {http.StatusUnauthorized, []string{"Authorization", ""}},
		"foreign origin":              {http.StatusForbidden, []string{"Origin", "http://127.0.0.1:1"}},
		"a neighbouring port's fetch": {http.StatusForbidden, []string{"Sec-Fetch-Site", "same-site"}},
		"another site":                {http.StatusForbidden, []string{"Sec-Fetch-Site", "cross-site"}},
	}
	for _, rt := range routes {
		for name, c := range refused {
			resp, body := ask(t, rt.method, base+rt.path, rt.body, c.headers...)
			if resp.StatusCode != c.status {
				t.Errorf("%s %s, %s: %d %s, want %d", rt.method, rt.path, name, resp.StatusCode, body, c.status)
			}
		}
	}
	resp, body := ask(t, http.MethodGet, base+"/api/ui-state?scope=app", "")
	wantAnswer(t, resp, body, http.StatusOK, `{}`)

	for _, rt := range routes {
		for _, headers := range [][]string{
			nil,
			{"Sec-Fetch-Site", "same-origin"},
			{"Sec-Fetch-Site", "none"},
			{"Origin", base},
			{"Authorization", "", "Cookie", cookieName + "=secret"},
		} {
			resp, body := ask(t, rt.method, base+rt.path, rt.body, headers...)
			if resp.StatusCode != http.StatusOK {
				t.Errorf("%s %s with %v: %d %s", rt.method, rt.path, headers, resp.StatusCode, body)
			}
		}
	}
}

// The check is these routes' alone.
func TestUIState_OtherRoutesDoNotReadSecFetchSite(t *testing.T) {
	base, _ := startRegistryServer(t, nil)
	resp, body := ask(t, http.MethodGet, base+"/api/projects", "", "Sec-Fetch-Site", "same-site")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/projects = %d %s", resp.StatusCode, body)
	}
}

func TestUIState_Refusals(t *testing.T) {
	store := tempUIState(t)
	base := startUIStateServer(t, Options{UIState: store})
	api := base + "/api/ui-state"
	big := `{"a":"` + strings.Repeat("x", uistate.MaxSize) + `"}`

	for _, c := range []struct {
		method, url, body string
		status            int
		code              string
	}{
		{http.MethodGet, api, "", http.StatusBadRequest, "bad_scope"},
		{http.MethodGet, api + "?scope=../x", "", http.StatusBadRequest, "bad_scope"},
		{http.MethodPatch, api + "?scope=../x", `{"a":1}`, http.StatusBadRequest, "bad_scope"},
		{http.MethodGet, api + "?scope=" + unknownID, "", http.StatusNotFound, "unknown_project"},
		{http.MethodPatch, api + "?scope=" + unknownID, `{"a":1}`, http.StatusNotFound, "unknown_project"},
		{http.MethodPatch, api + "?scope=app", `[1]`, http.StatusBadRequest, "bad_patch"},
		{http.MethodPatch, api + "?scope=app", `null`, http.StatusBadRequest, "bad_patch"},
		{http.MethodPatch, api + "?scope=app", ``, http.StatusBadRequest, "bad_patch"},
		{http.MethodPatch, api + "?scope=app", big, http.StatusRequestEntityTooLarge, "too_large"},
		{http.MethodPut, api + "?scope=app", `{}`, http.StatusMethodNotAllowed, ""},
		{http.MethodPost, base + "/ui-state.js", ``, http.StatusMethodNotAllowed, ""},
	} {
		resp, body := ask(t, c.method, c.url, c.body)
		if c.code == "" {
			if resp.StatusCode != c.status {
				t.Errorf("%s %s = %d, want %d", c.method, c.url, resp.StatusCode, c.status)
			}
			continue
		}
		wantErrorCode(t, resp, body, c.status, c.code)
	}
	resp, body := ask(t, http.MethodGet, api+"?scope=app", "")
	wantAnswer(t, resp, body, http.StatusOK, `{}`)
}

func TestUIState_AProjectScopeNeedsAProjectTheServerKnows(t *testing.T) {
	list := filepath.Join(t.TempDir(), "projects.json")
	known, err := projects.NewStore(list)
	if err != nil {
		t.Fatal(err)
	}
	base, reg := startRegistryServer(t, known)
	// No settings store here: the scope is checked before it is needed.
	open, err := reg.Open(context.Background(), initWS(t))
	if err != nil {
		t.Fatal(err)
	}
	resp, body := ask(t, http.MethodGet, base+"/api/ui-state?scope="+open.ID, "")
	wantAnswer(t, resp, body, http.StatusOK, `{}`)

	// Remembered by another process after this server loaded its list.
	closed := t.TempDir()
	other, err := projects.NewStore(list)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Add(closed); err != nil {
		t.Fatal(err)
	}
	p, ok := projects.ClosedProject(closed)
	if !ok {
		t.Fatal("ClosedProject")
	}
	resp, body = ask(t, http.MethodGet, base+"/api/ui-state?scope="+p.ID, "")
	wantAnswer(t, resp, body, http.StatusOK, `{}`)

	resp, body = ask(t, http.MethodGet, base+"/api/ui-state?scope="+unknownID, "")
	wantErrorCode(t, resp, body, http.StatusNotFound, "unknown_project")
}

func TestUIState_AScriptCannotBeEndedEarly(t *testing.T) {
	base := startUIStateServer(t, Options{UIState: tempUIState(t)})
	value := "</script><!--&\u2028\u2029"
	patch, err := json.Marshal(map[string]string{value: value})
	if err != nil {
		t.Fatal(err)
	}
	// Send the characters themselves, not Go's escapes of them.
	raw := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&", `\u2028`, "\u2028", `\u2029`, "\u2029").Replace(string(patch))
	resp, body := ask(t, http.MethodPatch, base+"/api/ui-state?scope=app", raw)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH = %d %s", resp.StatusCode, body)
	}

	resp, body = ask(t, http.MethodGet, base+"/ui-state.js", "")
	if strings.ContainsAny(body, "<>&\u2028\u2029") {
		t.Fatalf("unescaped characters in the script: %q", body)
	}
	for name, want := range map[string]string{
		"Content-Type":           "text/javascript; charset=utf-8",
		"Cache-Control":          "no-store",
		"X-Content-Type-Options": "nosniff",
	} {
		if got := resp.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	var got map[string]string
	obj := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(body), scriptPrefix), ";")
	if err := json.Unmarshal([]byte(obj), &got); err != nil || got[value] != value {
		t.Fatalf("script = %q (%v)", body, err)
	}
}

// The script is in <head> of every page load: whatever is wrong with the
// settings, the page gets an object.
func TestUIState_TheScriptNeverFailsThePage(t *testing.T) {
	dir := t.TempDir()
	unreadable := filepath.Join(dir, "a-directory")
	if err := os.Mkdir(unreadable, 0o700); err != nil {
		t.Fatal(err)
	}
	damaged := filepath.Join(dir, "damaged.json")
	if err := os.WriteFile(damaged, []byte("</script>{"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, store := range map[string]*uistate.Store{
		"no home directory": nil,
		"unreadable":        uistate.Open(unreadable),
		"damaged":           uistate.Open(damaged),
	} {
		base := startUIStateServer(t, Options{UIState: store})
		resp, body := ask(t, http.MethodGet, base+"/ui-state.js", "")
		t.Log(name)
		wantAnswer(t, resp, body, http.StatusOK, scriptPrefix+"{};")
	}
}

func TestUIState_WithoutAStoreReadsAreEmptyAndWritesAreRefused(t *testing.T) {
	base := startUIStateServer(t, Options{})
	resp, body := ask(t, http.MethodGet, base+"/api/ui-state?scope=app", "")
	wantAnswer(t, resp, body, http.StatusOK, `{}`)
	resp, body = ask(t, http.MethodPatch, base+"/api/ui-state?scope=app", `{"a":1}`)
	wantErrorCode(t, resp, body, http.StatusServiceUnavailable, "no_store")
}

func TestUIState_StoreFailures(t *testing.T) {
	base := startUIStateServer(t, Options{UIState: uistate.Open(t.TempDir())})
	resp, body := ask(t, http.MethodGet, base+"/api/ui-state?scope=app", "")
	wantErrorCode(t, resp, body, http.StatusInternalServerError, "read_failed")
	resp, body = ask(t, http.MethodPatch, base+"/api/ui-state?scope=app", `{"a":1}`)
	wantErrorCode(t, resp, body, http.StatusInternalServerError, "write_failed")
}
