package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// readSavable reads the file a save goes into, nil when there is none yet. A
// file that cannot be read or does not parse is an error that names it and the
// line: written over, it would take with it what its author was typing.
func readSavable(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("config not saved: %w", err)
	}
	var doc yaml.Node
	if err = yaml.Unmarshal(data, &doc); err == nil {
		err = doc.Decode(new(ProjectConfig))
	}
	if err == nil && len(doc.Content) == 1 {
		if top := doc.Content[0]; top.Kind != yaml.MappingNode && top.Tag != "!!null" {
			err = fmt.Errorf("line %d: settings expected, as `key: value`", top.Line)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("config not saved: %s does not parse, correct it and save again: %w", path, err)
	}
	return data, nil
}

// planSave is what a save of cfg writes into the project's file, which holds
// existing now: the change cfg stands for, put into that text. What the change
// did not touch stays as it is there, whoever wrote it and since when.
//
// The change is what differs between the config an edit started from (Load,
// Edit) and what it made of it, never between cfg and the files: they may have
// changed since, and a difference that is somebody else's was once taken for
// the save's. That put old values back, and it wrote what had left
// another layer, a key included, into the shared file.
func planSave(path string, existing []byte, cfg *ProjectConfig) ([]byte, error) {
	blank, err := saysNothing(existing)
	if err != nil {
		return nil, err
	}
	if cfg.savesWhole(path, existing) {
		return planWhole(path, existing, blank, cfg)
	}
	next, err := cfg.form(path)
	if err != nil {
		return nil, err
	}
	was := cfg.startOf(next)
	if next.unkept != nil && (was.unkept == nil || was.unkept.Error() != next.unkept.Error()) {
		return nil, next.unkept
	}
	if err := movedSearchKey(was.search, next.search); err != nil {
		return nil, fmt.Errorf("config not saved: %w", err)
	}
	plan := savePlan{path: path, existing: existing, was: was, next: next, elsewhere: cfg.elsewhere}
	// The project's file as the change found it: what it held is the project's
	// own, everything else in was came from another layer.
	if plan.own, err = decodeYAMLMap(cfg.fileText); err != nil {
		return nil, err
	}
	data, err := plan.whole()
	if err != nil {
		return nil, err
	}
	if layers, err := readLayers(path); err == nil {
		plan.elsewhere = joined(plan.elsewhere, elsewhereTexts(layers))
	}
	if err := copiedSecret(existing, data, plan.elsewhere, false); err != nil {
		return nil, err
	}
	return data, nil
}

// savePlan is one change on its way into the project's file.
type savePlan struct {
	path      string
	existing  []byte
	was, next *saveForm
	own       map[string]any
	elsewhere map[string]string
}

// whole is the file with the change in it, and with what a key needs beside it.
func (s savePlan) whole() ([]byte, error) {
	path, existing, was, next := s.path, s.existing, s.was, s.next
	data, err := s.putChange(nil)
	if err != nil {
		return nil, err
	}
	fields := keysAtStake(was, next)
	if len(fields) == 0 {
		return data, nil
	}
	// A key goes to the provider and the address beside it, so the three are
	// one unit. Where somebody changed another part of it meanwhile, all of it
	// is written as it was confirmed.
	apart, unseen := unitsApart(path, existing, data, was, next, fields)
	if len(apart) == 0 {
		return data, nil
	}
	if data, err = s.putChange(apart); err != nil {
		return nil, err
	}
	home := func(string) (bool, error) { return s.sameHomeUnseen(data, fields, unseen) }
	if unseen == nil {
		after, err := formOf(path, data)
		if err != nil {
			return nil, err
		}
		home = func(field string) (bool, error) { return after.homes[field] == next.homes[field], nil }
	}
	for _, field := range fields {
		if !next.writesKey(field) {
			continue
		}
		if same, err := home(field); err != nil {
			return nil, err
		} else if !same {
			return nil, s.elsewhereNow(field)
		}
	}
	return data, nil
}

