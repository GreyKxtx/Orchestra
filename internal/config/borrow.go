package config

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	llmpkg "github.com/orchestra/orchestra/llm"
	"gopkg.in/yaml.v3"
)

// What a block borrows.
//
// llm and the providers take values from each other and from the user's own
// file: llm the extra_body and the credential of the provider it names, a named
// provider the address of llm, the provider of the user's own llm its place
// when a project names another. One rule holds for all of them: a value Load
// finds again by itself is not the project's, so it is not in what a save
// compares and writes. Every loan is therefore here twice, once as Load makes
// it and once as form takes it back, and the two must agree:
//
//	Load                                   form
//	lendUsersDefault                       returnBorrowed, a provider not in use
//	FindProvider, the address of llm       returnBorrowed, the provider in use
//	borrowFromEntry, extra_body (lend)     rest
//	borrowFromEntry and llm of the user    returnAuth
//
// Where a provider is chosen the loans change hands: SwitchTo.

// lend is own over what a block lends, key by key like the layers.
func lend(from, own map[string]any) map[string]any {
	return deepMergeMaps(cloneMap(from), cloneMap(own))
}

// rest is what own says beyond the loan: lend(from, rest(from, own)) is own
// again. A key own has not is an empty one there, "not this": left out it would
// come back.
func rest(from, own map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range own {
		lent, had := from[k]
		if had && sameYAML(lent, v) {
			continue
		}
		lm, _ := lent.(map[string]any)
		if vm, ok := v.(map[string]any); ok && lm != nil {
			v = rest(lm, vm)
		}
		out[k] = v
	}
	for k, v := range from {
		if _, there := own[k]; !there && v != nil {
			out[k] = nil
		}
	}
	return out
}

// withoutEmpty drops the keys that say "not this" (rest).
func withoutEmpty(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		if sub, ok := v.(map[string]any); ok {
			v = withoutEmpty(sub)
		}
		if v != nil {
			out[k] = v
		}
	}
	return out
}

// entriesOfLLM are the entries of the provider llm names that go to the same
// address, or have none and go where llm goes: the one of that name first, then
// those that name it as their provider, for llm names that one when they are
// chosen.
func (c *ProjectConfig) entriesOfLLM() []LLMConfig {
	provider := strings.TrimSpace(c.LLM.Provider)
	base := scopedBase(c.LLM.APIBase, provider)
	if base == "" || provider == "" {
		return nil
	}
	var out []LLMConfig
	add := func(name string) {
		if p, ok := c.Providers[name]; ok && c.entryAt(name, p) == base {
			out = append(out, p)
		}
	}
	add(provider)
	for _, name := range slices.Sorted(maps.Keys(c.Providers)) {
		if name != provider && strings.EqualFold(strings.TrimSpace(c.Providers[name].Provider), provider) {
			add(name)
		}
	}
	return out
}

// entryAt is the address of an entry of the provider llm names: its own, else
// llm's, unless the entry was isolated and has a credential for its default.
func (c *ProjectConfig) entryAt(name string, p LLMConfig) string {
	if strings.TrimSpace(p.APIBase) == "" && !(c.ownEndpoint["providers."+name] && (p.APIKey != "" || p.Auth != nil)) {
		return scopedBase(c.LLM.APIBase, c.LLM.Provider)
	}
	return scopedBase(p.APIBase, name)
}

// entryAuth is the auth block llm has from its provider's entry, unless llm
// has a key of another.
func (c *ProjectConfig) entryAuth() *llmpkg.AuthConfig {
	auth, _ := c.entryLogin()
	return auth
}

func (c *ProjectConfig) entryLogin() (*llmpkg.AuthConfig, func() (string, error)) {
	for _, p := range c.entriesOfLLM() {
		if p.Auth != nil && (strings.TrimSpace(c.LLM.APIKey) == "" || c.LLM.APIKey == p.APIKey) {
			return p.Auth, p.TokenSource
		}
	}
	return nil, nil
}

// lentExtraBody is the extra_body llm has from its provider's entry.
func (c *ProjectConfig) lentExtraBody() map[string]any {
	for _, p := range c.entriesOfLLM() {
		if len(p.ExtraBody) > 0 {
			return p.ExtraBody
		}
	}
	return nil
}

