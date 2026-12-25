package config

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// What the project's file has to say for the model settings to be what they
// are.
//
// Load lends between the blocks and the layers (endpoints.go). What a save has
// to write is what Load would not give by itself, and that is not worked out
// here a second time: Load is asked. view begins with the blocks as the file
// had them; where they give something else than what is in effect, the setting
// is left out if that is enough, and spelled out if it is not. What cannot be
// had either way is an error that names the setting.

// resolve is what the blocks of the project's file give over the layers this
// config was loaded over, under the same trust. Nothing is read but variables.
func (c *ProjectConfig) resolve(view, local map[string]any) (*ProjectConfig, error) {
	project := cloneMap(view)
	theirs := c.fileBlocks()
	untrusted, isolated, err := c.asksFor(view, local)
	if err != nil {
		return nil, err
	}
	if c.loaded && !c.trust.Trusted {
		for _, p := range c.untrustedLeaves {
			now, there := getPath(project, p)
			if was, _ := getPath(theirs, p); there && sameYAML(now, was) {
				deletePath(project, p)
			}
		}
		local = cloneMap(local)
		stripUntrusted(local)
	}
	got, err := decodeEndpoints(mergeEndpoints(c.layers.global, project, local))
	if err != nil {
		return nil, err
	}
	got.unnamed = configLayers{global: c.layers.global, project: project, local: local, configPath: c.layers.configPath}.unnamedLLM()
	got.asks = untrusted
	got.applyDefaults()
	got.dropInitPlaceholder()
	got.isolateCredentials(isolated)
	if c.trust.Enforced && (untrusted || c.trust.Hash == "") {
		for _, block := range (configLayers{project: view, local: local}).broughtEndpoints() {
			got.keepToOwnEndpoint(block)
			if untrusted {
				got.holdExtraBody(block)
			}
		}
	}
	for block, iso := range isolated { // a key that was typed since is no other's
		p := append(blockPath(block), "api_key")
		was, _ := getPath(theirs, p)
		if now, there := getPath(project, p); there && iso.ownKeyOnly && !sameYAML(was, now) {
			got.setKey(block, fmt.Sprint(now))
		}
	}
	got.userKeys = c.userKeys
	var env func(string) string
	err = got.settle(func(name string) string {
		for _, ref := range c.envRefs {
			if ref.literal == "${"+name+"}" {
				return ref.resolved
			}
		}
		if env == nil {
			env = envLookup(c.configDir)
		}
		return env(name)
	}, func() error { return nil })
	got.borrow()
	return got, err
}

// asksFor reports whether the workspace is not trusted, or would not be with
// these blocks (trustWithProject), and what it may then send from them.
func (c *ProjectConfig) asksFor(view, local map[string]any) (bool, map[string]isolation, error) {
	if !c.loaded || !c.trust.Enforced || c.trust.Trusted && c.trust.Hash != "" {
		return false, nil, nil
	}
	if c.trust.Trusted && len(addresses(c.layers.project, c.layers.local)) == 0 {
		return false, nil, nil
	}
	l := c.layers
	l.project, l.local = view, local
	scope, err := l.scopeCredentials()
	if err != nil {
		return false, nil, err
	}
	if c.trust.Trusted {
		if asks, err := c.layers.sendsToBrought(scope); !asks || err != nil {
			return false, nil, err
		}
	}
	return true, scope.isolated, nil
}

func decodeEndpoints(merged map[string]any) (*ProjectConfig, error) {
	data, err := yaml.Marshal(merged)
	if err != nil {
		return nil, err
	}
	var c ProjectConfig
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}
	return &c, nil
}

func (c *ProjectConfig) setKey(block, key string) {
	switch path := blockPath(block); {
	case block == "llm":
		c.LLM.APIKey = key
	case block == "embed":
		c.Embed.APIKey = key
	case len(path) == 2:
		p := c.Providers[path[1]]
		p.APIKey = key
		c.Providers[path[1]] = p
	}
}

// fileBlocks are the model settings of the project's file as this config knows
// it.
func (c *ProjectConfig) fileBlocks() map[string]any {
	if c.blocks != nil {
		return cloneMap(c.blocks)
	}
	file, _ := decodeYAMLMap(c.fileText)
	_ = textSettings(file) // it was loaded: there is none it refuses
	out := map[string]any{}
	for _, k := range []string{"llm", "embed", "providers"} {
		if v, ok := file[k]; ok {
			out[k] = v
		}
	}
	return out
}

