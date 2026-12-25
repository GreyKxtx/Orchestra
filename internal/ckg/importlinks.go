package ckg

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// ImportState is what became of an import.
type ImportState string

const (
	ImportLinked   ImportState = "linked"
	ImportExternal ImportState = "external" // somebody else's library
	// ImportUnresolved is meant for this project and not found in it, or, being
	// Untold, for anything: a script's require(name).
	ImportUnresolved ImportState = "unresolved"
	// ImportUnknown is a statement of a script that imports and could not be
	// understood: the file may import more than its links say. Raw is its text.
	ImportUnknown ImportState = "unknown"
)

// ImportLink is an import with where it leads.
type ImportLink struct {
	Import
	File     string
	Language string
	State    ImportState
	// Target is the file the import means, or in Go the package's directory
	// ("." at the root). Set when State is ImportLinked.
	Target string
	// Meant are the paths the project's tsconfig gives the name of a script's
	// import that is not linked, baseUrl last. A file the graph does
	// not take in may be there: a component of Vue, or what Git leaves out.
	Meant []string
	// Settings is the file that keeps ImportSettingsPending from being told.
	Settings string
}

// LinksImports reports a language whose imports ImportLinks has.
func LinksImports(language string) bool {
	switch language {
	case "go", "python", "typescript", "tsx", "javascript", "jsx":
		return true
	}
	return false
}

// ImportLinks says where every import the graph has leads. Imports of what is
// not code (styles, pictures, data) are left out. A Go import that several
// modules of one name could be meant by is ImportUndecided.
func (o *Orchestrator) ImportLinks(ctx context.Context) ([]ImportLink, error) {
	defer o.store.readLock(ctx)()
	return o.importLinks(ctx)
}

// importLinks is ImportLinks under the caller's read lock.
func (o *Orchestrator) importLinks(ctx context.Context) ([]ImportLink, error) {
	if o.store.db == nil {
		return nil, errStoreClosed
	}
	r := &importResolver{root: o.root, staged: stagedIn(ctx), files: map[string]bool{}, dirs: map[string]bool{}, goPackages: map[string][]string{}, goModules: map[string]bool{},
		tsconfigs: map[string]*tsconfig{}}
	if err := r.readFiles(ctx, o.store); err != nil {
		return nil, err
	}
	rows, err := o.store.q(ctx).QueryContext(ctx, `
		SELECT f.path, f.language, i.line, i.raw, i.name, i.type_only, i.lazy
		FROM imports i JOIN files f ON f.id = i.file_id ORDER BY f.path, i.line, i.raw, i.name`)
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
		if r.resolve(&l) {
			out = append(out, l)
		}
	}
	return out, rows.Err()
}

type importResolver struct {
	root string
	// staged is a settings file as the turn has it, and whether it has it in a
	// form of its own; nil is the disk's alone.
	staged     func(rel string) (data []byte, there, known bool)
	files      map[string]bool     // every file of the graph
	dirs       map[string]bool     // every directory with one below it
	goPackages map[string][]string // import path → directories; more than one when modules share a name
	goModules  map[string]bool
	goHomes    map[string]goHome // directory of a package → its module

	tsconfigs map[string]*tsconfig // by directory; nil where there is none
	packages  map[string]*npmPackage
	parts     map[string]*tsconfig // by what a reference names
}

type goHome struct{ module, at string } // at is the module's directory

// goHomeOf finds the directory of the module a file is part of: its package is
// named by the module and the way from there.
func goHomeOf(module, pkg, file string) (goHome, bool) {
	below := strings.TrimPrefix(strings.TrimPrefix(pkg, module), "/")
	at, ok := strings.CutSuffix("/"+parentDir(file), "/"+below)
	return goHome{module, path.Join(".", strings.TrimPrefix(at, "/"))}, module != "" && (ok || below == "")
}

func (r *importResolver) readFiles(ctx context.Context, s *Store) error {
	rows, err := s.q(ctx).QueryContext(ctx, `SELECT path, language, COALESCE(module_path, ''), COALESCE(package_fqn, '') FROM files`)
	if err != nil {
		return fmt.Errorf("files: %w", err)
	}
	defer rows.Close()
	r.goHomes = map[string]goHome{}
	for rows.Next() {
		var file, lang, module, pkg string
		if err := rows.Scan(&file, &lang, &module, &pkg); err != nil {
			return fmt.Errorf("files: %w", err)
		}
		r.files[file] = true
		for d := path.Dir(file); !r.dirs[d]; d = path.Dir(d) {
			r.dirs[d] = true
		}
		if lang == "go" {
			dir := path.Dir(file)
			r.addGoPackage(pkg, dir)
			if home, ok := goHomeOf(module, pkg, file); ok {
				r.goHomes[dir] = home
			}
			if module != "" {
				r.goModules[module] = true
			}
		}
	}
	return rows.Err()
}

