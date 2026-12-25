package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
)

// Who else gets a chat's text.
//
// A turn asks more than the chat's model: a fallback, a fast model that compacts
// or chooses the mode, the models of agents, tiers and skills. Their names and
// addresses are settings, and a project's file has them too. In a chat whose
// provider the person chose, one of these is asked only where the person has
// vouched for both: the address as for the chosen provider (ChatMayAsk), and the
// name by having it in their own ~/.orchestra/config.yml, by trusting the
// workspace, or by saving it through Orchestra. A chat that has chosen nothing
// follows the project in this as in its model.

// NamedBy is who named a helper.
type NamedBy string

const (
	// ByConfig: a setting of the config, whose files say which of them it was,
	// or the model in a turn.
	ByConfig NamedBy = ""
	// ByFallback and ByRouter are that one setting, of llm: or of an entry.
	ByFallback NamedBy = ".fallback_provider"
	ByRouter   NamedBy = ".router.fast_provider"
	// ByProject: a file of the project's other than its config, a skill.
	ByProject NamedBy = "project"
	// ByPerson: a file in the person's home folder.
	ByPerson NamedBy = "person"

	// byLLM: a model was named alone, so llm: says whose it is.
	byLLM NamedBy = "llm.provider"
)

// says reports whether the pair "setting=name" is about the named provider and
// in a setting that may be the one meant.
func (by NamedBy) says(pair, name string) bool {
	setting, n, _ := strings.Cut(pair, "=")
	if n != name {
		return false
	}
	if by == ByConfig {
		return setting != string(byLLM)
	}
	return strings.HasSuffix(setting, string(by))
}

// chatOwn is what a chat's config knows of the choice it was made for.
type chatOwn struct {
	provider string
	held     func(name string)
}

// ChosenByPerson marks the config of a chat (ForChat) whose provider or model
// the person chose. provider is "" where the project's llm: has no name.
func (c *ProjectConfig) ChosenByPerson(provider string) {
	c.own = &chatOwn{provider: strings.TrimSpace(provider)}
}

// Listening is c with a function that is told of each helper that was not asked
// for want of trust. c, which several chats may share, is not changed.
func (c *ProjectConfig) Listening(held func(name string)) *ProjectConfig {
	if c.own == nil {
		return c
	}
	out := *c
	out.own = &chatOwn{provider: c.own.provider, held: held}
	return &out
}

// TellHeld says that the named helper was not asked.
func (c *ProjectConfig) TellHeld(name string) {
	if c != nil && c.own != nil && c.own.held != nil {
		c.own.held(name)
	}
}

// MayHelp reports whether the named provider at base may get the text of c's
// chat. "" is the provider of the project's llm:, for a model named alone.
func (c *ProjectConfig) MayHelp(name, base string, by NamedBy) bool {
	if c == nil || c.own == nil {
		return true
	}
	chosen, at := c.own.provider, c.LLM.APIBase
	c = c.Project()
	if !c.loaded || !c.trust.Enforced {
		return true
	}
	name = strings.TrimSpace(name)
	alone := name == ""
	if alone {
		name, by = strings.TrimSpace(c.LLM.Provider), byLLM
	}
	if sameEndpoint(base, at) && (strings.EqualFold(name, chosen) || alone && strings.EqualFold(c.EntryInUse(), chosen)) {
		return true // the chat's own provider
	}
	return c.helperAddress(name, base) && c.helperName(name, by)
}

// helperAddress reports whether the person has vouched for base as the address
// of the named provider. An entry without one of its own may go where llm does.
func (c *ProjectConfig) helperAddress(name, base string) bool {
	isLLMs := sameEndpoint(base, c.LLM.APIBase)
	if c.vouched(name, base, isLLMs && strings.EqualFold(name, strings.TrimSpace(c.LLM.Provider))) {
		return true
	}
	entry, there := c.Providers[c.EntryName(name)]
	return there && isLLMs && strings.TrimSpace(entry.APIBase) == "" && c.vouched(c.LLM.Provider, base, true)
}

