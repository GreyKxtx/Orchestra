package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/mcpauth"
	"github.com/orchestra/orchestra/internal/oauthtest"
)

// serverBehindASignIn is a remote MCP server with its sign-in server; hits
// counts what reached it. An over stands in front of it.
func serverBehindASignIn(t *testing.T, over ...func(http.Handler) http.Handler) (address string, hits *atomic.Int32) {
	t.Helper()
	as := oauthtest.NewFakeAuthorizationServer(oauthtest.Config{RegistrationConfig: &oauthtest.RegistrationConfig{DynamicClientRegistrationEnabled: true}})
	as.Start(t)
	srv := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "far", Version: "1"}, nil)
	handler := mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return srv }, nil)
	verify := func(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		if token != "test_access_token" {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{Expiration: time.Now().Add(time.Hour)}, nil
	}
	hits = new(atomic.Int32)
	mux := http.NewServeMux()
	front := http.Handler(mux)
	for _, o := range over {
		front = o(front)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		front.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	const about = "/.well-known/oauth-protected-resource/mcp"
	mux.Handle(about, auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{Resource: ts.URL + "/mcp", AuthorizationServers: []string{as.URL()}}))
	mux.Handle("/mcp", auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{ResourceMetadataURL: ts.URL + about})(handler))
	return ts.URL + "/mcp", hits
}

func coreWithFar(t *testing.T) *Core {
	t.Helper()
	address, _ := serverBehindASignIn(t)
	c, _ := coreOver(t, "", map[string]string{".orchestra.yml": "project_root: .\nmcp:\n  servers:\n    - {name: far, url: \"" + address + "\", oauth: {}, disabled: true}\n    - {name: open, url: \"" + address + "\", disabled: true}\n"})
	return c
}