// blockValuesBeside is blockValues for a config of which most providers are
// those of like, which has values: only the others are rendered.
func (c *ProjectConfig) blockValuesBeside(like *ProjectConfig, values map[string]any) (map[string]any, error) {
	rendered := blockMap(values, []string{"providers"})
	other, same := *c, map[string]any{}
	other.Providers = map[string]LLMConfig{}
	for name, p := range c.Providers {
		q, there := like.Providers[name]
		p.TokenSource, q.TokenSource = nil, nil // not a setting, and no two are equal
		if v, ok := rendered[name]; ok && there && reflect.DeepEqual(p, q) {
			same[name] = cloneValue(v)
		} else {
			other.Providers[name] = p
		}
	}
	out, err := other.blockValues()
	if err != nil || len(same) == 0 {
		return out, err
	}
	if rest := blockMap(out, []string{"providers"}); rest != nil {
		maps.Copy(rest, same)
	} else {
		out["providers"] = same
	}
	return out, nil
}

// blockValues are the model settings of c, resolved, as a file would have them.
func (c *ProjectConfig) blockValues() (map[string]any, error) {
	data, err := yaml.Marshal(struct {
		LLM       LLMConfig            `yaml:"llm"`
		Embed     EmbedConfig          `yaml:"embed"`
		Providers map[string]LLMConfig `yaml:"providers,omitempty"`
	}{c.LLM, c.Embed, c.Providers})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal config: %w", err)
	}
	return decodeYAMLMap(data)
}

// view is the project's blocks that give what c has in effect.
func (c *ProjectConfig) view() (map[string]any, error) {
	view := c.fileBlocks()
	read := *c
	read.blocks = cloneMap(view) // read once for all that is tried here
	c = &read
	if name := textOf(blockMap(c.layers.local, []string{"llm"}), "provider"); name != "" && !strings.EqualFold(name, strings.TrimSpace(c.LLM.Provider)) {
		return view, fmt.Errorf("config not saved: llm.provider is set in %s, which wins over %s: change it there", LocalOverlayName, filepath.Base(c.layers.configPath))
	}
	c.keepStated(view)
	out := *c
	out.Providers, out.envRefs = maps.Clone(c.Providers), maps.Clone(c.envRefs)
	// A block without a credential has that of its provider, now as after a
	// restart.
	out.standIn()
	out.takeKeysForAddress()
	out.borrow()
	want, err := out.blockValues()
	if err != nil {
		return nil, err
	}
	waits := c.waiting()
	given := func(view map[string]any) ([][]string, map[string]any, error) {
		open := func(of *ProjectConfig) ([][]string, map[string]any, bool, error) {
			got, err := of.resolve(view, c.layers.local)
			if err != nil {
				return nil, nil, false, err
			}
			values, err := got.blockValuesBeside(&out, want)
			if err != nil {
				return nil, nil, false, err
			}
			return out.unlike(values, want, view, got.stand.Provider == ""), values, got.asks, nil
		}
		// Of an extra_body the project says nothing of, all is the provider's
		// own in another file, and no line here takes it out.
		lent := func(view map[string]any, p []string) bool {
			_, said := getPath(view, p)
			return !said && slices.Contains(p, "extra_body")
		}
		left, values, asks, err := open(c)
		left = slices.DeleteFunc(left, func(p []string) bool {
			is, _ := getPath(values, p)
			now, _ := getPath(want, p)
			return p[0] == "providers" && isZero(now) && lent(view, p) && !strings.EqualFold(p[1], strings.TrimSpace(c.LLM.Provider)) &&
				len(marksIn(map[string]any{p[len(p)-1]: markTexts(is, credMark)})) == 0
		})
		if err != nil || !asks {
			return left, values, err
		}
		// A credential that is here as soon as the workspace is trusted waits
		// for that: it is not written in its place. One that would then be
		// another than the one in effect is said, and so is one where none is in
		// effect and none waits: it would be another provider's.
		trusted := *c
		trusted.trust = WorkspaceTrust{Trusted: true}
		then, trustedValues, _, err := open(&trusted)
		credential := func(p []string) bool {
			at := p[min(1, len(p)-1):]
			if p[0] == "providers" && len(p) > 2 {
				at = p[2:]
			}
			return slices.Contains(bundleKeys[1:], at[0])
		}
		among := func(list [][]string, p []string) bool {
			return slices.ContainsFunc(list, func(q []string) bool { return slices.Equal(p, q) })
		}
		left = slices.DeleteFunc(left, func(p []string) bool {
			// In a workspace that was trusted until now it is written, unless
			// the line that will do is there.
			line, _ := getPath(view, p)
			now, _ := getPath(want, p)
			return credential(p) && !among(then, p) && (!c.trust.Trusted || !isZero(line) && sameYAML(line, out.spelled(p, now)))
		})
		for _, p := range then {
			is, _ := getPath(trustedValues, p)
			now, _ := getPath(want, p)
			if credential(p) && !isZero(is) && !among(left, p) && (!isZero(now) || !lent(view, p) && !waits(p, trustedValues)) {
				left = append(left, p)
			}
		}
		return left, values, err
	}
	open, got, err := given(view)
	if err != nil {
		return view, err
	}
	var beyond [][]string      // what no line here can give
	tried := map[string]bool{} // in vain
	for tries := 0; tries < 1000; tries++ {
		i := slices.IndexFunc(open, func(p []string) bool { return !tried[strings.Join(p, "\x00")] })
		if i < 0 {
			break
		}
		at := open[i]
		found := false
		var last map[string]any
		for _, change := range out.waysTo(at, view, want, got) {
			next := cloneMap(view)
			change(next)
			left, values, err := given(next)
			if err != nil {
				continue
			}
			last = next
			if !slices.ContainsFunc(left, func(p []string) bool {
				return len(p) >= len(at) && slices.Equal(p[:len(at)], at) || slices.Equal(p, at[:min(len(p), len(at))])
			}) {
				view, open, got, found = next, left, values, true
				break
			}
		}
		if found {
			continue
		}
		tried[strings.Join(at, "\x00")] = true
		// What the overlay has over it is said by the save, which sees the
		// overlay as it is now: here it is written as it is wanted.
		_, wanted := getPath(want, at)
		if _, owned := getPath(c.layers.local, at); owned && wanted && last != nil {
			if left, values, err := given(last); err == nil {
				view, open, got = last, left, values
				continue
			}
		}
		beyond = append(beyond, at)
	}
	// A credential was written where it was missing at the time. What was said
	// after it can have made the line needless.
	file := c.fileBlocks()
	for _, pat := range endpointBlocks {
		for _, p := range expandPath(view, pat) {
			fields := [][]string{{"auth"}, {"api_key"}}
			for _, k := range slices.Sorted(maps.Keys(blockMap(view, append(slices.Clone(p), "extra_body")))) {
				fields = append(fields, []string{"extra_body", k})
			}
			for _, field := range fields {
				at := append(slices.Clone(p), field...)
				line, _ := getPath(view, at)
				was, _ := getPath(file, at)
				// What the overlay has over it is for the save to say.
				if _, owned := getPath(c.layers.local, at); owned || isZero(line) || sameYAML(line, was) {
					continue
				}
				next := cloneMap(view)
				deletePath(next, at)
				if left, _, err := given(next); err == nil && !slices.ContainsFunc(left, func(q []string) bool {
					return !slices.ContainsFunc(open, func(o []string) bool { return slices.Equal(o, q) })
				}) {
					view, open = next, left
				}
			}
		}
	}
	for _, at := range beyond {
		if slices.ContainsFunc(open, func(p []string) bool { return slices.Equal(p, at) }) {
			return view, c.outOfReach(at)
		}
	}
	return view, nil
}

