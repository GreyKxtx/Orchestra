package dbschema

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Scripts are read only for the clients of databases they call: what one is told
// may change a schema, and then the schema is not all in the files that are read.

var scripts = map[string]bool{".sh": true, ".bash": true, ".zsh": true, ".ksh": true, ".fish": true, ".ps1": true, ".bat": true, ".cmd": true, ".mk": true}

var (
	clients   = regexp.MustCompile(`(?i)^(?:psql|mysql|mariadb|sqlite3|sqlcmd|pg_restore|usql|pgcli|mysqlsh)(?:\.exe)?$`)
	makeVar   = regexp.MustCompile(`\$\((\w+)\)`)
	commands  = regexp.MustCompile("[^\n;|&()`]+")
	shellWord = regexp.MustCompile(`(?:"[^"\n]*"?|'[^'\n]*'?|[^\s"'])+`)
	assigned  = regexp.MustCompile(`(?im)^[ \t]*(?:(?:export|local|readonly|set)[ \t]+)?\$?(\w+)[ \t]*[:?]?=[ \t]*([^\n;|&]+)`)
	variable  = regexp.MustCompile(`^(?:\$\{?(\w+)\}?|%(\w+)%)$`)
	sets      = regexp.MustCompile(`^\$?\w+=`)
	inCase    = regexp.MustCompile(`^(?:.*(?:\bin|;;)[ \t]*)?(?:[ \t]*(?:[\w*.-]+|"[\w*.-]+"|'[\w*.-]+')[ \t]*\|)*[ \t]*$`)
	ofCase    = regexp.MustCompile(`^[ \t]*(?:\|[ \t]*[\w*.-]+[ \t]*)*\)`)
)

// The sign at the end of a line that makes the next one a part of it, by the
// ending of the file; in every other a shell reads the lines.
var wrapped = map[string]*regexp.Regexp{
	"":     regexp.MustCompile(`\\\r?\n`),
	".ps1": regexp.MustCompile("`\r?\n"),
	".bat": regexp.MustCompile(`\^\r?\n`),
	".cmd": regexp.MustCompile(`\^\r?\n`),
}

// Words that stand before a command and are none.
var beforeCommand = wordSet(`IF THEN DO ELSE ELIF WHILE UNTIL EXEC EVAL TIME NOHUP CALL EXPORT LOCAL READONLY BUILTIN`)

// wrapper is a command that runs another.
type wrapper struct {
	verbs  string // one of them has to follow first
	names  int    // how many words come before the command: a container, a user, a host
	values string // the letters of the options with a value
}

var wrappers = map[string]wrapper{
	"sudo": {values: "ughp"}, "doas": {values: "u"}, "env": {values: "u"}, "xargs": {values: "InPLd"}, "nice": {values: "n"},
	"timeout": {names: 1, values: "sk"}, "su": {names: 1}, "gosu": {names: 1}, "su-exec": {names: 1}, "runuser": {values: "u"},
	"ssh": {names: 1, values: "piloF"}, "sh": {}, "bash": {}, "zsh": {}, "cmd": {}, "powershell": {}, "pwsh": {}, "wsl": {},
	"docker": {" exec run ", 1, "epvuwhlm"}, "docker-compose": {" exec run ", 1, "epvuw"}, "podman": {" exec run ", 1, "epvuwhlm"},
	"nerdctl": {" exec run ", 1, "epvuwhlm"}, "kubectl": {" exec ", 1, "nc"}, "oc": {" exec ", 1, "nc"},
	"start-process": {}, "invoke-expression": {}, "cross-env": {}, "iex": {}, "command": {},
}

var optionsAlone = wordSet(`--RM --INTERACTIVE --TTY --DETACH --PRIVILEGED --INIT --NO-DEPS --LOGIN --PRESERVE-ENV --STDIN --NO-TTY`)

// clientIn finds the client that a command runs. at is where the command
// begins, and vars the names that stand for one.
func clientIn(command string, at int, vars map[string]string) (from, to int, ok bool) {
	return clientAt(command, at, vars, 8)
}

