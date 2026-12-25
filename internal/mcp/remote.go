package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/orchestra/orchestra/internal/mcpauth"
	"github.com/orchestra/orchestra/internal/toolspec"
)

// Remote MCP servers speak Streamable HTTP rather than stdio. The protocol
// side of that — era detection, session ids, SSE framing, reconnects, version
// negotiation across five spec revisions — is delegated to the official SDK;
// this file is the adapter that makes such a server look like the stdio
// Client the Manager already knows how to drive.

// RemoteConfig describes one remote MCP server.
type RemoteConfig struct {
	Name string
	URL  string
	// BearerTokenEnv names the environment variable holding the token sent as
	// `Authorization: Bearer …`. The token itself never lives in the config
	// file, which is committed. Mutually exclusive with OAuth (enforced by
	// config.validateMCP at load time).
	BearerTokenEnv string
	Headers        map[string]string
	// OAuth selects OAuth 2.1 authorization (via internal/mcpauth) instead
	// of BearerTokenEnv. The client id, secret, and scopes used to obtain
	// the token were already resolved by `orchestra mcp login`; at connect
	// time all this needs is the server name to look up the stored token.
	OAuth bool
}

// RemoteClient is an MCP server reached over Streamable HTTP.
type RemoteClient struct {
	name    string
	session *mcpsdk.ClientSession
	life    mcpauth.Life // of its requests

	mu           sync.Mutex
	tools        []MCPTool
	allowedTools []string
	lastErr      string

	callTimeout time.Duration
	done        chan struct{}
}

// authTransport attaches the bearer token and any static headers.
type authTransport struct {
	base    http.RoundTripper
	token   string
	headers map[string]string
}

func (t *authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Clone: RoundTrippers must not mutate the caller's request.
	r := req.Clone(req.Context())
	for k, v := range t.headers {
		r.Header.Set(k, v)
	}
	if t.token != "" {
		r.Header.Set("Authorization", "Bearer "+t.token)
	}
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(r)
}

// StartRemote connects to a remote MCP server and lists its tools.
func StartRemote(ctx context.Context, cfg RemoteConfig, opts StartOptions) (*RemoteClient, error) {
	name := strings.TrimSpace(cfg.Name)
	if name == "" {
		return nil, fmt.Errorf("mcp remote: server name is required")
	}
	endpoint := strings.TrimSpace(cfg.URL)
	if endpoint == "" {
		return nil, fmt.Errorf("mcp remote %q: url is required", name)
	}

	transport := &mcpsdk.StreamableClientTransport{Endpoint: endpoint}
	web := &http.Client{Transport: http.DefaultTransport}

	if cfg.OAuth {
		handler, err := mcpauth.NewOAuthHandler(ctx, name, endpoint)
		if err != nil {
			return nil, fmt.Errorf("mcp remote %q: %w", name, err)
		}
		transport.OAuthHandler = handler
	} else {
		var token string
		if env := strings.TrimSpace(cfg.BearerTokenEnv); env != "" {
			token = strings.TrimSpace(os.Getenv(env))
			if token == "" {
				return nil, fmt.Errorf("mcp remote %q: bearer_token_env %q is empty or unset", name, env)
			}
		}
		web = &http.Client{
			Transport: &authTransport{token: token, headers: cfg.Headers},
			// Never carry the token to a different host across a redirect.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) > 0 && req.URL.Host != via[0].URL.Host {
					req.Header.Del("Authorization")
				}
				if len(via) >= 10 {
					return fmt.Errorf("stopped after 10 redirects")
				}
				return nil
			},
		}
	}

	// The session outlives ctx, a start that was given up does not.
	life := mcpauth.NewLife(context.Background())
	started := context.AfterFunc(ctx, life.End)
	web.Transport = life.Over(web.Transport)
	transport.HTTPClient = web

	// The SDK advertises sampling/elicitation capabilities from the presence of
	// these handlers, so leaving them nil when the server is not opted in is
	// both the refusal and the (absent) promise. The handlers themselves go
	// through the same newInboundHandler as stdio: one gate, one set of rules,
	// whatever the transport.
	given := remoteSecrets(cfg)
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "orchestra", Version: "vnext"},
		remoteClientOptions(name, opts.Inbound))
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		life.End()
		return nil, fmt.Errorf("mcp remote %q: connect %s: %w", name, given.hide(endpoint), given.hideIn(err))
	}

	c := &RemoteClient{
		name:        name,
		session:     session,
		life:        life,
		callTimeout: opts.CallTimeout,
		done:        make(chan struct{}),
	}
	err = c.refreshTools(ctx)
	if err == nil && !started() {
		err = ctx.Err()
	}
	if err != nil {
		_ = life.Close(session)
		return nil, fmt.Errorf("mcp remote %q: tools/list: %w", name, given.hideIn(err))
	}

	// Wait returns when the connection closes, from either side.
	go func() {
		_ = session.Wait()
		close(c.done)
	}()

	return c, nil
}