// waiting tells of a credential that is not in effect whether that is for want
// of trust: whether the project as it is, once trusted, gives this very one to
// the entry, wherever that goes by now (an address typed for it takes along what
// waits), or to another that stands for the same provider at the same address.
func (c *ProjectConfig) waiting() func(at []string, values map[string]any) bool {
	if c.trust.Trusted {
		return func([]string, map[string]any) bool { return false }
	}
	trusted := *c
	trusted.trust = WorkspaceTrust{Trusted: true}
	file := c.fileBlocks()
	type sent struct {
		entry, provider, base string
		block                 map[string]any
	}
	place := func(entry string, block map[string]any) sent {
		provider := cmp.Or(textOf(block, "provider"), entry)
		return sent{cmp.Or(entry, provider), provider, scopedBase(textOf(block, "api_base"), provider), block}
	}
	var all []sent
	asked := false
	ask := func() {
		asked = true
		got, err := trusted.resolve(file, c.layers.local)
		if err != nil {
			return
		}
		values, err := got.blockValues()
		if err != nil {
			return
		}
		llm := blockMap(values, []string{"llm"})
		all = append(all, place(got.ActiveEntry(), llm))
		for name := range got.Providers {
			all = append(all, place(name, blockMap(values, []string{"providers", name})))
			if chosen, _, err := trusted.chosen(file, name); err == nil { // what llm would have
				if values, err := chosen.blockValues(); err == nil {
					all = append(all, place(name, blockMap(values, []string{"llm"})))
				}
			}
		}
	}
	return func(at []string, values map[string]any) bool {
		if !asked {
			ask()
		}
		block, field, name := blockMap(values, at[:1]), at[1:], c.ActiveEntry()
		if at[0] == "providers" {
			block, field, name = blockMap(values, at[:2]), at[2:], at[1]
		}
		to := place(name, block)
		credential, _ := getPath(block, field)
		return slices.ContainsFunc(all, func(s sent) bool {
			held, _ := getPath(s.block, field)
			return sameYAML(held, credential) && (strings.EqualFold(s.entry, to.entry) ||
				s.base == to.base && strings.EqualFold(s.provider, to.provider))
		})
	}
}