func (r *importResolver) addGoPackage(pkg, dir string) {
	if !slices.Contains(r.goPackages[pkg], dir) {
		r.goPackages[pkg] = append(r.goPackages[pkg], dir)
	}
}

// resolve fills in the state and the target. False: not an import of code.
func (r *importResolver) resolve(l *ImportLink) bool {
	switch l.Language {
	case "go":
		l.Target, l.State = r.goTarget(l.File, l.Raw)
	case "python":
		l.Target, l.State = r.pythonTarget(l.File, l.Raw, l.Name)
	default:
		switch {
		case onlyRunningTells(l.Raw):
			l.State = ImportUnresolved
			return true
		case statementNotRead(l.Raw):
			l.State = ImportUnknown
			return true
		}
		if isAsset(l.Raw) {
			return false
		}
		if l.Target, l.State = r.scriptTarget(l.File, l.Raw); l.State != ImportLinked {
			l.Meant = r.meant(l.File, l.Raw)
		}
	}
	return true
}

// goTarget takes the name of the file's own module for that module, though
// another one of the project may have the same name.
func (r *importResolver) goTarget(file, raw string) (string, ImportState) {
	dirs := r.goPackages[raw]
	home := r.goHomes[path.Dir(file)]
	if below, own := belowModule(raw, home.module); own {
		if dir := path.Join(home.at, below); slices.Contains(dirs, dir) {
			return dir, ImportLinked
		}
		dirs = slices.DeleteFunc(slices.Clone(dirs), func(dir string) bool { return r.goHomes[dir].module == home.module })
	}
	switch len(dirs) {
	case 0:
	case 1:
		return dirs[0], ImportLinked
	default:
		return "", ImportUndecided
	}
	for m := raw; m != "." && m != "/"; m = path.Dir(m) {
		if r.goModules[m] {
			return "", ImportUnresolved
		}
	}
	return "", ImportExternal
}

// belowModule is what follows the module's name in an import path of it.
func belowModule(raw, module string) (string, bool) {
	below, ok := strings.CutPrefix(raw, module)
	return strings.TrimPrefix(below, "/"), ok && module != "" && (below == "" || below[0] == '/')
}

// pythonTarget looks where Python would: beside the file for a relative
// import, and for the others in every directory that may be on the path — the
// ones above the file that are not packages themselves, and src.
func (r *importResolver) pythonTarget(file, raw, name string) (string, ImportState) {
	if strings.HasPrefix(raw, ".") {
		module := strings.TrimLeft(raw, ".")
		dir := path.Dir(file)
		for range len(raw) - len(module) - 1 {
			if dir == "." {
				return "", ImportUnresolved
			}
			dir = path.Dir(dir)
		}
		if t := r.pythonModule(dir, module, name); t != "" {
			return t, ImportLinked
		}
		return "", ImportUnresolved
	}
	first, _, _ := strings.Cut(raw, ".")
	ours := false
	var roots []string
	for d := path.Dir(file); ; d = path.Dir(d) {
		if !r.files[path.Join(d, "__init__.py")] {
			roots = append(roots, d)
		}
		if d == "." {
			break
		}
	}
	for _, d := range append(roots, "src", "lib") {
		if t := r.pythonModule(d, raw, name); t != "" && t != file {
			return t, ImportLinked
		}
		ours = ours || r.files[path.Join(d, first, "__init__.py")]
	}
	if ours {
		return "", ImportUnresolved
	}
	return "", ImportExternal
}

// pythonModule finds a module's file under dir: name's own when name is a
// module of it.
func (r *importResolver) pythonModule(dir, module, name string) string {
	at := path.Join(dir, strings.ReplaceAll(module, ".", "/"))
	if name != "" {
		for _, f := range []string{path.Join(at, name) + ".py", path.Join(at, name, "__init__.py")} {
			if r.files[f] {
				return f
			}
		}
	}
	for _, f := range []string{at + ".py", path.Join(at, "__init__.py")} {
		if r.files[f] {
			return f
		}
	}
	return ""
}