// clientAt looks through so many commands that run another. Below them it is
// not asked any more what runs what: the first client there is taken.
func clientAt(command string, at int, vars map[string]string, deep int) (from, to int, ok bool) {
	words := shellWord.FindAllStringIndex(command, -1)
	word := func(i int) string { return command[words[i][0]:words[i][1]] }
	if deep == 0 {
		for i, w := range words {
			if clients.MatchString(clientName(word(i))) {
				return at + w[0], at + w[1], true
			}
		}
		return 0, 0, false
	}
	rest := func(i int) (int, int, bool) { return clientAt(command[words[i][0]:], at+words[i][0], vars, deep-1) }
	for i := 0; i < len(words); i++ {
		w := word(i)
		start := words[i][0]
		if i == 0 {
			short := strings.TrimLeft(w, "@-+{!") // of a recipe
			start += len(w) - len(short)
			w = short
		}
		bare := strings.Trim(w, `"'`)
		name := strings.ToLower(bare[strings.LastIndexAny(bare, `/\`)+1:])
		v := variable.FindStringSubmatch(bare)
		switch {
		case bare == "" || bare == "!" || beforeCommand[strings.ToUpper(bare)]:
			continue
		case clients.MatchString(name):
			next := ""
			if i+1 < len(words) {
				next = word(i + 1)
			}
			if strings.HasPrefix(next, "=") || next == "--version" {
				return 0, 0, false
			}
			return at + start, at + words[i][1], true
		case v != nil && vars[v[1]+v[2]] != "":
			return at + start, at + words[i][1], true
		case sets.MatchString(w):
			continue
		case i+1 < len(words) && word(i+1) == "=": // $x = psql
			i++
			continue
		case w != bare && strings.ContainsAny(bare, " \t"):
			return clientAt(bare, at+start+strings.Index(w, bare), vars, deep-1)
		}
		by, runs := wrappers[strings.TrimSuffix(name, ".exe")]
		if !runs {
			for ; i+1 < len(words); i++ {
				if word(i) == "--" { // dotenv -- psql
					return rest(i + 1)
				}
				// Whatever runs it: $(COMPOSE) exec db psql -c, retry 5 psql -c.
				if next := word(i + 1); i+2 < len(words) && clients.MatchString(clientName(next)) && strings.HasPrefix(word(i+2), "-") {
					return at + words[i+1][0], at + words[i+1][1], true
				}
			}
			return 0, 0, false
		}
		if i++; by.verbs != "" {
			for i < len(words) && !strings.Contains(by.verbs, " "+word(i)+" ") {
				i++
			}
			i++
		}
		for names := by.names; i < len(words); i++ {
			switch w := word(i); {
			case w == "--":
				names = 0
			case name == "command" && strings.EqualFold(w, "-v"):
				return 0, 0, false // it asks whether there is one
			case (by.values == "" && strings.HasPrefix(w, "-") && strings.HasSuffix(w, "c") || strings.EqualFold(w, "/c") || strings.EqualFold(w, "-command")) && i+1 < len(words):
				return rest(i + 1)
			case strings.HasPrefix(w, "--"):
				if !strings.Contains(w, "=") && !optionsAlone[strings.ToUpper(w)] {
					i++
				}
			case strings.HasPrefix(w, "-"):
				if len(w) > 1 && strings.IndexByte(by.values, w[len(w)-1]) >= 0 {
					i++
				}
			case names > 0:
				names--
			default:
				return rest(i)
			}
		}
	}
	return 0, 0, false
}

func isScript(file string) bool {
	switch base := strings.ToLower(path.Base(file)); base {
	case "makefile", "gnumakefile", "justfile", "taskfile.yml", "taskfile.yaml", "taskfile.dist.yml", "taskfile.dist.yaml":
		return true
	default:
		return scripts[path.Ext(base)]
	}
}

// callsForMore is one that is given the arguments of who called the script.
var callsForMore = regexp.MustCompile(`\$[@*]|%\*|\$\{(?:\w+\[)?[@*]\]?\}|\{\{[^}]*\bCLI_ARGS\b[^}]*\}\}`)

// call is what a client is told, as far as a script says it.
type call struct {
	words  []string
	files  []string // that are read in place of what is typed
	texts  []string
	opaque bool // the rest of it cannot be read
	end    int
}

// readCall reads one command to its end. Its place in the script may be inside
// a text for another shell, that outer begins and ends.
func readCall(src string, at int, outer byte) (c call) {
	const (
		aWord = iota
		aFile
		aText
		nothing
	)
	var b strings.Builder
	mode, has, outside := aWord, false, false
	flush := func() {
		if has {
			switch w := b.String(); mode {
			case aFile:
				c.files = append(c.files, w)
			case aText:
				c.texts = append(c.texts, w)
			case aWord:
				if !outside {
					c.words = append(c.words, w)
				}
			}
			mode, has = aWord, false
		}
		b.Reset()
	}
	i, body := at, -1 // where the text of a here-document goes on
	for ; i < len(src); i++ {
		ch := src[i]
		if outer != 0 && ch == outer && !outside {
			flush()
			outside = true // only what is given to it can follow
			continue
		}
		if strings.IndexByte("\n;&|()`", ch) >= 0 {
			break
		}
		switch ch {
		case ' ', '\t', '\r':
			flush()
		case '>':
			if s := b.String(); s == "1" || s == "2" {
				b.Reset()
				has = false
			}
			flush()
			mode = nothing
			for i+1 < len(src) && (src[i+1] == '>' || src[i+1] == '&') {
				i++
			}
		case '<':
			flush()
			if strings.HasPrefix(src[i:], "<<<") {
				i += 2
				mode = aText
			} else if m := hereDocument.FindStringSubmatch(src[i:]); m != nil {
				i += len(m[0]) - 1
				from := max(body, i)
				n := strings.IndexByte(src[from:], '\n')
				start := min(from+n+1, len(src))
				stop, found := start, false
				for n >= 0 && !found {
					from += n + 1
					line, _, more := strings.Cut(src[from:], "\n")
					if found = strings.TrimSpace(line) == m[1]; !found {
						stop = min(from+len(line)+1, len(src))
					}
					if n = len(line); !more {
						break
					}
				}
				if body = from; !found {
					c.opaque = true
				}
				c.texts = append(c.texts, src[start:stop])
			} else {
				mode = aFile
			}
		case '"', '\'', '\\':
			quote := src[i : i+1]
			if ch == '\\' {
				if i+1 == len(src) || src[i+1] != '"' && src[i+1] != '\'' {
					if i+1 < len(src) && src[i+1] != '\n' {
						i++
					}
					b.WriteByte(src[i])
					has = true
					continue
				}
				quote = src[i : i+2]
			}
			text, n, ok := quotedText(src[i+len(quote):], quote)
			if !ok {
				c.opaque, c.end = true, len(src)
				return c
			}
			b.WriteString(text)
			has = true
			i += len(quote) + n - 1
		case '$':
			if n := substitution(src[i:]); n < 0 {
				c.opaque, c.end = true, len(src)
				return c
			} else if n > 0 {
				b.WriteString(hole)
				i += n - 1
			} else {
				b.WriteByte(ch)
			}
			has = true
		default:
			b.WriteByte(ch)
			has = true
		}
	}
	flush()
	c.opaque = c.opaque || mode == aFile || mode == aText
	c.end = i
	return c
}

