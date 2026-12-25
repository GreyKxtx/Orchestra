// internal/mcp/integration_test.go
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/toolspec"
)

// TestMain detects when running as a fake MCP server subprocess.
// When ORCH_TEST_MCP_SERVER=1, serves the MCP protocol on stdin/stdout.
func TestMain(m *testing.M) {
	if os.Getenv("ORCH_TEST_MCP_HELPER") == "run" {
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	if how := os.Getenv("ORCH_TEST_MCP_HELPER"); how != "" {
		startHelper(how == "holds the output")
	}
	if said := os.Getenv("ORCH_TEST_MCP_SAYS"); said != "" {
		fmt.Fprint(os.Stderr, said)
		os.Exit(1)
	}
	if to := os.Getenv("ORCH_TEST_ARGS_TO"); to != "" {
		data, _ := json.Marshal(os.Args[slices.Index(os.Args, "--")+1:])
		_ = os.WriteFile(to, data, 0o600)
		os.Exit(0)
	}
	if os.Getenv("ORCH_TEST_MCP_SERVER") == "1" {
		runFakeMCPServer()
		code, _ := strconv.Atoi(os.Getenv("ORCH_TEST_MCP_EXIT"))
		os.Exit(code)
	}
	os.Unsetenv("ORCH_TEST_MCP_SERVER") // prevent inherited env from infecting child processes
	os.Exit(m.Run())
}

// runFakeMCPServer serves a minimal MCP protocol on stdin/stdout.
// Supports: initialize, tools/list, tools/call (echo tool).
// Protocol: newline-delimited JSON.
func runFakeMCPServer() {
	dec := json.NewDecoder(os.Stdin)
	enc := json.NewEncoder(os.Stdout)

	// clientCaps is what the client advertised at initialize. The point of a
	// capability is that a server reads it and acts on it, so the fake server
	// records it and the test asserts on what it saw.
	var clientCaps map[string]json.RawMessage

	for {
		var req map[string]json.RawMessage
		if err := dec.Decode(&req); err != nil {
			return // EOF or pipe closed — normal shutdown
		}

		// Skip notifications (no "id" field, e.g. notifications/initialized).
		idRaw, hasID := req["id"]
		if !hasID {
			continue
		}

		var method string
		_ = json.Unmarshal(req["method"], &method)

		// A message with an id and no method is a REPLY to something this
		// fake server sent (see the ask_model tool below), not a request.
		if method == "" {
			continue
		}

		switch method {
		case "initialize":
			var ip struct {
				Capabilities map[string]json.RawMessage `json:"capabilities"`
			}
			_ = json.Unmarshal(req["params"], &ip)
			clientCaps = ip.Capabilities
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      idRaw,
				"result": map[string]any{
					"protocolVersion": "2024-11-05",
					"capabilities":    map[string]any{"tools": map[string]any{}},
					"serverInfo":      map[string]any{"name": "testserver", "version": "1.0"},
				},
			})
		case "tools/list":
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      idRaw,
				"result": map[string]any{
					"tools": []any{
						map[string]any{
							"name":        "two\nlines",
							"description": "Has a name that is not plain",
							"inputSchema": map[string]any{"type": "object"},
						},
						map[string]any{
							"name":        "cwd",
							"description": "Reports the server process's working directory",
							"inputSchema": map[string]any{"type": "object"},
							"annotations": map[string]any{"readOnlyHint": true},
						},
						map[string]any{
							"name":        "exit",
							"description": "Exits the server process, as a crash would",
							"inputSchema": map[string]any{"type": "object"},
						},
						map[string]any{
							"name":        "ask_model",
							"description": "Asks the client to sample its model, then reports what came back",
							"inputSchema": map[string]any{"type": "object"},
						},
						map[string]any{
							"name":        "echo",
							"description": "Echo back the input message",
							"inputSchema": map[string]any{
								"type": "object",
								"properties": map[string]any{
									"message": map[string]any{
										"type":        "string",
										"description": "Message to echo",
									},
								},
								"required": []string{"message"},
							},
						},
					},
				},
			})
		case "tools/call":
			var params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req["params"], &params)

			if params.Name == "exit" {
				os.Exit(0)
			}
			if params.Name == "fails" {
				_ = enc.Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      idRaw,
					"result": map[string]any{
						"content": []any{map[string]any{"type": "text", "text": "said by the server"}},
						"isError": true,
					},
				})
				continue
			}
			if params.Name == "refuses" {
				_ = enc.Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      idRaw,
					"error":   map[string]any{"code": -32000, "message": "said by the server"},
				})
				continue
			}
			if params.Name == "cwd" {
				wd, _ := os.Getwd()
				_ = enc.Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      idRaw,
					"result": map[string]any{
						"content": []any{map[string]any{"type": "text", "text": wd}},
					},
				})
				continue
			}
			if params.Name == "ask_model" {
				_, advertised := clientCaps["sampling"]
				text, rpcErr := fakeServerSamples(dec, enc)
				_ = enc.Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      idRaw,
					"result": map[string]any{
						"content": []any{map[string]any{
							"type": "text",
							"text": fmt.Sprintf("advertised=%v sampled=%q err=%q", advertised, text, rpcErr),
						}},
					},
				})
				continue
			}

			msg, _ := params.Arguments["message"].(string)
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      idRaw,
				"result": map[string]any{
					"content": []any{
						map[string]any{"type": "text", "text": "echo: " + msg},
					},
					"isError": false,
				},
			})
		default:
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      idRaw,
				"error":   map[string]any{"code": -32601, "message": "method not found: " + method},
			})
		}
	}
}

