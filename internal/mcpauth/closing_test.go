package mcpauth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// deafAtTheEnd is a server behind a sign-in that never answers a DELETE: the
// end of a session.
func deafAtTheEnd(t *testing.T) (string, <-chan struct{}) {
	t.Helper()
	asked, gone := make(chan struct{}, 9), make(chan struct{})
	server := fakeSignIn(t, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodDelete {
				asked <- struct{}{}
				<-gone
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	t.Cleanup(func() { close(gone) })
	return server, asked
}

// A person who has signed in is signed in, whatever the server does at the end
// of the session; and nothing of the sign-in is left.
func TestLogin_EndsWhenTheServerDoesNotAnswerTheEnd(t *testing.T) {
	for name, cancelled := range map[string]bool{"by its own limit": false, "with its context": true} {
		t.Run(name, func(t *testing.T) {
			server, asked := deafAtTheEnd(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			redirect, done := "", make(chan error, 1)
			go func() {
				done <- Login(ctx, LoginConfig{ServerName: "fake", ServerURL: server, OpenURL: func(u string) error {
					p, _ := url.Parse(u)
					redirect = p.Query().Get("redirect_uri")
					go func() {
						if resp, err := http.Get(u); err == nil {
							resp.Body.Close()
						}
					}()
					return nil
				}})
			}()
			select {
			case <-asked:
			case err := <-done:
				t.Fatalf("it ended before the session did: %v", err)
			case <-time.After(20 * time.Second):
				t.Fatal("the session is not ended")
			}
			limit := 10 * time.Second
			if cancelled {
				cancel()
				limit = 1500 * time.Millisecond
			}
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("signed in, and told %v", err)
				}
			case <-time.After(limit):
				t.Fatal("the sign-in does not end")
			}
			if _, err := LoadToken("fake"); err != nil {
				t.Errorf("no token: %v", err)
			}
			if resp, err := http.Get(redirect); err == nil {
				resp.Body.Close()
				t.Error("the port is still open")
			}
		})
	}
}

// A token that cannot be kept is no sign-in, and the reason is ours.
func TestLogin_ATokenThatIsNotStoredIsSaid(t *testing.T) {
	server := fakeSignIn(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".orchestra"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err = signIn(t, server, func(authURL, _, _ string) { said(t, authURL) })
	var why *LoginError
	if !errors.As(err, &why) || why.Code != FailedNotSaved || why.Detail == "" {
		t.Fatalf("%+v %v", why, err)
	}
}
