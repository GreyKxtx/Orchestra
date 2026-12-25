package ckg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Answers of FileImports about a whole text: such a link has a file and a
// language, and no import.
const (
	// ImportUnknown: the text could not be parsed, so what it imports is not
	// known.
	ImportUnknown ImportState = "unknown"
	// ImportUnsupported: imports are not read in this language.
	ImportUnsupported ImportState = "unsupported"
)

// ErrImportsUnavailable: the graph is being built or written, was never built,
// or cannot be read. It says nothing about the imports.
var ErrImportsUnavailable = errors.New("the graph cannot answer about imports now")

func unavailable(err error) error { return fmt.Errorf("%w: %w", ErrImportsUnavailable, err) }

// importsRetry is how long a held lock is left alone between two attempts.
const importsRetry = 2 * time.Millisecond

// FileImports parses the given texts and resolves their imports against the
// graph's files and the texts themselves, which stand for the files of their
// paths. Only settings (go.mod, tsconfig.json, package.json) are read from the
// disk, except a go.mod that is among the texts, and nothing is written.
//
// The links come in the order of the texts. A text without imports has none; a
// text whose imports cannot be told has one, ImportUnknown or
// ImportUnsupported. An import meant for this project that leads to nothing yet
// is ImportUnresolved, and unlike in ImportLinks it has a Target when its place
// can be told: the package's folder in Go, elsewhere the path of the module
// without its extension.
//
// It waits for the graph until ctx ends and then gives ErrImportsUnavailable;
// what it finds is only as fresh as the last refresh. Not to be called under a
// context of OverlayContext.
func (o *Orchestrator) FileImports(ctx context.Context, files []StagedFile) ([]ImportLink, error) {
	texts := make([]StagedFile, len(files))
	modules := map[string]string{} // the go.mod files among the texts, by directory
	for i, f := range files {
		f.Path = path.Clean(filepath.ToSlash(f.Path))
		texts[i] = f
		if path.Base(f.Path) == "go.mod" {
			if module, err := parseModuleDirective(bytes.NewReader(f.Content)); err == nil {
				modules[parentDir(f.Path)] = module
			}
		}
	}
	r, _, err := o.graphImports(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, f := range texts {
		o.addFile(r, f.Path, modules)
	}
	var out []ImportLink
	for _, f := range texts {
		lang := LanguageFromExt(path.Ext(f.Path))
		if !LinksImports(lang) {
			out = append(out, ImportLink{File: f.Path, Language: lang, State: ImportUnsupported})
			continue
		}
		p, err := o.parseSource(ctx, f.Path, f.Content, modules)
		if ctx.Err() != nil {
			return nil, unavailable(ctx.Err())
		}
		if link, failed := unread(f.Path, err); failed {
			out = append(out, link)
			continue
		}
		for _, i := range p.imports {
			if l := (ImportLink{Import: i, File: f.Path, Language: lang}); r.place(&l) {
				out = append(out, l)
			}
		}
	}
	return out, nil
}

// unread is what is said of a text that could not be parsed.
func unread(rel string, err error) (ImportLink, bool) {
	return ImportLink{File: rel, Language: LanguageFromExt(path.Ext(rel)), State: ImportUnknown}, err != nil
}

// UnitImports are the imports the graph holds for the folder's own files, not
// those of the folders below it. "." is the root. States, targets and errors
// are those of FileImports.
func (o *Orchestrator) UnitImports(ctx context.Context, folder string) ([]ImportLink, error) {
	r, links, err := o.graphImports(ctx, path.Clean(filepath.ToSlash(folder)))
	if err != nil {
		return nil, err
	}
	var out []ImportLink
	for _, l := range links {
		if r.place(&l) {
			out = append(out, l)
		}
	}
	return out, nil
}

// placer is an importResolver that also knows where a module of the project
// lies, and so where a package of it that does not exist yet would.
type placer struct {
	importResolver
	moduleDirs map[string]string // module path → directory
}

// graphImports reads from the graph what imports are resolved against, and the
// imports of folder's files unless it is "". The lock is held for the reading
// alone. It is asked for in tries: a lock that is waited for does not look at
// ctx, and a goroutine that waits in its place would outlive the answer.
func (o *Orchestrator) graphImports(ctx context.Context, folder string) (*placer, []ImportLink, error) {
	if o == nil || o.store == nil {
		return nil, nil, unavailable(errStoreClosed)
	}
	s := o.store
	if sc, ok := ctx.Value(overlayKey{}).(*overlayScope); ok && sc != nil {
		return nil, nil, unavailable(errors.New("it answers from a turn's staged files"))
	}
	for !s.indexMu.TryRLock() {
		select {
		case <-ctx.Done():
			return nil, nil, unavailable(ctx.Err())
		case <-time.After(importsRetry):
		}
	}
	defer s.indexMu.RUnlock()
	if s.db == nil {
		return nil, nil, unavailable(errStoreClosed)
	}
	r := &placer{
		importResolver: importResolver{root: o.root, files: map[string]bool{}, dirs: map[string]bool{},
			goPackages: map[string]string{}, goModules: map[string]bool{}, tsconfigs: map[string]*tsconfig{}},
		moduleDirs: map[string]string{},
	}
	if err := r.readFiles(ctx, s); err != nil {
		return nil, nil, unavailable(err)
	}
	if len(r.files) == 0 && s.LastRefresh() == (RefreshStats{}) {
		return nil, nil, unavailable(errors.New("it was not built yet"))
	}
	if err := r.readModules(ctx, s); err != nil {
		return nil, nil, unavailable(err)
	}
	if folder == "" {
		return r, nil, nil
	}
	links, err := folderImports(ctx, s, folder)
	if err != nil {
		return nil, nil, unavailable(err)
	}
	return r, links, nil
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
			r.moduleDirs[module] = path.Join(".", strings.TrimPrefix(dir, "/"))
		}
	}
	return rows.Err()
}

