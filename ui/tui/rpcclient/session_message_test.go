package rpcclient

import (
	"context"
	"encoding/json"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/jsonrpc"
)

// stoppingCore runs one turn until it is told to stop, and for a moment after.
type stoppingCore struct {
	mu       sync.Mutex
	running  chan struct{} // closed when the turn has ended
	started  chan struct{}
	contents []string
	refused  int
	windDown time.Duration
}

func (c *stoppingCore) Handle(ctx context.Context, method string, params json.RawMessage) (any, error) {
	if method != "session.message" {
		return nil, nil
	}
	var p struct {
		Content string `json:"content"`
	}
	_ = json.Unmarshal(params, &p)
	c.mu.Lock()
	if c.running != nil {
		select {
		case <-c.running:
		default:
			c.refused++
			c.mu.Unlock()
			return nil, protocol.NewError(protocol.ExecFailed, "session is busy", nil)
		}
	}
	c.contents = append(c.contents, p.Content)
	if p.Content != "long" {
		c.mu.Unlock()
		return map[string]any{}, nil
	}
	ended := make(chan struct{})
	c.running = ended
	c.mu.Unlock()
	close(c.started)
	<-ctx.Done()
	time.Sleep(c.windDown)
	close(ended)
	return nil, ctx.Err()
}

func pipeClient(t *testing.T, h jsonrpc.Handler) *Client {
	t.Helper()
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()
	srv := jsonrpc.NewServer(h, serverIn, serverOut)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		_ = clientOut.Close()
		_ = clientIn.Close()
		_ = serverIn.Close()
		_ = serverOut.Close()
	})
	go func() { _ = srv.Serve(ctx) }()
	c := newTestClient(64)
	c.rpc = jsonrpc.NewClient(clientIn, clientOut)
	return c
}

func (c *Client) failure() (string, bool) {
	for {
		select {
		case ev := <-c.events:
			if ev.Kind == EventError {
				return ev.Err, true
			}
		default:
			return "", false
		}
	}
}

// Esc returns at once and the core ends the turn a moment later. A message
// sent in between was refused, "session is busy", and was lost.
func TestSessionMessage_AfterAStopWaitsForTheTurnToEnd(t *testing.T) {
	core := &stoppingCore{started: make(chan struct{}), windDown: 300 * time.Millisecond}
	c := pipeClient(t, core)

	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.SessionMessage(ctx, "s1", "long", "", AgentRunOptions{}) }()
	<-core.started
	stop()
	<-done
	c.failure()

	if err := c.SessionMessage(context.Background(), "s1", "next", "", AgentRunOptions{}); err != nil {
		t.Fatal(err)
	}
	if msg, failed := c.failure(); failed {
		t.Fatalf("the message after a stop failed: %s", msg)
	}
	core.mu.Lock()
	defer core.mu.Unlock()
	if core.refused == 0 {
		t.Fatal("the core had already ended the turn: nothing was tested")
	}
	if n := len(core.contents); n != 2 || core.contents[1] != "next" {
		t.Fatalf("taken=%q", core.contents)
	}
}

// A chat busy with somebody else's turn is no reason to wait, and the failure
// is told in the words the core records it with.
func TestSessionMessage_ABusyChatIsRefusedAtOnce(t *testing.T) {
	core := &stoppingCore{running: make(chan struct{}), started: make(chan struct{})}
	c := pipeClient(t, core)
	began := time.Now()
	_ = c.SessionMessage(context.Background(), "s1", "next", "", AgentRunOptions{})
	if msg, _ := c.failure(); msg != "session is busy" {
		t.Fatalf("failure=%q", msg)
	}
	if took := time.Since(began); took > stoppingTurnWait/2 {
		t.Fatalf("waited %v", took)
	}
}
