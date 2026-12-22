package app

import (
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

// Seen live: an orchestra turn on Claude Opus, in a project whose llm: still
// named a local 32K model with no num_ctx for Claude, measured itself
// against a 50 KB history budget and announced "context nearly full" after a
// few file reads. The agent is sized to the client it actually runs on.
func TestFitWindow_SizesTheAgentToItsClient(t *testing.T) {
	claude := llm.NewAnthropicClient(llm.LLMConfig{Model: "claude-opus-5-5", APIKey: "k"})
	o := agent.Options{MaxPromptBytes: 50 * 1024, CompletionMaxTokens: 4096, BytesPerContextToken: 4}
	FitWindow(&o, claude)
	want := llm.ModelContextWindow("claude-opus-5-5")
	if want <= 0 || o.ModelContextTokens != want {
		t.Fatalf("ModelContextTokens = %d, want the model's window %d", o.ModelContextTokens, want)
	}
	if o.MaxPromptBytes <= 50*1024*4 {
		t.Fatalf("MaxPromptBytes = %d: the history budget must fill the model's window, not stay at 50 KB", o.MaxPromptBytes)
	}

	// A hosted OpenAI-compatible endpoint ignores a num_ctx left over from a
	// local model.
	hosted := llm.NewOpenAIClient(llm.LLMConfig{Provider: "openai", APIBase: "https://api.openai.com/v1", Model: "gpt-4.1",
		ExtraBody: map[string]any{"num_ctx": 32768}})
	o2 := agent.Options{}
	FitWindow(&o2, hosted)
	if o2.ModelContextTokens == 32768 || o2.ModelContextTokens <= 0 {
		t.Fatalf("hosted window = %d: num_ctx is a local server's setting", o2.ModelContextTokens)
	}

	// A local server keeps what it was told: its real window may be far
	// below the model's.
	local := llm.NewOpenAIClient(llm.LLMConfig{APIBase: "http://localhost:1234/v1", Model: "qwen2.5-coder-7b",
		ExtraBody: map[string]any{"num_ctx": 8192}})
	o3 := agent.Options{MaxPromptBytes: 50 * 1024}
	FitWindow(&o3, local)
	if o3.ModelContextTokens != 8192 {
		t.Fatalf("local window = %d, want num_ctx 8192", o3.ModelContextTokens)
	}
	if o3.MaxPromptBytes != 50*1024 {
		t.Fatalf("local budget = %d: a larger context_kb must not shrink", o3.MaxPromptBytes)
	}
}

// What the user set in limits.context_kb, or an RPC caller in
// max_prompt_bytes, is a maximum: on a metered model it is how they keep a
// turn cheap. FitWindow raised it to the model's whole window — a 1M-token
// Claude turned "at most 100 KB of history" into 3.8 MB. Only a default grows.
func TestFitWindow_KeepsAnExplicitPromptCeiling(t *testing.T) {
	claude := llm.NewAnthropicClient(llm.LLMConfig{Model: "claude-opus-5-5", APIKey: "k"})
	fitted := func(s Settings) agent.Options {
		o := ChildOptions(&s, nil)
		FitWindow(&o, claude)
		return o
	}
	settings := func(contextKB int, numCtx any) Settings {
		cfg := config.DefaultConfig(t.TempDir())
		cfg.Limits.ContextKB = contextKB
		if numCtx != nil {
			cfg.LLM.ExtraBody = map[string]any{"num_ctx": numCtx}
		}
		return SettingsFrom(cfg)
	}

	o := fitted(settings(100, nil))
	if o.MaxPromptBytes != 100*1024 {
		t.Fatalf("MaxPromptBytes = %d, want the config's 100 KB", o.MaxPromptBytes)
	}
	if o.ModelContextTokens != llm.ModelContextWindow("claude-opus-5-5") {
		t.Fatalf("ModelContextTokens = %d: a budget does not change the model's window", o.ModelContextTokens)
	}
	// A window from num_ctx is a default too: it does not lift the ceiling.
	if o := fitted(settings(100, 400000)); o.MaxPromptBytes != 100*1024 {
		t.Fatalf("MaxPromptBytes = %d with num_ctx, want the config's 100 KB", o.MaxPromptBytes)
	}
	// What the program writes on its own (`orchestra init`, DefaultConfig) is
	// nobody's choice and still grows to the window.
	for _, kb := range []int{50, 128} {
		if o := fitted(settings(kb, nil)); o.MaxPromptBytes <= 1024*1024 {
			t.Fatalf("context_kb %d: MaxPromptBytes = %d, a default must grow to the model's window", kb, o.MaxPromptBytes)
		}
	}

	// The caller's own number wins over the config's, both ways.
	s := settings(100, nil)
	s.CapPromptBytes(32 * 1024)
	if o := fitted(s); o.MaxPromptBytes != 32*1024 {
		t.Fatalf("MaxPromptBytes = %d, want the caller's 32 KB", o.MaxPromptBytes)
	}
	s = settings(50, nil)
	s.CapPromptBytes(0)
	if o := fitted(s); o.MaxPromptBytes <= 1024*1024 {
		t.Fatalf("MaxPromptBytes = %d: no number from the caller is no ceiling", o.MaxPromptBytes)
	}
}
