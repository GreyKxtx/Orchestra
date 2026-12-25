package tui

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/ui/tui/rpcclient"
	"github.com/orchestra/orchestra/ui/tui/state"
	"github.com/orchestra/orchestra/ui/tui/view"
)

// Dialog result handlers. Each dialog emits its own typed message
// (view.*DialogMsg); Update routes them here. Together they orchestrate the
// Provider → Endpoint → Model → Settings flow, the Orchestra roles flow and
// the standalone dialogs (sessions, rewind, message actions, MCP).

// handleProviderDialog — provider picked: run the credentials step.
func (a *App) handleProviderDialog(m view.ProviderDialogMsg) (tea.Model, tea.Cmd) {
	if m.Cancel {
		a.popDialog()
		return a, nil
	}
	p := a.hydrateProviderEndpoint(m.Provider)
	if a.orchFlow {
		a.orchPending = p.Key
		a.orchPendingP = p
	}
	// Credentials step for every provider (API key; URL if editable).
	a.pushDialog(a.newEndpointDialog(p))
	return a, nil
}

// handleEndpointDialog — credentials entered: probe the endpoint before
// letting the user pick a model.
func (a *App) handleEndpointDialog(m view.EndpointDialogMsg) (tea.Model, tea.Cmd) {
	if m.Cancel {
		a.typed = typedKey{}
		a.popDialog()
		return a, nil
	}
	p := m.Result.Provider
	a.typed = typedKey{provider: p.Key, base: p.Endpoint, key: strings.TrimSpace(m.Result.APIKey)}
	if a.orchFlow {
		a.orchPendingP = p
		a.orchPending = p.Key
	}
	if ed, ok := a.topDialog().(*view.EndpointDialog); ok {
		ed.ClearError()
	}
	a.showToast("Проверяю endpoint / API key…")
	return a, a.probeLLMCmd("endpoint", p, m.Result.APIKey, "")
}

// handleModelDialog — model picked: either feed the orchestra flow or open
// the settings dialog hydrated from presets.
func (a *App) handleModelDialog(m view.ModelDialogMsg) (tea.Model, tea.Cmd) {
	if m.Cancel {
		a.popDialog()
		if a.orchFlow {
			a.popUntilOrchestra()
		}
		return a, nil
	}
	me := m.Model
	if a.orchFlow {
		a.applyOrchestraRoleChoice(a.orchPending, a.orchPendingP, me.ID, a.typed.at(a.orchPendingP))
		a.popUntilOrchestra()
		a.orchPending = ""
		a.typed = typedKey{}
		return a, nil
	}
	// Find the underlying ModelDialog to learn which provider we picked.
	var provider view.ProviderEntry
	if md, ok := a.topDialog().(*view.ModelDialog); ok {
		provider = md.Provider()
	}
	sd := view.NewSettingsDialog(provider, me)
	// This provider's or none: another one's key would be saved as its.
	hasKey := a.typed.at(provider) != "" || config.HasKey(a.storedEndpoint(provider))
	// Hydrate with an existing preset for this model id, if any.
	if a.cfg.ConfigPath != "" {
		if cfg, err := config.Load(a.cfg.ConfigPath); err == nil && cfg != nil {
			timeoutS := cfg.LLM.TimeoutS
			if preset, ok := cfg.LLM.ModelPresets[me.ID]; ok {
				var thinking bool
				if preset.EnableThinking != nil {
					thinking = *preset.EnableThinking
				}
				sd.SetInitial(preset.Temperature, preset.MaxTokens, preset.NumCtx, timeoutS, thinking, hasKey)
			} else if cfg.LLM.Model == me.ID {
				sd.SetInitial(cfg.LLM.Temperature, cfg.LLM.MaxTokens, cfg.EffectiveNumCtx(), timeoutS, false, hasKey)
			} else {
				sd.SetInitial(0, 0, 0, timeoutS, false, hasKey)
			}
		} else {
			sd.SetInitial(0, 0, 0, 0, false, hasKey)
		}
	} else {
		sd.SetInitial(0, 0, 0, 0, false, hasKey)
	}
	// Keep the typed key until settings save — merge if Settings field empty.
	a.pushDialog(sd)
	return a, nil
}

// handleSettingsDialog — tuning saved: persist to .orchestra.yml.
func (a *App) handleSettingsDialog(m view.SettingsDialogMsg) (tea.Model, tea.Cmd) {
	if m.Cancel {
		a.typed = typedKey{}
		a.popDialog()
		return a, nil
	}
	r := m.Result
	if strings.TrimSpace(r.APIKey) == "" {
		r.APIKey = a.typed.at(r.Provider)
	}
	a.typed = typedKey{}
	a.dialogStack = nil
	a.closeCommandModal()
	return a, a.persistSettingsCmd(r)
}

