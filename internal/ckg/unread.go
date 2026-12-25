package ckg

import (
	"context"
	"errors"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"slices"
	"strings"
)

// UnreadWhy is why the graph has nothing of some code, or not its imports.
type UnreadWhy string

const (
	UnreadLeftOut      UnreadWhy = "left_out"      // an ignore file or exclude_dirs says so
	UnreadNeverEntered UnreadWhy = "never_entered" // a directory with the name of a tool's output
	UnreadTooLarge     UnreadWhy = "too_large"
	UnreadFailed       UnreadWhy = "failed"   // it cannot be read
	UnreadLanguage     UnreadWhy = "language" // its imports are not understood
	UnreadLink         UnreadWhy = "link"     // a link is not followed
	UnreadUnlooked     UnreadWhy = "unlooked" // too much is left out to look for code in all of it
	UnreadMissing      UnreadWhy = "missing"  // the graph lacks it and nothing says why
)

// Unread is code whose imports the graph does not have: a file, or a directory
// for all that is in it.
type Unread struct {
	Path     string
	Why      UnreadWhy
	Language string // of a file: as the graph names it, or its extension
	// Output is a directory with a name tools give to what they write. That it
	// is no source is not settled by the name.
	Output bool
}

// FolderCode is what a folder of the project is to somebody who judges it by
// the graph.
type FolderCode struct {
	Found  bool   // it is there, spelled so
	Like   string // it is not, but one whose name differs in letter case alone is
	Unread []Unread
}

// MaxFileKiB is the size over which the graph takes in no file.
const MaxFileKiB = maxFileBytes >> 10

// unreadLook is how many entries of the directories the graph does not enter
// are looked at for code, over all of one call.
var unreadLook = 20_000

// CodeUnder says of each folder, or file, what code in it the graph has not
// read. Every file on the disk is held against the graph's own list, so what is
// left out for a reason nobody thought of is told as well. Files that skip
// names are passed over. The answer is of the last pass over the tree.
//
// What a package manager or git keeps (silentDirs) is not mentioned, unless the
// folder asked about is in it.
func (o *Orchestrator) CodeUnder(ctx context.Context, folders []string, skip func(file string) bool) (map[string]FolderCode, error) {
	files, err := o.ProjectFiles(ctx)
	if err != nil {
		return nil, err
	}
	l := codeLook{ctx: ctx, root: o.root, rules: o.scanner.ignores, graph: make(map[string]bool, len(files)), skip: skip, left: unreadLook}
	for _, f := range files {
		l.graph[f.Path] = true
	}
	out := map[string]FolderCode{}
	for _, folder := range folders {
		if _, done := out[folder]; done {
			continue
		}
		l.found = nil
		var code FolderCode
		mode := fs.FileMode(0)
		if code.Found, code.Like, mode, err = l.find(folder); err != nil {
			return nil, err
		}
		if code.Found {
			err = l.entry(folder, mode, true)
		}
		if err != nil {
			return nil, err
		}
		slices.SortFunc(l.found, func(a, b Unread) int { return strings.Compare(a.Path, b.Path) })
		code.Unread = l.found
		out[folder] = code
	}
	return out, nil
}

type codeLook struct {
	ctx   context.Context
	root  string
	rules *ignoreRules
	graph map[string]bool
	skip  func(string) bool
	left  int // of unreadLook
	found []Unread
}

func (l *codeLook) path(rel string) string { return filepath.Join(l.root, filepath.FromSlash(rel)) }

func (l *codeLook) note(rel string, why UnreadWhy) {
	l.found = append(l.found, Unread{Path: rel, Why: why})
}

// find looks for a path by the names the directories have in them: the graph
// compares names letter by letter, also where the disk does not. A link on the
// way ends the search, for what is behind it is not the graph's under this name.
func (l *codeLook) find(rel string) (found bool, like string, mode fs.FileMode, err error) {
	at, exact := "", true
	parts := strings.Split(rel, "/")
	for i, name := range parts {
		if err := l.ctx.Err(); err != nil {
			return false, "", 0, err
		}
		entries, err := os.ReadDir(l.path(at))
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) && at != "" && exact {
				l.note(at, UnreadFailed)
			}
			return false, "", 0, nil
		}
		n := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name })
		if n < 0 {
			exact = false
			n = slices.IndexFunc(entries, func(e fs.DirEntry) bool { return strings.EqualFold(e.Name(), name) })
		}
		if n < 0 {
			return false, "", 0, nil
		}
		at = pathpkg.Join(at, entries[n].Name())
		mode = entries[n].Type()
		if i < len(parts)-1 && !mode.IsDir() {
			if exact && l.isLink(at, mode) {
				l.note(at, UnreadLink)
			}
			return false, "", 0, nil
		}
	}
	if !exact {
		return false, at, 0, nil
	}
	return true, "", mode, nil
}

// entry looks at a file or a directory. asked is one that somebody named.
func (l *codeLook) entry(rel string, mode fs.FileMode, asked bool) error {
	switch {
	case !mode.IsDir():
		l.file(rel, mode)
	case !l.rules.ignored(rel, true):
		return l.walk(rel)
	case asked || !silentDirs[pathpkg.Base(rel)]:
		return l.hidden(rel, asked)
	}
	return nil
}

