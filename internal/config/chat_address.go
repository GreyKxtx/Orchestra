package config

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	llmpkg "github.com/orchestra/orchestra/llm"
)

// Where a chat's own provider may be asked.
//
// A person picks a provider for a chat by its name and means the one they know.
// A project's file can give that name another address, and one that takes no key
// asks for no trust: there is nothing in it but what the person writes. So a
// provider that a chat chose is asked only at the address the person's own
// ~/.orchestra/config.yml (or the catalogue) gives the name, or at one they have
// vouched for: by trusting the workspace, or by saving it through Orchestra. The
// project's own llm:, which a chat without a choice follows, is as it was.

// ChatMayAsk reports whether a chat that chose the named provider may ask it at
// base. inUse: it is the one the project's llm: names. That stays the project's
// to say, unless the person has a provider of that name elsewhere.
func (c *ProjectConfig) ChatMayAsk(name, base string, inUse bool) bool {
	c = c.Project()
	if !c.loaded || !c.trust.Enforced {
		return true
	}
	if c.vouched(name, base, inUse) {
		return true
	}
	own, err := c.ownEndpoints()
	if err != nil {
		return false
	}
	_, has := own.FindProvider(strings.TrimSpace(name))
	return inUse && !has
}

// ownEndpoints are the model settings of the user's file alone. Its variables
// are the user's environment's: the project's .orchestra.env has no say in them.
func (c *ProjectConfig) ownEndpoints() (*ProjectConfig, error) {
	return endpointConfig(os.Getenv, c.layers.global)
}

// vouched reports whether base is where the person has the named provider, or an
// address they have vouched for. inUse: it is the one of the project's llm:,
// whose address may be another than that of the entry of the same name.
func (c *ProjectConfig) vouched(name, base string, inUse bool) bool {
	name = strings.TrimSpace(name)
	if base = scopedBase(base, name); base == "" {
		return false
	}
	own, err := c.ownEndpoints()
	if err != nil {
		return false
	}
	if name != "" && own.switchAddress(name) == base ||
		inUse && strings.EqualFold(name, strings.TrimSpace(own.LLM.Provider)) && scopedBase(own.LLM.APIBase, name) == base {
		return true
	}
	rec := c.vouchedRecord()
	return name != "" && rec.Addresses[strings.ToLower(name)] == base || inUse && rec.Addresses[llmsAddress] == base
}

// vouchedRecord is what the person has vouched for in this workspace, empty when
// the record is about other settings than c was loaded with: a pull has changed
// them, or the trust was taken back in another process.
func (c *ProjectConfig) vouchedRecord() trustedEntry {
	e := readTrustStore().Workspaces[workspaceKey(c.layers.configPath)]
	if e.Hash != c.trust.Hash {
		return trustedEntry{}
	}
	return e
}

// llmsAddress is the name under which trustedEntry.Addresses has the address of
// llm: itself.
const llmsAddress = ""

// embedsAddress is that of the service that embeds. No provider is found by it:
// a name is looked up without the spaces around it.
const embedsAddress = " embed"

// embedsAt is where c embeds, "" when it says nothing of that.
func (c *ProjectConfig) embedsAt() string {
	e := c.ResolvedEmbed()
	if strings.TrimSpace(e.APIBase) == "" && strings.TrimSpace(e.Model) == "" {
		return ""
	}
	return embedAddress(e)
}

// embedAddress is e's address in the form addresses are compared in. OpenAI's is
// the one embed.New asks when there is none.
func embedAddress(e EmbedConfig) string { return scopedBase(e.APIBase, "openai") }

// endpointConfig are the model settings of the layers, lowest first, with their
// variables resolved.
func endpointConfig(lookup func(string) string, layers ...map[string]any) (*ProjectConfig, error) {
	c, err := decodeEndpoints(mergeEndpoints(layers...))
	if err != nil {
		return nil, err
	}
	c.expandEnvRefs(lookup)
	c.standIn()
	return c, nil
}

// providerAddresses is where each provider the layers name would be asked, by
// its name in lower case, llm: (llmsAddress) and embed: (embedsAddress).
func (l configLayers) providerAddresses() (map[string]string, error) {
	c, err := endpointConfig(envLookup(filepath.Dir(l.configPath)), l.global, l.project, l.local)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for name := range c.Providers {
		if at := c.switchAddress(name); at != "" && name != embedsAddress {
			out[strings.ToLower(name)] = at
		}
	}
	if at := scopedBase(c.LLM.APIBase, c.LLM.Provider); at != "" {
		out[llmsAddress] = at
	}
	if at := c.embedsAt(); at != "" {
		out[embedsAddress] = at
	}
	return out, nil
}

// switchAddress is where the named provider is asked once it is the one in use
// (SwitchTo): an entry without an address goes to its provider's default, not to
// llm's. "" when there is none.
func (c *ProjectConfig) switchAddress(name string) string {
	entry, there := c.Providers[c.EntryName(name)]
	if there && strings.TrimSpace(entry.APIBase) == "" && !strings.EqualFold(name, strings.TrimSpace(c.LLM.Provider)) {
		if at := llmpkg.DefaultAddress(entry.Provider, name); at != "" {
			return scopedBase(at, name)
		}
	}
	p, err := c.ResolveProvider(name)
	if err != nil {
		return ""
	}
	return scopedBase(p.APIBase, name)
}

// savedAddresses is what the user vouches for once a save of theirs has moved
// the providers from from to to: what the save changed, and what they had
// vouched for that is still so. An address that was only there is nobody's word,
// also when llm: or embed: is sent to it by choosing its provider.
func (e trustedEntry) savedAddresses(from, to map[string]string) map[string]string {
	out := map[string]string{}
	for name, at := range to {
		if name != llmsAddress && name != embedsAddress && from[name] != at || e.Addresses[name] == at {
			out[name] = at
		}
	}
	for _, block := range []string{llmsAddress, embedsAddress} {
		at := to[block]
		if at == "" || from[block] == at {
			continue
		}
		brought := false
		for name, was := range from {
			brought = brought || was == at && out[name] != at
		}
		if !brought {
			out[block] = at
		}
	}
	return out
}

// EntryInUse is the name the project's provider can be found by when it is no
// longer the one in use. An entry may name its provider (work: {provider:
// openai}), and llm says only that; the entry of the provider's own name is then
// for another address, or is there only while the provider is in use and says no
// more than llm does. The one meant goes to llm's address with its credential.
func (c *ProjectConfig) EntryInUse() string {
	name := strings.TrimSpace(c.LLM.Provider)
	own := c.EntryName(name)
	entry, there := c.Providers[own]
	there = there && !c.EntryElsewhere(own)
	mirror := LLMConfig{Provider: entry.Provider, Model: entry.Model, APIBase: c.LLM.APIBase, APIKey: c.LLM.APIKey}
	if name == "" || there && !reflect.DeepEqual(entry, mirror) {
		return name
	}
	another := ""
	for _, n := range slices.Sorted(maps.Keys(c.Providers)) {
		p, _ := c.FindProvider(n)
		if n == own || !sameEndpoint(p.APIBase, c.LLM.APIBase) || p.APIKey != c.LLM.APIKey || !reflect.DeepEqual(p.Auth, c.LLM.Auth) {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(p.Provider), name) {
			return n
		}
		if another == "" {
			another = n
		}
	}
	if there || another == "" {
		return name
	}
	return another
}