// handleOrchestraDialog — roles editor: save all roles or drill into one.
func (a *App) handleOrchestraDialog(m view.OrchestraDialogMsg) (tea.Model, tea.Cmd) {
	switch m.Action {
	case view.OrchestraCancel:
		a.clearOrchFlow()
		a.popDialog()
		return a, nil
	case view.OrchestraSave:
		a.clearOrchFlow()
		a.dialogStack = nil
		a.closeCommandModal()
		return a, a.persistOrchestraCmd(m.Result)
	case view.OrchestraPickProvider:
		od := a.findOrchestraDialog()
		if od == nil {
			return a, nil
		}
		a.orchFlow = true
		a.orchRoleIdx = m.RoleIdx
		a.pushDialog(view.NewOrchestraSourceDialog(od.Ctx()))
		return a, nil
	case view.OrchestraPickModel:
		od := a.findOrchestraDialog()
		if od == nil || m.RoleIdx < 0 || m.RoleIdx >= len(od.RolesSnapshot()) {
			return a, nil
		}
		a.orchFlow = true
		a.orchRoleIdx = m.RoleIdx
		role := od.RolesSnapshot()[m.RoleIdx]
		a.orchPending = role.Provider
		p := a.providerEntryForOrchestra(role.Provider, od.Ctx())
		a.orchPendingP = p
		return a, a.pushModelDialog(p)
	}
	return a, nil
}

// handleOrchestraSourceDialog — provider source picked for a role.
func (a *App) handleOrchestraSourceDialog(m view.OrchestraSourceDialogMsg) (tea.Model, tea.Cmd) {
	if m.Cancel {
		a.popDialog()
		a.orchPending = ""
		return a, nil
	}
	pick := m.Pick
	if pick.IsMain {
		a.applyOrchestraRoleMain()
		a.popDialog() // source
		return a, nil
	}
	p := a.hydrateProviderEndpoint(pick.Provider)
	if p.Key == "" {
		p.Key = pick.Key
	}
	a.orchPending = pick.Key
	a.orchPendingP = p
	a.popDialog() // source
	a.pushDialog(a.newEndpointDialog(p))
	return a, nil
}

// handleSessionsDialog — open or delete a stored session.
func (a *App) handleSessionsDialog(m view.SessionsDialogMsg) (tea.Model, tea.Cmd) {
	switch m.Action {
	case view.SessionsCancel:
		a.popDialog()
		return a, nil
	case view.SessionsSelect:
		a.popDialog()
		a.closeCommandModal()
		return a, a.loadSession(m.ID)
	case view.SessionsDelete:
		_ = sessionfile.Delete(a.cfg.WorkspaceRoot, m.ID)
		// Refresh list in-place.
		metas, _ := sessionfile.ListMeta(a.cfg.WorkspaceRoot)
		a.popDialog()
		a.pushDialog(view.NewSessionsDialog(metas))
		return a, nil
	}
	return a, nil
}

// handleRewindDialog — checkpoint picked in the rewind or fork dialog.
func (a *App) handleRewindDialog(m view.RewindDialogMsg) (tea.Model, tea.Cmd) {
	a.popDialog()
	if m.Cancel {
		return a, nil
	}
	// The returned command is what actually reaches core and persists; dropping
	// it silently truncated the view and told nobody.
	if m.Fork {
		return a, a.forkAtCheckpointCmd(m.Checkpoint)
	}
	return a, a.handleRewindSelect(m.Checkpoint)
}

// handleMessageActionDialog — chat message context menu (copy / edit).
func (a *App) handleMessageActionDialog(m view.MessageActionDialogMsg) (tea.Model, tea.Cmd) {
	switch m.Action {
	case view.MessageActionCopy:
		if m.Text != "" {
			_ = clipboard.WriteAll(m.Text)
			a.showToast("Скопировано")
		}
	case view.MessageActionEdit:
		if m.Text != "" {
			a.input.SetValue(m.Text)
			a.input.SyncHeight(5)
			a.layout()
		}
	}
	a.popDialog()
	return a, nil
}

// closeCommandModal hides the Ctrl+K palette modal if it is currently open.
func (a *App) closeCommandModal() {
	if a.commandModal != nil {
		a.commandModal.SetActive(false)
	}
}

// pushDialog appends d to the stack.
func (a *App) pushDialog(d view.Dialog) { a.dialogStack = append(a.dialogStack, d) }

// popDialog removes the top dialog if any.
func (a *App) popDialog() {
	if n := len(a.dialogStack); n > 0 {
		a.dialogStack = a.dialogStack[:n-1]
	}
}

// topDialog returns the dialog at the top of the stack, or nil.
func (a *App) topDialog() view.Dialog {
	if n := len(a.dialogStack); n > 0 {
		return a.dialogStack[n-1]
	}
	return nil
}