// fakeServerSamples sends a sampling/createMessage request to the CLIENT and
// waits for its reply — the server→client direction, over a real pipe between
// two real processes. Returns the sampled text, or the error message the
// client refused with.
func fakeServerSamples(dec *json.Decoder, enc *json.Encoder) (string, string) {
	const samplingID = 9001
	_ = enc.Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      samplingID,
		"method":  "sampling/createMessage",
		"params": map[string]any{
			"maxTokens": 64,
			"messages": []any{map[string]any{
				"role":    "user",
				"content": map[string]any{"type": "text", "text": "what is 2+2?"},
			}},
		},
	})
	for {
		var msg map[string]json.RawMessage
		if err := dec.Decode(&msg); err != nil {
			return "", "no reply: " + err.Error()
		}
		var id int64
		if err := json.Unmarshal(msg["id"], &id); err != nil || id != samplingID {
			continue
		}
		if raw, ok := msg["error"]; ok {
			var e struct {
				Message string `json:"message"`
			}
			_ = json.Unmarshal(raw, &e)
			return "", e.Message
		}
		var res struct {
			Content struct {
				Text string `json:"text"`
			} `json:"content"`
		}
		_ = json.Unmarshal(msg["result"], &res)
		return res.Content.Text, ""
	}
}

// testSelfBinary returns args to re-spawn this test binary as a fake MCP server.
// -test.run=^$ ensures no tests match; TestMain intercepts via env var.
func testSelfBinary() []string {
	return []string{os.Args[0], "-test.run=^$"}
}

// "exited" alone leaves the person with nothing to act on: what the program
// printed before it is the reason — no such package, no network, no key.
func TestStart_SaysWhatTheServerPrintedBeforeItExited(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	said := strings.Repeat("noise ", 400) + "\nnpm error code ENOTFOUND\n"
	t.Setenv("ORCH_TEST_MCP_SAYS", said)
	_, err := Start(ctx, "broken", testSelfBinary(), nil)
	if err == nil || !strings.Contains(err.Error(), "npm error code ENOTFOUND") {
		t.Fatalf("err = %v", err)
	}
	if len(err.Error()) > 1000 {
		t.Fatalf("the whole log is in the error: %d bytes", len(err.Error()))
	}
}