// sameHomeUnseen is the comparison of places for files that do not load, for
// the reason why: by what each of them says of the block.
func (s savePlan) sameHomeUnseen(data []byte, fields []string, why error) (bool, error) {
	project, err := decodeYAMLMap(data)
	if err != nil {
		return false, err
	}
	local, err := readLocalOverlay(s.path)
	if err != nil {
		return false, err
	}
	global, err := readGlobalConfigMap()
	if err != nil {
		return false, err
	}
	now := mergeEndpoints(global, project, local)
	for _, field := range fields {
		if !s.next.writesKey(field) {
			continue
		}
		if field == searchKeyField {
			if anotherSearch(s.next.search.Provider, searchProvider(global, project, local)) {
				return false, searchElsewhere(s.path) // whichever key was asked about
			}
			continue
		}
		block := blockPath(strings.TrimSuffix(field, ".api_key"))
		for _, name := range []string{"provider", "api_base"} {
			is, want := textOf(blockMap(now, block), name), textOf(blockMap(s.next.merged, block), name)
			if is != want && (name == "api_base" || is != "") {
				return false, fmt.Errorf("config not saved: where the key of %s would go cannot be told until the files load: %w",
					strings.TrimSuffix(field, ".api_key"), why)
			}
		}
	}
	return true, nil
}

// writesKey reports whether the field's key is in the project's file, itself
// or as ${NAME}, and not another file's.
func (f *saveForm) writesKey(field string) bool {
	v, _ := getPath(f.values, keyPath(field))
	return v != nil && v != ""
}

// keysAtStake are the key fields a change gives another key, provider or
// address.
func keysAtStake(was, next *saveForm) []string {
	var out []string
	for _, field := range sortedStrings(next.keys) {
		before, _ := getPath(was.values, keyPath(field))
		after, _ := getPath(next.values, keyPath(field))
		typed := next.writesKey(field) && (next.keys[field] != was.keys[field] || !sameYAML(before, after))
		if home, had := was.homes[field]; typed || had && home != next.homes[field] {
			out = append(out, field)
		}
	}
	return out
}

func sortedStrings(m map[string]string) []string { return slices.Sorted(maps.Keys(m)) }

// formOf is the config the project's file would load to with data in it.
func formOf(path string, data []byte) (*saveForm, error) {
	layers, err := readLayers(path)
	if err != nil {
		return nil, fmt.Errorf("config not saved: %w", err)
	}
	layers.unchecked = true
	cfg, err := loadLayers(path, layers, data, "")
	if err != nil {
		return nil, fmt.Errorf("config not saved: %w", err)
	}
	return cfg.base, nil
}

// unitsApart are the settings to write as they were confirmed: those beside a
// key of fields that data, the file with the change in it, says otherwise.
// unseen is why the files do not load, when they do not for a reason of their
// own: then it is all of them beside a key that is written.
func unitsApart(path string, existing, data []byte, was, next *saveForm, fields []string) (out [][]string, unseen error) {
	after, err := formOf(path, data)
	var before *saveForm // the file without the change
	if err == nil {
		before, err = formOf(path, existing)
	}
	for _, field := range fields {
		block := blockPath(strings.TrimSuffix(field, ".api_key"))
		at := func(name string) []string { return append(slices.Clone(block), name) }
		beside := [][]string{at("provider"), at("api_base"), at("auth")}
		if field == searchKeyField {
			beside = beside[:1]
		}
		if err != nil {
			if next.writesKey(field) {
				out = append(append(out, beside...), at("api_key"))
			}
			continue
		}
		auth, _ := getPath(after.values, at("auth"))
		mine, _ := getPath(next.values, at("auth"))
		if after.homes[field] != next.homes[field] || auth != nil && !sameYAML(auth, mine) {
			out = append(out, beside...)
		}
		if home, had := was.homes[field]; !had || home == next.homes[field] {
			continue
		}
		// A key written there by hand was not written for the new address.
		theirs, _ := getPath(before.values, at("api_key"))
		started, _ := getPath(was.values, at("api_key"))
		if !sameYAML(theirs, started) {
			out = append(out, at("api_key"))
		}
	}
	return out, err
}

