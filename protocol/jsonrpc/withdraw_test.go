package jsonrpc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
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
