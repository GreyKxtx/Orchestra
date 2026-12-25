package config

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

// The key of the web search service.
//
// It is a key like a provider's: kept in .orchestra.env, named in the config,
// given to the service its owner chose it for and to no other. Two things are
// its own. The service has no address setting, so the provider alone says where
// the key goes. And each service has a variable of its own, which is read before
// the workspace is trusted too: the name says whose key it is, and it is read
// for that service alone.

const (
	searchBlock    = "web.search"
	searchKeyField = searchBlock + ".api_key"
)

var searchPath = []string{"web", "search"}

// searchAddresses are the services web.search.provider may name.
var searchAddresses = map[string]string{
	"tavily": "https://api.tavily.com/search",
	"brave":  "https://api.search.brave.com/res/v1/web/search",
}

// SearchAddress is where the queries of a search service go, "" for a service
// that is not known.
func SearchAddress(provider string) string {
	return searchAddresses[strings.ToLower(strings.TrimSpace(provider))]
}

// SearchVariable is the variable the key of a search service is stored under,
// "" for a service that is not known.
func SearchVariable(provider string) string {
	if SearchAddress(provider) == "" {
		return ""
	}
	return "ORCHESTRA_" + KeyEnvName(provider)
}

// searchVariableOf is the service whose variable that is, "" for any other. The
// case does not tell variables apart on Windows.
func searchVariableOf(name string) string {
	for service := range searchAddresses {
		if strings.EqualFold(SearchVariable(service), name) {
			return service
		}
	}
	return ""
}

// ofAnotherSearch is the variable in the text that has the key of another
// service than the one named, "" when there is none.
func ofAnotherSearch(text, provider string) string {
	for _, m := range envRefPattern.FindAllStringSubmatch(text, -1) {
		if service := searchVariableOf(m[1]); service != "" && !strings.EqualFold(service, strings.TrimSpace(provider)) {
			return m[1]
		}
	}
	return ""
}

// searchHolder is whose key a search key is. The word before the name keeps it
// apart from a model provider that is called the same.
func searchHolder(provider string) string { return "search " + strings.TrimSpace(provider) }

func (c *ProjectConfig) searchKey() keyField {
	s := &c.Web.Search
	return keyField{searchKeyField, searchHolder(s.Provider), SearchAddress(s.Provider), &s.APIKey, SearchVariable(s.Provider)}
}

// searchProvider is the service the layers name, the last of them that does.
func searchProvider(layers ...map[string]any) string {
	name := ""
	for _, l := range layers {
		if _, there := blockMap(l, searchPath)["provider"]; there {
			name = textOf(blockMap(l, searchPath), "provider")
		}
	}
	return name
}

// foreignSearchRef is the layer's search key when it reads another variable
// than a service's: that would send the user's secret of the repository's
// choice. Whether the service is the right one is for all layers together to
// say (searchSlice, keepSearchKey).
func foreignSearchRef(m map[string]any) string {
	if key := textOf(blockMap(m, searchPath), "api_key"); strings.Contains(key, "${") && (key != "${"+EnvRefName(key)+"}" || searchVariableOf(EnvRefName(key)) == "") {
		return key
	}
	return ""
}

// searchSlice is what of the search key needs trust: which variable is read,
// and for which service. Empty for a key that is spelled out or read from the
// variable of the service it goes to.
func (l configLayers) searchSlice() map[string]any {
	out := map[string]any{}
	provider := searchProvider(l.global, l.project, l.local)
	add := func(name string, ref any) { out[name], out["provider"] = ref, provider }
	for name, layer := range map[string]map[string]any{"project": l.project, "local": l.local} {
		if ref := foreignSearchRef(layer); ref != "" {
			add(name, ref)
		}
	}
	// Another service's variable counts where it is the key in effect.
	for _, in := range []struct {
		name string
		m    map[string]any
	}{{"local", l.local}, {"project", l.project}} {
		if key, there := blockMap(in.m, searchPath)["api_key"]; there {
			if text, _ := key.(string); ofAnotherSearch(text, provider) != "" {
				add(in.name, text)
			}
			break
		}
	}
	return out
}

// keepSearchKey takes the search key out when a file over the one that holds it
// names another service than it was given for, or when it reads the variable of
// another service, trusted or not.
func (c *ProjectConfig) keepSearchKey(l configLayers) {
	project, local := l.project, l.local
	if !c.trust.Trusted {
		project, local = cloneMap(project), cloneMap(local)
		stripUntrusted(project)
		stripUntrusted(local)
	}
	layers := []map[string]any{l.global, project, local}
	given := ""
	for i, layer := range layers {
		if _, there := blockMap(layer, searchPath)["api_key"]; there {
			given = searchProvider(layers[:i+1]...)
		}
	}
	s := &c.Web.Search
	if name := ofAnotherSearch(s.APIKey, s.Provider); name != "" {
		c.searchLeftOut, s.APIKey = name, ""
	} else if anotherSearch(given, s.Provider) && !(s.APIKey != "" && s.APIKey == "${"+SearchVariable(s.Provider)+"}") {
		s.APIKey = ""
	}
}

