package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	llmpkg "github.com/orchestra/orchestra/llm"
)

// Where a credential may go.
//
// endpointRisk compares one block with the same block of the user's config: a
// project's llm.api_base and the user's llm.api_key. But a credential travels
// between blocks: embed takes llm's key, a named provider inherits llm's key
// and token source or its address, embed.provider pairs one block's key with
// another's address. A project that set `embed.api_base` alone got the user's
// OpenAI key with the first index.
//
// So the question is asked of the code that answers it. The layers are merged
// as Load merges them, with every credential replaced by a mark that says
// whose it is; FindProvider and ResolvedEmbed resolve that config, and each
// pair of a mark and an address they produce must be one the owner's layers
// alone produce too. The other pairs are what the project adds: they join the
// slice the user trusts, and until then the blocks are isolated.

// credMark starts a credential's stand-in; the owner and the block follow.
const credMark = "credential of "

const (
	ownerUser    = "user"    // ~/.orchestra/config.yml
	ownerLocal   = "local"   // .orchestra.local.yml
	ownerProject = "project" // .orchestra.yml: ${VAR} references and auth blocks
)

// markCredentials returns the layer's endpoint blocks with each credential
// replaced by its mark. A literal key in the project's own file is the
// project's to send where it likes and stays as it is.
func markCredentials(m map[string]any, owner string) map[string]any {
	out := map[string]any{}
	for _, k := range []string{"llm", "embed", "providers"} {
		if v, ok := m[k]; ok {
			out[k] = cloneValue(v)
		}
	}
	for _, pat := range endpointBlocks {
		for _, p := range expandPath(out, pat) {
			bm := blockMap(out, p)
			if bm == nil {
				continue
			}
			mark := credMark + owner + ": " + strings.Join(p, ".")
			if v := bm["api_key"]; v != nil {
				key := strings.TrimSpace(fmt.Sprint(v))
				if key != "" && (owner != ownerProject || strings.Contains(key, "${")) {
					bm["api_key"] = mark
				}
			}
			if bm["auth"] != nil {
				bm["auth"] = map[string]any{"token_command": []any{mark}}
			}
			if owner != ownerProject && bm["extra_body"] != nil {
				bm["extra_body"] = markTexts(bm["extra_body"], mark)
			}
		}
	}
	return out
}

// markedConfig merges marked layers, lowest first, into the endpoint settings
// Load would make of them.
func markedConfig(layers ...map[string]any) (*ProjectConfig, error) {
	c, err := decodeEndpoints(mergeEndpoints(layers...))
	if err != nil {
		return nil, err
	}
	c.completeAddress()
	c.standIn()
	return c, nil
}

// markedKeys are the user's keys of c, marked, as noteUserKeys records them.
func (c *ProjectConfig) markedKeys(owner string) []userKey {
	var out []userKey
	_ = c.eachKeyField(func(f keyField) error {
		if strings.HasPrefix(*f.value, credMark+owner+":") {
			out = append(out, userKey{f.name, *f.value, f.provider, f.base})
		}
		return nil
	})
	return out
}

// credentialFlow is one credential on its way to one address.
type credentialFlow struct{ block, mark, base, setting string }

// credentialIDs say of a key, a sign-in and an extra_body which credentials
// they are; "" and none for what is no credential.
type credentialIDs struct {
	key   func(string) string
	auth  func(*llmpkg.AuthConfig) string
	extra func(map[string]any) []string
}

// markIDs know the credentials of marked layers.
var markIDs = credentialIDs{
	key: markOnly,
	auth: func(auth *llmpkg.AuthConfig) string {
		if auth == nil || len(auth.TokenCommand) == 0 {
			return ""
		}
		return markOnly(auth.TokenCommand[0])
	},
	extra: func(extra map[string]any) []string { return marksIn(extra) },
}

func markOnly(text string) string {
	if strings.HasPrefix(text, credMark) {
		return text
	}
	return ""
}

// credentialFlows are the marked credentials the config would send.
func (c *ProjectConfig) credentialFlows() []credentialFlow { return c.flows(markIDs) }

