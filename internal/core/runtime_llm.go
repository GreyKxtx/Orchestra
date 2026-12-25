package core

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// RuntimeSetModel hot-swaps the in-process LLM client (unless injected for tests)
// and optionally persists the choice like TUI /model.
func (c *Core) RuntimeSetModel(ctx context.Context, params RuntimeSetModelParams) (*RuntimeSetModelResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	model := strings.TrimSpace(params.Model)
	if model == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "model is empty", nil)
	}
	e, err := c.editConfig(ctx)
	if err != nil {
		return nil, err
	}
	defer e.done()
	cfg := e.cfg

	provider := strings.TrimSpace(params.Provider)
	if err := adoptProvider(cfg, provider); err != nil {
		return nil, err
	}
	cfg.LLM.Model = model
	mirrorActiveProvider(cfg)
	if err := c.rebuildClient(ctx, e); err != nil {
		return nil, err
	}

	persisted, err := e.commit(params.Persist == nil || *params.Persist)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "failed to persist model: "+err.Error(), nil)
	}
	return &RuntimeSetModelResult{
		Model:         cfg.LLM.Model,
		Provider:      cfg.LLM.Provider,
		APIBase:       cfg.LLM.APIBase,
		Persisted:     persisted,
		ContextTokens: llm.ContextTokensOf(c.pinned().llmClient),
	}, nil
}

// rebuildClient builds the client of the edit's llm for it to publish, once every
// credential in it is for the address it has: the client asks the server for its
// limits before anything is saved. The whole
// stack, as the core first built it: a bare NewClient here dropped the request
// log, the fallback provider and the router for the rest of the process after
// one model switch.
func (c *Core) rebuildClient(ctx context.Context, e *configEdit) error {
	if err := e.cfg.KeepCredentials(); err != nil {
		return protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	if c.llmClientInjected {
		return nil
	}
	client := llm.BuildClient(e.cfg.LLM, e.cfg.LLMRegistry(), c.newLLMLogger())
	_, _, _ = llm.DiscoverLimits(ctx, client)
	e.client = client
	return nil
}

// adoptProvider makes the named provider the active one, with the values it has
// of its own; "" and the one that is active change nothing.
func adoptProvider(cfg *config.ProjectConfig, provider string) error {
	if provider == "" || strings.EqualFold(provider, cfg.ActiveEntry()) {
		return nil
	}
	chosen, err := cfg.ResolveProvider(provider)
	if err != nil {
		err = fmt.Errorf("unknown provider or one without an address: %w", err)
	} else if err = switchProvider(cfg, provider, chosen); err != nil {
		err = fmt.Errorf("%s is not chosen: %w", provider, err)
	}
	if err != nil {
		return protocol.NewError(protocol.InvalidLLMOutput, err.Error(), map[string]any{
			"provider": provider,
		})
	}
	return nil
}

// switchProvider puts provider into cfg's llm:; chosen is what ResolveProvider
// gives for it.
func switchProvider(cfg *config.ProjectConfig, provider string, chosen config.LLMConfig) error {
	if err := cfg.SwitchTo(provider); err != nil {
		return err
	}
	// A hosted provider without values of its own gets none: the ones
	// llm: holds are the local model's it is replacing.
	hosted := llm.IsHostedEndpoint(chosen.Provider, chosen.APIBase)
	if chosen.MaxTokens > 0 {
		cfg.LLM.MaxTokens = chosen.MaxTokens
	} else if hosted {
		cfg.LLM.MaxTokens = 0
	}
	if chosen.Temperature != 0 {
		cfg.LLM.Temperature = chosen.Temperature
	} else if hosted {
		cfg.LLM.Temperature = 0
	}
	if chosen.TimeoutS > 0 {
		cfg.LLM.TimeoutS = chosen.TimeoutS
	}
	return nil
}

// mirrorActiveProvider keeps the providers map telling the same of the active
// provider as llm: does, for lookups by name.
func mirrorActiveProvider(cfg *config.ProjectConfig) {
	key := cfg.ActiveEntry()
	if key == "" || cfg.EntryElsewhere(key) {
		return
	}
	cfg.MirrorLLM(key, false)
}

// providerEntry is the named provider's entry, a new one when there is none;
// the caller puts it back.
func providerEntry(cfg *config.ProjectConfig, name string) config.LLMConfig {
	if cfg.Providers == nil {
		cfg.Providers = map[string]config.LLMConfig{}
	}
	pc := cfg.Providers[name]
	if pc.Provider == "" {
		pc.Provider = name
	}
	return pc
}

// RuntimeListModels queries the configured OpenAI-compatible /models endpoint.
func (c *Core) RuntimeListModels(ctx context.Context, params RuntimeListModelsParams) (*RuntimeListModelsResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}

	llmCfg := c.cfg.LLM
	provKey := strings.TrimSpace(params.Provider)
	if provKey != "" {
		resolved, _, ok := llm.ResolveProviderConfig(c.cfg.LLMRegistry(), provKey)
		if !ok {
			return nil, protocol.NewError(protocol.InvalidLLMOutput, "unknown provider", map[string]any{
				"provider": provKey,
			})
		}
		llmCfg = resolved
		if strings.TrimSpace(llmCfg.Provider) == "" {
			llmCfg.Provider = provKey
		}
	}

	remote, err := llm.ListRemoteModels(ctx, llmCfg)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{
			"api_base": llmCfg.APIBase,
		})
	}
	return &RuntimeListModelsResult{
		Models:   modelEntries(remote, llmCfg.APIBase),
		Provider: llmCfg.Provider,
		APIBase:  llmCfg.APIBase,
		Current:  c.cfg.LLM.Model,
	}, nil
}

