package core

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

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

// heldPerson answers when told to, or never.
type heldPerson struct {
	yesUser
	asked  chan struct{}
	answer chan struct{}
}

func (p heldPerson) Ask(ctx context.Context, _ []tools.QuestionItem) ([]string, error) {
	p.asked <- struct{}{}
	select {
	case <-p.answer:
		return []string{"ok"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// While a server's question is before the person, the clock of the agent whose
// call it holds up stands still; the question goes when that call is stopped.
func TestMCPCall_TheServersQuestionIsTheCalls(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{})
	p := heldPerson{asked: make(chan struct{}, 1), answer: make(chan struct{})}
	c.BindInteractive(p, p)
	elicit := func(ctx context.Context) string {
		res, err := c.mcpHost.elicit(ctx, mcp.ElicitationRequest{Server: "s", Message: "go on?"})
		if err != nil {
			t.Error(err)
		}
		return res.Action
	}
	run := func(ctx context.Context, call tools.MCPCaller) chan struct{} {
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, _ = c.mcpCaller(call).Call(ctx, "mcp:s:do", nil)
		}()
		return done
	}

	ctx, clock := permission.WithClock(context.Background())
	done := run(ctx, askingCaller{func() { elicit(context.Background()) }})
	<-p.asked
	time.Sleep(60 * time.Millisecond)
	if clock.Asked() < 50*time.Millisecond {
		t.Errorf("the clock ran on: %v", clock.Asked())
	}
	p.answer <- struct{}{}
	<-done
	stood := clock.Asked()
	time.Sleep(30 * time.Millisecond)
	if clock.Asked() != stood {
		t.Error("the clock did not go on after the answer")
	}

	// Asked for no call: a call that is stopped later does not take it back.
	own := make(chan string, 1)
	go func() { own <- elicit(context.Background()) }()
	<-p.asked
	// Asked for the call, on the server's own goroutine.
	during := make(chan string, 1)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done = run(ctx, stoppedCaller{func() { go func() { during <- elicit(context.Background()) }() }})
	<-p.asked
	stop()
	<-done
	select {
	case got := <-during:
		if got != "cancel" {
			t.Errorf("the stopped call's question ended with %q", got)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the stopped call's question stayed open")
	}
	select {
	case got := <-own:
		t.Fatalf("the server's own question was taken back: %q", got)
	default:
	}
	// A call can end by a time limit of its own, which its caller's context does
	// not show.
	done = run(context.Background(), lateCaller{func() { go func() { during <- elicit(context.Background()) }(); <-p.asked }})
	<-done
	select {
	case got := <-during:
		if got != "cancel" {
			t.Errorf("the late call's question ended with %q", got)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the late call's question stayed open")
	}
	p.answer <- struct{}{}
	if got := <-own; got != "accept" {
		t.Errorf("the server's own question ended with %q", got)
	}
}

// stoppedCaller's call lasts until it is stopped.
type stoppedCaller struct{ ask func() }

func (c stoppedCaller) Call(ctx context.Context, _ string, _ json.RawMessage) (json.RawMessage, error) {
	c.ask()
	<-ctx.Done()
	return nil, ctx.Err()
}

// lateCaller's call runs out of its server's time.
type lateCaller struct{ ask func() }

func (c lateCaller) Call(context.Context, string, json.RawMessage) (json.RawMessage, error) {
	c.ask()
	return nil, fmt.Errorf("mcp server: %w", context.DeadlineExceeded)
}
