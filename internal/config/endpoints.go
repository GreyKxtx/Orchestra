package config

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	llmpkg "github.com/orchestra/orchestra/llm"

	"github.com/orchestra/orchestra/internal/llmauth"
)

// Which provider the model settings are about.
//
// A provider is its name. What belongs to it -- address, key, sign-in and
// extra_body, its bundle -- goes with the name and with nothing else: llm of a
// layer that names another provider than the one in use says nothing about the
// one in use. It says where its own is to be found, so there it goes, as an
// entry of providers.
//
// mergeEndpoints is the one place where the layers become one, for Load, for
// the trust check and for the question a save asks (save_view.go). Nothing
// takes a loan back by hand: what Load finds by itself is found out by asking.

// bundleKeys are the settings of a block that belong to its provider.
var bundleKeys = []string{"api_base", "api_key", "auth", "extra_body"}

// notLent are the settings of llm that are about more than its provider.
var notLent = []string{"router", "fallback_provider", "model_presets"}

func textOf(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

func sameAddress(a, b string) bool {
	return a == b || !strings.Contains(a+b, "${") && sameEndpoint(a, b)
}

// nameIn is the key of the provider of that name in m, whatever its case, and
// the name itself when there is none.
func nameIn[V any](m map[string]V, name string) string {
	if _, ok := m[name]; ok {
		return name
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if strings.EqualFold(k, name) {
			return k
		}
	}
	return name
}

// EntryName is the name a provider's entry has, whatever case it is asked in.
func (c *ProjectConfig) EntryName(name string) string {
	return nameIn(c.Providers, strings.TrimSpace(name))
}

// ActiveEntry is the name the provider in use was chosen by: llm's, or that of
// an entry that stands for the same provider at another place, when llm is at
// that place and not at the provider's own. Files say only the provider and the
// address, so it is told by them and by the credential.
func (c *ProjectConfig) ActiveEntry() string {
	provider := strings.TrimSpace(c.LLM.Provider)
	own := c.EntryName(provider)
	entry, there := c.Providers[own]
	inUse := func(p LLMConfig) bool {
		return scopedBase(p.APIBase, provider) == scopedBase(c.LLM.APIBase, provider) && p.APIKey == c.LLM.APIKey && reflect.DeepEqual(p.Auth, c.LLM.Auth)
	}
	if !there || strings.EqualFold(c.stand.Provider, own) || inUse(entry) {
		return own
	}
	for _, name := range slices.Sorted(maps.Keys(c.Providers)) {
		if p := c.Providers[name]; name != own && strings.EqualFold(strings.TrimSpace(p.Provider), provider) && inUse(p) {
			return name
		}
	}
	return own
}

// MirroredModel is the model the entry of the provider in use has: its own when
// a file says one, for that is what an agent naming the provider asks for, and
// else the one llm has.
func (c *ProjectConfig) MirroredModel(name string) string {
	for _, layer := range []map[string]any{c.layers.local, c.layers.project, c.layers.global} {
		entries := blockMap(layer, []string{"providers"})
		entry, _ := entries[nameIn(entries, name)].(map[string]any)
		if model := textOf(entry, "model"); model != "" {
			return model
		}
	}
	return c.LLM.Model
}

// mergeEndpoints merges llm, embed and the providers of the layers, lowest
// first. llm of a layer is of the provider named there, or else in the nearest
// one below. One that names none, with none below it either, is an endpoint of
// its own if it has an address or a credential: a name in a layer above takes
// nothing of it (unnamedLLM). Without either it is tuning, for whoever is asked.
func mergeEndpoints(layers ...map[string]any) map[string]any {
	owners, active := make([]string, len(layers)), ""
	for i, l := range layers {
		if name := textOf(blockMap(l, []string{"llm"}), "provider"); name != "" {
			active = name
		}
		owners[i] = active
	}

	out := map[string]any{}
	lent := make([]map[string]any, len(layers))
	for i, l := range layers {
		part := map[string]any{}
		for _, k := range []string{"llm", "embed", "providers"} {
			if v, ok := l[k]; ok {
				part[k] = cloneValue(v)
			}
		}
		block := blockMap(part, []string{"llm"})
		another := owners[i] != "" && !strings.EqualFold(owners[i], active)
		if another {
			lent[i] = maps.Clone(block)
		}
		if another || owners[i] == "" && active != "" && saysBundle(block) {
			for _, k := range bundleKeys {
				delete(block, k)
			}
		}
		out = deepMergeMaps(out, part)
	}
	for i := len(layers) - 1; i >= 0; i-- {
		moved := false // a layer above has sent the provider elsewhere
		for j := i + 1; j < len(layers); j++ {
			entries := blockMap(layers[j], []string{"providers"})
			entry, _ := entries[nameIn(entries, owners[i])].(map[string]any)
			moved = moved || textOf(entry, "api_base") != "" ||
				strings.EqualFold(owners[j], owners[i]) && textOf(lent[j], "api_base") != ""
		}
		lendEntry(out, owners[i], lent[i], moved)
	}
	return out
}

// saysBundle reports whether an llm block has an address or a credential. A
// text in its extra_body that is no plain setting may be one (isPlain).
func saysBundle(block map[string]any) bool {
	return len(marksIn(markTexts(block["extra_body"], credMark))) > 0 || textOf(block, "api_base") != "" || textOf(block, "api_key") != "" || block["auth"] != nil
}

// unnamedLLM is the file whose llm has an address or a credential that nobody
// gets, for it does not say whose they are and a layer above names a provider.
func (l configLayers) unnamedLLM() string {
	file := ""
	l.eachUnnamedLLM(func(name string, _ map[string]any) { file = name })
	return file
}

// eachUnnamedLLM calls fn for every llm block that nobody gets, with the name
// of its file, the lowest layer first.
func (l configLayers) eachUnnamedLLM(fn func(file string, block map[string]any)) {
	files := map[string]map[string]any{}
	var names []string
	for _, layer := range []struct {
		m    map[string]any
		name string
	}{{l.global, usersFile}, {l.project, filepath.Base(l.configPath)}, {l.local, LocalOverlayName}} {
		block := blockMap(layer.m, []string{"llm"})
		if textOf(block, "provider") != "" {
			for _, name := range names {
				fn(name, files[name])
			}
			return
		}
		if saysBundle(block) {
			names, files[layer.name] = append(names, layer.name), block
		}
	}
}

// unusedExtraBody says of each llm.extra_body that nobody gets because of a text
// in it that may be a secret which setting that is, and what to do.
func (c *ProjectConfig) unusedExtraBody() []string {
	var out []string
	c.layers.eachUnnamedLLM(func(file string, block map[string]any) {
		var at []string
		eachSetting(markTexts(block["extra_body"], credMark), []string{"llm", "extra_body"}, func(p []string, v any) {
			if v == credMark && !slices.Contains(at, strings.Join(p, ".")) {
				at = append(at, strings.Join(p, "."))
			}
		})
		if len(at) > 0 {
			out = append(out, fmt.Sprintf("%s in %s may be a secret and llm there does not say whose: %s gets nothing of that extra_body. Add `provider:` to llm in that file, or take the setting out.",
				strings.Join(at, ", "), file, strings.TrimSpace(c.LLM.Provider)))
		}
	})
	return out
}

// nameFirst says what is missing in that file.
func (c *ProjectConfig) nameFirst() string {
	return fmt.Sprintf("llm in %s does not name its provider, so %s gets nothing of it: add `provider:` there", c.unnamed, strings.TrimSpace(c.LLM.Provider))
}

// holdUnnamed keeps llm from being sent without the key its provider needs
// where that is because the key's block has no name. The client asks for the
// credential before each request, so it is there that the reason is given.
func (c *ProjectConfig) holdUnnamed() {
	name := strings.TrimSpace(c.LLM.Provider)
	if c.unnamed == "" || c.LLM.Auth != nil || c.LLM.TokenSource != nil || strings.TrimSpace(c.LLM.APIKey) != "" {
		return
	}
	if cat, ok := llmpkg.FindCatalogProvider(name); !ok || !cat.NeedsKey || !llmpkg.IsHostedEndpoint(name, c.LLM.APIBase) {
		return
	}
	reason := fmt.Errorf("nothing was sent: %s has no key. %s, or give %s a key of its own in the settings", name, c.nameFirst(), name)
	c.LLM.TokenSource = func() (string, error) { return "", reason }
}

// lendEntry puts block, llm of a layer that is about another provider than the
// one in use, under the provider's entry. One of the same layer that is for
// another place is a place of its own; one of a layer above (moved) goes over
// the block, address and all, as llm of that layer would.
func lendEntry(merged map[string]any, name string, block map[string]any, moved bool) {
	if textOf(block, "api_base") == "" && textOf(block, "api_key") == "" && block["auth"] == nil {
		return
	}
	entries := blockMap(merged, []string{"providers"})
	at := []string{"providers", nameIn(entries, name)}
	entry := cloneMap(blockMap(merged, at))
	provider, base := textOf(entry, "provider"), textOf(entry, "api_base")
	if provider != "" && !strings.EqualFold(provider, name) || base != "" && !moved && !sameAddress(base, textOf(block, "api_base")) {
		return
	}
	for _, k := range notLent {
		delete(block, k)
	}
	for _, k := range []string{"api_base", "api_key"} { // left empty, it is not said
		if textOf(entry, k) == "" {
			delete(entry, k)
		}
	}
	setPath(merged, at, deepMergeMaps(block, entry))
}

// completeAddress gives an llm that names a provider without an address the
// provider's own: that of its entry, else the catalogue's.
func (c *ProjectConfig) completeAddress() {
	name := strings.TrimSpace(c.LLM.Provider)
	if name == "" || strings.TrimSpace(c.LLM.APIBase) != "" {
		return
	}
	entry := c.Providers[nameIn(c.Providers, name)]
	if c.LLM.APIBase = entry.APIBase; strings.TrimSpace(entry.APIBase) == "" {
		c.LLM.APIBase = llmpkg.DefaultAddress(entry.Provider, name)
	}
}

// settle makes of merged blocks what is in effect: whose credentials an
// untrusted workspace's blocks may have, the variables, the addresses, and the
// keys the user holds for them. note runs once the addresses are known.
func (c *ProjectConfig) settle(lookup func(string) string, note func() error) error {
	c.expandEnvRefs(lookup)
	if err := note(); err != nil {
		return err
	}
	c.takeKeysForAddress()
	return nil
}

// borrow gives llm the sign-in and the extra_body of its provider's entry, and
// that provider an entry when it has none.
func (c *ProjectConfig) borrow() {
	c.borrowFromEntry()
	c.standIn()
	c.holdUnnamed()
}

// standIn gives the provider in use an entry when nothing says one, for lookups
// by name. It repeats llm and follows it until somebody changes it.
func (c *ProjectConfig) standIn() {
	name := strings.TrimSpace(c.LLM.Provider)
	if name == c.stand.Provider {
		c.dropStandIn()
	}
	if _, ok := c.Providers[nameIn(c.Providers, name)]; ok || name == "" {
		return
	}
	if c.Providers == nil {
		c.Providers = map[string]LLMConfig{}
	}
	c.stand = LLMConfig{Provider: name, APIBase: c.LLM.APIBase, APIKey: c.LLM.APIKey, Model: c.LLM.Model}
	c.Providers[name] = c.stand
}

func (c *ProjectConfig) dropStandIn() {
	if name := c.stand.Provider; name != "" && reflect.DeepEqual(c.Providers[name], c.stand) {
		delete(c.Providers, name)
	}
	c.stand = LLMConfig{}
}

// lend is own over what a block lends, key by key like the layers.
func lend(from, own map[string]any) map[string]any {
	return deepMergeMaps(cloneMap(from), cloneMap(own))
}

// rest is what own says beyond the loan.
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
	return out
}

