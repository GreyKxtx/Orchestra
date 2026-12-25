package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Closing the servers is a part of closing the core: one that does not answer
// holds up neither, nor a start that was given up.
func TestRemoteClient_ClosesWhenTheServerDoesNotAnswer(t *testing.T) {
	srv := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "far", Version: "1"}, nil)
	h := mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return srv }, nil)
	gone := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			<-gone
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	t.Cleanup(func() { close(gone) })
	c, err := StartRemote(context.Background(), RemoteConfig{Name: "far", URL: ts.URL}, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() { _ = c.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("it does not close")
	}
	if !c.IsDead() {
		select {
		case <-c.done:
		case <-time.After(2 * time.Second):
			t.Error("closed, and not dead")
		}
	}
}

// Several of them take no longer than one.
func TestManager_ClosesItsServersSideBySide(t *testing.T) {
	const n = 4
	var m Manager
	all := make(chan struct{})
	var closing atomic.Int32
	for range n {
		m.clients = append(m.clients, &closesWithOthers{all: all, closing: &closing, n: n})
	}
	from := time.Now()
	m.Close()
	if closing.Load() != n {
		t.Fatalf("closed %d of %d", closing.Load(), n)
	}
	if took := time.Since(from); took >= time.Second {
		t.Errorf("one waited for another: %s", took)
	}
}

// closesWithOthers closes when all the others are closing too.
type closesWithOthers struct {
	ServerClient
	all     chan struct{}
	closing *atomic.Int32
	n       int32
}

func (c *closesWithOthers) Close() error {
	if c.closing.Add(1) == c.n {
		close(c.all)
	}
	select {
	case <-c.all:
	case <-time.After(time.Second):
	}
	return nil
}