// elsewhereNow refuses a key whose provider or address another file, or
// another block, decides by now.
func (s savePlan) elsewhereNow(field string) error {
	if field == searchKeyField {
		return searchElsewhere(s.path)
	}
	block := strings.TrimSuffix(field, ".api_key")
	of := block // the block its address is from
	if v, _ := getPath(s.next.values, append(blockPath(block), "api_base")); v == nil || v == "" {
		of = "llm"
		if p, _ := getPath(s.next.values, []string{block, "provider"}); block == "embed" && p != nil && p != "" {
			of = "providers." + fmt.Sprint(p)
		}
	}
	local, err := readLocalOverlay(s.path)
	if err != nil {
		return err
	}
	where := "the config files"
	for _, name := range []string{"provider", "api_base"} {
		if _, ok := getPath(local, append(blockPath(of), name)); ok {
			where = LocalOverlayName
		}
	}
	return fmt.Errorf("config not saved: the key of %s would go to another provider or address than it was typed for: check %s.api_base and %s.provider in %s and save again",
		block, of, of, where)
}

// savesWhole reports whether a save at path has no change to write but all of
// c: it did not come from that file, or there is none and never was.
func (c *ProjectConfig) savesWhole(path string, existing []byte) bool {
	return c.base == nil || !samePlace(c.base.path, path) || (existing == nil && !c.loaded)
}

// planWhole is planSave for a config that did not come from this file: one
// built in code, or another project's. A file with settings in it takes what
// differs from them; one without gets the whole config.
func planWhole(path string, existing []byte, blank bool, cfg *ProjectConfig) ([]byte, error) {
	next, err := renderForSave(path, cfg)
	if err != nil {
		return nil, err
	}
	if blank {
		if len(existing) > 0 && !bytes.HasSuffix(existing, []byte("\n")) {
			existing = append(slices.Clone(existing), '\n')
		}
		return append(slices.Clone(existing), next...), nil
	}
	onDisk, err := loadUnchecked(path)
	if err != nil {
		return nil, fmt.Errorf("config not saved: %w", err)
	}
	// Only a key: a config built in code need not say anything of the search.
	if cfg.Web.Search.APIKey != "" {
		disk, err := decodeYAMLMap(existing)
		if err != nil {
			return nil, err
		}
		local, err := readLocalOverlay(path)
		if err != nil {
			return nil, err
		}
		if err := searchOverruled(onDisk.Web.Search, cfg.Web.Search, disk, local, nil); err != nil {
			return nil, err
		}
	}
	base, err := renderForSave(path, onDisk)
	if err != nil {
		return nil, err
	}
	was, err := decodeYAMLMap(base)
	if err != nil {
		return nil, err
	}
	want, err := decodeYAMLMap(next)
	if err != nil {
		return nil, err
	}
	return putChanges(path, existing, diffSettings(was, want, nil))
}

// saysNothing reports whether the text has no settings at all: empty, or
// comments alone.
func saysNothing(text []byte) (bool, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(text, &doc); err != nil {
		return false, err
	}
	return len(doc.Content) == 0 || doc.Content[0].ShortTag() == "!!null" && doc.Content[0].Value == "", nil
}

