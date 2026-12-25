package ckg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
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
	moduleDirs map[string]string          // Go module path → directory
	walked     bool                       // for go.mod files
	newModules bool                       // a go.mod is among the texts
	required   map[string]map[string]bool // see requiredBy, by the file's directory
	pyDirs     map[string]bool            // directories with a Python file below them
	pending    map[string][]byte          // settings among the texts, unlike the disk's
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
	raw, _, _ := strings.Cut(l.Raw, "?")
	if isAsset(raw) {
		return false, nil
	}
	if !relativeImport(raw) {
		if strings.HasPrefix(raw, "node:") {
			l.State = ImportExternal
			return true, nil
		}
		if r.settingsPending(l.File, raw) {
			l.State = ImportSettingsPending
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

// ---- Go ----

func (r *placer) addModule(module, dir string) {
	r.goModules[module], r.moduleDirs[module] = true, path.Join(".", dir)
}

// readModules finds the directory of each Go module from one file of it: the
// package's name is the module's and the way from it to the file's directory.
func (r *placer) readModules(ctx context.Context, s *Store) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT module_path, package_fqn, MIN(path) FROM files
		WHERE language = 'go' AND module_path <> '' AND package_fqn <> '' GROUP BY module_path`)
	if err != nil {
		return fmt.Errorf("modules: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var module, pkg, file string
		if err := rows.Scan(&module, &pkg, &file); err != nil {
			return fmt.Errorf("modules: %w", err)
		}
		below := strings.TrimPrefix(strings.TrimPrefix(pkg, module), "/")
		if dir, ok := strings.CutSuffix("/"+parentDir(file), "/"+below); ok || below == "" {
			r.addModule(module, strings.TrimPrefix(dir, "/"))
		}
	}
	return rows.Err()
}

func (r *placer) placeGo(ctx context.Context, l *ImportLink) error {
	if first, _, _ := strings.Cut(l.Raw, "/"); l.State == ImportLinked || goStandard[first] {
		return nil
	}
	required := r.requiredBy(l.File)
	if r.placeInModule(l) {
		return nil
	}
	// What go.mod requires and nothing here stands for is fetched. For the
	// rest, a module without a Go file is told by its go.mod alone.
	for m := l.Raw; m != "." && m != "/" && !r.newModules; m = path.Dir(m) {
		if required[m] {
			return nil
		}
	}
	if err := r.walkModules(ctx); err != nil {
		return err
	}
	r.placeInModule(l)
	return nil
}

func (r *placer) placeInModule(l *ImportLink) bool {
	for m := l.Raw; m != "." && m != "/"; m = path.Dir(m) {
		if dir, ok := r.moduleDirs[m]; ok {
			meant(l, ImportUnresolved, path.Join(dir, strings.TrimPrefix(l.Raw, m)))
			return true
		}
	}
	return false
}

// requiredBy are the modules the file's go.mod requires. The folders that it
// or a go.work of the project puts in the place of a module are entered among
// the project's modules.
func (r *placer) requiredBy(file string) map[string]bool {
	dir := path.Dir(file)
	if known, ok := r.required[dir]; ok {
		return known
	}
	required := map[string]bool{}
	hasMod := false
	for d := dir; ; d = path.Dir(d) {
		for _, name := range []string{"go.mod", "go.work"} {
			data, ok := r.read(path.Join(d, name))
			if !ok || name == "go.mod" && hasMod {
				continue
			}
			hasMod = hasMod || name == "go.mod"
			for line := range strings.Lines(string(data)) {
				r.goModLine(d, line, required)
			}
		}
		if d == "." {
			break
		}
	}
	if r.required == nil {
		r.required = map[string]map[string]bool{}
	}
	r.required[dir] = required
	return required
}

// goModLine takes one line of a go.mod or go.work in dir, inside a block or not.
func (r *placer) goModLine(dir, line string, required map[string]bool) {
	line, _, _ = strings.Cut(line, "//")
	words := strings.Fields(line)
	if len(words) > 1 && (words[0] == "require" || words[0] == "replace" || words[0] == "use") {
		words = words[1:]
	}
	for i := range words {
		words[i] = strings.Trim(words[i], "\"`")
	}
	here := func(w string) bool { return w == "." || strings.HasPrefix(w, "./") || strings.HasPrefix(w, "../") }
	switch arrow := slices.Index(words, "=>"); {
	case arrow > 0 && arrow+1 < len(words):
		if to := path.Join(dir, words[arrow+1]); here(words[arrow+1]) && filepath.IsLocal(filepath.FromSlash(to)) {
			r.addModule(words[0], to)
		}
	case len(words) == 1 && here(words[0]):
		if data, ok := r.read(path.Join(dir, words[0], "go.mod")); ok {
			if module, err := parseModuleDirective(bytes.NewReader(data)); err == nil && module != "" {
				r.addModule(module, path.Join(dir, words[0]))
			}
		}
	case len(words) == 2 && strings.HasPrefix(words[1], "v"):
		required[words[0]] = true
	}
}

