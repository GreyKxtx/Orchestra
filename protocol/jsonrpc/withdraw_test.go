package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

// A request whose asker is gone is taken back by its id, so that the client can
// put its dialog away. One that was answered is not.
func TestServer_RequestTakesBackWhatNobodyWaitsFor(t *testing.T) {
	fromServer, toClient := io.Pipe()
	fromClient, toServer := io.Pipe()
	srv := NewServer(testHandler{}, fromClient, toClient)
	go func() { _ = srv.Serve(context.Background()) }()
	defer toServer.Close()
	rd := NewReader(fromServer)
	next := func() (msg struct {
		ID     json.RawMessage
		Method string
		Params json.RawMessage
	}) {
		t.Helper()
		// A message that does not come fails the read, not the whole run.
		late := time.AfterFunc(20*time.Second, func() { _ = toClient.CloseWithError(errors.New("nothing came")) })
		defer late.Stop()
		raw, err := rd.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &msg); err != nil {
			t.Fatal(err)
		}
		return msg
	}
	ask := func(ctx context.Context) chan error {
		done := make(chan error, 1)
		go func() { done <- srv.Request(ctx, "permission/request", map[string]any{"tool": "bash"}, nil) }()
		return done
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := ask(ctx)
	first := next()
	cancel()
	back := next()
	var p struct {
		ID json.RawMessage `json:"id"`
	}
	_ = json.Unmarshal(back.Params, &p)
	if back.Method != "$/cancelRequest" || len(back.ID) != 0 || string(p.ID) != string(first.ID) {
		t.Fatalf("after %s: %+v %s", first.ID, back, back.Params)
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	done = ask(ctx)
	second := next()
	if err := NewWriter(toServer).WriteMessage(Response{JSONRPC: "2.0", ID: second.ID, Result: true}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	cancel()
	done = ask(context.Background())
	if third := next(); third.Method != "permission/request" {
		t.Fatalf("an answered request was taken back: %+v", third)
	}
	_ = toServer.Close()
}

// An answer that comes after its request was taken back is dropped. What is no
// answer to a request of the server's is still told so.
func TestServer_DropsALateAnswer(t *testing.T) {
	for name, row := range map[string]struct {
		msg     string
		dropped bool
	}{
		"a result":                {`{"jsonrpc":"2.0","id":"srv-1","result":{"approved":true}}`, true},
		"a null result":           {`{"jsonrpc":"2.0","id":"srv-1","result":null}`, true},
		"an error":                {`{"jsonrpc":"2.0","id":"srv-1","error":{"code":-32000,"message":"closed"}}`, true},
		"neither":                 {`{"jsonrpc":"2.0","id":"srv-1"}`, false},
		"an id never given":       {`{"jsonrpc":"2.0","id":"srv-2","result":true}`, false},
		"an id like the server's": {`{"jsonrpc":"2.0","id":"srv-01","result":true}`, false},
		"another's id":            {`{"jsonrpc":"2.0","id":7,"result":true}`, false},
		"not a message":           {`{"id":"srv-1","result":`, false},
	} {
		t.Run(name, func(t *testing.T) {
			var in, out bytes.Buffer
			srv := NewServer(testHandler{}, &in, &out)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if err := srv.Request(ctx, "permission/request", nil, nil); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			out.Reset()
			if err := NewWriter(&in).WriteMessage(json.RawMessage(row.msg)); err != nil {
				fmt.Fprintf(&in, "Content-Length: %d\r\n\r\n%s", len(row.msg), row.msg)
			}
			if err := srv.Serve(context.Background()); err != nil {
				t.Fatal(err)
			}
			if dropped := out.Len() == 0; dropped != row.dropped {
				t.Errorf("answered with %q", out.String())
			}
			if !row.dropped && !strings.Contains(out.String(), `"id":null`) {
				t.Errorf("not an error for nobody: %q", out.String())
			}
		})
	}
}

// A late answer over the size limit is as late.
func TestServer_DropsALateAnswerThatIsTooLarge(t *testing.T) {
	var out bytes.Buffer
	srv := NewServer(testHandler{}, strings.NewReader(""), &out)
	srv.nextID = 1
	srv.refuseTooLarge(&TooLargeError{head: []byte(`{"jsonrpc":"2.0","id":"srv-1","result":"`)})
	if out.Len() != 0 {
		t.Errorf("answered with %q", out.String())
	}
	srv.refuseTooLarge(&TooLargeError{head: []byte(`{"jsonrpc":"2.0","id":"srv-2","result":"`)})
	if out.Len() == 0 {
		t.Error("an id never given was dropped")
	}
}