// borrowFromEntry gives llm what the entry of its provider lends, in place of
// what it had from one before.
func (c *ProjectConfig) borrowFromEntry() {
	own := c.ownExtraBody()
	c.lentExtra = c.lentExtraBody()
	if own != nil || c.lentExtra != nil {
		c.LLM.ExtraBody = withoutEmpty(lend(c.lentExtra, own))
	}
	if c.LLM.Auth == nil || c.lentAuth != nil && reflect.DeepEqual(c.LLM.Auth, c.lentAuth) {
		c.LLM.Auth, c.LLM.TokenSource = c.entryLogin()
		c.lentAuth = c.LLM.Auth
	}
}

// ownExtraBody is llm's extra_body without what it has from the provider it
// names: that is lent to nobody else.
func (c *ProjectConfig) ownExtraBody() map[string]any {
	if c.LLM.ExtraBody == nil || len(c.lentExtra) == 0 {
		return c.LLM.ExtraBody
	}
	return rest(c.lentExtra, c.LLM.ExtraBody)
}

// SwitchTo makes next the provider llm goes to: with its address and its
// credential, and without what llm had from the one it leaves.
func (c *ProjectConfig) SwitchTo(next LLMConfig) {
	another := AnotherService(c.LLM, next)
	if another {
		c.KeepLeftProvider()
		c.LLM.APIKey, c.LLM.Auth, c.LLM.TokenSource = next.APIKey, next.Auth, next.TokenSource
		c.LLM.ExtraBody, c.lentExtra, c.lentAuth = withoutEmpty(c.ownExtraBody()), nil, nil
	}
	c.LLM.Provider, c.LLM.APIBase = next.Provider, next.APIBase
	if another {
		c.borrowFromEntry()
	}
}

// EntryElsewhere reports whether the named provider's entry is for another
// address than llm's, though llm names the same provider. The two are then
// different places, and nothing of llm is put into the entry: with its address
// there, llm would get the credentials the entry has for the other.
func (c *ProjectConfig) EntryElsewhere(name string) bool {
	base := c.Providers[name].APIBase
	return strings.TrimSpace(base) != "" && strings.TrimSpace(c.LLM.APIBase) != "" && !sameEndpoint(base, c.LLM.APIBase)
}

// KeepLeftProvider gives the provider llm is about to leave an entry of its
// own with the address and the key it had: choosing it again would ask for
// them once more, or go to its default address.
func (c *ProjectConfig) KeepLeftProvider() {
	left := c.LLM
	name := strings.TrimSpace(left.Provider)
	if name == "" {
		return
	}
	p, had := c.Providers[name]
	if !had {
		if strings.TrimSpace(left.APIKey) == "" && scopedBase(left.APIBase, name) == scopedBase("", name) {
			return
		}
		p = LLMConfig{Provider: name, Model: left.Model}
		if left.Model == c.borrowedModel {
			p.Model = "" // another layer's
		}
	}
	if strings.TrimSpace(p.APIBase) == "" {
		p.APIBase = left.APIBase
	}
	if strings.TrimSpace(p.APIKey) == "" && p.Auth == nil && sameEndpoint(p.APIBase, left.APIBase) {
		p.APIKey = left.APIKey
	}
	if c.Providers == nil {
		c.Providers = map[string]LLMConfig{}
	}
	c.Providers[name] = p
}

// ResolveProvider is the named provider as a request to it needs it: an entry
// of the config or one of the catalogue, with an address. One without an
// address is refused: the address of another provider is no substitute.
func (c *ProjectConfig) ResolveProvider(name string) (LLMConfig, error) {
	name = strings.TrimSpace(name)
	p, ok := c.FindProvider(name)
	if !ok {
		if p, _, ok = llmpkg.ResolveProviderConfig(c.LLMRegistry(), name); !ok || name == "" {
			return LLMConfig{}, fmt.Errorf("provider %q not found in providers: section", name)
		}
	}
	if strings.TrimSpace(p.Provider) == "" {
		p.Provider = name
	}
	if strings.TrimSpace(p.APIBase) == "" {
		return LLMConfig{}, fmt.Errorf("provider %q has no address: set providers.%s.api_base", name, name)
	}
	return p, nil
}