// providerReadyMap returns keys that have usable credentials on disk.
func (a *App) providerReadyMap() map[string]bool {
	ready := map[string]bool{}
	if a.cfg.ConfigPath == "" {
		return ready
	}
	cfg, err := config.Load(a.cfg.ConfigPath)
	if err != nil || cfg == nil {
		return ready
	}
	mark := func(key string, needsKey bool) {
		key = strings.TrimSpace(key)
		if l, ok := cfg.EndpointOf(key); key != "" && ok && (!needsKey || config.HasKey(l)) {
			ready[key] = true
		}
	}
	if entry, ok := view.FindProviderByKey(cfg.LLM.Provider); ok {
		mark(cfg.LLM.Provider, entry.NeedsKey)
	} else if cfg.LLM.Provider != "" && strings.TrimSpace(cfg.LLM.APIBase) != "" {
		ready[cfg.LLM.Provider] = true
	}
	for name, pcfg := range cfg.Providers {
		needs := false
		if cat, ok := view.FindProviderByKey(name); ok {
			needs = cat.NeedsKey
		} else if pcfg.Provider != "" {
			if cat, ok := view.FindProviderByKey(pcfg.Provider); ok {
				needs = cat.NeedsKey
			}
		}
		mark(name, needs)
	}
	return ready
}

func (a *App) hydrateProviderEndpoint(p view.ProviderEntry) view.ProviderEntry {
	if a.cfg.ConfigPath == "" {
		return p
	}
	cfg, err := config.Load(a.cfg.ConfigPath)
	if err != nil || cfg == nil {
		return p
	}
	if l, ok := cfg.EndpointOf(p.Key); ok && p.Key != "" {
		p.Endpoint = view.NormalizeEndpoint(l.APIBase)
	}
	return p
}

// typedKey is a key typed in a dialog, for the provider and the address it was
// typed for.
type typedKey struct{ provider, base, key string }

func (k typedKey) at(p view.ProviderEntry) string {
	if k.provider != p.Key || view.NormalizeEndpoint(k.base) != view.NormalizeEndpoint(p.Endpoint) {
		return ""
	}
	return k.key
}

// storedEndpoint is the provider at the entry's address with the credential the
// files have for it there, if they have one.
func (a *App) storedEndpoint(p view.ProviderEntry) config.LLMConfig {
	base := view.NormalizeEndpoint(p.Endpoint)
	if a.cfg.ConfigPath != "" {
		if cfg, err := config.Load(a.cfg.ConfigPath); err == nil && cfg != nil {
			return cfg.EndpointAt(p.Key, base)
		}
	}
	return config.LLMConfig{Provider: p.Key, APIBase: base}
}

// newEndpointDialog opens URL+API-key editor with the address from disk /
// orchestra Named. A stored key is not shown, only that there is one.
func (a *App) newEndpointDialog(p view.ProviderEntry) *view.EndpointDialog {
	saved := false
	if a.orchFlow {
		if od := a.findOrchestraDialog(); od != nil {
			if n, ok := od.Ctx().Named[p.Key]; ok {
				if strings.TrimSpace(n.APIBase) != "" {
					p.Endpoint = view.NormalizeEndpoint(n.APIBase)
				}
				if n.APIKey != "" && a.typed.key == "" { // typed for another role
					a.typed = typedKey{provider: p.Key, base: p.Endpoint, key: n.APIKey}
				}
			}
		}
	}
	saved = a.typed.at(p) != "" || config.HasKey(a.storedEndpoint(p))
	return view.NewEndpointDialog(p, p.Endpoint, saved)
}

// pushModelDialog opens model selection and fetches model lists from the API.
func (a *App) pushModelDialog(p view.ProviderEntry) tea.Cmd {
	l := a.storedEndpoint(p)
	if typed := a.typed.at(p); typed != "" {
		config.SetKey(&l, typed)
	}
	fetchRemote := p.Local || p.Key == "custom" || p.EndpointEditable || (p.NeedsKey && config.HasKey(l))
	a.pushDialog(view.NewModelDialog(p, fetchRemote))
	if fetchRemote {
		return view.FetchModelsCmd(p.Key, l)
	}
	return nil
}

// openModelDialogForCurrentProvider is the /model entry point: push a
// ModelDialog using the currently configured provider (read from disk so
// the most recent /provider choice wins).
func (a *App) openModelDialogForCurrentProvider() tea.Cmd {
	provider := a.currentProvider()
	return a.pushModelDialog(provider)
}