func (c *ProjectConfig) helperName(name string, by NamedBy) bool {
	rec := c.vouchedRecord()
	switch by {
	case ByPerson:
		return true
	case ByProject:
		return rec.Whole
	}
	if name == "" {
		return true // the project's llm:, which has no name to vouch for
	}
	name = strings.ToLower(name)
	named := false
	for _, pair := range c.layers.helperNames(c.Routing) {
		if by.says(pair, name) {
			if !slices.Contains(rec.Names, pair) {
				return false
			}
			named = true
		}
	}
	if named {
		return true
	}
	for setting, n := range helpersIn(c.layers.global) {
		if by.says(setting+"="+n, name) {
			return true
		}
	}
	// Named in no file that was read: by a change that has been saved since, or
	// by the model.
	return rec.Whole || slices.ContainsFunc(rec.Names, func(pair string) bool { return by.says(pair, name) })
}

// helperPaths are the settings that name a provider which gets the text of a
// turn, beside those in lists (helpersIn).
var helperPaths = [][]string{
	{"llm", "provider"},
	{"llm", "fallback_provider"}, {"providers", "*", "fallback_provider"},
	{"llm", "router", "fast_provider"}, {"providers", "*", "router", "fast_provider"},
	{"auto_router", "provider"},
	{"orchestra", "planner", "provider"},
}

// helpersIn is the provider each of a layer's settings names, in lower case.
func helpersIn(m map[string]any) map[string]string {
	out := map[string]string{}
	add := func(setting, name string) {
		if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
			out[strings.ToLower(setting)] = name
		}
	}
	for _, pat := range helperPaths {
		for _, p := range expandPath(m, pat) {
			add(strings.Join(p, "."), textOf(blockMap(m, p[:len(p)-1]), p[len(p)-1]))
		}
	}
	for _, list := range [][]string{{"orchestra", "tiers"}, {"agents"}} {
		v, _ := getPath(m, list)
		entries, _ := v.([]any)
		for i, e := range entries {
			entry, _ := e.(map[string]any)
			which := textOf(entry, "name")
			if which == "" {
				which = fmt.Sprint(i)
			}
			add(strings.Join(list, ".")+"."+which, textOf(entry, "provider"))
		}
	}
	// This one helps by its name alone.
	entries := blockMap(m, []string{"providers"})
	if _, there := entries[nameIn(entries, "fast")]; there {
		add("providers.fast", "fast")
	}
	return out
}

// helperNames are the providers that the project names as helpers and the
// person's file does not name in the same place, as "setting=name", sorted.
func (l configLayers) helperNames(routing *OrchestraRouting) []string {
	theirs, out := helpersIn(l.global), []string{}
	for _, layer := range []map[string]any{l.project, l.local} {
		for setting, name := range helpersIn(layer) {
			if theirs[setting] != name {
				out = append(out, setting+"="+name)
			}
		}
	}
	if routing != nil {
		for tier, role := range routing.Roles {
			if name := strings.ToLower(strings.TrimSpace(role.Provider)); name != "" {
				out = append(out, RoutingFileName+"."+strings.ToLower(strings.TrimSpace(tier))+"="+name)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// savedNames is savedAddresses for the names of helpers.
func (e trustedEntry) savedNames(from, to []string) []string {
	var out []string
	for _, pair := range to {
		if !slices.Contains(from, pair) || slices.Contains(e.Names, pair) {
			out = append(out, pair)
		}
	}
	return out
}

// AddressMark stands for the address base of the named provider where only
// whether it has changed matters. An address may hold a secret.
func AddressMark(name, base string) string {
	if base = scopedBase(base, name); base == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(base))
	return hex.EncodeToString(sum[:8])
}

// MovedByProject reports whether the named provider is at another address now,
// base, than when mark was made of it, and nobody but the project's file says
// so. inUse is ChatMayAsk's.
func (c *ProjectConfig) MovedByProject(name, mark, base string, inUse bool) bool {
	c = c.Project()
	return mark != "" && mark != AddressMark(name, base) && c.loaded && c.trust.Enforced && !c.vouched(name, base, inUse)
}
