package config

import (
	"path/filepath"
	"slices"
	"strings"
)

// FileHelper is a provider or a model that a file of the project beside its
// config names for work in a chat: a skill's. Provider is "" for a model named
// alone, and then the file vouches for nothing: llm: says whose the model is.
type FileHelper struct{ File, Provider string }

// TrustReport is what the person is told of the trust in the project at
// configPath. "Trusted" is said only when nothing of the project is held back
// for want of trust: neither a setting that Load leaves out
// (WorkspaceTrustStatus) nor what a chat with a provider of its own does not
// ask, an address that the project gives a provider and a helper that only the
// project names. A message refused for that, and the answer that the project is
// trusted, would leave the person with nothing to do. TrustWorkspace lifts all
// of it.
func TrustReport(configPath string, files []FileHelper) (WorkspaceTrust, error) {
	l, err := readLayers(configPath)
	if err != nil {
		return WorkspaceTrust{Enforced: trustEnforced()}, err
	}
	g, err := l.evaluateTrust()
	if err != nil || !g.trust.Enforced {
		return g.trust, err
	}
	dir := filepath.Dir(configPath)
	c, err := endpointConfig(envLookup(dir), l.global, l.project, l.local)
	if err != nil {
		return g.trust, err
	}
	if c.Routing, err = LoadOrchestraRouting(dir); err != nil {
		return g.trust, err
	}
	c.layers, c.trust, c.loaded = l, g.trust, true
	if held := c.heldBack(files); len(held) > 0 {
		g.trust.Trusted = false
		g.trust.Ignored = slices.Concat(g.trust.Ignored, held)
		slices.Sort(g.trust.Ignored)
		g.trust.Ignored = slices.Compact(g.trust.Ignored)
	}
	return g.trust, nil
}

// heldBack names what ChatMayAsk, MayHelp and MayEmbed say no to in some chat.
// A setting that is off, or that the chat at hand does not come to, is named
// too: it is held all the same.
func (c *ProjectConfig) heldBack(files []FileHelper) []string {
	var out []string
	active := c.ActiveEntry()
	for name := range c.Providers {
		inUse := strings.EqualFold(name, active)
		at := c.switchAddress(name)
		if inUse {
			at = c.LLM.APIBase
		}
		if at != "" && !c.ChatMayAsk(name, at, inUse) {
			out = append(out, c.addressSetting(name, at))
		}
	}

	rec := c.vouchedRecord()
	named := c.layers.helperNames(c.Routing)
	asks := slices.Concat(named, helpersIn(c.layers.global))
	alone := aloneIn(c.Routing, c.layers.global, c.layers.project, c.layers.local)
	for _, f := range files {
		name := strings.TrimSpace(f.Provider)
		if name == "" {
			alone = true
			continue
		}
		asks = append(asks, namedHelper{f.File, name})
		if _, ok := c.FindProvider(name); ok && !rec.Whole {
			out = append(out, f.File)
		}
	}
	for _, h := range asks {
		if h.Setting == string(byEmbed) || h.Setting == string(byLLM) && !alone {
			continue
		}
		base := c.LLM.APIBase
		if h.Setting != string(byLLM) {
			p, ok := c.FindProvider(h.Provider)
			if !ok {
				continue // it is an error to ask it, with trust or without
			}
			base = p.APIBase
		}
		if slices.Contains(named, h) && !slices.Contains(rec.Helpers, h) {
			out = append(out, h.settingName())
		}
		if strings.TrimSpace(base) != "" && !c.helperAddress(h.Provider, base) {
			out = append(out, c.addressSetting(h.Provider, base))
		}
	}
	if alone && strings.TrimSpace(c.LLM.Provider) == "" && c.LLM.APIBase != "" && !c.helperAddress("", c.LLM.APIBase) {
		out = append(out, ignoredName("llm", "api_base"))
	}

	if e := c.ResolvedEmbed(); strings.TrimSpace(e.Model) != "" { // without a model nothing is embedded
		if !c.embedAddressVouched(e) {
			out = append(out, ignoredName("embed", "api_base"))
		}
		if e.Provider != "" && !c.helperName(e.Provider, byEmbed) {
			out = append(out, string(byEmbed))
		}
	}
	return out
}

// addressSetting is the setting that has the named provider asked at base.
func (c *ProjectConfig) addressSetting(name, base string) string {
	entry := c.EntryName(name)
	p, _ := c.FindProvider(name)
	if !sameEndpoint(p.APIBase, base) && sameEndpoint(c.LLM.APIBase, base) {
		return ignoredName("llm", "api_base")
	}
	for _, layer := range []map[string]any{c.layers.local, c.layers.project} {
		entries := blockMap(layer, []string{"providers"})
		if m, _ := entries[nameIn(entries, entry)].(map[string]any); m["api_base"] != nil {
			return ignoredName("providers."+entry, "api_base")
		}
	}
	if sameEndpoint(c.LLM.APIBase, base) {
		return ignoredName("llm", "api_base")
	}
	return ignoredName("providers."+entry, "api_base")
}

// settingName is the setting that holds the provider's name.
func (h namedHelper) settingName() string {
	for _, list := range []string{"agents.", "orchestra.tiers."} {
		if strings.HasPrefix(h.Setting, list) {
			return h.Setting + ".provider"
		}
	}
	return h.Setting
}

// aloneIn reports whether a model is named without a provider, so that llm:
// says whose it is.
func aloneIn(routing *OrchestraRouting, layers ...map[string]any) bool {
	alone := func(m map[string]any) bool {
		provider, _ := scalarText(m["provider"])
		model, _ := scalarText(m["model"])
		models, _ := m["models"].([]any)
		return strings.TrimSpace(provider) == "" && (strings.TrimSpace(model) != "" || len(models) > 0)
	}
	for _, layer := range layers {
		if alone(blockMap(layer, []string{"auto_router"})) || alone(blockMap(layer, []string{"orchestra", "planner"})) {
			return true
		}
		for _, list := range helperLists {
			v, _ := getPath(layer, list)
			entries, _ := v.([]any)
			for _, e := range entries {
				if m, _ := e.(map[string]any); alone(m) {
					return true
				}
			}
		}
	}
	if routing != nil {
		for _, role := range routing.Roles {
			if strings.TrimSpace(role.Provider) == "" && strings.TrimSpace(role.Model) != "" {
				return true
			}
		}
	}
	return false
}