// currentProvider determines the active provider from .orchestra.yml.
func (a *App) currentProvider() view.ProviderEntry {
	savedBase := ""
	savedKey := ""
	if a.cfg.ConfigPath != "" {
		if cfg, err := config.Load(a.cfg.ConfigPath); err == nil && cfg != nil {
			savedKey = cfg.LLM.Provider
			savedBase = cfg.LLM.APIBase
		}
	}
	if savedKey != "" {
		return view.ProviderWithSavedEndpoint(savedKey, savedBase)
	}
	if savedBase != "" {
		for _, p := range view.DialogProviders {
			if view.NormalizeEndpoint(p.Endpoint) == view.NormalizeEndpoint(savedBase) {
				p.Endpoint = view.NormalizeEndpoint(savedBase)
				return p
			}
		}
		return view.ProviderEntry{
			Key:              "custom",
			Name:             "Custom (OpenAI-compatible)",
			Category:         "Other",
			Endpoint:         view.NormalizeEndpoint(savedBase),
			Local:            true,
			EndpointEditable: true,
		}
	}
	return view.DialogProviders[0]
}

// persistSettingsCmd writes the chosen provider/model/settings to
// .orchestra.yml and stores them as a preset keyed by model id, so future
// returns to this model auto-restore tuning.
func (a *App) persistSettingsCmd(r view.SettingsDialogResult) tea.Cmd {
	store := a.cfgStore
	return func() tea.Msg {
		err := store.Mutate(func(cfg *config.ProjectConfig) error {
			return applySettingsResult(cfg, r)
		})
		if err != nil {
			return settingsSavedMsg{err: err}
		}
		return settingsSavedMsg{provider: r.Provider, model: r.Model, numCtx: r.NumCtx, maxTokens: r.MaxTokens}
	}
}

// switchProvider makes the provider the one in use, at the address base if one
// was given, with its own credentials.
func switchProvider(cfg *config.ProjectConfig, name, base string) error {
	if strings.EqualFold(name, strings.TrimSpace(cfg.LLM.Provider)) && base == view.NormalizeEndpoint(cfg.LLM.APIBase) {
		return nil // the one in use, whichever entry it was chosen by
	}
	if own, _ := cfg.FindProvider(name); base != "" && view.NormalizeEndpoint(own.APIBase) != base &&
		!strings.EqualFold(name, strings.TrimSpace(cfg.LLM.Provider)) {
		if cfg.Providers == nil {
			cfg.Providers = map[string]config.LLMConfig{}
		}
		pc := cfg.Providers[name]
		pc.Provider, pc.APIBase = cmp.Or(pc.Provider, name), base
		cfg.Providers[name] = pc
	}
	if err := cfg.SwitchTo(name); err != nil {
		return err
	}
	if base != "" && view.NormalizeEndpoint(cfg.LLM.APIBase) != base {
		cfg.LLM.APIBase = base
	}
	return nil
}

// setThinking puts the flag into an extra_body. What else is among the
// template's arguments is not the dialog's.
func setThinking(extra map[string]any, on bool) {
	had, _ := extra["chat_template_kwargs"].(map[string]any)
	kwargs := maps.Clone(had)
	if kwargs == nil {
		kwargs = map[string]any{}
	}
	kwargs["enable_thinking"] = on
	extra["chat_template_kwargs"] = kwargs
}

// applySettingsResult writes the settings-dialog result into cfg (main LLM
// block, providers mirror, per-model preset).
func applySettingsResult(cfg *config.ProjectConfig, r view.SettingsDialogResult) error {
	name, base := strings.TrimSpace(r.Provider.Key), view.NormalizeEndpoint(r.Provider.Endpoint)
	// An entry for another address than the one llm keeps is not llm's.
	elsewhere := strings.EqualFold(name, strings.TrimSpace(cfg.LLM.Provider)) &&
		view.NormalizeEndpoint(cfg.LLM.APIBase) == base && cfg.EntryElsewhere(name)
	if err := switchProvider(cfg, name, base); err != nil {
		return err
	}
	// Always persist non-empty API key (incl. local/vLLM/ngrok). Never wipe an
	// existing key with an empty field from the settings dialog.
	if k := strings.TrimSpace(r.APIKey); k != "" {
		cfg.LLM.APIKey = k
		cfg.KeyTyped("llm")
	}
	cfg.LLM.Model = r.Model.ID
	cfg.LLM.Temperature = r.Temperature
	cfg.LLM.MaxTokens = r.MaxTokens
	if r.TimeoutS > 0 {
		cfg.LLM.TimeoutS = r.TimeoutS
	}
	if cfg.LLM.ExtraBody == nil {
		cfg.LLM.ExtraBody = map[string]any{}
	}
	cfg.LLM.ExtraBody["num_ctx"] = r.NumCtx
	// Always persist an explicit thinking flag. Qwen3 defaults to thinking-on;
	// deleting the key leaves empty assistant content with no tool calls.
	setThinking(cfg.LLM.ExtraBody, r.EnableThinking)
	// Mirror into providers: so named lookups (orchestra / router) keep the key.
	if key := name; key != "" && !elsewhere {
		if cfg.Providers == nil {
			cfg.Providers = map[string]config.LLMConfig{}
		}
		pc := cfg.MirrorLLM(key, strings.TrimSpace(r.APIKey) != "")
		pc.MaxTokens = cfg.LLM.MaxTokens
		pc.Temperature = cfg.LLM.Temperature
		pc.ToolChoice = cfg.LLM.ToolChoice
		if r.TimeoutS > 0 {
			pc.TimeoutS = r.TimeoutS
		}
		if pc.ExtraBody == nil {
			pc.ExtraBody = map[string]any{}
		}
		pc.ExtraBody["num_ctx"] = r.NumCtx
		setThinking(pc.ExtraBody, r.EnableThinking)
		cfg.Providers[key] = pc
	}
	if cfg.LLM.ModelPresets == nil {
		cfg.LLM.ModelPresets = map[string]config.ModelPreset{}
	}
	thinkingVal := r.EnableThinking
	cfg.LLM.ModelPresets[r.Model.ID] = config.ModelPreset{
		Provider:       r.Provider.Key,
		APIBase:        view.NormalizeEndpoint(r.Provider.Endpoint),
		Temperature:    r.Temperature,
		MaxTokens:      r.MaxTokens,
		NumCtx:         r.NumCtx,
		EnableThinking: &thinkingVal,
	}
	return nil
}

