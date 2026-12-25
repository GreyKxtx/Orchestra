package llmauth

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
// name is the provider's, also for the llm block: a login belongs to the
// provider it was made for.
func Attach(ctx context.Context, name string, cfg *llm.LLMConfig) error {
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

	src, err := TokenSourceFor(ctx, name, *cfg.Auth.OAuth)
	if err != nil {
		deferred := err
		cfg.TokenSource = func() (string, error) { return "", deferred }
		return nil
	}
	cfg.TokenSource = src
	return nil
}

// mainSlot is where the login of the llm block was stored, whoever the provider.
const mainSlot = "llm"

// slots are the names a login of the provider may be stored under.
func slots(provider string) []string {
	provider = strings.TrimSpace(provider)
	out := []string{strings.ToLower(provider)}
	for _, name := range []string{provider, mainSlot} {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// Stored is the login made for the provider and the name it is stored under.
// authstore.ErrNoToken when there is none; one that does not say whose it is
// is not guessed at.
func Stored(provider string) (authstore.Token, string, error) {
	var failed error
	for _, slot := range slots(provider) {
		tok, err := authstore.Load(Namespace, slot)
		if err == nil && strings.EqualFold(tok.Provider, strings.TrimSpace(provider)) {
			return tok, slot, nil
		}
		if err != nil && !errors.Is(err, authstore.ErrNoToken) && slot != mainSlot && failed == nil {
			failed = err
		}
	}
	if failed != nil {
		return authstore.Token{}, "", failed
	}
	return authstore.Token{}, "", authstore.ErrNoToken
}

// FromBefore reports whether a login of the same client is stored that does
// not say which provider it was made for, as they were before they had to.
func FromBefore(provider string, oc llm.OAuthConfig) bool {
	return slices.ContainsFunc(slots(provider), func(slot string) bool {
		tok, err := authstore.Load(Namespace, slot)
		return err == nil && tok.Provider == "" && !anotherClient(tok, oc)
	})
}

func anotherClient(tok authstore.Token, oc llm.OAuthConfig) bool {
	other := func(stored, configured string) bool {
		return stored != "" && strings.TrimSpace(configured) != "" && stored != strings.TrimSpace(configured)
	}
	return other(tok.ClientID, oc.ClientID) || other(tok.TokenURL, oc.TokenURL)
}

// Logout deletes the login made for the provider. Idempotent.
func Logout(provider string) error {
	for _, slot := range slots(provider) {
		tok, err := authstore.Load(Namespace, slot)
		if err != nil && slot == mainSlot || err == nil && !strings.EqualFold(tok.Provider, strings.TrimSpace(provider)) && (tok.Provider != "" || slot == mainSlot) {
			continue // another's, or nobody knows whose
		}
		if err := authstore.Delete(Namespace, slot); err != nil {
			return err
		}
	}
	return nil
}
