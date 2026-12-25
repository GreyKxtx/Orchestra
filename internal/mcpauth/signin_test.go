package mcpauth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/orchestra/orchestra/internal/oauthtest"
)

func fakeSignIn(t *testing.T, over ...func(http.Handler) http.Handler) (serverURL string) {
	t.Helper()
	isolateHome(t)
	as := oauthtest.NewFakeAuthorizationServer(oauthtest.Config{
		RegistrationConfig: &oauthtest.RegistrationConfig{DynamicClientRegistrationEnabled: true},
	})
	as.Start(t)
	return newFakeOAuthProtectedMCPServer(t, as, over...)
}

// signIn runs Login with the browser that visit is.
func signIn(t *testing.T, server string, visit func(authURL, redirect, state string)) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return Login(ctx, LoginConfig{ServerName: "fake", ServerURL: server, OpenURL: func(u string) error {
		p, err := url.Parse(u)
		if err != nil {
			return err
		}
		go visit(u, p.Query().Get("redirect_uri"), p.Query().Get("state"))
		return nil
	}})
}

// said is the answer of the loopback page.
func said(t *testing.T, u string) (int, string) {
	resp, err := http.Get(u)
	if err != nil {
		t.Errorf("no answer: %v", err)
		return 0, ""
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

// Whatever else knocks at the port, a favicon or a page that made a redirect
// up, neither ends the sign-in nor is taken for its answer; and the real one
// may be opened twice.
func TestLogin_OnlyItsOwnAnswerCounts(t *testing.T) {
	server := fakeSignIn(t)
	visited := make(chan struct{})
	err := signIn(t, server, func(authURL, redirect, state string) {
		defer close(visited)
		for _, other := range []string{"favicon.ico", "?code=made-up&state=other", "?error=access_denied", "?code=made-up", "?state=" + url.QueryEscape(state)} {
			if status, body := said(t, redirect+other); status < 400 || strings.Contains(strings.ToLower(body), "successful") {
				t.Errorf("%s is answered with %d %q", other, status, body)
			}
		}
		if status, _ := said(t, authURL); status != http.StatusOK {
			t.Errorf("the real answer: %d", status)
		}
	})
	<-visited
	if err != nil {
		t.Fatal(err)
	}
	if tok, err := LoadToken("fake"); err != nil || tok.AccessToken == "" || tok.Server != server {
		t.Fatalf("stored for %q, %v", tok.Server, err)
	}
}

func TestLogin_ARefusalInTheBrowserIsSaid(t *testing.T) {
	server := fakeSignIn(t)
	visited := make(chan struct{})
	err := signIn(t, server, func(_, redirect, state string) {
		defer close(visited)
		_, body := said(t, redirect+"?error=access_denied&error_description="+url.QueryEscape("not\nyou\u202e")+"&state="+url.QueryEscape(state))
		if strings.Contains(strings.ToLower(body), "successful") {
			t.Errorf("the page says %q", body)
		}
	})
	<-visited
	if err == nil || !strings.Contains(err.Error(), "access_denied") || strings.ContainsAny(err.Error(), "\n\u202e") {
		t.Fatalf("err = %q", err)
	}
	if _, err := LoadToken("fake"); !errors.Is(err, ErrNoToken) {
		t.Fatalf("something was stored: %v", err)
	}
}

func TestLogin_EndsWhenItIsCancelled(t *testing.T) {
	server := fakeSignIn(t)
	ctx, cancel := context.WithCancel(context.Background())
	redirect := ""
	err := Login(ctx, LoginConfig{ServerName: "fake", ServerURL: server, OpenURL: func(u string) error {
		p, _ := url.Parse(u)
		redirect = p.Query().Get("redirect_uri")
		cancel()
		return nil
	}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if resp, err := http.Get(redirect); err == nil {
		resp.Body.Close()
		t.Fatal("the port is still open")
	}
}

// The address comes from the server: only a web page is handed to the browser.
func TestLogin_OpensOnlyAWebAddress(t *testing.T) {
	for _, bad := range []string{"file:///c:/windows/x.exe", "javascript:alert(1)", "ms-settings:", "//x", ""} {
		r := &codeReceiver{openURL: func(u string) error { t.Errorf("opened %q", u); return nil }}
		if err := r.open(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

// What the sign-in server answers may hold what it was sent, or what it gave.
func TestLogin_NoSecretInTheReason(t *testing.T) {
	for name, answer := range map[string]struct {
		register, token int
		body            string
	}{
		"the token is refused":       {201, 400, `{"error":"invalid_grant","error_description":"code made-up-code verifier","access_token":"made-up-access"}`},
		"the token cannot be read":   {201, 200, `{"access_token":"made-up-access",`},
		"no client":                  {500, 200, `{"client_secret":"made-up-secret"}`},
		"a client that has no sense": {201, 200, `{"client_secret":"made-up-secret",`},
	} {
		t.Run(name, func(t *testing.T) {
			isolateHome(t)
			mux := http.NewServeMux()
			ts := httptest.NewServer(mux)
			t.Cleanup(ts.Close)
			mux.HandleFunc("/mcp", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
			mux.HandleFunc("/register", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(answer.register)
				if strings.Contains(answer.body, "client_secret") {
					_, _ = io.WriteString(w, answer.body)
					return
				}
				_, _ = io.WriteString(w, `{"client_id":"c","client_secret":"made-up-secret","token_endpoint_auth_method":"client_secret_post"}`)
			})
			mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(answer.token)
				_, _ = io.WriteString(w, answer.body)
			})
			err := signIn(t, ts.URL+"/mcp", func(_, redirect, state string) {
				if resp, err := http.Get(redirect + "?code=made-up-code&state=" + url.QueryEscape(state)); err == nil {
					resp.Body.Close()
				}
			})
			if err == nil || strings.Contains(err.Error(), "made-up") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// A server that lets anybody in has given no token: that is no sign-in.
func TestLogin_AServerThatAsksForNoneIsSaid(t *testing.T) {
	isolateHome(t)
	srv := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "open", Version: "1"}, nil)
	ts := httptest.NewServer(mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return srv }, nil))
	t.Cleanup(ts.Close)
	err := signIn(t, ts.URL, func(string, string, string) { t.Error("a browser was opened") })
	if err == nil || !strings.Contains(err.Error(), "did not ask") {
		t.Fatalf("err = %v", err)
	}
}

// A sign-in is for the address it was made at.
func TestTokenSourceFor_AnotherAddressIsAskedToSignIn(t *testing.T) {
	isolateHome(t)
	const at = "https://mcp.example.com/mcp"
	for stored, ok := range map[string]bool{at: true, at + "/": true, "https://other.example.com/mcp": false, "": false} {
		if err := SaveToken("linear", Token{Server: stored, AccessToken: "made-up-access", Expiry: time.Now().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		_, err := TokenSourceFor(context.Background(), "linear", at)
		if (err == nil) != ok || !ok && !errors.Is(err, ErrNotAuthenticated) {
			t.Errorf("stored for %q: %v", stored, err)
		}
	}
}
