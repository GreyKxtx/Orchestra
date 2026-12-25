package config

import (
	"cmp"
	"strings"

	llmpkg "github.com/orchestra/orchestra/llm"
)

// Where a provider goes and what it is sent there is one answer. Whoever takes
// the address from one block and the key from another pairs what nobody chose,
// so nothing outside this package does (TestAKeyIsReadOnlyWithItsAddress).

// EndpointOf is the address of the named provider with the credential for it:
// llm for "" and the one in use, else what it would be if it were chosen.
func (c *ProjectConfig) EndpointOf(name string) (LLMConfig, bool) {
	name = strings.TrimSpace(name)
	entry := c.EntryName(name)
	_, there := c.Providers[entry]
	if name == "" || strings.EqualFold(entry, c.ActiveEntry()) || !there && strings.EqualFold(name, strings.TrimSpace(c.LLM.Provider)) {
		l := c.LLM
		if strings.TrimSpace(l.APIBase) == "" {
			l.APIBase = llmpkg.DefaultAddress(l.Provider, name)
		}
		return l, strings.TrimSpace(l.APIBase) != ""
	}
	p, err := c.ResolveProvider(name)
	return p, err == nil
}

// EndpointAt is the named provider at base, with the credential the config has
// for it there and with none if it has it for another address.
func (c *ProjectConfig) EndpointAt(name, base string) LLMConfig {
	out := LLMConfig{Provider: strings.TrimSpace(name), APIBase: strings.TrimSpace(base)}
	var held []LLMConfig
	if p, ok := c.EndpointOf(name); ok {
		held = append(held, p)
	}
	active := strings.TrimSpace(c.LLM.Provider)
	_, known := c.Providers[c.EntryName(name)]
	_, listed := llmpkg.FindCatalogProvider(active)
	// The one in use has no name, or one that only this config knows, and is
	// asked for as an endpoint of one's own.
	if strings.EqualFold(name, active) || !known && !listed && llmpkg.DefaultAddress(name, name) == "" || active == "" {
		held = append(held, c.LLM)
	}
	for _, p := range held {
		if at := scopedBase(base, name); at != "" && scopedBase(p.APIBase, p.Provider) == at {
			out.APIBase = cmp.Or(out.APIBase, p.APIBase)
			out.APIKey, out.Auth, out.TokenSource, out.Azure = p.APIKey, p.Auth, p.TokenSource, p.Azure
			break
		}
	}
	return out
}

// SameAddress reports whether the two spell one address.
func SameAddress(a, b string) bool { return sameEndpoint(a, b) }

// HasKey reports whether l has a key.
func HasKey(l LLMConfig) bool { return strings.TrimSpace(l.APIKey) != "" }

// SetKey gives l a key that was typed for it, in place of what it signs in by.
func SetKey(l *LLMConfig, key string) {
	l.APIKey, l.Auth, l.TokenSource = strings.TrimSpace(key), nil, nil
}

// MirrorLLM puts the address and the key of llm into the provider's entry, for
// lookups by name. An entry that signs in gets no key unless one was typed.
func (c *ProjectConfig) MirrorLLM(name string, typed bool) LLMConfig {
	pc := c.Providers[name]
	if !typed && c.EntryElsewhere(name) {
		return pc // it has a credential, or a place, that is not llm's
	}
	if pc.Provider == "" {
		pc.Provider = name
	}
	pc.APIBase, pc.Model = c.LLM.APIBase, c.MirroredModel(name)
	if HasKey(c.LLM) && (pc.Auth == nil || typed) {
		pc.APIKey = strings.TrimSpace(c.LLM.APIKey)
	}
	if c.Providers == nil {
		c.Providers = map[string]LLMConfig{}
	}
	c.Providers[name] = pc
	return pc
}
