package config

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	llmpkg "github.com/orchestra/orchestra/llm"
)

// Where a credential is kept.
//
// A load decides which credential goes to which address, and asks about what
// is not the user's (credential_scope.go). What a running program changes
// afterwards is held to that decision: the config carries every credential with
// the addresses the load gave it to, one that is new since then was typed and is
// for the address of the block it is in, and KeepCredentials looks at a config that is about to
// be saved or put into effect. A credential on its way to any other address
// goes along with it nowhere: what a block would only borrow it does not get,
// and one that is its own is asked for again.

// keptCredential is one credential at one address, the way keptAt spells both.
type keptCredential struct{ credential, base string }

// valueIDs name a credential by what it is.
var valueIDs = credentialIDs{
	key: func(key string) string {
		if key = strings.TrimSpace(key); key == "" {
			return ""
		}
		return "key " + key
	},
	auth: func(auth *llmpkg.AuthConfig) string {
		if auth == nil {
			return ""
		}
		text, _ := json.Marshal(auth)
		return "auth " + string(text)
	},
	extra: func(extra map[string]any) []string {
		var out []string
		eachSetting(extra, nil, func(_ []string, v any) {
			if text, ok := v.(string); ok && !isPlain(text) {
				out = append(out, "text "+text)
			}
		})
		return out
	},
}

// keep records what c sends as kept where it goes. own are configs of the
// user's own files alone: a provider of theirs may be chosen later.
func (c *ProjectConfig) keep(own ...*ProjectConfig) {
	kept := map[keptCredential]bool{}
	for _, from := range append([]*ProjectConfig{c}, own...) {
		for _, f := range from.flows(valueIDs) {
			kept[keptCredential{f.mark, f.base}] = true // without an address: for none
		}
	}
	for _, u := range c.userKeys {
		kept[keptCredential{valueIDs.key(u.value), u.base}] = true
	}
	c.keptAt = kept
}

// keepLoaded is keep for a config that was just loaded over the layers.
func (c *ProjectConfig) keepLoaded(l configLayers) error {
	var own []*ProjectConfig
	for _, layers := range [][]map[string]any{{l.global}, {l.global, l.local}} {
		o, err := decodeEndpoints(mergeEndpoints(layers...))
		if err != nil {
			return err
		}
		o.expandEnvRefs(envLookup(c.configDir))
		o.completeAddress()
		o.standIn()
		own = append(own, o)
	}
	c.keep(own...)
	return nil
}

// KeyTyped records that the key the named block has was typed for the address
// the block goes to: "llm", "embed", "providers.<name>". Needed only for a key
// the config knows already, typed again for a new address. A provider's entry
// without an address gets it, so that the two stay together.
func (c *ProjectConfig) KeyTyped(block string) {
	key, base := "", ""
	switch path := blockPath(block); {
	case len(path) == 2:
		name := c.EntryName(path[1])
		p, ok := c.Providers[name]
		if !ok {
			return
		}
		if strings.TrimSpace(p.APIBase) == "" {
			p.APIBase = c.addressWithout(name)
			c.Providers[name] = p
		}
		provider := p.Provider
		if strings.TrimSpace(provider) == "" {
			provider = name
		}
		key, base = p.APIKey, scopedBase(p.APIBase, provider)
	case block == "embed":
		key, base = c.Embed.APIKey, scopedBase(c.ResolvedEmbed().APIBase, c.Embed.Provider)
	default:
		key, base = c.LLM.APIKey, scopedBase(c.LLM.APIBase, c.LLM.Provider)
	}
	if c.keptAt == nil || valueIDs.key(key) == "" {
		return // nothing was loaded: all in it is the caller's
	}
	c.keptAt = maps.Clone(c.keptAt)
	c.keptAt[keptCredential{valueIDs.key(key), base}] = true
}

// addressWithout is where the named entry would go if it had neither an address
// nor a credential.
func (c *ProjectConfig) addressWithout(name string) string {
	bare := *c
	bare.Providers = maps.Clone(c.Providers)
	p := bare.Providers[name]
	p.APIBase, p.APIKey, p.Auth, p.TokenSource = "", "", nil, nil
	bare.Providers[name] = p
	p, _ = bare.FindProvider(name)
	return p.APIBase
}

