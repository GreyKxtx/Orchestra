package config

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

// Whose a key is.
//
// A key has a provider and a field, and the variable it is stored under
// belongs to both: writing another provider's key into it destroys the first
// one. And a key that came from the user's own files -- ~/.orchestra/config.yml
// or .orchestra.local.yml -- stays there: neither of the project's files gets
// a copy, whatever block it has travelled to since.

// keyField is one api_key of the config.
type keyField struct {
	name     string // "llm.api_key", "providers.gemini.api_key"
	provider string
	base     string // the address the key goes to, as scopedBase spells it
	value    *string
	// newName is the variable a key gets the first time it is stored.
	newName string
}

// eachKeyField calls fn for the search key, llm, embed and the providers by
// name. fn may change *value. The search key is first, for it is the one that
// may be refused its variable (searchVariable), before another is stored.
func (c *ProjectConfig) eachKeyField(fn func(keyField) error) error {
	if err := fn(c.searchKey()); err != nil {
		return err
	}
	return c.eachModelKey(fn)
}

// eachModelKey is eachKeyField for the keys of the model settings.
func (c *ProjectConfig) eachModelKey(fn func(keyField) error) error {
	if err := fn(keyField{"llm.api_key", c.LLM.Provider, scopedBase(c.LLM.APIBase, c.LLM.Provider), &c.LLM.APIKey, "ORCHESTRA_API_KEY"}); err != nil {
		return err
	}
	embed := c.ResolvedEmbed()
	if err := fn(keyField{"embed.api_key", c.Embed.Provider, scopedBase(embed.APIBase, c.Embed.Provider), &c.Embed.APIKey, "ORCHESTRA_EMBED_API_KEY"}); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(c.Providers)) {
		p := c.Providers[name]
		if err := fn(keyField{"providers." + name + ".api_key", name, c.entryBase(name), &p.APIKey, KeyEnvName(name)}); err != nil {
			return err
		}
		c.Providers[name] = p
	}
	return nil
}

// entryBase is the address a named provider's requests go to: its own, else
// the one it inherits from llm, else the catalogue's.
func (c *ProjectConfig) entryBase(name string) string {
	p, _ := c.FindProvider(name)
	provider := p.Provider
	if strings.TrimSpace(provider) == "" {
		provider = name
	}
	return scopedBase(p.APIBase, provider)
}

// sameHolder reports whether a key stored for one provider and address and a
// key for the other are one credential in turn: rotated, not joined.
//
// A provider is its name: two of them at one address have a key each. The
// address decides only where one of the two has no name.
func sameHolder(providerA, baseA, providerB, baseB string) bool {
	a, b := strings.TrimSpace(providerA), strings.TrimSpace(providerB)
	if a != "" && b != "" {
		return strings.EqualFold(a, b)
	}
	return baseA != "" && baseA == baseB
}

// userKey is a key spelled out in one of the user's own files, with the
// provider and the address those files send it to.
type userKey struct{ field, value, provider, base string }

// noteUserKeys records the keys the user's own files spell out. A ${VAR}
// reference is no secret and is left to envRefs.
func (c *ProjectConfig) noteUserKeys(l configLayers) error {
	for _, owner := range []struct {
		m      map[string]any
		local  bool
		layers []map[string]any
	}{{l.global, false, []map[string]any{l.global}}, {l.local, true, []map[string]any{l.global, l.local}}} {
		c.noteUserSearchKey(l, owner.local)
		keys := map[string]string{}
		for _, pat := range endpointBlocks {
			for _, p := range expandPath(owner.m, pat) {
				v := blockMap(owner.m, p)["api_key"]
				if v == nil || strings.TrimSpace(fmt.Sprint(v)) == "" {
					continue
				}
				field := strings.Join(p, ".") + ".api_key"
				keys[field] = fmt.Sprint(v)
				if owner.local {
					c.localKeys = append(c.localKeys, field)
				}
			}
		}
		if len(keys) == 0 {
			continue
		}
		own, err := markedConfig(owner.layers...)
		if err != nil {
			return err
		}
		_ = own.eachModelKey(func(f keyField) error {
			if key := keys[f.name]; key != "" && !strings.Contains(key, "${") {
				c.userKeys = append(c.userKeys, userKey{f.name, key, f.provider, f.base})
			}
			return nil
		})
	}
	return nil
}