// putChange puts the difference of two forms into the file's text. What is at
// the paths of confirmed is written as next has it, whatever the file says, if
// it is the change's or was the project's own; what another layer holds is not
// copied, and what the file has there by now goes.
func (s savePlan) putChange(confirmed [][]string) ([]byte, error) {
	path, existing, was, next := s.path, s.existing, s.was, s.next
	disk, err := decodeYAMLMap(existing)
	if err != nil {
		return nil, err
	}
	base, want := cloneMap(was.values), cloneMap(next.values)

	if len(disk) == 0 {
		delete(base, "project_root") // no config loads without it
	}
	// A key that was typed in is a change even where the file is to say the
	// same ${NAME} as before: the line may have gone since.
	for field, key := range next.keys {
		p := keyPath(field)
		if v, _ := getPath(want, p); key != was.keys[field] && v != nil && v != "" {
			deletePath(base, p)
		}
	}
	for _, p := range confirmed {
		before, was := getPath(was.values, p)
		after, is := getPath(next.values, p)
		same := was == is && sameYAML(before, after)
		if own, there := getPath(s.own, p); same && there {
			setPath(want, p, cloneValue(own))
		} else if same {
			deletePath(want, p)
		}
		// Another file had llm's address when it was chosen, and has it no more.
		if !is && was != is && slices.Equal(p, []string{"llm", "api_base"}) && next.llmAt != "" {
			setPath(want, p, next.llmAt)
		}
		if v, there := getPath(disk, p); there {
			setPath(base, p, cloneValue(v))
		} else {
			deletePath(base, p)
		}
	}
	// A search key says beside it which service it is for, also where another
	// file says the same today.
	if at := append(slices.Clone(searchPath), "provider"); next.search.Provider != "" && next.writesKey(searchKeyField) && slices.Contains(keysAtStake(was, next), searchKeyField) {
		setPath(want, at, next.search.Provider)
		if v, there := getPath(disk, at); there {
			setPath(base, at, cloneValue(v))
		} else {
			deletePath(base, at)
		}
	}
	global, err := readGlobalConfigMap()
	if err != nil {
		return nil, err
	}
	if was.provider != next.provider {
		for _, p := range next.untrusted {
			if len(p) == 2 && p[0] == "llm" && slices.Contains(bundleKeys, p[1]) {
				return nil, fmt.Errorf("config not saved: %s of this workspace is not in effect until you trust it (orchestra trust), and would then be %s's: trust it or take the line out first", strings.Join(p, "."), next.provider)
			}
		}
	}
	if anotherSearch(was.search.Provider, next.search.Provider) && slices.ContainsFunc(next.untrusted, isSearchKeyPath) {
		return nil, fmt.Errorf("config not saved: %s of this workspace is not in effect until you trust it (orchestra trust), and would then go to another service: trust it or take the line out first", searchKeyField)
	}
	// Settings an untrusted workspace's Load left out are the file's, except
	// one the change took out (DropShellAllowed).
	for _, p := range was.untrusted {
		v, there := getPath(disk, p)
		if !there {
			continue
		}
		// A provider the change deleted is not brought back by its auth block.
		_, had := getPath(base, p[:len(p)-1])
		_, has := getPath(want, p[:len(p)-1])
		stays := (has || !had) && slices.ContainsFunc(next.untrusted, func(q []string) bool { return slices.Equal(p, q) })
		before, _ := getPath(base, p)
		if after, _ := getPath(want, p); stays && !sameYAML(before, after) {
			return nil, fmt.Errorf("config not saved: %s of this workspace is not in effect until you trust it (orchestra trust), and cannot be changed before that", strings.Join(p, "."))
		}
		setPath(base, p, cloneValue(v))
		if stays {
			setPath(want, p, cloneValue(v))
		}
	}
	// What .orchestra.local.yml sets it owns: it would win over the file.
	local, err := readLocalOverlay(path)
	if err != nil {
		return nil, err
	}
	if err := searchOverruled(was.search, next.search, disk, local, global); err != nil {
		return nil, err
	}
	if name := cmp.Or(ownedChange(base, want, local, want, nil), leftBehind(was, next, local)); name == "llm.api_key" && was.provider != next.provider && was.provider != "" {
		return nil, fmt.Errorf("config not saved: %s in %s is the key of %s and would go to %s from now on: remove that line, or move it to providers.%s.api_key in the same file",
			name, LocalOverlayName, was.provider, next.provider, was.provider)
	} else if name != "" {
		return nil, fmt.Errorf("config not saved: %s is set in %s, which wins over %s: change it there", name, LocalOverlayName, filepath.Base(path))
	}
	if name := lentByOverlay(base, want, local, next.provider); name != "" {
		return nil, fmt.Errorf("config not saved: %s is set in %s for the address there, and would be copied into %s for another one: change the address there", name, LocalOverlayName, filepath.Base(path))
	}
	dropLeaves(base, local)
	dropLeaves(want, local)
	// The servers of .mcp.json are that file's.
	foreign := mcpJSONOwned(path, disk, was.mcpJSON, next.mcpJSON)
	for _, s := range diffSettings(map[string]any{"mcp": map[string]any{"servers": serverEntries(base)}}, map[string]any{"mcp": map[string]any{"servers": serverEntries(want)}}, nil) {
		if n := len(s.path); n > 2 && foreign[s.path[2].key] {
			return nil, fmt.Errorf("config not saved: the MCP server %q is defined in %s: change it there", s.path[2].key, MCPJSONName)
		}
	}
	dropServers(base, foreign)
	dropServers(want, foreign)

	changes := diffSettings(base, want, nil)
	if changes, err = overGlobalLists(changes, disk, global, want); err != nil {
		return nil, err
	}
	for _, ch := range changes {
		// An entry somebody took out of the file comes back whole; one that was
		// never in it does not come at all.
		if ch.entry == nil {
			continue
		}
		_, there := lookupPath(disk, ch.path[:ch.at])
		if _, own := lookupPath(s.own, ch.path[:ch.at]); !there && !own && !ch.del {
			return nil, fmt.Errorf("config not saved: %s is not in %s: change it where it is", spellPath(ch.path[:ch.at]), filepath.Base(path))
		}
	}
	return putChanges(path, existing, changes)
}

