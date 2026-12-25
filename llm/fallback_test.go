package llm

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// scriptedClient answers with a fixed error or reply and counts its calls.
type scriptedClient struct {
	label  string
	err    error
	calls  int
	stream int
}

func (s *scriptedClient) Complete(ctx context.Context, req CompleteRequest) (*CompleteResponse, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return &CompleteResponse{Message: Message{Role: RoleAssistant, Content: s.label}}, nil
}

func (s *scriptedClient) Plan(ctx context.Context, prompt string) (string, error) {
	return s.label, nil
}

func (s *scriptedClient) CompleteStream(ctx context.Context, req CompleteRequest) (<-chan StreamEvent, error) {
	s.stream++
	if s.err != nil {
		return nil, s.err
	}
	ch := make(chan StreamEvent, 1)
	ch <- StreamEvent{Kind: StreamEventDone, Response: &CompleteResponse{
		Message: Message{Role: RoleAssistant, Content: s.label},
	}}
	close(ch)
	return ch, nil
}

func unreachable() error {
	return &UnreachableError{Endpoint: "https://dead.ngrok.app/v1", Err: errors.New("dial tcp: refused")}
}

func TestFallback_SwitchesWhenThePrimaryIsUnreachable(t *testing.T) {
	primary := &scriptedClient{label: "primary", err: unreachable()}
	secondary := &scriptedClient{label: "secondary"}
	c := NewFallbackClient(primary, "vllm", secondary, "openrouter")

	resp, err := c.Complete(context.Background(), CompleteRequest{})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if resp.Message.Content != "secondary" {
		t.Errorf("answered by %q, want the secondary", resp.Message.Content)
	}
	if c.ActiveProvider() != "openrouter" {
		t.Errorf("ActiveProvider = %q, want openrouter", c.ActiveProvider())
	}
}

func TestFallback_StaysOnTheSecondaryAfterSwitching(t *testing.T) {
	// The failure mode this exists for is a dead endpoint for a whole day.
	// Re-probing the primary on every step is what produced 183 errors.
	primary := &scriptedClient{label: "primary", err: unreachable()}
	secondary := &scriptedClient{label: "secondary"}
	c := NewFallbackClient(primary, "vllm", secondary, "openrouter")

	for i := 0; i < 3; i++ {
		if _, err := c.Complete(context.Background(), CompleteRequest{}); err != nil {
			t.Fatal(err)
		}
	}
	if primary.calls != 1 {
		t.Errorf("primary called %d times, want 1 — it must not be retried once latched", primary.calls)
	}
	if secondary.calls != 3 {
		t.Errorf("secondary calls = %d, want 3", secondary.calls)
	}
}

func TestFallback_OrdinaryErrorsAreNotAFailover(t *testing.T) {
	// A 400 from the model is the model's answer, not an outage. Switching
	// providers would hide a bad request behind a different bill.
	primary := &scriptedClient{label: "primary", err: errors.New("400 invalid tool schema")}
	secondary := &scriptedClient{label: "secondary"}
	c := NewFallbackClient(primary, "vllm", secondary, "openrouter")

	if _, err := c.Complete(context.Background(), CompleteRequest{}); err == nil {
		t.Fatal("expected the primary's error to surface")
	}
	if secondary.calls != 0 {
		t.Errorf("secondary called %d times, want 0", secondary.calls)
	}
	if c.ActiveProvider() != "vllm" {
		t.Errorf("ActiveProvider = %q, want the primary still", c.ActiveProvider())
	}
}

