package config

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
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
// say (searchUse).
func foreignSearchRef(m map[string]any) string {
	if key := textOf(blockMap(m, searchPath), "api_key"); strings.Contains(key, "${") && (key != "${"+EnvRefName(key)+"}" || searchVariableOf(EnvRefName(key)) == "") {
		return key
	}
	return ""
}

// searchUse is the search key the layers give, and whose it is.
type searchUse struct {
	text     string // the key as it is written
	provider string // the service it would go to
	given    string // the one it was given for, "" when nobody says
	layer    string // "project" and "local" as in the trust slice, "" for the user's
	// file is the person's own one that holds it, "" for the project's.
	file string
}

// searchUse finds the key in effect. Whose it is say the files of whoever wrote
// it: the project's file may be another one after the next pull, so it says
// nothing of a key in the person's own files. Of those two the one with the key
// comes first.
func (l configLayers) searchUse() searchUse {
	u := searchUse{provider: searchProvider(l.global, l.project, l.local)}
	for _, in := range []struct {
		m                  map[string]any
		given, layer, file string
	}{
		{l.global, cmp.Or(searchProvider(l.global), searchProvider(l.local)), "", usersFile},
		{l.project, cmp.Or(searchProvider(l.project), searchProvider(l.global)), "project", ""},
		{l.local, cmp.Or(searchProvider(l.local), searchProvider(l.global)), "local", LocalOverlayName},
	} {
		if key, there := blockMap(in.m, searchPath)["api_key"]; there {
			u.text, u.given, u.layer, u.file = "", in.given, in.layer, in.file
			if key != nil {
				u.text = strings.TrimSpace(fmt.Sprint(key))
			}
		}
	}
	return u
}

// ownVariable reports whether the key is read from the variable of the service
// it goes to: then the name says whose it is.
func (u searchUse) ownVariable() bool {
	name := SearchVariable(u.provider)
	return name != "" && u.text == "${"+name+"}"
}

// unnamed: the person's own key, for no service they named.
func (u searchUse) unnamed() bool {
	return u.text != "" && u.file != "" && u.given == "" && !u.ownVariable()
}

// neverSent reports whether the key is not for the service in use, which no
// trust changes.
func (u searchUse) neverSent() bool {
	if u.ownVariable() {
		return false
	}
	return ofAnotherSearch(u.text, u.provider) != "" ||
		u.given != "" && searchChanged(u.given, u.provider) || u.unnamed() && u.provider != ""
}

// searchSlice is what of the search key needs trust: which variable is read,
// and for which service. Empty for a key that is spelled out, read from the
// variable of the service it goes to, or never sent at all.
func (l configLayers) searchSlice() map[string]any {
	u := l.searchUse()
	if u.layer == "" || u.neverSent() || foreignSearchRef(map[string]map[string]any{"project": l.project, "local": l.local}[u.layer]) == "" {
		return nil
	}
	return map[string]any{u.layer: u.text, "provider": u.provider}
}

// keepSearchKey takes the search key out when it is not for the service in use,
// trusted or not, and keeps what Warnings has to say of it.
func (c *ProjectConfig) keepSearchKey(l configLayers) {
	if !c.trust.Trusted {
		l.project, l.local = cloneMap(l.project), cloneMap(l.local)
		stripUntrusted(l.project)
		stripUntrusted(l.local)
	}
	u := l.searchUse()
	if u.unnamed() {
		c.searchUnnamedIn = u.file
	}
	// The project's own leaves its file with a change of the service, the
	// person's stays where it is.
	if u.text != "" && u.given != "" && !u.ownVariable() && (u.file != "" || u.neverSent()) {
		c.searchHeldFor, c.searchHeldIn = strings.TrimSpace(u.given), cmp.Or(u.file, ".orchestra.yml")
	}
	if u.neverSent() {
		c.searchLeftOut = ofAnotherSearch(u.text, u.provider)
		c.Web.Search.APIKey = ""
	}
}

// leaveOutUnnamed is keepSearchKey for a config that was saved with a service
// chosen: the project's file names one now, and the person's key does not.
func (c *ProjectConfig) leaveOutUnnamed() {
	s := &c.Web.Search
	if c.searchUnnamedIn != "" && strings.TrimSpace(s.Provider) != "" && c.base != nil && c.base.keys[searchKeyField] == s.APIKey {
		s.APIKey = ""
		c.dropSearchRef()
	}
}

func (c *ProjectConfig) dropSearchRef() {
	c.envRefs = maps.Clone(c.envRefs)
	delete(c.envRefs, searchKeyField)
}