// longest is how far is looked for the end of a $( … ), and how much of a
// variable is kept: both may be read again at every place they stand in.
const longest = 1024

var hereDocument = regexp.MustCompile(`^<<[-~]?[ \t]*["'\\]?(\w+)["']?`)

// quotedText reads to the quote that closes, and gives how long it was with it.
func quotedText(src, quote string) (text string, n int, ok bool) {
	var b strings.Builder
	for i := 0; i < len(src); i++ {
		if strings.HasPrefix(src[i:], quote) {
			return b.String(), i + len(quote), true
		}
		if quote != "'" {
			if src[i] == '\\' && i+1 < len(src) && strings.IndexByte("\"$`\\", src[i+1]) >= 0 {
				i++
			} else if m := substitution(src[i:]); m < 0 {
				return "", 0, false
			} else if m > 0 {
				b.WriteString(hole)
				i += m - 1
				continue
			}
		}
		b.WriteByte(src[i])
	}
	return "", 0, false
}

// substitution gives how long the $( … ) is that begins there, 0 for none and
// -1 when it is too long to look for its end.
func substitution(src string) int {
	if !strings.HasPrefix(src, "$(") {
		return 0
	}
	depth := 0
	for i := range min(len(src), longest) {
		switch src[i] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	if len(src) > longest {
		return -1
	}
	return 0
}

// optionsOf is the letters of a client's options: those with a value, and of
// these the ones for a text and for a file.
type optionsOf struct{ values, texts, files string }

var (
	ofPsql    = optionsOf{"cdfhopvFLPRTU", "c", "f"}
	ofMySQL   = optionsOf{"euhPDS", "e", ""}
	clientsBy = map[string]optionsOf{
		"psql": ofPsql, "usql": ofPsql, "pgcli": ofPsql, "mysql": ofMySQL, "mariadb": ofMySQL,
		"mysqlsh": {"efuhPDS", "e", "f"}, "sqlcmd": {"QqiSUPdvotlhsmwaKHV", "Qq", "i"},
	}
)

// given sorts what stands after a client into what it runs. ok is false when
// something may be missing.
func (c *call) given() (texts, files []string, ok bool) {
	client := clientName(c.words[0])
	texts, files, ok = c.texts, c.files, !c.opaque
	if client == "pg_restore" {
		return nil, nil, false
	}
	opts, sqlite, database := clientsBy[client], client == "sqlite3", false
	for i := 1; i < len(c.words); i++ {
		w := c.words[i]
		value := func() string {
			if i++; i < len(c.words) {
				return c.words[i]
			}
			ok = false
			return ""
		}
		switch {
		case callsForMore.MatchString(w):
			ok = false
		case sqlite && len(w) > 1 && w[0] == '-':
			switch strings.TrimLeft(w, "-") {
			case "cmd":
				texts = append(texts, value())
			case "init":
				files = append(files, value())
			case "separator", "newline", "nullvalue", "maxsize", "mmap", "vfs":
				value()
			}
		case sqlite && database:
			texts = append(texts, w)
		case strings.HasPrefix(w, "--"):
			name, v, has := strings.Cut(w, "=")
			switch strings.ToLower(name) {
			case "--command", "--execute", "--query", "--init-command":
				if !has {
					v = value()
				}
				texts = append(texts, v)
			case "--file", "--input-file":
				if !has {
					v = value()
				}
				files = append(files, v)
			}
		case len(w) > 1 && w[0] == '-':
			for j := 1; j < len(w); j++ {
				if strings.IndexByte(opts.values, w[j]) < 0 {
					if w[j] == 'p' {
						break // the password of MySQL
					}
					continue
				}
				v := w[j+1:]
				if v == "" {
					v = value()
				}
				if strings.IndexByte(opts.texts, w[j]) >= 0 {
					texts = append(texts, v)
				} else if strings.IndexByte(opts.files, w[j]) >= 0 {
					files = append(files, v)
				}
				break
			}
		case sqlite:
			database = true
		}
	}
	return texts, files, ok
}

func clientName(word string) string {
	word = strings.Trim(word, `"'`)
	return strings.TrimSuffix(strings.ToLower(word[strings.LastIndexAny(word, `/\`)+1:]), ".exe")
}

// script is what is known of one while its calls are read.
type script struct {
	src     string
	clients map[string]string   // what a variable that stands for a client is
	files   map[string][]string // the files of SQL a variable stands for, "" for others
	done    map[string]bool     // what runsOf has answered, by the word
	given   map[string]bool     // the names it gave

	left    int // how much may still be read
	since   int // how much was read since stopped was asked
	stopped func() bool
}

// read counts what is read, as some of it may be read more than once: a line for
// every pipe in it, a here-document for every client that has the same. It
// reports whether to go on: a script that takes many times its length cannot be
// read, and the pass may have been given up.
func (s *script) read(n int) bool {
	s.left -= n
	if s.since += n; s.since >= 32<<10 {
		if s.since = 0; s.stopped() {
			s.left = 0
		}
	}
	return s.left > 0
}

func (s *script) readCall(at int, outer byte) call {
	c := readCall(s.src, at, outer)
	n := c.end - at
	for _, text := range c.texts {
		n += len(text)
	}
	c.opaque = !s.read(n) || c.opaque
	return c
}

var (
	forEach   = regexp.MustCompile(`\bfor[ \t]+(\w+)[ \t]+in[ \t]+([^;\n]+)`)
	oneOf     = regexp.MustCompile(`^(?:\./)?\$+\{?(\w+)\}?$`)
	fromHere  = regexp.MustCompile(`^(?:` + hole + `|\$+\w+|\$+\{[^}]*\}|\{\{[^}]*\}\})/`)
	putIn     = regexp.MustCompile(`\$+\{[^}]*\}|\$+\w+|\{\{[^}]*\}\}|%\w+%|\$\([^)]*\)`)
	isCat     = wordSet(`CAT TYPE GC GET-CONTENT BAT`)
	inListing = wordSet(`LS SORT WILDCARD ECHO | DO`)
)

// listed gives the files of SQL that a list of a loop names.
func listed(list string) (files []string) {
	for _, w := range strings.Fields(list) {
		w = strings.Trim(strings.TrimPrefix(w, "$("), "`\"'()")
		if inListing[strings.ToUpper(w)] || strings.HasPrefix(w, "-") {
			continue
		}
		files = append(files, w)
	}
	return files
}

