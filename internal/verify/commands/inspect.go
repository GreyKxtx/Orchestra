package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/projectdoc"
	"github.com/orchestra/orchestra/patch/fsutil"
)

const (
	maxNamedFile = 16 << 20
	maxFiles     = 64
	maxScripts   = 64
	// maxRead is how much text of commands is read for one: scripts that call
	// each other may repeat it.
	maxRead   = 256 << 10
	maxNested = 8
)

// inspection follows one command into the scripts and the files behind it.
type inspection struct {
	t       *tree
	c       *Command
	scripts map[string]bool // seen, by folder and name, called and read: a circle ends
	files   map[string]bool
	read    int
	nested  int
	// refused: it serves, ships, loads something from the network, or cannot
	// be followed to the end.
	refused bool
}

// inspect fills in what stands behind a command's words and reports whether it
// may be on the list.
func (t *tree) inspect(c *Command) bool {
	c.Script, c.Files, c.Hidden = nil, nil, false
	in := &inspection{t: t, c: c, scripts: map[string]bool{}, files: map[string]bool{}}
	dir := "."
	if c.Dir != "" {
		dir = path.Clean(filepath.ToSlash(c.Dir))
	}
	if !shownAsIs(c.Dir) {
		return false
	}
	if slices.Contains(t.notRun, plainWords(c.Text())) {
		return false
	}
	if c.Line != "" {
		in.line(dir, c.Line)
	} else {
		words := []word{{text: c.Program}}
		for _, a := range c.Args {
			words = append(words, word{text: a})
		}
		in.command(dir, words)
	}
	slices.SortFunc(c.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	return !in.refused
}

// shownAsIs reports a text that a person sees as it is: no control characters
// but line ends and tabs, no letters that are not seen or turn the others
// round, none that did not come through whole.
func shownAsIs(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool {
		switch r {
		case '\n', '\t':
			return false
		case utf8.RuneError, 0x2028, 0x2029, 0x115f, 0x1160, 0x3164, 0xffa0:
			return true
		}
		return unicode.In(r, unicode.Cc, unicode.Cf)
	})
}

// line reads what a shell would run.
func (in *inspection) line(dir, text string) {
	in.read += len(text)
	if in.refused || in.read > maxRead || in.nested > maxNested || !shownAsIs(text) {
		in.refused = true
		return
	}
	in.nested++
	defer func() { in.nested-- }()
	if slices.Contains(in.t.notRun, plainWords(text)) {
		in.refused = true
		return
	}
	for _, words := range split(text) {
		if slices.Contains(in.t.notRun, joined(words)) {
			in.refused = true
			return
		}
		dir = in.command(dir, words)
	}
}

var (
	assignRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	numberRe = regexp.MustCompile(`^[0-9.]+[smh]?$`)
	// npmVarRe is what npm puts into a script's environment from package.json.
	npmVarRe = regexp.MustCompile(`npm_package_`)
)

// wrappers run the command that stands after them.
var wrappers = set("cross-env", "cross-env-shell", "env", "dotenv", "dotenvx", "env-cmd", "time", "timeout", "nice", "nohup",
	"exec", "command", "eval", "xargs", "sudo", "winpty", "call", "start", "if", "then", "else", "elif", "while", "until", "do", "!", "{")

// command reads one command and gives the folder the next one runs in.
func (in *inspection) command(dir string, words []word) string {
	for _, w := range words {
		if w.quoted && strings.ContainsAny(w.text, " \t\n;&|(`") {
			in.line(dir, w.text) // sh -c "…", concurrently "…" "…"
		}
		if npmVarRe.MatchString(w.text) {
			in.manifest(dir)
			in.c.Hidden = true
		}
	}
	bases := in.named(dir, words)

	rest := words
	for {
		for len(rest) > 0 && assignRe.MatchString(rest[0].text) {
			rest = rest[1:]
		}
		if len(rest) == 0 {
			return dir
		}
		if !wrappers[programName(rest[0].text)] {
			break
		}
		rest = rest[1:]
		if i := slices.IndexFunc(rest, func(w word) bool { return w.text == "--" }); i >= 0 {
			rest = rest[i+1:]
		}
		for len(rest) > 0 && (strings.HasPrefix(rest[0].text, "-") || numberRe.MatchString(rest[0].text)) {
			rest = rest[1:]
		}
	}
	args := make([]string, 0, len(rest)-1)
	for _, w := range rest[1:] {
		args = append(args, w.text)
	}
	program := rest[0].text
	if program == "cd" || program == "pushd" {
		for _, a := range args {
			if to, ok := in.folder(dir, a); ok {
				return to
			}
		}
		if len(args) > 0 { // what follows runs in a folder nobody knows
			in.everyPackage()
		}
		return dir
	}
	if strings.ContainsAny(program, "$%") && !npmVarRe.MatchString(program) {
		in.c.Hidden = true
		in.add(File{Path: program, Unread: true})
	}
	if !strings.ContainsAny(program, "/\\$%*?") {
		// cmd.exe, which npm gives its scripts to on Windows, looks in the
		// folder before anywhere else.
		for _, end := range []string{".com", ".exe", ".bat", ".cmd"} {
			if in.addIfThere(path.Join(dir, program+end)) {
				in.c.Hidden = true
			}
		}
	}
	in.program(dir, programName(program), args, bases)
	return dir
}