// inheritedKey reports whether the field holds a key of the user's own files:
// its own there, or one that came along from the block it was given for. A
// key for another address was typed in and is not inherited.
func (c *ProjectConfig) inheritedKey(f keyField) (yes, own bool) {
	for _, u := range c.userKeys {
		if u.value != *f.value {
			continue
		}
		if u.field == f.name {
			return true, true
		}
		if u.base != "" && u.base == f.base && sameHolder(u.provider, u.base, f.provider, f.base) {
			yes = true
		}
	}
	return yes, false
}

// dropInheritedKeys blanks, on the copy of the config about to be written, a
// key another block of the user's own files holds; Load finds it there again
// (takeKeysForAddress, FindProvider). One in its own field is masked with the rest
// of that file's settings.
func (c *ProjectConfig) dropInheritedKeys() {
	if len(c.userKeys) == 0 {
		return
	}
	c.Providers = maps.Clone(c.Providers) // the running config's until now
	_ = c.eachKeyField(func(f keyField) error {
		if yes, own := c.inheritedKey(f); yes && !own {
			*f.value = ""
		}
		return nil
	})
}

// takeKeysForAddress gives llm and the providers that have no credential the
// key the config holds for the same address: llm that of the provider it
// names, both one of the user's own files. Without it a project switched to a
// provider the user has a key for would have to keep a copy of the key.
// Keys that disagree give none.
func (c *ProjectConfig) takeKeysForAddress() {
	_ = c.eachKeyField(func(f keyField) error {
		if f.base == "" || strings.TrimSpace(*f.value) != "" || !c.lacksCredential(f) {
			return nil
		}
		found := map[string]bool{}
		for _, u := range c.userKeys {
			if u.base == f.base && sameHolder(u.provider, u.base, f.provider, f.base) {
				found[u.value] = true
			}
		}
		if f.name == "llm.api_key" {
			for name, p := range c.Providers {
				if strings.TrimSpace(p.APIKey) == "" || c.entryBase(name) != f.base {
					continue
				}
				called := p.Provider
				if strings.TrimSpace(called) == "" {
					called = name
				}
				if !sameHolder(name, f.base, f.provider, f.base) && !sameHolder(called, f.base, f.provider, f.base) {
					continue
				}
				if strings.EqualFold(name, strings.TrimSpace(f.provider)) {
					found = map[string]bool{p.APIKey: true}
					break
				}
				found[p.APIKey] = true
			}
		}
		if len(found) != 1 {
			return nil
		}
		for key := range found {
			c.noteEnvRef(f, *f.value, key) // saved as it was
			*f.value = key
		}
		return nil
	})
}

// lacksCredential reports whether llm or the provider would send nothing: no
// auth block either, and nothing inherited.
func (c *ProjectConfig) lacksCredential(f keyField) bool {
	switch path := blockPath(strings.TrimSuffix(f.name, ".api_key")); {
	case path[0] == "web":
		return true // it knows no other
	case len(path) == 2:
		p, ok := c.FindProvider(path[1])
		return ok && p.APIKey == "" && p.Auth == nil && c.LLM.Auth == nil
	case path[0] == "llm":
		return c.LLM.Auth == nil
	}
	return false
}

func (c *ProjectConfig) noteEnvRef(f keyField, literal, resolved string) {
	if c.envRefs == nil {
		c.envRefs = map[string]envRef{}
	}
	c.envRefs[f.name] = envRef{literal: literal, resolved: resolved, provider: f.provider, base: f.base}
}

// envFileDir is where Load reads .orchestra.env: next to the config, which is
// not always the project root.
func (c *ProjectConfig) envFileDir() string {
	if c.configDir != "" {
		return c.configDir
	}
	return strings.TrimSpace(c.ProjectRoot)
}