// ---- JavaScript and TypeScript ----

var scriptExts = []string{".ts", ".tsx", ".d.ts", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs"}

// isAsset reports an import a bundler takes in that has no code in it.
func isAsset(raw string) bool {
	raw, _, _ = strings.Cut(raw, "?")
	switch strings.ToLower(path.Ext(raw)) {
	case ".css", ".scss", ".sass", ".less", ".styl", ".json", ".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".ico",
		".woff", ".woff2", ".ttf", ".otf", ".eot", ".mp3", ".mp4", ".webm", ".wav", ".wasm", ".html", ".md", ".mdx", ".txt", ".glsl",
		".yaml", ".yml", ".graphql", ".gql", ".csv", ".pdf":
		return true
	}
	return false
}

func (r *importResolver) scriptTarget(file, raw string) (string, ImportState) {
	raw, _, _ = strings.Cut(raw, "?")
	if raw == "." || raw == ".." || strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../") {
		if t := r.script(path.Join(path.Dir(file), raw)); t != "" {
			return t, ImportLinked
		}
		return "", ImportUnresolved
	}
	cfg := r.tsconfigFor(path.Dir(file))
	ours := false
	if cfg != nil {
		for _, m := range cfg.match(raw) {
			ours = true
			if t := r.script(m); t != "" {
				return t, ImportLinked
			}
		}
		if cfg.hasBase {
			if t := r.script(path.Join(cfg.base, raw)); t != "" {
				return t, ImportLinked
			}
		}
	}
	if name, sub := packageName(raw); name != "" {
		if p := r.npmPackages()[name]; p != nil {
			ours = true
			for _, c := range p.candidates(sub) {
				if t := r.script(c); t != "" {
					return t, ImportLinked
				}
			}
		}
	}
	// "@/x", "~/x" and "#x" are no package's name: the project's own, by a
	// setting not found here.
	if ours || strings.HasPrefix(raw, "@/") || strings.HasPrefix(raw, "~") || strings.HasPrefix(raw, "#") || strings.HasPrefix(raw, "/") {
		return "", ImportUnresolved
	}
	return "", ImportExternal
}

// script finds the source file a path without its real extension means.
func (r *importResolver) script(p string) string {
	if p == ".." || strings.HasPrefix(p, "../") {
		return ""
	}
	if r.files[p] && !isAsset(p) {
		return p
	}
	// The name of what is built from it: "./b.js" in b.tsx's neighbour.
	for _, built := range []string{".js", ".jsx", ".mjs", ".cjs"} {
		if stem, ok := strings.CutSuffix(p, built); ok {
			for _, e := range scriptExts {
				if r.files[stem+e] {
					return stem + e
				}
			}
		}
	}
	for _, e := range scriptExts {
		if r.files[p+e] {
			return p + e
		}
	}
	for _, e := range scriptExts {
		if f := path.Join(p, "index"+e); r.files[f] {
			return f
		}
	}
	return ""
}

// meant is what the settings of TypeScript say a name stands for. The nearest
// tsconfig.json may only refer to the parts that have the names: those are
// asked, too.
func (r *importResolver) meant(file, raw string) []string {
	raw, _, _ = strings.Cut(raw, "?")
	cfg := r.tsconfigFor(path.Dir(file))
	if cfg == nil || strings.HasPrefix(raw, ".") || strings.HasPrefix(raw, "/") {
		return nil
	}
	out := slices.Clone(cfg.match(raw))
	for _, of := range cfg.refers {
		if len(out) > 0 {
			break
		}
		part, had := r.parts[of]
		if !had {
			if part = r.readTsconfig(of, 0); part == nil {
				part = r.readTsconfig(path.Join(of, "tsconfig.json"), 0)
			}
			if r.parts == nil {
				r.parts = map[string]*tsconfig{}
			}
			r.parts[of] = part
		}
		if part != nil {
			out = append(out, part.match(raw)...)
		}
	}
	if cfg.hasBase {
		out = append(out, path.Join(cfg.base, raw))
	}
	return slices.DeleteFunc(out, func(p string) bool { return p == ".." || strings.HasPrefix(p, "../") })
}

func packageName(raw string) (name, sub string) {
	parts := strings.SplitN(raw, "/", 3)
	if !strings.HasPrefix(raw, "@") {
		return parts[0], strings.TrimPrefix(raw[len(parts[0]):], "/")
	}
	if len(parts) < 2 || parts[0] == "@" {
		return "", ""
	}
	name = parts[0] + "/" + parts[1]
	return name, strings.TrimPrefix(raw[len(name):], "/")
}

