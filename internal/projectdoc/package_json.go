package projectdoc

import (
	"bytes"
	"encoding/json"
	"path"
	"strings"
)

// packageJSON is what the build file says, field by field: one that is not what
// it should be is left out and hides none of the others.
type packageJSON struct {
	manager  string
	node     string            // the version of Node it asks for
	scripts  map[string]string // by name
	direct   []string          // the packages it names, in file order
	versions map[string]string // of them
	pin      string            // the package manager it asks for by version
	members  bool              // it has packages of its own in folders under it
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
	Scripts    map[string]string
	Workspaces bool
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
	return Package{Manager: p.manager, ManagerPin: p.pin, Scripts: p.scripts, Workspaces: p.members}, true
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
	p.members = len(file["workspaces"]) > 0 || isFile(root, path.Join(dir, "pnpm-workspace.yaml"))
	if manager := managerOf(root, dir); manager != "" {
		p.manager = manager
	}
	return p, true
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