// llmOwner is the provider the file's llm is about.
func (c *ProjectConfig) llmOwner(file map[string]any) string {
	return cmp.Or(textOf(blockMap(file, []string{"llm"}), "provider"), textOf(blockMap(c.layers.global, []string{"llm"}), "provider"))
}

// keepStated moves an address the project's file says of a provider that is no
// longer in use to the provider's entry. Another file may say the same, but
// whoever has the project without that file needs the line.
func (c *ProjectConfig) keepStated(view map[string]any) {
	base, _ := getPath(view, []string{"llm", "api_base"})
	owner := c.llmOwner(view)
	if isZero(base) || owner == "" || strings.EqualFold(owner, strings.TrimSpace(c.LLM.Provider)) {
		return
	}
	name := nameIn(c.Providers, owner)
	entry, there := c.Providers[name]
	at := []string{"providers", nameIn(blockMap(view, []string{"providers"}), name), "api_base"}
	if said, _ := getPath(view, at); !there || !isZero(said) || entry.APIBase == "" || c.heldElsewhere(name, entry) {
		return
	}
	setPath(view, at, c.spelled(at, entry.APIBase))
}

// outOfReach says why a setting cannot be kept in the project's file.
func (c *ProjectConfig) outOfReach(at []string) error {
	name, places := strings.Join(at, "."), [][]string{at}
	if at[0] == "llm" {
		places = append(places, append([]string{"providers", strings.TrimSpace(c.LLM.Provider)}, at[1:]...))
	}
	for _, layer := range []struct {
		m    map[string]any
		name string
	}{{c.layers.local, LocalOverlayName}, {c.layers.global, usersFile}} {
		for _, p := range places {
			if _, there := getPath(layer.m, p); there {
				return fmt.Errorf("config not saved: %s is set in %s and cannot be taken out from here: change it there", strings.Join(p, "."), layer.name)
			}
		}
	}
	for _, layer := range []struct {
		m    map[string]any
		name string
	}{{c.layers.local, LocalOverlayName}, {c.layers.global, usersFile}} {
		if at[0] == "providers" && len(at) > 1 && strings.EqualFold(at[1], textOf(blockMap(layer.m, []string{"llm"}), "provider")) {
			return fmt.Errorf("config not saved: %s is the provider of llm in %s and cannot be taken out from here: change it there", at[1], layer.name)
		}
	}
	return fmt.Errorf("config not saved: %s cannot be kept in the project's file beside what the other files say of its provider", name)
}

// unlike lists where got, what a view gives, is not want: the provider in use
// first, for all else depends on it, then the entries, then the rest of llm.
//
// said is whether some file has an entry for the provider in use.
func (c *ProjectConfig) unlike(got, want, view map[string]any, said bool) [][]string {
	active := nameIn(c.Providers, strings.TrimSpace(c.LLM.Provider))
	llm := blockMap(want, []string{"llm"})
	var out [][]string
	for _, ch := range diffSettings(got, want, nil) {
		var p []string
		for _, s := range ch.path {
			p = append(p, s.key)
		}
		if i := slices.Index(p, "auth"); i >= 0 {
			p = p[:i+1]
		}
		if len(p) > 1 && p[0] == "providers" && p[1] == active {
			// The entry of the provider in use repeats llm, where the project
			// has not said it for itself.
			value, _ := getPath(want, p)
			same, _ := getPath(llm, p[2:])
			_, own := getPath(view, p)
			if said && len(p) > 2 && p[2] == "api_base" {
				at, _ := getPath(got, p)
				own = own || !isZero(at) // sent elsewhere than a file has it
			}
			if len(p) > 2 && p[2] == "api_key" && (blockMap(view, p[:2]) != nil || c.Providers[p[1]].Auth != nil) {
				_, there := getPath(view, []string{"llm", "api_key"})
				has, _ := getPath(got, []string{"llm", "api_key"})
				// Typed into an entry that is there. Where the overlay sends the
				// entry elsewhere, the key can only be llm's.
				own = own || !there && !sameYAML(has, value) && !c.heldElsewhereByOverlay(p[1])
			}
			if !own && (len(p) == 2 || isZero(value) || sameYAML(value, same)) {
				continue
			}
		}
		if !slices.ContainsFunc(out, func(q []string) bool { return slices.Equal(p, q) }) {
			out = append(out, p)
		}
	}
	rank := func(p []string) int {
		// A key is not looked for beside a sign-in: that one goes first.
		order := []string{"provider", "api_base", "auth", "api_key"}
		at := slices.Index(order, p[len(p)-1])
		if at < 0 {
			at = len(order)
		}
		switch {
		case p[0] == "llm" && at == 0:
			return 0
		case p[0] == "providers" && len(p) == 3 && p[1] == active && p[2] == "api_key" && c.EntryElsewhere(active):
			// Two places: whether the entry is lent its key is seen once llm is
			// at its own.
			return 20 + at
		case p[0] == "providers":
			return 1 + at
		}
		return 10 + at
	}
	slices.SortStableFunc(out, func(a, b []string) int { return rank(a) - rank(b) })
	return out
}