// notLent are the settings of llm that are about more than its provider.
var notLent = []string{"router", "fallback_provider", "model_presets"}

func (c *ProjectConfig) usersProvider() string {
	name, _ := c.usersLLM["provider"].(string)
	return strings.TrimSpace(name)
}

// lendUsersDefault gives the provider that llm of the user's own file names an
// entry with that place, where the project names another provider: it is still
// the user's, and choosing it is no reason to ask for its address.
func (c *ProjectConfig) lendUsersDefault(global map[string]any, data []byte) ([]byte, error) {
	block, _ := cloneValue(global["llm"]).(map[string]any)
	for _, k := range notLent {
		delete(block, k)
	}
	c.usersLLM = block
	name := c.usersProvider()
	if name == "" || (textOf(block, "api_base") == "" && textOf(block, "api_key") == "" && block["auth"] == nil) {
		return data, nil
	}
	merged, err := decodeYAMLMap(data)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(textOf(blockMap(merged, []string{"llm"}), "provider"), name) {
		return data, nil
	}
	at := []string{"providers", name}
	entry := blockMap(merged, at)
	if !c.lentTo(name, entry) {
		return data, nil
	}
	lent := cloneMap(block)
	if textOf(entry, "api_key") != "" || entry["auth"] != nil {
		delete(lent, "api_key")
		delete(lent, "auth")
	} else {
		delete(entry, "api_key")
	}
	if textOf(entry, "api_base") == "" {
		delete(entry, "api_base")
	}
	setPath(merged, at, lend(lent, entry))
	return yaml.Marshal(merged)
}

// lentTo reports whether the entry of that name is for the place of the user's
// own llm: it says no other address or provider.
func (c *ProjectConfig) lentTo(name string, entry map[string]any) bool {
	if name == "" || name != c.usersProvider() {
		return false
	}
	provider, base := textOf(entry, "provider"), textOf(entry, "api_base")
	return (provider == "" || strings.EqualFold(provider, name)) && (base == "" || sameAddress(base, textOf(c.usersLLM, "api_base")))
}

