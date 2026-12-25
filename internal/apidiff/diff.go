package apidiff

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Removed gives the names of then that are not in now, by kind and name, each
// once. Of a type that is gone as a whole only the type is told, where it is a
// name itself. Whatever may still be there is left out: see the package.
func Removed(then, now Surface) []Name {
	out, _ := removed(then, now)
	return out
}

// mostCompare is the work of one comparison; what is left then is not told.
const mostCompare = 5_000_000

type comparison struct {
	then, now Surface
	names     []Name          // of then, sorted
	was, is   map[string]bool // the names
	files     map[string][]string
	left      int
	gaps      map[string][]Gap // of now by family
	newRoutes map[string]bool  // "verb path" of routes that are new
	newEnds   map[string]bool  // the same without their first parts
	gone      map[string]bool
	renamed   map[string]bool // Go types: they have another name now
	typesWith map[string][]string
	fieldsOf  map[string]map[string]bool
}

func removed(then, now Surface) ([]Name, int) {
	c := comparison{then: then, now: now, names: sorted(slices.Clone(then.Names)), was: map[string]bool{}, is: map[string]bool{}, files: map[string][]string{},
		left: mostCompare, gaps: map[string][]Gap{}, newRoutes: map[string]bool{}, newEnds: map[string]bool{}, gone: map[string]bool{},
		renamed: map[string]bool{}, typesWith: map[string][]string{}, fieldsOf: map[string]map[string]bool{}}
	for _, n := range c.names {
		k := key(n.Kind, n.Name)
		c.was[k] = true
		c.files[k] = append(c.files[k], n.File)
	}
	for _, n := range now.Names {
		c.is[key(n.Kind, n.Name)] = true
	}
	for _, g := range now.Unread {
		c.gaps[g.family] = append(c.gaps[g.family], g)
	}
	c.index()
	var out []Name
	for i, n := range c.names {
		if i > 0 && c.names[i-1].Kind == n.Kind && c.names[i-1].Name == n.Name || !c.isGone(n) {
			continue
		}
		c.gone[key(n.Kind, n.Name)] = true
		if !c.aboveIsGone(n) {
			out = append(out, n)
		}
	}
	return out, mostCompare - c.left
}

func (c *comparison) spend(n int) bool {
	c.left -= n
	return c.left > 0
}

func pathOf(route string) (verb, path string) {
	if strings.HasPrefix(route, "/") {
		return "", route
	}
	verb, path, _ = strings.Cut(route, " ")
	return verb, path
}

const mostParts = 30 // of a path that is looked at for a group

// ends are what stays of a path without its first parts.
func ends(path string) (out []string) {
	for range mostParts {
		at := strings.IndexByte(path[min(1, len(path)):], '/')
		if at < 0 {
			break
		}
		if path = path[at+1:]; len(path) > 1 {
			out = append(out, path)
		}
	}
	return out
}

func (c *comparison) index() {
	for _, n := range c.now.Names {
		k := key(n.Kind, n.Name)
		switch {
		case !c.spend(1):
			return
		case n.Kind == Route && !c.was[k]:
			verb, path := pathOf(n.Name)
			c.newRoutes[verb+" "+path] = true
			for _, end := range ends(path) {
				c.newEnds[verb+" "+end] = true
			}
		case n.Kind == JSON:
			// The fields of types that are new, to know one under another name.
			t, field, _ := strings.Cut(n.Name, ".")
			if c.then.types[key(JSON, t)] {
				continue
			}
			if c.fieldsOf[t] == nil {
				c.fieldsOf[t] = map[string]bool{}
			}
			if !c.fieldsOf[t][field] {
				c.fieldsOf[t][field] = true
				c.typesWith[field] = append(c.typesWith[field], t)
			}
		}
	}
}

func (c *comparison) isGone(n Name) bool {
	k := key(n.Kind, n.Name)
	if !c.spend(1) || c.is[k] || c.now.quiet[k] || c.unread(n) {
		return false
	}
	switch n.Kind {
	case Method:
		return !c.now.loose[n.Name] // a constant may stand for it
	case Route:
		return !c.otherRoute(n.Name)
	case JSON:
		if c.otherType(n.Name) {
			return false
		}
	}
	return !c.elsewhere(n.Kind, n.Name) && c.left > 0
}

// unread reports that a file which could not be read may have the name.
func (c *comparison) unread(n Name) bool {
	words := aWord.FindAllString(n.Name, -1)
	for _, family := range families[n.Kind] {
		for _, g := range c.gaps[family] {
			if !c.spend(1+len(words)) || g.words == nil || slices.Contains(c.files[key(n.Kind, n.Name)], g.File) ||
				!slices.ContainsFunc(words, func(w string) bool { return !g.words[w] }) {
				return true
			}
		}
	}
	return false
}

func (c *comparison) otherRoute(name string) bool {
	verb, path := pathOf(name)
	same := []string{verb, ""} // "" answers to every verb
	if verb == "" {
		same = append(same, slices.Sorted(maps.Keys(verbNames))...)
	} else if c.is[key(Route, path)] {
		return true
	}
	parts := ends(path)
	for _, v := range same {
		if c.newRoutes[v+" "+path] || c.newEnds[v+" "+path] ||
			slices.ContainsFunc(parts, func(end string) bool { return c.newRoutes[v+" "+end] }) {
			return true
		}
	}
	return slices.ContainsFunc(append(parts, path), func(end string) bool { return c.now.loose[end] && !c.then.loose[end] })
}

