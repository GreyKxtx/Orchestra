package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

// The clients of a turn are made here: the one of the chat's model
// (BuildClient) and those of every model named beside it (ModelFor). So it is
// here that a provider which only the project names, or whose address only the
// project sets, is kept from the text of a chat whose model the person chose
// (config.MayHelp).

// Named is a model named somewhere: an agents: entry, a skill, a tier, the
// compaction or routing model. An empty Provider means the main endpoint; an
// empty Model, the provider's own.
type Named struct {
	Provider, Model string
	// By is who named it.
	By config.NamedBy
	// RunsTurn: it answers the person, so its error ends the turn and says by
	// itself that a fallback was held.
	RunsTurn bool
}

// Model is what ModelFor answers with.
type Model struct {
	Client llm.Client
	// LLM is the config section the client was built from.
	LLM llm.LLMConfig
	// Held: the named one may not have this chat's text, and Client is the
	// chat's own.
	Held bool
}

// ModelFor builds the client for a model named in the config or a file of the
// project. own is the client of the turn, which does the work where the named
// provider may not.
//
// Every such client carries the standby and router its config asks for
// (llm.BuildClient), and is the project's: in the config of a chat with a model
// of its own (config.ForChat) a name still means what it means in the files.
// Five call sites used to build them with llm.NewClient,
// each wrapping a different subset, so choosing a model for a skill or a
// custom agent silently dropped the fallback the project configured.
func ModelFor(cfg *config.ProjectConfig, own llm.Client, want Named, logger *llm.Logger) (Model, error) {
	if cfg == nil {
		return Model{}, fmt.Errorf("no project config")
	}
	provider, model := strings.TrimSpace(want.Provider), strings.TrimSpace(want.Model)
	project := cfg.Project()
	if provider == "" && model == "" {
		project = cfg
	}
	llmCfg := project.LLM
	if provider != "" {
		if _, ok := project.FindProvider(provider); !ok {
			return Model{}, fmt.Errorf("provider %q not found in providers: section", provider)
		}
		p, err := project.ResolveProvider(provider)
		// An address that the project gives the provider is none before the
		// project is trusted: MayHelp says no to that too.
		if trust := project.Trust(); err != nil && (own == nil || !trust.Enforced || trust.Trusted || cfg.MayHelp(provider, "", want.By)) {
			return Model{}, err
		}
		llmCfg = p
	}
	if (provider != "" || model != "") && !cfg.MayHelp(provider, llmCfg.APIBase, want.By) {
		if own == nil {
			return Model{}, fmt.Errorf("provider %q may not be asked in this chat: nobody has trusted this project", provider)
		}
		name := provider
		if name == "" {
			name = providerName(project.LLM)
		}
		cfg.TellHeld(name)
		return Model{Client: own, LLM: cfg.LLM, Held: true}, nil
	}
	// Fail fast with an actionable message instead of letting the request
	// bounce off the gateway as an opaque 401 ("User not found").
	if cat, ok := llm.FindCatalogProvider(provider); ok && llm.KeyRequired(cat, llmCfg.APIBase) && strings.TrimSpace(llmCfg.APIKey) == "" {
		return Model{}, fmt.Errorf(
			"provider %q has no api_key configured — add it in Settings → Providers (or providers.%s.api_key in .orchestra.yml)",
			provider, provider)
	}
	if model != "" {
		llmCfg.Model = model
	}
	label := provider
	if label == "" {
		label = providerName(llmCfg)
	}
	needed := cfg.TellHeld
	if want.RunsTurn {
		needed = nil
	}
	client, held := build(cfg, project.LLMRegistry(), llmCfg, label, logger, needed)
	if held.Fast != "" {
		cfg.TellHeld(held.Fast)
	}
	return Model{Client: client, LLM: llmCfg}, nil
}

// ClientFor is ModelFor where there is no chat with a model of its own.
func ClientFor(cfg *config.ProjectConfig, provider, model string, logger *llm.Logger) (llm.Client, llm.LLMConfig, error) {
	m, err := ModelFor(cfg, nil, Named{Provider: provider, Model: model}, logger)
	return m.Client, m.LLM, err
}

// BuildClient is the client of cfg's own llm:, called name, with the fallback
// and the router that may have its text.
func BuildClient(cfg *config.ProjectConfig, name string, logger *llm.Logger) llm.Client {
	client, _ := build(cfg, Registry(cfg), cfg.LLM, name, logger, nil)
	return client
}