// npmPackage is a package of this repository that others import by name.
type npmPackage struct {
	dir     string
	main    []string // the entries it names, source first
	exports map[string][]string
}

// candidates are the paths a subpath of the package may be the source of:
// what it exports, where that is source, then the usual places.
func (p *npmPackage) candidates(sub string) []string {
	var out []string
	key := "."
	if sub != "" {
		key = "./" + sub
	}
	for pattern, targets := range p.exports {
		if rest, ok := matchStar(pattern, key); ok {
			for _, t := range targets {
				out = append(out, path.Join(p.dir, strings.ReplaceAll(t, "*", rest)))
			}
		}
	}
	if sub == "" {
		for _, m := range p.main {
			out = append(out, path.Join(p.dir, m))
		}
	}
	return append(out, path.Join(p.dir, sub), path.Join(p.dir, "src", sub), path.Join(p.dir, "lib", sub))
}

// npmPackages reads the package.json of every directory that has code below.
func (r *importResolver) npmPackages() map[string]*npmPackage {
	if r.packages != nil {
		return r.packages
	}
	r.packages = map[string]*npmPackage{}
	for dir := range r.dirs {
		data, ok := r.read(path.Join(dir, "package.json"))
		if !ok {
			continue
		}
		var doc struct {
			Name    string          `json:"name"`
			Source  string          `json:"source"`
			Types   string          `json:"types"`
			Module  string          `json:"module"`
			Main    string          `json:"main"`
			Exports json.RawMessage `json:"exports"`
		}
		if json.Unmarshal(data, &doc) != nil || doc.Name == "" {
			continue
		}
		p := &npmPackage{dir: dir, exports: map[string][]string{}}
		for _, m := range []string{doc.Source, doc.Types, doc.Module, doc.Main} {
			if m != "" {
				p.main = append(p.main, m)
			}
		}
		var exports any
		if len(doc.Exports) > 0 && json.Unmarshal(doc.Exports, &exports) == nil {
			byPath, ok := exports.(map[string]any)
			if ok {
				for k := range byPath {
					ok = ok && strings.HasPrefix(k, ".")
				}
			}
			if !ok {
				byPath = map[string]any{".": exports}
			}
			for k, v := range byPath {
				p.exports[k] = stringsIn(v, nil)
			}
		}
		// Of two packages of one name, the one nearer the root is meant.
		if had := r.packages[doc.Name]; had == nil || len(dir) < len(had.dir) || len(dir) == len(had.dir) && dir < had.dir {
			r.packages[doc.Name] = p
		}
	}
	return r.packages
}

func stringsIn(v any, out []string) []string {
	switch v := v.(type) {
	case string:
		out = append(out, v)
	case []any:
		for _, e := range v {
			out = stringsIn(e, out)
		}
	case map[string]any:
		for _, e := range v {
			out = stringsIn(e, out)
		}
	}
	return out
}

// tsconfig is what a tsconfig.json says about names of imports.
type tsconfig struct {
	base    string // relative to the root: what "baseUrl" and paths start from
	hasBase bool   // "baseUrl" is set: any bare name may be a file under it
	paths   map[string][]string
	pathsAt string   // what paths start from
	refers  []string // the parts it refers to, as files or folders
}

func (c *tsconfig) match(raw string) []string {
	var out []string
	best := -1
	for pattern, targets := range c.paths {
		rest, ok := matchStar(pattern, raw)
		if !ok || len(pattern) < best {
			continue
		}
		best = len(pattern)
		out = out[:0]
		for _, t := range targets {
			out = append(out, path.Join(c.pathsAt, strings.Replace(t, "*", rest, 1)))
		}
	}
	return out
}

// matchStar matches a pattern with at most one star and returns what the star
// stands for.
func matchStar(pattern, s string) (string, bool) {
	before, after, star := strings.Cut(pattern, "*")
	if !star {
		return "", pattern == s
	}
	if len(s) < len(before)+len(after) || !strings.HasPrefix(s, before) || !strings.HasSuffix(s, after) {
		return "", false
	}
	return s[len(before) : len(s)-len(after)], true
}