func (l *codeLook) walk(dir string) error {
	if err := l.ctx.Err(); err != nil {
		return err
	}
	entries, err := os.ReadDir(l.path(dir))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			l.note(dir, UnreadFailed)
		}
		return nil
	}
	for _, e := range entries {
		if err := l.entry(dir+"/"+e.Name(), e.Type(), false); err != nil {
			return err
		}
	}
	return nil
}

func (l *codeLook) file(rel string, mode fs.FileMode) {
	if !mode.IsRegular() {
		if name := pathpkg.Base(rel); !silentDirs[name] && l.isLink(rel, mode) && !l.skip(rel) {
			l.note(rel, UnreadLink)
		}
		return
	}
	lang, links := codeLanguage(rel)
	if lang == "" || l.skip(rel) || links && l.graph[rel] {
		return
	}
	u := Unread{Path: rel, Why: UnreadMissing, Language: lang}
	switch {
	case l.rules.ignored(rel, false):
		u.Why = UnreadLeftOut
	case !links:
		u.Why = UnreadLanguage
	default:
		info, err := os.Lstat(l.path(rel))
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		if err == nil && info.Size() > maxFileBytes {
			u.Why = UnreadTooLarge
			break
		}
		f, err := os.Open(l.path(rel))
		if err != nil {
			u.Why = UnreadFailed
			break
		}
		_ = f.Close()
	}
	l.found = append(l.found, u)
}

// isLink reports a link to a directory or to code. What it leads to is not
// looked into: it may be anywhere.
func (l *codeLook) isLink(rel string, mode fs.FileMode) bool {
	if mode&(fs.ModeSymlink|fs.ModeIrregular) == 0 { // a junction is irregular
		return false
	}
	if lang, _ := codeLanguage(rel); lang != "" {
		return true
	}
	info, err := os.Stat(l.path(rel))
	return err == nil && info.IsDir()
}

// hidden notes a directory that is not entered if there is code in it.
func (l *codeLook) hidden(dir string, asked bool) error {
	why := UnreadLeftOut
	for _, name := range strings.Split(dir, "/") {
		if outputDirs[name] || l.rules.never(name) {
			why = UnreadNeverEntered
		}
	}
	code, first := false, true
	err := filepath.WalkDir(l.path(dir), func(p string, e fs.DirEntry, err error) error {
		if cerr := l.ctx.Err(); cerr != nil {
			return cerr
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if l.left--; l.left < 0 || err != nil {
			code, why = true, UnreadUnlooked // nobody can say that there is none
			if err != nil {
				why = UnreadFailed
			}
			return fs.SkipAll
		}
		if e.IsDir() {
			if !first && silentDirs[e.Name()] {
				return fs.SkipDir
			}
			first = false
			return nil
		}
		rel, err := filepath.Rel(l.root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if lang, _ := codeLanguage(rel); lang != "" && !l.skip(rel) {
			code = true
			return fs.SkipAll
		}
		return nil
	})
	if code {
		name := pathpkg.Base(dir)
		output := !asked && why == UnreadNeverEntered && (outputDirs[name] || name == "build" || name == "dist")
		l.found = append(l.found, Unread{Path: dir, Why: why, Output: output})
	}
	return err
}

// silentDirs hold what is the project's by no reading of the word.
var silentDirs = map[string]bool{".git": true, ".orchestra": true, "node_modules": true}

// otherCode are the extensions of code the graph has no parser for.
var otherCode = map[string]bool{
	".mts": true, ".cts": true, ".vue": true, ".svelte": true, ".astro": true, ".pyi": true, ".pyx": true,
	".dart": true, ".m": true, ".mm": true, ".hh": true, ".hxx": true, ".lua": true, ".pl": true, ".pm": true, ".r": true, ".jl": true,
	".hs": true, ".clj": true, ".cljs": true, ".cljc": true, ".fs": true, ".fsx": true, ".vb": true, ".groovy": true, ".zig": true,
	".nim": true, ".erl": true, ".ml": true, ".mli": true, ".cr": true, ".sol": true, ".ipynb": true, ".pyw": true, ".coffee": true, ".proto": true,
}

// CodeFile reports whether the name is one of a file of code, and whether the
// graph links the imports of such a file.
func CodeFile(file string) (code, links bool) {
	lang, links := codeLanguage(file)
	return lang != "", links
}

// LeftOut is the outermost directory above the file that the graph does not
// enter, by the built-in rules, by exclude and by the ignore files on the disk,
// or "". It needs no graph.
func LeftOut(root string, exclude []string, file string) string {
	rules := newIgnoreRules(root, exclude)
	for i, c := range file {
		if c == '/' && rules.ignored(file[:i], true) {
			return file[:i]
		}
	}
	return ""
}

// codeLanguage names the language of a file of code, "" for any other file, and
// says whether the graph links the imports of such a file.
func codeLanguage(file string) (lang string, links bool) {
	ext := strings.ToLower(pathpkg.Ext(file))
	switch lang = LanguageFromExt(ext); lang {
	case "html", "css":
		return "", false
	case "unknown":
		if otherCode[ext] {
			return ext[1:], false
		}
		return "", false
	}
	return lang, LinksImports(lang)
}
