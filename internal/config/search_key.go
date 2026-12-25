package config

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

// The key of the web search service.
//
// It is a key like a provider's: kept in .orchestra.env, named in the config,
// given to the service its owner chose it for and to no other. Two things are
// its own. The service has no address setting, so the provider alone says where
// the key goes. And it always has the one variable, which is read before the
// workspace is trusted too: the name says what it is for, and the addresses are
// not the project's to choose.

// OwnSearchVariable is the variable the search key is stored under.
const OwnSearchVariable = "ORCHESTRA_SEARCH_API_KEY"

const (
	searchBlock    = "web.search"
	searchKeyField = searchBlock + ".api_key"
	ownSearchRef   = "${" + OwnSearchVariable + "}"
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

// searchHolder is whose key a search key is. The word before the name keeps it
// apart from a model provider that is called the same.
func searchHolder(provider string) string { return "search " + strings.TrimSpace(provider) }

func (c *ProjectConfig) searchKey() keyField {
	s := &c.Web.Search
	return keyField{searchKeyField, searchHolder(s.Provider), SearchAddress(s.Provider), &s.APIKey, OwnSearchVariable}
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
// than its own: that would send the user's secret of the repository's choice.
func foreignSearchRef(m map[string]any) string {
	if key := textOf(blockMap(m, searchPath), "api_key"); strings.Contains(key, "${") && key != ownSearchRef {
		return key
	}
	return ""
}

// searchSlice is what of the search key needs trust: which variable is read,
// and for which service. Empty for a key that is spelled out or its own.
func (l configLayers) searchSlice() map[string]any {
	out := map[string]any{}
	for name, layer := range map[string]map[string]any{"project": l.project, "local": l.local} {
		if ref := foreignSearchRef(layer); ref != "" {
			out[name] = ref
			out["provider"] = searchProvider(l.project, l.local)
		}
	}
	return out
}

// keepSearchKey takes the search key out when a file over the one that holds it
// names another service than it was given for. The project's own reference is
// no key of the project's: whoever reads it has a value of their own.
func (c *ProjectConfig) keepSearchKey(l configLayers) {
	project, local := l.project, l.local
	if !c.trust.Trusted {
		project, local = cloneMap(project), cloneMap(local)
		stripUntrusted(project)
		stripUntrusted(local)
	}
	layers := []map[string]any{l.global, project, local}
	given, own := "", false
	for i, layer := range layers {
		if key, there := blockMap(layer, searchPath)["api_key"]; there {
			given, own = searchProvider(layers[:i+1]...), i == 1 && key == ownSearchRef
		}
	}
	if !own && anotherSearch(given, c.Web.Search.Provider) {
		c.Web.Search.APIKey = ""
	}
}

// anotherSearch reports whether a key given for one service would go to
// another. One given for none may go to whichever is chosen.
func anotherSearch(given, now string) bool {
	return SearchAddress(given) != "" && !strings.EqualFold(strings.TrimSpace(given), strings.TrimSpace(now))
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
// project's file names, while the service is the same, else its own.
func (c *ProjectConfig) searchVariable(f keyField) (string, error) {
	name := OwnSearchVariable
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