// flows are the credentials the config would send, in a fixed order: llm, the
// providers by name, embed.
func (c *ProjectConfig) flows(ids credentialIDs) []credentialFlow {
	token := func(l LLMConfig) func() (string, error) {
		id := ids.auth(l.Auth)
		if id == "" {
			return nil
		}
		return func() (string, error) { return id, nil }
	}
	m := *c
	m.LLM.TokenSource = token(m.LLM)
	m.Providers = make(map[string]LLMConfig, len(c.Providers))
	for name, p := range c.Providers {
		p.TokenSource = token(p)
		m.Providers[name] = p
	}

	var out []credentialFlow
	add := func(block, provider, base, key string, src func() (string, error), extra map[string]any) {
		base = scopedBase(base, provider)
		if id := ids.key(key); id != "" {
			out = append(out, credentialFlow{block, id, base, "api_key"})
		}
		if src != nil {
			id, _ := src()
			out = append(out, credentialFlow{block, id, base, "auth"})
		}
		for _, id := range ids.extra(extra) {
			out = append(out, credentialFlow{block, id, base, "extra_body"})
		}
	}
	add("llm", m.LLM.Provider, m.LLM.APIBase, m.LLM.APIKey, m.LLM.TokenSource, m.LLM.ExtraBody)
	// The clients of the router and of a fallback, and the model lists, come from
	// the registry, which pairs keys and addresses by itself.
	for _, find := range []func(string) (LLMConfig, bool){m.FindProvider, m.LLMRegistry().FindProvider} {
		for _, name := range slices.Sorted(maps.Keys(m.Providers)) {
			p, _ := find(name)
			provider := p.Provider
			if strings.TrimSpace(provider) == "" {
				provider = name
			}
			add("providers."+name, provider, p.APIBase, p.APIKey, p.TokenSource, p.ExtraBody)
		}
	}
	e := m.ResolvedEmbed()
	add("embed", e.Provider, e.APIBase, e.APIKey, nil, nil)
	return out
}

// scopedBase is the address two spellings of one endpoint share: scheme and
// host in lower case, no trailing slash or /v1. A blank one is the
// catalogue's default for the provider.
func scopedBase(base, provider string) string {
	base = NormalizeAPIBase(base)
	if base == "" {
		if cat, ok := llmpkg.FindCatalogProvider(strings.TrimSpace(provider)); ok {
			base = NormalizeAPIBase(cat.DefaultAPIBase)
		}
	}
	base = strings.TrimSuffix(base, "/v1")
	if scheme, rest, ok := strings.Cut(base, "://"); ok {
		host, path, slash := strings.Cut(rest, "/")
		base = strings.ToLower(scheme) + "://" + strings.ToLower(host)
		if slash {
			base += "/" + path
		}
	}
	return base
}

// credentialScope is what the workspace's layers do with credentials that are
// not theirs.
type credentialScope struct {
	// endpoints are the addresses, by block, that would receive one and are
	// not in the slice already: trusting the workspace covers them.
	endpoints map[string]string
	// settings names, by block, what it is that would go there.
	settings map[string]string
	// isolated are the blocks that get no such credential until then.
	isolated map[string]isolation
	// goes are the providers and addresses, as goesTo spells them, that would
	// receive a credential which the project does not have for just them.
	goes map[string]string
}

// goesTo is where a provider goes: the two are one, a provider is its name.
func goesTo(provider, base string) string {
	return strings.ToLower(strings.TrimSpace(provider)) + " " + base
}

// isolation is what an untrusted workspace's block may send.
type isolation struct {
	// ownKeyOnly replaces the block's credentials by key, the one the layer
	// that set its address wrote literally (often ""). Without it the block
	// keeps its credentials, which are the user's for that address, and only
	// takes none from another endpoint.
	ownKeyOnly bool
	key        string
	extra      map[string]any // extra_body of that layer
	// alone: no block takes a key by its address either (takeKeysForAddress).
	alone bool
	// usersAddress: the block goes where the user's file sends it, with the
	// extra_body it has.
	usersAddress bool
}