func TestFallback_SecondaryFailureReportsBoth(t *testing.T) {
	primary := &scriptedClient{label: "primary", err: unreachable()}
	secondary := &scriptedClient{label: "secondary", err: errors.New("401 no credits")}
	c := NewFallbackClient(primary, "vllm", secondary, "openrouter")

	_, err := c.Complete(context.Background(), CompleteRequest{})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"vllm", "openrouter", "401 no credits"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestFallback_StreamingFailsOver(t *testing.T) {
	primary := &scriptedClient{label: "primary", err: unreachable()}
	secondary := &scriptedClient{label: "secondary"}
	c := NewFallbackClient(primary, "vllm", secondary, "openrouter")

	ch, err := c.CompleteStream(context.Background(), CompleteRequest{})
	if err != nil {
		t.Fatalf("CompleteStream: %v", err)
	}
	var got string
	for ev := range ch {
		if ev.Kind == StreamEventDone && ev.Response != nil {
			got = ev.Response.Message.Content
		}
	}
	if got != "secondary" {
		t.Errorf("stream came from %q, want the secondary", got)
	}
}

func TestFallback_NotifiesOnce(t *testing.T) {
	primary := &scriptedClient{label: "primary", err: unreachable()}
	secondary := &scriptedClient{label: "secondary"}
	c := NewFallbackClient(primary, "vllm", secondary, "openrouter")

	var switches []string
	c.OnSwitch = func(from, to string, err error) { switches = append(switches, from+"→"+to) }

	for i := 0; i < 3; i++ {
		_, _ = c.Complete(context.Background(), CompleteRequest{})
	}
	if len(switches) != 1 || switches[0] != "vllm→openrouter" {
		t.Errorf("switches = %v, want one vllm→openrouter", switches)
	}
}

// Whoever hands out a client finds the move under the layers around it.
func TestFallbackInUse_LooksUnderTheOtherLayers(t *testing.T) {
	fb := NewFallbackClient(&scriptedClient{err: unreachable()}, "vllm", &scriptedClient{label: "secondary"}, "openrouter")
	stack := NewRouterClient(fb, &scriptedClient{}, 0)
	if _, _, moved := FallbackInUse(stack); moved {
		t.Fatal("moved before the primary was asked")
	}
	if _, err := fb.Complete(context.Background(), CompleteRequest{}); err != nil {
		t.Fatal(err)
	}
	if from, to, moved := FallbackInUse(stack); !moved || from != "vllm" || to != "openrouter" {
		t.Fatalf("moved %v, %s → %s; want vllm → openrouter", moved, from, to)
	}
	if _, _, moved := FallbackInUse(&scriptedClient{}); moved {
		t.Fatal("a client without a fallback moved")
	}
}

// windowed is a scriptedClient whose model has a window.
type windowed struct {
	scriptedClient
	window int
}

func (w *windowed) ContextTokens() int { return w.window }

func TestFallback_TheWindowIsTheAnsweringModels(t *testing.T) {
	for name, tc := range map[string]struct{ own, standby int }{
		"smaller": {200000, 8192}, "larger": {8192, 200000}, "unknown": {200000, 0}, "own unknown": {0, 8192},
	} {
		primary := &windowed{scriptedClient{label: "primary"}, tc.own}
		c := NewFallbackClient(primary, "vllm", &windowed{scriptedClient{label: "secondary"}, tc.standby}, "spare")
		if got := ContextTokensOf(c); got != tc.own {
			t.Errorf("%s: %d while the provider answers, want %d", name, got, tc.own)
		}
		primary.err = unreachable()
		if _, err := c.Complete(context.Background(), CompleteRequest{}); err != nil {
			t.Fatal(err)
		}
		if got := ContextTokensOf(c); got != tc.standby {
			t.Errorf("%s: %d once the fallback answers, want %d", name, got, tc.standby)
		}
	}
}

// The outage is in the text of the standby's failure, but it is not what kind of
// failure that is: a prompt too long for the standby is compacted.
func TestFallback_TheStandbysFailureIsItsOwn(t *testing.T) {
	outage := errors.New("failed to send request: dial tcp 127.0.0.1:1: connection refused")
	tooLong := errors.New("request failed (status 400): This model's maximum context length is 8192 tokens. However, your prompt contains at least 9000 input tokens")
	for name, tc := range map[string]struct {
		standby                          error
		unreachable, overflow, transient bool
	}{
		"too long":                   {tooLong, false, true, false},
		"too long, by its own count": {errors.New("prompt too large (~9000 tokens) for model context 8192"), false, true, false},
		"no credits":                 {errors.New("401 no credits"), false, false, false},
		"overloaded":                 {errors.New("overloaded"), false, false, true},
		"silent as well":             {unreachable(), true, false, false},
	} {
		c := NewFallbackClient(&scriptedClient{err: outage}, "vllm", &scriptedClient{err: tc.standby}, "spare")
		_, err := c.Complete(context.Background(), CompleteRequest{})
		if IsUnreachableError(err) != tc.unreachable || IsContextOverflowError(err) != tc.overflow || IsTransientLLMError(err) != tc.transient {
			t.Errorf("%s: unreachable %v, overflow %v, transient %v: %v", name, IsUnreachableError(err), IsContextOverflowError(err), IsTransientLLMError(err), err)
		}
	}
}