func folderImports(ctx context.Context, s *Store, folder string) ([]ImportLink, error) {
	// The names that begin with "folder/", as a range of the index: "0" is the
	// character after "/".
	where, args := `instr(f.path, '/') = 0`, []any{}
	if folder != "." {
		where, args = `f.path > ? AND f.path < ?`, []any{folder + "/", folder + "0"}
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT f.path, f.language, i.line, i.raw, i.name, i.type_only, i.lazy
		FROM files f JOIN imports i ON i.file_id = f.id WHERE `+where+` ORDER BY f.path, i.line, i.raw, i.name`, args...)
	if err != nil {
		return nil, fmt.Errorf("imports: %w", err)
	}
	defer rows.Close()
	var out []ImportLink
	for rows.Next() {
		var l ImportLink
		if err := rows.Scan(&l.File, &l.Language, &l.Line, &l.Raw, &l.Name, &l.TypeOnly, &l.Lazy); err != nil {
			return nil, fmt.Errorf("imports: %w", err)
		}
		if path.Dir(l.File) == folder {
			out = append(out, l)
		}
	}
	return out, rows.Err()
}

// addFile makes a text one of the files imports may lead to.
func (o *Orchestrator) addFile(r *placer, rel string, modules map[string]string) {
	lang := LanguageFromExt(path.Ext(rel))
	if !LinksImports(lang) {
		return
	}
	r.files[rel] = true
	for d := path.Dir(rel); !r.dirs[d]; d = path.Dir(d) {
		r.dirs[d] = true
	}
	if lang != "go" {
		return
	}
	module, dir := o.scanner.modules.of(parentDir(rel), modules)
	if module == "" {
		return
	}
	r.goModules[module], r.moduleDirs[module] = true, path.Join(".", dir)
	root := filepath.Join(o.root, filepath.FromSlash(dir))
	r.goPackages[GoPackageFQN(module, root, filepath.Join(o.root, filepath.FromSlash(rel)))] = path.Dir(rel)
}

// place is resolve that also gives an unresolved import the place it is meant
// for, if that is in the project.
func (r *placer) place(l *ImportLink) bool {
	if !r.resolve(l) {
		return false
	}
	if l.State != ImportUnresolved {
		return true
	}
	at := ""
	switch l.Language {
	case "go":
		at = r.goPlace(l.Raw)
	case "python":
		at = r.pythonPlace(l.File, l.Raw)
	default:
		at = r.scriptPlace(l.File, l.Raw)
	}
	if at != "" && filepath.IsLocal(filepath.FromSlash(at)) {
		l.Target = at
	}
	return true
}

func (r *placer) goPlace(raw string) string {
	for m := raw; m != "." && m != "/"; m = path.Dir(m) {
		if dir, ok := r.moduleDirs[m]; ok {
			return path.Join(dir, strings.TrimPrefix(raw, m))
		}
	}
	return ""
}

func (r *placer) pythonPlace(file, raw string) string {
	module := strings.TrimLeft(raw, ".")
	below := strings.ReplaceAll(module, ".", "/")
	if dots := len(raw) - len(module); dots > 0 {
		return path.Join(path.Dir(file), strings.Repeat("../", dots-1), below)
	}
	first, _, _ := strings.Cut(module, ".")
	dirs := []string{path.Dir(file)}
	for d := dirs[0]; d != "."; {
		d = path.Dir(d)
		dirs = append(dirs, d)
	}
	for _, d := range append(dirs, "src", "lib") {
		if r.files[path.Join(d, first, "__init__.py")] {
			return path.Join(d, below)
		}
	}
	return ""
}

func (r *placer) scriptPlace(file, raw string) string {
	raw, _, _ = strings.Cut(raw, "?")
	if strings.HasPrefix(raw, ".") {
		return path.Join(path.Dir(file), raw)
	}
	if cfg := r.tsconfigFor(path.Dir(file)); cfg != nil {
		if at := cfg.match(raw); len(at) > 0 {
			return at[0]
		}
	}
	if name, sub := packageName(raw); name != "" {
		if p := r.npmPackages()[name]; p != nil {
			return path.Join(p.dir, sub)
		}
	}
	return ""
}