func (c *RemoteClient) refreshTools(ctx context.Context) error {
	res, err := c.session.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	tools := toolsFromRemote(c.name, res.Tools)
	c.mu.Lock()
	c.tools = tools
	c.mu.Unlock()
	return nil
}

// toolsFromRemote is a remote server's list as both transports keep it.
func toolsFromRemote(server string, listed []*mcpsdk.Tool) []MCPTool {
	tools := make([]MCPTool, 0, len(listed))
	for _, t := range listed {
		if t == nil {
			continue
		}
		var schema json.RawMessage
		if t.InputSchema != nil {
			if raw, mErr := json.Marshal(t.InputSchema); mErr == nil {
				schema = raw
			}
		}
		tool := MCPTool{Name: t.Name, Description: t.Description, InputSchema: schema}
		tool.Annotations.ReadOnlyHint = t.Annotations != nil && t.Annotations.ReadOnlyHint
		tools = append(tools, tool)
	}
	return plainlyNamed(server, tools)
}

// SetAllowedTools restricts which tools this server exposes.
func (c *RemoteClient) SetAllowedTools(names []string) {
	c.mu.Lock()
	c.allowedTools = names
	c.mu.Unlock()
}

// Tools returns the advertised tools, filtered by the per-server allowlist.
func (c *RemoteClient) Tools() []MCPTool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.allowedTools) == 0 {
		return c.tools
	}
	out := make([]MCPTool, 0, len(c.tools))
	for _, t := range c.tools {
		if toolNameAllowed(c.allowedTools, t.Name) {
			out = append(out, t)
		}
	}
	return out
}

// AllToolNames returns every discovered tool, ignoring the allowlist, so the
// settings UI can offer to re-enable one.
func (c *RemoteClient) AllToolNames() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.tools) == 0 {
		return nil
	}
	out := make([]string, 0, len(c.tools))
	for _, t := range c.tools {
		out = append(out, t.Name)
	}
	return out
}

// ServerName returns the configured name of this server.
func (c *RemoteClient) ServerName() string { return c.name }

// IsDead reports whether the session has closed.
func (c *RemoteClient) IsDead() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// StderrTail returns the last connection error. A remote server has no stderr;
// the Manager uses this for the same purpose — explaining why it went away.
func (c *RemoteClient) StderrTail() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastErr
}

// Call invokes a tool and returns the combined text output.
func (c *RemoteClient) Call(ctx context.Context, toolName string, arguments json.RawMessage) (string, error) {
	text, _, err := c.CallRich(ctx, toolName, arguments)
	return text, err
}

