package core

import (
	"context"
	"testing"

	"github.com/orchestra/orchestra/internal/mcpregistry"
)

func TestMCPSearch_AsksOnlyWhenItIsAsked(t *testing.T) {
	was := searchRegistry
	t.Cleanup(func() { searchRegistry = was })
	var asked []string
	answer := mcpregistry.Found{Servers: []mcpregistry.Server{{ID: "io.example/board", Name: "board", Command: []string{"npx", "-y", "board@1"}, Env: []mcpregistry.Variable{{Name: "T", Secret: true}}}}, More: true}
	var fails error
	searchRegistry = func(_ context.Context, query string) (mcpregistry.Found, error) {
		asked = append(asked, query)
		return answer, fails
	}
	c, _ := strangersCore(t, "", strangersHooks)
	if _, err := c.MCPList(MCPListParams{}); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 0 {
		t.Fatalf("asked by itself: %v", asked)
	}
	got, err := c.MCPSearch(context.Background(), MCPSearchParams{Query: "board"})
	if err != nil || len(got.Servers) != 1 || !got.More || got.Problem != "" || got.Servers[0].Command[2] != "board@1" || !got.Servers[0].Env[0].Secret {
		t.Fatalf("%+v %v", got, err)
	}
	if len(asked) != 1 || asked[0] != "board" {
		t.Fatalf("asked %v", asked)
	}
	fails = mcpregistry.Slow
	if got, err := c.MCPSearch(context.Background(), MCPSearchParams{Query: "board"}); err != nil || got.Problem != "slow" || got.Servers == nil {
		t.Fatalf("%+v %v", got, err)
	}
	fails = mcpregistry.ErrQuery
	if _, err := c.MCPSearch(context.Background(), MCPSearchParams{}); err == nil {
		t.Fatal("an empty search is taken")
	}
}
