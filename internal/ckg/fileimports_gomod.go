package ckg

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// goSettings is what a go.mod or a go.work says about where modules are.
type goSettings struct {
	module   string
	required []string
	replaced map[string]string // module → what stands for it: a folder as written, or another module
	uses     []string          // folders, as written
}

// goVerbs are the lines a go.mod or go.work is made of, with the fewest and the
// most words that follow; -1 is any number.
var goVerbs = map[string][2]int{
	"module": {1, 1}, "go": {1, 1}, "toolchain": {1, 1}, "godebug": {1, -1}, "require": {2, 2}, "exclude": {2, 2},
	"replace": {3, 5}, "retract": {1, -1}, "tool": {1, 1}, "ignore": {1, 1}, "use": {1, 1},
}

// parseGoSettings reads a go.mod or go.work. false: it has something that does
// not belong there, and Go would not read it either; what was understood is
// returned all the same.
func parseGoSettings(text []byte) (goSettings, bool) {
	s := goSettings{replaced: map[string]string{}}
	ok, block := true, ""
	for line := range strings.Lines(strings.TrimPrefix(string(text), "\ufeff")) {
		line, _, _ = strings.Cut(line, "//")
		if head, opens := strings.CutSuffix(strings.TrimSpace(line), "("); opens {
			line = head + " ("
		}
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		verb := block
		switch {
		case block != "" && len(words) == 1 && words[0] == ")":
			block = ""
			continue
		case block == "":
			verb, words = words[0], words[1:]
		}
		count, known := goVerbs[verb]
		if known && block == "" && len(words) == 1 && words[0] == "(" {
			block = verb
			continue
		}
		if !known || len(words) < count[0] || count[1] >= 0 && len(words) > count[1] {
			ok = false
			continue
		}
		for i := range words {
			words[i] = strings.Trim(words[i], "\"`")
		}
		switch verb {
		case "module":
			s.module = words[0]
		case "require":
			s.required = append(s.required, words[0])
		case "use":
			s.uses = append(s.uses, words[0])
		case "replace":
			arrow := slices.Index(words, "=>")
			if arrow < 1 || arrow > 2 || arrow+1 >= len(words) || len(words) > arrow+3 {
				ok = false
				continue
			}
			s.replaced[words[0]] = words[arrow+1]
		}
	}
	return s, ok && block == ""
}

// goView is where modules are for the files of one folder.
type goView struct {
	own, ownDir string // the module they are part of
	required    map[string]bool
	// placed is the folder that go.mod or go.work puts in the place of a module;
	// "" when that is somewhere outside the project.
	placed map[string]string
	broken string // the settings file that cannot be read, if one of them
}

// goText is a go.mod or go.work as the texts have it, or else the disk. One
// without a word is as good as none: so a text says that the file is gone.
func (r *placer) goText(rel string, texts bool) ([]byte, bool) {
	if text, held := r.goTexts[rel]; held && texts {
		return text, len(strings.TrimSpace(string(text))) > 0
	}
	return r.read(rel)
}

func (r *placer) goViewOf(dir string, texts bool) *goView {
	key := goViewKey{dir, texts}
	if v := r.goViews[key]; v != nil {
		return v
	}
	v := &goView{required: map[string]bool{}, placed: map[string]string{}}
	place := func(at string, s goSettings) {
		for module, to := range s.replaced {
			to = filepath.ToSlash(to)
			v.placed[module] = ""
			if to == "." || to == ".." || strings.HasPrefix(to, "./") || strings.HasPrefix(to, "../") {
				if to = path.Join(at, to); filepath.IsLocal(filepath.FromSlash(to)) {
					v.placed[module] = to
				}
			}
		}
	}
	nearest := func(name string) (goSettings, string, bool) {
		for d := dir; ; d = path.Dir(d) {
			if text, there := r.goText(path.Join(d, name), texts); there {
				s, ok := parseGoSettings(text)
				if !ok {
					v.broken = path.Join(d, name)
				}
				return s, d, true
			}
			if d == "." {
				return goSettings{}, "", false
			}
		}
	}
	if s, at, there := nearest("go.mod"); there {
		v.own, v.ownDir = s.module, at
		for _, module := range s.required {
			v.required[module] = true
		}
		place(at, s)
	}
	// What go.work says comes before what go.mod says.
	if s, at, there := nearest("go.work"); there {
		place(at, s)
		for _, use := range s.uses {
			to := path.Join(at, filepath.ToSlash(use))
			if !filepath.IsLocal(filepath.FromSlash(to)) || path.IsAbs(filepath.ToSlash(use)) {
				continue
			}
			rel := path.Join(to, "go.mod")
			if text, there := r.goText(rel, texts); there {
				used, ok := parseGoSettings(text)
				if used.module != "" {
					v.placed[used.module] = to
				} else if !ok {
					v.broken = rel
				}
			}
		}
	}
	if r.goViews == nil {
		r.goViews = map[goViewKey]*goView{}
	}
	r.goViews[key] = v
	return v
}

type goViewKey struct {
	dir   string
	texts bool
}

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

