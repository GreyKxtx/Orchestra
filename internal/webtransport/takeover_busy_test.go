package webtransport_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
	"github.com/orchestra/orchestra/internal/projects"
	"github.com/orchestra/orchestra/internal/webtransport"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/jsonrpc"
)

// A turn lives on its connection: a background holder that runs one keeps the
// project, whoever asks for it.
func TestWS_ABusyBackgroundHolderKeepsTheProject(t *testing.T) {
	for _, method := range []string{"session.message", "agent.run"} {
		t.Run(method, func(t *testing.T) { testBusyHolderKeepsTheProject(t, method) })
	}
}

func testBusyHolderKeepsTheProject(t *testing.T, method string) {
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	off := false
	cfg.LSP.Enabled = &off
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	reg := projects.NewRegistry(core.Options{LLMClient: halfAnswerLLM{}})
	t.Cleanup(reg.Shutdown)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	p, err := reg.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	base, stop, err := webtransport.Serve(ctx, webtransport.Options{
		Token:      "tok",
		Registry:   reg,
		NewHandler: func() (jsonrpc.Handler, func(*jsonrpc.Server)) { return nil, nil },
		NewProjectHandler: func(c *core.Core) (jsonrpc.Handler, func(*jsonrpc.Server)) {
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
	dial := func(query string) (*websocket.Conn, *http.Response, error) {
		return websocket.Dial(ctx, "ws"+base[len("http"):]+"/ws?project="+p.ID+query, &websocket.DialOptions{
			HTTPHeader: http.Header{"Authorization": []string{"Bearer tok"}},
		})
	}
	conn, _, err := dial("&window=one&background=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	call := func(id int, method string, params any, done func(map[string]any) bool) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
			t.Fatalf("%s: %v", method, err)
		}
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
	answered := func(id float64) func(map[string]any) bool {
		return func(m map[string]any) bool { return m["id"] == id }
	}
	projectID, err := fsutil.ComputeProjectID(root)
	if err != nil {
		t.Fatal(err)
	}
	call(1, "initialize", core.InitializeParams{ProjectRoot: root, ProjectID: projectID, ProtocolVersion: protocol.ProtocolVersion}, answered(1))
	var sid string
	call(2, "session.start", map[string]any{}, func(m map[string]any) bool {
		if m["id"] != 2.0 {
			return false
		}
		sid, _ = m["result"].(map[string]any)["session_id"].(string)
		return true
	})
	params := map[string]any{"session_id": sid, "content": "tell me", "mode": "ask"}
	if method == "agent.run" {
		params = map[string]any{"query": "tell me", "mode": "ask"}
	}
	call(3, method, params, func(m map[string]any) bool {
		params, _ := m["params"].(map[string]any)
		return params["type"] == "message_delta"
	})

	c, resp, err := dial("&window=two")
	if err == nil {
		_ = c.CloseNow()
		t.Fatal("the slot was taken from a holder with a running turn")
	}
	if resp == nil || resp.StatusCode != http.StatusConflict {
		t.Fatalf("%v %v", resp, err)
	}
	held, ok := reg.Get(p.ID)
	if !ok || !held.Busy() {
		t.Fatal("the turn did not go on")
	}
	// What the refused window is told: the dial's answer is not readable there.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/projects/"+url.PathEscape(p.ID)+"/sessions", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer tok")
	list, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer list.Body.Close()
	var body struct {
		Busy bool `json:"busy"`
	}
	if err := json.NewDecoder(list.Body).Decode(&body); err != nil || !body.Busy {
		t.Fatalf("the list does not say the project is at work: %v %d", err, list.StatusCode)
	}
}
