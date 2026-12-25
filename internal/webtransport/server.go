package webtransport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/orchestra/orchestra/internal/core"
	"github.com/orchestra/orchestra/internal/projects"
	"github.com/orchestra/orchestra/internal/uistate"
	"github.com/orchestra/orchestra/protocol/jsonrpc"
)

// cookieName carries the bearer token for browser requests. The page is served
// with it as HttpOnly, so fetch() and WebSocket authenticate themselves and no
// credential is reachable from page scripts.
const cookieName = "orchestra"

type Options struct {
	// Addr to bind. Empty means "127.0.0.1:0". Loopback only.
	Addr string
	// Token is required; every endpoint checks it.
	Token string
	// Health is returned by GET /health.
	Health any
	// Assets, when non-nil, is served at /.
	Assets fs.FS
	// NewHandler builds a fresh handler for one connection and returns a
	// callback that attaches that connection's server to it. Called once per
	// accepted WebSocket.
	NewHandler func() (jsonrpc.Handler, func(*jsonrpc.Server))
	// Registry, when non-nil, enables /api/projects and the ?project= form of
	// /ws. Nil keeps the original single-core behaviour.
	Registry *projects.Registry
	// Terminal grants the authenticated browser an interactive local shell.
	Terminal bool
	// InitProject initialises a directory for POST /api/projects {"init":true}.
	// Injected rather than imported so this package does not depend on
	// internal/cli.
	InitProject func(ctx context.Context, root string) error
	// NewProjectHandler builds a handler for one project's core. Required when
	// Registry is set; NewHandler still serves the project-less /ws.
	NewProjectHandler func(c *core.Core) (jsonrpc.Handler, func(*jsonrpc.Server))
	// CloneProject, when non-nil, enables POST /api/projects/clone: it clones
	// remote into a new directory under parent and returns that directory.
	// Injected for the same reason InitProject is — this package does not
	// depend on internal/cli, and running git is not its job.
	CloneProject func(ctx context.Context, remote, parent string) (string, error)
	// Known, when non-nil, is the remembered project list. GET /api/projects
	// returns its entries as closed projects beside the open ones, POST records
	// what it opened, and DELETE ?forget=1 removes an entry. Nil keeps the
	// open-only behaviour, which is what a caller with no persistence wants.
	Known *projects.Store
	// UIState keeps the window's settings (see uistate.go). Nil: they read as
	// empty and cannot be written.
	UIState *uistate.Store
}

