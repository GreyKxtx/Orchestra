package mcp

import (
	"context"
	"os"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestPlainlyNamed(t *testing.T) {
	for name, plain := range map[string]bool{
		"echo": true, "getIssue": true, "read_file": true, "a-b.c/d:e": true, strings.Repeat("n", maxToolNameLen): true,
		"": false, "two\nlines": false, "a b": false, "</x>": false, "[INST]": false, "nаme": false, "a\u200bb": false,
		strings.Repeat("n", maxToolNameLen+1): false,
	} {
		if got := plainlyNamed("s", []MCPTool{{Name: name}}); (len(got) == 1) != plain {
			t.Errorf("%q: %v", name, got)
		}
	}
}

// Whichever way a server is reached, a tool whose name is not plain is not taken
// from its list.
func TestToolsWithOddNamesAreNotTaken(t *testing.T) {
	c, err := Start(context.Background(), "local", []string{os.Args[0]}, map[string]string{"ORCH_TEST_MCP_SERVER": "1"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if names := c.AllToolNames(); len(names) != 4 || strings.Contains(strings.Join(names, ""), "\n") {
		t.Errorf("local: %q", names)
	}

	tools := toolsFromRemote("remote", []*mcpsdk.Tool{nil, {Name: "echo"}, {Name: "two\nlines"}})
	if len(tools) != 1 || tools[0].Name != "echo" {
		t.Errorf("remote: %+v", tools)
	}
}