// applySavedSettings updates in-memory state after a successful settings save
// and returns a tea.Cmd that respawns the core subprocess so the new model
// applies immediately. Returns nil for echo mode (no Binary) or on save error.
func (a *App) applySavedSettings(m settingsSavedMsg) tea.Cmd {
	if m.err != nil {
		a.session.AppendMessage(state.Message{
			Role: state.RoleSystem,
			Text: "[error] save config: " + m.err.Error(),
		})
		a.chat.SetMessages(a.session.Messages)
		return nil
	}
	a.cfg.Model = m.model.ID
	a.providerName = m.provider.Name
	a.statusBar.SetModel(m.model.ID)
	limit := int(m.numCtx)
	if limit <= 0 {
		limit = int(m.model.MaxContextLength)
	}
	a.chrome.modelContextLimit = limit
	budget := llm.PromptBudgetTokens(limit, m.maxTokens)
	if budget <= 0 {
		budget = limit
	}
	a.chrome.promptBudgetTokens = budget
	a.statusBar.SetModelCtx(budget)
	a.syncStatusBar()
	a.chat.SetMeta(a.cfg.Mode, a.cfg.Model)
	msg := fmt.Sprintf("[saved] %s · %s", m.provider.Name, m.model.ID)
	if a.cfg.Binary != "" {
		msg += " — reloading core…"
	}
	a.session.AppendMessage(state.Message{Role: state.RoleSystem, Text: msg})
	a.chat.SetMessages(a.session.Messages)
	return tea.Batch(a.respawnRPCCmd(), a.probeLLMCmd("settings", m.provider, "", m.model.ID))
}

// probeStartupCmd soft-checks the configured LLM after TUI connects to core.
func (a *App) probeStartupCmd() tea.Cmd {
	return a.probeLLMCmd("startup", a.currentProvider(), "", a.cfg.Model)
}