// modelEntries is a provider's listing as clients get it.
func modelEntries(remote []llm.RemoteModel, apiBase string) []RuntimeModelEntry {
	out := make([]RuntimeModelEntry, 0, len(remote))
	for _, m := range remote {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		f := m.Facts(apiBase)
		out = append(out, RuntimeModelEntry{ID: id, OwnedBy: m.OwnedBy, ContextTokens: m.ContextTokens(),
			Name: f.Name, PriceIn: f.PriceIn, PriceOut: f.PriceOut,
			Vision: f.Vision, Tools: f.Tools, Reasoning: f.Reasoning, Local: f.Local})
	}
	return out
}

// RuntimeCredits queries the provider's credits/balance endpoint (OpenRouter).
func (c *Core) RuntimeCredits(ctx context.Context, params RuntimeCreditsParams) (*RuntimeCreditsResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}

	llmCfg := c.cfg.LLM
	provKey := strings.TrimSpace(params.Provider)
	if provKey != "" {
		resolved, _, ok := llm.ResolveProviderConfig(c.cfg.LLMRegistry(), provKey)
		if !ok {
			return nil, protocol.NewError(protocol.InvalidLLMOutput, "unknown provider", map[string]any{
				"provider": provKey,
			})
		}
		llmCfg = resolved
		if strings.TrimSpace(llmCfg.Provider) == "" {
			llmCfg.Provider = provKey
		}
	}

	out := &RuntimeCreditsResult{Provider: llmCfg.Provider}
	if !llm.SupportsCredits(llmCfg) {
		return out, nil
	}
	credits, err := llm.FetchCredits(ctx, llmCfg)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{
			"api_base": llmCfg.APIBase,
		})
	}
	out.Supported = true
	out.TotalCredits = credits.TotalCredits
	out.TotalUsage = credits.TotalUsage
	out.Balance = credits.Balance()
	return out, nil
}

// RuntimeGetLLM returns the active LLM config (secrets masked).
func (c *Core) RuntimeGetLLM(_ RuntimeGetLLMParams) (*RuntimeGetLLMResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	key := strings.TrimSpace(c.cfg.LLM.APIKey)
	ctxTok := int(c.cfg.EffectiveNumCtx())
	discCtx := llm.ContextTokensOf(c.llmClient)
	return &RuntimeGetLLMResult{
		Provider:      c.cfg.LLM.Provider,
		APIBase:       c.cfg.LLM.APIBase,
		Model:         c.cfg.LLM.Model,
		APIKeySet:     key != "",
		APIKeyHint:    maskAPIKey(key),
		Temperature:   c.cfg.LLM.Temperature,
		MaxTokens:     c.cfg.LLM.MaxTokens,
		TimeoutS:      c.cfg.LLM.TimeoutS,
		PromptFamily:  c.cfg.LLM.PromptFamily,
		Multimodal:    c.cfg.LLM.Multimodal,
		NumCtx:        ctxTok,
		ContextTokens: discCtx,
	}, nil
}

