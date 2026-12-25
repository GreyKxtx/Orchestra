package mcpauth

import (
	"context"
	"errors"
	"strings"

	"github.com/orchestra/orchestra/internal/authstore"
	"golang.org/x/oauth2"
)

// newPersistingTokenSource wraps the provider's source so a refreshed token
// is written back under this server's name.
func newPersistingTokenSource(serverName string, newBase func(Token) oauth2.TokenSource, last Token) oauth2.TokenSource {
	return authstore.NewPersistingTokenSource(namespace, serverName, newBase, last)
}

// TokenSourceFor returns a token source for serverName that transparently
// refreshes an expired access token (no browser, no prompt) and persists the
// refreshed token back to disk. Returns an actionable error if nothing is
// stored yet, or if what is stored was given for another address than
// serverURL: a token goes only where the person signed in.
func TokenSourceFor(ctx context.Context, serverName, serverURL string) (oauth2.TokenSource, error) {
	tok, err := LoadToken(serverName)
	if err != nil {
		if errors.Is(err, ErrNoToken) {
			return nil, NeedsSignIn(serverName)
		}
		return nil, err
	}
	if !sameServer(tok.Server, serverURL) {
		return nil, NeedsSignIn(serverName)
	}

	cfg := &oauth2.Config{
		ClientID:     tok.ClientID,
		ClientSecret: tok.ClientSecret,
		Endpoint:     oauth2.Endpoint{TokenURL: tok.TokenURL},
	}
	newBase := func(t Token) oauth2.TokenSource { return cfg.TokenSource(ctx, t.OAuth2Token()) }
	return newPersistingTokenSource(serverName, newBase, tok), nil
}

func sameServer(a, b string) bool {
	return a != "" && strings.TrimRight(a, "/") == strings.TrimRight(strings.TrimSpace(b), "/")
}
