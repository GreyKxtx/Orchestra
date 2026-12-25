package config

import (
	"testing"

	llmpkg "github.com/orchestra/orchestra/llm"
)

// The window the server of llm's model reported is that model's: a provider
// without extra_body of its own is lent what the files say, and not that.
func TestFindProvider_TheReportedWindowIsNotLent(t *testing.T) {
	for name, tc := range map[string]struct {
		extra     map[string]any
		want      any
		maxTokens int
	}{
		"nobody said a window": {nil, nil, 0},
		"beside another word":  {map[string]any{"top_k": 5}, nil, 0},
		"the person did":       {map[string]any{"num_ctx": 32768}, 32768, 90000},
	} {
		cfg := DefaultConfig(t.TempDir())
		cfg.LLM = LLMConfig{Provider: "vllm", APIBase: "http://127.0.0.1:1/v1", Model: "ma", ExtraBody: tc.extra, MaxTokens: tc.maxTokens}
		cfg.Providers = map[string]LLMConfig{"spare": {APIBase: "http://127.0.0.1:2/v1", Model: "ms"}}
		cfg.ApplyLimits(llmpkg.ModelLimits{Model: "ma", ContextTokens: 16384})
		if cfg.LLM.ExtraBody["num_ctx"] != 16384 {
			t.Fatalf("%s: llm's own window is %v", name, cfg.LLM.ExtraBody["num_ctx"])
		}
		p, ok := cfg.FindProvider("spare")
		if !ok || p.ExtraBody["num_ctx"] != tc.want || p.MaxTokens != tc.maxTokens || p.ExtraBody["top_k"] != tc.extra["top_k"] {
			t.Errorf("%s: lent %v and max_tokens %d, want a window of %v and %d", name, p.ExtraBody, p.MaxTokens, tc.want, tc.maxTokens)
		}
		if cfg.LLM.ExtraBody["num_ctx"] != 16384 {
			t.Errorf("%s: llm lost its window", name)
		}
	}
}
