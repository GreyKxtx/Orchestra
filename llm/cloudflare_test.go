package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const cfBase = "https://api.cloudflare.com/client/v4/accounts/acc/ai/v1"

// Workers AI answers at most 256 tokens when max_tokens is left off, so a file
// written through a tool call arrived cut. A request with no configured budget
// must still carry one.
func TestCloudflare_AlwaysSendsACompletionBudget(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  LLMConfig
		want float64
	}{
		{
			// A fifth of the 24000-token window this model has there.
			name: "small window",
			cfg:  LLMConfig{Provider: "cloudflare", APIBase: cfBase, Model: "@cf/meta/llama-3.3-70b-instruct-fp8-fast"},
			want: 4800,
		},
		{
			name: "large window",
			cfg:  LLMConfig{Provider: "cloudflare", APIBase: cfBase, Model: "@cf/openai/gpt-oss-120b"},
			want: 16384,
		},
		{
			name: "unknown window",
			cfg:  LLMConfig{Provider: "cloudflare", APIBase: cfBase, Model: "@cf/acme/brand-new"},
			want: 4096,
		},
		{
			name: "recognised by the endpoint alone",
			cfg:  LLMConfig{Provider: "my-workers", APIBase: cfBase, Model: "@cf/openai/gpt-oss-120b"},
			want: 16384,
		},
		{
			name: "a configured budget is sent as it is",
			cfg:  LLMConfig{Provider: "cloudflare", APIBase: cfBase, Model: "@cf/openai/gpt-oss-120b", MaxTokens: 900},
			want: 900,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := wireFields(t, tc.cfg)
			if got["max_tokens"] != tc.want {
				t.Fatalf("max_tokens = %v, want %v", got["max_tokens"], tc.want)
			}
		})
	}
}

// A long prompt shrinks the budget to the room that is left, and does not
// refuse the request on an estimate: the server judges it.
func TestCloudflare_BudgetShrinksWithTheRoomLeft(t *testing.T) {
	c := NewOpenAIClient(LLMConfig{Provider: "cloudflare", APIBase: cfBase, Model: "@cf/meta/llama-3.3-70b-instruct-fp8-fast"})
	req := CompleteRequest{Messages: []Message{{Role: RoleUser, Content: strings.Repeat("a ", 60000)}}}
	got, err := c.maxTokensForRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	if got <= 0 || got >= 4800 {
		t.Fatalf("max_tokens = %d, want a positive budget under the usual 4800", got)
	}
}

// Both ways a completion is asked for put the budget on the wire.
func TestCloudflare_BudgetReachesTheWireOnBothPaths(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		if s, _ := body["stream"].(bool); s {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()
	c := NewOpenAIClient(LLMConfig{Provider: "cloudflare", APIBase: srv.URL + "/v1", Model: "@cf/openai/gpt-oss-120b"})
	req := CompleteRequest{Messages: []Message{{Role: RoleUser, Content: "hi"}}}
	if _, err := c.Complete(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	ch, err := c.CompleteStream(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	if len(bodies) != 2 {
		t.Fatalf("%d requests, want 2", len(bodies))
	}
	for i, b := range bodies {
		if b["max_tokens"] != 16384.0 {
			t.Errorf("request %d (stream=%v): max_tokens = %v, want 16384", i, b["stream"], b["max_tokens"])
		}
	}
}

// Workers AI serves some families with a smaller window than their vendor
// does: the general rows would size the history past what it accepts.
func TestModelContextWindow_CloudflareServesSmallerWindows(t *testing.T) {
	for model, want := range map[string]int{
		"@cf/meta/llama-3.3-70b-instruct-fp8-fast":            24000,
		"@cf/meta/llama-4-scout-17b-16e-instruct":             131000,
		"@cf/openai/gpt-oss-20b":                              128000,
		"@cf/mistralai/mistral-small-3.1-24b-instruct":        128000,
		"meta-llama/llama-3.3-70b-instruct":                   131072,
		"meta-llama/llama-4-scout":                            1048576,
		"cloudflare/@cf/meta/llama-3.3-70b-instruct-fp8-fast": 24000,
	} {
		if got := ModelContextWindow(model); got != want {
			t.Errorf("%s: window %d, want %d", model, got, want)
		}
	}
}
