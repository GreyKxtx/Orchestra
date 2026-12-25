package mcpauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"golang.org/x/oauth2"
)

// ErrNotAuthenticated is an answer that asks for a sign-in only the user can do.
var ErrNotAuthenticated = errors.New("not authenticated")

// NeedsSignIn is ErrNotAuthenticated for the named server, with the way out.
func NeedsSignIn(serverName string) error {
	return fmt.Errorf("mcp server %q: %w, %s", serverName, ErrNotAuthenticated, howToSignIn(serverName))
}

var (
	plainName  = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_.-]*$`)
	quotedName = regexp.MustCompile(`^[\p{L}\p{N}_.][\p{L}\p{N}_. -]*$`)
)

// howToSignIn is the command that signs in to a server, for any shell. A name
// with characters a shell takes for its own, quoted or not, gets none. The
// settings page goes by the same rule (stLoginCommand).
func howToSignIn(serverName string) string {
	switch {
	case plainName.MatchString(serverName):
		return "run: orchestra mcp login " + serverName
	case quotedName.MatchString(serverName):
		return "run: orchestra mcp login \"" + serverName + "\""
	}
	return "and its name cannot be typed in a terminal: save it under another name and sign in"
}

// oauthHandlerAdapter implements auth.OAuthHandler for non-interactive use:
// TokenSource replays a stored (and silently refreshed) token; Authorize
// never runs the interactive browser flow — it returns an actionable error
// instead. This is what stops an unattended `orchestra`/`orchestra core`
// run from ever popping a browser mid-turn: the interactive flow runs only
// where a person asks for it (Login: `orchestra mcp login`, mcp.sign_in).
type oauthHandlerAdapter struct {
	serverName  string
	tokenSource oauth2.TokenSource
}

var _ auth.OAuthHandler = (*oauthHandlerAdapter)(nil)

func (h *oauthHandlerAdapter) TokenSource(context.Context) (oauth2.TokenSource, error) {
	return h.tokenSource, nil
}

func (h *oauthHandlerAdapter) Authorize(context.Context, *http.Request, *http.Response) error {
	return NeedsSignIn(h.serverName)
}

// NewOAuthHandler builds the auth.OAuthHandler internal/mcp wires into
// StreamableClientTransport.OAuthHandler for a server configured with
// oauth:. It loads (and, if expired, silently refreshes) the stored token
// eagerly, so a server with no stored token fails at connect time with an
// actionable error instead of surfacing as an opaque 401 later.
func NewOAuthHandler(ctx context.Context, serverName, serverURL string) (auth.OAuthHandler, error) {
	ts, err := TokenSourceFor(ctx, serverName, serverURL)
	if err != nil {
		return nil, err
	}
	return &oauthHandlerAdapter{serverName: serverName, tokenSource: ts}, nil
}
