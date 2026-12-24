package webtransport

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"

	"github.com/orchestra/orchestra/internal/projects"
	"github.com/orchestra/orchestra/internal/uistate"
)

// registerUIState serves the window's settings. They are kept by the server
// because the browser's storage belongs to one port.
func registerUIState(mux *http.ServeMux, token string, opts Options) {
	own := func(next http.HandlerFunc) http.HandlerFunc {
		return requireToken(token, requireSameOrigin(requireOwnFetch(next)))
	}
	mux.HandleFunc("/api/ui-state", own(func(w http.ResponseWriter, r *http.Request) {
		handleUIState(w, r, opts)
	}))
	mux.HandleFunc("/ui-state.js", own(func(w http.ResponseWriter, r *http.Request) {
		handleUIStateScript(w, r, opts.UIState)
	}))
}

// requireOwnFetch refuses a request the browser says did not come from this
// server's page or from the user. A <script> pointed here by a page on another
// port carries the cookie and no Origin, and only Sec-Fetch-Site ("same-site":
// ports do not count) tells it apart. Old engines send none; the token stands.
func requireOwnFetch(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Sec-Fetch-Site") {
		case "", "same-origin", "none":
			next(w, r)
		default:
			http.Error(w, "cross-origin request refused", http.StatusForbidden)
		}
	}
}

// handleUIState is GET and PATCH /api/ui-state?scope=<app|project id>. Both
// answer with the state of the scope.
func handleUIState(w http.ResponseWriter, r *http.Request, opts Options) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet && r.Method != http.MethodPatch {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	fail := func(status int, code string, err error) {
		body := map[string]any{"error": code}
		if err != nil {
			body["detail"] = err.Error()
		}
		writeJSONStatus(w, status, body)
	}

	scope := r.URL.Query().Get("scope")
	if !uistate.ValidScope(scope) {
		fail(http.StatusBadRequest, "bad_scope", uistate.ErrBadScope)
		return
	}
	if scope != uistate.ScopeApp && !knownProject(opts, scope) {
		fail(http.StatusNotFound, "unknown_project", nil)
		return
	}

	store := opts.UIState
	if r.Method == http.MethodGet {
		state := json.RawMessage(`{}`)
		if store != nil {
			got, err := store.Get(scope)
			if err != nil {
				fail(http.StatusInternalServerError, "read_failed", err)
				return
			}
			state = got
		}
		writeJSONStatus(w, http.StatusOK, state)
		return
	}

	if store == nil {
		fail(http.StatusServiceUnavailable, "no_store", errors.New("there is no home directory to keep settings in"))
		return
	}
	patch, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uistate.MaxSize))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			fail(http.StatusRequestEntityTooLarge, "too_large", uistate.ErrTooLarge)
			return
		}
		fail(http.StatusBadRequest, "bad_request", err)
		return
	}
	state, err := store.Update(scope, patch)
	switch {
	case errors.Is(err, uistate.ErrBadPatch):
		fail(http.StatusBadRequest, "bad_patch", err)
	case errors.Is(err, uistate.ErrTooLarge):
		fail(http.StatusRequestEntityTooLarge, "too_large", err)
	case err != nil:
		fail(http.StatusInternalServerError, "write_failed", err)
	default:
		writeJSONStatus(w, http.StatusOK, state)
	}
}

// knownProject reports whether id is a project this server has open or
// remembers. Paths reads the list anew, so a project another window added
// counts.
func knownProject(opts Options, id string) bool {
	if opts.Registry != nil {
		if _, ok := opts.Registry.Get(id); ok {
			return true
		}
	}
	if opts.Known == nil {
		return false
	}
	return slices.ContainsFunc(opts.Known.Paths(), func(path string) bool {
		p, ok := projects.ClosedProject(path)
		return ok && p.ID == id
	})
}

// handleUIStateScript is GET /ui-state.js: the "app" scope as
// window.ORCH_UI_STATE, for a script in <head> that applies theme, scale and
// language before the first paint. An error gives an empty object: settings
// that cannot be read must not stop the page.
func handleUIStateScript(w http.ResponseWriter, r *http.Request, store *uistate.Store) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	state := json.RawMessage(`{}`)
	if store != nil {
		if got, err := store.Get(uistate.ScopeApp); err == nil {
			state = got
		}
	}
	// HTMLEscape covers <, >, &, U+2028 and U+2029, which only occur inside
	// the strings of valid JSON.
	var script bytes.Buffer
	script.WriteString("window.ORCH_UI_STATE = ")
	json.HTMLEscape(&script, state)
	script.WriteString(";\n")

	setStaticSecurityHeaders(w)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write(script.Bytes())
}
