package config

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// saveForm is a config as it would be spelled in the project's file, frozen:
// two of them compared give the change between them. It is a rendering and not
// a copy of the struct, whose lists and maps an edit may write through.
type saveForm struct {
	path   string
	values map[string]any
	// keys are the API keys themselves, by field: values has the ${NAME}.
	keys map[string]string
	// homes is the provider and the address each of them goes to.
	homes     map[string]string
	search    WebSearchConfig // with the key itself
	untrusted [][]string
	mcpJSON   map[string]bool
	// provider is the one in use, whichever file names it.
	provider string
	// llmAt is the address llm goes to, whichever file says it.
	llmAt string
	// merged are the model settings with those of the other files.
	merged map[string]any
	// unkept is why some model setting cannot be had with the project's file.
	unkept error
}

// Edit is a copy of c to change and save in the file at path: the save writes
// what differs from c as it is now.
func (c *ProjectConfig) Edit(path string) (*ProjectConfig, error) {
	out := c.Clone()
	if c.unsaved && c.behind != nil {
		out.base = c.behind
		return out, nil
	}
	base, err := c.form(path)
	if err != nil {
		return nil, err
	}
	out.base = base
	return out, nil
}

// NotSaved says that the change c stands for is in effect without being in the
// file. One that was to be kept (failed) goes with the next save. One that was
// not is written when a save changes the same block, or asks for the very same
// thing.
func (c *ProjectConfig) NotSaved(failed bool) {
	if c.behind == nil {
		c.behind = c.base
	}
	c.unsaved = c.unsaved || failed
}

// saved makes c what the file stands for, so that the next save of the same
// config does not make the first one's change again.
func (c *ProjectConfig) saved(path string, whole bool) error {
	c.standIn() // as a restart would
	c.leaveOutUnnamed()
	c.takeUsersSearch()
	c.takeKeysForAddress()
	c.borrow()
	form, err := c.form(path)
	if err != nil {
		return err
	}
	if c.behind, c.unsaved = c.stillBehind(form), false; whole {
		c.behind = nil
	}
	c.base = form
	return nil
}

// startOf is what a save that makes next of c starts from: base, except that a
// block the change touches starts from behind. What was tried there and is in
// effect is then kept together with the change, which was made on top of it.
// With no change at all everything does: it is asked to be kept as it is.
func (c *ProjectConfig) startOf(next *saveForm) *saveForm {
	if c.behind == nil {
		return c.base
	}
	units, _ := c.base.touchedBy(next)
	if units == nil {
		return c.behind
	}
	return c.base.with(units, c.behind)
}

// stillBehind is behind after next was saved: with what the save wrote.
func (c *ProjectConfig) stillBehind(next *saveForm) *saveForm {
	if c.behind == nil || c.base == nil {
		return nil
	}
	units, rest := c.base.touchedBy(next)
	if units == nil {
		return nil
	}
	left := c.behind.with(append(units, rest...), next)
	if reflect.DeepEqual(left.values, next.values) && maps.Equal(left.keys, next.keys) {
		return nil
	}
	return left
}

// touchedBy lists where f and next differ: the blocks that are kept as a whole
// (llm with the providers it names, a provider, an entry of a named list), and
// single values elsewhere. units is nil when nothing differs.
func (f *saveForm) touchedBy(next *saveForm) (units, rest [][]yamlStep) {
	provider := func(name string) []yamlStep { return []yamlStep{{key: "providers"}, {key: name}} }
	add := func(path []yamlStep) {
		switch at := slices.IndexFunc(path, func(s yamlStep) bool { return s.by != "" }); {
		case path[0].key == "llm":
			units = append(units, path[:1])
			for _, form := range []*saveForm{f, next} {
				if form.provider != "" {
					units = append(units, provider(form.provider))
				}
			}
		case path[0].key == "providers" && len(path) > 1, len(path) > 1 && path[0].key == "web" && path[1].key == "search":
			units = append(units, path[:2])
		case at >= 0:
			units = append(units, path[:at+1])
		default:
			rest = append(rest, path)
		}
	}
	for _, ch := range diffSettings(f.values, next.values, nil) {
		add(ch.path)
	}
	for field, key := range next.keys {
		if key != f.keys[field] {
			var path []yamlStep
			for _, k := range keyPath(field) {
				path = append(path, yamlStep{key: k})
			}
			add(path)
		}
	}
	if units == nil && rest != nil {
		units = [][]yamlStep{}
	}
	return units, rest
}

