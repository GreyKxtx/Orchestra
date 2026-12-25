package view

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sahilm/fuzzy"

	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/llm/lmstudio"
)

// ModelEntry is a single selectable model.
type ModelEntry struct {
	ID               string
	MaxContextLength int64 // 0 if unknown
	IsLoaded         bool  // applies to local providers
}

// CloudModels lists known cloud model ids per provider key.
var CloudModels = map[string][]ModelEntry{
	"openai": {
		{ID: "gpt-4.1"},
		{ID: "gpt-4.1-mini"},
		{ID: "gpt-4.1-nano"},
		{ID: "gpt-4o"},
		{ID: "gpt-4o-mini"},
		{ID: "o3"},
		{ID: "o3-mini"},
		{ID: "o4-mini"},
	},
	"anthropic": {
		{ID: "claude-opus-4-7"},
		{ID: "claude-sonnet-4-6"},
		{ID: "claude-haiku-4-5-20251001"},
		{ID: "claude-opus-4"},
		{ID: "claude-sonnet-4"},
		{ID: "claude-3-7-sonnet-latest"},
		{ID: "claude-3-5-sonnet-latest"},
	},
	"google": {
		{ID: "gemini-2.5-pro"},
		{ID: "gemini-2.5-flash"},
		{ID: "gemini-2.0-flash"},
		{ID: "gemini-1.5-pro"},
		{ID: "gemini-1.5-flash"},
	},
	"mistral": {
		{ID: "mistral-large-latest"},
		{ID: "mistral-small-latest"},
		{ID: "codestral-latest"},
		{ID: "open-mistral-nemo"},
	},
	"deepseek": {
		{ID: "deepseek-chat"},
		{ID: "deepseek-reasoner"},
	},
	"xai": {
		{ID: "grok-3"},
		{ID: "grok-3-mini"},
		{ID: "grok-2-latest"},
	},
	"moonshot": {
		{ID: "moonshot-v1-8k"},
		{ID: "moonshot-v1-32k"},
		{ID: "moonshot-v1-128k"},
		{ID: "kimi-k2-turbo-preview"},
	},
	"openrouter": {
		{ID: "openai/gpt-4o"},
		{ID: "anthropic/claude-sonnet-4"},
		{ID: "google/gemini-2.5-pro"},
		{ID: "deepseek/deepseek-chat"},
		{ID: "meta-llama/llama-3.3-70b-instruct"},
		{ID: "qwen/qwen3-235b-a22b"},
	},
	"groq": {
		{ID: "llama-3.3-70b-versatile"},
		{ID: "llama-3.1-8b-instant"},
		{ID: "mixtral-8x7b-32768"},
		{ID: "gemma2-9b-it"},
	},
	"together": {
		{ID: "meta-llama/Llama-3.3-70B-Instruct-Turbo"},
		{ID: "Qwen/Qwen2.5-72B-Instruct-Turbo"},
		{ID: "deepseek-ai/DeepSeek-V3"},
	},
	"fireworks": {
		{ID: "accounts/fireworks/models/llama-v3p3-70b-instruct"},
		{ID: "accounts/fireworks/models/deepseek-v3"},
		{ID: "accounts/fireworks/models/qwen2p5-72b-instruct"},
	},
	"cerebras": {
		{ID: "llama-3.3-70b"},
		{ID: "llama3.1-8b"},
		{ID: "qwen-3-32b"},
	},
}

// ModelsLoadedMsg is dispatched when async fetching of models completes.
type ModelsLoadedMsg struct {
	ProviderKey string
	Models      []ModelEntry
	Err         string
}

// FetchModelsCmd fetches models from an OpenAI-compatible /v1/models endpoint.
func FetchModelsCmd(providerKey string, l llm.LLMConfig) tea.Cmd {
	return func() tea.Msg {
		client := lmstudio.NewClient(l.APIBase, l.APIKey)
		raw, err := client.ListModels()
		if err != nil {
			return ModelsLoadedMsg{ProviderKey: providerKey, Err: err.Error()}
		}
		models := make([]ModelEntry, 0, len(raw))
		for _, m := range raw {
			models = append(models, ModelEntry{
				ID:               m.ID,
				MaxContextLength: m.MaxContextLength,
				IsLoaded:         m.IsLoaded,
			})
		}
		return ModelsLoadedMsg{ProviderKey: providerKey, Models: models}
	}
}

