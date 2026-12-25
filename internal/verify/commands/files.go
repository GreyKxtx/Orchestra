package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// The files and folders behind a command, and their prints.

// ownNames are files a tool has beside the project's, named as it is.
var ownNames = set("go.mod", "go.sum", "go.work", "pytest.ini", "ruff.toml", "yarn.lock", "bun.lock", "bun.lockb")

// shadowed looks for what would run in place of the program: in the folder of
// the command, where cmd.exe looks first and which PATH may name on any system,
// and, for a script, in the node_modules on the way to the real one. Which
// endings are a program's is a matter of the computer (PATHEXT), so any is one.
func (in *inspection) shadowed(at place, program string) {
	program = strings.ReplaceAll(program, `\`, "/")
	rel := path.Join(at.dir, program)
	if strings.ContainsAny(program, "$%*?:") || path.IsAbs(program) || !inside(rel) {
		return
	}
	byPath := strings.Contains(program, "/")
	for _, name := range in.alike(path.Dir(rel), path.Base(rel)) {
		if byPath && strings.EqualFold(name, path.Base(rel)) || ofPackages(rel) {
			continue // the program itself, or what is installed
		}
		in.addIfThere(path.Join(path.Dir(rel), name))
		in.doubt(UnknownProgram, path.Join(path.Dir(rel), name))
	}
	if byPath || forms[program] == nil && askedForms[program] == nil && program != "node" || program == "cd" {
		return
	}
	for i := len(in.within) - 1; i >= 0; i-- {
		for dir := in.within[i]; ; dir = path.Dir(dir) {
			real := false
			bin := path.Join(dir, "node_modules/.bin")
			for _, name := range in.alike(bin, program) {
				switch end := strings.ToLower(name[len(program):]); {
				case fromPackages[program] && (end == "" || end == ".cmd" || end == ".ps1" || end == ".exe" || end == ".bunx"):
					real = true // with what the managers put beside it
				default:
					in.doubt(UnknownProgram, path.Join(bin, name))
				}
			}
			if real {
				return
			}
			if dir == "." {
				break
			}
		}
	}
}

// alike are the files of a folder named as a program: as it is, or with one
// ending.
func (in *inspection) alike(dir, program string) []string {
	names, ok := in.t.list(dir)
	if !ok {
		in.doubt(OverLimit, "names of files")
	}
	return names.alike[strings.ToLower(program)]
}

// listing is what stands in a folder, read once.
type listing struct {
	names []string
	// alike are the files by the program they may be taken for, in small
	// letters: as they are, and without one ending.
	alike map[string][]string
	// choose are the ones that may choose the version of a tool.
	choose []string
}

// list gives the names in a folder, none for one that is not there; false when
// it cannot be read.
func (t *tree) list(dir string) (listing, bool) {
	if l, ok := t.entries[dir]; ok {
		return l, true
	}
	if !t.look() {
		return listing{}, false
	}
	abs := filepath.Join(t.root, filepath.FromSlash(dir))
	entries, err := os.ReadDir(abs)
	if err != nil {
		if st, gone := os.Stat(abs); gone == nil && st.IsDir() || gone != nil && !os.IsNotExist(gone) {
			return listing{}, false
		}
	}
	t.work += len(entries)
	l := listing{alike: map[string][]string{}}
	for _, e := range entries {
		name := e.Name()
		lower := strings.ToLower(name)
		l.names = append(l.names, name)
		if choosesVersion(lower) {
			l.choose = append(l.choose, name)
		}
		if e.IsDir() {
			continue // it does not run
		}
		l.alike[lower] = append(l.alike[lower], name)
		if program := strings.TrimSuffix(lower, path.Ext(lower)); program != lower && !ownNames[lower] {
			l.alike[program] = append(l.alike[program], name)
		}
	}
	t.entries[dir] = l
	return l, true
}

func inside(rel string) bool { return rel != ".." && !strings.HasPrefix(rel, "../") }

// look counts one more name that is looked for, and reports whether it may be.
func (t *tree) look() bool {
	if t.looks >= t.maxLooks || t.ctx.Err() != nil {
		return false
	}
	t.looks++
	return true
}

// folder is where a name leads.
type folder struct {
	ok     bool
	rel    string // from the root, by where the links lead
	linked bool
}

func (t *tree) folder(dir, name string) folder {
	name = strings.ReplaceAll(name, `\`, "/")
	to := path.Join(dir, name)
	if name == "" || path.IsAbs(name) || filepath.IsAbs(name) || len(name) > 300 || strings.ContainsAny(name, "*?$%<>|\"'`\n:") || strings.HasPrefix(name, "~") || !inside(to) {
		return folder{}
	}
	if f, ok := t.dirs[to]; ok {
		return f
	}
	if !t.look() {
		return folder{}
	}
	f := folder{rel: to}
	if abs, _, err := fsutil.ResolveInWorkspace(t.root, to); err == nil {
		if st, err := os.Stat(abs); err == nil && st.IsDir() {
			f.ok = true
			if real, ok := t.realPath(abs); ok && real != to {
				f.rel, f.linked = real, !strings.EqualFold(real, to)
			}
		}
	}
	t.dirs[to] = f
	return f
}

