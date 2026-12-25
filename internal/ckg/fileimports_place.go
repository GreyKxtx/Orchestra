package ckg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// placer is an importResolver that also knows where a module of the project
// that does not exist yet would be.
type placer struct {
	importResolver
	ignores    *ignoreRules
	mods       *goModules
	moduleDirs map[string][]string // Go module path → directories
	walked     bool                // for go.mod files
	goTexts    map[string][]byte   // the go.mod and go.work files among the texts
	modules    map[string]string   // the modules of those go.mod files, by directory as goModules has it
	brokenMods []string            // those that do not even tell their module
	goViews    map[goViewKey]*goView
	goDirs     map[string]bool   // directories with a Go file
	pyDirs     map[string]bool   // directories with a Python file below them
	pending    map[string][]byte // other settings among the texts, unlike the disk's
	tsTrouble  map[string]string // see tsconfigTrouble, by directory
}

// place is resolve that also gives an import that leads to nothing the place it
// is meant for, and tells the project's own from a library more carefully.
// False: not an import of code.
func (r *placer) place(ctx context.Context, l *ImportLink) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	switch l.Language {
	case "go":
		r.resolve(l)
		return true, r.placeGo(ctx, l)
	case "python":
		r.resolve(l)
		if l.State != ImportLinked {
			r.placePython(l)
		}
		return true, nil
	}
	if onlyRunningTells(l.Raw) { // the call itself, and no path: it has no place
		l.State = ImportUnresolved
		return true, nil
	}
	raw, _, _ := strings.Cut(l.Raw, "?")
	if isAsset(raw) {
		return false, nil
	}
	if !relativeImport(raw) {
		if strings.HasPrefix(raw, "node:") {
			l.State = ImportExternal
			return true, nil
		}
		if file := r.settingsPending(l.File, raw); file != "" {
			l.State, l.Settings = ImportSettingsPending, file
			return true, nil
		}
		if err := r.loadPackages(ctx); err != nil {
			return false, err
		}
	}
	r.resolve(l)
	if l.State != ImportLinked {
		r.placeScript(l, raw)
	}
	return true, nil
}

// meant sets an import that leads to nothing yet. What is outside the project
// is not the project's.
func meant(l *ImportLink, state ImportState, at string) {
	if at == "" || !filepath.IsLocal(filepath.FromSlash(at)) {
		l.State = ImportExternal
		return
	}
	l.State, l.Target = state, at
}

// ---- Python ----

// placePython is about an import that leads to no file. A folder without
// __init__.py is a package too, but an installed one of its name comes first:
// two parts of a name that are folders here are taken for this project's, one
// alone decides nothing.
func (r *placer) placePython(l *ImportLink) {
	module := strings.TrimLeft(l.Raw, ".")
	below := strings.ReplaceAll(module, ".", "/")
	named := func(at string) string {
		// Such a folder has nothing but modules to give.
		if l.Name != "" && r.pythonDirs()[at] && !r.files[path.Join(at, "__init__.py")] {
			return path.Join(at, l.Name)
		}
		return at
	}
	if dots := len(l.Raw) - len(module); dots > 0 {
		at := path.Join(path.Dir(l.File), strings.Repeat("../", dots-1), below)
		meant(l, ImportUnresolved, named(at))
		return
	}
	parts := strings.Split(below, "/")
	dirs := []string{path.Dir(l.File)}
	for d := dirs[0]; d != "."; {
		d = path.Dir(d)
		dirs = append(dirs, d)
	}
	best, base := 0, ""
	for _, d := range append(dirs, "src", "lib") {
		if r.files[path.Join(d, parts[0], "__init__.py")] {
			meant(l, ImportUnresolved, named(path.Join(d, below)))
			return
		}
		n := 0
		for n < len(parts) && r.pythonDirs()[path.Join(d, path.Join(parts[:n+1]...))] {
			n++
		}
		if n > best {
			best, base = n, d
		}
	}
	switch at := named(path.Join(base, below)); best {
	case 0:
	case 1:
		meant(l, ImportUndecided, at)
	default:
		meant(l, ImportUnresolved, at)
	}
}

func (r *placer) pythonDirs() map[string]bool {
	if r.pyDirs == nil {
		r.pyDirs = map[string]bool{}
		for f := range r.files {
			if LanguageFromExt(path.Ext(f)) != "python" {
				continue
			}
			for d := path.Dir(f); !r.pyDirs[d]; d = path.Dir(d) {
				r.pyDirs[d] = true
			}
		}
	}
	return r.pyDirs
}

// ---- JavaScript and TypeScript ----

func relativeImport(raw string) bool {
	return raw == "." || raw == ".." || strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../")
}

// placeScript is about an import that leads to no file.
func (r *placer) placeScript(l *ImportLink, raw string) {
	if relativeImport(raw) {
		meant(l, ImportUnresolved, path.Join(path.Dir(l.File), raw))
		return
	}
	cfg := r.tsconfigFor(path.Dir(l.File))
	if l.State == ImportUnresolved {
		if cfg != nil {
			at := cfg.match(raw)
			slices.Sort(at)
			switch at = slices.Compact(at); len(at) {
			case 0:
			case 1:
				meant(l, ImportUnresolved, at[0])
				return
			default:
				l.State = ImportUndecided // which of them, nobody has said yet
				return
			}
		}
		if name, sub := packageName(raw); r.packages[name] != nil {
			meant(l, ImportUnresolved, path.Join(r.packages[name].dir, sub))
		}
		return
	}
	// Under baseUrl any bare name may be a file: the one of a package the
	// project says it uses is that package's, and a folder of the first part's
	// name there makes it the project's.
	name, _ := packageName(raw)
	if cfg == nil || !cfg.hasBase || strings.Contains(raw, ":") || r.depends(l.File, name) {
		return
	}
	state := ImportUndecided
	if first, _, deeper := strings.Cut(raw, "/"); deeper && r.dirs[path.Join(cfg.base, first)] {
		state = ImportUnresolved
	}
	meant(l, state, path.Join(cfg.base, raw))
}

