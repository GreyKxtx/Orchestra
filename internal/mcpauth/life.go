package mcpauth

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"
)

// closeWait is how long a server has to take the end of a session.
const closeWait = 2 * time.Second

// Life is how long the requests of one MCP session may last. The library lets
// some of them outlive the context they were asked in, the one that ends the
// session among them, and a server may never answer.
type Life struct {
	ctx context.Context
	End context.CancelFunc
}

// NewLife ends with ctx, or by End.
func NewLife(ctx context.Context) Life {
	ctx, end := context.WithCancel(ctx)
	return Life{ctx, end}
}

// Over is base for this life: what is under way at its end, ends.
func (l Life) Over(base http.RoundTripper) http.RoundTripper { return living{l.ctx, base} }

// Close closes a session and ends the life; it takes no longer than closeWait.
func (l Life) Close(session io.Closer) error {
	late := time.AfterFunc(closeWait, l.End)
	defer late.Stop()
	defer l.End()
	return session.Close()
}

type living struct {
	life context.Context
	base http.RoundTripper
}

func (l living) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancel(req.Context())
	stop := context.AfterFunc(l.life, cancel)
	over := func() { stop(); cancel() }
	resp, err := l.base.RoundTrip(req.WithContext(ctx))
	if err != nil {
		over()
		return nil, err
	}
	resp.Body = &livingBody{ReadCloser: resp.Body, over: sync.OnceFunc(over)}
	return resp, nil
}

type livingBody struct {
	io.ReadCloser
	over func()
}

func (b *livingBody) Close() error {
	defer b.over()
	return b.ReadCloser.Close()
}
