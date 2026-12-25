package core_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/core"
)

func upsertMCP(c *core.Core, p core.MCPServerParams) (*core.MCPUpsertResult, error) {
	return c.MCPUpsert(context.Background(), core.MCPUpsertParams{Server: p})
}

// A server reached by address is added with what it is reached with: the name
// of the variable that holds its token, its headers, or a browser sign-in.
func TestMCPUpsert_AddsAServerByItsAddress(t *testing.T) {
	c, saved := coreWithConfig(t, func(*config.ProjectConfig) {})
	yes := true
	added := []core.MCPServerParams{
		{Name: "token", URL: "https://mcp.example.com/mcp", BearerTokenEnv: "EXAMPLE_TOKEN", Headers: map[string]string{"X-Team": "core"}, Disabled: true},
		{Name: "signin", URL: "https://signin.example.com/mcp", OAuth: &yes, Disabled: true},
	}
	var last *core.MCPUpsertResult
	for _, p := range added {
		res, err := upsertMCP(c, p)
		if err != nil {
			t.Fatalf("%s: %v", p.Name, err)
		}
		last = res
	}
	want := []config.MCPServerConfig{
		{Name: "token", Command: []string{}, URL: "https://mcp.example.com/mcp", BearerTokenEnv: "EXAMPLE_TOKEN", Headers: map[string]string{"X-Team": "core"}, Disabled: true},
		// `orchestra mcp login` refuses a server without this block.
		{Name: "signin", Command: []string{}, URL: "https://signin.example.com/mcp", OAuth: &config.MCPServerOAuthConfig{}, Disabled: true},
	}
	if got := saved().MCP.Servers; !reflect.DeepEqual(got, want) {
		t.Fatalf("saved:\n%#v\nwant\n%#v", got, want)
	}
	if v := last.Servers; v[0].BearerTokenEnv != "EXAMPLE_TOKEN" || v[0].OAuth || !v[1].OAuth {
		t.Fatalf("the list does not say how the servers are reached: %+v", v)
	}
}

// A sign-in stays while nobody speaks of it, and is taken back by a word.
func TestMCPUpsert_TakesASignInBack(t *testing.T) {
	const url = "https://far.example.com/mcp"
	c, saved := coreWithConfig(t, func(cfg *config.ProjectConfig) {
		cfg.MCP.Servers = []config.MCPServerConfig{{Name: "far", URL: url, OAuth: &config.MCPServerOAuthConfig{ClientID: "made-up-client"}, Headers: map[string]string{"X-Team": "core"}, Disabled: true}}
	})
	yes, no := true, false
	for _, step := range []struct {
		say  *bool
		want *config.MCPServerOAuthConfig
	}{
		{nil, &config.MCPServerOAuthConfig{ClientID: "made-up-client"}},
		{&yes, &config.MCPServerOAuthConfig{ClientID: "made-up-client"}},
		{&no, nil},
		{nil, nil},
	} {
		if _, err := upsertMCP(c, core.MCPServerParams{Name: "far", URL: url, OAuth: step.say, Disabled: true}); err != nil {
			t.Fatal(err)
		}
		if got := saved().MCP.Servers[0]; !reflect.DeepEqual(got.OAuth, step.want) || got.Headers["X-Team"] != "core" {
			t.Fatalf("said %v: %#v", step.say, got)
		}
	}
}

