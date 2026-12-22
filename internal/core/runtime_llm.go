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

	persist := true
	if params.Persist != nil {
		persist = *params.Persist
	}

	e, err := c.editConfig(ctx)
	if err != nil {
		return nil, err
	}
	defer e.done()
	cfg := e.cfg

	llmCfg := cfg.LLM
	provKey := strings.TrimSpace(params.Provider)
	if provKey != "" {
		resolved, _, ok := llm.ResolveProviderConfig(cfg.LLMRegistry(), provKey)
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
	llmCfg.Model = model

	if !c.llmClientInjected {
		// The whole stack, as the core first built it: a bare NewClient here
		// dropped the request log, the fallback provider and the router for
		// the rest of the process after one model switch.
		client := llm.BuildClient(llmCfg, cfg.LLMRegistry(), c.newLLMLogger())
		_, _, _ = llm.DiscoverLimits(ctx, client)
		e.client = client
	}

	cfg.LLM.Model = model
	if provKey != "" {
		if config.AnotherService(cfg.LLM, llmCfg) {
			cfg.KeepLeftProvider()
			dropCredentials(&cfg.LLM)
			cfg.LLM.Auth, cfg.LLM.TokenSource = llmCfg.Auth, llmCfg.TokenSource
		}
		cfg.LLM.Provider = llmCfg.Provider
		if strings.TrimSpace(llmCfg.APIBase) != "" {
			cfg.LLM.APIBase = llmCfg.APIBase
		}
		if strings.TrimSpace(llmCfg.APIKey) != "" {
			cfg.LLM.APIKey = llmCfg.APIKey
		}
		// A hosted provider without values of its own gets none: the ones
		// llm: holds are the local model's it is replacing.
		hosted := llm.IsHostedEndpoint(llmCfg.Provider, llmCfg.APIBase)
		if llmCfg.MaxTokens > 0 {
			cfg.LLM.MaxTokens = llmCfg.MaxTokens
		} else if hosted {
			cfg.LLM.MaxTokens = 0
		}
		if llmCfg.Temperature != 0 {
			cfg.LLM.Temperature = llmCfg.Temperature
		} else if hosted {
			cfg.LLM.Temperature = 0
		}
		if llmCfg.TimeoutS > 0 {
			cfg.LLM.TimeoutS = llmCfg.TimeoutS
		}
		if llmCfg.ExtraBody != nil {
			cfg.LLM.ExtraBody = llmCfg.ExtraBody
		}
	}

	// Mirror into providers map so named lookups stay consistent.
	pkey := strings.TrimSpace(cfg.LLM.Provider)
	if pkey != "" {
		if cfg.Providers == nil {
			cfg.Providers = map[string]config.LLMConfig{}
		}
		pc := cfg.Providers[pkey]
		if pc.Provider == "" {
			pc.Provider = pkey
		}
		pc.Model = cfg.LLM.Model
		pc.APIBase = cfg.LLM.APIBase
		if k := strings.TrimSpace(cfg.LLM.APIKey); k != "" {
			pc.APIKey = k
		}
		cfg.Providers[pkey] = pc
	}

	persisted, err := e.commit(persist)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "failed to persist model: "+err.Error(), nil)
	}

	ctxTokens := llm.ContextTokensOf(c.pinned().llmClient)

	return &RuntimeSetModelResult{
		Model:         cfg.LLM.Model,
		Provider:      cfg.LLM.Provider,
		APIBase:       cfg.LLM.APIBase,
		Persisted:     persisted,
		ContextTokens: ctxTokens,
	}, nil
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

	persist := true
	if params.Persist != nil {
		persist = *params.Persist
	}

	e, err := c.editConfig(ctx)
	if err != nil {
		return nil, err
	}
	defer e.done()
	cfg := e.cfg

	targetProv := strings.TrimSpace(params.Provider)
	activeProv := strings.TrimSpace(cfg.LLM.Provider)
	if targetProv == "" {
		targetProv = activeProv
	}

	incomingModel := strings.TrimSpace(params.Model)
	incomingBase := strings.TrimSpace(params.APIBase)
	incomingKey := strings.TrimSpace(params.APIKey)

	if targetProv != "" {
		if cfg.Providers == nil {
			cfg.Providers = map[string]config.LLMConfig{}
		}
		pc := cfg.Providers[targetProv]
		if pc.Provider == "" {
			pc.Provider = targetProv
		}
		if incomingBase != "" {
			pc.APIBase = incomingBase
		} else if strings.TrimSpace(pc.APIBase) == "" {
			if cat, ok := llm.FindCatalogProvider(targetProv); ok {
				pc.APIBase = cat.DefaultAPIBase
			}
		}
		if incomingKey != "" {
			pc.APIKey = incomingKey
		}
		if incomingModel != "" {
			pc.Model = incomingModel
		}
		if params.Temperature != nil {
			pc.Temperature = *params.Temperature
		}
		if params.MaxTokens != nil && *params.MaxTokens > 0 {
			pc.MaxTokens = *params.MaxTokens
		}
		if params.TimeoutS != nil && *params.TimeoutS > 0 {
			pc.TimeoutS = *params.TimeoutS
		}
		if params.Multimodal != nil {
			pc.Multimodal = *params.Multimodal
		}
		cfg.Providers[targetProv] = pc
	}

	shouldActivate := incomingModel != ""
	if !shouldActivate && strings.TrimSpace(params.Provider) != "" && strings.EqualFold(targetProv, activeProv) {
		// Active provider tuning / key rotation — keep current model.
		shouldActivate = strings.TrimSpace(cfg.LLM.Model) != "" || incomingModel != ""
	}
	if !shouldActivate && strings.TrimSpace(params.Provider) == "" {
		shouldActivate = incomingModel != "" || strings.TrimSpace(cfg.LLM.Model) != ""
	}

	if shouldActivate {
		pc := cfg.LLM
		if entry, ok := cfg.Providers[targetProv]; ok {
			if !strings.EqualFold(targetProv, activeProv) && config.AnotherService(pc, entry) {
				dropCredentials(&pc)
				pc.APIBase = ""
				pc.Auth, pc.TokenSource = entry.Auth, entry.TokenSource
			}
			pc = mergeLLMFromProvider(entry, pc)
		}
		if strings.TrimSpace(params.Provider) != "" {
			pc.Provider = targetProv
		}
		if incomingBase != "" {
			pc.APIBase = incomingBase
		}
		if incomingKey != "" {
			pc.APIKey = incomingKey
		}
		if incomingModel != "" {
			pc.Model = incomingModel
		}
		if params.Temperature != nil {
			pc.Temperature = *params.Temperature
		}
		if params.MaxTokens != nil && *params.MaxTokens > 0 {
			pc.MaxTokens = *params.MaxTokens
		}
		if params.TimeoutS != nil && *params.TimeoutS > 0 {
			pc.TimeoutS = *params.TimeoutS
		}
		if params.PromptFamily != nil {
			pc.PromptFamily = strings.TrimSpace(*params.PromptFamily)
		}
		if params.Multimodal != nil {
			pc.Multimodal = *params.Multimodal
		}
		// The copy is not published on an error: nothing to put back.
		if strings.TrimSpace(pc.APIBase) == "" {
			return nil, protocol.NewError(protocol.InvalidLLMOutput, "api_base is empty", nil)
		}
		if strings.TrimSpace(pc.Model) == "" {
			return nil, protocol.NewError(protocol.InvalidLLMOutput, "model is empty", nil)
		}
		if config.AnotherService(cfg.LLM, pc) {
			cfg.KeepLeftProvider()
		}
		cfg.LLM = pc

		if !c.llmClientInjected {
			client := llm.BuildClient(cfg.LLM, cfg.LLMRegistry(), c.newLLMLogger())
			_, _, _ = llm.DiscoverLimits(ctx, client)
			e.client = client
		}

		if targetProv != "" {
			pc := cfg.Providers[targetProv]
			if pc.Provider == "" {
				pc.Provider = targetProv
			}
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
			cfg.Providers[targetProv] = pc
		}
	}

	persisted, err := e.commit(persist)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "failed to persist llm config: "+err.Error(), nil)
	}

	keySet := strings.TrimSpace(cfg.LLM.APIKey) != ""
	if targetProv != "" {
		if pc, ok := cfg.Providers[targetProv]; ok && strings.TrimSpace(pc.APIKey) != "" {
			keySet = true
		}
	}

	return &RuntimeConfigureLLMResult{
		Provider:  firstNonEmpty(targetProv, cfg.LLM.Provider),
		APIBase:   firstNonEmpty(incomingBase, cfg.LLM.APIBase),
		Model:     firstNonEmpty(incomingModel, cfg.LLM.Model),
		Persisted: persisted,
		APIKeySet: keySet,
	}, nil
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
