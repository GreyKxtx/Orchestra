package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/orchestra/orchestra/internal/config"
)

func TestPrintMCPTools_NoServers(t *testing.T) {
	var buf bytes.Buffer
	err := printMCPTools(context.Background(), &buf, config.MCPConfig{}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "No MCP servers configured") {
		t.Fatalf("expected 'No MCP servers configured', got:\n%s", out)
	}
}

func TestPrintMCPTools_DisabledOnly(t *testing.T) {
	var buf bytes.Buffer
	cfg := config.MCPConfig{
		Servers: []config.MCPServerConfig{
			{Name: "myserver", Disabled: true, Command: []string{"fake"}},
		},
	}
	err := printMCPTools(context.Background(), &buf, cfg, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "myserver") {
		t.Fatalf("expected server name 'myserver' in output, got:\n%s", out)
	}
	if !strings.Contains(out, "disabled") {
		t.Fatalf("expected 'disabled' in output, got:\n%s", out)
	}
}

// A remote server has a url and no command. It was called misconfigured, and
// its tools were left out.
func TestPrintMCPTools_ARemoteServerIsListedWithItsTools(t *testing.T) {
	srv := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "far", Version: "1"}, nil)
	mcpsdk.AddTool(srv, &mcpsdk.Tool{Name: "lookup", Description: "looks things up"},
		func(context.Context, *mcpsdk.CallToolRequest, struct{}) (*mcpsdk.CallToolResult, any, error) {
			return &mcpsdk.CallToolResult{}, nil, nil
		})
	ts := httptest.NewServer(mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return srv }, nil))
	defer ts.Close()

	var buf bytes.Buffer
	cfg := config.MCPConfig{Servers: []config.MCPServerConfig{
		{Name: "far", URL: ts.URL},
		{Name: "gone", Command: []string{"no-such-program-orchestra"}},
	}}
	if err := printMCPTools(context.Background(), &buf, cfg, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Contains(out, "misconfigured") || !strings.Contains(out, "mcp:far:lookup") {
		t.Errorf("the remote server's tools are not listed:\n%s", out)
	}
	if strings.Contains(out, "gone (0 tools)") || !strings.Contains(out, "gone [did not start") {
		t.Errorf("a server that did not start reads as one without tools:\n%s", out)
	}
}
