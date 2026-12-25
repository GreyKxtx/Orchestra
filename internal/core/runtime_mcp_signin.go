package core

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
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
	once       sync.Once
}

// end says how it ended; what is said after that changes nothing.
func (one *signIn) end(err error) {
	one.once.Do(func() {
		one.err = err
		close(one.done)
	})
}

// signIns are those under way, one for a server, and how the last one of each
// ended. None holds a lock of the core: turns and settings go on.
type signIns struct {
	mu     sync.Mutex
	of     map[string]*signIn
	closed bool
}

// find is the one with the id; without an id, the last one to the server.
func (s *signIns) find(id, server string) *signIn {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		return s.of[server]
	}
	for _, one := range s.of {
		if one.id == id {
			return one
		}
	}
	return nil
}

// close ends them all, without waiting; none can start after it.
func (s *signIns) close() {
	s.mu.Lock()
	s.closed = true
	for _, one := range s.of {
		one.cancel()
	}
	s.mu.Unlock()
}

// MCPSignIn starts the sign-in to a configured server and answers with the page
// to open, or with why there is none. The core opens no browser: the client does,
// for the person who pressed. MCPSignInWait says how it ended.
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
	none := func(id string, why error) (*MCPSignInResult, error) {
		end := endOfSignIn(id, name, why)
		return &MCPSignInResult{ID: id, Name: name, State: end.State, Code: end.Code, Detail: end.Detail, Error: end.Error}, nil
	}
	login, err := mcp.SignInConfig(srv)
	if err != nil {
		return none("", err)
	}
	one, err := c.signIns.start(login, c.working())
	if err != nil {
		return none("", err)
	}
	late := time.NewTimer(signInPage)
	defer late.Stop()
	select {
	case page := <-one.page:
		return &MCPSignInResult{ID: one.id, Name: name, URL: page}, nil
	case <-one.done:
		return none(one.id, one.err)
	case <-late.C:
		one.end(mcpauth.Failed(mcpauth.FailedNoPage, "the server did not say in time where to sign in", ""))
		one.cancel()
		return none(one.id, one.err)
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
		return nil, mcpauth.Failed(mcpauth.FailedClosing, "the core is closing", "")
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
	go func() {
		defer over()
		defer cancel()
		one.end(mcpauth.Login(ctx, login))
	}()
	return one, nil
}

// endOfSignIn is how one ended, by the error of its login.
func endOfSignIn(id, server string, err error) *MCPSignInWaitResult {
	out := &MCPSignInWaitResult{ID: id, Name: server, State: "signed_in"}
	switch {
	case err == nil:
		return out
	case errors.Is(err, context.Canceled):
		out.State = "cancelled"
		return out
	case errors.Is(err, context.DeadlineExceeded):
		err = mcpauth.Failed(mcpauth.FailedTimeout, fmt.Sprintf("nobody signed in for %s", signInWait), "")
	}
	out.State, out.Code, out.Error = "failed", mcpauth.FailedServer, err.Error()
	if why := (*mcpauth.LoginError)(nil); errors.As(err, &why) {
		out.Code, out.Detail = why.Code, why.Detail
	} else {
		out.Detail = out.Error
	}
	return out
}

func (c *Core) signInOf(id, server string) (*signIn, error) {
	if one := c.signIns.find(strings.TrimSpace(id), strings.TrimSpace(server)); one != nil {
		return one, nil
	}
	return nil, protocol.NewError(protocol.InvalidParams, "no such sign-in", nil)
}

// MCPSignInWait answers when the sign-in has ended, at once if it has. The one
// who waits may go: the sign-in goes on.
func (c *Core) MCPSignInWait(ctx context.Context, params MCPSignInWaitParams) (*MCPSignInWaitResult, error) {
	one, err := c.signInOf(params.ID, "")
	if err != nil {
		return nil, err
	}
	select {
	case <-one.done:
		return endOfSignIn(one.id, one.server, one.err), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// MCPSignInCancel ends a sign-in; one that has ended stays as it did. Before
// there is an id to name it by, its server does.
func (c *Core) MCPSignInCancel(ctx context.Context, params MCPSignInCancelParams) (*MCPSignInWaitResult, error) {
	one, err := c.signInOf(params.ID, params.Name)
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