// Registry is where the client of cfg's llm: looks up its fallback and its fast
// model: in a chat's config what those have of llm: they have of the project's,
// not of the chat's.
func Registry(cfg *config.ProjectConfig) llm.ProviderRegistry {
	project := cfg.Project()
	if project == cfg {
		return cfg.LLMRegistry()
	}
	named := make(map[string]llm.LLMConfig, len(cfg.Providers))
	for name := range cfg.Providers {
		p, ok := project.FindProvider(name)
		if !ok { // the provider the chat has left, which llm: alone had
			p, _ = cfg.FindProvider(name)
		}
		if strings.TrimSpace(p.APIBase) == "" {
			p, _ = project.LLMRegistry().FindProvider(name)
		}
		// The registry gives one without an address that of llm:, here the chat's
		// provider's. No key of another one goes there.
		if strings.TrimSpace(p.APIBase) != "" {
			named[name] = p
		}
	}
	return llm.NewProviderRegistry(cfg.LLM, named)
}

// Held names the providers that l asks for and that may not have the text of
// cfg's chat, "" for none.
type Held struct{ Fallback, Fast string }

// WithoutHeld is l without them. One that would not be asked anyway is not
// held.
func WithoutHeld(cfg *config.ProjectConfig, reg llm.ProviderRegistry, l llm.LLMConfig) (llm.LLMConfig, Held) {
	var held Held
	if name := strings.TrimSpace(l.Router.FastProvider); l.Router.Enabled && name != "" {
		if p, ok := reg.FindProvider(name); ok && !cfg.MayHelp(name, p.APIBase, config.ByRouter) {
			held.Fast, l.Router.Enabled = name, false
		}
	}
	if name := strings.TrimSpace(l.FallbackProvider); name != "" {
		p, ok := reg.FindProvider(name)
		if ok && strings.TrimSpace(p.APIBase) != "" && config.NormalizeAPIBase(p.APIBase) != config.NormalizeAPIBase(l.APIBase) && !cfg.MayHelp(name, p.APIBase, config.ByFallback) {
			held.Fallback, l.FallbackProvider = name, ""
		}
	}
	return l, held
}

// build is the client of l, called name. needed is told of a held fallback each
// time it would have been asked; nil tells nobody.
func build(cfg *config.ProjectConfig, reg llm.ProviderRegistry, l llm.LLMConfig, name string, logger *llm.Logger, needed func(fallback string)) (llm.Client, Held) {
	l, held := WithoutHeld(cfg, reg, l)
	if held.Fallback == "" {
		return llm.BuildClient(l, reg, logger), held
	}
	router := l.Router
	l.Router = llm.RouterConfig{}
	c := llm.BuildClient(l, reg, logger)
	if llm.HasNoModel(c) {
		return c, held
	}
	// As a fallback stands: around the provider, and inside the router.
	return llm.MaybeWrapRouter(&heldClient{Client: c, provider: name, fallback: held.Fallback, needed: needed}, reg, router), held
}

func providerName(l llm.LLMConfig) string {
	if p := strings.TrimSpace(l.Provider); p != "" {
		return p
	}
	return "openai"
}

// HeldFallbackError is a provider that could not be reached while the fallback
// for it may not have the chat's text.
type HeldFallbackError struct {
	Provider, Fallback string
	Err                error
}

func (e *HeldFallbackError) Error() string {
	return fmt.Sprintf("provider %q cannot be reached, and the project's fallback %q was not asked because nobody has trusted this project: %v", e.Provider, e.Fallback, e.Err)
}

func (e *HeldFallbackError) Unwrap() error { return e.Err }

// heldClient stands where the fallback would, and says why nobody answers.
type heldClient struct {
	llm.Client
	provider, fallback string
	needed             func(fallback string)
}

func (h *heldClient) explain(err error) error {
	if !llm.IsUnreachableError(err) {
		return err
	}
	if h.needed != nil {
		h.needed(h.fallback)
	}
	return &HeldFallbackError{Provider: h.provider, Fallback: h.fallback, Err: err}
}

// Complete implements llm.Client.
func (h *heldClient) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	resp, err := h.Client.Complete(ctx, req)
	return resp, h.explain(err)
}

// Plan implements llm.Client.
func (h *heldClient) Plan(ctx context.Context, prompt string) (string, error) {
	out, err := h.Client.Plan(ctx, prompt)
	return out, h.explain(err)
}

// CompleteStream implements llm.Streamer.
func (h *heldClient) CompleteStream(ctx context.Context, req llm.CompleteRequest) (<-chan llm.StreamEvent, error) {
	s, ok := h.Client.(llm.Streamer)
	if !ok {
		return nil, llm.ErrStreamingUnsupported
	}
	ch, err := s.CompleteStream(ctx, req)
	return ch, h.explain(err)
}

// ContextTokens is the provider's window.
func (h *heldClient) ContextTokens() int {
	if p, ok := h.Client.(interface{ ContextTokens() int }); ok {
		return p.ContextTokens()
	}
	return 0
}

// Unwrap exposes the provider's client, as the fallback's does.
func (h *heldClient) Unwrap() llm.Client { return h.Client }