// MoveKeysToEnvFile takes every literal API key out of what Save will write:
// each goes into the project's gitignored .orchestra.env, and the config
// file gets ${NAME} in its place. The running config keeps the key itself.
//
// A key typed into the settings panel was saved straight into .orchestra.yml
// — a file that is committed — next to a comment promising keys are never
// written there. A field already read from ${NAME} keeps that name while it
// is the same provider's, and a key from the user's own files is not copied.
func (c *ProjectConfig) MoveKeysToEnvFile() error {
	return c.moveKeys(c == nil || c.base == nil)
}

// moveKeys is MoveKeysToEnvFile for a save that writes the whole config
// (savesWhole) or only the change in it.
func (c *ProjectConfig) moveKeys(whole bool) error {
	if c == nil || c.envFileDir() == "" {
		return nil
	}
	// By the same comparison as the save's: a key that has not changed itself
	// is written too when it was found in another file until now.
	// One the file does not get, for it only repeats llm's, is not stored.
	stays := func(keyField) bool { return false }
	if !whole {
		next, err := c.form(c.base.path)
		if err != nil {
			return err
		}
		was := c.startOf(next)
		stays = func(f keyField) bool {
			before, _ := getPath(was.values, keyPath(f.name))
			after, _ := getPath(next.values, keyPath(f.name))
			return !next.writesKey(f.name) || was.keys[f.name] == *f.value && reflect.DeepEqual(before, after)
		}
	}
	stored := maps.Clone(c.envRefs) // before this call adds to them
	return c.eachKeyField(func(f keyField) error {
		key := strings.TrimSpace(*f.value)
		if key == "" || strings.Contains(key, "${") {
			return nil
		}
		if stays(f) {
			return nil // not this change's: it stays where the person has it
		}
		if ref, ok := c.envRefs[f.name]; ok && ref.resolved == *f.value {
			return nil // untouched
		}
		if yes, _ := c.inheritedKey(f); yes {
			return nil
		}
		if name := variableHolding(stored, f); name != "" && !slices.Contains(c.localKeys, f.name) {
			c.noteEnvRef(f, "${"+name+"}", *f.value)
			return nil
		}
		_, err := c.storeKey(f)
		return err
	})
}

// StoreKey puts the key the named field holds ("llm.api_key",
// "providers.gemini.api_key") into .orchestra.env and returns the variable
// Save will refer to.
func (c *ProjectConfig) StoreKey(field string) (string, error) {
	name, found := "", false
	err := c.eachKeyField(func(f keyField) (err error) {
		if f.name == field {
			found = true
			name, err = c.storeKey(f)
		}
		return err
	})
	if err == nil && !found {
		err = fmt.Errorf("the config has no %s", field)
	}
	return name, err
}

func (c *ProjectConfig) storeKey(f keyField) (string, error) {
	key := strings.TrimSpace(*f.value)
	if slices.Contains(c.localKeys, f.name) {
		return "", fmt.Errorf("%s is set in %s, which wins over the project's config: change it there, a key saved here would not be used",
			f.name, filepath.Base(localOverlayPath(".orchestra.yml")))
	}
	name := ""
	if f.name == searchKeyField {
		var err error
		if name, err = c.searchVariable(f); err != nil {
			return "", err
		}
	} else {
		name = c.variableFor(f)
	}
	if err := UpsertEnvVar(c.envFileDir(), name, key); err != nil {
		return "", err
	}
	for field, ref := range c.envRefs { // one variable has one value
		if ref.literal == "${"+name+"}" {
			ref.resolved = *f.value
			c.envRefs[field] = ref
		}
	}
	c.noteEnvRef(f, "${"+name+"}", *f.value)
	return name, nil
}

// variableHolding is the variable another field already reads this very key
// from, for the same provider: that one is referred to again.
func variableHolding(refs map[string]envRef, f keyField) string {
	for _, field := range slices.Sorted(maps.Keys(refs)) {
		ref := refs[field]
		name := EnvRefName(ref.literal)
		if field != f.name && strings.HasSuffix(field, ".api_key") && ref.resolved == *f.value && ref.literal == "${"+name+"}" &&
			sameHolder(ref.provider, ref.base, f.provider, f.base) {
			return name
		}
	}
	return ""
}