func Serve(ctx context.Context, opts Options) (baseURL string, stop func() error, err error) {
	if opts.NewHandler == nil {
		return "", nil, fmt.Errorf("NewHandler is nil")
	}
	addr := strings.TrimSpace(opts.Addr)
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		return "", nil, fmt.Errorf("web server must bind to 127.0.0.1")
	}
	token := strings.TrimSpace(opts.Token)
	if token == "" {
		return "", nil, fmt.Errorf("token is required")
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", nil, err
	}

	// One live connection per project. The core's MCP host binds to a single
	// requester (internal/core/rpc_handler.go:46-52), so a second client on the
	// SAME project would silently take over its prompts. Different projects have
	// different cores, so they do not contend — the guard is keyed, not global.
	//
	// Each slot remembers how to end its connection, because closing a project
	// through the API must drop that project's socket *before* the core is
	// closed: the handler goroutines dereference the core's tools and
	// jsonrpc.Server does not recover panics, so a request arriving on a closed
	// core would take the whole server down.
	var busyMu sync.Mutex
	live := map[string]*liveConn{}
	acquire := func(key string, cancel context.CancelFunc, window string, background bool) (*liveConn, bool) {
		busyMu.Lock()
		defer busyMu.Unlock()
		if _, taken := live[key]; taken {
			return nil, false
		}
		lc := &liveConn{cancel: cancel, done: make(chan struct{}), window: window, background: background}
		live[key] = lc
		return lc, true
	}
	release := func(key string, lc *liveConn) {
		busyMu.Lock()
		if live[key] == lc {
			delete(live, key)
		}
		busyMu.Unlock()
		close(lc.done)
	}
	// evict ends the live connection for key, if any, and waits up to wait for
	// its handler to return — which happens only after jsonrpc.Server has waited
	// for every in-flight request. It returns the connection's done channel
	// (already closed when settled is true, nil when there was no connection)
	// so a caller that gave up waiting can still act once it closes.
	evict := func(key string, wait time.Duration) (settled bool, done <-chan struct{}) {
		busyMu.Lock()
		lc := live[key]
		busyMu.Unlock()
		if lc == nil {
			return true, nil
		}
		lc.cancel()
		select {
		case <-lc.done:
			return true, lc.done
		case <-time.After(wait):
			return false, lc.done
		}
	}

	// takeOver ends a connection that only holds key in the background, so a
	// window that shows the project can have it. A holder that shows it keeps
	// it, and so does one whose core is at work on a turn: a turn lives on its
	// connection's context (internal/core/session_turn.go), and ending the
	// socket would end the turn.
	takeOver := func(key string, c *core.Core) bool {
		busyMu.Lock()
		lc := live[key]
		busyMu.Unlock()
		if lc == nil {
			return true
		}
		// Busy takes the sessions' locks: never ask under busyMu.
		if c.Busy() {
			return false
		}
		busyMu.Lock()
		background, ws := live[key] == lc && lc.background, lc.ws
		busyMu.Unlock()
		// Asked again right before the close: a turn may have begun, or the
		// holder's window may have come to show the project, since the first
		// look.
		if !background || c.Busy() {
			return false
		}
		if ws != nil {
			// Say why before the context ends and drops the socket.
			_ = ws.Close(statusTakenOver, "taken over")
		}
		lc.cancel()
		select {
		case <-lc.done:
			return true
		case <-time.After(takeOverWait):
			return false
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", requireToken(token, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(opts.Health)
	}))
	mux.HandleFunc("/ws", requireToken(token, func(w http.ResponseWriter, r *http.Request) {
		projectID := strings.TrimSpace(r.URL.Query().Get("project"))

		// Resolve the handler factory before touching the guard, so a bad
		// project id never occupies a slot.
		newHandler := opts.NewHandler
		var projectCore *core.Core
		if projectID != "" {
			if opts.Registry == nil {
				http.Error(w, "project routing is not enabled", http.StatusNotFound)
				return
			}
			c, ok := opts.Registry.Get(projectID)
			if !ok {
				http.Error(w, "project_not_open", http.StatusNotFound)
				return
			}
			if opts.NewProjectHandler == nil {
				http.Error(w, "project routing is not configured", http.StatusNotFound)
				return
			}
			projectCore = c
			newHandler = func() (jsonrpc.Handler, func(*jsonrpc.Server)) {
				return opts.NewProjectHandler(c)
			}
		}
		if newHandler == nil {
			http.Error(w, "no handler", http.StatusNotFound)
			return
		}

		connCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		guardKey := projectID // "" is the project-less default connection
		window := r.URL.Query().Get("window")
		background := projectID != "" && r.URL.Query().Get("background") == "1"
		lc, ok := acquire(guardKey, cancel, window, background)
		if !ok && projectID != "" && !background && sameOrigin(r) && takeOver(guardKey, projectCore) {
			lc, ok = acquire(guardKey, cancel, window, background)
		}
		if !ok {
			http.Error(w, "a client is already connected", http.StatusConflict)
			return
		}
		// Registered before p.Close and cancel run (defers are LIFO), so done
		// closes only once the socket is shut and Serve has returned.
		defer release(guardKey, lc)

		// Re-validate now that the slot is ours: a DELETE that ran between the
		// Get above and acquire has detached the project (Detach precedes
		// evict), so the core we hold must not be served.
		if projectID != "" {
			if cur, ok := opts.Registry.Get(projectID); !ok || cur != projectCore {
				http.Error(w, "project_not_open", http.StatusNotFound)
				return
			}
		}

		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			// Same-origin only: the page is served by this very server.
			OriginPatterns: nil,
		})
		if err != nil {
			return
		}
		c.SetReadLimit(jsonrpc.DefaultMaxContentBytes)
		busyMu.Lock()
		lc.ws = c
		busyMu.Unlock()

		p := NewPipe(connCtx, c)
		defer func() { _ = p.Close() }()

		// Cancel the connection's context the moment the socket dies, rather
		// than after Serve returns: Serve waits for its in-flight handlers, and
		// a handler blocked in Server.Request waits on a context derived from
		// connCtx — cancelling only after Serve returns deadlocks the two. See
		// Pipe.Done.
		go func() {
			select {
			case <-p.Done():
				cancel()
			case <-connCtx.Done():
			}
		}()

		h, attach := newHandler()
		srv := jsonrpc.NewServer(h, p.Reader(), p.Writer())
		if attach != nil {
			attach(srv)
		}
		// Serve returns when the socket closes (io.EOF) or ctx is done. Every
		// pending server-initiated request unblocks with the cancelled ctx —
		// which is what makes a closed tab fail permission requests closed.
		_ = srv.Serve(connCtx)
	}))

	registerUIState(mux, token, opts)

	if opts.Registry != nil {
		// requireToken then requireSameOrigin: the cookie is SameSite=Strict,
		// but on loopback "site" ignores the port, so a page on 127.0.0.1:<other>
		// could still post here with the cookie attached. The Origin header,
		// when a browser sends one, must name this server.
		api := func(next http.HandlerFunc) http.HandlerFunc {
			return requireToken(token, requireSameOrigin(next))
		}
		if opts.Terminal {
			mux.HandleFunc("/terminal", api(func(w http.ResponseWriter, r *http.Request) {
				id := r.URL.Query().Get("project")
				busyMu.Lock()
				session := live[id]
				busyMu.Unlock()
				if session != nil && id != "" && r.Header.Get("Origin") == "http://"+ln.Addr().String() {
					for _, project := range opts.Registry.List() {
						if project.ID == id && project.State == projects.StateReady {
							serveTerminal(ctx, w, r, project.Path, session.done)
							return
						}
					}
				}
				http.Error(w, "no active project session", http.StatusForbidden)
			}))
		}
		mux.HandleFunc("/api/projects", api(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet:
				writeJSONStatus(w, http.StatusOK, map[string]any{"projects": listProjects(opts)})
			case http.MethodPost:
				handleOpenProject(ctx, w, r, opts)
			default:
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
		}))
		// Registered explicitly so it wins over the id catch-all below: the mux
		// matches the longest pattern, and "clone" is not a project id.
		mux.HandleFunc("/api/projects/clone", api(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			handleCloneProject(ctx, w, r, opts)
		}))
		mux.HandleFunc("/api/projects/{id}/sessions", api(projectSessions(opts)))
		// A window says whether it shows the project whose socket it holds.
		mux.HandleFunc("/api/projects/{id}/view", api(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			var body struct {
				Window string `json:"window"`
				Shown  bool   `json:"shown"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			busyMu.Lock()
			// Only the holder speaks for its connection.
			if lc := live[r.PathValue("id")]; lc != nil && body.Window != "" && lc.window == body.Window {
				lc.background = !body.Shown
			}
			busyMu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		}))
		mux.HandleFunc("/api/projects/", api(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodDelete {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			id := strings.TrimPrefix(r.URL.Path, "/api/projects/")
			forget := r.URL.Query().Get("forget") == "1"

			// Detach first, so no dial that starts from here on can obtain the
			// core; then drop the tab (the client sees a normal disconnect); and
			// only when its handler has returned — nothing can be running on the
			// core any more — close the core. Order matters: closing while a
			// handler is live would nil the core's tools under it.
			c, derr := opts.Registry.Detach(id)
			if derr == nil && c != nil {
				settled, done := evict(id, 5*time.Second)
				if settled {
					_ = c.Close()
				} else {
					// The connection did not wind down in time. The project is
					// already gone from the registry; its core closes the moment
					// the connection finally ends, not before. Accepted: such a
					// core is no longer reachable by Registry.Shutdown, so at
					// process exit it closes when the server ctx ends the
					// connection — possibly after runWeb has returned.
					go func() { <-done; _ = c.Close() }()
				}
			}

			// Closing leaves the project remembered; only forget removes it.
			// A project that was already closed is not in the registry, so
			// Detach failed above — forgetting it must still succeed.
			forgot := false
			if forget && opts.Known != nil {
				path, ok := opts.Known.PathForID(id)
				if ok {
					var ferr error
					forgot, ferr = opts.Known.Forget(path)
					if ferr != nil {
						writeJSONStatus(w, http.StatusInternalServerError, map[string]any{
							"error": "forget_failed", "detail": ferr.Error(),
						})
						return
					}
				}
			}

			if derr != nil && !forgot {
				writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "project_not_open"})
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}))
	}

	if opts.Assets != nil {
		files := http.FileServer(http.FS(opts.Assets))
		mux.Handle("/", requireToken(token, func(w http.ResponseWriter, r *http.Request) {
			setStaticSecurityHeaders(w)
			// A valid token in the query means "this is the first load": hand
			// over the cookie and bounce to the same path without it, so the
			// credential leaves the address bar and the history.
			if strings.TrimSpace(r.URL.Query().Get("token")) == token {
				http.SetCookie(w, &http.Cookie{
					Name:     cookieName,
					Value:    token,
					Path:     "/",
					HttpOnly: true,
					SameSite: http.SameSiteStrictMode,
				})
				q := r.URL.Query()
				q.Del("token")
				target := r.URL.Path
				if enc := q.Encode(); enc != "" {
					target += "?" + enc
				}
				http.Redirect(w, r, target, http.StatusFound)
				return
			}
			files.ServeHTTP(w, r)
		}))
	}

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()

	stop = func() error {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := srv.Shutdown(shutdownCtx)
		_ = ln.Close()
		return err
	}
	go func() {
		<-ctx.Done()
		_ = stop()
	}()

	return "http://" + ln.Addr().String(), stop, nil
}

// liveConn is one occupied guard slot: how to end that connection and when
// its handler has actually returned.
type liveConn struct {
	cancel context.CancelFunc
	done   chan struct{}
	// What follows is read and written under Serve's busyMu. window names the
	// page that holds the slot, background that it does not show the project.
	window     string
	background bool
	ws         *websocket.Conn
}

// statusTakenOver closes a background socket whose project another window
// shows. The page does not dial it again by itself.
const statusTakenOver = websocket.StatusCode(4001)

// takeOverWait bounds how long a dial waits for the holder's handler to end.
const takeOverWait = 5 * time.Second

// sameOrigin reports whether r carries no Origin header or this server's.
func sameOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	return origin == "" || strings.EqualFold(origin, "http://"+r.Host) || strings.EqualFold(origin, "https://"+r.Host)
}

// requireSameOrigin rejects a request whose Origin header names another
// origin. Browsers send Origin on cross-origin fetches and on every POST;
// curl and scripts send none and pass. This is the CSRF guard the cookie's
// SameSite=Strict cannot be on loopback, where every 127.0.0.1:<port> is one
// "site".
func requireSameOrigin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			http.Error(w, "cross-origin request refused", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

// requireToken accepts the same two forms core --http accepts
// (protocol/jsonrpc/http.go:142-153), plus ?token= for the WebSocket handshake:
// the browser WebSocket API cannot set request headers.
// staticCSP is the policy served with the pages. It is the same shape the VS
// Code webview is built with (ui/vscode/src/chat/panel.ts), so the one renderer
// both hosts share cannot rely on something only one of them allows.
//
// Why it matters on a loopback port: the chat renders markdown the model wrote,
// about files the model read. A repository can therefore put text on this page.
// script-src 'self' means nothing that arrives that way can execute, and
// default-src 'none' means it cannot phone anywhere either. The token on the
// cookie decides who may open the page; this decides what the page may do once
// it is open.
//
//   - no 'unsafe-inline' anywhere: both the theme bootstrap and every colour
//     the renderer paints go through a file or the CSSOM, never a style="" or
//     an inline <script>
//   - connect-src 'self' covers the WebSocket to this same origin (CSP 3)
//   - img-src allows data:, which is how an attached image previews
//   - frame-src 'self' and frame-ancestors 'self' are the settings panel: it
//     is a second document of ours (ui/web/scripts/bundle-settings-web.mjs)
//     loaded in an iframe, because it declares its own palette under the token
//     names the chat page uses. Both halves are needed and both were missing:
//     'none' on the first blocked the load, 'none' on the second blocked the
//     chat page from being its ancestor. The gear opened an empty dialog, and
//     nothing said why — a blocked frame is a console line, not an error the
//     page can catch. 'self' is not a weakening against clickjacking: the page
//     an attacker controls is another origin, and that is still refused.
const staticCSP = "default-src 'none'; " +
	"script-src 'self'; " +
	"style-src 'self'; " +
	"img-src 'self' data:; " +
	"font-src 'self'; " +
	"connect-src 'self'; " +
	"frame-src 'self'; " +
	"base-uri 'none'; " +
	"form-action 'none'; " +
	"frame-ancestors 'self'"

// setStaticSecurityHeaders stamps the policy on every asset response. It is set
// on all of them, not just the HTML, because a stylesheet or a script fetched
// directly is a document too when a browser is talked into navigating to it.
func setStaticSecurityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", staticCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	// These assets are embedded in the binary and change with it, under names
	// that never change (web.bundle.js, chat.css). With no header at all a
	// browser is free to invent its own freshness, and one served at a fixed
	// port does: after an upgrade it kept painting the previous build's
	// stylesheet — which cost an hour of looking at screenshots that could
	// not have shown the fix. "no-cache" still lets it keep the bytes; it
	// just has to ask first, which on loopback is free.
	h.Set("Cache-Control", "no-cache")
}

func requireToken(token string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func authorized(r *http.Request, token string) bool {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(h), "bearer ") &&
		strings.TrimSpace(h[len("bearer "):]) == token {
		return true
	}
	if strings.TrimSpace(r.Header.Get("X-Orchestra-Token")) == token {
		return true
	}
	if c, err := r.Cookie(cookieName); err == nil && strings.TrimSpace(c.Value) == token {
		return true
	}
	return strings.TrimSpace(r.URL.Query().Get("token")) == token
}

// listProjects returns the open projects followed by the remembered ones the
// core does not hold. Open outranks remembered: a project that is both appears
// once, as open, because that entry carries its real state and opened_at.
// projectView is what GET /api/projects returns: the published Project shape,
// which this package does not get to change, plus the one thing the rail wants
// that the registry does not hold. The embedded struct is inlined by
// encoding/json, so every existing field keeps its place on the wire.
type projectView struct {
	projects.Project
	// Sessions recorded on disk, or -1 when the directory could not be read in
	// time — which the rail shows as no count rather than as zero.
	Sessions int `json:"sessions"`
	// Missing is true when the folder itself is gone: a remembered worktree
	// that was removed, a drive that is not mounted. The list used to offer
	// those rows exactly like the rest, and clicking one produced a 404 and
	// "could not open" with no way to tidy it away.
	Missing bool `json:"missing"`
}

// sessionDirBudget is how long the whole session-counting pass may take. The
// reads are what ClosedProject refuses to do for good reason: a remembered
// path on an unreachable share can block for the operating system's own
// timeout, and GET /api/projects must not inherit that. Each read therefore
// runs in its own goroutine under this one deadline, and a path that has not
// answered by then is simply reported without a count.
const sessionDirBudget = 250 * time.Millisecond

// pathFacts is what one bounded look at a remembered path can say.
type pathFacts struct {
	// sessions recorded there, or -1 when it could not be read in time.
	sessions int
	// missing is true only when the folder was positively found not to be
	// there. A path that timed out is unknown, not missing.
	missing bool
}

// inspectPaths reports the session count and whether the folder is still there
// for each path, or leaves a path out when it did not answer within the
// budget. Both facts come from the same bounded look, because both need the
// same read that ClosedProject refuses to do.
func inspectPaths(paths []string) map[string]pathFacts {
	out := make(map[string]pathFacts, len(paths))
	if len(paths) == 0 {
		return out
	}
	type result struct {
		path string
		f    pathFacts
	}
	ch := make(chan result, len(paths))
	for _, p := range paths {
		go func(p string) {
			entries, err := os.ReadDir(filepath.Join(p, ".orchestra", "sessions"))
			if err == nil {
				n := 0
				for _, e := range entries {
					if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
						n++
					}
				}
				ch <- result{p, pathFacts{sessions: n}}
				return
			}
			if !errors.Is(err, fs.ErrNotExist) {
				ch <- result{p, pathFacts{sessions: -1}}
				return
			}
			// No sessions directory. Either the workspace simply has no
			// sessions yet, or the workspace itself is gone — and only the
			// second is worth telling the user about, so ask.
			if _, serr := os.Stat(p); serr != nil && errors.Is(serr, fs.ErrNotExist) {
				ch <- result{p, pathFacts{sessions: -1, missing: true}}
				return
			}
			ch <- result{p, pathFacts{sessions: 0}}
		}(p)
	}
	deadline := time.After(sessionDirBudget)
	for range paths {
		select {
		case r := <-ch:
			out[r.path] = r.f
		case <-deadline:
			// The goroutines still running write into a buffered channel and
			// exit on their own; nothing leaks and nothing blocks.
			return out
		}
	}
	return out
}

func listProjects(opts Options) []projectView {
	open := opts.Registry.List()
	all := open
	if opts.Known != nil {
		seen := make(map[string]bool, len(open))
		for _, p := range open {
			seen[p.ID] = true
		}
		closed := make([]projects.Project, 0, len(opts.Known.Paths()))
		for _, path := range opts.Known.Paths() {
			p, ok := projects.ClosedProject(path)
			if !ok || seen[p.ID] {
				continue
			}
			seen[p.ID] = true
			closed = append(closed, p)
		}
		sort.Slice(closed, func(i, j int) bool { return closed[i].Path < closed[j].Path })
		all = append(open, closed...)
	}
	paths := make([]string, 0, len(all))
	for _, p := range all {
		paths = append(paths, p.Path)
	}
	facts := inspectPaths(paths)
	views := make([]projectView, 0, len(all))
	for _, p := range all {
		f, ok := facts[p.Path]
		if !ok {
			f = pathFacts{sessions: -1}
		}
		views = append(views, projectView{Project: p, Sessions: f.sessions, Missing: f.missing})
	}
	return views
}

func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// remember records a freshly opened project so the rail still shows it after a
// restart. A write failure is reported on stderr rather than failing the open:
// the project is open, and the user's next action should not be blocked by a
// list that could not be saved.
func remember(opts Options, path string) {
	if opts.Known == nil {
		return
	}
	if err := opts.Known.Add(path); err != nil {
		fmt.Fprintf(os.Stderr, "[orchestra] could not remember %s: %v\n", path, err)
	}
}

// handleCloneProject implements POST /api/projects/clone: clone a remote into
// a new directory under parent, initialise it if it has no config, open it,
// and remember it — so the start screen's "Clone" ends where its "Open" does,
// with a project the rail can switch to.
//
// The request context, not the server's, bounds the clone: a clone is the one
// thing here that can take minutes, and the user closing the page should end
// it rather than leave git running against a window that is gone. The project
// it opens lives on the server's ctx, as an opened folder does: on the
// request's, its graph and language-server warmups were cancelled the moment
// the response went out.
func handleCloneProject(ctx context.Context, w http.ResponseWriter, r *http.Request, opts Options) {
	if opts.CloneProject == nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "clone_not_enabled"})
		return
	}
	var req struct {
		URL    string `json:"url"`
		Parent string `json:"parent"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
		return
	}
	if strings.TrimSpace(req.URL) == "" || strings.TrimSpace(req.Parent) == "" {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
		return
	}

	dest, err := opts.CloneProject(r.Context(), req.URL, req.Parent)
	if err != nil {
		// git's own words: the useful half is "repository not found" or
		// "authentication failed", and inventing a category loses that.
		writeJSONStatus(w, http.StatusBadGateway, map[string]any{
			"error": "clone_failed", "detail": err.Error(),
		})
		return
	}

	p, err := opts.Registry.Open(ctx, dest)
	if errors.Is(err, projects.ErrNotInitialized) && opts.InitProject != nil {
		// A freshly cloned repository is not an Orchestra project yet, and the
		// user asking for it to be cloned is the consent to set it up.
		if ierr := opts.InitProject(ctx, dest); ierr != nil {
			writeJSONStatus(w, http.StatusInternalServerError, map[string]any{
				"error": "open_failed", "path": dest, "detail": ierr.Error(),
			})
			return
		}
		p, err = opts.Registry.Open(ctx, dest)
	}
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{
			"error": "open_failed", "path": dest, "detail": err.Error(),
		})
		return
	}
	remember(opts, p.Path)
	writeJSONStatus(w, http.StatusCreated, p)
}