// scopeCredentials compares the flows of the whole config with those of the
// layers each credential comes from.
func (l configLayers) scopeCredentials() (credentialScope, error) {
	s := credentialScope{endpoints: map[string]string{}, settings: map[string]string{}, isolated: map[string]isolation{}, goes: map[string]string{}}
	covered := map[string]bool{}                                 // addresses the slice names already
	for _, layer := range []map[string]any{l.project, l.local} { // local wins, as when merging
		for block, key := range endpointKeys(layer, l.keysInUse()) {
			// The key may be one layer's and the address another's: what goes
			// there is that of the address, if one of the two sets it.
			own, extra, theirs := l.addressedKey(block)
			if theirs {
				key = own
			}
			s.isolated[block] = isolation{ownKeyOnly: true, key: key, extra: extra, usersAddress: !theirs}
			if base, _ := blockMap(layer, blockPath(block))["api_base"].(string); base != "" {
				covered[scopedBase(base, "")] = true
			}
		}
	}

	user, local := markCredentials(l.global, ownerUser), markCredentials(l.local, ownerLocal)
	project := markCredentials(l.project, ownerProject)
	stripped := func(m map[string]any, owner string) map[string]any {
		m = cloneMap(m)
		stripUntrusted(m)
		return markCredentials(m, owner)
	}
	strippedLocal, strippedProject := stripped(l.local, ownerLocal), stripped(l.project, ownerProject)

	// allowed: a user's credential where the user's config sends it, a local
	// one where the two user-side layers do.
	allowed := map[credentialFlow]bool{}
	var keys []userKey
	for owner, layers := range map[string][]map[string]any{ownerUser: {user}, ownerLocal: {user, local}} {
		c, err := markedConfig(layers...)
		if err != nil {
			return s, err
		}
		keys = append(keys, c.markedKeys(owner)...)
		for _, f := range c.credentialFlows() {
			if strings.HasPrefix(f.mark, credMark+owner+":") {
				allowed[credentialFlow{mark: f.mark, base: f.base}] = true
			}
		}
	}
	foreign := func(c *ProjectConfig) []credentialFlow {
		return slices.DeleteFunc(c.credentialFlows(), func(f credentialFlow) bool {
			return allowed[credentialFlow{mark: f.mark, base: f.base}]
		})
	}

	full, err := markedConfig(user, project, local)
	if err != nil {
		return s, err
	}
	// The same without the settings an untrusted workspace loses: dropping one
	// — a provider's own auth, say — can open a flow it was in the way of.
	reduced, err := markedConfig(user, strippedProject, strippedLocal)
	if err != nil {
		return s, err
	}
	flows := append(foreign(full), foreign(reduced)...)
	// Load gives a block without a credential the user's for its address.
	full.userKeys = keys
	full.takeKeysForAddress()
	taken := *reduced
	taken.Providers, taken.userKeys = maps.Clone(reduced.Providers), keys
	taken.takeKeysForAddress()
	slice := maps.Clone(covered)
	home := map[string]string{} // where each block itself goes
	_ = full.eachKeyField(func(f keyField) error {
		block := strings.TrimSuffix(f.name, ".api_key")
		home[block] = goesTo(full.providerOf(block), f.base)
		return nil
	})
	for _, f := range slices.Concat(flows, foreign(full), foreign(&taken)) {
		at := goesTo(full.providerOf(f.block), f.base)
		if own, projects := strings.CutPrefix(f.mark, credMark+ownerProject+": "); !projects || !slice[f.base] && home[own] != at {
			s.goes[at] = f.base
		}
		if !covered[f.base] {
			covered[f.base] = true
			if also := s.endpoints[f.block]; also != "" {
				s.endpoints[f.block] = also + " " + f.base
				continue
			}
			s.endpoints[f.block], s.settings[f.block] = f.base, f.setting
		}
	}

	// Isolate until nothing foreign is left. A block first loses only what it
	// would take from others; if its own credential is the one that strays, it
	// goes too.
	for tries := 0; ; tries++ {
		c := *reduced
		c.Providers = maps.Clone(reduced.Providers)
		c.isolateCredentials(s.isolated)
		c.userKeys = keys
		c.takeKeysForAddress()
		left := foreign(&c)
		if len(left) == 0 {
			break
		}
		if tries > isolateTries(len(reduced.Providers)) {
			// Not known to be needed. The project opens all the same, so that it
			// can be asked about.
			s.isolated = l.isolateAll(reduced)
			break
		}
		before := maps.Clone(s.isolated)
		for _, f := range left {
			key, extra, theirs := l.addressedKey(f.block)
			_, again := before[f.block]
			s.isolated[f.block] = isolation{ownKeyOnly: theirs || again || f.block == "llm" || f.block == "embed", key: key, extra: extra}
		}
	}
	return s, nil
}

// isolateTries is how often scopeCredentials isolates before it holds back all:
// each time at least one more block loses something, and it can lose twice.
var isolateTries = func(providers int) int { return 2*providers + 4 }

// isolateAll leaves every block of c with the literal key and the extra_body of
// the workspace's file that sets its address, and with no other credential.
func (l configLayers) isolateAll(c *ProjectConfig) map[string]isolation {
	out := map[string]isolation{}
	blocks := []string{"llm", "embed"}
	for name := range c.Providers {
		blocks = append(blocks, "providers."+name)
	}
	for _, block := range blocks {
		key, extra, _ := l.addressedKey(block)
		out[block] = isolation{ownKeyOnly: true, alone: true, key: key, extra: extra}
	}
	return out
}

// providerOf is the provider an endpoint block is about; embed that says
// neither a provider nor an address goes where llm does.
func (c *ProjectConfig) providerOf(block string) string {
	switch path := blockPath(block); {
	case len(path) == 2:
		return path[1]
	case block == "embed" && strings.TrimSpace(c.Embed.Provider+c.Embed.APIBase) != "":
		return c.Embed.Provider
	}
	return c.LLM.Provider
}

