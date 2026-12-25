package mcpauth

import (
	"context"
	"errors"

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
// stored yet.
func TokenSourceFor(ctx context.Context, serverName string) (oauth2.TokenSource, error) {
	tok, err := LoadToken(serverName)
	if err != nil {
		if errors.Is(err, ErrNoToken) {
			return nil, NeedsSignIn(serverName)
		}
		return nil, err
	}

	cfg := &oauth2.Config{
		ClientID:     tok.ClientID,
		ClientSecret: tok.ClientSecret,
		Endpoint:     oauth2.Endpoint{TokenURL: tok.TokenURL},
	}
	newBase := func(t Token) oauth2.TokenSource { return cfg.TokenSource(ctx, t.OAuth2Token()) }
	return newPersistingTokenSource(serverName, newBase, tok), nil
}