// goStandard are the first parts of the standard library's names; "C" is cgo.
// One that is missing here costs a walk and nothing else.
var goStandard = func() map[string]bool {
	m := map[string]bool{}
	for _, name := range strings.Fields(`C archive bufio bytes cmp compress container context crypto database debug embed
		encoding errors expvar flag fmt go hash html image index io iter log maps math mime net os path plugin reflect
		regexp runtime slices sort strconv strings structs sync syscall testing text time unicode unique unsafe weak`) {
		m[name] = true
	}
	return m
}()

// walkModules looks for the project's go.mod files, once, where the graph looks
// for code.
func (r *placer) walkModules(ctx context.Context) error {
	if r.walked {
		return nil
	}
	for queue := []string{""}; len(queue) > 0; queue = queue[1:] {
		if err := ctx.Err(); err != nil {
			return err
		}
		dir := queue[0]
		entries, err := os.ReadDir(filepath.Join(r.root, filepath.FromSlash(dir)))
		if err != nil {
			if dir == "" {
				return err
			}
			continue
		}
		r.ignores.listed(dir, entries)
		for _, e := range entries {
			rel := path.Join(dir, e.Name())
			if e.IsDir() {
				if !r.ignores.ignored(rel, true) {
					queue = append(queue, rel)
				}
			} else if e.Name() == "go.mod" && e.Type().IsRegular() {
				if data, ok := r.read(rel); ok {
					if module, err := parseModuleDirective(bytes.NewReader(data)); err == nil && module != "" && !r.goModules[module] {
						r.addModule(module, dir)
					}
				}
			}
		}
	}
	r.walked = true
	return nil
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
			if at := cfg.match(raw); len(at) > 0 {
				meant(l, ImportUnresolved, at[0])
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

// settingsPending says that where a name leads depends on settings the texts
// have another version of than the disk.
func (r *placer) settingsPending(file, raw string) bool {
	if len(r.pending) == 0 {
		return false
	}
	has := func(p string) bool { _, ok := r.pending[p]; return ok }
	there := func(p string) bool { _, ok := r.read(p); return ok }
	if strings.HasPrefix(raw, "#") {
		for d := path.Dir(file); ; d = path.Dir(d) {
			p := path.Join(d, "package.json")
			if has(p) {
				return true
			}
			if d == "." || there(p) {
				break
			}
		}
	}
	name, _ := packageName(raw)
	for p, text := range r.pending {
		if name == "" || path.Base(p) != "package.json" {
			continue
		}
		now, err := nameOfPackage(text)
		if err != nil || now == name {
			return true
		}
		if old, ok := r.read(p); ok {
			if had, _ := nameOfPackage(old); had == name {
				return true
			}
		}
	}
	// The nearest of these rules, as in tsconfigFor.
	for d := path.Dir(file); ; d = path.Dir(d) {
		for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
			p := path.Join(d, name)
			if has(p) {
				return true
			}
			if there(p) {
				return r.extendsPending(p, 0)
			}
		}
		if d == "." {
			return false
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

// extendsPending says that a tsconfig builds on one of the pending files. It
// follows "extends" as readTsconfig does.
func (r *placer) extendsPending(file string, depth int) bool {
	data, ok := r.read(file)
	if !ok || depth >= 8 {
		return false
	}
	var doc struct {
		Extends any `json:"extends"`
	}
	if json.Unmarshal(plainJSON(data), &doc) != nil {
		return false
	}
	for _, e := range stringsIn(doc.Extends, nil) {
		if !strings.HasPrefix(e, ".") {
			continue
		}
		from := path.Join(path.Dir(file), e)
		if path.Ext(from) != ".json" {
			from += ".json"
		}
		if _, ok := r.pending[from]; ok || r.extendsPending(from, depth+1) {
			return true
		}
	}
	return false
}
