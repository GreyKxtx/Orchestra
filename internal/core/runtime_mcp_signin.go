package core

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/mcp"
	"github.com/orchestra/orchestra/internal/mcpauth"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// signInWait is how long a person has at the sign-in page.
const signInWait = 5 * time.Minute

// signInPage is how long the server has to say where its sign-in page is.
var signInPage = 30 * time.Second

// signIn is one sign-in to an MCP server, from the press to its end.
type signIn struct {
	id, server string
	cancel     context.CancelFunc
	page       chan string   // the address to open, once
	done       chan struct{} // closed at the end, when err says how
	err        error
}

// signIns are those under way, one for a server, and how the last one of each
// ended. None holds a lock of the core: turns and settings go on.
type signIns struct {
	mu     sync.Mutex
	of     map[string]*signIn
	closed bool
	ended  sync.WaitGroup
}

func (s *signIns) byID(id string) *signIn {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, one := range s.of {
		if one.id == id {
			return one
		}
	}
	return nil
}

// close ends them all; none can start after it.
func (s *signIns) close() {
	s.mu.Lock()
	s.closed = true
	for _, one := range s.of {
		one.cancel()
	}
	s.mu.Unlock()
	s.ended.Wait()
}

// MCPSignIn starts the sign-in to a configured server and answers with the page
// to open. The core opens no browser: the client does, for the person who
// pressed. MCPSignInWait says how it ended.
func (c *Core) MCPSignIn(ctx context.Context, params MCPSignInParams) (*MCPSignInResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return nil, protocol.NewError(protocol.InvalidParams, "name is required", nil)
	}
	at := slices.IndexFunc(c.cfg.MCP.Servers, func(s config.MCPServerConfig) bool { return s.Name == name })
	if at < 0 {
		return nil, protocol.NewError(protocol.InvalidParams, "mcp server not found", map[string]any{"name": name})
	}
	srv := c.cfg.MCP.Servers[at]
	srv.Disabled = false // it is asked all the same
	if err := c.mayStart([]config.MCPServerConfig{srv}, false); err != nil {
		return nil, err
	}
	login, err := mcp.SignInConfig(srv)
	if err != nil {
		return nil, protocol.NewError(protocol.InvalidParams, err.Error(), nil)
	}
	one, err := c.signIns.start(login, c.working())
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	late := time.NewTimer(signInPage)
	defer late.Stop()
	select {
	case page := <-one.page:
		return &MCPSignInResult{ID: one.id, Name: name, URL: page}, nil
	case <-one.done:
		if one.err == nil {
			one.err = errors.New("it ended without a page to sign in at")
		}
		return nil, protocol.NewError(protocol.ExecFailed, one.reason(), nil)
	case <-late.C:
		one.cancel()
		return nil, protocol.NewError(protocol.ExecFailed, "the server did not say in time where to sign in", nil)
	case <-ctx.Done():
		one.cancel()
		return nil, ctx.Err()
	}
}

// start runs the login, in the place of one to the same server; over is called
// when it ends.
func (s *signIns) start(login mcpauth.LoginConfig, over func()) (*signIn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		over()
		return nil, errors.New("the core is closing")
	}
	if s.of == nil {
		s.of = map[string]*signIn{}
	}
	if before := s.of[login.ServerName]; before != nil {
		before.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), signInWait)
	one := &signIn{id: rand.Text(), server: login.ServerName, cancel: cancel, page: make(chan string, 1), done: make(chan struct{})}
	s.of[login.ServerName] = one
	login.OpenURL = func(page string) error { // called once by a login
		one.page <- page
		return nil
	}
	s.ended.Add(1)
	go func() {
		defer s.ended.Done()
		defer over()
		defer cancel()
		one.err = mcpauth.Login(ctx, login)
		close(one.done)
	}()
	return one, nil
}

// reason is why it failed; call it after the end.
func (one *signIn) reason() string {
	if errors.Is(one.err, context.DeadlineExceeded) {
		return "nobody signed in for " + signInWait.String()
	}
	return one.err.Error()
}

func (one *signIn) result() *MCPSignInWaitResult {
	out := &MCPSignInWaitResult{ID: one.id, Name: one.server, State: "signed_in"}
	switch {
	case one.err == nil:
	case errors.Is(one.err, context.Canceled):
		out.State = "cancelled"
	default:
		out.State, out.Error = "failed", one.reason()
	}
	return out
}

func (c *Core) signInOf(id string) (*signIn, error) {
	if one := c.signIns.byID(strings.TrimSpace(id)); one != nil {
		return one, nil
	}
	return nil, protocol.NewError(protocol.InvalidParams, "no such sign-in", nil)
}

// MCPSignInWait answers when the sign-in has ended, at once if it has. The one
// who waits may go: the sign-in goes on.
func (c *Core) MCPSignInWait(ctx context.Context, params MCPSignInWaitParams) (*MCPSignInWaitResult, error) {
	one, err := c.signInOf(params.ID)
	if err != nil {
		return nil, err
	}
	select {
	case <-one.done:
		return one.result(), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// MCPSignInCancel ends a sign-in; one that has ended stays as it did.
func (c *Core) MCPSignInCancel(ctx context.Context, params MCPSignInCancelParams) (*MCPSignInWaitResult, error) {
	one, err := c.signInOf(params.ID)
	if err != nil {
		return nil, err
	}
	one.cancel()
	return c.MCPSignInWait(ctx, MCPSignInWaitParams{ID: one.id})
}

type (
	MCPSignInParams       = wire.MCPSignInParams
	MCPSignInResult       = wire.MCPSignInResult
	MCPSignInWaitParams   = wire.MCPSignInWaitParams
	MCPSignInWaitResult   = wire.MCPSignInWaitResult
	MCPSignInCancelParams = wire.MCPSignInCancelParams
)
