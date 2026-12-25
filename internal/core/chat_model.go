package core

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// A chat may have a model of its own (session.message: provider, model,
// reasoning_effort). It stands where the project's llm: does: the chat's turns
// run on a view of the pinned core whose config has the chat's model in llm:
// and whose client is that model's, so the window, the compaction, the
// subagents, the fallback and the prices follow it without knowing of it. What
// the config names beside llm: — an agent's model, a tier's, the fast one —
// stays the project's (config.ForChat). The provider is taken from the config
// by the function runtime.set_model takes it by, with the same rules for which
// key goes to which address.

const (
	// chatLimitsTimeout bounds the ask for the window of a chat's model, which
	// its turn waits for: the window decides how the turn is cut.
	chatLimitsTimeout = 4 * time.Second
	// chatLimitsAgain is when a server that did not answer is asked again.
	chatLimitsAgain = time.Minute
	// maxChatModels bounds the clients that are kept. The one that was used
	// longest ago goes; a chat whose client is gone gets a new one.
	maxChatModels = 32
)

// chatModels keeps what was made for each choice: a client remembers that it
// moved to its fallback, and a server need not be asked for a window at every
// message.
type chatModels struct {
	mu   sync.Mutex
	made map[sessionfile.ModelChoice]*chatModel
	used map[sessionfile.ModelChoice]uint64 // when: a count of the uses
	uses uint64
}

// get is what was made for the choice, nil for nothing.
func (s *chatModels) get(choice sessionfile.ModelChoice) *chatModel {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.made[choice]
	if m != nil {
		s.uses++
		s.used[choice] = s.uses
	}
	return m
}

// put keeps m for the choice in the place of was. When another turn was first,
// with the same config, what it made is returned: one client for both.
func (s *chatModels) put(choice sessionfile.ModelChoice, was, m *chatModel) *chatModel {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now := s.made[choice]; now != was && now != nil && now.project == m.project {
		return now
	}
	if s.made == nil {
		s.made, s.used = map[sessionfile.ModelChoice]*chatModel{}, map[sessionfile.ModelChoice]uint64{}
	}
	if _, there := s.made[choice]; !there && len(s.made) >= maxChatModels {
		oldest := choice
		for c := range s.made {
			if oldest == choice || s.used[c] < s.used[oldest] {
				oldest = c
			}
		}
		delete(s.made, oldest)
		delete(s.used, oldest)
	}
	s.uses++
	s.made[choice], s.used[choice] = m, s.uses
	return m
}

// chatModel is one choice made up. It is not changed once it is kept.
type chatModel struct {
	project  *config.ProjectConfig // what it was made from
	from     chatSettings
	cfg      *config.ProjectConfig
	client   llm.Client
	limits   llm.ModelLimits
	askAgain time.Time // zero: the server has answered
}