func putChanges(path string, existing []byte, changes []yamlChange) ([]byte, error) {
	if len(changes) == 0 {
		return existing, nil
	}
	data, err := editYAML(existing, changes)
	if err != nil {
		return nil, fmt.Errorf("config not saved, change %s by hand: %w", filepath.Base(path), err)
	}
	return data, nil
}

// ownedChange names a setting the change gives another value than over, the
// file that decides it, does; "" when there is none. A provider's entry that
// mirrors llm loses nothing: llm has the value.
func ownedChange(base, want, over, all map[string]any, path []string) string {
	for _, k := range sortedKeys(over) {
		p := append(slices.Clone(path), k)
		if om, ok := over[k].(map[string]any); ok {
			bm, _ := base[k].(map[string]any)
			wm, _ := want[k].(map[string]any)
			if name := ownedChange(bm, wm, om, all, p); name != "" {
				return name
			}
			continue
		}
		if sameYAML(base[k], want[k]) || sameYAML(want[k], over[k]) {
			continue
		}
		if len(p) == 3 && p[0] == "providers" {
			name, _ := getPath(all, []string{"llm", "provider"})
			if v, _ := getPath(all, []string{"llm", k}); name == p[1] && sameYAML(v, want[k]) {
				continue
			}
		}
		return strings.Join(p, ".")
	}
	return ""
}

// leftBehind names what was typed for the provider that is left over a value of
// the overlay's entry. Beside llm it was in effect; in the entry, where it would
// have to stay, the overlay wins.
func leftBehind(was, next *saveForm, local map[string]any) string {
	if was.provider == "" || strings.EqualFold(was.provider, next.provider) {
		return ""
	}
	entries := blockMap(local, []string{"providers"})
	name := nameIn(entries, was.provider)
	entry, _ := entries[name].(map[string]any)
	base := textOf(entry, "api_base")
	if base == "" || strings.Contains(base, "${") || was.llmAt == "" || strings.Contains(was.llmAt, "${") || sameEndpoint(base, was.llmAt) {
		return ""
	}
	return "providers." + name + ".api_base"
}

// lentByOverlay names a secret that llm has from the overlay's entry of its
// provider and that the change would write down, "" when there is none. That is
// so when llm goes to another address than the entry. A key is not meant: it
// has a file of its own.
func lentByOverlay(base, want, local map[string]any, provider string) string {
	entries := blockMap(local, []string{"providers"})
	name, found := nameIn(entries, provider), ""
	entry, _ := entries[name].(map[string]any)
	for _, k := range []string{"auth", "extra_body"} {
		eachSetting(entry[k], []string{"llm", k}, func(p []string, v any) {
			if secretText(p, v) == "" {
				return
			}
			if i := slices.Index(p, "[]"); i >= 0 {
				p = p[:i]
				v, _ = getPath(entry, p[1:])
			}
			was, _ := getPath(base, p)
			if now, _ := getPath(want, p); found == "" && sameYAML(now, v) && !sameYAML(was, now) {
				found = "providers." + name + "." + strings.Join(p[1:], ".")
			}
		})
	}
	return found
}

// dropLeaves takes every value over sets out of m.
func dropLeaves(m, over map[string]any) {
	for k, ov := range over {
		om, isMap := ov.(map[string]any)
		if !isMap {
			delete(m, k)
		} else if sub, ok := m[k].(map[string]any); ok {
			dropLeaves(sub, om)
		}
	}
}

// namedLists are the lists the settings own entry by entry, with the field an
// entry is known by.
var namedLists = map[string]string{"agents": "name", "mcp.servers": "name", "orchestra.tiers": "name", "lsp.servers": "language"}

