package depfiles

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

var npmScopes = []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"}

// PackageJSON reads the libraries of a package.json, in the order of its
// lines. Of a name or a part that comes twice the last counts, as for npm. A
// lock file is an error: it is no list of what the project asks for. So is
// what npm would not read; the error quotes nothing of the file.
func PackageJSON(path string, src []byte) ([]Dep, error) {
	if len(src) > mostManifest {
		return nil, fmt.Errorf("%s: larger than %d MiB", path, mostManifest>>20)
	}
	r := manifest{src: bytes.TrimPrefix(src, bom), line: 1}
	r.dec = json.NewDecoder(bytes.NewReader(r.src))
	deps, err := r.read(path)
	if err != nil {
		return nil, fmt.Errorf("%s:%d: %w", path, r.lineNow(), err)
	}
	return deps, nil
}

var errNotJSON = errors.New("this is not the JSON of a package.json")

type manifest struct {
	src        []byte
	dec        *json.Decoder
	line, upTo int // how far the lines are counted
}

// lineNow is the line of what was read last.
func (m *manifest) lineNow() int {
	at := min(int(m.dec.InputOffset()), len(m.src))
	if at > m.upTo {
		m.line += bytes.Count(m.src[m.upTo:at], []byte("\n"))
		m.upTo = at
	}
	return m.line
}

func (m *manifest) delim(want json.Delim) error {
	if tok, err := m.dec.Token(); err != nil || tok != want {
		return errNotJSON
	}
	return nil
}

func (m *manifest) key() (string, error) {
	tok, err := m.dec.Token()
	key, ok := tok.(string)
	if err != nil || !ok {
		return "", errNotJSON
	}
	return key, nil
}

func (m *manifest) read(path string) ([]Dep, error) {
	if err := m.delim('{'); err != nil {
		return nil, err
	}
	parts := map[string][]Dep{}
	for m.dec.More() {
		key, err := m.key()
		if err != nil {
			return nil, err
		}
		if key == "lockfileVersion" {
			return nil, errors.New("this is a lock file, not a package.json")
		}
		if !slices.Contains(npmScopes, key) {
			var skipped json.RawMessage
			if m.dec.Decode(&skipped) != nil {
				return nil, errNotJSON
			}
			continue
		}
		if parts[key], err = m.part(path, key); err != nil {
			return nil, err
		}
	}
	if err := m.delim('}'); err != nil {
		return nil, err
	}
	if _, err := m.dec.Token(); err != io.EOF {
		return nil, errNotJSON
	}
	var deps []Dep
	for _, scope := range npmScopes {
		deps = append(deps, parts[scope]...)
	}
	slices.SortStableFunc(deps, func(a, b Dep) int { return a.Line - b.Line })
	return deps, nil
}

// part reads one list of names and versions.
func (m *manifest) part(path, scope string) ([]Dep, error) {
	tok, err := m.dec.Token()
	if err != nil {
		return nil, errNotJSON
	}
	if tok == nil {
		return nil, nil
	}
	if tok != json.Delim('{') {
		return nil, errors.New("a list of names and versions was expected")
	}
	var deps []Dep
	at := map[string]int{}
	for m.dec.More() {
		name, err := m.key()
		if err != nil {
			return nil, err
		}
		dep := Dep{Name: name, Scope: scope, File: path, Line: m.lineNow(), Direct: true}
		tok, err := m.dec.Token()
		if err != nil {
			return nil, errNotJSON
		}
		var ok bool
		if dep.Version, ok = tok.(string); !ok {
			return nil, errors.New("a version was expected")
		}
		if before, twice := at[name]; twice {
			deps[before].Name = "" // left out below
		}
		at[name] = len(deps)
		deps = append(deps, dep)
	}
	deps = slices.DeleteFunc(deps, func(d Dep) bool { return d.Name == "" })
	return deps, m.delim('}')
}