// chosenModel is the choice a chat has after a message that says p: what is
// absent stays. The provider and the model are one choice: either of them empty
// with nothing beside it takes both away. The effort is another.
func (c *Core) chosenModel(has sessionfile.ModelChoice, p SessionMessageParams) (sessionfile.ModelChoice, error) {
	if p.ReasoningEffort != nil {
		effort := strings.ToLower(strings.TrimSpace(*p.ReasoningEffort))
		if effort != "" && !slices.Contains(llm.ReasoningEfforts, effort) {
			return has, protocol.NewError(protocol.InvalidParams, fmt.Sprintf("unknown reasoning_effort %q (want %s)", effort, strings.Join(llm.ReasoningEfforts, "|")), nil)
		}
		has.ReasoningEffort = effort
	}
	if p.Provider == nil && p.Model == nil {
		return has, nil
	}
	var provider, model string
	if p.Provider != nil {
		provider = strings.TrimSpace(*p.Provider)
	}
	if p.Model != nil {
		model = strings.TrimSpace(*p.Model)
	}
	out := sessionfile.ModelChoice{ReasoningEffort: has.ReasoningEffort}
	if provider == "" && model == "" {
		return out, nil
	}
	project := c.cfg.Project()
	if provider == "" && p.Provider == nil {
		provider = has.Provider
	}
	if provider == "" {
		// By its name: a model of this provider says nothing to the one the
		// project may move to.
		provider = project.EntryInUse()
	}
	if provider != "" {
		provider = project.EntryName(provider)
	}
	active := strings.EqualFold(provider, strings.TrimSpace(project.LLM.Provider))
	at := project.LLM
	if !active {
		var err error
		if at, err = project.ResolveProvider(provider); err != nil {
			return has, providerUnavailable(provider, err.Error())
		}
	}
	if model == "" {
		if model = strings.TrimSpace(at.Model); model == "" {
			return has, protocol.NewError(protocol.InvalidParams, fmt.Sprintf("provider %q has no model of its own; name one", provider),
				map[string]any{"reason": "no_model", "provider": provider})
		}
	}
	out.Provider, out.Model = provider, model
	if cat, ok := llm.FindCatalogProvider(provider); ok && cat.DefaultAPIBase != "" {
		out.OwnAddress = normaliseAPIBase(at.APIBase) != normaliseAPIBase(cat.DefaultAPIBase)
	}
	return out, nil
}

// providerUnavailable refuses a turn whose provider cannot be had. It names the
// provider; another one is never taken instead.
func providerUnavailable(name, why string) error {
	return protocol.NewError(protocol.InvalidParams, fmt.Sprintf("the provider %q chosen for this chat is not available: %s", name, why),
		map[string]any{"reason": "provider_unavailable", "provider": name})
}

// needsTrust is providerUnavailable where trusting the workspace is a way on.
func needsTrust(name, why string) error {
	return protocol.NewError(protocol.InvalidParams, fmt.Sprintf("the provider %q chosen for this chat is not available: %s. Nothing was sent. Trust this project (`orchestra trust` or its settings) or choose another provider", name, why),
		map[string]any{"reason": "provider_unavailable", "provider": name, "needs_trust": true})
}

// chatView is c with the config of a chat that made the choice and the
// project's client: what a turn is read by before it is the session's. A choice
// that cannot be had is refused here; nobody is asked for anything.
func (c *Core) chatView(choice sessionfile.ModelChoice) (*Core, error) {
	if choice == (sessionfile.ModelChoice{}) {
		return c, nil
	}
	cfg, _, err := c.chatConfig(choice)
	if err != nil {
		return nil, err
	}
	view := *c
	view.cfg = cfg
	return &view, nil
}

// forChat is c with the model a chat chose; c, a pinned core, when it chose
// none. named says that the person has just named it: a client that has gone over
// to its fallback is then left for a new one, which asks the provider again.
// The ask for the model's window ends with ctx.
func (c *Core) forChat(ctx context.Context, choice sessionfile.ModelChoice, named bool) (*Core, error) {
	if choice == (sessionfile.ModelChoice{}) {
		return c, nil
	}
	was := c.chats.get(choice)
	due := was != nil && !was.askAgain.IsZero() && time.Now().After(was.askAgain)
	moved := false
	if was != nil && named {
		_, _, moved = llm.FallbackInUse(was.client)
	}
	if was != nil && was.project == c.cfg && !due && !moved {
		return c.on(was), nil
	}

	cfg, own, err := c.chatConfig(choice)
	if err != nil {
		return nil, err
	}
	m := &chatModel{project: c.cfg, cfg: cfg, from: settingsOf(cfg)}
	if was != nil && reflect.DeepEqual(was.from, m.from) {
		// A setting that has nothing to do with it was changed: the client
		// stays, and with it the fallback it may have moved to.
		m.client, m.limits, m.askAgain = was.client, was.limits, was.askAgain
		if moved {
			m.client = nil
		}
	}
	if own && (m.client == nil || due) {
		lim, answered := c.chatLimits(ctx, cfg.LLM)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if m.askAgain = (time.Time{}); !answered {
			m.askAgain = time.Now().Add(chatLimitsAgain)
			if m.limits != (llm.ModelLimits{}) {
				lim = m.limits // what it said when it answered
			}
		}
		if lim != m.limits {
			m.client, m.limits = nil, lim
		}
	}
	cfg.ApplyLimits(m.limits)
	switch {
	case c.llmClientInjected:
		m.client = c.llmClient
	case m.client == nil:
		m.client = llm.BuildClient(cfg.LLM, chatRegistry(cfg), c.newLLMLogger())
	}

	return c.on(c.chats.put(choice, was, m)), nil
}