// handleOpenProject implements POST /api/projects. The status codes and error
// strings are the published contract — see the spec's "The contract".
func handleOpenProject(ctx context.Context, w http.ResponseWriter, r *http.Request, opts Options) {
	var req struct {
		Path string `json:"path"`
		Init bool   `json:"init"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
		return
	}
	if strings.TrimSpace(req.Path) == "" {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
		return
	}

	p, err := opts.Registry.Open(ctx, req.Path)
	if err == nil {
		remember(opts, p.Path)
		writeJSONStatus(w, http.StatusCreated, p)
		return
	}

	// An uninitialised directory is initialised only when asked, then reopened.
	if errors.Is(err, projects.ErrNotInitialized) && req.Init && opts.InitProject != nil {
		if ierr := opts.InitProject(ctx, req.Path); ierr != nil {
			writeJSONStatus(w, http.StatusInternalServerError, map[string]any{
				"error": "open_failed", "path": req.Path, "detail": ierr.Error(),
			})
			return
		}
		p, err = opts.Registry.Open(ctx, req.Path)
		if err == nil {
			remember(opts, p.Path)
			writeJSONStatus(w, http.StatusCreated, p)
			return
		}
	}

	switch {
	case errors.Is(err, projects.ErrAlreadyOpen):
		id, _ := opts.Registry.OpenedIDFor(req.Path)
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "already_open", "id": id})
	case errors.Is(err, projects.ErrNoSuchDir):
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "no_such_dir", "path": req.Path})
	case errors.Is(err, projects.ErrNotInitialized):
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]any{"error": "not_initialized", "path": req.Path})
	default:
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{
			"error": "open_failed", "path": req.Path, "detail": err.Error(),
		})
	}
}