// follow is mine with the changes from was to now, except where mine had
// something else than was.
func follow(was, now, mine map[string]any) map[string]any {
	out := cloneMap(mine)
	for k, v := range now {
		old, had := was[k]
		if had && sameYAML(old, v) {
			continue
		}
		own, there := mine[k]
		vm, _ := v.(map[string]any)
		om, _ := own.(map[string]any)
		hm, _ := old.(map[string]any)
		switch {
		case vm != nil && om != nil:
			out[k] = follow(hm, vm, om)
		case there == had && sameYAML(own, old):
			out[k] = cloneValue(v)
		}
	}
	for k, old := range was {
		if own, there := mine[k]; there && sameYAML(own, old) {
			if _, stays := now[k]; !stays {
				delete(out, k)
			}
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
	own := nameIn(c.Providers, provider)
	add(own)
	for _, name := range slices.Sorted(maps.Keys(c.Providers)) {
		if name != own && strings.EqualFold(strings.TrimSpace(c.Providers[name].Provider), provider) {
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
			return cloneMap(p.ExtraBody)
		}
	}
	return nil
}

// borrowFromEntry gives llm what the entry of its provider lends; run again, it
// follows what the entry has become.
func (c *ProjectConfig) borrowFromEntry() {
	was := c.lentExtra
	if c.lentExtra = c.lentExtraBody(); was == nil && c.lentExtra != nil {
		c.LLM.ExtraBody = lend(c.lentExtra, c.LLM.ExtraBody)
	} else if !sameYAML(was, c.lentExtra) {
		c.LLM.ExtraBody = follow(was, c.lentExtra, c.LLM.ExtraBody)
	}
	if c.LLM.Auth == nil || c.lentAuth != nil && reflect.DeepEqual(c.LLM.Auth, c.lentAuth) {
		c.LLM.Auth, c.LLM.TokenSource = c.entryLogin()
		c.lentAuth = c.LLM.Auth
	}
}

// lendable is what of llm's tuning another provider may have: neither what the
// server said of llm's model, which is not true of another one, nor what llm
// has from its own provider's entry.
func (c *ProjectConfig) lendable() (maxTokens int, extra map[string]any) {
	l := LLMConfig{MaxTokens: c.LLM.MaxTokens, ExtraBody: c.LLM.ExtraBody}
	if c.limited != nil {
		l.ExtraBody = maps.Clone(l.ExtraBody)
		c.limited.restore(&l)
	}
	if l.ExtraBody != nil && len(c.lentExtra) > 0 {
		l.ExtraBody = rest(c.lentExtra, l.ExtraBody)
	}
	return l.MaxTokens, l.ExtraBody
}

// EntryElsewhere reports whether the named provider's entry is for another
// address than llm's, though llm names the same provider. The two are then
// different places, and nothing of llm is put into the entry: with its address
// there, llm would get the credentials the entry has for the other.
func (c *ProjectConfig) EntryElsewhere(name string) bool {
	entry := c.Providers[name]
	base := entry.APIBase
	if strings.TrimSpace(base) == "" && c.ownEndpoint["providers."+name] && (entry.APIKey != "" || entry.Auth != nil) {
		base = llmpkg.DefaultAddress(entry.Provider, name) // where it goes (FindProvider)
	}
	return strings.TrimSpace(base) != "" && strings.TrimSpace(c.LLM.APIBase) != "" && !sameEndpoint(base, c.LLM.APIBase)
}

// SwitchTo makes the named provider the one in use, with the whole of its own
// bundle, as Load would give it to a project that names it. The provider that
// is left keeps the whole of its own: where Load would not give it back by
// itself, it gets an entry.
func (c *ProjectConfig) SwitchTo(name string) error {
	name = strings.TrimSpace(name)
	left := c.LLM
	from := strings.TrimSpace(left.Provider)
	if strings.EqualFold(name, c.ActiveEntry()) {
		return nil
	}
	if _, err := c.ResolveProvider(name); err != nil {
		return err
	}
	if from == "" {
		if err := c.leavesUnnamed(name); err != nil {
			return err
		}
	}
	c.dropStandIn()
	view, _ := c.view() // what of it cannot be kept, the save says
	got, now, err := c.chosen(view, name)
	if err != nil {
		return err
	}
	next := got.LLM
	// What is in effect for it now goes on, typed a moment ago or not.
	chosenFrom(&next, c.Providers[nameIn(c.Providers, name)])
	if from != "" {
		if err := c.keepLeft(view, now, left); err != nil {
			return err
		}
	}
	if err := llmauth.Attach(context.Background(), next.Provider, &next); err != nil {
		return err
	}
	c.ownEndpoint = heldFor(c.ownEndpoint, got.ownEndpoint, nameIn(c.Providers, from))
	c.extraHeld = heldFor(c.extraHeld, got.extraHeld, nameIn(c.Providers, from))
	c.unnamed = got.unnamed
	c.LLM.Provider, c.LLM.APIBase, c.LLM.APIKey = next.Provider, next.APIBase, next.APIKey
	c.LLM.Auth, c.LLM.TokenSource, c.LLM.ExtraBody = next.Auth, next.TokenSource, next.ExtraBody
	// What llm of another file had lent the entry is llm's again.
	alias := nameIn(c.Providers, name)
	if entry, there := got.Providers[nameIn(got.Providers, name)]; there && !strings.EqualFold(got.stand.Provider, name) {
		mine := c.Providers[alias]
		mine.Model = entry.Model
		c.Providers[alias] = mine
	} else {
		delete(c.Providers, alias)
	}
	c.lentExtra, c.lentAuth = c.lentExtraBody(), c.entryAuth()
	c.borrow()
	return nil
}

// leavesUnnamed refuses the choice of a provider while llm of the project's own
// files has an address or a credential and no name: there is nothing to keep
// them under. To name the provider at that very address is to give the name.
func (c *ProjectConfig) leavesUnnamed(name string) error {
	if next, err := c.ResolveProvider(name); err == nil && sameEndpoint(next.APIBase, c.LLM.APIBase) &&
		next.Auth == nil && (next.APIKey == "" || next.APIKey == c.LLM.APIKey) {
		return nil
	}
	file := ""
	for _, layer := range []struct {
		m    map[string]any
		name string
	}{{c.layers.local, LocalOverlayName}, {c.fileBlocks(), filepath.Base(c.layers.configPath)}} {
		if saysBundle(blockMap(layer.m, []string{"llm"})) {
			file = layer.name
		}
	}
	if file == "" {
		return nil
	}
	return fmt.Errorf("llm in %s has an address or a credential and no `provider:`, so there is no name to keep them under when %s is chosen: add `provider:` there first", file, name)
}

// heldFor is what an untrusted workspace's blocks were held to, after a switch:
// what llm was is the left provider's entry, and llm is what it is for next.
func heldFor(was, next map[string]bool, left string) map[string]bool {
	out := map[string]bool{}
	for block, held := range was {
		if block == "llm" {
			block = "providers." + left
		}
		out[block] = held
	}
	maps.Copy(out, next)
	return out
}

// chosen is the config the project would have if it named that provider and
// said nothing more of it, and the project's blocks that say so.
func (c *ProjectConfig) chosen(view map[string]any, name string) (*ProjectConfig, map[string]any, error) {
	alias, provider := nameIn(c.Providers, name), name
	if p := strings.TrimSpace(c.Providers[alias].Provider); p != "" {
		provider = p
	}
	now := cloneMap(view)
	if strings.TrimSpace(c.LLM.Provider) != "" { // else the block gets the name
		for _, k := range bundleKeys {
			deletePath(now, []string{"llm", k})
		}
	}
	setPath(now, []string{"llm", "provider"}, provider)
	// The overlay's llm is about the provider in use. What of it would go
	// along is not the next one's; the save says what to do with the line.
	local := cloneMap(c.layers.local)
	if block := blockMap(local, []string{"llm"}); block != nil && !strings.EqualFold(provider, strings.TrimSpace(c.LLM.Provider)) {
		named := textOf(block, "provider") != ""
		for _, k := range append([]string{"provider"}, bundleKeys...) {
			if k != "extra_body" || named {
				delete(block, k)
			}
		}
		extra, _ := block["extra_body"].(map[string]any)
		withoutSecrets(extra)
	}
	got, err := c.resolve(now, local)
	if err != nil {
		return nil, nil, err
	}
	if !strings.EqualFold(alias, provider) {
		chosenFrom(&got.LLM, got.Providers[alias])
	}
	return got, now, nil
}

// chosenFrom puts the bundle of the entry p over what l has.
func chosenFrom(l *LLMConfig, p LLMConfig) {
	if strings.TrimSpace(p.APIBase) != "" && !sameEndpoint(p.APIBase, l.APIBase) {
		l.APIBase, l.APIKey, l.Auth, l.ExtraBody = p.APIBase, "", nil, nil
	}
	if p.APIKey != "" || p.Auth != nil {
		l.APIKey, l.Auth = p.APIKey, p.Auth
	}
	if len(p.ExtraBody) > 0 {
		l.ExtraBody = lend(l.ExtraBody, p.ExtraBody)
	}
}

// keepLeft sees to it that the provider that is left is found again as it was.
// now are the project's blocks after the switch.
func (c *ProjectConfig) keepLeft(view, now map[string]any, left LLMConfig) error {
	from := strings.TrimSpace(left.Provider)
	after, err := c.resolve(now, c.layers.local)
	if err != nil {
		return err
	}
	name := nameIn(after.Providers, nameIn(c.Providers, from)) // as the files spell it
	kept, had := after.Providers[name]
	back, _, err := c.chosen(now, from)
	if err != nil {
		return err
	}
	if c.Providers == nil {
		c.Providers = map[string]LLMConfig{}
	}
	entry := c.Providers[name]
	if other := nameIn(c.Providers, from); other != name && strings.EqualFold(other, name) {
		entry = c.Providers[other]
		delete(c.Providers, other)
	}
	if !sameBundle(back.LLM, left) && !c.heldElsewhere(name, left) {
		own := blockMap(view, []string{"providers", name})
		if textOf(own, "api_base") != "" && !sameEndpoint(entry.APIBase, left.APIBase) ||
			textOf(own, "api_key") != "" && strings.TrimSpace(left.APIKey) != "" && entry.APIKey != left.APIKey {
			return fmt.Errorf("llm and providers.%s name one provider with two addresses or keys, and one of them would be lost: give the entry another name first", name)
		}
		nobody, _, err := c.chosen(now, "\x00")
		if err != nil {
			return err
		}
		if !had {
			kept = LLMConfig{Provider: from, Model: left.Model}
		}
		kept.APIBase, kept.APIKey, kept.Auth = left.APIBase, left.APIKey, left.Auth
		kept.ExtraBody = rest(nobody.LLM.ExtraBody, left.ExtraBody)
		had = true
	}
	if !had {
		delete(c.Providers, name)
		return nil
	}
	if kept.TokenSource = left.TokenSource; !reflect.DeepEqual(kept.Auth, left.Auth) || kept.Auth == nil {
		kept.TokenSource = nil
		if err := llmauth.Attach(context.Background(), name, &kept); err != nil {
			return err
		}
	}
	c.Providers[name] = kept
	return nil
}

// heldElsewhere reports whether an entry of another name is what llm was
// chosen from, and still holds the same.
func (c *ProjectConfig) heldElsewhere(name string, left LLMConfig) bool {
	for n, p := range c.Providers {
		if n != name && strings.EqualFold(strings.TrimSpace(p.Provider), strings.TrimSpace(left.Provider)) && sameBundle(p, left) {
			return true
		}
	}
	return false
}

func sameBundle(a, b LLMConfig) bool {
	return scopedBase(a.APIBase, a.Provider) == scopedBase(b.APIBase, b.Provider) && a.APIKey == b.APIKey && reflect.DeepEqual(a.Auth, b.Auth) &&
		(len(a.ExtraBody)+len(b.ExtraBody) == 0 || sameYAML(a.ExtraBody, b.ExtraBody))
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
