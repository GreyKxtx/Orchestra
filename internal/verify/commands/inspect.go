package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/projectdoc"
	"github.com/orchestra/orchestra/patch/fsutil"
)

const (
	maxNamedFile = 16 << 20
	maxFiles     = 64
	maxScripts   = 64
	maxDoubts    = 10
	// maxText is how much text of commands is read for one: scripts that call
	// each other may repeat it.
	maxText   = 256 << 10
	maxNested = 8
)

// inspection follows one command into the scripts and the files behind it.
//
// Two questions are answered apart. Whether it may be on the list: what serves
// or ships, loads, or leads nowhere is refused, and for that everything that
// can be a command is read as one. And whether it is Known: only where each
// part has a form that is read wholly. Whoever adds a form to the second makes
// a promise that nothing else of the project decides what runs.
type inspection struct {
	t      *tree
	c      *Command
	bodies map[string]bool // the scripts that stand in Script
	called map[string]bool // the scripts followed, with what is given to them
	files  map[string]bool
	setUp  map[string]bool
	text   int
	nested int
	quiet  int  // what is followed now may not be what runs: it is not shown
	every  bool // every package.json is taken down
	// collect: this is a line that is not to be run, and only the scripts and
	// targets it calls itself are wanted.
	collect bool
	calls   []string

	refused bool
	why     Note
}

// place is where a command runs. lost: nobody here can tell, and dir is only
// where it was before. chained: it is so only as long as each command waits for
// the one before to end well, as the cd itself did.
type place struct {
	dir           string
	lost, chained bool
}

func (t *tree) inspection(c *Command) *inspection {
	return &inspection{t: t, c: c, bodies: map[string]bool{}, called: map[string]bool{}, files: map[string]bool{}, setUp: map[string]bool{}}
}

// never takes down a row the document has for work, a demo or production. One
// of several commands may well test and build before it ships: what is called
// as a check there stays one.
func (t *tree) never(row []string) {
	steps := 0
	calls := make([][]string, len(row))
	for i, line := range row {
		in := t.inspection(&Command{})
		in.collect = true
		in.line(place{dir: "."}, line)
		calls[i] = in.calls
		parts, _ := split(line)
		for _, p := range parts {
			if len(p.words) > 0 && p.words[0].text != "cd" {
				steps++
			}
		}
		steps += max(0, len(in.calls)-1) // make test ship
	}
	for i, line := range row {
		checks := 0
		for _, id := range calls[i] {
			if steps > 1 && isCheckName(id[strings.LastIndex(id, "\x00")+1:]) {
				checks++
				continue
			}
			t.notCalled[id] = true
		}
		if checks == 0 || checks < len(calls[i]) {
			t.notRun = append(t.notRun, plainWords(line))
		}
	}
}