// CallRich is Call plus any images the server returned. Callers that can show
// the model a picture use this; Call stays for the ones that cannot.
func (c *RemoteClient) CallRich(ctx context.Context, toolName string, arguments json.RawMessage) (string, []MCPImage, error) {
	c.mu.Lock()
	allowed := c.allowedTools
	c.mu.Unlock()
	if !toolNameAllowed(allowed, toolName) {
		return "", nil, fmt.Errorf("mcp tool %q is not in this server's allowed_tools list", toolName)
	}
	if c.callTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.callTimeout)
		defer cancel()
	}

	var args any
	if len(arguments) > 0 {
		if err := json.Unmarshal(arguments, &args); err != nil {
			return "", nil, fmt.Errorf("mcp tool %q: arguments are not valid JSON: %w", toolName, err)
		}
	}

	res, err := c.session.CallTool(ctx, &mcpsdk.CallToolParams{Name: toolName, Arguments: args})
	if err != nil {
		c.mu.Lock()
		c.lastErr = err.Error()
		c.mu.Unlock()
		return "", nil, c.serverSaid(err)
	}

	var out strings.Builder
	var images []MCPImage
	dropped := 0
	for _, item := range res.Content {
		switch v := item.(type) {
		case *mcpsdk.TextContent:
			out.WriteString(v.Text)
		case *mcpsdk.ImageContent:
			// The SDK hands this one over already decoded, unlike the stdio
			// path where it arrives as a base64 string.
			if len(v.Data) == 0 {
				dropped++
				continue
			}
			mime := strings.TrimSpace(v.MIMEType)
			if mime == "" {
				mime = "image/png"
			}
			images = append(images, MCPImage{Data: v.Data, MIME: mime})
		case *mcpsdk.ResourceLink:
			out.WriteString(resourceLinkText(v.Name, v.URI, v.MIMEType, v.Description))
		case *mcpsdk.EmbeddedResource:
			if v.Resource == nil {
				dropped++
				continue
			}
			out.WriteString(embeddedResourceText(v.Resource.URI, v.Resource.MIMEType, v.Resource.Text, len(v.Resource.Blob)))
		default:
			dropped++
		}
	}
	// Same contract as the stdio client: a structured-only answer is the answer,
	// and what could not be carried is said rather than left for the model to
	// assume the text was the whole of it.
	if strings.TrimSpace(out.String()) == "" && res.StructuredContent != nil {
		if b, err := json.Marshal(res.StructuredContent); err == nil {
			out.Write(b)
		}
	}
	if dropped > 0 {
		out.WriteString(droppedNotice(dropped))
	}
	if res.IsError {
		return "", nil, &toolspec.ForeignError{Err: fmt.Errorf("mcp tool error: %s", out.String())}
	}
	return out.String(), images, nil
}

// Close ends the session, whether the server answers or not.
func (c *RemoteClient) Close() error {
	if c == nil || c.session == nil {
		return nil
	}
	return c.life.Close(c.session)
}

// toolNameAllowed reports whether a bare tool name passes an allowlist.
// Empty allowlist means everything is allowed. Patterns use path.Match globs.
func toolNameAllowed(allowed []string, name string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, pat := range allowed {
		if pat == name {
			return true
		}
		if ok, _ := path.Match(pat, name); ok {
			return true
		}
	}
	return false
}

// serverSaid tells an error of the connection from one that has the server's
// text. The SDK does not: it answers for a refused connection or a busy gateway
// with its own errors in the type of the server's (rejected by transport), and
// quotes earlier errors, a redirect's address or a session id in its text. So
// what is recognised as the connection's is said again in our words, and all
// else is the server's.
func (c *RemoteClient) serverSaid(err error) error {
	if errors.Is(err, mcpauth.ErrNotAuthenticated) && !answered(err) {
		return mcpauth.NeedsSignIn(c.name)
	}
	if text := connectionError(err); text != "" {
		return fmt.Errorf("mcp server %q %s", c.name, text)
	}
	// The caller's own stop: errors.Is must find it.
	for _, stop := range []error{context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, stop) && !answered(err) {
			return fmt.Errorf("mcp server %q: %w", c.name, stop)
		}
	}
	return &toolspec.ForeignError{Err: err}
}

// connectionError says what is wrong with the connection, or "" when err may be
// something else. Nothing of err's text is in it.
func connectionError(err error) string {
	if answered(err) {
		return ""
	}
	var dns *net.DNSError
	var op *net.OpError
	var timeout net.Error
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return ""
	case errors.As(err, &timeout) && timeout.Timeout():
		return "could not be reached: timed out"
	case errors.As(err, &dns):
		return "could not be reached: its address was not found"
	case errors.As(err, &op):
		if errors.Is(err, syscall.ECONNREFUSED) || op.Op == "dial" {
			return "could not be reached: no connection"
		}
		return "closed the connection"
	case errors.Is(err, mcpsdk.ErrSessionMissing):
		return "no longer knows this session"
	case errors.Is(err, mcpsdk.ErrConnectionClosed), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "closed the connection"
	}
	// The SDK ends such an error with the status's standard text.
	for code := 400; code < 600; code++ {
		if text := http.StatusText(code); text != "" && strings.HasSuffix(err.Error(), ": "+text) {
			return fmt.Sprintf("answered %d %s", code, text)
		}
	}
	if rejected := (*jsonrpc.Error)(nil); errors.As(err, &rejected) && rejected.Code == codeRejected {
		return "could not be asked: the connection or the sign-in failed"
	}
	return ""
}