// KeepCredentials holds c to what it was loaded with, before it is saved, used
// or put into effect. What a block would borrow for another address it does not
// get. For a credential of a block's own the error says which one is missing at
// the new address: the change is refused, and the old pair stays.
func (c *ProjectConfig) KeepCredentials() error {
	if c == nil || c.keptAt == nil {
		return nil
	}
	c.keepTyped()
	held := map[string]bool{}
	for {
		strays := slices.DeleteFunc(c.flows(valueIDs), func(f credentialFlow) bool {
			return f.base == "" || c.keptAt[keptCredential{f.mark, f.base}]
		})
		if len(strays) == 0 {
			return nil
		}
		for _, f := range strays {
			if held[f.block] || f.block == "llm" {
				return c.typeAgain(f)
			}
			held[f.block] = true
			c.keepToOwnEndpoint(f.block)
			c.holdExtraBody(f.block)
		}
	}
}

// keepTyped records the credentials that were in no file when c was loaded:
// each is for the address of the block that has it.
func (c *ProjectConfig) keepTyped() {
	typed := map[keptCredential]bool{}
	add := func(base string, ids ...string) {
		for _, id := range ids {
			if id != "" && !c.known(id) {
				typed[keptCredential{id, base}] = true
			}
		}
	}
	block := func(base string, l LLMConfig) {
		add(base, append(valueIDs.extra(l.ExtraBody), valueIDs.key(l.APIKey), valueIDs.auth(l.Auth))...)
	}
	block(scopedBase(c.LLM.APIBase, c.LLM.Provider), c.LLM)
	for name, p := range c.Providers {
		block(c.entryBase(name), p)
	}
	add(scopedBase(c.ResolvedEmbed().APIBase, c.Embed.Provider), valueIDs.key(c.Embed.APIKey))
	if len(typed) > 0 {
		c.keptAt = maps.Clone(c.keptAt)
		maps.Copy(c.keptAt, typed)
	}
}

// known reports whether the credential was there when c was loaded, or has been
// recorded since.
func (c *ProjectConfig) known(id string) bool {
	for k := range c.keptAt {
		if k.credential == id {
			return true
		}
	}
	return false
}

func (c *ProjectConfig) typeAgain(f credentialFlow) error {
	who := c.providerOf(f.block)
	if strings.TrimSpace(who) == "" {
		who = f.block
	}
	switch f.setting {
	case "auth":
		return fmt.Errorf("the sign-in of %s is kept for another address and does not go to %s: type a key for that address, or change the address where the sign-in is written", who, f.base)
	case "extra_body":
		return fmt.Errorf("a text in the extra_body of %s may be a secret, is kept for another address and does not go to %s: change it in the file it is written in", who, f.base)
	}
	return fmt.Errorf("the key of %s is kept for another address and does not go to %s: type the key for that address", who, f.base)
}

// joinsLLM reports whether an entry of llm's provider without an address of its
// own goes where llm goes. The two are one pair: an entry with a credential
// joins only if it is llm's too, or llm has none and is lent it, and only where
// that credential is kept.
func (c *ProjectConfig) joinsLLM(name string, p LLMConfig) bool {
	key, auth := valueIDs.key(p.APIKey), valueIDs.auth(p.Auth)
	if key == "" && auth == "" {
		return true
	}
	if c.ownEndpoint["providers."+name] {
		return false
	}
	if mine := valueIDs.key(c.LLM.APIKey); mine != "" && mine != key || c.LLM.Auth != nil && !reflect.DeepEqual(c.LLM.Auth, p.Auth) {
		return false
	}
	base := scopedBase(c.LLM.APIBase, c.LLM.Provider)
	for _, id := range []string{key, auth} {
		if id != "" && !c.keptAt[keptCredential{id, base}] && c.known(id) {
			return false
		}
	}
	return true
}