// on is the view of c with m in the place of the project's llm:.
func (c *Core) on(m *chatModel) *Core {
	view := *c
	view.cfg, view.llmClient = m.cfg, m.client
	return &view
}

// chatLimits is the window of l's model: what the server says, else what the
// catalogue knows. answered is false when the server did not answer.
func (c *Core) chatLimits(ctx context.Context, l config.LLMConfig) (lim llm.ModelLimits, answered bool) {
	answered = true
	if !c.llmClientInjected {
		ctx, cancel := context.WithTimeout(ctx, chatLimitsTimeout)
		defer cancel()
		var err error
		if lim, err = llm.DiscoverModelLimits(ctx, l); err == nil && lim.ContextTokens > 0 {
			return lim, true
		}
		answered = err == nil
	}
	lim, _ = llm.CatalogModelLimits(l)
	return lim, answered
}

// chatConfig is the project's config with the chosen model in llm:. own is
// false when the choice is only an effort, or names what the project has: the
// model's window is then the one the project found.
func (c *Core) chatConfig(choice sessionfile.ModelChoice) (cfg *config.ProjectConfig, own bool, err error) {
	project := c.cfg
	other := choice.Provider != "" && !strings.EqualFold(choice.Provider, strings.TrimSpace(project.LLM.Provider))
	own = other || choice.Model != "" && choice.Model != strings.TrimSpace(project.LLM.Model)
	cfg = project.ForChat(!own)
	if other {
		if choice.OwnAddress && strings.TrimSpace(project.Providers[project.EntryName(choice.Provider)].APIBase) == "" {
			return nil, false, providerUnavailable(choice.Provider, "the config no longer has an address for it")
		}
		chosen, err := project.ResolveProvider(choice.Provider)
		if err != nil {
			return nil, false, providerUnavailable(choice.Provider, err.Error())
		}
		if err := switchProvider(cfg, choice.Provider, chosen); err != nil {
			return nil, false, providerUnavailable(choice.Provider, err.Error())
		}
		takeTraits(&cfg.LLM, chosen)
	}
	if own {
		if choice.Model == "" {
			return nil, false, providerUnavailable(choice.Provider, "no model was chosen of it")
		}
		cfg.LLM.Model = choice.Model
		if !other {
			cfg.LLM.PromptFamily = "" // the project's model's; the name of this one tells
		}
		if mi, ok := llm.LookupModelInfo(choice.Model); ok && mi.CapsKnown && llm.IsKnownCloudEndpoint(cfg.LLM.APIBase) {
			cfg.LLM.Multimodal = mi.Vision
		}
	}
	if choice.ReasoningEffort != "" {
		// Its own value: the project's is shared by every copy of the config.
		cfg.LLM.Reasoning = &llm.ReasoningConfig{Effort: choice.ReasoningEffort}
	}
	if choice.Provider != "" {
		if err := mayBeAsked(cfg, choice.Provider, !other); err != nil {
			return nil, false, err
		}
	}
	return cfg, own, nil
}

