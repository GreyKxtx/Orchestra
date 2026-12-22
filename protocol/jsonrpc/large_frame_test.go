package jsonrpc

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

// sizedHandler answers "big" with as many bytes as it is asked for, and
// anything else with "ok".
type sizedHandler struct{}

func (sizedHandler) Handle(_ context.Context, method string, params json.RawMessage) (any, error) {
	if method != "big" {
		return "ok", nil
	}
	var p struct {
		N int `json:"n"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, err
	}
	return strings.Repeat("x", p.N), nil
}

func callTimeout(t *testing.T, cli *Client, method string, params, result any) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return cli.Call(ctx, method, params, result)
}

// A turn that deleted a large file answered with a frame over the reader's
// 4 MB: the client's read loop stopped there, and every later call said
// "connection closed". The VS Code client reads frames up to 64 MB; the Go
// one now reads as much.
func TestClient_ReadsAResultOfSeveralMegabytes(t *testing.T) {
	srv, cli := serverPipe(t, sizedHandler{})
	go func() { _ = srv.Serve(context.Background()) }()

	var got string
	if err := callTimeout(t, cli, "big", map[string]int{"n": 6 << 20}, &got); err != nil {
		t.Fatalf("6 MB result: %v", err)
	}
	if len(got) != 6<<20 {
		t.Fatalf("got %d bytes", len(got))
	}
}

// A result nobody will read is that request's error, not the connection's end.
func TestServer_AResultOverTheLimitIsThatRequestsError(t *testing.T) {
	srv, cli := serverPipe(t, sizedHandler{})
	srv.w.maxContentBytes = 4096
	go func() { _ = srv.Serve(context.Background()) }()

	err := callTimeout(t, cli, "big", map[string]int{"n": 5000}, nil)
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err = %v, want the result named as too large", err)
	}
	if err := callTimeout(t, cli, "small", nil, nil); err != nil {
		t.Fatalf("the next call: %v", err)
	}
}

// The peer may still send more than the client reads (another version of the
// program). The call it answers fails; the stream stays in step.
func TestClient_AnOversizedFrameFailsOnlyItsCall(t *testing.T) {
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()
	srv := NewServer(sizedHandler{}, serverIn, serverOut)
	rd := NewReader(clientIn)
	rd.maxContentBytes = 4096
	cli := newClient(rd, clientOut)
	t.Cleanup(func() {
		_ = clientOut.Close()
		_ = clientIn.Close()
		_ = serverIn.Close()
		_ = serverOut.Close()
	})
	go func() { _ = srv.Serve(context.Background()) }()

	err := callTimeout(t, cli, "big", map[string]int{"n": 5000}, nil)
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err = %v, want the frame named as too large", err)
	}
	if err := callTimeout(t, cli, "small", nil, nil); err != nil {
		t.Fatalf("the call after an oversized response: %v", err)
	}

	// A notification nobody waits for is dropped, and the stream goes on.
	if err := srv.Notify("event", strings.Repeat("x", 5000)); err != nil {
		t.Fatalf("notify: %v", err)
	}
	if err := callTimeout(t, cli, "small", nil, nil); err != nil {
		t.Fatalf("the call after an oversized notification: %v", err)
	}

	// A request of the server's gets an answer, so the turn asking does not hang.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err = srv.Request(ctx, "ask", strings.Repeat("x", 5000), nil)
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err = %v, want the request answered as too large", err)
	}
}

// The server used to read an oversized request's body as the next headers.
func TestServer_AnOversizedRequestIsAnsweredAndReadPast(t *testing.T) {
	srv, cli := serverPipe(t, sizedHandler{})
	srv.r.maxContentBytes = 4096
	go func() { _ = srv.Serve(context.Background()) }()

	err := callTimeout(t, cli, "small", strings.Repeat("x\r\n\r\n", 2000), nil)
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err = %v, want the request refused as too large", err)
	}
	if err := callTimeout(t, cli, "small", nil, nil); err != nil {
		t.Fatalf("the call after an oversized request: %v", err)
	}
}

// What the client cannot send is the call's error at once, with nothing on
// the wire.
func TestClient_ACallOverTheLimitIsNotSent(t *testing.T) {
	srv, cli := serverPipe(t, sizedHandler{})
	cli.w.maxContentBytes = 4096
	go func() { _ = srv.Serve(context.Background()) }()

	err := callTimeout(t, cli, "small", strings.Repeat("x", 5000), nil)
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err = %v, want the call refused as too large", err)
	}
	if err := callTimeout(t, cli, "small", nil, nil); err != nil {
		t.Fatalf("the next call: %v", err)
	}
}

// A header that claims an absurd length is a broken one. Reading past "its"
// message would swallow the ones that follow.
func TestReader_AnAbsurdLengthIsNotSkipped(t *testing.T) {
	rd := NewReader(strings.NewReader("Content-Length: 999999999999\r\n\r\nContent-Length: 2\r\n\r\n{}"))
	if _, err := rd.ReadMessage(); err == nil {
		t.Fatal("an absurd length was accepted")
	}
	msg, err := rd.ReadMessage()
	if err != nil || string(msg) != "{}" {
		t.Fatalf("the next message = %q, %v", msg, err)
	}
}