// What opens one address is not sent to another.
func TestMCPUpsert_AnotherAddressLeavesTheOldTokenBehind(t *testing.T) {
	c, saved := coreWithConfig(t, func(cfg *config.ProjectConfig) {
		cfg.MCP.Servers = []config.MCPServerConfig{{
			Name: "far", URL: "https://old.example.com/mcp", BearerTokenEnv: "OLD_TOKEN",
			Headers: map[string]string{"X-Key": "k"}, AllowElicitation: true, Disabled: true,
		}}
	})
	if _, err := upsertMCP(c, core.MCPServerParams{Name: "far", URL: "https://old.example.com/mcp", Disabled: true}); err != nil {
		t.Fatal(err)
	}
	if got := saved().MCP.Servers[0]; got.BearerTokenEnv != "OLD_TOKEN" || got.Headers["X-Key"] != "k" {
		t.Fatalf("the same address lost its token: %#v", got)
	}
	if _, err := upsertMCP(c, core.MCPServerParams{Name: "far", URL: "https://new.example.com/mcp", Disabled: true}); err != nil {
		t.Fatal(err)
	}
	got := saved().MCP.Servers[0]
	if got.URL != "https://new.example.com/mcp" || got.BearerTokenEnv != "" || len(got.Headers) != 0 || !got.AllowElicitation {
		t.Fatalf("moved to another address: %#v", got)
	}
}

func TestMCPUpsert_RefusesAnAddressItCannotUse(t *testing.T) {
	c, saved := coreWithConfig(t, func(*config.ProjectConfig) {})
	yes := true
	for name, p := range map[string]core.MCPServerParams{
		"both":      {Name: "x", URL: "https://a.example.com", Command: []string{"run"}, Disabled: true},
		"plaintext": {Name: "x", URL: "http://a.example.com/mcp", BearerTokenEnv: "T", Disabled: true},
		"two ways":  {Name: "x", URL: "https://a.example.com", BearerTokenEnv: "T", OAuth: &yes, Disabled: true},
	} {
		if _, err := upsertMCP(c, p); err == nil {
			t.Errorf("%s: saved", name)
		}
	}
	if got := saved().MCP.Servers; len(got) != 0 {
		t.Fatalf("saved all the same: %#v", got)
	}
}

// A key is named, never written: the file and the list keep the reference, and
// a variable that is not there is said, since an empty key often fails only at
// the first call.
func TestMCPTest_SaysWhichVariablesAreNotSet(t *testing.T) {
	c, saved := coreWithConfig(t, func(*config.ProjectConfig) {})
	t.Setenv("ORCH_TEST_SET", "value-of-the-key")
	if err := os.Unsetenv("ORCH_TEST_UNSET"); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"A": "${ORCH_TEST_SET}", "B": "${ORCH_TEST_UNSET}", "C": "plain"}
	res, err := upsertMCP(c, core.MCPServerParams{Name: "keyed", Command: []string{"no-such-program-here"}, Env: env, Disabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Servers[0].Env, env) || !reflect.DeepEqual(saved().MCP.Servers[0].Env, env) {
		t.Fatalf("the reference was replaced: %v, saved %v", res.Servers[0].Env, saved().MCP.Servers[0].Env)
	}
	if got := res.Servers[0].MissingEnv; !reflect.DeepEqual(got, []string{"ORCH_TEST_UNSET"}) {
		t.Fatalf("the list says missing = %v", got)
	}
	raw, err := os.ReadFile(filepath.Join(saved().ProjectRoot, ".orchestra.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "value-of-the-key") {
		t.Fatal("the key is in the config file")
	}
	got, err := c.MCPTest(context.Background(), core.MCPTestParams{Name: "keyed"})
	if err != nil {
		t.Fatal(err)
	}
	if got.OK || !reflect.DeepEqual(got.MissingEnv, []string{"ORCH_TEST_UNSET"}) {
		t.Fatalf("missing = %v, ok = %v", got.MissingEnv, got.OK)
	}
	far, err := c.MCPTest(context.Background(), core.MCPTestParams{Server: &core.MCPServerParams{Name: "far", URL: "http://127.0.0.1:9/mcp", BearerTokenEnv: "ORCH_TEST_UNSET"}})
	if err != nil {
		t.Fatal(err)
	}
	if far.OK || !reflect.DeepEqual(far.MissingEnv, []string{"ORCH_TEST_UNSET"}) {
		t.Fatalf("by address: missing = %v, ok = %v", far.MissingEnv, far.OK)
	}
}