// The codes of the SDK's own errors, which it keeps internal: the client is
// closing, the server is closing, and the transport did not deliver.
const (
	codeClientClosing = -32003
	codeServerClosing = -32004
	codeRejected      = -32005
)

// answered reports whether err has an error the server answered with: one in the
// protocol's type that is none of the SDK's own. A server that sends the same
// code has its own text there.
func answered(err error) bool {
	switch e := err.(type) {
	case nil:
		return false
	case *jsonrpc.Error:
		switch {
		case e.Code == codeClientClosing && e.Message == "client is closing",
			e.Code == codeServerClosing && e.Message == "server is closing",
			e.Code == codeRejected && e.Message == "rejected by transport":
			return false
		}
		return true
	case interface{ Unwrap() error }:
		return answered(e.Unwrap())
	case interface{ Unwrap() []error }:
		return slices.ContainsFunc(e.Unwrap(), answered)
	}
	return false
}

// ListResources implements resourceServer over Streamable HTTP. A server that
// declines the optional resources capability yields no resources rather than
// an error.
func (c *RemoteClient) ListResources(ctx context.Context) ([]MCPResource, error) {
	res, err := c.session.ListResources(ctx, &mcpsdk.ListResourcesParams{})
	if err != nil {
		if isMethodNotFound(err) {
			return nil, nil
		}
		return nil, c.serverSaid(err)
	}
	out := make([]MCPResource, 0, len(res.Resources))
	for _, r := range res.Resources {
		if r == nil {
			continue
		}
		out = append(out, MCPResource{
			URI:         r.URI,
			Name:        r.Name,
			Description: r.Description,
			MIMEType:    r.MIMEType,
		})
	}
	return out, nil
}

// ReadResource implements resourceServer over Streamable HTTP.
func (c *RemoteClient) ReadResource(ctx context.Context, uri string) (string, error) {
	res, err := c.session.ReadResource(ctx, &mcpsdk.ReadResourceParams{URI: uri})
	if err != nil {
		return "", c.serverSaid(err)
	}
	var b strings.Builder
	binary := 0
	for _, ct := range res.Contents {
		if ct == nil {
			continue
		}
		if ct.Text != "" {
			b.WriteString(ct.Text)
			continue
		}
		if len(ct.Blob) > 0 {
			binary++
		}
	}
	if binary > 0 {
		fmt.Fprintf(&b, "\n[orchestra: %d binary resource part(s) omitted]", binary)
	}
	return b.String(), nil
}

// ListPrompts implements promptServer over Streamable HTTP.
func (c *RemoteClient) ListPrompts(ctx context.Context) ([]MCPPrompt, error) {
	res, err := c.session.ListPrompts(ctx, &mcpsdk.ListPromptsParams{})
	if err != nil {
		if isMethodNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]MCPPrompt, 0, len(res.Prompts))
	for _, p := range res.Prompts {
		if p == nil {
			continue
		}
		item := MCPPrompt{Name: p.Name, Description: p.Description}
		for _, a := range p.Arguments {
			if a == nil {
				continue
			}
			item.Arguments = append(item.Arguments, MCPPromptArg{
				Name: a.Name, Description: a.Description, Required: a.Required,
			})
		}
		out = append(out, item)
	}
	return out, nil
}

// GetPrompt implements promptServer over Streamable HTTP.
func (c *RemoteClient) GetPrompt(ctx context.Context, name string, args map[string]string) (string, error) {
	res, err := c.session.GetPrompt(ctx, &mcpsdk.GetPromptParams{Name: name, Arguments: args})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	omitted := 0
	for _, msg := range res.Messages {
		if msg == nil {
			continue
		}
		text, ok := msg.Content.(*mcpsdk.TextContent)
		if !ok || text.Text == "" {
			omitted++
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(text.Text)
	}
	if omitted > 0 {
		fmt.Fprintf(&b, "\n\n[orchestra: %d non-text prompt part(s) omitted]", omitted)
	}
	return b.String(), nil
}
