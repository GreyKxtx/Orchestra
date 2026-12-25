package core

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/orchestra/orchestra/internal/app"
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
// stays the project's (config.ForChat), and works for the chat when the person
// has vouched for it (app.ModelFor); else the chat's own model does. The
// provider is taken from the config by the function runtime.set_model takes it
// by, with the same rules for which key goes to which address.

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

	configs atomic.Int64 // how many chatConfig has made, for the tests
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
	label    string    // the provider, as the person knows it
	askAgain time.Time // zero: the server has answered
}

// chosenModel is what a chat has chosen after a message, with the config that
// was made to find that it can be had. Making it takes milliseconds, so a
// message makes it once.
type chosenModel struct {
	has    sessionfile.ModelChoice // before the message
	choice sessionfile.ModelChoice

	project *config.ProjectConfig // cfg and own are chatConfig's for it; nil: not made
	cfg     *config.ProjectConfig
	own     bool
}

// configFor is the config of a chat with ch's choice in c's project.
func (ch chosenModel) configFor(c *Core) (cfg *config.ProjectConfig, own bool, err error) {
	if project := c.cfg.Project(); ch.project != project {
		c.chats.configs.Add(1)
		return chatConfig(project, ch.choice)
	}
	return ch.cfg, ch.own, nil
}

// made is ch with the config for c's project, and with the address its provider
// has there.
func (ch chosenModel) made(c *Core) (chosenModel, error) {
	cfg, own, err := ch.configFor(c)
	if err != nil {
		return ch, err
	}
	ch.project, ch.cfg, ch.own = c.cfg.Project(), cfg, own
	if ch.choice.Provider != "" || ch.choice.Model != "" {
		ch.choice.Address = config.AddressMark(ch.choice.Provider, cfg.LLM.APIBase)
	}
	return ch, nil
}

// choose is the choice a chat that has one has after a message that says p.
func (c *Core) choose(has sessionfile.ModelChoice, p SessionMessageParams) (chosenModel, error) {
	choice, err := c.choiceAfter(has, p)
	ch := chosenModel{has: has, choice: choice}
	if err != nil || choice == (sessionfile.ModelChoice{}) {
		return ch, err
	}
	// The address goes on with the ones the person has given the provider since:
	// from here on, only another change by the project is news.
	return ch.made(c)
}

// choiceAfter is the choice without its config: what the message leaves out
// stays. The provider and the model are one choice: either of them empty with
// nothing beside it takes both away. The effort is another. A provider or a model
// that is named has no Address yet.
func (c *Core) choiceAfter(has sessionfile.ModelChoice, p SessionMessageParams) (sessionfile.ModelChoice, error) {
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

// heldFallback is err, or the refusal of a turn whose provider could not be
// reached and whose fallback may not have the chat's text.
func heldFallback(err error) error {
	var held *app.HeldFallbackError
	if !errors.As(err, &held) {
		return err
	}
	return protocol.NewError(protocol.InvalidParams, fmt.Sprintf("the provider %q cannot be reached. This project's file names or addresses its fallback %q, and nobody has trusted that, so nothing was sent there. Trust this project (`orchestra trust` or its settings) or choose another provider", held.Provider, held.Fallback),
		map[string]any{"reason": "provider_unavailable", "provider": held.Provider, "fallback": held.Fallback, "needs_trust": true})
}

// heldHelpers passes on which helper a chat's view did without. The view is made
// before the turn has somebody to tell.
type heldHelpers struct {
	mu   sync.Mutex
	own  string // the chat's provider, which works in its place
	name string // the first one
	tell func(name, own string)
}

func (h *heldHelpers) note(name string) {
	h.mu.Lock()
	first := h.name == ""
	if first {
		h.name = name
	}
	tell := h.tell
	h.mu.Unlock()
	if first && tell != nil {
		tell(name, h.own)
	}
}

// listen has tell told, of what was noted before too.
func (h *heldHelpers) listen(tell func(name, own string)) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.tell = tell
	name := h.name
	h.mu.Unlock()
	if name != "" {
		tell(name, h.own)
	}
}

// chatView is c with the config of a chat that made the choice, and the
// project's client: what a turn is read by before it is the session's. A choice
// that cannot be had is refused here; nobody is asked for anything.
func (c *Core) chatView(ch chosenModel) *Core {
	if ch.cfg == nil {
		return c
	}
	view := *c
	view.cfg = ch.cfg
	return &view
}

// forChat is c with the model a chat chose; c, a pinned core, when it chose
// none. named says that the person has just named it: a client that has gone over
// to its fallback is then left for a new one, which asks the provider again.
// The ask for the model's window ends with ctx.
func (c *Core) forChat(ctx context.Context, ch chosenModel, named bool) (*Core, error) {
	choice := ch.choice
	if choice == (sessionfile.ModelChoice{}) {
		return c, nil
	}
	was := c.chats.get(choice)
	due := was != nil && !was.askAgain.IsZero() && time.Now().After(was.askAgain)
	moved := false
	if was != nil && named {
		_, _, moved = llm.FallbackInUse(was.client)
	}
	// For every message: what is trusted may have been changed by another process.
	cfg, own, err := ch.configFor(c)
	if err != nil {
		return nil, err
	}
	m := &chatModel{project: c.cfg, cfg: cfg, from: settingsOf(cfg), label: choice.Provider}
	if m.label == "" {
		m.label = providerLabelOf(cfg)
	}
	same := was != nil && reflect.DeepEqual(was.from, m.from)
	if same && was.project == c.cfg && !due && !moved {
		return c.on(was), nil
	}
	if same {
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
		m.client = app.BuildClient(cfg, m.label, c.newLLMLogger())
	}

	return c.on(c.chats.put(choice, was, m)), nil
}

// on is the view of c with m in the place of the project's llm:.
func (c *Core) on(m *chatModel) *Core {
	view := *c
	view.held = &heldHelpers{own: m.label}
	view.cfg, view.llmClient = m.cfg.Listening(view.held.note), m.client
	if m.from.held.Fast != "" {
		view.held.note(m.from.held.Fast)
	}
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
func chatConfig(project *config.ProjectConfig, choice sessionfile.ModelChoice) (cfg *config.ProjectConfig, own bool, err error) {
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
	if choice.Provider == "" && choice.Model == "" {
		return cfg, own, nil
	}
	if cfg.MovedByProject(choice.Provider, choice.Address, cfg.LLM.APIBase, !other) {
		return nil, false, addressChanged(choice.Provider)
	}
	cfg.ChosenByPerson(choice.Provider)
	return cfg, own, nil
}

// addressChanged refuses a provider that the project's file has moved since the
// chat chose it.
func addressChanged(name string) error {
	called := fmt.Sprintf("the provider %q", name)
	if name == "" {
		called = "the project's provider"
	}
	return protocol.NewError(protocol.InvalidParams, called+" chosen for this chat has another address now: this project's file was changed since you chose it. Nothing was sent. Choose the provider again to accept the new address, or choose another one",
		map[string]any{"reason": "provider_unavailable", "provider": name, "address_changed": true})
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

// chatSettings is what a chat's client is made of, to be compared.
type chatSettings struct {
	llm       config.LLMConfig // without what is held
	held      app.Held
	providers map[string]config.LLMConfig
	tokens    []string // whose credential is a token source: functions cannot be compared
}

func settingsOf(cfg *config.ProjectConfig) chatSettings {
	reg := app.Registry(cfg)
	s := chatSettings{providers: reg.Named}
	s.llm, s.held = app.WithoutHeld(cfg, reg, cfg.Clone().LLM)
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