// ModelDialog is the second step of /provider or root of /model: pick a model.
type ModelDialog struct {
	provider ProviderEntry
	models   []ModelEntry
	loading  bool
	loadErr  string
	cursor   int
	filter   string
}

// NewModelDialog returns a ModelDialog for the given provider.
// When fetchRemote is true, starts in loading state until FetchModelsCmd returns.
func NewModelDialog(p ProviderEntry, fetchRemote bool) *ModelDialog {
	d := &ModelDialog{provider: p}
	if p.Local || p.Key == "custom" || fetchRemote {
		d.loading = true
	} else {
		d.models = CloudModels[p.Key]
	}
	return d
}

// Provider returns the provider this dialog was opened for.
func (d *ModelDialog) Provider() ProviderEntry { return d.provider }

// SetModels populates the dialog with fetched models (used for local
// providers). Stops the loading spinner.
func (d *ModelDialog) SetModels(models []ModelEntry) {
	d.models = models
	d.loading = false
	d.loadErr = ""
	d.cursor = 0
}

// SetLoadError records a failed fetch so the user sees the reason.
func (d *ModelDialog) SetLoadError(err string) {
	d.loadErr = err
	d.loading = false
}

// Update implements Dialog.
func (d *ModelDialog) Update(msg tea.Msg) (Dialog, tea.Cmd) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return d, nil
	}
	switch km.String() {
	case "up", "ctrl+p":
		if d.cursor > 0 {
			d.cursor--
		}
	case "down", "ctrl+n":
		filtered := d.visibleModels()
		if d.cursor < len(filtered)-1 {
			d.cursor++
		}
	case "esc", "left":
		return d, resultCmd(ModelDialogMsg{Cancel: true})
	case "enter", "right":
		filtered := d.visibleModels()
		if d.cursor >= 0 && d.cursor < len(filtered) {
			return d, resultCmd(ModelDialogMsg{Model: filtered[d.cursor]})
		}
		// Allow typing a custom model id when search has no list match.
		if id := strings.TrimSpace(d.filter); id != "" {
			return d, resultCmd(ModelDialogMsg{Model: ModelEntry{ID: id}})
		}
	case "backspace":
		if len(d.filter) > 0 {
			d.filter = d.filter[:len(d.filter)-1]
			d.cursor = 0
		}
	default:
		if len(km.Runes) == 1 {
			d.filter += string(km.Runes[0])
			d.cursor = 0
		}
	}
	return d, nil
}

func (d *ModelDialog) visibleModels() []ModelEntry {
	if d.filter == "" {
		return d.models
	}
	names := make([]string, len(d.models))
	for i, m := range d.models {
		names[i] = m.ID
	}
	matches := fuzzy.Find(d.filter, names)
	out := make([]ModelEntry, 0, len(matches))
	for _, m := range matches {
		out = append(out, d.models[m.Index])
	}
	return out
}

// Render implements Dialog.
func (d *ModelDialog) Render(screenW, screenH int) string {
	title := "Select model — " + d.provider.Name

	var items []listDialogItem
	switch {
	case d.loading:
		items = []listDialogItem{{Title: "loading…", Description: d.provider.Endpoint, Disabled: true}}
	case d.loadErr != "":
		items = []listDialogItem{{Title: "error", Description: d.loadErr, Disabled: true}}
	default:
		filtered := d.visibleModels()
		items = make([]listDialogItem, 0, len(filtered))
		for _, m := range filtered {
			desc := ""
			if m.MaxContextLength > 0 {
				desc = formatCtxLen(m.MaxContextLength)
			}
			if m.IsLoaded {
				if desc != "" {
					desc += "  "
				}
				desc += "● loaded"
			}
			items = append(items, listDialogItem{
				Title:       m.ID,
				Description: desc,
			})
		}
	}

	return renderListDialog(
		title,
		items,
		d.cursor,
		d.filter,
		"Search models",
		"↑↓ navigate · Enter/→ select · type custom id · Esc/← back",
		screenW, screenH,
	)
}

// formatCtxLen renders a token count as "16k ctx" / "128k ctx" / "1.0M ctx".
func formatCtxLen(n int64) string {
	switch {
	case n < 1024:
		return ""
	case n < 1_048_576:
		return fmt.Sprintf("%dk ctx", (n+512)/1024)
	default:
		return fmt.Sprintf("%.1fM ctx", float64(n)/1_048_576.0)
	}
}
