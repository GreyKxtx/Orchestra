package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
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
