package mcpauth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"
)

// OpenURLFunc opens a URL in the user's default browser. Real logins use
// openBrowser (OS-specific, fire-and-forget — see its doc comment for why
// it must not block); tests inject a fake that never shells out.
type OpenURLFunc func(url string) error

// LoginConfig configures one interactive OAuth login.
type LoginConfig struct {
	// ServerName identifies the MCP server. The resulting token is stored
	// under this name (SaveToken) and later read back by TokenSourceFor.
	ServerName string
	// ServerURL is the MCP server's remote (Streamable HTTP) endpoint.
	ServerURL string
	// ClientID, if set, selects a preregistered client instead of Dynamic
	// Client Registration.
	ClientID string
	// ClientSecret is the preregistered client's secret, if it has one.
	// Only meaningful together with ClientID; empty means a public client.
	ClientSecret string
	// Scopes are requested explicitly, for Dynamic Client Registration
	// only (see MCPServerOAuthConfig.Scopes in internal/config).
	Scopes []string
	// OpenURL opens the authorization URL in a browser. nil uses
	// openBrowser, the real OS-specific opener.
	OpenURL OpenURLFunc
}

// codeReceiver runs a temporary loopback HTTP server to receive the OAuth
// redirect; the SDK's auth.AuthorizationCodeHandler does the rest of the
// authorization-code-with-PKCE flow, the check of the state included.
//
// Any page in the browser can knock at the port. What does not bring the state
// of this sign-in is turned away and changes nothing.
type codeReceiver struct {
	openURL OpenURLFunc
	server  *http.Server
	got     chan redirect // one place: the first answer counts

	mu      sync.Mutex
	state   string // of the page that was opened, "" before
	opened  bool
	failed  error
	unsaved error    // the token was given and not stored
	secret  []string // the texts no reason may hold
}

// redirect is what the sign-in page answered.
type redirect struct {
	res *auth.AuthorizationResult
	err error
}

func newCodeReceiver(openURL OpenURLFunc) *codeReceiver {
	r := &codeReceiver{openURL: openURL, got: make(chan redirect, 1)}
	r.server = &http.Server{Handler: http.HandlerFunc(r.answer), ReadHeaderTimeout: 10 * time.Second}
	return r
}

func (r *codeReceiver) answer(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	q := req.URL.Query()
	code, refused := q.Get("code"), q.Get("error")
	r.mu.Lock()
	mine := req.Method == http.MethodGet && req.URL.Path == "/" && r.state != "" &&
		subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(r.state)) == 1 && (code != "" || refused != "")
	if mine && refused == "" {
		r.secret = append(r.secret, code)
	}
	r.mu.Unlock()
	if !mine {
		http.Error(w, "This is not the answer Orchestra waits for.", http.StatusBadRequest)
		return
	}
	got, page := redirect{res: &auth.AuthorizationResult{Code: code, State: q.Get("state"), Iss: q.Get("iss")}}, "Orchestra has the answer. You can close this window."
	if refused != "" {
		got = redirect{err: Failed(FailedRefused, "the sign-in page refused", plainText(strings.TrimSpace(refused+" "+q.Get("error_description")), 200))}
		page = "You are not signed in. You can close this window."
	}
	select {
	case r.got <- got:
	default: // the same page opened again
	}
	fmt.Fprint(w, page)
}

// open hands the sign-in page to the browser. The address comes from the
// server, so nothing but a web page is.
func (r *codeReceiver) open(authURL string) error {
	u, err := url.Parse(authURL)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" {
		return Failed(FailedBadPage, "the server gives no web address to sign in at", "")
	}
	r.mu.Lock()
	r.state = u.Query().Get("state")
	r.mu.Unlock()
	if err := r.openURL(authURL); err != nil {
		return fmt.Errorf("open browser: %w", err)
	}
	return nil
}

// getAuthorizationCode is the auth.AuthorizationCodeFetcher passed to the
// SDK's handler, which may ask again after a failure: one sign-in opens one
// page, and what became of it stands.
//
// openURL returns as soon as the browser has the address, or somebody else has
// who will open it: the page answers the listener, not this call.
func (r *codeReceiver) getAuthorizationCode(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
	r.mu.Lock()
	again, failed := r.opened, r.failed
	r.opened = true
	r.mu.Unlock()
	if again {
		if failed == nil {
			failed = Failed(FailedAgain, "the server asks to sign in again", "")
		}
		return nil, failed
	}
	res, err := r.wait(ctx, args.URL)
	r.mu.Lock()
	r.failed = err
	r.mu.Unlock()
	return res, err
}