// inspect fills in what stands behind a command's words and reports whether it
// may be on the list.
func (t *tree) inspect(c *Command) (Note, bool) {
	c.Script, c.Files, c.Doubts, c.Hidden, c.Known, c.raw = nil, nil, nil, false, true, ""
	in := t.inspection(c)
	at := place{dir: "."}
	if c.Dir != "" {
		at.dir = path.Clean(filepath.ToSlash(c.Dir))
	}
	switch {
	case !looksAsItIs(c.Dir):
		in.refuse(Unseen, c.Dir)
	case slices.Contains(t.notRun, plainWords(c.Text())):
		in.refuse(NotACheck, "")
	case c.Line != "":
		in.line(at, c.Line)
	default:
		words := []word{{text: c.Program}}
		for _, a := range c.Args {
			words = append(words, word{text: a})
		}
		in.command(at, part{words: words})
	}
	if t.ctx.Err() != nil {
		in.doubt(OverLimit, "")
	}
	slices.SortFunc(c.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	return in.why, !in.refused
}

func (in *inspection) refuse(why Reason, detail string) {
	if in.refused || in.collect {
		return
	}
	in.refused, in.why = true, Note{why, shown(detail)}
}

// doubt: the command is not Known.
func (in *inspection) doubt(why Reason, detail string) {
	in.c.Known = false
	switch why {
	case UnknownOption, Variable, Setup:
	default:
		in.c.Hidden = true
	}
	note := Note{why, shown(detail)}
	if len(in.c.Doubts) < maxDoubts && !slices.Contains(in.c.Doubts, note) {
		in.c.Doubts = append(in.c.Doubts, note)
	}
}

// line reads what a shell would run.
func (in *inspection) line(at place, text string) {
	if in.refused {
		return
	}
	in.text += len(text)
	switch {
	case !utf8.ValidString(text):
		in.refuse(Unseen, "")
		return
	case in.text > maxText || in.nested >= maxNested:
		in.refuse(OverLimit, "scripts that call scripts")
		return
	}
	in.nested++
	defer func() { in.nested-- }()
	if !in.collect && slices.Contains(in.t.notRun, plainWords(text)) {
		in.refuse(NotACheck, text)
		return
	}
	parts, odd := split(text)
	if odd != "" {
		in.doubt(ShellForm, strings.Trim(odd, "\r"))
	}
	var outside []place // of the brackets that are open
	for _, p := range parts {
		switch {
		case in.refused || in.t.ctx.Err() != nil:
			return
		case p.bracket == '(':
			at = at.after(p.before)
			outside = append(outside, at)
		case p.bracket == ')':
			if n := len(outside); n > 0 {
				at, outside = outside[n-1], outside[:n-1]
			}
		case !in.collect && slices.Contains(in.t.notRun, joined(p.words)):
			in.refuse(NotACheck, joined(p.words))
		default:
			at = in.command(at.after(p.before), p)
		}
	}
}

// after is the place behind an operator.
func (at place) after(op string) place {
	at.lost = at.lost || at.chained && op != "" && op != "&&" && op != "|"
	return at
}

var (
	assignRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	numberRe = regexp.MustCompile(`^[0-9.]+[smh]?$`)
)

// npmVar is what npm puts into a script's environment from package.json.
const npmVar = "npm_package_"

// calmVars change nothing of what runs, whatever is in them.
var calmVars = set("NODE_ENV", "CI", "FORCE_COLOR", "NO_COLOR", "TZ", "LANG", "LC_ALL", "CGO_ENABLED")

// wrappers run the command that stands after them.
var wrappers = set("cross-env", "cross-env-shell", "env", "dotenv", "dotenvx", "env-cmd", "time", "timeout", "nice", "nohup",
	"exec", "command", "eval", "xargs", "sudo", "winpty", "call", "start", "if", "then", "else", "elif", "while", "until", "do", "!", "{")

// command reads one command and gives the place the next one runs in.
func (in *inspection) command(at place, p part) place {
	words := p.words
	for _, target := range p.targets {
		in.file(at.dir, target, false)
	}
	if at.lost {
		in.doubt(UnknownFolder, "")
	}
	prog := in.programOf(at.dir, words)
	if prog > 0 {
		// What some of the wrappers run stands after a "--". Where it is not
		// theirs but the program's, it does no harm to look.
		if end := slices.IndexFunc(words, func(w word) bool { return w.text == "--" }); end > prog && slices.ContainsFunc(words[:prog], func(w word) bool { return wrappers[programName(w.text)] && w.text != "cross-env" }) {
			in.quiet++
			in.command(at, part{words: words[end+1:]})
			in.quiet--
		}
	}
	for i, w := range words {
		if !in.legible(at.dir, w, i == prog) || strings.Contains(w.text, "\n") && strings.Contains(w.text, "/") && !said(words, i, prog) {
			in.refuse(Unseen, w.text)
			return at
		}
		if strings.Contains(w.text, npmVar) {
			in.addIfThere(path.Join(in.nearest(at.dir), "package.json"))
			in.doubt(Variable, npmVar)
		}
		in.quoted(at, words, i, prog)
	}
	bases := in.named(at.dir, words, prog)
	if prog < 0 || in.refused {
		return at
	}
	args := make([]string, 0, len(words))
	for _, w := range words[prog+1:] {
		args = append(args, w.text)
	}
	program := words[prog].text
	switch program {
	case "cd", "chdir":
		return in.changeFolder(at, p, prog, args)
	case "pushd", "popd":
		in.doubt(UnknownFolder, program)
		return place{dir: at.dir, lost: true}
	}
	if strings.ContainsAny(program, "$%") {
		in.doubt(UnknownProgram, program)
		if !strings.Contains(program, npmVar) {
			in.add(File{Path: program, Unread: true})
		}
	}
	in.shadowed(at.dir, program)
	in.program(at, program, args, bases)
	return at
}

// programOf is where the program stands among the words, after the variables
// set for it and the programs that only run another; -1 for none.
func (in *inspection) programOf(dir string, words []word) int {
	i := 0
	for {
		for ; i < len(words) && assignRe.MatchString(words[i].text); i++ {
			if name, _, _ := strings.Cut(words[i].text, "="); !calmVars[name] {
				in.doubt(Variable, name)
			}
		}
		if i >= len(words) {
			return -1
		}
		name := programName(words[i].text)
		if !wrappers[name] {
			return i
		}
		if name != "cross-env" || words[i].text != name {
			in.doubt(UnknownProgram, name)
		}
		in.shadowed(dir, words[i].text)
		i++
		for ; i < len(words) && words[i].text != "--" && (strings.HasPrefix(words[i].text, "-") || numberRe.MatchString(words[i].text)); i++ {
			in.doubt(UnknownOption, name+" "+words[i].text)
		}
		if i < len(words) && words[i].text == "--" {
			in.doubt(UnknownOption, name+" --")
			i++
		}
	}
}

// legible reports a word that may be shown to a person. A name that is not what
// it looks like may not: of a program, an option, a variable, a path. Of any
// other text what is not seen is written out.
func (in *inspection) legible(dir string, w word, program bool) bool {
	if looksAsItIs(w.text) {
		return true
	}
	if program || strings.HasPrefix(w.text, "-") || assignRe.MatchString(w.text) {
		return false
	}
	if isText(w) {
		return true // read as commands of its own, word by word
	}
	if strings.ContainsAny(w.text, `/\`) || codeEnds[strings.ToLower(path.Ext(w.text))] {
		return false
	}
	_, is := in.sum(path.Join(dir, w.text))
	return is == missing
}

// isText reports a word that may be a command line itself.
func isText(w word) bool { return w.quote != 0 && strings.ContainsAny(w.text, " \t\n;&|(`") }

var shells = set("sh", "bash", "zsh", "dash")

// ofShell: the word is the text of sh -c "…".
func ofShell(words []word, i, prog int) bool {
	return prog >= 0 && i == prog+2 && i == len(words)-1 && words[i-1].text == "-c" && shells[words[prog].text]
}

// said: the word is text for sure and no path.
func said(words []word, i, prog int) bool {
	return ofShell(words, i, prog) || prog >= 0 && i > prog && words[prog].text == "echo" && words[i].quote == '"' && !strings.ContainsAny(words[i].text, "`$")
}

// quoted reads a quoted word as a command line: sh -c "…", concurrently "…".
func (in *inspection) quoted(at place, words []word, i, prog int) {
	w := words[i]
	switch {
	case ofShell(words, i, prog):
		in.line(at, w.text)
	case !isText(w):
	case said(words, i, prog):
		// Only said.
	default:
		in.doubt(UnknownProgram, w.text)
		in.line(at, w.text)
	}
}

// changeFolder is cd. Where what follows runs is known when it surely went to a
// folder of the project.
func (in *inspection) changeFolder(at place, p part, prog int, args []string) place {
	sure := prog == 0 && len(args) == 1 && (p.before == "" || p.before == "&&" || p.before == ";") && (p.after == "" || p.after == "&&" || p.after == ";")
	if sure && !at.lost {
		if to := in.t.folder(at.dir, args[0]); to.ok {
			if to.linked {
				in.doubt(UnknownFolder, args[0])
			}
			return place{dir: to.rel, chained: at.chained || p.before == "&&"}
		}
	}
	in.doubt(UnknownFolder, strings.Join(args, " "))
	return place{dir: at.dir, lost: true}
}

// programName is a program without its folder and the ending Windows gives it.
func programName(p string) string {
	p = strings.ToLower(path.Base(filepath.ToSlash(strings.ReplaceAll(p, `\`, "/"))))
	for _, end := range []string{".exe", ".cmd", ".bat", ".ps1"} {
		p = strings.TrimSuffix(p, end)
	}
	return p
}

// shadowed looks for a file that cmd.exe, which npm gives its scripts to on
// Windows, would run in place of the program: it looks in the folder before
// anywhere else, and adds the endings itself.
func (in *inspection) shadowed(dir, program string) {
	program = strings.ReplaceAll(program, `\`, "/")
	if strings.ContainsAny(program, "$%*?:") || path.IsAbs(program) || !inside(path.Join(dir, program)) {
		return
	}
	for _, end := range []string{".com", ".exe", ".bat", ".cmd", ".vbs", ".vbe", ".js", ".jse", ".wsf", ".wsh", ".msc"} {
		if in.addIfThere(path.Join(dir, program+end)) {
			in.doubt(UnknownProgram, program+end)
		}
	}
}

func inside(rel string) bool { return rel != ".." && !strings.HasPrefix(rel, "../") }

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
	if t.looks++; t.looks > maxLooks || t.ctx.Err() != nil {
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
		if in.refused || in.t.looks > maxLooks || in.t.ctx.Err() != nil {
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
			// -f./x.mk, --file and the like: the path is what follows.
			names := []string{piece}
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
	name = strings.TrimPrefix(strings.ReplaceAll(name, `\`, "/"), "@")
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
	if t.looks++; t.looks > maxLooks || t.ctx.Err() != nil {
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

// nearest is the folder of the package.json that counts in a folder, "." when
// there is none.
func (in *inspection) nearest(dir string) string {
	for ; dir != "."; dir = path.Dir(dir) {
		if in.t.readPackage(dir).state != missing {
			return dir
		}
	}
	return "."
}

// everyPackage is for what may run in any package of the project: nobody here
// can tell which.
func (in *inspection) everyPackage() {
	in.doubt(AnyPackage, "")
	if in.every {
		return
	}
	in.every = true
	for _, dir := range in.t.folders {
		if len(in.files) >= maxFiles || in.t.ctx.Err() != nil {
			in.doubt(OverLimit, fmt.Sprintf("%d files", maxFiles))
			return
		}
		if in.t.readPackage(dir).state == aFile {
			in.addIfThere(path.Join(dir, "package.json"))
		}
	}
}

// setupFiles say how a package manager runs a script: in which shell, with
// which options and variables, and with what program in its own place. Each
// with the managers that read it.
var setupFiles = []struct {
	name string
	of   map[string]bool
}{
	{".npmrc", set("npm", "pnpm", "bun", "yarn")}, {".yarnrc", set("yarn")}, {".yarnrc.yml", set("yarn")}, {".pnp.cjs", nil}, {".pnp.loader.mjs", nil},
	{"pnpm-workspace.yaml", set("pnpm")}, {"bunfig.toml", set("bun")}, {".env", set("bun")}, {".env.local", set("bun")}, {".env.test", set("bun")},
}

// calmSetup are the settings that do not change what runs. yarnPath does, and
// the file it names is taken down.
var calmSetup = set("registry", "save-exact", "save-prefix", "engine-strict", "legacy-peer-deps", "strict-peer-dependencies", "auto-install-peers",
	"fund", "audit", "loglevel", "package-lock", "packages", "nodelinker", "node-linker", "enabletelemetry", "yarnpath")

func (in *inspection) managerSetup(manager, dir string) {
	if manager == "yarnpkg" {
		manager = "yarn"
	}
	for ; ; dir = path.Dir(dir) {
		if in.setUp[manager+"\x00"+dir] {
			return // and the folders above it
		}
		in.setUp[manager+"\x00"+dir] = true
		for _, s := range setupFiles {
			file := path.Join(dir, s.name)
			if in.addIfThere(file) && s.of != nil {
				in.setting(dir, file, s.of[manager])
			}
		}
		p := in.t.readPackage(dir)
		if p.ManagerPin != "" {
			in.pin(path.Join(dir, "package.json")+"#packageManager", p.ManagerPin)
		}
		if p.ManagerSetup != "" {
			in.pin(path.Join(dir, "package.json")+"#setup", p.ManagerSetup)
		}
		if dir == "." {
			return
		}
	}
}

// setting reads one of the files: script-shell=./x.sh, yarnPath: x.cjs,
// preload = ["./x.ts"].
func (in *inspection) setting(dir, file string, counts bool) {
	state := in.t.takes(file)
	if state != aFile {
		in.doubt(Setup, file)
		return
	}
	data, err := fsutil.ReadInWorkspace(in.t.root, filepath.Join(in.t.root, filepath.FromSlash(file)))
	if err != nil || len(data) > maxText {
		in.doubt(Setup, file)
		return
	}
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.IndexByte("#;", line[0]) >= 0 {
			continue
		}
		for _, w := range strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(" \t=,\"'[]{}", r) }) {
			in.file(dir, w, false)
		}
		key := line
		if i := strings.IndexAny(line, "=:"); i > 0 && line[0] != '@' && !strings.HasPrefix(line, "//") {
			key = line[:i]
		}
		if key = strings.ToLower(strings.TrimSpace(key)); counts && !calmSetup[key] && !strings.HasPrefix(key, "- ") && key[0] != '@' && !strings.HasPrefix(key, "//") {
			in.doubt(Setup, file+": "+head(key))
		}
	}
}

func head(s string) string {
	if r := []rune(s); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return s
}

// pin takes down a line of a build file that chooses the program itself.
func (in *inspection) pin(name, value string) {
	sum := sha256.Sum256([]byte(value))
	in.add(File{Path: name, Sum: hex.EncodeToString(sum[:])})
}

type goLines struct {
	text  string
	state fileState
}

// goLines are the lines of a go.mod or a go.work that choose the toolchain.
func (t *tree) goLines(file string) goLines {
	got, ok := t.pins[file]
	if !ok {
		if got.state = t.takes(file); got.state == aFile {
			lines, ok := projectdoc.ReadGoLines(t.root, file)
			if got.text = strings.Join(lines, "\n"); !ok {
				got.state = unreadable
			}
		}
		t.pins[file] = got
	}
	return got
}

// goPins takes down the toolchain the go command is told to use: the one that
// is installed loads it and hands over.
func (in *inspection) goPins(at place) {
	module := false
	for _, name := range []string{"go.mod", "go.work"} {
		for dir := at.dir; ; dir = path.Dir(dir) {
			file := path.Join(dir, name)
			if lines := in.t.goLines(file); lines.state != missing {
				if lines.state != aFile {
					in.doubt(UnreadFile, file)
				} else {
					in.pin(file+"#go", lines.text)
				}
				module = true
				break
			}
			if dir == "." {
				break
			}
		}
	}
	if !module {
		in.doubt(UnknownFolder, "no go.mod")
	}
}

// matching are the scripts of a package a pattern stands for, by name: a "*"
// for anything, or, as pnpm has it, an expression between slashes.
func matching(p projectdoc.Package, pattern string) []string {
	expr := ""
	if inner, ok := strings.CutPrefix(pattern, "/"); ok && strings.Contains(inner, "/") {
		expr = inner[:strings.LastIndex(inner, "/")]
	} else if strings.Contains(pattern, "*") {
		parts := strings.Split(pattern, "*")
		for i := range parts {
			parts[i] = regexp.QuoteMeta(parts[i])
		}
		expr = "^" + strings.Join(parts, ".*") + "$"
	} else if strings.TrimSpace(p.Scripts[pattern]) != "" {
		return []string{pattern}
	} else {
		return nil
	}
	re, err := regexp.Compile(expr)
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

// script follows a script by its name. everywhere: in whatever packages have
// it, and then none is shown, as nobody here knows which one runs. pattern: the
// name may stand for several.
func (in *inspection) script(at place, manager, name string, extra []string, everywhere, pattern bool) {
	switch {
	case !looksAsItIs(name):
		in.refuse(Unseen, name)
	case servesOrShips(name):
		in.refuse(NotACheck, name)
	case name == "" || strings.ContainsAny(name, "$%`"):
		in.refuse(NotFound, name)
	}
	if in.refused {
		return
	}
	if everywhere || at.lost {
		in.everyPackage()
		again := "\x00" + name + "\x00" + strings.Join(extra, "\x00")
		if in.called[again] {
			return
		}
		in.called[again] = true
		in.quiet++
		defer func() { in.quiet-- }()
		any := false
		for _, dir := range in.t.folders {
			if in.refused || in.t.ctx.Err() != nil {
				return
			}
			if p := in.t.readPackage(dir); p.state == aFile {
				if !in.works(len(p.Scripts), name) {
					return
				}
				for _, n := range matching(p.Package, name) {
					any = true
					in.call(dir, manager, n, extra)
				}
			}
		}
		if !any {
			in.refuse(NotFound, name)
		}
		return
	}
	dir := in.nearest(at.dir)
	p := in.t.readPackage(dir)
	switch {
	case p.state == missing:
		in.refuse(NotFound, name)
		return
	case p.state != aFile:
		in.refuse(p.state.why(), path.Join(dir, "package.json"))
		return
	case manager == "npm" && dir != at.dir && in.ownPrefix(at.dir, dir):
		in.refuse(NotFound, name)
		return
	}
	names := []string{name}
	if pattern {
		if !in.works(len(p.Scripts), name) {
			return
		}
		names = matching(p.Package, name)
	} else if strings.TrimSpace(p.Scripts[name]) == "" {
		names = nil
	}
	if len(names) == 0 {
		in.refuse(NotFound, name)
	}
	in.managerSetup(manager, dir)
	for _, n := range names {
		in.call(dir, manager, n, extra)
	}
}

// works counts how many names a pattern is held against, and one for a plain
// name; past the bound the command is not followed further.
func (in *inspection) works(names int, pattern string) bool {
	if !strings.ContainsAny(pattern, "*/") {
		names = 1
	}
	if in.t.work += names; in.t.work > maxWork {
		in.refuse(OverLimit, "names of scripts")
		return false
	}
	return true
}

// ownPrefix: npm also stops at a folder with node_modules in it, and finds no
// package.json there.
func (in *inspection) ownPrefix(from, to string) bool {
	for ; from != to && from != "."; from = path.Dir(from) {
		if in.t.folder(from, "node_modules").ok {
			return true
		}
	}
	return false
}

// call follows one script of the package in dir.
func (in *inspection) call(dir, manager, name string, extra []string) {
	id := dir + "\x00" + name
	if in.collect {
		// With words of its own it is another command: a test run that watches
		// does not take the tests off the list.
		if len(extra) == 0 {
			in.calls = append(in.calls, id)
		}
		return
	}
	if in.t.notCalled[id] || servesOrShips(name) {
		in.refuse(NotACheck, name)
		return
	}
	with := id + "\x00" + strings.Join(extra, "\x00")
	if in.called[with] {
		return
	}
	in.called[with] = true
	in.body(dir, "pre"+name, nil)
	in.body(dir, name, extra)
	in.body(dir, "post"+name, nil)
}

func (in *inspection) body(dir, name string, extra []string) {
	text := in.t.readPackage(dir).Scripts[name]
	if strings.TrimSpace(text) == "" || in.refused {
		return
	}
	if id := dir + "\x00" + name; in.quiet == 0 && !in.bodies[id] {
		if len(in.c.Script) >= maxScripts {
			in.refuse(OverLimit, fmt.Sprintf("%d scripts", maxScripts))
			return
		}
		in.bodies[id] = true
		in.c.Script = append(in.c.Script, shown(text))
		sum := sha256.Sum256([]byte(in.c.raw + text))
		in.c.raw = hex.EncodeToString(sum[:])
	}
	// The manager puts what it was given at the end of the script.
	for _, e := range extra {
		if plainRe.MatchString(e) {
			text += " " + e
		} else {
			in.doubt(UnknownOption, e)
			text += " '" + e + "'"
		}
	}
	in.line(place{dir: dir}, text)
}
