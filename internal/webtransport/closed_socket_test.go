package webtransport_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
	"github.com/orchestra/orchestra/internal/webtransport"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/jsonrpc"
)

// halfAnswerLLM says the beginning of an answer and never its end.
type halfAnswerLLM struct{}

func (halfAnswerLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (l halfAnswerLLM) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	ch, err := l.CompleteStream(ctx, req)
	if err != nil {
		return nil, err
	}
	return llm.DrainStreamEvents(ch)
}

func (halfAnswerLLM) CompleteStream(ctx context.Context, _ llm.CompleteRequest) (<-chan llm.StreamEvent, error) {
	ch := make(chan llm.StreamEvent, 2)
	ch <- llm.StreamEvent{Kind: llm.StreamEventMessageDelta, Content: "The first half of"}
	go func() {
		<-ctx.Done()
		ch <- llm.StreamEvent{Kind: llm.StreamEventError, Err: ctx.Err()}
		close(ch)
	}()
	return ch, nil
}

// The window is closed, or the network goes, while the model answers. The
// client used to be the one to save the answer, and it is gone.
func TestWS_TheAnswerSurvivesItsSocket(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	off := false
	cfg.LSP.Enabled = &off
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	c, err := core.New(root, core.Options{LLMClient: halfAnswerLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	base, stop, err := webtransport.Serve(ctx, webtransport.Options{
		Token:  "tok",
		Health: c.Health(),
		NewHandler: func() (jsonrpc.Handler, func(*jsonrpc.Server)) {
			h := core.NewRPCHandler(c)
			return h, func(srv *jsonrpc.Server) {
				h.SetNotifier(srv)
				h.SetRequester(srv.Request)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stop() })
	conn, _, err := websocket.Dial(ctx, "ws"+base[len("http"):]+"/ws", &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": []string{"Bearer tok"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	send := func(id int, method string, params any) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
			t.Fatalf("%s: %v", method, err)
		}
	}
	// until reads what comes until done says so.
	until := func(done func(m map[string]any) bool) {
		t.Helper()
		for {
			_, raw, err := conn.Read(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatal(err)
			}
			if m["error"] != nil {
				t.Fatalf("refused: %v", m["error"])
			}
			if done(m) {
				return
			}
		}
	}
	projectID, err := fsutil.ComputeProjectID(root)
	if err != nil {
		t.Fatal(err)
	}
	send(1, "initialize", core.InitializeParams{ProjectRoot: root, ProjectID: projectID, ProtocolVersion: protocol.ProtocolVersion})
	until(func(m map[string]any) bool { return m["id"] == 1.0 })
	var sid string
	send(2, "session.start", map[string]any{})
	until(func(m map[string]any) bool {
		if m["id"] != 2.0 {
			return false
		}
		sid, _ = m["result"].(map[string]any)["session_id"].(string)
		return true
	})
	send(3, "session.message", map[string]any{"session_id": sid, "content": "tell me", "mode": "ask"})
	until(func(m map[string]any) bool {
		p, _ := m["params"].(map[string]any)
		return p["type"] == "message_delta"
	})
	_ = conn.CloseNow()

	for {
		got, err := c.SessionGet(core.SessionGetParams{SessionID: sid})
		if err != nil {
			t.Fatal(err)
		}
		if got.RunningTurnID != "" {
			if ctx.Err() != nil {
				t.Fatal("the turn never ended")
			}
			time.Sleep(20 * time.Millisecond)
			continue
		}
		if len(got.UIMessages) != 2 {
			t.Fatalf("the chat has %d rows, want the question and the answer: %+v", len(got.UIMessages), got.UIMessages)
		}
		answer := got.UIMessages[1]
		if answer.Role != "assistant" || answer.Text != "The first half of" {
			t.Fatalf("the answer is %+v", answer)
		}
		last := answer.Segments[len(answer.Segments)-1]
		if last.Kind != "notice" || !strings.Contains(last.Text, "stopped") {
			t.Fatalf("it does not say why it ends there: %+v", last)
		}
		return
	}
}
