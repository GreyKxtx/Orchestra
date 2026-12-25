package projectdoc

import (
	"bytes"
	"encoding/json"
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
}

func readPackageJSON(root string) (packageJSON, bool) {
	var file struct {
		Scripts, Engines, Dependencies, DevDependencies json.RawMessage
	}
	text, ok := readManifest(root, "package.json")
	if !ok || json.Unmarshal([]byte(text), &file) != nil {
		return packageJSON{}, false
	}
	p := packageJSON{manager: "npm", versions: map[string]string{}}
	_, p.scripts = jsonStrings(file.Scripts)
	_, engines := jsonStrings(file.Engines)
	p.node = engines["node"]
	for _, raw := range []json.RawMessage{file.Dependencies, file.DevDependencies} {
		names, versions := jsonStrings(raw)
		for _, name := range names {
			if _, seen := p.versions[name]; !seen {
				p.versions[name] = versions[name]
				p.direct = append(p.direct, name)
			}
		}
	}
	for _, lock := range [][2]string{
		{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"},
	} {
		if isFile(root, lock[0]) {
			p.manager = lock[1]
			break
		}
	}
	return p, true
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