// takeGoTexts takes the go.mod and go.work files among the texts. The packages
// the graph has below such a go.mod get the names they have by it.
func (r *placer) takeGoTexts(texts []StagedFile) {
	r.goTexts, r.modules = map[string][]byte{}, map[string]string{}
	for _, f := range texts {
		base, dir := path.Base(f.Path), path.Dir(f.Path)
		if base != "go.mod" && base != "go.work" {
			continue
		}
		r.goTexts[f.Path] = f.Content
		if base == "go.work" {
			continue
		}
		s, ok := parseGoSettings(f.Content)
		r.modules[parentDir(f.Path)] = s.module
		if s.module == "" && !ok {
			r.brokenMods = append(r.brokenMods, f.Path)
		}
		for module, at := range r.moduleDirs {
			if at == dir && module != s.module {
				delete(r.moduleDirs, module)
				delete(r.goModules, module)
			}
		}
		if s.module != "" {
			r.addModule(s.module, dir)
		}
	}
	if len(r.modules) == 0 {
		return
	}
	renamed := map[string]string{}
	for pkg, dir := range r.goPackages {
		for at := range r.modules {
			if atOrUnder(path.Join(dir, "x"), at) {
				delete(r.goPackages, pkg)
				if name := r.goPackageOf(dir); name != "" {
					renamed[name] = dir
				}
				break
			}
		}
	}
	for pkg, dir := range renamed {
		r.goPackages[pkg] = dir
	}
}

// goPackageOf is the import path of the package in dir, "" when it has none or
// a broken go.mod does not tell it.
func (r *placer) goPackageOf(dir string) string {
	module, at := r.moduleOf(dir)
	if module == "" || r.brokenAbove(dir) != "" {
		return ""
	}
	root := filepath.Join(r.root, filepath.FromSlash(at))
	return GoPackageFQN(module, root, filepath.Join(r.root, filepath.FromSlash(dir), "x.go"))
}

// moduleOf is goModules.of by the texts: a go.mod among them stands for the
// disk's even when it names no module.
func (r *placer) moduleOf(dir string) (module, at string) {
	for d := path.Join(".", dir); ; d = path.Dir(d) {
		key := strings.TrimPrefix(d, ".")
		if d != "." {
			key = d
		}
		if m, held := r.modules[key]; held {
			if m != "" {
				return m, d
			}
		} else if m, at := r.mods.of(key, nil); m != "" && at == key {
			return m, d
		}
		if d == "." {
			return "", ""
		}
	}
}

// brokenAbove is the broken go.mod among the texts that dir may be a part of.
func (r *placer) brokenAbove(dir string) string {
	for _, p := range r.brokenMods {
		if at := parentDir(p); atOrUnder(path.Join(dir, "x"), at) {
			return p
		}
	}
	return ""
}

func (r *placer) placeGo(ctx context.Context, l *ImportLink) error {
	pendingOn := func(file string) { l.State, l.Target = ImportSettingsPending, file }
	first, _, _ := strings.Cut(l.Raw, "/")
	standard := l.State == ImportExternal && goStandard[first]
	view := r.goViewOf(path.Dir(l.File), true)
	own := false
	for m := l.Raw; m != "." && m != "/" && !own; m = path.Dir(m) {
		below := strings.TrimPrefix(l.Raw, m)
		if m == view.own {
			if file := r.brokenAbove(path.Join(view.ownDir, below)); file != "" {
				pendingOn(file)
				return nil
			}
			own = true
			break
		}
		if to, ok := view.placed[m]; ok && view.broken == "" {
			switch dir := path.Join(to, below); {
			case to == "":
				l.State, l.Target = ImportExternal, ""
			case r.hasGo(dir):
				l.State, l.Target = ImportLinked, dir
			default:
				meant(l, ImportUnresolved, dir)
			}
			return nil
		}
		if len(r.goTexts) > 0 && view.broken == "" {
			// The texts took away the folder that stood for it.
			if _, was := r.goViewOf(path.Dir(l.File), false).placed[m]; was {
				l.State, l.Target = ImportUnresolved, ""
				if view.required[m] {
					l.State = ImportExternal
				}
				return nil
			}
		}
	}
	switch {
	case standard:
		return nil
	case view.broken != "" && !own:
		pendingOn(view.broken)
		return nil
	case l.State == ImportLinked || r.placeInModule(l):
		return nil
	}
	// What go.mod requires and nothing here stands for is fetched. For the
	// rest, a module without a Go file is told by its go.mod alone.
	for m := l.Raw; m != "." && m != "/"; m = path.Dir(m) {
		if view.required[m] {
			return nil
		}
	}
	if err := r.walkModules(ctx); err != nil {
		return err
	}
	if !r.placeInModule(l) && len(r.brokenMods) > 0 {
		pendingOn(r.brokenMods[0])
	}
	return nil
}

func (r *placer) hasGo(dir string) bool {
	if r.goDirs == nil {
		r.goDirs = map[string]bool{}
		for f := range r.files {
			if path.Ext(f) == ".go" {
				r.goDirs[path.Dir(f)] = true
			}
		}
	}
	return r.goDirs[dir]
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
				continue
			}
			if e.Name() != "go.mod" {
				continue
			}
			if text, there := r.goText(rel, true); there {
				if s, _ := parseGoSettings(text); s.module != "" && !r.goModules[s.module] {
					r.addModule(s.module, dir)
				}
			}
		}
	}
	r.walked = true
	return nil
}