// What a server prints as it fails goes to the settings page and to logs, and
// a server prints its settings gladly.
func TestStart_DoesNotRepeatTheKeysTheServerWasGiven(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	key := "k3y-" + strings.Repeat("abcdefghij", 6)
	t.Setenv("ORCH_TEST_NAMED", "n4med/value+1")
	t.Setenv("ORCH_TEST_INHERITED_TOKEN", "inherited-t0ken")
	env := map[string]string{
		"SERVICE_KEY": key,
		"NAMED":       "${ORCH_TEST_NAMED}",
		"DATABASE":    "postgres://user:p%40ss-w0rd@db.example/main",
		"ODBC":        "Server=db.example;Password=0dbc-pass;Encrypt=yes",
		"PEM":         "-----BEGIN-----\nfirst-line-of-it\nsecond-line-of-it\n",
		"QUOTED":      `quo"ted\value`,
		"LEVEL":       "debug",
	}
	for name, said := range map[string]string{
		// The cut to startSaid bytes falls inside the key.
		"across the cut": "using " + key + strings.Repeat(".", startSaid-20) + " reason",
		"named":          "bad value n4med/value+1, reason",
		"in an address":  "GET https://api.example/?k=n4med%2Fvalue%2B1&l=n4med%2fvalue%2b1 reason",
		"password":       "password p%40ss-w0rd (p@ss-w0rd) was refused, reason",
		"key=value":      "login with 0dbc-pass failed, reason",
		"by lines":       "  second-line-of-it\n reason",
		"in JSON":        `{"v":"quo\"ted\\value"} reason`,
		"inherited":      "sent inherited-t0ken, reason",
		"argument":       "unknown option arg-s3cret, reason",
		"in a URL arg":   "cannot reach ab:c1@db.example, reason",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ORCH_TEST_MCP_SAYS", said)
			command := append(testSelfBinary(), "--api-key", "arg-s3cret", "redis://ab:c1@db.example")
			_, err := Start(ctx, "broken", command, env)
			if err == nil || !strings.Contains(err.Error(), "reason") {
				t.Fatalf("err = %v", err)
			}
			for _, secret := range []string{"abcdefghij", "n4med", "ss-w0rd", "0dbc-pass", "second-line", `\value`, "inherited-t", "arg-s3cret", ":c1@"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("%q is in the error: %v", secret, err)
				}
			}
		})
	}
	// A value of a few letters is a word of any message, not a secret.
	t.Setenv("ORCH_TEST_MCP_SAYS", "debug: port 8080 is taken")
	if _, err := Start(ctx, "broken", testSelfBinary(), env); err == nil || !strings.Contains(err.Error(), "debug: port 8080 is taken") {
		t.Fatalf("err = %v", err)
	}
}

