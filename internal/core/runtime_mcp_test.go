package core_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
)

// A settings page that does not know a server's tools has no list to send. It
// used to be taken for "every tool", and the server's limits were gone.
func TestMCPUpsert_AnAllowListThatIsNotSentStays(t *testing.T) {
	c, saved := coreWithConfig(t, func(cfg *config.ProjectConfig) {
		cfg.MCP.Servers = []config.MCPServerConfig{
			{Name: "local", Command: []string{"x"}, AllowedTools: []string{"read_issue"}, Disabled: true},
			{Name: "remote", URL: "https://mcp.example.com/mcp", AllowedTools: []string{"read_issue"}, Disabled: true},
		}
	})
	for i, server := range []string{
		`{"name":"local","command":["x","--flag"],"disabled":true%s}`,
		`{"name":"remote","disabled":true%s}`,
	} {
		for _, step := range []struct {
			field string
			want  []string
		}{
			{"", []string{"read_issue"}},
			{`,"allowed_tools":["read_issue","close_issue"]`, []string{"read_issue", "close_issue"}},
			{`,"allowed_tools":[]`, nil},
		} {
			var p core.MCPServerParams
			if err := json.Unmarshal([]byte(strings.Replace(server, "%s", step.field, 1)), &p); err != nil {
				t.Fatal(err)
			}
			if _, err := c.MCPUpsert(context.Background(), core.MCPUpsertParams{Server: p}); err != nil {
				t.Fatal(err)
			}
			got := saved().MCP.Servers[i].AllowedTools
			if len(got)+len(step.want) > 0 && !reflect.DeepEqual(got, step.want) {
				t.Errorf("%s after %q: allowed_tools = %v, want %v", p.Name, step.field, got, step.want)
			}
		}
	}
}

// Test of a remote server said "command is empty", whatever was wrong with it.
func TestMCPTest_AsksARemoteServer(t *testing.T) {
	srv := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "far", Version: "1"}, nil)
	for _, name := range []string{"read_issue", "close_issue"} {
		mcpsdk.AddTool(srv, &mcpsdk.Tool{Name: name}, func(context.Context, *mcpsdk.CallToolRequest, struct{}) (*mcpsdk.CallToolResult, any, error) {
			return &mcpsdk.CallToolResult{}, nil, nil
		})
	}
	mcpHandler := mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return srv }, nil)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "who are you", http.StatusUnauthorized)
			return
		}
		mcpHandler.ServeHTTP(w, r)
	}))
	defer ts.Close()
	t.Setenv("FAR_TOKEN", "secret")
	c, _ := coreWithConfig(t, func(cfg *config.ProjectConfig) {
		cfg.MCP.Servers = []config.MCPServerConfig{
			{Name: "far", URL: ts.URL, BearerTokenEnv: "FAR_TOKEN", AllowedTools: []string{"read_issue"}, Disabled: true},
			{Name: "refused", URL: ts.URL, Disabled: true},
		}
	})
	res, err := c.MCPTest(context.Background(), core.MCPTestParams{Name: "far"})
	if err != nil {
		t.Fatal(err)
	}
	// All of them: the settings page shows which are off.
	if want := []string{"close_issue", "read_issue"}; !res.OK || !reflect.DeepEqual(res.Tools, want) {
		t.Errorf("far: %+v, want the tools %v", res, want)
	}
	res, err = c.MCPTest(context.Background(), core.MCPTestParams{Name: "refused"})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || !strings.Contains(res.Error, "Unauthorized") {
		t.Errorf("refused: %+v, want the server's own answer", res)
	}
}

// The test goes by the config as it was loaded: a server that only an
// untrusted workspace names is not there, and is sent nothing.
func TestMCPTest_LeavesAnUntrustedWorkspacesServerAlone(t *testing.T) {
	asked := false
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	defer ts.Close()
	root := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "on")
	t.Setenv("ORCHESTRA_TRUST_STORE", filepath.Join(t.TempDir(), "trust.json"))
	yml := "project_root: .\nllm:\n  provider: vllm\n  api_base: http://127.0.0.1:9/v1\n  model: m\nmcp:\n  servers:\n    - name: far\n      url: " + ts.URL + "\n"
	if err := os.WriteFile(filepath.Join(root, ".orchestra.yml"), []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := core.New(root, core.Options{LLMClient: stubLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if res, err := c.MCPTest(context.Background(), core.MCPTestParams{Name: "far"}); err == nil {
		t.Errorf("tested: %+v", res)
	}
	if asked {
		t.Error("an untrusted workspace's server was contacted")
	}
}