// diffSettings lists what turns base into want. A block is compared key by
// key and a named list entry by entry, so that a change names no neighbour.
func diffSettings(base, want map[string]any, path []yamlStep) []yamlChange {
	keys := sortedKeys(want)
	for _, k := range sortedKeys(base) {
		if _, ok := want[k]; !ok {
			keys = append(keys, k)
		}
	}
	var out []yamlChange
	for _, k := range keys {
		bv, had := base[k]
		wv, has := want[k]
		if had && has && sameYAML(bv, wv) {
			continue
		}
		p := append(slices.Clone(path), yamlStep{key: k})
		bm, baseMap := bv.(map[string]any)
		wm, wantMap := wv.(map[string]any)
		// A provider that is gone goes with everything in it. A block without
		// values is only not written: what else the file has in it stays.
		provider := len(p) == 2 && p[0].key == "providers"
		if (wantMap && (!had || baseMap) || !has && baseMap) && (had && has || !provider) {
			out = append(out, diffSettings(bm, wm, p)...)
			continue
		}
		if by := namedLists[spellPath(p)]; by != "" {
			bl, bok := bv.([]any)
			wl, wok := wv.([]any)
			if (bok || !had) && (wok || !has) && named(bl, by) && named(wl, by) {
				out = append(out, diffEntries(bl, wl, by, p)...)
				continue
			}
		}
		out = append(out, yamlChange{path: p, value: wv, del: !has})
	}
	return out
}

// named reports whether each entry of the list can be told by its name.
func named(list []any, by string) bool {
	seen := map[string]bool{}
	for _, v := range list {
		m, _ := v.(map[string]any)
		name, _ := m[by].(string)
		if name == "" || seen[name] {
			return false
		}
		seen[name] = true
	}
	return true
}

func diffEntries(base, want []any, by string, path []yamlStep) []yamlChange {
	var out []yamlChange
	step := func(v any) yamlStep { return yamlStep{key: v.(map[string]any)[by].(string), by: by} }
	for n, w := range want {
		s := step(w)
		p := append(slices.Clone(path), s)
		i := entryIndex(base, s)
		if i < 0 {
			// Before the entry it comes before; the order of entries that
			// stay is the file's.
			ch := yamlChange{path: p, value: w}
			for _, later := range want[n+1:] {
				if l := step(later); entryIndex(base, l) >= 0 {
					ch.before = l.key
					break
				}
			}
			out = append(out, ch)
			continue
		}
		for _, ch := range diffSettings(base[i].(map[string]any), w.(map[string]any), p) {
			ch.entry, ch.at = w.(map[string]any), len(p)
			out = append(out, ch)
		}
	}
	for _, b := range base {
		if s := step(b); entryIndex(want, s) < 0 {
			out = append(out, yamlChange{path: append(slices.Clone(path), s), del: true})
		}
	}
	return out
}

// travelledSecret refuses to write an entry the file no longer has when it
// would take along what may be secret and was not part of the change: of a
// server that is its command and its address as well as its variables.
func travelledSecret(ch yamlChange) error {
	if spellPath(ch.path[:ch.at-1]) == "mcp.servers" || sizeOf(ch.entry["env"]) > 0 {
		return fmt.Errorf("%s is no longer there; add it anew", spellPath(ch.path[:ch.at]))
	}
	return nil
}

// overGlobalLists keeps the entries of the user's own file out of a project's
// file that has no such list: a list there takes the place of the user's, so
// one entry alone would hide theirs, and all of them would publish them. The
// tiers are set as a whole, and written so.
func overGlobalLists(changes []yamlChange, disk, global, want map[string]any) ([]yamlChange, error) {
	var out []yamlChange
	whole := map[string]bool{}
	for _, ch := range changes {
		at := slices.IndexFunc(ch.path, func(s yamlStep) bool { return s.by != "" })
		if namedLists[spellPath(ch.path)] != "" {
			at = len(ch.path) // as a whole: it cannot be told by names
		}
		if at < 0 {
			out = append(out, ch)
			continue
		}
		list := spellPath(ch.path[:at])
		theirs, _ := lookupPath(global, ch.path[:at])
		if own, _ := lookupPath(disk, ch.path[:at]); own != nil || sizeOf(theirs) == 0 {
			out = append(out, ch)
			continue
		}
		if list != "orchestra.tiers" {
			return nil, fmt.Errorf("config not saved: %s come from ~/.orchestra/%s, and a list in the project's file would take their place: change them there", list, GlobalConfigName)
		}
		if all, ok := lookupPath(want, ch.path[:at]); ok && !whole[list] {
			whole[list] = true
			out = append(out, yamlChange{path: ch.path[:at], value: all})
		}
	}
	return out, nil
}