// depends says that a package.json at or above the file names the package among
// what it needs, as the texts have it or else the disk.
func (r *placer) depends(file, name string) bool {
	for d := path.Dir(file); ; d = path.Dir(d) {
		p := path.Join(d, "package.json")
		data, ok := r.pending[p]
		if !ok {
			data, ok = r.read(p)
		}
		var doc struct {
			A map[string]any `json:"dependencies"`
			B map[string]any `json:"devDependencies"`
			C map[string]any `json:"peerDependencies"`
			D map[string]any `json:"optionalDependencies"`
		}
		if ok && json.Unmarshal(data, &doc) == nil {
			for _, needs := range []map[string]any{doc.A, doc.B, doc.C, doc.D} {
				if _, ok := needs[name]; ok {
					return true
				}
			}
		}
		if d == "." {
			return false
		}
	}
}

// loadPackages is npmPackages that ends with ctx: it asks for the package of
// one folder at a time.
func (r *placer) loadPackages(ctx context.Context) error {
	if r.packages != nil {
		return nil
	}
	found := map[string]*npmPackage{}
	for dir := range r.dirs {
		if err := ctx.Err(); err != nil {
			return err
		}
		one := importResolver{root: r.root, dirs: map[string]bool{dir: true}}
		for name, p := range one.npmPackages() {
			// As there: the one nearer the root is meant.
			if had := found[name]; had == nil || len(p.dir) < len(had.dir) || len(p.dir) == len(had.dir) && p.dir < had.dir {
				found[name] = p
			}
		}
	}
	r.packages = found
	return nil
}

// settingsPending is the settings file that keeps from telling where a name
// leads: the texts have another version of it than the disk, or it is broken or
// missing. "" when there is none.
func (r *placer) settingsPending(file, raw string) string {
	has := func(p string) bool { _, ok := r.pending[p]; return ok }
	if strings.HasPrefix(raw, "#") && len(r.pending) > 0 {
		for d := path.Dir(file); ; d = path.Dir(d) {
			p := path.Join(d, "package.json")
			if has(p) {
				return p
			}
			if _, there := r.read(p); d == "." || there {
				break
			}
		}
	}
	name, _ := packageName(raw)
	for _, p := range slices.Sorted(maps.Keys(r.pending)) {
		if name == "" || path.Base(p) != "package.json" {
			continue
		}
		now, err := nameOfPackage(r.pending[p])
		if err != nil || now == name {
			return p
		}
		if old, ok := r.read(p); ok {
			if had, _ := nameOfPackage(old); had == name {
				return p
			}
		}
	}
	dir := path.Dir(file)
	trouble, known := r.tsTrouble[dir]
	if !known {
		trouble = r.nearestTrouble(dir)
		if r.tsTrouble == nil {
			r.tsTrouble = map[string]string{}
		}
		r.tsTrouble[dir] = trouble
	}
	return trouble
}

// nearestTrouble is tsconfigTrouble of the settings that rule in dir, which are
// the nearest, as in tsconfigFor.
func (r *placer) nearestTrouble(dir string) string {
	for d := dir; ; d = path.Dir(d) {
		for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
			p := path.Join(d, name)
			if _, ok := r.pending[p]; ok {
				return p
			}
			if _, there := r.read(p); there {
				return r.tsconfigTrouble(p, 0)
			}
		}
		if d == "." {
			return ""
		}
	}
}

func nameOfPackage(text []byte) (string, error) {
	var doc struct {
		Name string `json:"name"`
	}
	err := json.Unmarshal(text, &doc)
	if e := (*json.UnmarshalTypeError)(nil); errors.As(err, &e) {
		err = nil // it is there and has no name
	}
	return doc.Name, err
}

// tsconfigTrouble is this file or one it builds on that is pending, missing or
// that readTsconfig cannot read; "" when all is well. It follows "extends" as
// readTsconfig does.
func (r *placer) tsconfigTrouble(file string, depth int) string {
	if _, ok := r.pending[file]; ok {
		return file
	}
	data, ok := r.read(file)
	if !ok {
		return file
	}
	data = plainJSON(data)
	if len(bytes.TrimSpace(data)) == 0 {
		return "" // it says nothing, and that is allowed
	}
	var doc struct {
		Extends         any `json:"extends"`
		CompilerOptions struct {
			BaseURL *string             `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	if json.Unmarshal(data, &doc) != nil {
		return file
	}
	if depth >= 8 || doc.CompilerOptions.BaseURL != nil && doc.CompilerOptions.Paths != nil {
		return "" // what it builds on has no word in it
	}
	for _, e := range stringsIn(doc.Extends, nil) {
		if !strings.HasPrefix(e, ".") {
			continue
		}
		from := path.Join(path.Dir(file), e)
		if path.Ext(from) != ".json" {
			from += ".json"
		}
		if trouble := r.tsconfigTrouble(from, depth+1); trouble != "" {
			return trouble
		}
	}
	return ""
}