func (r *codeReceiver) wait(ctx context.Context, authURL string) (*auth.AuthorizationResult, error) {
	if err := r.open(authURL); err != nil {
		return nil, err
	}
	select {
	case got := <-r.got:
		return got.res, got.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// close lets the page be answered, and frees the port.
func (r *codeReceiver) close() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if r.server.Shutdown(ctx) != nil {
		_ = r.server.Close()
	}
}

func (r *codeReceiver) keepSecret(texts ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.secret = append(r.secret, texts...)
}

// Why a sign-in failed, for a client that says it in its own words.
const (
	FailedRefused  = "refused"    // the sign-in page answered with a refusal
	FailedNoToken  = "no_token"   // the sign-in server gave no token
	FailedBadPage  = "bad_page"   // the server gave no web address to sign in at
	FailedAgain    = "again"      // it asks to sign in once more
	FailedNotAsked = "not_asked"  // it works without a sign-in
	FailedNotSaved = "not_saved"  // the token could not be stored
	FailedServer   = "server"     // anything else that the server said
	FailedNoSignIn = "no_sign_in" // the config has none for this server
	FailedNoSecret = "no_secret"  // the variable with the client secret is not set
	FailedTimeout  = "timeout"    // nobody signed in
	FailedNoPage   = "no_page"    // the server did not say in time where to sign in
	FailedClosing  = "closing"    // the core is closing
)

// LoginError is why a sign-in failed, without what was exchanged in it. Detail
// is what is not the program's own words: an answer of the server.
type LoginError struct {
	Code, Detail string
	text         string
	err          error
}

func (e *LoginError) Error() string { return e.text }
func (e *LoginError) Unwrap() error { return e.err }

// Failed is a sign-in that failed with a reason of our own; what is in detail
// is added to the text.
func Failed(code, text, detail string) *LoginError {
	if detail != "" {
		text += ": " + detail
	}
	return &LoginError{Code: code, Detail: detail, text: text}
}

// reGiven finds what a sign-in server gives, in an answer that is quoted.
var reGiven = regexp.MustCompile(`(?i)("(?:[a-z_]*token|client_secret|code|code_verifier)"\s*:\s*)"[^"]*("|$)`)

// reason is err as it may be shown: a server's answer can hold a token.
func (r *codeReceiver) reason(err error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	why := &LoginError{Code: FailedServer, Detail: err.Error(), text: err.Error()}
	if r.failed != nil {
		why.Detail, why.text = r.failed.Error(), r.failed.Error()
		if known := (*LoginError)(nil); errors.As(r.failed, &known) {
			why.Code, why.Detail = known.Code, known.Detail
		}
	}
	var refused *oauth2.RetrieveError
	switch {
	case r.unsaved != nil:
		why = Failed(FailedNotSaved, "save token", r.unsaved.Error())
	case errors.As(err, &refused):
		said := refused.ErrorCode
		if said == "" && refused.Response != nil {
			said = refused.Response.Status
		}
		why = Failed(FailedNoToken, "the sign-in server gave no token", said)
	}
	why.Detail, why.text, why.err = r.clean(why.Detail), r.clean(why.text), err
	return why
}

// clean is a text without the secrets of this sign-in, on one line.
func (r *codeReceiver) clean(text string) string {
	text = reGiven.ReplaceAllString(text, `$1"***"`)
	for _, s := range r.secret {
		if len(s) >= 4 {
			text = strings.ReplaceAll(text, s, "***")
			text = strings.ReplaceAll(text, url.QueryEscape(s), "***")
		}
	}
	return plainText(text, 600)
}

// plainText is a foreign text on one line, without characters that are not
// seen, at most n of them.
func plainText(s string, n int) string {
	var b strings.Builder
	for _, c := range strings.ToValidUTF8(s, "") {
		switch {
		case n == 0:
			return b.String() + "…"
		case unicode.IsControl(c):
			c = ' '
		case !unicode.IsPrint(c) && c != ' ': // direction marks and the like
			continue
		}
		b.WriteRune(c)
		n--
	}
	return b.String()
}

// Login runs the interactive OAuth 2.1 authorization-code-with-PKCE flow
// for one MCP server and, on success, persists the resulting token via
// SaveToken, for the address it was made at. It runs only because a person
// asked for it — every other path (TokenSourceFor, NewOAuthHandler,
// StartRemote) fails with an actionable error instead.
func Login(ctx context.Context, cfg LoginConfig) error {
	if strings.TrimSpace(cfg.ServerName) == "" {
		return errors.New("mcpauth: server name is required")
	}
	if strings.TrimSpace(cfg.ServerURL) == "" {
		return errors.New("mcpauth: server url is required")
	}
	openURL := cfg.OpenURL
	if openURL == nil {
		openURL = openBrowser
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("mcpauth: open a local port for the OAuth redirect: %w", err)
	}
	redirectURL := fmt.Sprintf("http://%s/", ln.Addr().String())

	// Every request of the sign-in ends with it.
	life := NewLife(ctx)
	defer life.End()
	web := &http.Client{Transport: life.Over(http.DefaultTransport)}

	receiver := newCodeReceiver(openURL)
	receiver.keepSecret(cfg.ClientSecret)
	go func() { _ = receiver.server.Serve(ln) }()
	defer receiver.close()
	signedIn := false

	handlerCfg := &auth.AuthorizationCodeHandlerConfig{
		RedirectURL:              redirectURL,
		AuthorizationCodeFetcher: receiver.getAuthorizationCode,
		RequestRefreshToken:      true,
		Client:                   web,
		NewTokenSource: func(tsCtx context.Context, oc *oauth2.Config, tok *oauth2.Token) (oauth2.TokenSource, error) {
			receiver.keepSecret(tok.AccessToken, tok.RefreshToken, oc.ClientSecret)
			stored := Token{
				Server:       cfg.ServerURL,
				TokenURL:     oc.Endpoint.TokenURL,
				ClientID:     oc.ClientID,
				ClientSecret: oc.ClientSecret,
				AccessToken:  tok.AccessToken,
				TokenType:    tok.TokenType,
				RefreshToken: tok.RefreshToken,
				Expiry:       tok.Expiry,
			}
			if err := SaveToken(cfg.ServerName, stored); err != nil {
				receiver.mu.Lock()
				receiver.unsaved = err
				receiver.mu.Unlock()
				return nil, fmt.Errorf("save token: %w", err)
			}
			signedIn = true
			newBase := func(t Token) oauth2.TokenSource { return oc.TokenSource(tsCtx, t.OAuth2Token()) }
			return newPersistingTokenSource(cfg.ServerName, newBase, stored), nil
		},
	}
	if cfg.ClientID != "" {
		var secretAuth *oauthex.ClientSecretAuth
		if cfg.ClientSecret != "" {
			secretAuth = &oauthex.ClientSecretAuth{ClientSecret: cfg.ClientSecret}
		}
		handlerCfg.PreregisteredClient = &oauthex.ClientCredentials{
			ClientID:         cfg.ClientID,
			ClientSecretAuth: secretAuth,
		}
	} else {
		handlerCfg.DynamicClientRegistrationConfig = &auth.DynamicClientRegistrationConfig{
			Metadata: &oauthex.ClientRegistrationMetadata{
				ClientName:   "Orchestra",
				RedirectURIs: []string{redirectURL},
				GrantTypes:   []string{"authorization_code", "refresh_token"},
				Scope:        strings.Join(cfg.Scopes, " "),
			},
		}
	}

	authHandler, err := auth.NewAuthorizationCodeHandler(handlerCfg)
	if err != nil {
		return fmt.Errorf("mcpauth: configure oauth handler: %w", err)
	}

	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "orchestra", Version: "vnext"}, nil)
	session, err := client.Connect(ctx, &mcpsdk.StreamableClientTransport{
		Endpoint:     cfg.ServerURL,
		OAuthHandler: authHandler,
		HTTPClient:   web,
	}, nil)
	if err != nil && ctx.Err() != nil { // the library does not always say so
		return fmt.Errorf("mcp server %q: sign-in: %w", cfg.ServerName, ctx.Err())
	}
	if err != nil {
		return fmt.Errorf("mcp server %q: %w", cfg.ServerName, receiver.reason(err))
	}
	_ = life.Close(session)
	if !signedIn {
		return Failed(FailedNotAsked, fmt.Sprintf("mcp server %q did not ask for a sign-in: it works without one", cfg.ServerName), "")
	}
	return nil
}

// Logout deletes the stored token for a server. Idempotent — logging out
// of a server that was never logged in is not an error.
func Logout(serverName string) error {
	return DeleteToken(serverName)
}

// openBrowser launches the OS default browser at url without waiting for
// it to exit — see the comment on codeReceiver.getAuthorizationCode for
// why that matters. Not covered by tests: actually opening a browser
// cannot run in CI, which is exactly why OpenURLFunc exists as a seam.
func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