// probeLLMCmd asks the provider at the entry's address, with the key typed for it
// or else the one stored for that very address.
func (a *App) probeLLMCmd(phase string, p view.ProviderEntry, typed, model string) tea.Cmd {
	return func() tea.Msg {
		cfg := a.storedEndpoint(p)
		if typed != "" {
			config.SetKey(&cfg, typed)
		}
		cfg.Model, cfg.MaxTokens, cfg.TimeoutS = strings.TrimSpace(model), 32, 25
		kind := llm.ProbeModels
		if phase == "settings" || phase == "startup" {
			kind = llm.ProbeChat
			if cfg.Model == "" {
				cfg.Model = a.cfg.Model
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res := llm.Probe(ctx, cfg, kind)
		return llmProbeMsg{phase: phase, provider: p, result: res}
	}
}

// handleLLMProbe reacts to connectivity probe results.
func (a *App) handleLLMProbe(m llmProbeMsg) tea.Cmd {
	var after tea.Cmd
	if m.result.ContextTokens > 0 {
		// Keeps a lower user num_ctx; chrome updates via limitsAppliedMsg
		// with the *effective* window, not raw server max_model_len.
		after = a.discoveredLimitsCmd(m.result)
	}
	switch m.phase {
	case "endpoint":
		if !m.result.OK {
			msg := m.result.Err
			if m.result.Hint != "" {
				msg = m.result.Err + " · " + m.result.Hint
			}
			if ed, ok := a.topDialog().(*view.EndpointDialog); ok {
				ed.SetError(msg)
			}
			a.showToast("LLM ✗ · не пускает — исправь URL/ключ")
			return after
		}
		a.showToast(m.result.Summary())
		if a.orchFlow {
			a.popDialog() // endpoint
			return tea.Batch(after, a.pushModelDialog(m.provider))
		}
		return tea.Batch(after, a.pushModelDialog(m.provider))
	case "settings":
		if m.result.OK {
			a.showToast(m.result.Summary())
		} else {
			a.session.AppendMessage(state.Message{
				Role: state.RoleSystem,
				Text: "[warn] LLM probe: " + m.result.Summary(),
			})
			a.chat.SetMessages(a.session.Messages)
			a.showToast("Сохранено, но LLM не отвечает — проверь ключ/сервер")
		}
		return after
	case "startup":
		if m.result.OK {
			a.showToast(m.result.Summary())
			return after
		}
		a.session.AppendMessage(state.Message{
			Role: state.RoleSystem,
			Text: "[warn] LLM недоступен при старте: " + m.result.Summary() +
				"\nИсправь через /provider или orchestra llm-ping",
		})
		a.chat.SetMessages(a.session.Messages)
		a.showToast("LLM ✗ при старте — см. предупреждение")
		return after
	}
	return after
}

// discoveredLimitsCmd reconciles server max_model_len with user num_ctx
// (fill if unset, clamp if oversize, keep intentional lower windows) and
// clamps max_tokens when needed — for this session's chrome only.
//
// The result is not written to .orchestra.yml. A written window reads as the
// user's choice from then on: the model reloaded with a larger context keeps
// the old one, and a clean workspace is dirty after every start. core
// discovers the window again on its own start.
func (a *App) discoveredLimitsCmd(res llm.ProbeResult) tea.Cmd {
	if res.ContextTokens <= 0 {
		return nil
	}
	path, root := "", ""
	if a.cfgStore != nil {
		path, root = a.cfgStore.path, a.cfgStore.workspaceRoot
	}
	ctxTok := res.ContextTokens
	return func() tea.Msg {
		cfg, err := config.Load(path)
		if err != nil || cfg == nil {
			cfg = config.DefaultConfig(root)
		}
		lim := llm.ModelLimits{ContextTokens: ctxTok, MaxTokensCap: res.MaxTokensCap}
		beforeTok := cfg.LLM.MaxTokens
		beforeCtx := int(cfg.EffectiveNumCtx())
		llm.ApplyDiscoveredLimits(&cfg.LLM, lim)
		applied := int(cfg.EffectiveNumCtx())
		if applied <= 0 {
			applied = contextLenFromCfgExtra(cfg)
		}
		return limitsAppliedMsg{
			contextTokens: applied,
			serverMax:     ctxTok,
			maxTokens:     cfg.LLM.MaxTokens,
			clamped:       beforeTok > 0 && cfg.LLM.MaxTokens < beforeTok,
			ctxClamped:    beforeCtx > 0 && applied > 0 && beforeCtx > applied,
		}
	}
}

func contextLenFromCfgExtra(cfg *config.ProjectConfig) int {
	if cfg == nil || cfg.LLM.ExtraBody == nil {
		return 0
	}
	switch n := cfg.LLM.ExtraBody["num_ctx"].(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

// respawnRPCCmd shuts down the active core subprocess and spawns a fresh one
// against the just-saved config. Visible chat history stays; the agent run
// loop is reset and any in-flight tool calls are abandoned.
func (a *App) respawnRPCCmd() tea.Cmd {
	if a.cfg.Binary == "" {
		return nil
	}
	oldRPC := a.rpc
	oldCancel := a.rpcCancel
	a.rpc = nil
	a.coreFailed = false
	a.rpcCancel = nil
	a.rpcGen++ // old listener's pending events (incl. ConnectionClosed) become stale
	a.coreSessionID = ""
	// In-flight agent activity is killed by the close; reset UI state so the
	// header/status bar don't spin forever after respawn.
	if a.turn.IsRunning() {
		a.resetTurnFSM()
		a.chat.SetStreamCursor(false)
		a.session.EndTurn(a.now(), nil, false)
	}
	a.lastCommitDiff = nil
	a.permModal = nil
	a.perms.Reset()
	// Outstanding question/ask reqIDs die with the old client — a stale modal
	// would send its answer to the new core where nobody is waiting.
	a.questionModal = nil
	a.questionReqID = 0

	binary := a.cfg.Binary
	workspaceRoot := a.cfg.WorkspaceRoot
	projectID := a.cfg.ProjectID
	return func() tea.Msg {
		if oldRPC != nil {
			_ = oldRPC.Close()
		}
		if oldCancel != nil {
			oldCancel()
		}
		ctx, cancel := context.WithCancel(context.Background())
		client, err := rpcclient.Spawn(ctx, rpcclient.Config{
			Binary:        binary,
			WorkspaceRoot: workspaceRoot,
			ProjectID:     projectID,
		})
		return rpcSpawnedMsg{client: client, cancel: cancel, err: err}
	}
}

func (a *App) openOrchestraDialog() {
	drafts := []view.OrchestraRoleDraft{
		{Key: view.OrchestraRolePlanner, Label: "L5 · Orchestrator"},
		{Key: view.OrchestraRoleLead, Label: "L4 · Dept Leads"},
		{Key: view.OrchestraRoleComplex, Label: "L3 · Worker complex"},
		{Key: view.OrchestraRoleFocused, Label: "L3 · Worker focused"},
		{Key: view.OrchestraRoleMicro, Label: "L1 · Worker micro"},
		{Key: view.OrchestraRoleEmbed, Label: "Embeddings"},
	}
	ctx := view.OrchestraDialogCtx{Named: map[string]view.OrchestraNamedProvider{}}
	if a.cfg.ConfigPath != "" {
		if cfg, err := config.Load(a.cfg.ConfigPath); err == nil && cfg != nil {
			mainEntry, _ := view.FindProviderByKey(cfg.LLM.Provider)
			ctx.MainProvider = cfg.LLM.Provider
			ctx.MainAPIBase = cfg.LLM.APIBase
			ctx.MainKeySet = config.HasKey(cfg.LLM)
			ctx.MainModel = cfg.LLM.Model
			ctx.MainNeedsKey = mainEntry.NeedsKey
			ctx.FastProvider = strings.TrimSpace(cfg.LLM.Router.FastProvider)

			for name, pcfg := range cfg.Providers {
				needs := false
				label := name
				if cat, ok := view.FindProviderByKey(name); ok {
					needs = cat.NeedsKey
					label = cat.Name
				} else if pcfg.Provider != "" {
					if cat, ok := view.FindProviderByKey(pcfg.Provider); ok {
						needs = cat.NeedsKey
						label = cat.Name
					}
				}
				l, _ := cfg.EndpointOf(name)
				ctx.Named[name] = view.OrchestraNamedProvider{
					Key:        name,
					APIBase:    l.APIBase,
					KeySet:     config.HasKey(l),
					Model:      pcfg.Model,
					NeedsKey:   needs,
					Label:      label,
					Configured: true,
				}
			}
			// Seed catalog defaults into Named for status when not yet in YAML.
			for _, cat := range view.DialogProviders {
				if _, ok := ctx.Named[cat.Key]; ok {
					continue
				}
				n := view.OrchestraNamedProvider{
					Key:      cat.Key,
					APIBase:  cat.Endpoint,
					NeedsKey: cat.NeedsKey,
					Label:    cat.Name,
				}
				// Active llm: counts as configured for the green indicator.
				if cat.Key == cfg.LLM.Provider {
					n.Configured = true
					if cfg.LLM.APIBase != "" {
						n.APIBase = cfg.LLM.APIBase
					}
					n.KeySet = config.HasKey(cfg.LLM)
					n.Model = cfg.LLM.Model
				}
				ctx.Named[cat.Key] = n
			}

			drafts[0].Provider = cfg.Orchestra.Planner.Provider
			drafts[0].Model = cfg.Orchestra.Planner.Model
			tierMap := map[string]config.OrchestraTier{}
			for _, t := range cfg.Orchestra.Tiers {
				tierMap[strings.ToLower(t.Name)] = t
			}
			for i := range drafts {
				if drafts[i].Key == view.OrchestraRolePlanner {
					continue
				}
				if drafts[i].Key == view.OrchestraRoleEmbed {
					drafts[i].Provider = cfg.Embed.Provider
					drafts[i].Model = cfg.Embed.Model
					continue
				}
				if t, ok := tierMap[string(drafts[i].Key)]; ok {
					drafts[i].Provider = t.Provider
					drafts[i].Model = t.Model
				}
			}
		}
	}
	a.pushDialog(view.NewOrchestraDialog(drafts, ctx))
}

type orchestraSavedMsg struct {
	err error
}

func (a *App) persistOrchestraCmd(r view.OrchestraDialogResult) tea.Cmd {
	store := a.cfgStore
	return func() tea.Msg {
		err := store.Mutate(func(cfg *config.ProjectConfig) error {
			applyOrchestraResult(cfg, r)
			return nil
		})
		return orchestraSavedMsg{err: err}
	}
}

// applyOrchestraResult writes the orchestra-dialog result into cfg (named
// provider snapshots, planner/embed roles, tier list).
func applyOrchestraResult(cfg *config.ProjectConfig, r view.OrchestraDialogResult) {
	if cfg.Providers == nil {
		cfg.Providers = map[string]config.LLMConfig{}
	}
	// Persist Named snapshots (URL + API key) for providers used by roles.
	for name, n := range r.Named {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		used := false
		for _, role := range r.Roles {
			if strings.TrimSpace(role.Provider) == name {
				used = true
				break
			}
		}
		if !used {
			continue
		}
		pc := cfg.Providers[name]
		if pc.Provider == "" {
			pc.Provider = name
		}
		// Only one that was typed: the address the provider has now may be llm's
		// and the key of the entry for another.
		base := view.NormalizeEndpoint(n.APIBase)
		if now, ok := cfg.EndpointOf(name); base != "" && (!ok || base != view.NormalizeEndpoint(now.APIBase)) {
			pc.APIBase = base
		}
		if k := strings.TrimSpace(n.APIKey); k != "" {
			pc.APIKey = k
			if pc.APIBase == "" {
				pc.APIBase = base // typed for it
			}
		}
		if m := strings.TrimSpace(n.Model); m != "" {
			pc.Model = m
		}
		cfg.Providers[name] = pc
		if strings.TrimSpace(n.APIKey) != "" {
			cfg.KeyTyped("providers." + name)
		}
	}
	tiers := make([]config.OrchestraTier, 0, 3)
	for _, role := range r.Roles {
		prov := strings.TrimSpace(role.Provider)
		model := strings.TrimSpace(role.Model)
		// Ensure named provider exists in providers: (seed from catalog).
		if prov != "" {
			if _, ok := cfg.Providers[prov]; !ok {
				entry := config.LLMConfig{Provider: prov, Model: model}
				if cat, ok := view.FindProviderByKey(prov); ok {
					entry.APIBase = cat.Endpoint
					if cat.Key != "" && entry.Provider == "" {
						entry.Provider = cat.Key
					}
				}
				cfg.Providers[prov] = entry
			} else if model != "" {
				pc := cfg.Providers[prov]
				pc.Model = model
				cfg.Providers[prov] = pc
			}
		}
		switch role.Key {
		case view.OrchestraRolePlanner:
			cfg.Orchestra.Planner.Provider = prov
			cfg.Orchestra.Planner.Model = model
		case view.OrchestraRoleEmbed:
			cfg.Embed.Provider = prov
			cfg.Embed.Model = model
			cfg.Embed.APIBase = ""
			cfg.Embed.APIKey = ""
		case view.OrchestraRoleLead, view.OrchestraRoleComplex, view.OrchestraRoleFocused, view.OrchestraRoleMicro:
			tiers = append(tiers, config.OrchestraTier{
				Name:     string(role.Key),
				Provider: prov,
				Model:    model,
			})
		}
	}
	if len(tiers) > 0 {
		cfg.Orchestra.Tiers = tiers
		if cfg.Orchestra.DefaultTier == "" {
			cfg.Orchestra.DefaultTier = "focused"
		}
	}
}

func (a *App) clearOrchFlow() {
	a.orchFlow = false
	a.orchRoleIdx = -1
	a.orchPending = ""
	a.orchPendingP = view.ProviderEntry{}
	a.typed = typedKey{}
}

func (a *App) findOrchestraDialog() *view.OrchestraDialog {
	for i := len(a.dialogStack) - 1; i >= 0; i-- {
		if d, ok := a.dialogStack[i].(*view.OrchestraDialog); ok {
			return d
		}
	}
	return nil
}

func (a *App) popUntilOrchestra() {
	for len(a.dialogStack) > 0 {
		if _, ok := a.topDialog().(*view.OrchestraDialog); ok {
			return
		}
		a.popDialog()
	}
	a.orchFlow = false
}

func (a *App) applyOrchestraRoleMain() {
	od := a.findOrchestraDialog()
	if od == nil || a.orchRoleIdx < 0 {
		return
	}
	od.SetRole(a.orchRoleIdx, "", "")
}

func (a *App) applyOrchestraRoleChoice(key string, entry view.ProviderEntry, model, apiKey string) {
	od := a.findOrchestraDialog()
	if od == nil || a.orchRoleIdx < 0 {
		return
	}
	od.ApplyProviderChoice(a.orchRoleIdx, key, entry, model, apiKey)
}

func (a *App) providerEntryForOrchestra(key string, ctx view.OrchestraDialogCtx) view.ProviderEntry {
	key = strings.TrimSpace(key)
	if key == "" {
		return a.currentProvider()
	}
	if n, ok := ctx.Named[key]; ok {
		p, found := view.FindProviderByKey(key)
		if !found {
			p = view.ProviderEntry{
				Key:              key,
				Name:             n.Label,
				Endpoint:         n.APIBase,
				NeedsKey:         n.NeedsKey,
				Local:            true,
				EndpointEditable: true,
			}
		} else if n.APIBase != "" {
			p.Endpoint = n.APIBase
		}
		return a.hydrateProviderEndpoint(p)
	}
	if p, ok := view.FindProviderByKey(key); ok {
		return a.hydrateProviderEndpoint(p)
	}
	return a.currentProvider()
}