// tsconfigFor is the settings of the nearest tsconfig.json or jsconfig.json at
// or above dir.
func (r *importResolver) tsconfigFor(dir string) *tsconfig {
	if c, ok := r.tsconfigs[dir]; ok {
		return c
	}
	var c *tsconfig
	for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
		if c = r.readTsconfig(path.Join(dir, name), 0); c != nil {
			break
		}
	}
	if c == nil && dir != "." {
		c = r.tsconfigFor(path.Dir(dir))
	}
	r.tsconfigs[dir] = c
	return c
}

func (r *importResolver) readTsconfig(file string, depth int) *tsconfig {
	data, ok := r.read(file)
	if !ok {
		return nil
	}
	var doc struct {
		Extends         json.RawMessage `json:"extends"`
		References      json.RawMessage `json:"references"`
		CompilerOptions struct {
			BaseURL *string             `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	if json.Unmarshal(plainJSON(data), &doc) != nil {
		return &tsconfig{} // it is there and says nothing we can read
	}
	c := &tsconfig{}
	var refers []struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(doc.References, &refers)
	for _, of := range refers[:min(len(refers), maxRefers)] {
		if of.Path != "" {
			c.refers = append(c.refers, path.Join(path.Dir(file), of.Path))
		}
	}
	var extends any
	if len(doc.Extends) > 0 && depth < 8 && json.Unmarshal(doc.Extends, &extends) == nil {
		for _, e := range stringsIn(extends, nil) { // the later one wins
			if !strings.HasPrefix(e, ".") {
				continue // a package's settings name no file of ours
			}
			from := path.Join(path.Dir(file), e)
			if path.Ext(from) != ".json" {
				from += ".json"
			}
			if up := r.readTsconfig(from, depth+1); up != nil {
				if up.hasBase {
					c.base, c.hasBase = up.base, true
				}
				if up.paths != nil {
					c.paths, c.pathsAt = up.paths, up.pathsAt
				}
			}
		}
	}
	if b := doc.CompilerOptions.BaseURL; b != nil {
		c.base, c.hasBase = path.Join(path.Dir(file), *b), true
	}
	if doc.CompilerOptions.Paths != nil {
		c.paths, c.pathsAt = doc.CompilerOptions.Paths, path.Dir(file)
		if c.hasBase {
			c.pathsAt = c.base
		}
	}
	return c
}

// maxRefers is the most parts of a tsconfig.json that are looked at.
const maxRefers = 50

// maxSettingsFile bounds a package.json or tsconfig.json that is read.
const maxSettingsFile = 4 << 20

// read reads a settings file of the project, never one outside it.
func (r *importResolver) read(rel string) ([]byte, bool) {
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return nil, false
	}
	if r.staged != nil {
		if data, there, known := r.staged(rel); known {
			return bytes.TrimPrefix(data, utf8BOM), there && len(data) <= maxSettingsFile
		}
	}
	abs := filepath.Join(r.root, filepath.FromSlash(rel))
	st, err := os.Stat(abs)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxSettingsFile {
		return nil, false
	}
	real, _, err := fsutil.ResolveInWorkspace(r.root, abs)
	if err != nil {
		return nil, false
	}
	data, err := os.ReadFile(real)
	return bytes.TrimPrefix(data, utf8BOM), err == nil
}

var utf8BOM = []byte("\xef\xbb\xbf")

// stagedIn answers from the overlay the context carries.
func stagedIn(ctx context.Context) func(rel string) (data []byte, there, known bool) {
	return func(rel string) ([]byte, bool, bool) {
		if overlayGone(ctx, rel) {
			return nil, false, true
		}
		data, ok := overlayRead(ctx, rel)
		return data, ok, ok
	}
}

// plainJSON takes the comments and the trailing commas out of a tsconfig.
func plainJSON(src []byte) []byte {
	out := make([]byte, 0, len(src))
	comma := -1 // where the last comma went, while only space followed it
	for i := 0; i < len(src); i++ {
		switch c := src[i]; {
		case c == '"':
			start := i
			for i++; i < len(src) && src[i] != '"'; i++ {
				if src[i] == '\\' {
					i++
				}
			}
			out = append(out, src[start:min(i+1, len(src))]...)
			comma = -1
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			i--
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			end := bytes.Index(src[i+2:], []byte("*/"))
			if end < 0 {
				return out
			}
			i += end + 3
		case c == ',':
			comma = len(out)
			out = append(out, c)
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			out = append(out, c)
		default:
			if (c == '}' || c == ']') && comma >= 0 {
				out[comma] = ' '
			}
			comma = -1
			out = append(out, c)
		}
	}
	return out
}
