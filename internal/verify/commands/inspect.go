package commands

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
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
// part has a rule in known.go. A part without one is followed all the same, but
// nothing of that is shown: it may be another script that runs.
type inspection struct {
	t      *tree
	c      *Command
	bodies map[string]bool // the scripts in the key; Script shows the ones that are sure
	called map[string]bool // the scripts followed, with what is given to them
	files  map[string]bool
	setUp  map[string]bool
	active map[string]bool // the scripts that run now, each called by the one before
	within []string        // the folders of their packages: the programs of these come first
	// installs are the folders whose manager may install first, and besides is
	// set while what runs there is read: nothing of it takes the command off.
	installs []string
	besides  bool
	text     int
	nested   int
	matched  int  // the commands that have their rule
	quiet    int  // what is followed now may not be what runs: it is not shown, and there is a doubt
	every    bool // every package.json is taken down
	// collect: this is a line that is not to be run, and only the scripts and
	// targets it calls itself are wanted, by its steps.
	collect bool
	calls   []call
	steps   []step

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
	return &inspection{t: t, c: c, bodies: map[string]bool{}, called: map[string]bool{}, files: map[string]bool{}, active: map[string]bool{}, setUp: map[string]bool{}}
}

// inspect fills in what stands behind a command's words and reports whether it
// may be on the list.
func (t *tree) inspect(c *Command) (Note, bool) {
	c.Script, c.Files, c.Doubts, c.Besides, c.Hidden, c.Known, c.raw = nil, nil, nil, nil, false, false, ""
	in := t.inspection(c)
	at := place{dir: "."}
	if c.Dir != "" {
		at.dir = path.Clean(filepath.ToSlash(c.Dir))
	}
	switch {
	case !looksAsItIs(c.Dir):
		in.refuse(Unseen, c.Dir)
	case t.namedOff(c):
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
	in.installScripts()
	if t.ctx.Err() != nil {
		in.doubt(OverLimit, "")
	}
	if shown(c.Dir) != c.Dir {
		in.doubt(Unseen, c.Dir)
	}
	c.Known = !in.refused && in.matched > 0 && len(c.Doubts) == 0
	slices.SortFunc(c.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	return in.why, !in.refused
}

func (in *inspection) refuse(why Reason, detail string) {
	if in.refused || in.collect {
		return
	}
	if in.besides {
		in.doubt(why, detail)
		return
	}
	in.refused, in.why = true, Note{why, shown(detail)}
}

// doubt: the command is not Known.
func (in *inspection) doubt(why Reason, detail string) {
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

// beside tells of what may run or choose beside the words shown.
func (in *inspection) beside(why Reason, detail string) {
	note := Note{why, shown(detail)}
	if slices.Contains(in.c.Besides, note) {
		return
	}
	if len(in.c.Besides) >= maxScripts {
		in.doubt(OverLimit, "what may run besides")
		return
	}
	in.c.Besides = append(in.c.Besides, note)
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
	if !in.collect && in.t.notRun[plainWords(text)] {
		in.refuse(NotACheck, text)
		return
	}
	parts, _ := split(text)
	if odd, ok := notPlain(text); !ok {
		in.quiet++
		defer func() { in.quiet-- }()
		in.doubt(ShellForm, odd)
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

// wrappers run the command that stands after them.
var wrappers = set("cross-env", "cross-env-shell", "env", "dotenv", "dotenvx", "env-cmd", "time", "timeout", "nice", "nohup",
	"exec", "command", "eval", "xargs", "sudo", "winpty", "call", "start", "if", "then", "else", "elif", "while", "until", "do", "!", "{")

// command reads one command and gives the place the next one runs in.
func (in *inspection) command(at place, p part) place {
	words := p.words
	for _, target := range p.targets {
		in.file(at.dir, target, false)
	}
	if len(words) == 0 || !in.works(1) {
		return at
	}
	plain := make([]string, len(words))
	for i, w := range words {
		plain[i] = w.text
	}
	prog := in.programOf(at, words)
	if why, ok := in.listed(at, plain); ok {
		in.matched++
	} else if why.Reason == MayInstall {
		in.doubt(why.Reason, why.Detail) // and the script is sure
	} else {
		hidden := in.c.Hidden
		in.doubt(why.Reason, why.Detail)
		if why.Reason == UnknownProgram && sayers[words[0].text] {
			in.c.Hidden = hidden
		}
		in.quiet++
		defer func() { in.quiet-- }()
	}
	if prog >= 0 {
		if in.collect {
			from, own := len(in.calls), in.nested
			stays := func(words []string) bool {
				_, ok := in.listed(at, words)
				return ok && noEffect(words)
			}
			defer func() {
				if own == 1 && words[prog].text != "cd" {
					in.steps = append(in.steps, step{strings.Join(plain, " "), strings.Join(plain[prog:], " "), in.calls[from:], stays(plain), stays(plain[prog:])})
				}
			}()
		} else if in.t.notRun[strings.Join(plain, " ")] || in.t.notRun[strings.Join(plain[prog:], " ")] {
			in.refuse(NotACheck, strings.Join(plain, " "))
			return at
		}
	}
	if prog > 0 {
		// What some of the wrappers run stands after a "--". Where it is not
		// theirs but the program's, it does no harm to look.
		if end := slices.IndexFunc(words, func(w word) bool { return w.text == "--" }); end > prog && slices.ContainsFunc(words[:prog], func(w word) bool { return wrappers[programName(w.text)] && w.text != "cross-env" }) {
			in.command(at, part{words: words[end+1:]})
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
		return place{dir: at.dir, lost: true}
	}
	if strings.ContainsAny(program, "$%") {
		if !strings.Contains(program, npmVar) {
			in.add(File{Path: program, Unread: true})
		}
	}
	in.shadowed(at, program)
	if fromPackages[program] || askedForms[program] != nil || program == "npm" {
		in.shadowed(at, "node") // it starts them, and is looked for in the same places
	}
	in.versions(at.dir, program)
	if in.isTypeCheck(at, plain) {
		in.beside(ToolSettings, "tsc")
		return at
	}
	if forms[program] != nil && program != "go" && program != "npm" {
		in.beside(ToolSettings, program)
	}
	in.program(at, program, args, bases)
	return at
}

// programOf is where the program stands among the words, after the variables
// set for it and the programs that only run another; -1 for none.
func (in *inspection) programOf(at place, words []word) int {
	i := 0
	for {
		for ; i < len(words) && assignRe.MatchString(words[i].text); i++ {
			if name, _, _ := strings.Cut(words[i].text, "="); !in.collect {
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
		in.shadowed(at, words[i].text)
		i++
		for ; i < len(words) && words[i].text != "--" && (strings.HasPrefix(words[i].text, "-") || numberRe.MatchString(words[i].text)); i++ {
		}
		if i < len(words) && words[i].text == "--" {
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
		in.line(at, w.text)
	}
}

// changeFolder is cd. Where what follows runs is known when it surely went to a
// folder of the project.
func (in *inspection) changeFolder(at place, p part, prog int, args []string) place {
	sure := prog == 0 && len(args) == 1 && (p.before == "" || p.before == "&&" || p.before == ";") && (p.after == "" || p.after == "&&" || p.after == ";")
	if sure && !at.lost {
		if to := in.t.folder(at.dir, args[0]); to.ok {
			return place{dir: to.rel, chained: at.chained || p.before == "&&"}
		}
	}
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