// otherType reports that the type of a field has another name now: a new one
// has all its fields. The name of a Go type is not on the wire.
func (c *comparison) otherType(name string) bool {
	t, field, _ := strings.Cut(name, ".")
	if c.now.types[key(JSON, t)] {
		return false
	}
	if known, ok := c.renamed[t]; ok {
		return known
	}
	// The names are sorted: those of one type stand together.
	at, _ := slices.BinarySearchFunc(c.names, Name{Kind: JSON, Name: t + "."}, func(n, want Name) int {
		if n.Kind != want.Kind {
			return strings.Compare(n.Kind, want.Kind)
		}
		return strings.Compare(n.Name, want.Name)
	})
	var fields []string
	few := c.typesWith[field]
	for _, n := range c.names[at:] {
		rest, ok := strings.CutPrefix(n.Name, t+".")
		if !ok || n.Kind != JSON || !c.spend(1) {
			break
		}
		fields = append(fields, rest)
		if all := c.typesWith[rest]; len(all) < len(few) {
			few = all
		}
	}
	found := slices.ContainsFunc(few[:min(len(few), 200)], func(other string) bool {
		return !slices.ContainsFunc(fields, func(f string) bool { return !c.spend(1) || !c.fieldsOf[other][f] })
	})
	c.renamed[t] = found
	return found
}

// elsewhere follows what a type is made of now.
func (c *comparison) elsewhere(kind, name string) bool {
	seen := map[string]bool{name: true}
	for next := []string{name}; len(next) > 0; {
		name := next[len(next)-1]
		next = next[:len(next)-1]
		if len(name) > 2*longName {
			return true // it is not known
		}
		for at := len(name); at > 0; at = max(strings.LastIndexByte(name[:at], '.'), strings.LastIndex(name[:at], " ?")) {
			if !c.spend(1 + len(name)/16) {
				return true
			}
			prefix, rest := name[:at], name[at:]
			for _, to := range c.now.links[key(kind, prefix)] {
				if !c.spend(1) {
					return true
				}
				if !c.now.types[key(kind, to)] {
					// It is not here. It was not before either when the link is an old one.
					if !slices.Contains(c.then.links[key(kind, prefix)], to) {
						return true
					}
					continue
				}
				if rest == "" {
					continue
				}
				other := to + rest
				if k := key(kind, other); c.is[k] || c.now.quiet[k] || c.now.hidden[k] {
					return true
				}
				if !seen[other] {
					seen[other] = true
					next = append(next, other)
				}
			}
		}
	}
	return false
}

// aboveIsGone reports that the type or the call a name belongs to is gone.
func (c *comparison) aboveIsGone(n Name) bool {
	if n.Kind == Method || n.Kind == Route {
		return false
	}
	if n.Kind == OpenAPI && strings.Contains(n.Name, " /") {
		route, _, ok := strings.Cut(n.Name, " ?")
		return ok && c.gone[key(n.Kind, route)]
	}
	for at := strings.LastIndexByte(n.Name, '.'); at > 0; at = strings.LastIndexByte(n.Name[:at], '.') {
		if c.gone[key(n.Kind, n.Name[:at])] {
			return true
		}
	}
	return false
}

// VersionRaised reports that a number of the contract is greater than it was,
// or that it cannot be told that none is: a file that may hold one was not
// read. A number that is new where there was none counts as raised.
func VersionRaised(then, now Surface) bool {
	if len(then.Versions) == 0 && len(now.Versions) > 0 {
		return true
	}
	byName := map[string][]string{} // the numbers of now, whatever their folder
	for k, v := range now.Versions {
		byName[baseOf(k)] = append(byName[baseOf(k)], v)
	}
	for k, had := range then.Versions {
		if has, ok := now.Versions[k]; ok {
			if compare(had, has) < 0 {
				return true
			}
			continue
		}
		if len(now.Unread) > 0 || slices.ContainsFunc(byName[baseOf(k)], func(v string) bool { return compare(had, v) < 0 }) {
			return true
		}
	}
	return false
}

// baseOf is the name of a number without its folder or title.
func baseOf(key string) string {
	if strings.HasPrefix(key, "info.version") {
		return "info.version"
	}
	if strings.HasPrefix(key, "schema ") {
		return key
	}
	return key[strings.LastIndexByte(key, ' ')+1:]
}

var digits = regexp.MustCompile(`\d+`)

// compare compares two versions by the numbers in them. Texts that differ in
// something else count as going up: which of them is the later is not known.
func compare(a, b string) int {
	if a == b {
		return 0
	}
	x, y := digits.FindAllString(a, -1), digits.FindAllString(b, -1)
	for i := range min(len(x), len(y)) {
		m, n := strings.TrimLeft(x[i], "0"), strings.TrimLeft(y[i], "0")
		if len(m) != len(n) {
			return len(m) - len(n)
		}
		if m != n {
			return strings.Compare(m, n)
		}
	}
	if len(x) != len(y) {
		return len(x) - len(y)
	}
	return -1
}
