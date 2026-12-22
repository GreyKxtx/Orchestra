package core

import (
	"context"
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
	chosen, err := providerLLM(cfg, provider)
	if err != nil {
		return nil, err
	}
	chosen.Model = model
	c.rebuildClient(ctx, e, chosen)

	cfg.LLM.Model = model
	if provider != "" {
		adoptProvider(cfg, chosen)
	}
	mirrorActiveProvider(cfg)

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

// providerLLM is the llm: a named provider stands for; the active one for "".
func providerLLM(cfg *config.ProjectConfig, provider string) (config.LLMConfig, error) {
	if provider == "" {
		return cfg.LLM, nil
	}
	resolved, _, ok := llm.ResolveProviderConfig(cfg.LLMRegistry(), provider)
	if !ok {
		return config.LLMConfig{}, protocol.NewError(protocol.InvalidLLMOutput, "unknown provider", map[string]any{
			"provider": provider,
		})
	}
	if strings.TrimSpace(resolved.Provider) == "" {
		resolved.Provider = provider
	}
	return resolved, nil
}

// rebuildClient builds the client of l for the edit to publish. The whole
// stack, as the core first built it: a bare NewClient here dropped the request
// log, the fallback provider and the router for the rest of the process after
// one model switch.
func (c *Core) rebuildClient(ctx context.Context, e *configEdit, l config.LLMConfig) {
	if c.llmClientInjected {
		return
	}
	client := llm.BuildClient(l, e.cfg.LLMRegistry(), c.newLLMLogger())
	_, _, _ = llm.DiscoverLimits(ctx, client)
	e.client = client
}

// adoptProvider makes chosen's provider the active one, with the values it has
// of its own.
func adoptProvider(cfg *config.ProjectConfig, chosen config.LLMConfig) {
	if config.AnotherService(cfg.LLM, chosen) {
		cfg.KeepLeftProvider()
		dropCredentials(&cfg.LLM)
		cfg.LLM.Auth, cfg.LLM.TokenSource = chosen.Auth, chosen.TokenSource
	}
	cfg.LLM.Provider = chosen.Provider
	if strings.TrimSpace(chosen.APIBase) != "" {
		cfg.LLM.APIBase = chosen.APIBase
	}
	if strings.TrimSpace(chosen.APIKey) != "" {
		cfg.LLM.APIKey = chosen.APIKey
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
	if chosen.ExtraBody != nil {
		cfg.LLM.ExtraBody = chosen.ExtraBody
	}
}

// mirrorActiveProvider keeps the providers map telling the same of the active
// provider as llm: does, for lookups by name.
func mirrorActiveProvider(cfg *config.ProjectConfig) {
	key := strings.TrimSpace(cfg.LLM.Provider)
	if key == "" {
		return
	}
	pc := providerEntry(cfg, key)
	pc.Model = cfg.LLM.Model
	pc.APIBase = cfg.LLM.APIBase
	if k := strings.TrimSpace(cfg.LLM.APIKey); k != "" {
		pc.APIKey = k
	}
	cfg.Providers[key] = pc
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
	out := make([]RuntimeModelEntry, 0, len(remote))
	for _, m := range remote {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		out = append(out, RuntimeModelEntry{ID: id, OwnedBy: m.OwnedBy, ContextTokens: m.ContextTokens()})
	}
	return &RuntimeListModelsResult{
		Models:   out,
		Provider: llmCfg.Provider,
		APIBase:  llmCfg.APIBase,
		Current:  c.cfg.LLM.Model,
	}, nil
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
	active := strings.TrimSpace(cfg.LLM.Provider)
	target := firstNonEmpty(params.Provider, active)

	if target != "" {
		configureProvider(cfg, target, params)
	}
	if configuresActive(cfg, target, active, params) {
		next, err := configuredLLM(cfg, target, active, params)
		if err != nil {
			// The copy is not published: nothing to put back.
			return nil, err
		}
		if config.AnotherService(cfg.LLM, next) {
			cfg.KeepLeftProvider()
		}
		cfg.LLM = next
		c.rebuildClient(ctx, e, cfg.LLM)
		if target != "" {
			mirrorConfigured(cfg, target)
		}
	}

	persisted, err := e.commit(params.Persist == nil || *params.Persist)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "failed to persist llm config: "+err.Error(), nil)
	}
	keySet := strings.TrimSpace(cfg.LLM.APIKey) != "" ||
		(target != "" && strings.TrimSpace(cfg.Providers[target].APIKey) != "")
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
		l.APIBase = params.APIBase
	}
	if params.APIKey != "" {
		l.APIKey = params.APIKey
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
	pc := providerEntry(cfg, target)
	tuneLLM(&pc, params)
	if strings.TrimSpace(pc.APIBase) == "" {
		if cat, ok := llm.FindCatalogProvider(target); ok {
			pc.APIBase = cat.DefaultAPIBase
		}
	}
	cfg.Providers[target] = pc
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

// configuredLLM is the llm: the request asks for.
func configuredLLM(cfg *config.ProjectConfig, target, active string, params RuntimeConfigureLLMParams) (config.LLMConfig, error) {
	next := cfg.LLM
	if entry, ok := cfg.Providers[target]; ok {
		if !strings.EqualFold(target, active) && config.AnotherService(next, entry) {
			dropCredentials(&next)
			next.APIBase = ""
			next.Auth, next.TokenSource = entry.Auth, entry.TokenSource
		}
		next = mergeLLMFromProvider(entry, next)
	}
	if params.Provider != "" {
		next.Provider = target
	}
	tuneLLM(&next, params)
	if params.PromptFamily != nil {
		next.PromptFamily = strings.TrimSpace(*params.PromptFamily)
	}
	if strings.TrimSpace(next.APIBase) == "" {
		return next, protocol.NewError(protocol.InvalidLLMOutput, "api_base is empty", nil)
	}
	if strings.TrimSpace(next.Model) == "" {
		return next, protocol.NewError(protocol.InvalidLLMOutput, "model is empty", nil)
	}
	return next, nil
}

// mirrorConfigured puts the active llm: into the provider's entry, the tuning
// included.
func mirrorConfigured(cfg *config.ProjectConfig, target string) {
	pc := providerEntry(cfg, target)
	pc.APIBase = cfg.LLM.APIBase
	if k := strings.TrimSpace(cfg.LLM.APIKey); k != "" {
		pc.APIKey = k
	}
	pc.Model = cfg.LLM.Model
	pc.Temperature = cfg.LLM.Temperature
	pc.MaxTokens = cfg.LLM.MaxTokens
	pc.Multimodal = cfg.LLM.Multimodal
	if cfg.LLM.TimeoutS > 0 {
		pc.TimeoutS = cfg.LLM.TimeoutS
	}
	cfg.Providers[target] = pc
}

// dropCredentials makes llm forget the provider it is leaving. The key used to
// stay when the next provider had none, and went to it.
func dropCredentials(l *config.LLMConfig) {
	l.APIKey, l.Auth, l.TokenSource = "", nil, nil
}

func mergeLLMFromProvider(entry config.LLMConfig, base config.LLMConfig) config.LLMConfig {
	out := base
	if strings.TrimSpace(out.Provider) == "" {
		out.Provider = entry.Provider
	}
	if strings.TrimSpace(out.APIBase) == "" && strings.TrimSpace(entry.APIBase) != "" {
		out.APIBase = entry.APIBase
	}
	if strings.TrimSpace(out.APIKey) == "" && strings.TrimSpace(entry.APIKey) != "" {
		out.APIKey = entry.APIKey
	}
	if strings.TrimSpace(out.Model) == "" && strings.TrimSpace(entry.Model) != "" {
		out.Model = entry.Model
	}
	if out.MaxTokens <= 0 && entry.MaxTokens > 0 {
		out.MaxTokens = entry.MaxTokens
	}
	if out.Temperature == 0 && entry.Temperature != 0 {
		out.Temperature = entry.Temperature
	}
	if out.TimeoutS <= 0 && entry.TimeoutS > 0 {
		out.TimeoutS = entry.TimeoutS
	}
	return out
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
