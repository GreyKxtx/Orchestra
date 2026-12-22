package app

import (
	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

// FitWindow sizes an agent to the model it actually runs on: that client's
// context window, and a history budget that fills it (the window less the
// answer's reserve, as llm.PromptBudgetTokens keeps it).
//
// The window came from llm.num_ctx alone — a local server's setting. An
// orchestra turn on Claude Opus, with the project's llm: still naming a 32K
// local model, measured itself against 32K; with no num_ctx at all, the
// history budget was limits.context_kb (50 KB, about 12K tokens), and a 200K
// model announced "context nearly full" after a few file reads. The budget
// only grows here, and never past MaxPromptBytesCeiling: what the user or the
// caller set by name is a maximum, whatever the model could take.
func FitWindow(o *agent.Options, client llm.Client) {
	if o == nil || client == nil {
		return
	}
	w := llm.ContextTokensOf(client)
	if w <= 0 {
		return
	}
	o.ModelContextTokens = w
	reserve := o.CompletionMaxTokens
	if reserve <= 0 {
		reserve = 4096
	}
	promptTok := w - reserve - 2048
	if floor := w / 4; promptTok < floor {
		promptTok = floor
	}
	bpt := o.BytesPerContextToken
	if bpt <= 0 {
		bpt = 4
	}
	b := promptTok * bpt
	if ceiling := o.MaxPromptBytesCeiling; ceiling > 0 && b > ceiling {
		b = ceiling
	}
	if b > o.MaxPromptBytes {
		o.MaxPromptBytes = b
	}
}

// CapPromptBytes makes n, the caller's own max_prompt_bytes, the budget and
// its ceiling for this turn and everything it starts, whatever the config
// says. 0 or less leaves the config's.
func (s *Settings) CapPromptBytes(n int) {
	if n <= 0 {
		return
	}
	s.MaxPromptBytes = n
	s.MaxPromptBytesCeiling = n
}

// promptCeiling is limits.context_kb in bytes when the user chose it, else 0.
//
// The file cannot say who wrote a value, so the ones the program writes by
// itself are taken as nobody's choice: 128 (config.DefaultConfig) and 50
// (`orchestra init` and `orchestra demo`). Holding every project init made to
// 50 KB would bring back the budget FitWindow exists to lift.
func promptCeiling(cfg *config.ProjectConfig) int {
	switch kb := cfg.Limits.ContextKB; kb {
	case 50, 128:
		return 0
	default:
		return max(kb, 0) * 1024
	}
}
