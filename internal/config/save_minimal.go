package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"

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
	return putChange(path, existing, cfg.startOf(next), next)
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

// putChange puts the difference of two forms into the file's text.
func putChange(path string, existing []byte, was, next *saveForm) ([]byte, error) {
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
		setPath(base, p, cloneValue(v))
		if (has || !had) && slices.ContainsFunc(next.untrusted, func(q []string) bool { return slices.Equal(p, q) }) {
			setPath(want, p, cloneValue(v))
		}
	}
	// What .orchestra.local.yml sets it owns: it would win over the file.
	local, err := readLocalOverlay(path)
	if err != nil {
		return nil, err
	}
	dropLeaves(base, local)
	dropLeaves(want, local)
	// The servers of .mcp.json are that file's.
	foreign := mcpJSONOwned(path, disk, was.mcpJSON, next.mcpJSON)
	dropServers(base, foreign)
	dropServers(want, foreign)

	changes := diffSettings(base, want, nil)
	global, err := readGlobalConfigMap()
	if err != nil {
		return nil, err
	}
	if changes, err = overGlobalLists(changes, disk, global, want); err != nil {
		return nil, err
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
		if had && has && reflect.DeepEqual(bv, wv) {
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