// takeTraits puts into l what the provider's own entry says of how its model is
// talked to. The project's values are about another model.
func takeTraits(l *config.LLMConfig, entry config.LLMConfig) {
	l.PromptFamily, l.Multimodal, l.Azure = entry.PromptFamily, entry.Multimodal, entry.Azure
	l.ResponseFormatType, l.SupportsJSONSchema, l.ToolChoice = entry.ResponseFormatType, entry.SupportsJSONSchema, entry.ToolChoice
	if entry.Reasoning != nil {
		l.Reasoning = entry.Reasoning
	}
}

// mayBeAsked refuses a provider that would be asked at an address the project
// gave its name and nobody has trusted, one whose settings are not in effect for
// want of trust, and one that would be asked without the credential it needs.
// inUse: it is the provider of the project's llm:. It runs no token command: the
// first request does, and the turn can be cancelled then.
func mayBeAsked(cfg *config.ProjectConfig, name string, inUse bool) error {
	l := cfg.LLM
	if !cfg.ChatMayAsk(name, l.APIBase, inUse) {
		return needsTrust(name, "this project's file gives it an address that your own settings do not, and nobody has trusted that")
	}
	if strings.TrimSpace(l.APIKey) != "" || l.Auth != nil {
		return nil
	}
	if trust := cfg.Trust(); trust.Enforced && !trust.Trusted {
		prefix := "providers." + strings.ToLower(cfg.EntryName(name)) + "."
		if slices.ContainsFunc(trust.Ignored, func(s string) bool { return strings.HasPrefix(strings.ToLower(s), prefix) }) {
			return needsTrust(name, "this workspace is not trusted, and its settings for the provider are not in effect")
		}
	}
	if l.TokenSource != nil {
		// Without an auth block it is no sign-in: the config put it there to say
		// why there is no key, and it does so at once.
		if _, err := l.TokenSource(); err != nil {
			return providerUnavailable(name, err.Error())
		}
		return nil
	}
	for _, n := range []string{name, l.Provider} { // an entry may have a name of its own
		if cat, ok := llm.FindCatalogProvider(n); ok && llm.KeyRequired(cat, l.APIBase) {
			return providerUnavailable(name, "it has no API key")
		}
	}
	return nil
}

// chatRegistry is where the client of a chat looks up its fallback and its fast
// model: what those have of llm: they have of the project's, not of the chat's.
func chatRegistry(cfg *config.ProjectConfig) llm.ProviderRegistry {
	project, named := cfg.Project(), make(map[string]llm.LLMConfig, len(cfg.Providers))
	for name := range cfg.Providers {
		p, ok := project.FindProvider(name)
		if !ok { // the provider the chat has left, which llm: alone had
			p, _ = cfg.FindProvider(name)
		}
		named[name] = p
	}
	return llm.NewProviderRegistry(cfg.LLM, named)
}

// chatSettings is what a chat's client is made of, to be compared.
type chatSettings struct {
	llm       config.LLMConfig
	providers map[string]config.LLMConfig
	tokens    []string // whose credential is a token source: functions cannot be compared
}

func settingsOf(cfg *config.ProjectConfig) chatSettings {
	s := chatSettings{llm: cfg.Clone().LLM, providers: chatRegistry(cfg).Named}
	if s.llm.TokenSource != nil {
		s.llm.TokenSource, s.tokens = nil, []string{""}
	}
	for _, name := range slices.Sorted(maps.Keys(s.providers)) {
		if p := s.providers[name]; p.TokenSource != nil {
			p.TokenSource = nil
			s.providers[name], s.tokens = p, append(s.tokens, name)
		}
	}
	return s
}

// choiceOnWire is the choice as session.get gives it, nil for none.
func choiceOnWire(c sessionfile.ModelChoice) *wire.ModelChoice {
	if c == (sessionfile.ModelChoice{}) {
		return nil
	}
	return &wire.ModelChoice{Provider: c.Provider, Model: c.Model, ReasoningEffort: c.ReasoningEffort}
}