// runsOf gives the files a client is given in one word: their names, and with
// a "*" also the folders. They are of the project if it has them.
func (s *script) runsOf(file string) (runs []string, ok bool) {
	if file == "/dev/null" || file == "-" {
		return nil, true
	}
	if known, seen := s.done[file]; seen {
		return nil, known
	}
	defer func() { s.done[file] = ok }()
	all := []string{file}
	if m := oneOf.FindStringSubmatch(file); m != nil {
		all = s.files[m[1]]
	}
	if !s.read(8 * len(all)) {
		return nil, false
	}
	for _, f := range all {
		f = strings.ReplaceAll(f, `\`, "/")
		known := fromHere.ReplaceAllString(f, "")
		if strings.Contains(known, "*") {
			if known = strings.Trim(path.Clean(known), "/."); known != strings.TrimPrefix(f, "./") && !strings.Contains(known, "/") {
				return nil, false // in a folder that is not known
			}
		} else {
			known = path.Base(known)
		}
		if !strings.EqualFold(path.Ext(known), ".sql") || strings.ContainsAny(known, "${}%"+hole) {
			return nil, false
		}
		if !s.given[known] {
			s.given[known] = true
			runs = append(runs, known)
		}
	}
	return runs, len(all) > 0
}

// What a person or a script asks a client itself, by the client.
var (
	asksPsql   = regexp.MustCompile(`^\\(?:q|l\+?|d\w*[+S]*|c|connect|conninfo|set|unset|pset|x|t|a|timing|echo|copy|z|encoding|password|h|\?|s|g|gx|G)$`)
	asksSQLite = regexp.MustCompile(`^\.(?:tables|schema|headers?|mode|dump|quit|exit|index(?:es)?|databases|help|version|timeout|width|once|output|backup|show|nullvalue|separator|echo|bail|timer|stats|eqp)$`)
	command    = regexp.MustCompile(`\\(?:[A-Za-z]\w*[+S]*|[?!.])`)
)

// Statements that change no table, and what CREATE, ALTER or DROP may be about.
var (
	changesNone  = wordSet(`SELECT SHOW USE GRANT REVOKE INSERT UPDATE DELETE TRUNCATE SET BEGIN COMMIT ANALYZE VACUUM GO FLUSH PRAGMA`)
	besideTables = wordSet(`DATABASE USER ROLE EXTENSION`)
)

// changesNothing reads what a client is told to run, and gives the files it is
// sent to. ok is false when it changes a table, or may do so.
func (s *script) changesNothing(told string) (runs []string, ok bool) {
	run := func(file string) bool {
		more, known := s.runsOf(strings.Trim(strings.TrimSpace(file), `;'"`))
		runs = append(runs, more...)
		return known
	}
	if !s.read(16 * len(told)) { // SQL takes longer than the shell
		return nil, false
	}
	var sql strings.Builder
	for line := range strings.Lines(told) {
		line = strings.TrimSpace(line)
		if word, rest, _ := strings.Cut(line, " "); strings.HasPrefix(line, ".") {
			if word == ".read" && run(rest) || asksSQLite.MatchString(word) {
				continue
			}
			return nil, false
		}
		quotes, counted := 0, 0
		for _, m := range command.FindAllStringIndex(line, -1) {
			quotes, counted = quotes+strings.Count(line[counted:m[0]], "'"), m[0]
			if quotes%2 > 0 {
				continue
			}
			switch what := line[m[0]:m[1]]; {
			case what == `\i`, what == `\ir`, what == `\include`, what == `\include_relative`, what == `\.`:
				if !run(line[m[1]:]) {
					return nil, false
				}
			case what == `\gexec`:
				// What the query before it writes is run.
				before := sql.String()
				toks, _ := lex(before[strings.LastIndexByte(before, ';')+1:] + line[:m[0]])
				if toks = code("", toks); len(toks) > 3 && (toks[1].is("FORMAT") || toks[1].is("CONCAT")) {
					toks = toks[2:]
				}
				if len(toks) < 2 || toks[1].kind != text {
					return nil, false
				}
				if _, ok := s.changesNothing(strings.Trim(toks[1].text, "'")); !ok {
					return nil, false
				}
			case !asksPsql.MatchString(what):
				return nil, false
			}
			line = line[:m[0]] + ";"
			break
		}
		if word, rest, _ := strings.Cut(line, " "); strings.EqualFold(word, "source") {
			if !run(rest) {
				return nil, false
			}
			continue
		}
		sql.WriteString(line + "\n")
	}
	written := putIn.ReplaceAllString(sql.String(), hole)
	toks, closed := lex(written)
	if !closed || len(straysIn(written, toks, func(int, int) Place { return Place{} })) > 0 {
		return nil, false
	}
	for _, stmt := range split(toks) {
		if stmt = code("", stmt); len(stmt) == 0 {
			continue
		}
		about := len(stmt) > 1 && stmt[1].in(besideTables) && (stmt[0].is("CREATE") || stmt[0].is("ALTER") || stmt[0].is("DROP"))
		about = about || len(stmt) > 2 && stmt[0].is("ALTER") && stmt[1].is("DEFAULT") && stmt[2].is("PRIVILEGES")
		if !about && !stmt[0].in(changesNone) || stmt[0].is("SELECT") && slices.ContainsFunc(stmt, func(t token) bool { return t.is("INTO") }) {
			return nil, false
		}
	}
	return runs, true
}

// piped adds what the command before a pipe writes. at is where the command
// after it begins.
func (s *script) piped(at int, outer func(int) (byte, int), c *call) {
	before := strings.TrimRight(s.src[:at], " \t\r\n({&")
	if !strings.HasSuffix(before, "|") || strings.HasSuffix(before, "||") {
		return
	}
	pipe := len(before) - 1
	quote, from := outer(pipe)
	for {
		by := s.readCall(from, quote)
		if by.end < pipe && s.left > 0 {
			from = by.end + 1
			continue
		}
		for len(by.words) > 0 && (strings.Trim(by.words[0], "@-+!") == "" || beforeCommand[strings.ToUpper(by.words[0])]) {
			by.words = by.words[1:]
		}
		if by.end > pipe || by.opaque || len(by.words) == 0 {
			c.opaque = true
			return
		}
		args := by.words[1:]
		switch name := strings.ToUpper(strings.TrimLeft(by.words[0], "@-+")); {
		case isCat[name]:
			c.files = append(append(c.files, args...), by.files...)
			c.texts = append(c.texts, by.texts...)
		case name == "ECHO" || name == "PRINTF":
			for len(args) > 0 && strings.HasPrefix(args[0], "-") {
				args = args[1:]
			}
			c.texts = append(c.texts, strings.NewReplacer(`\\`, `\`, `\n`, "\n").Replace(strings.Join(args, " ")))
		default:
			c.opaque = true
		}
		return
	}
}

// keyOfTask is what stands before a command in a Taskfile.
var keyOfTask = regexp.MustCompile(`(?m)^[ \t]*(?:-[ \t]+)?[\w.:-]+:[ \t]`)

// pushes is a call of a tool that changes a database past its own files.
var pushes = regexp.MustCompile(`\b(?:drizzle-kit(?:@[\w.-]+)?|prisma(?:@[\w.-]+)?(?:[ \t]+[^\n;|&"]*)?[ \t]db)[ \t]+(?:--?[^\n;|&"]*[ \t])?push\b`)

// isNameOfCase reports whether what a ")" follows is a name in a "case" and no
// command in brackets; before is the text up to it, and all is false when more
// stands before that.
func isNameOfCase(before string, all bool) bool {
	n := strings.LastIndexByte(before, '\n') + 1
	if n == 0 && !all || strings.Contains(before[n:], "(") || !inCase.MatchString(before[n:]) {
		return false
	}
	// The line may go on with a command of the one above.
	above := strings.TrimSpace(before[:n])
	return above == "" || !strings.ContainsAny(above[len(above)-1:], "|&(")
}

// makersInScript looks for a client that is called and is told to change a
// table, or something that cannot be read. One that is only opened is for a
// person, and one that runs the project's own files of SQL does nothing that was
// not read: read says which there are. When it was stopped, the answer is none.
func makersInScript(file, src string, stopped func() bool) (out []maker, runs []string) {
	src = withoutComments(".sh", src)
	lines := linesOf(src)
	// All of it keeps its place.
	if strings.HasPrefix(strings.ToLower(path.Base(file)), "taskfile.") {
		src = keyOfTask.ReplaceAllStringFunc(src, func(s string) string { return strings.Repeat(" ", len(s)) })
	}
	joins := wrapped[strings.ToLower(path.Ext(file))]
	if joins == nil {
		joins = wrapped[""]
	}
	src = joins.ReplaceAllStringFunc(src, func(s string) string { return strings.Repeat(" ", len(s)) })
	src = makeVar.ReplaceAllString(src, "$${${1}}")
	if m := pushes.FindStringIndex(src); m != nil {
		out = append(out, maker{WhyOtherMaker, "", placesIn(file, lines, 0)(m[0], m[1])})
	}
	s := &script{src: src, clients: map[string]string{}, files: map[string][]string{}, done: map[string]bool{}, given: map[string]bool{},
		left: 1<<20 + 64*len(src), stopped: stopped}
	for _, m := range assigned.FindAllStringSubmatch(src, -1) {
		if from, to, ok := clientIn(m[2], 0, s.clients); ok {
			rest := strings.TrimSpace(m[2][to:])
			if n := len(rest) - 1; n >= 0 && (rest[n] == '"' || rest[n] == '\'') && strings.Count(rest, rest[n:])%2 > 0 {
				rest = rest[:n] // it closes what began before the client
			}
			name := clientName(m[2][from:to])
			if v := variable.FindStringSubmatch(strings.Trim(m[2][from:to], `"'`)); v != nil {
				name = s.clients[v[1]+v[2]]
			}
			if len(name)+len(rest) > longest {
				name, _, _ = strings.Cut(name, " ")
				rest = "$@" // it cannot be told
			}
			s.clients[m[1]] = name + " " + rest
		}
		s.files[m[1]] = append(s.files[m[1]], strings.Trim(m[2], "\"' \t\r"))
	}
	for _, m := range forEach.FindAllStringSubmatch(src, -1) {
		s.files[m[1]] = append(s.files[m[1]], listed(m[2])...)
	}
	// outer tells the quote that is open at a place, and where the text in it,
	// or the line, begins.
	begins := make([]int32, len(src)+1) // found once for all places
	for i, line, from, quote := 0, 0, 0, byte(0); i < len(src); i++ {
		begins[i] = int32(from)
		switch c := src[i]; {
		case c == '\n':
			line, from, quote = i+1, i+1, 0
		case c == '\\' && i+1 < len(src) && src[i+1] != '\n':
			i++
			begins[i] = int32(from)
		case quote == 0 && (c == '"' || c == '\''):
			quote, from = c, i+1
		case quote != 0 && c == quote:
			quote, from = 0, line
		}
		begins[i+1] = int32(from)
	}
	outer := func(at int) (quote byte, from int) {
		if from = int(begins[at]); from > 0 && src[from-1] != '\n' {
			quote = src[from-1]
		}
		return quote, from
	}
	for _, m := range commands.FindAllStringIndex(src, -1) {
		from, to, ok := clientIn(src[m[0]:m[1]], m[0], s.clients)
		if !s.read(m[1] - m[0] + 1) {
			return append(out, maker{WhyNotRead, "", placesIn(file, lines, 0)(m[0], m[1])}), nil
		}
		if !ok {
			continue
		}
		if ofCase.MatchString(src[to:min(len(src), to+256)]) && isNameOfCase(src[max(0, from-longest):from], from <= longest) {
			continue // case $1 in mysql)
		}
		quote, _ := outer(from)
		if quote != 0 && strings.HasSuffix(src[from:to], string(quote)) {
			quote = 0 // "C:\…\psql.exe"
		}
		c := s.readCall(to, quote)
		first := []string{clientName(src[from:to])}
		if v := variable.FindStringSubmatch(strings.Trim(src[from:to], `"'`)); v != nil {
			value := s.clients[v[1]+v[2]]
			if first = readCall(value, 0, 0).words; len(first) == 0 || !s.read(len(value)) {
				return append(out, maker{WhyNotRead, "", placesIn(file, lines, 0)(from, to)}), nil
			}
		}
		c.words = append(first, c.words...)
		texts, files, ok := c.given()
		if len(texts) == 0 && !slices.ContainsFunc(files, func(f string) bool { return f != "-" }) {
			s.piped(m[0], outer, &c)
			texts, files, ok = c.given()
		}
		for _, f := range files {
			more, known := s.runsOf(f)
			runs, ok = append(runs, more...), ok && known
		}
		for _, text := range texts {
			more, known := s.changesNothing(text)
			runs, ok = append(runs, more...), ok && known
		}
		if !ok {
			return append(out, maker{WhyNotRead, "", placesIn(file, lines, 0)(from, to)}), nil
		}
	}
	return out, runs
}

// scriptsOfNPM is a package.json with nothing in it but the commands of its
// scripts, at their places.
func scriptsOfNPM(src string) string {
	at := npmScripts.FindStringIndex(src)
	if at == nil {
		return ""
	}
	out := []byte(strings.Repeat(" ", len(src)))
	for i := range src {
		if src[i] == '\n' {
			out[i] = '\n'
		}
	}
	for i := at[1]; ; {
		m := npmScript.FindStringSubmatchIndex(src[i:])
		if m == nil {
			return string(out)
		}
		copy(out[i+m[2]:], strings.NewReplacer(`\"`, ` "`, `\\`, ` \`, `\n`, "; ", `\t`, "  ").Replace(src[i+m[2]:i+m[3]]))
		out[i+m[3]] = ';'
		i += m[1]
	}
}

var (
	npmScripts = regexp.MustCompile(`"scripts"\s*:\s*\{`)
	npmScript  = regexp.MustCompile(`^\s*,?\s*"(?:[^"\\]|\\.)*"\s*:\s*"((?:[^"\\]|\\.)*)"`)
)

// hasScript reports whether the project has what makersInScript gave.
func (p *project) hasScript(name string) bool {
	parts := strings.Count(name, "/") + 1
	return slices.ContainsFunc(p.sql, func(f *sqlFile) bool {
		if !strings.Contains(name, "*") {
			return strings.EqualFold(path.Base(f.path), name)
		}
		folders := strings.Split(f.path, "/")
		ok, _ := path.Match(name, strings.Join(folders[max(0, len(folders)-parts):], "/"))
		return ok
	})
}