// with is f with the blocks at paths as they are in from.
func (f *saveForm) with(paths [][]yamlStep, from *saveForm) *saveForm {
	out := *f
	out.values, out.keys, out.homes = cloneMap(f.values), maps.Clone(f.keys), maps.Clone(f.homes)
	for _, path := range paths {
		if len(path) == 2 && path[0].key == "web" && path[1].key == "search" {
			out.search = from.search
		}
		v, there := lookupPath(from.values, path)
		var plain []string
		for _, s := range path {
			if s.by != "" {
				break
			}
			plain = append(plain, s.key)
		}
		if len(plain) < len(path) { // an entry of a list
			s := path[len(plain)]
			held, _ := getPath(out.values, plain)
			list, _ := held.([]any)
			switch i := entryIndex(list, s); {
			case i >= 0 && there:
				list[i] = cloneValue(v)
			case i >= 0:
				list = slices.Delete(list, i, i+1)
			case there:
				list = append(list, cloneValue(v))
			}
			if held != nil || len(list) > 0 {
				setPath(out.values, plain, list)
			}
			continue
		}
		if there {
			setPath(out.values, plain, cloneValue(v))
		} else {
			deletePath(out.values, plain)
		}
		for _, form := range []*saveForm{f, from} {
			for field := range form.keys {
				if p := keyPath(field); len(p) < len(plain) || !slices.Equal(p[:len(plain)], plain) {
					continue
				}
				if key, ok := from.keys[field]; ok {
					out.keys[field], out.homes[field] = key, from.homes[field]
				} else {
					delete(out.keys, field)
					delete(out.homes, field)
				}
			}
		}
	}
	return &out
}

// form renders c for the project's file at path, without looking at any file.
func (c *ProjectConfig) form(path string) (*saveForm, error) {
	out := *c
	out.Providers = maps.Clone(c.Providers) // another turn may be reading them
	f := &saveForm{path: path, keys: map[string]string{}, homes: map[string]string{}, untrusted: slices.Clone(c.untrustedLeaves), mcpJSON: c.mcpJSONNames, search: c.Web.Search, provider: strings.TrimSpace(c.LLM.Provider)}
	out.ownEndpoint = nil // what a block borrows depends on trust, its place does not
	_ = out.eachKeyField(func(k keyField) error {
		f.keys[k.name] = *k.value
		f.homes[k.name] = strings.ToLower(strings.TrimSpace(k.provider)) + " " + k.base
		return nil
	})
	out.ownEndpoint = c.ownEndpoint
	out.restoreEnvRefs()
	out.nameAddresses()
	out.dropKeptDenies()
	out.ProjectRoot = c.rootSpelledFor(path)
	data, err := yaml.Marshal(&out)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal config: %w", err)
	}
	if f.values, err = decodeYAMLMap(data); err != nil {
		return nil, err
	}
	if !c.loaded {
		return f, nil
	}
	// Of the model settings the project's file says only what Load would not
	// find by itself.
	view, unkept := c.view()
	if view == nil {
		return nil, unkept
	}
	f.unkept = unkept
	for _, k := range []string{"llm", "embed", "providers"} {
		if v, ok := view[k]; ok {
			f.values[k] = v
		} else {
			delete(f.values, k)
		}
	}
	f.llmAt, _ = c.spelled([]string{"llm", "api_base"}, c.LLM.APIBase).(string)
	f.merged = mergeEndpoints(c.layers.global, view, c.layers.local)
	return f, nil
}

// keyPath is where a key field ("providers.gemini.api_key") is in the file.
func keyPath(field string) []string {
	return append(blockPath(strings.TrimSuffix(field, ".api_key")), "api_key")
}

// rootSpelledFor is project_root as the file at path spelled it when the root
// has not been changed since Load: the committed config says "." on purpose,
// and the absolute path Load made of it belongs to this machine alone.
func (c *ProjectConfig) rootSpelledFor(path string) string {
	sp := c.projectRootSpelling
	if sp == "" {
		return c.ProjectRoot
	}
	dir := filepath.Dir(path)
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if sameRootPath(resolveRootSpelling(dir, sp), c.ProjectRoot) {
		return sp
	}
	return c.ProjectRoot
}

// nameAddresses spells an address that came out of a ${NAME} in one block as
// that ${NAME} in the others too: it may have a credential in it.
func (c *ProjectConfig) nameAddresses() {
	names := map[string]string{}
	for field, ref := range c.envRefs {
		if strings.HasSuffix(field, ".api_base") && strings.TrimSpace(ref.resolved) != "" {
			names[ref.resolved] = ref.literal
		}
	}
	if len(names) == 0 {
		return
	}
	spell := func(at *string) {
		if name, ok := names[*at]; ok {
			*at = name
		}
	}
	spell(&c.LLM.APIBase)
	spell(&c.Embed.APIBase)
	c.Providers = maps.Clone(c.Providers)
	for name, p := range c.Providers {
		spell(&p.APIBase)
		c.Providers[name] = p
	}
}

// samePlace reports whether two paths name one config file.
func samePlace(a, b string) bool {
	return filepath.Base(a) == filepath.Base(b) && sameRootPath(workspaceKey(a), workspaceKey(b))
}

// SavedAt is the time of the file as the last save left it. ok is false when
// that save went into a file with something in it c was not loaded with: what
// was written there is still to be read.
func (c *ProjectConfig) SavedAt() (at time.Time, ok bool) { return c.savedAt, !c.savedAt.IsZero() }

// noteSaved keeps what SavedAt says. The file's lock is held: a save of another
// process is before or after, never between.
func (c *ProjectConfig) noteSaved(path string, existing, data []byte, whole bool) {
	c.savedAt = time.Time{}
	if !whole && existing != nil && c.fileText != nil && !bytes.Equal(existing, c.fileText) {
		return
	}
	c.fileText = data
	if m, err := parseLayer(filepath.Base(path), data); err == nil {
		c.layers.project = m
	}
	if st, err := os.Stat(path); err == nil {
		c.savedAt = st.ModTime()
	}
}