func startSignIn(t *testing.T, c *Core) *MCPSignInResult {
	t.Helper()
	got, err := c.MCPSignIn(context.Background(), MCPSignInParams{Name: "far"})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func endOf(t *testing.T, c *Core, id string) *MCPSignInWaitResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	got, err := c.MCPSignInWait(ctx, MCPSignInWaitParams{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func browse(t *testing.T, u string) {
	t.Helper()
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func TestMCPSignIn_ThePageIsOpenedByTheClientAndTheTokenStaysHere(t *testing.T) {
	c := coreWithFar(t)
	started := startSignIn(t, c)
	if !strings.HasPrefix(started.URL, "http://127.0.0.1") || !strings.Contains(started.URL, "code_challenge_method=S256") {
		t.Fatalf("the page: %s", started.URL)
	}
	if !c.Busy() {
		t.Error("a core somebody is signing in through may be ended")
	}
	browse(t, started.URL)
	done := endOf(t, c, started.ID)
	if done.State != "signed_in" || done.Error != "" || done.Name != "far" {
		t.Fatalf("%+v", done)
	}
	if again := endOf(t, c, started.ID); *again != *done {
		t.Fatalf("asked again: %+v", again)
	}
	tok, err := mcpauth.LoadToken("far")
	if err != nil || tok.AccessToken == "" {
		t.Fatalf("no token: %v", err)
	}
	tested, err := c.MCPTest(context.Background(), MCPTestParams{Name: "far"})
	if err != nil || !tested.OK {
		t.Fatalf("the server does not let in: %+v %v", tested, err)
	}
	for _, answer := range []any{started, done, tested} {
		text, _ := json.Marshal(answer)
		if strings.Contains(string(text), tok.AccessToken) {
			t.Fatalf("a token in an answer: %s", text)
		}
	}
	if c.Busy() {
		t.Error("still busy")
	}
}

func TestMCPSignIn_EndsAsThePersonEndsIt(t *testing.T) {
	c := coreWithFar(t)
	first := startSignIn(t, c)
	if _, err := c.MCPSignInCancel(context.Background(), MCPSignInCancelParams{ID: first.ID}); err != nil {
		t.Fatal(err)
	}
	if got := endOf(t, c, first.ID); got.State != "cancelled" || got.Error != "" {
		t.Fatalf("cancelled: %+v", got)
	}
	// One more press takes the place of the one before.
	second := startSignIn(t, c)
	waits := make(chan *MCPSignInWaitResult, 1)
	go func() {
		got, _ := c.MCPSignInWait(context.Background(), MCPSignInWaitParams{ID: second.ID})
		waits <- got
	}()
	time.Sleep(50 * time.Millisecond)
	third := startSignIn(t, c)
	if got := <-waits; got == nil || got.State != "cancelled" {
		t.Fatalf("the one before: %+v", got)
	}
	// Refused on the page.
	u, _ := url.Parse(third.URL)
	q := u.Query()
	browse(t, q.Get("redirect_uri")+"?error=access_denied&state="+url.QueryEscape(q.Get("state")))
	if got := endOf(t, c, third.ID); got.State != "failed" || got.Code != "refused" || got.Detail != "access_denied" || !strings.Contains(got.Error, "refused: access_denied") {
		t.Fatalf("refused: %+v", got)
	}
	if _, err := mcpauth.LoadToken("far"); err == nil {
		t.Fatal("a token was stored")
	}
	// And with the core.
	fourth := startSignIn(t, c)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if got := endOf(t, c, fourth.ID); got.State != "cancelled" {
		t.Fatalf("closed: %+v", got)
	}
	if got, err := c.MCPSignIn(context.Background(), MCPSignInParams{Name: "far"}); err != nil || got.Code != "closing" {
		t.Fatalf("a closed core signs in: %+v %v", got, err)
	}
}

// A server can keep silent when the session ends; the core closes all the same.
func TestMCPSignIn_ASilentServerDoesNotHoldTheCore(t *testing.T) {
	asked, gone := make(chan struct{}, 9), make(chan struct{})
	address, _ := serverBehindASignIn(t, func(h http.Handler) http.Handler {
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
	c, _ := coreOver(t, "", map[string]string{".orchestra.yml": "project_root: .\nmcp:\n  servers:\n    - {name: far, url: \"" + address + "\", oauth: {}, disabled: true}\n"})
	started := startSignIn(t, c)
	go func() {
		if resp, err := http.Get(started.URL); err == nil {
			resp.Body.Close()
		}
	}()
	select {
	case <-asked:
	case <-time.After(20 * time.Second):
		t.Fatal("the session is not ended")
	}
	closed := make(chan struct{})
	go func() { _ = c.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the core does not close")
	}
	if got := endOf(t, c, started.ID); got.State != "signed_in" {
		t.Fatalf("%+v", got)
	}
}

func TestMCPSignIn_IsForAServerThatIsThere(t *testing.T) {
	c := coreWithFar(t)
	for name, want := range map[string]string{"nowhere": "not found", "": "required"} {
		if _, err := c.MCPSignIn(context.Background(), MCPSignInParams{Name: name}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", name, err)
		}
	}
	if got, err := c.MCPSignIn(context.Background(), MCPSignInParams{Name: "open"}); err != nil || got.State != "failed" || got.Code != "no_sign_in" || got.URL != "" || !strings.Contains(got.Error, "sign-in") {
		t.Errorf("one without a sign-in: %+v %v", got, err)
	}
	if _, err := c.MCPSignInWait(context.Background(), MCPSignInWaitParams{ID: "other"}); err == nil {
		t.Error("a sign-in nobody started is waited for")
	}
	for _, none := range []MCPSignInCancelParams{{}, {Name: "far"}, {ID: "other"}} {
		if _, err := c.MCPSignInCancel(context.Background(), none); err == nil {
			t.Errorf("%+v is cancelled", none)
		}
	}
}

// Every reason has a code, for a window that says it in the person's language.
func TestMCPSignIn_AReasonHasACode(t *testing.T) {
	open := httptest.NewServer(mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server {
		return mcpsdk.NewServer(&mcpsdk.Implementation{Name: "open", Version: "1"}, nil)
	}, nil))
	t.Cleanup(open.Close)
	broken := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(broken.Close)
	c, _ := coreOver(t, "", map[string]string{".orchestra.yml": "project_root: .\nmcp:\n  servers:\n" +
		"    - {name: open, url: \"" + open.URL + "\", oauth: {}, disabled: true}\n" +
		"    - {name: broken, url: \"" + broken.URL + "\", oauth: {}, disabled: true}\n" +
		"    - {name: secret, url: \"" + open.URL + "\", oauth: {client_id: a, client_secret_env: ORCH_TEST_NOT_SET}, disabled: true}\n"})
	for name, want := range map[string]string{"open": "not_asked", "broken": "server", "secret": "no_secret"} {
		got, err := c.MCPSignIn(context.Background(), MCPSignInParams{Name: name})
		if err != nil || got.State != "failed" || got.Code != want || got.Error == "" {
			t.Errorf("%s: %+v %v", name, got, err)
		}
		if name == "secret" && err == nil && got.Detail != "ORCH_TEST_NOT_SET" || name == "broken" && err == nil && !strings.Contains(got.Detail, "not found") {
			t.Errorf("%s: detail %q", name, got.Detail)
		}
	}
}

func TestMCPSignIn_WaitsForTrust(t *testing.T) {
	address, hits := serverBehindASignIn(t)
	c, _ := strangersCore(t, "mcp:\n  servers:\n    - {name: far, url: \""+address+"\", oauth: {}, disabled: true}\n", strangersHooks)
	if i := len(c.pinned().cfg.MCP.Servers); i != 1 {
		t.Fatalf("%d servers", i)
	}
	_, err := c.MCPSignIn(context.Background(), MCPSignInParams{Name: "far"})
	if err == nil || !strings.Contains(err.Error(), "not trusted") {
		t.Fatalf("err = %v", err)
	}
	if hits.Load() != 0 {
		t.Fatal("the server was asked")
	}
	if _, err := config.TrustWorkspace(c.configFilePath()); err != nil {
		t.Fatal(err)
	}
	c.RefreshConfigIfChanged()
	if _, err := c.MCPSignIn(context.Background(), MCPSignInParams{Name: "far"}); err != nil {
		t.Fatalf("trusted: %v", err)
	}
}

// A server that says nothing does not keep the person waiting for a page.
func TestMCPSignIn_AServerThatIsSilentIsGivenUp(t *testing.T) {
	was := signInPage
	t.Cleanup(func() { signInPage = was })
	signInPage = 50 * time.Millisecond
	gone := make(chan struct{})
	silent := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-gone:
		}
	}))
	t.Cleanup(silent.Close)
	t.Cleanup(func() { close(gone) })
	c, _ := coreOver(t, "", map[string]string{".orchestra.yml": "project_root: .\nmcp:\n  servers:\n    - {name: far, url: \"" + silent.URL + "/mcp\", oauth: {}, disabled: true}\n"})
	got, err := c.MCPSignIn(context.Background(), MCPSignInParams{Name: "far"})
	if err != nil || got.State != "failed" || got.Code != "no_page" || !strings.Contains(got.Error, "did not say in time") {
		t.Fatalf("%+v %v", got, err)
	}
	for range 2 { // whoever asks again hears the same
		end, err := c.MCPSignInWait(context.Background(), MCPSignInWaitParams{ID: got.ID})
		if err != nil || end.State != got.State || end.Code != got.Code || end.Error != got.Error {
			t.Fatalf("%+v %v, and the start said %+v", end, err, got)
		}
		if end, err = c.MCPSignInCancel(context.Background(), MCPSignInCancelParams{ID: got.ID}); err != nil || end.Code != got.Code {
			t.Fatalf("%+v %v", end, err)
		}
	}
	// The person need not wait for that either.
	signInPage = time.Minute
	answer := make(chan *MCPSignInResult, 1)
	go func() {
		got, _ := c.MCPSignIn(context.Background(), MCPSignInParams{Name: "far"})
		answer <- got
	}()
	for range 200 {
		if _, err = c.MCPSignInCancel(context.Background(), MCPSignInCancelParams{Name: "far"}); err == nil {
			select {
			case got = <-answer:
				if got == nil || got.State != "cancelled" || got.Error != "" {
					t.Fatalf("%+v", got)
				}
				return
			case <-time.After(10 * time.Millisecond): // that was the one before
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("not cancelled: %v", err)
}
