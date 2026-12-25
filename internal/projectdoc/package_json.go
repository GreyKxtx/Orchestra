package projectdoc

import (
	"bytes"
	"encoding/json"
	"path"
	"strings"
)

// maxMembers is the most patterns of a workspace that are read.
const maxMembers = 1000

// packageJSON is what the build file says, field by field: one that is not what
// it should be is left out and hides none of the others.
type packageJSON struct {
	manager  string
	node     string            // the version of Node it asks for
	scripts  map[string]string // by name
	direct   []string          // the packages it names, in file order
	versions map[string]string // of them
	pin      string            // the package manager it asks for by version
	setup    string            // the fields that set a manager up
	members  []string          // the folders of the packages it has under it, as patterns
}

// Package is what a package.json says of running its scripts. The commands of
// the document's topic and the ones a check runs are both read from here.
type Package struct {
	// Manager is npm, pnpm, yarn or bun: by the lock file beside it or in the
	// nearest folder above.
	Manager string
	// ManagerPin is its "packageManager": a manager may load that version of
	// itself and hand over to it.
	ManagerPin string
	// ManagerSetup is the fields that set a manager up, as they stand: which
	// version of Node it loads, for one.
	ManagerSetup string
	Scripts      map[string]string
	Workspaces   bool // it is the top of a workspace
	members      []string
}

// Owns reports whether the workspace has the package in dir, a folder from its
// own, with slashes. As npm reads the patterns: the last one that fits counts,
// and one after a "!" takes out.
func (p Package) Owns(dir string) bool {
	owns := false
	for _, m := range p.members {
		pattern, out := strings.CutPrefix(m, "!")
		if fits(strings.Split(path.Clean(pattern), "/"), strings.Split(path.Clean(dir), "/")) {
			owns = !out
		}
	}
	return owns
}

// fits: a "**" stands for any number of folders. Runs of them are one, so the
// work is bounded by the two lengths.
func fits(pattern, dir []string) bool {
	reach := make([]bool, len(dir)+1) // the first i folders fit what was read of the pattern
	reach[0] = true
	for _, part := range pattern {
		next := make([]bool, len(dir)+1)
		for i, ok := range reach {
			switch {
			case part == "**":
				next[i] = ok || i > 0 && next[i-1]
			case ok && i < len(dir):
				next[i+1], _ = path.Match(part, dir[i])
			}
		}
		reach = next
	}
	return reach[len(dir)]
}

// Has reports a script with something in it that is not npm's placeholder.
func (p Package) Has(script string) bool { return packageJSON{scripts: p.Scripts}.has(script) }

// ReadPackage reads the package.json of a folder of the project, "." for its
// root.
func ReadPackage(root, dir string) (Package, bool) {
	p, ok := readPackageJSON(root, dir)
	if !ok {
		return Package{}, false
	}
	return Package{Manager: p.manager, ManagerPin: p.pin, ManagerSetup: p.setup, Scripts: p.scripts, Workspaces: len(p.members) > 0, members: p.members}, true
}

func readPackageJSON(root, dir string) (packageJSON, bool) {
	// By their exact names: a struct takes "Scripts" for "scripts" too, and
	// npm does not.
	var file map[string]json.RawMessage
	text, ok := readManifest(root, path.Join(dir, "package.json"))
	if !ok || json.Unmarshal([]byte(text), &file) != nil {
		return packageJSON{}, false
	}
	p := packageJSON{manager: "npm", versions: map[string]string{}}
	_, p.scripts = jsonStrings(file["scripts"])
	_, engines := jsonStrings(file["engines"])
	p.node = engines["node"]
	for _, raw := range []json.RawMessage{file["dependencies"], file["devDependencies"]} {
		names, versions := jsonStrings(raw)
		for _, name := range names {
			if _, seen := p.versions[name]; !seen {
				p.versions[name] = versions[name]
				p.direct = append(p.direct, name)
			}
		}
	}
	_ = json.Unmarshal(file["packageManager"], &p.pin)
	for _, name := range []string{"pnpm", "devEngines", "volta"} {
		if raw := file[name]; len(raw) > 0 {
			p.setup += name + ": " + string(raw) + "\n"
		}
	}
	p.members = membersOf(root, dir, file["workspaces"])
	if manager := managerOf(root, dir); manager != "" {
		p.manager = manager
	}
	return p, true
}

// membersOf reads the packages of a workspace, from both files that name them.
func membersOf(root, dir string, field json.RawMessage) []string {
	var members []string
	if json.Unmarshal(field, &members) != nil {
		members = nil
		var long map[string]json.RawMessage
		if json.Unmarshal(field, &long) == nil && json.Unmarshal(long["packages"], &members) != nil {
			members = nil
		}
	}
	if text, ok := readManifest(root, path.Join(dir, "pnpm-workspace.yaml")); ok {
		named := pnpmPackages(text)
		if len(named) == 0 {
			named = []string{"**"} // it takes all when none is named
		}
		members = append(members, named...)
	}
	return members[:min(len(members), maxMembers)]
}

// pnpmPackages reads the list "packages" of a pnpm-workspace.yaml, one a line
// or all in brackets.
func pnpmPackages(text string) []string {
	var named []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && (s[0] == '"' || s[0] == '\'') {
			s, _, _ = strings.Cut(s[1:], s[:1])
		} else {
			s, _, _ = strings.Cut(s, " #")
		}
		if s = strings.TrimSpace(s); s != "" {
			named = append(named, s)
		}
	}
	inside := false
	for line := range strings.SplitSeq(text, "\n") {
		item, isItem := strings.CutPrefix(strings.TrimSpace(line), "- ")
		switch rest, here := strings.CutPrefix(line, "packages:"); {
		case here:
			inside = true
			if list, ok := strings.CutPrefix(strings.TrimSpace(rest), "["); ok {
				list, _, _ = strings.Cut(list, "]")
				for s := range strings.SplitSeq(list, ",") {
					add(s)
				}
			}
		case inside && isItem:
			add(item)
		case line != "" && line[0] != ' ' && line[0] != '#':
			inside = false
		}
	}
	return named
}

// managerOf goes by the nearest lock file, from the folder up to the root: a
// package of a workspace has its lock file at the top.
func managerOf(root, dir string) string {
	for dir = path.Clean(dir); ; dir = path.Dir(dir) {
		for _, lock := range [][2]string{
			{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"}, {"package-lock.json", "npm"},
		} {
			if isFile(root, path.Join(dir, lock[0])) {
				return lock[1]
			}
		}
		if dir == "." || dir == "/" || strings.HasPrefix(dir, "..") {
			return ""
		}
	}
}

// jsonStrings are the fields of an object that hold a string, and their names
// in the order of the file, which a map forgets. Anything else gives none.
func jsonStrings(raw json.RawMessage) (names []string, values map[string]string) {
	values = map[string]string{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return nil, values
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			break
		}
		var value any
		if err := dec.Decode(&value); err != nil {
			break
		}
		name, _ := key.(string)
		if s, ok := value.(string); ok {
			if _, seen := values[name]; !seen {
				names = append(names, name)
			}
			values[name] = s
		}
	}
	return names, values
}

// has reports a script with something in it. What `npm init` writes for "test"
// only fails.
func (p packageJSON) has(script string) bool {
	body := p.scripts[script]
	return strings.TrimSpace(body) != "" && !strings.Contains(body, "no test specified")
}