// RuntimeConfigureLLM updates API base/key/model. When model is omitted, credentials
// are stored under providers:<key> without switching the active llm: client.
func (c *Core) RuntimeConfigureLLM(ctx context.Context, params RuntimeConfigureLLMParams) (*RuntimeConfigureLLMResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	e, err := c.editConfig(ctx)
	if err != nil {
		return nil, err
	}
	defer e.done()
	cfg := e.cfg

	params.Provider = strings.TrimSpace(params.Provider)
	params.Model = strings.TrimSpace(params.Model)
	params.APIBase = strings.TrimSpace(params.APIBase)
	params.APIKey = strings.TrimSpace(params.APIKey)
	active := cfg.ActiveEntry()
	if active == "" && params.Provider == "" && params.APIBase != "" && strings.TrimSpace(cfg.LLM.APIBase) == "" {
		params.Provider = llm.ProviderAt(params.APIBase) // the first address there is
	}
	target := cfg.EntryName(firstNonEmpty(params.Provider, active))

	// The entry of the provider in use may be for another address than the one
	// llm has: what is typed is for llm then.
	inEntry := target != "" && (!strings.EqualFold(target, active) || !cfg.EntryElsewhere(target) ||
		!configuresActive(cfg, target, active, params))
	if inEntry {
		configureProvider(cfg, target, params)
	}
	if configuresActive(cfg, target, active, params) {
		// Refused, the copy is not published: nothing to put back.
		if err := configureActive(cfg, target, active, params); err != nil {
			return nil, err
		}
		if params.APIKey != "" {
			cfg.KeyTyped("llm")
		}
		if inEntry {
			mirrorConfigured(cfg, target)
		}
		if err := c.rebuildClient(ctx, e); err != nil {
			return nil, err
		}
	}

	persisted, err := e.commit(params.Persist == nil || *params.Persist)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "failed to persist llm config: "+err.Error(), nil)
	}
	keySet := config.HasKey(cfg.LLM) || target != "" && config.HasKey(cfg.Providers[target])
	return &RuntimeConfigureLLMResult{
		Provider:  firstNonEmpty(target, cfg.LLM.Provider),
		APIBase:   firstNonEmpty(params.APIBase, cfg.LLM.APIBase),
		Model:     firstNonEmpty(params.Model, cfg.LLM.Model),
		Persisted: persisted,
		APIKeySet: keySet,
	}, nil
}

// tuneLLM puts what the request names into l.
func tuneLLM(l *config.LLMConfig, params RuntimeConfigureLLMParams) {
	if params.APIBase != "" {
		if params.APIKey != "" && !config.SameAddress(l.APIBase, params.APIBase) {
			l.Auth, l.TokenSource = nil, nil // for the address that is left
		}
		l.APIBase = params.APIBase
	}
	if params.APIKey != "" {
		if l.APIKey = params.APIKey; l.Auth == nil {
			l.TokenSource = nil // it said that there is no key
		}
	}
	if params.Model != "" {
		l.Model = params.Model
	}
	if params.Temperature != nil {
		l.Temperature = *params.Temperature
	}
	// Zero is an answer up to the model's own limit.
	if params.MaxTokens != nil && *params.MaxTokens >= 0 {
		l.MaxTokens = *params.MaxTokens
	}
	if params.TimeoutS != nil && *params.TimeoutS > 0 {
		l.TimeoutS = *params.TimeoutS
	}
	if params.Multimodal != nil {
		l.Multimodal = *params.Multimodal
	}
}