// realPath is where a path of the project leads, from the root.
func (t *tree) realPath(abs string) (string, bool) {
	real, err := fsutil.RealPath(abs)
	if err != nil {
		return "", false
	}
	top, err := fsutil.RealPath(t.root)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(top, real)
	return filepath.ToSlash(rel), err == nil && filepath.IsLocal(rel)
}

// codeEnds are the endings of files that are programs.
var codeEnds = set(".sh", ".bash", ".zsh", ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts", ".jsx", ".tsx", ".py", ".rb", ".pl", ".php", ".lua", ".ps1", ".bat", ".cmd", ".mk", ".gradle", ".kts")

// named takes down the files a command names, whether as an argument, after an
// "=" or in a variable set for it, and gives the folders it names.
func (in *inspection) named(dir string, words []word, prog int) (folders []string) {
	for i, w := range words {
		if in.refused || in.t.looks >= in.t.maxLooks || in.t.ctx.Err() != nil {
			in.doubt(OverLimit, "names of files")
			return folders
		}
		if strings.Contains(w.text, "://") {
			continue
		}
		if paths, ok := strings.CutPrefix(w.text, "PATH="); ok {
			// The programs are looked for in a folder of the project.
			for _, p := range strings.FieldsFunc(paths, func(r rune) bool { return r == ':' || r == ';' }) {
				if to := in.t.folder(dir, p); to.ok {
					in.add(File{Path: to.rel, Unread: true})
				}
			}
			continue
		}
		pieces := []string{w.text}
		if strings.ContainsAny(w.text, "=,") {
			pieces = append(pieces, strings.FieldsFunc(w.text, func(r rune) bool { return r == '=' || r == ',' })...)
		}
		for _, piece := range pieces {
			// -f./x.mk, --file, @args and the like: the path is what follows.
			names := []string{piece}
			if i != prog && strings.HasPrefix(piece, "@") {
				names = append(names, piece[1:])
			}
			if strings.HasPrefix(piece, "-") {
				names = append(names, strings.TrimLeft(piece, "-"), afterFlag(piece))
			}
			for _, p := range names {
				if to := in.t.folder(dir, p); to.ok && to.rel != dir && !slices.Contains(folders, to.rel) {
					folders = append(folders, to.rel)
				}
				in.file(dir, p, i == prog)
			}
		}
	}
	return folders
}

func afterFlag(s string) string {
	if len(s) > 2 && s[0] == '-' && s[1] != '-' {
		return s[2:]
	}
	return ""
}

// file takes down one file, if the name leads to one. program: it is what
// runs, so that one that is not there matters.
func (in *inspection) file(dir, name string, program bool) fileState {
	name = strings.ReplaceAll(name, `\`, "/")
	if name == "" || len(name) > 300 || strings.ContainsAny(name, "*?$%<>|\"'`\n\t") || strings.Contains(name, "...") || strings.HasSuffix(name, "/") || isNull(name) {
		return missing
	}
	code := codeEnds[strings.ToLower(path.Ext(name))]
	runs := code || program && strings.Contains(name, "/")
	rel, ok := in.t.rel(dir, name)
	if !ok {
		if runs {
			in.c.Hidden = true
			in.add(File{Path: name, Unread: true})
		}
		return unreadable
	}
	if ofPackages(rel) {
		// What is installed is not in the key, and whoever asks says so.
		if in.t.isThere(rel) {
			return installed
		}
		if runs {
			in.add(File{Path: rel, Unread: true})
		}
		return missing
	}
	f, is := in.sum(rel)
	switch is {
	case aFile:
		in.c.Hidden = in.c.Hidden || runs
		in.add(f)
	case unreadable:
		in.c.Hidden = true
		in.add(f)
	case missing:
		if runs {
			in.c.Hidden = true
			in.add(File{Path: rel, Unread: true})
		}
	}
	return is
}

// rel is a name a command in dir uses, from the root; false when it leads out.
func (t *tree) rel(dir, name string) (string, bool) {
	if path.IsAbs(name) || filepath.IsAbs(name) || len(name) > 1 && name[1] == ':' {
		r, err := filepath.Rel(t.root, filepath.FromSlash(name))
		return filepath.ToSlash(r), err == nil && filepath.IsLocal(r)
	}
	rel := path.Join(dir, name)
	return rel, inside(rel)
}

// ofPackages reports a path into the installed packages.
func ofPackages(rel string) bool { return slices.Contains(strings.Split(rel, "/"), "node_modules") }

type fileState int

const (
	missing fileState = iota
	aFile
	aFolder
	unreadable
	installed // in node_modules
	tooMuch   // enough was read for one call
)

func (s fileState) why() Reason {
	if s == tooMuch {
		return OverLimit
	}
	return Unreadable
}

type summed struct {
	File
	state fileState
}

// sum is the print of a file of the project: its content and, for a link, the
// file it leads to.
func (in *inspection) sum(rel string) (File, fileState) {
	got, ok := in.t.sums[rel]
	if !ok {
		got.File, got.state = in.t.sum(rel)
		in.t.sums[rel] = got
	}
	if got.state == tooMuch {
		in.doubt(OverLimit, "files read")
	}
	return got.File, got.state
}

func (t *tree) sum(rel string) (File, fileState) {
	f := File{Path: rel, Unread: true}
	if !t.look() {
		return f, tooMuch
	}
	abs, _, err := fsutil.ResolveInWorkspace(t.root, rel)
	if errors.Is(err, fsutil.ErrOutsideWorkspace) {
		return f, unreadable
	}
	if err != nil {
		return f, missing
	}
	st, err := os.Stat(abs)
	switch {
	case err != nil && os.IsPermission(err):
		return f, unreadable
	case err != nil:
		return f, missing
	case st.IsDir():
		return f, aFolder
	case !st.Mode().IsRegular() || st.Size() > maxNamedFile:
		return f, unreadable
	case t.bytes+st.Size() > maxBytes:
		return f, tooMuch
	}
	t.bytes += st.Size()
	data, err := fsutil.ReadInWorkspace(t.root, abs)
	if err != nil {
		return f, unreadable
	}
	h := sha256.New()
	h.Write(data)
	if real, ok := t.realPath(abs); ok && real != rel {
		if strings.EqualFold(real, rel) {
			// A system that does not tell Makefile from makefile: one file.
			f.Path = real
		} else {
			h.Write([]byte("\x00" + real))
		}
	}
	f.Sum, f.Unread = hex.EncodeToString(h.Sum(nil)), false
	return f, aFile
}

func (in *inspection) add(f File) {
	if f.Unread {
		in.doubt(UnreadFile, f.Path)
	}
	if in.files[f.Path] {
		return
	}
	if len(in.files) >= maxFiles {
		in.doubt(OverLimit, fmt.Sprintf("%d files", maxFiles))
		return
	}
	if !looksAsItIs(f.Path) {
		in.refuse(Unseen, f.Path)
		return
	}
	in.files[f.Path] = true
	in.c.Files = append(in.c.Files, f)
}

// addIfThere takes down a file a program reads without being told.
func (in *inspection) addIfThere(rel string) bool {
	f, is := in.sum(rel)
	if is != aFile && is != unreadable {
		return false
	}
	in.add(f)
	return true
}