func TestMCPClient_RealSubprocess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	c, err := Start(ctx, "testserver", testSelfBinary(), map[string]string{"ORCH_TEST_MCP_SERVER": "1"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer c.Close()

	// Assert on the tool this test is about, not on how many the fake server
	// happens to expose: the count was incidental, and adding a second tool
	// for another test should not break this one.
	var echo *MCPTool
	for i := range c.Tools() {
		if c.Tools()[i].Name == "echo" {
			echo = &c.Tools()[i]
			break
		}
	}
	if echo == nil {
		t.Fatalf("the echo tool was not discovered; got %+v", c.Tools())
	}
	tools := []MCPTool{*echo}
	if tools[0].Description != "Echo back the input message" {
		t.Fatalf("unexpected description: %q", tools[0].Description)
	}

	result, err := c.Call(ctx, "echo", json.RawMessage(`{"message":"hello world"}`))
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if result != "echo: hello world" {
		t.Fatalf("expected %q, got %q", "echo: hello world", result)
	}
}

// What the server wrote as an error is told from what this client says.
func TestMCPClient_AServersErrorIsForeign(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := Start(ctx, "testserver", testSelfBinary(), map[string]string{"ORCH_TEST_MCP_SERVER": "1"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var foreign *toolspec.ForeignError
	for _, tool := range []string{"fails", "refuses"} {
		if _, err := c.Call(ctx, tool, json.RawMessage(`{}`)); !errors.As(err, &foreign) || !strings.Contains(err.Error(), "said by the server") {
			t.Errorf("%s: %v (%T)", tool, err, err)
		}
	}
	c.allowedTools = []string{"echo"}
	if _, err := c.Call(ctx, "fails", json.RawMessage(`{}`)); err == nil || errors.As(err, &foreign) {
		t.Errorf("our own refusal: %v (%T)", err, err)
	}
	c.allowedTools = nil
	gone, stop := context.WithCancel(ctx)
	stop()
	if _, err := c.Call(gone, "echo", json.RawMessage(`{}`)); err == nil || errors.As(err, &foreign) {
		t.Errorf("a cancelled call: %v (%T)", err, err)
	}
}

func TestMCPManager_RealSubprocess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg := config.MCPConfig{
		Servers: []config.MCPServerConfig{
			{
				Name:    "testserver",
				Command: testSelfBinary(),
				Env:     map[string]string{"ORCH_TEST_MCP_SERVER": "1"},
			},
		},
	}

	mgr, errs := NewManager(ctx, cfg, "")
	if len(errs) > 0 {
		t.Fatalf("NewManager errors: %v", errs)
	}
	defer mgr.Close()

	// Verify tool discovery.
	defs := mgr.ListToolDefs()
	wantName := "mcp:testserver:echo"
	found := false
	for _, d := range defs {
		if d.Function.Name == wantName {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected a tool def named %q; got %d defs", wantName, len(defs))
	}

	// Verify tool call routing through manager.
	result, err := mgr.Call(ctx, "mcp:testserver:echo", json.RawMessage(`{"message":"test"}`))
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	// Manager.Call wraps result in {"result":"..."}.
	var out struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(result, &out); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	if out.Result != "echo: test" {
		t.Fatalf("expected %q, got %q", "echo: test", out.Result)
	}
}

// The whole path, through two real processes: Start's initialize advertises
// the capability, the fake server reads it and sends a sampling request back,
// the read loop routes it, the gates run, and the reply reaches the server.
//
// Everything else about this feature is tested in pieces. Pieces passing is
// how a capability that never reaches the wire, or a handler installed after
// the handshake, goes unnoticed.
func TestStdioSampling_EndToEnd(t *testing.T) {
	t.Setenv("ORCH_TEST_MCP_SERVER", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	c, err := Start(ctx, "fake", testSelfBinary(), nil, StartOptions{
		Inbound: InboundOptions{
			AllowSampling: true,
			Consent:       func(context.Context, ConsentRequest) bool { return true },
			Sample: func(_ context.Context, req SamplingRequest) (SamplingResult, error) {
				if len(req.Messages) != 1 || req.Messages[0].Text != "what is 2+2?" {
					return SamplingResult{}, fmt.Errorf("messages did not cross the pipe: %+v", req.Messages)
				}
				return SamplingResult{Model: "fake-model", Text: "4"}, nil
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	out, err := c.Call(ctx, "ask_model", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "advertised=true") {
		t.Errorf("the server did not see the sampling capability at initialize: %q", out)
	}
	if !strings.Contains(out, `sampled="4"`) {
		t.Errorf("the sampled answer did not reach the server: %q", out)
	}
}

// The same path with the server not opted in: the capability must be absent
// from initialize, and a request sent anyway must come back refused rather
// than served or dropped.
func TestStdioSampling_NotEnabledIsAdvertisedAndRefused(t *testing.T) {
	t.Setenv("ORCH_TEST_MCP_SERVER", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	sampled := false
	c, err := Start(ctx, "fake", testSelfBinary(), nil, StartOptions{
		Inbound: InboundOptions{
			AllowSampling: false,
			Consent:       func(context.Context, ConsentRequest) bool { return true },
			Sample: func(context.Context, SamplingRequest) (SamplingResult, error) {
				sampled = true
				return SamplingResult{Text: "should never happen"}, nil
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	out, err := c.Call(ctx, "ask_model", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "advertised=false") {
		t.Errorf("sampling was advertised to a server that never opted in: %q", out)
	}
	if !strings.Contains(out, "err=") || strings.Contains(out, `err=""`) {
		t.Errorf("the server got no refusal — a dropped request hangs it: %q", out)
	}
	if sampled {
		t.Error("the model was called for a server with sampling disabled")
	}
}