// variableFor picks the variable for a key that is not stored yet: the
// field's own while the provider is the same, else the provider's.
func (c *ProjectConfig) variableFor(f keyField) string {
	var names []string
	if ref, ok := c.envRefs[f.name]; !ok || EnvRefName(ref.literal) == "" {
		names = append(names, f.newName)
	} else if sameHolder(ref.provider, ref.base, f.provider, f.base) {
		names = append(names, EnvRefName(ref.literal))
	}
	own := "ORCHESTRA_LLM_API_KEY"
	if strings.TrimSpace(f.provider) != "" {
		own = "ORCHESTRA_" + KeyEnvName(f.provider)
		names = append(names, KeyEnvName(f.provider))
	}
	names = append(names, own)
	for i := 2; ; i++ {
		for _, name := range names {
			if c.variableFree(name, f) {
				return name
			}
		}
		names = []string{fmt.Sprintf("%s_%d", own, i)}
	}
}

// variableFree reports whether the field may write its key under name: no
// other field reads another key from it, and the process environment, which
// wins over the file, does not hold something else there.
func (c *ProjectConfig) variableFree(name string, f keyField) bool {
	if v, set := os.LookupEnv(name); set && v != strings.TrimSpace(*f.value) {
		return false
	}
	// A search service's variable may hold its key while another one is in use.
	if f.name != searchKeyField && searchVariableOf(name) != "" {
		return false
	}
	free := true
	_ = c.eachKeyField(func(other keyField) error {
		if other.name != f.name && EnvRefName(c.envRefs[other.name].literal) == name && *other.value != *f.value {
			free = false
		}
		return nil
	})
	return free
}

// SaveKeysOut is Save with the API keys moved to .orchestra.env first
// (MoveKeysToEnvFile): what every settings screen uses.
func SaveKeysOut(path string, cfg *ProjectConfig) error {
	// Before a key goes anywhere: Save would refuse too late. Under the lock,
	// for a file another save is replacing cannot be read for a moment.
	unlock := acquireFileLock(path)
	existing, err := readSavable(path)
	var old oldSearchKey
	cfg.searchNotes = nil
	if err == nil {
		cfg.takeStoredSearchKey()
		var data []byte
		if data, err = planSave(path, existing, cfg.Clone()); err == nil {
			old, err = keepOldSearchKey(path, existing, data)
		}
	}
	unlock()
	if err != nil {
		return err
	}
	cfg.configDir = filepath.Dir(path)
	if err := cfg.moveKeys(cfg.savesWhole(path, existing)); err != nil {
		return fmt.Errorf("store the API key in %s: %w", EnvFileName, err)
	}
	// Before the file loses it, after the new one was taken.
	if old.name != "" {
		if err := UpsertEnvVar(cfg.configDir, old.name, old.value); err != nil {
			return fmt.Errorf("store the API key in %s: %w", EnvFileName, err)
		}
	}
	cfg.searchUsers = old.users
	err = save(path, cfg, noNewLiteralKey)
	cfg.searchUsers = envRef{}
	if err != nil {
		return err
	}
	cfg.searchNotes = old.notes
	return nil
}

// noNewLiteralKey refuses a file with an API key spelled out in it that was not
// there before. MoveKeysToEnvFile leaves none; this is what holds it to that.
func noNewLiteralKey(existing, data []byte) error {
	was, err := decodeYAMLMap(existing)
	if err != nil {
		return err
	}
	now, err := decodeYAMLMap(data)
	if err != nil {
		return err
	}
	for _, pat := range append(slices.Clone(endpointBlocks), searchPath) {
		for _, p := range expandPath(now, pat) {
			key, _ := blockMap(now, p)["api_key"].(string)
			if old, _ := blockMap(was, p)["api_key"].(string); strings.TrimSpace(key) != "" && key != old && !strings.Contains(key, "${") {
				return fmt.Errorf("config not saved: %s.api_key would be spelled out in it", strings.Join(p, "."))
			}
		}
	}
	return nil
}