// searchWarning says why there is no search key though a file has one.
func (c *ProjectConfig) searchWarning() string {
	s := c.Web.Search
	service := strings.TrimSpace(s.Provider)
	switch {
	case s.APIKey != "" || service == "":
		return ""
	case c.searchLeftOut != "" && ofAnotherSearch("${"+c.searchLeftOut+"}", service) != "":
		return fmt.Sprintf("web.search.api_key reads %s, the key of %s, and web.search.provider is %q: the key is not sent there. Name the service it is for, or give the key of this one.",
			c.searchLeftOut, searchVariableOf(c.searchLeftOut), service)
	case c.searchUnnamedIn != "":
		// Both lines, not the one of the service in use: a pull may have
		// changed that one, and the key is not its.
		var lines []string
		for _, name := range slices.Sorted(maps.Keys(searchAddresses)) {
			lines = append(lines, "`provider: "+name+"`")
		}
		return fmt.Sprintf("web.search.api_key in %s does not say which service it is for, so it is not sent to %q, which is the project's choice. Add the service that gave you the key beside it, under web.search in %s: %s.",
			c.searchUnnamedIn, service, c.searchUnnamedIn, strings.Join(lines, " or "))
	case c.searchHeldFor != "" && searchChanged(c.searchHeldFor, service):
		return fmt.Sprintf("web.search.api_key in %s is for %q, and web.search.provider is %q: the key is not sent there. Give the key of this one, or choose the service it is for.",
			c.searchHeldIn, c.searchHeldFor, service)
	}
	return ""
}

// oldSearchKey is what a save does with the key the project's file has for
// search and will have no more: the variable it is stored under, if any, what
// there is to tell of it, and the reference in the user's config that is in
// effect instead.
type oldSearchKey struct {
	name, value string
	notes       []string
	users       envRef
}

// keepOldSearchKey says what becomes of the search key that existing, the
// project's file, has and data, the file after the save, has not. After a
// change of the service it goes to its service's variable, so that going back
// finds it. Nothing is written here.
//
// Only a key that is spelled out there. What a reference reads may be any
// secret of the person's, of the repository's choice, and a copy under the
// service's own name would need no trust any more.
func keepOldSearchKey(path string, existing, data []byte) (old oldSearchKey, err error) {
	was, err := decodeYAMLMap(existing)
	if err != nil {
		return old, err
	}
	now, err := decodeYAMLMap(data)
	if err != nil {
		return old, err
	}
	global, err := readGlobalConfigMap()
	if err != nil {
		return old, err
	}
	local, err := readLocalOverlay(path)
	if err != nil {
		return old, err
	}
	// What the user's config has may show now, whether or not the project had a
	// key: its service may have been chosen.
	before, after := configLayers{global: global, project: was, local: local}.searchUse(), configLayers{global: global, project: now, local: local}.searchUse()
	if after.usersInEffect() && !(before.usersInEffect() && !searchChanged(before.provider, after.provider)) {
		lookup := envLookup(filepath.Dir(path))
		value := envRefPattern.ReplaceAllStringFunc(after.text, func(m string) string { return lookup(EnvRefName(m)) })
		if strings.TrimSpace(value) != "" {
			defer func() {
				old.notes = append(old.notes, fmt.Sprintf("The %s of %s is used now.", searchKeyField, usersFile))
			}()
			if value != after.text {
				old.users = envRef{literal: after.text, resolved: value}
			}
		}
	}
	u := configLayers{global: global, project: was}.searchUse()
	if u.layer != "project" || u.text == "" {
		return old, nil
	}
	left := configLayers{project: now}.searchUse().text
	switched := searchChanged(u.given, searchProvider(global, now))
	reference := strings.Contains(u.text, "${")
	name, kept := SearchVariable(u.given), ""
	file, dir := filepath.Base(path), filepath.Dir(path)
	switch {
	case reference && switched && u.text != "${"+name+"}" && ofAnotherSearch(u.text, u.given) == "" && left != u.text:
		old.notes = append(old.notes, fmt.Sprintf("%s was read from %s%s. That reference is out of %s now, and its value was not stored: to go back, set it again.",
			searchKeyField, referencedNames(u.text), forService(u.given), file))
	case !reference && switched && name != "":
		stored, value := readEnvFile(filepath.Join(dir, EnvFileName)), u.text
		held, set := os.LookupEnv(name)
		if held = strings.TrimSpace(held); !set {
			held = strings.TrimSpace(stored[name])
		}
		// The value alone in the environment is not in the file, so it is stored.
		if held != "" && held != value || set && held == "" || stored[name] != "" && strings.TrimSpace(stored[name]) != value {
			return old, fmt.Errorf("config not saved: %s has a key of %s that would be lost, and %s holds another one already: keep the right one of the two under that name and take the other out first",
				file, u.given, name)
		}
		if kept = name; stored[name] == "" {
			old.name, old.value = name, value
		}
	}
	if !reference && left != u.text {
		where := "this save stored no copy of it"
		if kept != "" {
			where = "it is " + kept + " in " + EnvFileName
		}
		old.notes = append(old.notes, fmt.Sprintf("The key%s that %s spelled out in %s is out of that file now: %s.", forService(u.given), searchKeyField, file, where))
	}
	return old, nil
}

// usersInEffect reports whether it is the key of the user's config that is sent.
func (u searchUse) usersInEffect() bool {
	return u.file == usersFile && u.text != "" && u.provider != "" && !u.neverSent()
}

func forService(given string) string {
	if given = strings.TrimSpace(given); given == "" {
		return ""
	}
	return " for " + given
}