func textOf(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

func sameAddress(a, b string) bool {
	return a == b || !strings.Contains(a+b, "${") && sameEndpoint(a, b)
}

// noteBorrowed keeps what returnBorrowed asks: which providers a file has,
// which of those are only another layer's and have no address, and the address
// and the model of llm when they are another layer's.
func (c *ProjectConfig) noteBorrowed(l configLayers) {
	c.described, c.withoutPlace = map[string]bool{}, map[string]bool{}
	for _, layer := range []map[string]any{l.global, l.project, l.local} {
		for _, p := range expandPath(layer, []string{"providers", "*"}) {
			c.described[p[1]] = true
			c.withoutPlace[p[1]] = blockMap(l.project, p) == nil && textOf(blockMap(l.global, p), "api_base")+textOf(blockMap(l.local, p), "api_base") == ""
		}
	}
	borrowed := func(field, value string) string {
		if textOf(blockMap(l.project, []string{"llm"}), field) == "" || textOf(blockMap(l.local, []string{"llm"}), field) != "" {
			return value
		}
		return ""
	}
	c.borrowedBase, c.borrowedModel = borrowed("api_base", c.LLM.APIBase), borrowed("model", c.LLM.Model)
}

// returnBorrowed takes out of values, c rendered for the project's file, what
// the providers have from elsewhere.
func (c *ProjectConfig) returnBorrowed(values map[string]any) {
	c.returnAuth(values)
	active := strings.TrimSpace(c.LLM.Provider)
	// The provider in use tells the same as llm, for lookups by name. Its
	// address is llm's, and that one is the user's.
	if p, ok := c.Providers[active]; ok {
		entry := []string{"providers", active}
		repeats := (p.APIKey == "" || p.APIKey == c.LLM.APIKey) && (p.Model == "" || p.Model == c.LLM.Model)
		borrowed := c.borrowedBase != "" && p.APIBase == c.borrowedBase ||
			p.APIBase == c.LLM.APIBase && c.lentTo(active, blockMap(values, entry)) // the user's default, chosen again
		switch {
		case repeats && borrowed && !c.described[active]:
			deletePath(values, entry)
		case borrowed, c.withoutPlace[active] && p.APIBase == c.LLM.APIBase:
			deletePath(values, append(entry, "api_base")) // it goes where llm goes
		}
	}
	name := c.usersProvider()
	at := []string{"providers", name}
	entry := blockMap(values, at)
	if entry == nil || name == active && c.EntryElsewhere(name) || !c.lentTo(name, entry) {
		return
	}
	for k, v := range entry {
		lent, had := c.usersLLM[k]
		lm, _ := lent.(map[string]any)
		vm, _ := v.(map[string]any)
		switch {
		case k == "api_base" || had && sameYAML(lent, v):
			delete(entry, k)
		case k == "extra_body" && lm != nil:
			entry[k] = rest(lm, vm)
		case !c.described[name] && (v == nil || slices.Contains([]string{"", "0", "false"}, fmt.Sprint(v))):
			delete(entry, k) // not set, and Load gives the user's
		}
	}
	if len(entry) == 0 {
		deletePath(values, at)
	}
}

// returnAuth is what the project's file says of llm's auth block: nothing where
// Load finds the same one, in the user's own llm or else at the provider llm
// names, and an empty one where the user's would come in its place.
func (c *ProjectConfig) returnAuth(values map[string]any) {
	at := []string{"llm", "auth"}
	var users *llmpkg.AuthConfig
	if v := c.usersLLM["auth"]; v != nil {
		if data, err := yaml.Marshal(v); err == nil {
			_ = yaml.Unmarshal(data, &users)
		}
	}
	switch {
	case users != nil && reflect.DeepEqual(c.LLM.Auth, users):
		deletePath(values, at)
	case c.LLM.Auth == nil || reflect.DeepEqual(c.LLM.Auth, c.entryAuth()):
		deletePath(values, at)
		if users != nil {
			setPath(values, at, nil)
		}
	}
}

// sayRemoved puts an empty value where the change took a key out of an
// extra_body that the user's own file has: without it Load would merge the key
// in again.
func sayRemoved(base, want, global map[string]any) {
	for _, pat := range endpointBlocks {
		for _, p := range expandPath(global, pat) {
			at := append(slices.Clone(p), "extra_body")
			lent := blockMap(global, at)
			if lent == nil || blockMap(want, p) == nil {
				continue
			}
			left := markRemoved(blockMap(base, at), blockMap(want, at), lent)
			if left != nil {
				setPath(want, at, left)
			}
		}
	}
}

func markRemoved(base, want, lent map[string]any) map[string]any {
	for k, v := range lent {
		had, was := base[k]
		now, is := want[k]
		if was && !is {
			if want == nil {
				want = map[string]any{}
			}
			want[k] = nil
			continue
		}
		hm, _ := had.(map[string]any)
		nm, _ := now.(map[string]any)
		if lm, _ := v.(map[string]any); lm != nil && hm != nil && nm != nil {
			want[k] = markRemoved(hm, nm, lm)
		}
	}
	return want
}

// markTexts is v with every text in it replaced by mark. A text may be a
// secret; a number or a switch is tuning.
func markTexts(v any, mark string) any {
	switch t := v.(type) {
	case map[string]any:
		out := maps.Clone(t)
		for k, e := range t {
			out[k] = markTexts(e, mark)
		}
		return out
	case []any:
		out := slices.Clone(t)
		for i, e := range t {
			out[i] = markTexts(e, mark)
		}
		return out
	case string:
		if strings.TrimSpace(t) != "" {
			return mark
		}
	}
	return v
}

// marksIn lists the credential marks in v.
func marksIn(v any) []string {
	found := map[string]bool{}
	eachSetting(v, nil, func(_ []string, v any) {
		if s, _ := v.(string); strings.HasPrefix(s, credMark) {
			found[s] = true
		}
	})
	return slices.Sorted(maps.Keys(found))
}