// anotherSearch reports whether a key given for one service would go to
// another. One given for none may go to whichever is chosen.
func anotherSearch(given, now string) bool {
	return SearchAddress(given) != "" && searchChanged(given, now)
}

// movedSearchKey refuses a change of the service that leaves the key of the one
// before in place.
func movedSearchKey(was, now WebSearchConfig) error {
	if strings.TrimSpace(now.APIKey) == "" || now.APIKey != was.APIKey || !anotherSearch(was.Provider, now.Provider) {
		return nil
	}
	return fmt.Errorf("%s is the key of %s and would go to another service: give the one for %q, or take the key out",
		searchKeyField, strings.TrimSpace(was.Provider), strings.TrimSpace(now.Provider))
}

// takeStoredSearchKey gives a config whose service was changed without a key
// the one that was stored for the service before, so that a change and back
// loses nothing. One the user's own files have needs no reference: Load finds
// it.
func (c *ProjectConfig) takeStoredSearchKey() {
	was := c.base
	if c.behind != nil {
		was = c.behind // the service may have been tried without being saved
	}
	f := c.searchKey()
	if was == nil || strings.TrimSpace(*f.value) != "" || f.newName == "" || !searchChanged(was.search.Provider, c.Web.Search.Provider) {
		return
	}
	if slices.ContainsFunc(c.userKeys, func(u userKey) bool { return u.field == f.name && u.base == f.base }) {
		return
	}
	if key := strings.TrimSpace(envLookup(c.envFileDir())(f.newName)); key != "" {
		c.noteEnvRef(f, "${"+f.newName+"}", key)
		*f.value = key
	}
}

func searchChanged(was, now string) bool {
	return !strings.EqualFold(strings.TrimSpace(was), strings.TrimSpace(now))
}

// noteUserSearchKey is noteUserKeys for the search key of m, the last of the
// user's layers.
func (c *ProjectConfig) noteUserSearchKey(m map[string]any, local bool, layers []map[string]any) {
	key := textOf(blockMap(m, searchPath), "api_key")
	if key == "" {
		return
	}
	if local {
		c.localKeys = append(c.localKeys, searchKeyField)
	}
	if !strings.Contains(key, "${") {
		provider := searchProvider(layers...)
		c.userKeys = append(c.userKeys, userKey{searchKeyField, key, searchHolder(provider), SearchAddress(provider)})
	}
}

// searchVariable is the variable to store the search key under: the one the
// project's file names, while the service is the same, else the service's.
func (c *ProjectConfig) searchVariable(f keyField) (string, error) {
	name := f.newName
	if name == "" {
		return "", fmt.Errorf("%s.provider is %q, and a key is kept for a service that is known: choose one of %s first",
			searchBlock, strings.TrimSpace(c.Web.Search.Provider), strings.Join(slices.Sorted(maps.Keys(searchAddresses)), ", "))
	}
	if ref, ok := c.envRefs[f.name]; ok && textOf(blockMap(c.layers.project, searchPath), "api_key") == ref.literal &&
		ref.literal == "${"+EnvRefName(ref.literal)+"}" && sameHolder(ref.provider, ref.base, f.provider, f.base) {
		name = EnvRefName(ref.literal)
	}
	if v, set := os.LookupEnv(name); set && v != strings.TrimSpace(*f.value) {
		return "", fmt.Errorf("%s is set in the environment, which wins over %s: change it there, a key saved here would not be used", name, EnvFileName)
	}
	if !c.variableFree(name, f) {
		return "", fmt.Errorf("another key of this config is read from %s: give that one a variable of its own first", name)
	}
	return name, nil
}

// searchElsewhere refuses a search key whose service another file decides by
// now.
func searchElsewhere(configPath string) error {
	where := "the config files"
	if local, err := readLocalOverlay(configPath); err != nil {
		return err
	} else if searchProvider(local) != "" {
		where = LocalOverlayName
	}
	return fmt.Errorf("config not saved: the search key would go to another service than it was typed for: check %s.provider in %s and save again", searchBlock, where)
}

func isSearchKeyPath(p []string) bool { return slices.Equal(p, keyPath(searchKeyField)) }
