package llmauth

import (
	"context"
	"fmt"
	"strings"

	"github.com/orchestra/orchestra/internal/authstore"
	"github.com/orchestra/orchestra/llm"
)

// Attach resolves cfg.Auth into cfg.TokenSource. It is a no-op when the
// provider has no auth block.
//
// A provider configured for OAuth but not yet logged into still attaches
// successfully: the error is deferred into the token source itself, so it
// surfaces at request time where it can name the login command. Failing here
// instead would break every unrelated command at config load -- including
// the `orchestra auth login` that fixes it.
//
// also are the other names its login may be stored under (Slot).
func Attach(ctx context.Context, name string, cfg *llm.LLMConfig, also ...string) error {
	if cfg == nil || cfg.Auth == nil {
		return nil
	}
	if err := cfg.Auth.Validate(); err != nil {
		return fmt.Errorf("provider %q: %w", name, err)
	}
	if len(cfg.Auth.TokenCommand) > 0 {
		cfg.TokenSource = newCommandTokenSource(name, cfg.Auth.TokenCommand, cfg.Auth.EffectiveTokenCommandTTL())
		return nil
	}

	src, err := TokenSourceFor(ctx, Slot(*cfg.Auth.OAuth, append([]string{name}, also...)...), *cfg.Auth.OAuth)
	if err != nil {
		deferred := err
		cfg.TokenSource = func() (string, error) { return "", deferred }
		return nil
	}
	cfg.TokenSource = src
	return nil
}

// Slot is the one of names the login of oc is stored under: the first that
// holds a token of the same client at the same token endpoint, else the first.
// The auth block of a provider is under llm while the provider is in use and
// under its own name when it is not, and the login is one all the while.
func Slot(oc llm.OAuthConfig, names ...string) string {
	for _, name := range names {
		if tok, err := authstore.Load(Namespace, name); err == nil &&
			tok.ClientID == strings.TrimSpace(oc.ClientID) && tok.TokenURL == strings.TrimSpace(oc.TokenURL) {
			return name
		}
	}
	return names[0]
}
