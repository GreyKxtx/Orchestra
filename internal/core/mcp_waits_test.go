package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/orchestra/orchestra/internal/mcp"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/tools"
)

// askingCaller is an MCP server's call: ask is what the server sends while it
// runs, on a goroutine that has nothing of the call's context.
type askingCaller struct{ ask func() }

func (c askingCaller) Call(context.Context, string, json.RawMessage) (json.RawMessage, error) {
	if c.ask != nil {
		c.ask()
	}
	return json.RawMessage(`{}`), nil
}

type yesUser struct{}

func (yesUser) RequestPermission(context.Context, permission.Request) (permission.Response, error) {
	return permission.Response{Approved: true, Always: true}, nil
}

func (yesUser) Ask(context.Context, []tools.QuestionItem) ([]string, error) {
	return []string{"ok"}, nil
}

// A server that asks the person makes its call's time no time of the tool.
func TestMCPCall_SaysWhenAServerAskedThePerson(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{})
	c.BindInteractive(yesUser{}, yesUser{})
	consent := func(server string) func() {
		return func() {
			c.mcpHost.consent(context.Background(), mcp.ConsentRequest{Server: server, Kind: mcp.ConsentSampling})
		}
	}
	elicit := func() {
		if _, err := c.mcpHost.elicit(context.Background(), mcp.ElicitationRequest{Server: "s", Message: "go on?"}); err != nil {
			t.Error(err)
		}
	}
	// In this order: the answer to the first consent is "always".
	for _, tc := range []struct {
		name string
		ask  func()
		want bool
	}{
		{"nobody asked", nil, false},
		{"consent", consent("s"), true},
		{"consent already given", consent("s"), false},
		{"elicitation", elicit, true},
		{"another server's question", consent("other"), false},
	} {
		ctx, waited := permission.WithWaitMark(context.Background())
		if _, err := c.mcpCaller(askingCaller{tc.ask}).Call(ctx, "mcp:s:do", nil); err != nil {
			t.Fatal(err)
		}
		if got := waited.Load(); got != tc.want {
			t.Errorf("%s: marked %v, want %v", tc.name, got, tc.want)
		}
	}
}