// programName is a program without its folder and the ending Windows gives it.
func programName(p string) string {
	p = strings.ToLower(path.Base(filepath.ToSlash(strings.ReplaceAll(p, `\`, "/"))))
	for _, end := range []string{".exe", ".cmd", ".bat", ".ps1"} {
		p = strings.TrimSuffix(p, end)
	}
	return p
}

func (in *inspection) folder(dir, name string) (string, bool) {
	name = strings.ReplaceAll(name, `\`, "/")
	to := path.Join(dir, name)
	if name == "" || path.IsAbs(name) || filepath.IsAbs(name) || to == ".." || strings.HasPrefix(to, "../") {
		return "", false
	}
	abs, _, err := fsutil.ResolveInWorkspace(in.t.root, to)
	if err != nil {
		return "", false
	}
	st, err := os.Stat(abs)
	return to, err == nil && st.IsDir()
}

// codeEnds are the endings of files that are programs.
var codeEnds = set(".sh", ".bash", ".zsh", ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts", ".jsx", ".tsx", ".py", ".rb", ".pl", ".php", ".lua", ".ps1", ".bat", ".cmd", ".mk", ".gradle", ".kts")

// named takes down the files a command names, whether as an argument, after an
// "=" or in a variable set for it, and gives the folders it names.
func (in *inspection) named(dir string, words []word) (folders []string) {
	first := true // nothing but variables has stood before
	for _, w := range words {
		if in.refused {
			return folders
		}
		program := first && !assignRe.MatchString(w.text)
		first = first && !program
		if strings.Contains(w.text, "://") {
			continue
		}
		pieces := []string{w.text}
		if strings.ContainsAny(w.text, "=,") {
			pieces = append(pieces, strings.FieldsFunc(w.text, func(r rune) bool { return r == '=' || r == ',' })...)
		}
		if paths, ok := strings.CutPrefix(w.text, "PATH="); ok {
			// The programs are looked for in a folder of the project.
			for _, p := range strings.FieldsFunc(paths, func(r rune) bool { return r == ':' || r == ';' }) {
				if to, ok := in.folder(dir, p); ok {
					in.c.Hidden = true
					in.add(File{Path: to, Unread: true})
				}
			}
			continue
		}
		for _, piece := range pieces {
			// -f./x.mk, --file and the like: the path is what follows.
			for _, p := range []string{piece, strings.TrimLeft(piece, "-"), afterFlag(piece)} {
				if to, ok := in.folder(dir, p); ok && to != dir && !slices.Contains(folders, to) {
					folders = append(folders, to)
				}
				in.file(dir, p, program)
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
func (in *inspection) file(dir, name string, program bool) {
	name = strings.TrimPrefix(strings.ReplaceAll(name, `\`, "/"), "@")
	if name == "" || len(name) > 300 || strings.ContainsAny(name, "*?$%<>|\"'`\n\t") || strings.Contains(name, "...") || strings.HasSuffix(name, "/") {
		return
	}
	code := codeEnds[strings.ToLower(path.Ext(name))]
	runs := code || program && strings.Contains(name, "/")
	rel := path.Join(dir, name)
	outside := rel == ".." || strings.HasPrefix(rel, "../")
	if path.IsAbs(name) || filepath.IsAbs(name) || len(name) > 1 && name[1] == ':' {
		outside = true
		if r, err := filepath.Rel(in.t.root, filepath.FromSlash(name)); err == nil && filepath.IsLocal(r) {
			rel, outside = filepath.ToSlash(r), false
		}
	}
	if outside {
		if code {
			in.c.Hidden = true
			in.add(File{Path: name, Unread: true})
		}
		return
	}
	switch f, is := in.sum(rel); is {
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
}

type fileState int

const (
	missing fileState = iota
	aFile
	aFolder
	unreadable
)

// sum is the print of a file of the project: its content and, for a link, the
// file it leads to.
func (in *inspection) sum(rel string) (File, fileState) {
	f := File{Path: rel, Unread: true}
	abs, _, err := fsutil.ResolveInWorkspace(in.t.root, rel)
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
	}
	data, err := fsutil.ReadInWorkspace(in.t.root, abs)
	if err != nil {
		return f, unreadable
	}
	h := sha256.New()
	h.Write(data)
	if real, err := fsutil.RealPath(abs); err == nil {
		if top, err := fsutil.RealPath(in.t.root); err == nil {
			if to, err := filepath.Rel(top, real); err == nil && filepath.ToSlash(to) != rel {
				h.Write([]byte("\x00" + filepath.ToSlash(to)))
			}
		}
	}
	f.Sum, f.Unread = hex.EncodeToString(h.Sum(nil)), false
	return f, aFile
}

func (in *inspection) add(f File) {
	if in.files[f.Path] {
		return
	}
	if len(in.files) >= maxFiles || !shownAsIs(f.Path) {
		in.refused = true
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

// packageDir is the folder of the package.json that counts in a folder.
func (in *inspection) packageDir(dir string) string {
	for ; dir != "."; dir = path.Dir(dir) {
		if _, ok := in.t.packages[dir]; ok {
			return dir
		}
	}
	return "."
}

func (in *inspection) manifest(dir string) {
	in.addIfThere(path.Join(in.packageDir(dir), "package.json"))
}

// everyPackage is for what may run in any package of the project: nobody here
// can tell which.
func (in *inspection) everyPackage() {
	in.c.Hidden = true
	for _, dir := range in.t.folders {
		if _, ok := in.t.packages[dir]; ok {
			in.addIfThere(path.Join(dir, "package.json"))
		}
	}
}

// managerFiles say how a package manager runs a script: in which shell, with
// which options and variables, and with what program in its own place.
var managerFiles = []string{".npmrc", ".yarnrc", ".yarnrc.yml", ".pnp.cjs", ".pnp.loader.mjs", "pnpm-workspace.yaml", "bunfig.toml", ".env", ".env.local", ".env.test"}

func (in *inspection) managerSetup(dir string) {
	for ; ; dir = path.Dir(dir) {
		for _, name := range managerFiles {
			file := path.Join(dir, name)
			if in.files[file] || !in.addIfThere(file) || strings.HasPrefix(name, ".pnp") {
				continue
			}
			// script-shell=./x.sh, yarnPath: x.cjs, preload = ["./x.ts"]
			data, err := fsutil.ReadInWorkspace(in.t.root, filepath.Join(in.t.root, filepath.FromSlash(file)))
			if err != nil || len(data) > maxRead {
				continue
			}
			for _, w := range strings.FieldsFunc(string(data), func(r rune) bool { return strings.ContainsRune(" \t\r\n=,\"'[]{}", r) }) {
				in.file(dir, w, false)
			}
		}
		if pin := in.t.packages[dir].ManagerPin; pin != "" {
			sum := sha256.Sum256([]byte(pin))
			in.add(File{Path: path.Join(dir, "package.json") + "#packageManager", Sum: hex.EncodeToString(sum[:])})
		}
		if dir == "." {
			return
		}
	}
}

// script follows a script of a package, or of every package that has it.
func (in *inspection) script(dir, name string, everywhere bool) {
	if name == "" {
		return
	}
	if servesOrShips(name) || strings.ContainsAny(name, "$%`") {
		in.refused = true
		return
	}
	dirs := []string{in.packageDir(dir)}
	if everywhere {
		in.everyPackage()
		dirs = nil
		for _, d := range in.t.folders {
			if _, ok := in.t.packages[d]; ok {
				dirs = append(dirs, d)
			}
		}
	}
	for _, d := range dirs {
		in.managerSetup(d)
		p := in.t.packages[d]
		for _, n := range matching(p, name) {
			if servesOrShips(n) {
				in.refused = true
				return
			}
			called := d + "\x00\x00" + n
			if in.scripts[called] {
				continue
			}
			in.scripts[called] = true
			for _, step := range []string{"pre" + n, n, "post" + n} {
				in.body(d, step, p)
			}
		}
	}
}

func (in *inspection) body(dir, name string, p projectdoc.Package) {
	text := p.Scripts[name]
	id := dir + "\x00" + name
	if strings.TrimSpace(text) == "" || in.scripts[id] || in.refused {
		return
	}
	if len(in.c.Script) >= maxScripts {
		in.refused = true
		return
	}
	in.scripts[id] = true
	in.c.Script = append(in.c.Script, text)
	in.line(dir, text)
}

// matching are the scripts a name stands for: itself, or with a "*" all that
// are called so, by name.
func matching(p projectdoc.Package, name string) []string {
	if !strings.Contains(name, "*") {
		return []string{name}
	}
	parts := strings.Split(name, "*")
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	re, err := regexp.Compile("^" + strings.Join(parts, ".*") + "$")
	if err != nil {
		return nil
	}
	var out []string
	for n := range p.Scripts {
		if re.MatchString(n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}