// sendsToBrought reports whether scope, that of these layers after a change,
// gives a credential to an address the workspace's files had brought before it
// and the user's own file does not send that provider to.
func (l configLayers) sendsToBrought(scope credentialScope) (bool, error) {
	brought := addresses(l.project, l.local)
	own, err := markedConfig(l.global)
	if err != nil {
		return false, err
	}
	places := map[string]bool{}
	_ = own.eachKeyField(func(f keyField) error {
		places[goesTo(own.providerOf(strings.TrimSuffix(f.name, ".api_key")), f.base)] = true
		return nil
	})
	for at, base := range scope.goes {
		if brought[base] && !places[at] {
			return true, nil
		}
	}
	return false, nil
}

// addressedKey reports whether the project or the local overlay sets the
// block's address, and the key and extra_body that same layer wrote literally. An
// address from a variable is left out of an untrusted workspace
// (stripUntrusted), so the one below it holds.
func (l configLayers) addressedKey(block string) (key string, extra map[string]any, theirs bool) {
	for _, layer := range []map[string]any{l.local, l.project} {
		bm := blockMap(layer, blockPath(block))
		if base, _ := bm["api_base"].(string); strings.TrimSpace(base) != "" && !strings.Contains(base, "${") {
			key, _ = bm["api_key"].(string)
			if strings.Contains(key, "${") {
				key = ""
			}
			return key, blockMap(bm, []string{"extra_body"}), true
		}
	}
	return "", nil, false
}

// addresses are the endpoints the layers name.
func addresses(layers ...map[string]any) map[string]bool {
	out := map[string]bool{}
	for _, layer := range layers {
		for _, pat := range endpointBlocks {
			for _, p := range expandPath(layer, pat) {
				if base, _ := blockMap(layer, p)["api_base"].(string); strings.TrimSpace(base) != "" {
					out[scopedBase(base, "")] = true
				}
			}
		}
	}
	return out
}

// broughtEndpoints are the providers and embed blocks whose address the
// workspace's files set. Until the user has trusted the workspace they take a
// credential only from a block with the same address: a key typed in later
// must not reach them either.
func (l configLayers) broughtEndpoints() []string {
	var out []string
	for _, layer := range []map[string]any{l.project, l.local} {
		for _, pat := range [][]string{{"embed"}, {"providers", "*"}} {
			for _, p := range expandPath(layer, pat) {
				block := strings.Join(p, ".")
				if _, _, theirs := l.addressedKey(block); theirs {
					out = append(out, block)
				}
			}
		}
	}
	return out
}

// blockPath splits an endpoint block's name; a provider's may hold dots.
func blockPath(block string) []string {
	if name, ok := strings.CutPrefix(block, "providers."); ok {
		return []string{"providers", name}
	}
	return []string{block}
}

// isolateCredentials applies the isolation of an untrusted workspace. Runs
// before ${VAR} expansion.
func (c *ProjectConfig) isolateCredentials(isolated map[string]isolation) {
	for block, iso := range isolated {
		c.keepToOwnEndpoint(block)
		c.holdExtraBody(block)
		c.alone = c.alone || iso.alone
		if !iso.ownKeyOnly {
			continue
		}
		switch path := blockPath(block); {
		case block == "llm":
			c.LLM.APIKey = iso.key
			c.LLM.Auth = nil
			if !iso.usersAddress {
				c.LLM.ExtraBody = maps.Clone(iso.extra)
			}
		case block == "embed":
			c.Embed.APIKey = iso.key
		case len(path) == 2:
			if p, ok := c.Providers[path[1]]; ok {
				p.APIKey = iso.key
				p.Auth = nil
				if !iso.usersAddress {
					p.ExtraBody = maps.Clone(iso.extra)
				}
				c.Providers[path[1]] = p
			}
		}
	}
}

// keepToOwnEndpoint makes FindProvider and ResolvedEmbed give the block no
// credential configured for another address.
func (c *ProjectConfig) keepToOwnEndpoint(block string) {
	if c.ownEndpoint == nil {
		c.ownEndpoint = map[string]bool{}
	}
	c.ownEndpoint[block] = true
}

// holdExtraBody makes FindProvider give the block none of llm's extra_body.
func (c *ProjectConfig) holdExtraBody(block string) {
	if c.extraHeld == nil {
		c.extraHeld = map[string]bool{}
	}
	c.extraHeld[block] = true
}

func sameEndpoint(a, b string) bool {
	return strings.TrimSpace(a) != "" && scopedBase(a, "") == scopedBase(b, "")
}