// heldElsewhereByOverlay reports whether the overlay has the named provider's
// entry at another address than llm's: it wins over what is saved here.
func (c *ProjectConfig) heldElsewhereByOverlay(name string) bool {
	entries := blockMap(c.layers.local, []string{"providers"})
	at := textOf(blockMap(entries, []string{nameIn(entries, name)}), "api_base")
	return at != "" && !sameAddress(at, c.LLM.APIBase)
}

func isZero(v any) bool { return v == nil || reflect.ValueOf(v).IsZero() }

// waysTo are the changes of the project's blocks that may make the setting what
// it is to be, the one that says least first.
func (c *ProjectConfig) waysTo(at []string, view, want, got map[string]any) []func(map[string]any) {
	var out []func(map[string]any)
	say := func(v any) { out = append(out, func(m map[string]any) { setPath(m, at, cloneValue(v)) }) }
	value, wanted := getPath(want, at)
	if _, there := getPath(view, at); there && (isZero(value) || !c.stated(at)) {
		out = append(out, func(m map[string]any) { deletePath(m, at) })
	}
	if len(at) == 2 && at[0] == "providers" {
		if wanted {
			entry := map[string]any{}
			for k, v := range value.(map[string]any) {
				if !isZero(v) {
					entry[k] = c.spelled(append(slices.Clone(at), k), v)
				}
			}
			say(entry)
		}
		return out
	}
	switch last := at[len(at)-1]; {
	case last == "api_key":
		say("") // its provider's own, if that has one
	case last == "auth" && wanted:
		// The key of the provider that was here before hides the sign-in the
		// new one has elsewhere: without that key there is nothing to write.
		key := append(slices.Clone(at[:len(at)-1]), "api_key")
		if v, _ := getPath(want, key); isZero(v) {
			out = append(out, func(m map[string]any) { deletePath(m, key) }, func(m map[string]any) { setPath(m, key, "") })
		}
	case last == "auth" && !wanted:
		say(nil)
	case !wanted && !slices.Contains(at, "extra_body"):
		// A setting that is not rendered when it is zero.
		if v, _ := getPath(got, at); v != nil {
			if t := reflect.TypeOf(v); t.Kind() != reflect.Map && t.Kind() != reflect.Slice {
				say(reflect.Zero(t).Interface())
			}
		}
	}
	if wanted {
		say(c.spelled(at, value))
	}
	return out
}

// stated reports whether the setting is one the project goes on saying itself
// though another file has the same: which provider, and where it is.
func (c *ProjectConfig) stated(at []string) bool {
	switch {
	case at[len(at)-1] == "provider":
		return at[0] == "llm"
	case at[len(at)-1] != "api_base":
		return false
	}
	return at[0] == "providers" || at[0] == "llm" && strings.EqualFold(c.llmOwner(c.fileBlocks()), strings.TrimSpace(c.LLM.Provider))
}

// spelled is the value as a file says it: the ${NAME} it came from.
func (c *ProjectConfig) spelled(at []string, v any) any {
	text, _ := v.(string)
	if ref, ok := c.envRefs[strings.Join(at, ".")]; ok && text != "" && ref.literal != "" && ref.resolved == text {
		return ref.literal
	}
	if at[len(at)-1] == "api_base" && text != "" {
		for _, field := range slices.Sorted(maps.Keys(c.envRefs)) {
			if ref := c.envRefs[field]; strings.HasSuffix(field, ".api_base") && ref.resolved == text {
				return ref.literal
			}
		}
	}
	return v
}