// takeUsersSearch puts the user's search key in effect after the project's own
// was taken out, as a restart would. One that is spelled out is found by
// takeKeysForAddress.
func (c *ProjectConfig) takeUsersSearch() {
	if ref := c.searchUsers; ref.literal != "" && strings.TrimSpace(c.Web.Search.APIKey) == "" {
		f := c.searchKey()
		c.noteEnvRef(f, ref.literal, ref.resolved)
		*f.value = ref.resolved
	}
}

// referencedNames are the variables a text reads.
func referencedNames(text string) string {
	var names []string
	for _, m := range envRefPattern.FindAllStringSubmatch(text, -1) {
		names = append(names, m[1])
	}
	return strings.Join(names, ", ")
}

// searchOverruled refuses a change of the search service or its key that one of
// the person's own files would undo: the overlay is over the project's file,
// and the user's config shows where the project's file says nothing. The
// project's file would else get a key beside a service it is not for. disk is
// that file as it is.
func searchOverruled(was, next WebSearchConfig, disk, local, global map[string]any) error {
	service := searchChanged(was.Provider, next.Provider)
	if !service && was.APIKey == next.APIKey {
		return nil
	}
	refuse := func(name, step string) error {
		return fmt.Errorf("config not saved: %s.%s is set in %s, which wins over the project's file: %s", searchBlock, name, LocalOverlayName, step)
	}
	const orOut = "or take that line out and save again"
	over, to := blockMap(local, searchPath), strings.TrimSpace(next.Provider)
	_, names := over["provider"]
	_, holds := over["api_key"]
	switch {
	case names && searchChanged(searchProvider(local), to):
		return refuse("provider", "change it there, "+orOut)
	case holds && configLayers{local: local}.searchUse().text == "":
		return refuse("api_key", "it is empty there, so give the key there, "+orOut)
	case holds && !names && service && to != "":
		return refuse("api_key", fmt.Sprintf("if it is the key of %s, add `provider: %s` beside it there, %s", to, to, orOut))
	case holds:
		return refuse("api_key", "change it there, "+orOut)
	case names && searchChanged(searchProvider(disk), to):
		return refuse("provider", "put api_key for it beside it there, "+orOut)
	}
	under := func(name string) error {
		return fmt.Errorf("config not saved: %s.%s is set in %s, which is used where the project's file has none: change it there", searchBlock, name, usersFile)
	}
	if service && to == "" && searchProvider(global) != "" {
		return under("provider")
	}
	// A key of the project's own can be taken out. The overlay may name the
	// service of the user's; one of its own was refused above.
	if u := (configLayers{global: global, local: local}).searchUse(); !service && strings.TrimSpace(next.APIKey) == "" && u.text != "" &&
		(configLayers{project: disk}).searchUse().text == "" &&
		(u.text == "${"+SearchVariable(next.Provider)+"}" || !searchChanged(u.given, next.Provider)) {
		return under("api_key")
	}
	return nil
}

// SaveNotes is what the last save has to tell the person beside its success.
func (c *ProjectConfig) SaveNotes() []string { return slices.Clone(c.searchNotes) }

// anotherSearch reports whether a key given for one service would go to
// another, one the program does not know included. A key given for none may go
// to whichever is chosen in the settings.
func anotherSearch(given, now string) bool {
	return strings.TrimSpace(given) != "" && searchChanged(given, now)
}

// movedSearchKey refuses a change of the service that leaves the key of the one
// before in place.
func movedSearchKey(was, now WebSearchConfig) error {
	if strings.TrimSpace(now.APIKey) == "" || now.APIKey != was.APIKey || !anotherSearch(was.Provider, now.Provider) {
		return nil
	}
	if SearchAddress(was.Provider) == "" {
		// Not "give the one for": a person who mistyped the name has the right
		// key, and typed again it cannot be told from one left alone.
		return fmt.Errorf("%q is not a search service this program knows, so %s is not passed on to %q. Take the key out and save; then give the key for %q and save again",
			strings.TrimSpace(was.Provider), searchKeyField, strings.TrimSpace(now.Provider), strings.TrimSpace(now.Provider))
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
	if was == nil || strings.TrimSpace(*f.value) != "" || !searchChanged(was.search.Provider, c.Web.Search.Provider) {
		return
	}
	// A reference to a variable that is not set does not go along either.
	c.dropSearchRef()
	if f.newName == "" {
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

// noteUserSearchKey is noteUserKeys for the search key of one of the user's
// files.
func (c *ProjectConfig) noteUserSearchKey(l configLayers, local bool) {
	own := configLayers{global: l.global, local: l.local}
	if !local {
		own = configLayers{global: l.global}
	}
	u := own.searchUse()
	if u.text == "" || local != (u.layer == "local") {
		return
	}
	if local {
		c.localKeys = append(c.localKeys, searchKeyField)
	} else {
		u.given = cmp.Or(u.given, searchProvider(l.local))
	}
	if !strings.Contains(u.text, "${") {
		c.userKeys = append(c.userKeys, userKey{searchKeyField, u.text, searchHolder(u.given), SearchAddress(u.given)})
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