// configureProvider saves the request into the provider's own entry, whether
// or not it is the active one.
func configureProvider(cfg *config.ProjectConfig, target string, params RuntimeConfigureLLMParams) {
	_, there := cfg.Providers[target]
	pc := providerEntry(cfg, target)
	own := pc.Model
	tuneLLM(&pc, params)
	if there { // the model that is chosen is llm's
		pc.Model = own
	}
	if strings.TrimSpace(pc.APIBase) == "" {
		if there {
			found, _ := cfg.FindProvider(target) // where it goes until now
			pc.APIBase = found.APIBase
		} else {
			cfg.Providers[target] = config.LLMConfig{Provider: pc.Provider}
			found, _ := cfg.FindProvider(target)
			pc.APIBase = found.APIBase
		}
	}
	cfg.Providers[target] = pc
	if params.APIKey != "" {
		cfg.KeyTyped("providers." + target)
	}
}

// configuresActive reports whether the request changes what the core talks to:
// it names a model, or it tunes the active provider — a rotated key — whose
// model stays.
func configuresActive(cfg *config.ProjectConfig, target, active string, params RuntimeConfigureLLMParams) bool {
	if params.Model != "" {
		return true
	}
	return strings.TrimSpace(cfg.LLM.Model) != "" && (params.Provider == "" || strings.EqualFold(target, active))
}

// configureActive makes llm: what the request asks for: the target with its own
// bundle, and what the request says of it.
func configureActive(cfg *config.ProjectConfig, target, active string, params RuntimeConfigureLLMParams) error {
	if !strings.EqualFold(target, active) { // as it was before the entry got what was typed
		if err := adoptProvider(cfg, target); err != nil {
			return err
		}
	}
	tuneLLM(&cfg.LLM, params)
	if params.PromptFamily != nil {
		cfg.LLM.PromptFamily = strings.TrimSpace(*params.PromptFamily)
	}
	if strings.TrimSpace(cfg.LLM.APIBase) == "" {
		return protocol.NewError(protocol.InvalidLLMOutput, fmt.Sprintf("provider %q has no address: api_base is empty", cfg.LLM.Provider), nil)
	}
	if strings.TrimSpace(cfg.LLM.Model) == "" {
		return protocol.NewError(protocol.InvalidLLMOutput, "model is empty", nil)
	}
	return nil
}

// mirrorConfigured puts the active llm: into the provider's entry, the tuning
// included.
func mirrorConfigured(cfg *config.ProjectConfig, target string) {
	pc := cfg.MirrorLLM(target, false)
	pc.Temperature = cfg.LLM.Temperature
	pc.MaxTokens = cfg.LLM.MaxTokens
	pc.Multimodal = cfg.LLM.Multimodal
	if cfg.LLM.TimeoutS > 0 {
		pc.TimeoutS = cfg.LLM.TimeoutS
	}
	cfg.Providers[target] = pc
}

func maskAPIKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if len(key) <= 8 {
		return "***"
	}
	return key[:3] + "…" + key[len(key)-4:]
}

func (c *Core) configFilePath() string {
	if c == nil {
		return ""
	}
	if strings.TrimSpace(c.configPath) != "" {
		return c.configPath
	}
	if strings.TrimSpace(c.workspaceRoot) == "" {
		return ""
	}
	return filepath.Join(c.workspaceRoot, ".orchestra.yml")
}

// The wire types of this file live in protocol/wire (ARCH-4); the aliases
// keep the package's names.
type (
	RuntimeConfigureLLMParams = wire.RuntimeConfigureLLMParams
	RuntimeConfigureLLMResult = wire.RuntimeConfigureLLMResult
	RuntimeCreditsParams      = wire.RuntimeCreditsParams
	RuntimeCreditsResult      = wire.RuntimeCreditsResult
	RuntimeGetLLMParams       = wire.RuntimeGetLLMParams
	RuntimeGetLLMResult       = wire.RuntimeGetLLMResult
	RuntimeListModelsParams   = wire.RuntimeListModelsParams
	RuntimeListModelsResult   = wire.RuntimeListModelsResult
	RuntimeModelEntry         = wire.RuntimeModelEntry
	RuntimeSetModelParams     = wire.RuntimeSetModelParams
	RuntimeSetModelResult     = wire.RuntimeSetModelResult
)

// saveConfigKeysOut writes the config the panel changed, its API keys moved
// to the gitignored .orchestra.env first: the panel saved a key it was given
// straight into the committed .orchestra.yml.
func saveConfigKeysOut(path string, cfg *config.ProjectConfig) error {
	return config.SaveKeysOut(path, cfg)
}
