package core_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
)

// The values of a server's environment are secrets as often as not. A server
// that cannot be started is reported without them.
func TestMCPFailuresDoNotQuoteTheEnvironment(t *testing.T) {
	const secret = "planted-token-value"
	c, _ := coreWithConfig(t, func(cfg *config.ProjectConfig) {})
	server := func(name string) core.MCPServerParams {
		var p core.MCPServerParams
		raw := `{"name":"` + name + `","command":["no-such-program-here"],"env":{"API_TOKEN":"` + secret + `"}}`
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	quoted := func(what string, got any, err error) {
		t.Helper()
		raw, marshalErr := json.Marshal(got)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		if strings.Contains(string(raw), secret) || (err != nil && strings.Contains(err.Error(), secret)) {
			t.Errorf("%s quotes the value: %s %v", what, raw, err)
		}
	}

	p := server("broken")
	tested, err := c.MCPTest(context.Background(), core.MCPTestParams{Server: &p})
	if err != nil || tested.OK || tested.Error == "" {
		t.Fatalf("a server that cannot start: %+v %v", tested, err)
	}
	quoted("mcp.test", tested, err)

	refused, err := c.MCPUpsert(context.Background(), core.MCPUpsertParams{Server: server("a:b")})
	if err == nil {
		t.Fatal("a name with a colon was saved")
	}
	quoted("a refused mcp.upsert", refused, err)

	saved, err := c.MCPUpsert(context.Background(), core.MCPUpsertParams{Server: server("broken")})
	if err != nil {
		t.Fatal(err)
	}
	// The views give the config back, the environment with it; what is said
	// about the failure must not.
	quoted("the warnings of mcp.upsert", saved.Warnings, nil)
	for _, s := range saved.Servers {
		quoted("the server's error", s.Error, nil)
	}
}
