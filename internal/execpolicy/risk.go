package execpolicy

import (
	"encoding/base64"
	"encoding/binary"
	"regexp"
	"strings"
	"unicode/utf16"
)

// Risk says how much a command can do that an edit in the project cannot.
type Risk int

const (
	// RiskNone: nothing below was seen. It is no promise of safety: an unknown
	// program and the project's own script are RiskNone too.
	RiskNone Risk = iota
	// RiskChange: deletes, overwrites, installs, rewrites history or uses the
	// network — or could not be read.
	RiskChange
	// RiskSend: sends something outside.
	RiskSend
)

// RiskOf names the largest risk among the commands a line starts, and the
// command that carries it. It helps a person decide what to be asked about; it
// is not a sandbox, because what a program does inside is not in its line.
//
// windows: the line is read by cmd.exe (see lexesAsCmd). The reason never
// repeats an argument: it goes to logs, and an argument may be a password.
func RiskOf(command string, args []string, windows bool) (Risk, string) {
	command = strings.TrimSpace(command)
	if command == "" {
		return RiskNone, ""
	}
	j := &judge{budget: judgeBudget}
	if !NeedsShell(command) && !strings.Contains(command, "\n") {
		f := j.command(append([]string{command}, args...), windows)
		return f.risk, f.reason
	}
	f := j.line(command, windows)
	if len(args) > 0 {
		f = worse(f, j.command(append([]string{command}, args...), windows))
	}
	return f.risk, f.reason
}

type finding struct {
	risk   Risk
	reason string
}

func worse(a, b finding) finding {
	if b.risk > a.risk {
		return b
	}
	return a
}

func change(name, why string) finding { return finding{RiskChange, name + ": " + why} }
func send(name string) finding        { return finding{RiskSend, name + ": sends data outside"} }

const (
	whyDelete  = "deletes or overwrites data"
	whyInstall = "installs, removes or downloads software"
	whyNetwork = "uses the network"
	whyCode    = "runs code given in the line"
	whyStdin   = "runs what it reads from its input"
	whySystem  = "changes the system"
	whyDynamic = "what it runs is decided by an expansion"
)

// judgeBudget bounds the work, in characters and words looked at: text nested
// in text could otherwise be judged over and over. Far above any real line.
const judgeBudget = 1 << 20

type judge struct {
	budget int
	// dynamic: a program or a subcommand was an expansion, so the words of
	// the line are the only hint at what it is.
	dynamic bool
}

func (j *judge) spend(n int) bool {
	j.budget -= n + 1
	return j.budget >= 0
}

func tooComplex() finding { return change("the line", "too complex to judge") }

// line judges shell text.
func (j *judge) line(text string, windows bool) finding {
	if !j.spend(len(text)) {
		return tooComplex()
	}
	var found finding
	cmds, err := splitLine(text, windows, lineRules{
		redirect: func(op, target string) error {
			if overwrites(op, target, windows) {
				found = worse(found, change(">", "writes over a file"))
			}
			return nil
		},
		command: func(words []string) ([]string, error) { return words, nil },
	})
	if err != nil {
		found = worse(found, j.scan(text))
		found = worse(found, sendWord(text))
		return worse(found, change("the line", "cannot be read whole"))
	}
	for _, c := range cmds {
		found = worse(found, j.command(c, windows))
	}
	if j.dynamic {
		found = worse(found, sendWord(text))
	}
	return found
}

// overwrites: the redirection empties a file first. Appending does not.
func overwrites(op, target string, windows bool) bool {
	if !strings.Contains(op, ">") || strings.Contains(op, ">>") {
		return false
	}
	if strings.HasSuffix(op, "&") && (isDigits(target) || target == "-") {
		return false
	}
	switch target {
	case "/dev/null", "/dev/stdout", "/dev/stderr", "/dev/tty":
		return false
	}
	return !windows || !strings.EqualFold(target, "nul")
}

// scanLimit is how many words after a program the scan gives to its rule.
const scanLimit = 256

// scan judges text no splitter here can follow: every word that names a known
// program is judged with the words after it. Quotes and escapes are dropped,
// so a nested command is words like any other and needs no unwrapping.
func (j *judge) scan(text string) finding {
	if !j.spend(len(text)) {
		return tooComplex()
	}
	var found finding
	for _, words := range scanWords(text) {
		for i, w := range words {
			base, extra := splitName(programName(w))
			rest := words[i+1:]
			if len(rest) > scanLimit {
				rest = rest[:scanLimit]
			}
			if !knownProgram(base) && codeFlags[base] == "" && base != "npx" && base != "bunx" {
				continue
			}
			if !j.spend(len(rest)) {
				return worse(found, tooComplex())
			}
			switch {
			case base == "npx" || base == "bunx":
				found = worse(found, j.npx(base, rest, false))
			case codeFlags[base] == "":
				found = worse(found, j.program(base, append(extra, rest...)))
			case len(rest) > 0:
				found = worse(found, j.interpreter(base, rest, false))
			}
		}
	}
	return found
}

// scanWords reads a backslash both ways: as part of a path and as an escape.
func scanWords(text string) [][]string {
	split := func(s string) []string {
		s = strings.NewReplacer(`"`, "", "'", "").Replace(s)
		return strings.FieldsFunc(s, func(r rune) bool {
			return r <= ' ' || strings.ContainsRune(";|&()<>{},=`", r)
		})
	}
	out := [][]string{split(text)}
	if strings.ContainsAny(text, `\^`) {
		out = append(out, split(strings.NewReplacer("\\\n", "", `\`, "", "^", "").Replace(text)))
	}
	return out
}

var sendWords = set("push publish upload deploy send-email")

// sendWord finds a word of sending whose program could not be read.
func sendWord(text string) finding {
	for _, words := range scanWords(text) {
		for _, w := range words {
			if w = strings.ToLower(w); sendWords[w] {
				return send(w)
			}
		}
	}
	return finding{}
}

// Words before a command that are not one.
var shellKeywords = set("if then elif else while until do ! { }")

// command judges one simple command.
func (j *judge) command(words []string, windows bool) finding {
	if !j.spend(len(words)) {
		return tooComplex()
	}
	var found finding
	for !windows && len(words) > 0 {
		if name, value, ok := assignment(words[0]); ok {
			found = worse(found, j.assigned(name, value))
		} else if !shellKeywords[words[0]] {
			break
		}
		words = words[1:]
	}
	if len(words) == 0 {
		return found
	}
	name, args := words[0], words[1:]
	if windows {
		// cmd.exe skips these before a command, and ends its name at a switch.
		name = strings.TrimLeft(name, "@,;=")
		if i := strings.IndexAny(name, `/,;=\`); i > 0 && cmdSwitchable[strings.ToLower(name[:i])] {
			args = append([]string{name[i:]}, args...)
			name = name[:i]
		}
	}
	if name == "[" || name == "[[" {
		return found
	}
	if !literal(name) || (windows && strings.ContainsAny(name, "%!")) {
		j.dynamic = true
		return worse(found, change("a command without a literal name", whyDynamic))
	}
	base, extra := splitName(programName(name))
	args = append(extra, args...)
	if f, ok := j.nested(base, args, windows); ok {
		return worse(found, f)
	}
	return worse(found, j.program(base, args))
}

var cmdSwitchable = set("del erase rd rmdir cmd start call powershell pwsh")

func literal(word string) bool { return !strings.ContainsAny(word, "$`*?[]{}") }

// assignment reads NAME=value and NAME+=value.
func assignment(word string) (name, value string, ok bool) {
	name, value, ok = strings.Cut(word, "=")
	name = strings.TrimSuffix(name, "+")
	return name, value, ok && isName(name)
}

// programVariables hold a command that another program runs.
var programVariables = set(`PAGER EDITOR VISUAL GIT_PAGER GIT_EDITOR GIT_SEQUENCE_EDITOR GIT_SSH GIT_SSH_COMMAND
	GIT_EXTERNAL_DIFF`)

func (j *judge) assigned(name, value string) finding {
	if programVariables[strings.ToUpper(name)] {
		return j.line(value, false)
	}
	if dangerousAssignment(name) {
		return change("an assignment before the command", "changes which program runs")
	}
	return finding{}
}

// programName is the name the tables know: no folder, no Windows suffix, any
// letter case. Both slashes count, whatever shell reads the line: Git Bash
// starts C:\…\git.exe as well.
func programName(word string) string {
	word = strings.ToLower(strings.TrimSpace(word))
	word = word[strings.LastIndexAny(word, `/\`)+1:]
	word = strings.TrimLeft(word, "@!")
	for _, ext := range []string{".exe", ".cmd", ".bat", ".com"} {
		word = strings.TrimSuffix(word, ext)
	}
	// python3.12, pip3
	if short := strings.TrimRight(word, "0123456789."); short != word && (codeFlags[short] != "" || short == "pip") {
		return short
	}
	return word
}

// splitName: git-push is git push.
func splitName(base string) (string, []string) {
	if sub, ok := strings.CutPrefix(base, "git-"); ok && sub != "" {
		return "git", []string{sub}
	}
	return base, nil
}

// ---- Programs that start another one ----

// wrappers run the command that follows their options. true: the command may
// come after other words, or be one word of shell text, so every word is tried.
var wrappers = map[string]bool{
	"env": false, "sudo": false, "doas": false, "nohup": false, "time": false, "timeout": false, "gtimeout": false,
	"nice": false, "ionice": false, "stdbuf": false, "setsid": false, "xargs": false, "gxargs": false, "command": false,
	"exec": false, "builtin": false, "coproc": false, "busybox": false, "toybox": false, "caffeinate": false,
	"unbuffer": false, "winpty": false, "strace": false, "ltrace": false, "call": false,
	"flock": true, "chroot": true, "su": true, "runuser": true, "runas": true, "watch": true, "parallel": true,
	"script": true, "wsl": true, "start": true, "start-process": true, "saps": true, "forfiles": true, "if": true,
	"function": true,
}

var shells = set("sh bash zsh dash ksh mksh ash fish")

// fromInput stands for the arguments xargs will add: nobody knows them yet.
const fromInput = "$input"

// nested judges what a wrapper, a shell or a runner would start.
func (j *judge) nested(name string, args []string, windows bool) (finding, bool) {
	if len(args) == 1 && asksVersion[args[0]] {
		return finding{}, true
	}
	if every, ok := wrappers[name]; ok {
		switch name {
		case "command":
			if len(args) > 0 && (args[0] == "-v" || args[0] == "-V") {
				return finding{}, true // only looks the name up
			}
		case "env":
			if text, ok := envSplitString(args); ok {
				return j.line(text, false), true
			}
		case "xargs", "gxargs":
			args = append(args[:len(args):len(args)], fromInput)
		}
		return j.wrapped(args, windows, every), true
	}
	switch {
	case shells[name]:
		return j.shell(name, args, windows), true
	case codeFlags[name] != "":
		return j.interpreter(name, args, windows), true
	}
	switch name {
	case "cmd":
		return j.cmdExe(args), true
	case "eval":
		return j.line(strings.Join(args, " "), windows), true
	case "trap":
		if len(args) > 0 {
			return j.line(args[0], windows), true
		}
	case "alias":
		for _, a := range args {
			if strings.Contains(a, "=") {
				return change(name, "gives a command another name"), true
			}
		}
	case "find", "gfind", "fd", "fdfind":
		return worse(j.program(name, args), j.findExec(args, windows)), true
	case "npx", "bunx":
		return j.npx(name, args, windows), true
	case "git":
		return worse(j.program(name, args), j.gitSettings(args)), true
	}
	if f, ok := j.toolRun(name, args, windows); ok {
		return worse(j.program(name, args), f), true
	}
	return finding{}, false
}

// toolRunners are the subcommands that start a program: "poetry run rm".
var toolRunners = map[string]map[string]bool{
	"npm": set("exec x"), "pnpm": set("exec dlx"), "yarn": set("exec dlx"), "poetry": set("run"), "uv": set("run"),
	"pipenv": set("run"), "conda": set("run"), "bundle": set("exec"), "docker": set("exec"), "podman": set("exec"),
}

func (j *judge) toolRun(name string, args []string, windows bool) (finding, bool) {
	runs := toolRunners[name]
	afterOption := false
	for i, a := range args {
		switch {
		case runs == nil:
			return finding{}, false
		case isOption(a):
			afterOption = !valueless[a]
		case runs[a] && (name == "npm" || a == "dlx"):
			return j.npx(name+" "+a, args[i+1:], windows), true
		case runs[a]:
			// docker exec names a container first.
			return j.wrapped(args[i+1:], windows, name == "docker" || name == "podman"), true
		case !afterOption && a != "compose" && a != "container":
			return finding{}, false
		default:
			afterOption = false
		}
	}
	return finding{}, false
}

var asksVersion = set("--version --help -V")

func isOption(a string) bool {
	if len(a) < 2 {
		return false
	}
	// "/b", "/wait", and "//c" as Git Bash users write it; not a path.
	return a[0] == '-' || a[0] == '+' || (a[0] == '/' && strings.LastIndexByte(a, '/') <= 1 && len(a) <= 6)
}

// wrapped finds the command among a wrapper's words. Which options take a
// value is not known here, so a word right after an option is judged as a
// command and the search goes on; the first word after anything else is it.
func (j *judge) wrapped(args []string, windows, every bool) finding {
	var found finding
	afterOption := false
	for i, a := range args {
		if name, value, ok := assignment(a); ok {
			found = worse(found, j.assigned(name, value))
			afterOption = false
			continue
		}
		switch {
		case a == "", a == fromInput:
			continue
		case isOption(a):
			afterOption = a != "--"
			continue
		case a == "{}", a[0] >= '0' && a[0] <= '9': // xargs -I {}, timeout 5s
			afterOption = false
			continue
		}
		if every && strings.ContainsAny(a, " \t\n") {
			found = worse(found, j.line(a, windows))
		}
		found = worse(found, j.command(args[i:], windows))
		if (!afterOption && !every) || j.budget < 0 {
			break
		}
		afterOption = false
	}
	return found
}

// envSplitString is the text of env -S "git push".
func envSplitString(args []string) (string, bool) {
	for i, a := range args {
		rest := strings.Join(args[i+1:], " ")
		if long, ok := strings.CutPrefix(a, "--split-string"); ok {
			return strings.TrimPrefix(long, "=") + " " + rest, true
		}
		if !strings.HasPrefix(a, "-") {
			return "", false
		}
		if k := strings.IndexByte(a, 'S'); k > 0 && !strings.HasPrefix(a, "--") {
			return a[k+1:] + " " + rest, true
		}
	}
	return "", false
}

func (j *judge) shell(name string, args []string, windows bool) finding {
	code, prev := false, ""
	for i, a := range args {
		switch {
		case strings.HasPrefix(a, "--"):
			if text, ok := strings.CutPrefix(a, "--command="); ok {
				return j.line(text, false)
			}
			code = code || a == "--command"
			prev = a
		case len(a) > 1 && (a[0] == '-' || a[0] == '+'):
			code = code || strings.Contains(a, "c")
			prev = a
		case prev == "--rcfile" || prev == "--init-file",
			len(prev) > 1 && prev[1] != '-' && strings.HasSuffix(strings.ToLower(prev), "o"): // -o pipefail
			prev = ""
		case code:
			if windows {
				// To cmd.exe a single quote is text; sh.exe quotes with it.
				a = strings.ReplaceAll(strings.Join(args[i:], " "), "'", "")
			}
			return j.line(a, false)
		case a != "-":
			return finding{} // a script: what is in it cannot be seen from here
		}
	}
	return change(name, whyStdin)
}

func (j *judge) cmdExe(args []string) finding {
	for i, a := range args {
		k := cmdCodeSwitch(a)
		if k < 0 {
			continue
		}
		plain := append([]string{a[k:]}, args[i+1:]...)
		quoted := make([]string, len(plain))
		for n, w := range plain {
			if quoted[n] = w; strings.Contains(w, " ") {
				quoted[n] = `"` + w + `"`
			}
		}
		// The quotes around a word are gone by now, and whether cmd.exe saw
		// them depends on who started it: judge both.
		text := strings.TrimSpace(strings.Join(plain, " "))
		if len(text) > 1 && text[0] == '"' && strings.HasSuffix(text, `"`) {
			text = text[1 : len(text)-1]
		}
		return worse(j.line(text, true), j.line(strings.Join(quoted, " "), true))
	}
	return change("cmd", whyStdin)
}

// cmdCodeSwitch is where the text after /c or /k starts in "/c", "//c",
// "/s/c" or "/cdir"; -1 when neither is there.
func cmdCodeSwitch(a string) int {
	if !strings.HasPrefix(a, "/") {
		return -1
	}
	for k := 0; k+1 < len(a); k++ {
		if a[k] == '/' && strings.IndexByte("cCkK", a[k+1]) >= 0 {
			return k + 2
		}
	}
	return -1
}

// powershell judges its -Command, decodes its -EncodedCommand and takes -File
// for a script. PowerShell accepts any beginning of a parameter's name.
func (j *judge) powershell(args []string) finding {
	var found finding
	seen, afterOption := false, false
	for i, a := range args {
		rest := args[i+1:]
		if a == "-" {
			return change("powershell", whyStdin)
		}
		if a != "" && (a[0] == '-' || a[0] == '/') && !strings.Contains(a[1:], "/") {
			p := strings.ToLower(a[1:])
			switch {
			case strings.HasPrefix("command", p), p == "commandwithargs":
				if len(rest) == 0 || rest[0] == "-" {
					return change("powershell", whyStdin)
				}
				return j.powershellCode(strings.Join(rest, " "))
			case p == "ec", strings.HasPrefix("encodedcommand", p):
				opaque := change("powershell", "runs an encoded command")
				if len(rest) > 0 {
					if text, ok := decodeUTF16(rest[0]); ok {
						return worse(j.powershellCode(text), opaque)
					}
				}
				return opaque
			case strings.HasPrefix("file", p):
				return finding{}
			}
			afterOption = true
			continue
		}
		seen = true
		found = worse(found, j.powershellCode(strings.Join(args[i:], " ")))
		if !afterOption {
			return found
		}
		afterOption = false
	}
	if !seen {
		return change("powershell", whyStdin)
	}
	return found
}

func decodeUTF16(s string) (string, bool) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) == 0 || len(b)%2 != 0 {
		return "", false
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u)), true
}

var (
	psDynamic  = regexp.MustCompile(`&\s*[$(]|(?:^|[\s;{(])\.\s+[$(]`)
	psRedirect = regexp.MustCompile(`(?:^|[^>])>\s*(?:[^>&\s$]|\$[^nN])`)
)

// powershellCode has no splitter: PowerShell is neither sh nor cmd.exe, and
// the scan sees its cmdlets wherever they stand.
func (j *judge) powershellCode(text string) finding {
	text = strings.ReplaceAll(text, "`", "") // its escape character
	found := j.scan(text)
	low := strings.ToLower(text)
	switch {
	case strings.Contains(low, "]::"), strings.Contains(low, "net.webclient"), strings.Contains(low, "net.http"):
		return worse(found, change("powershell", "calls .NET directly"))
	case psDynamic.MatchString(text):
		return worse(found, change("powershell", whyDynamic))
	case psRedirect.MatchString(text):
		return worse(found, change(">", "writes over a file"))
	}
	return found
}

// codeFlags: interpreters, with the short options whose value is code.
var codeFlags = map[string]string{
	"python": "c", "pythonw": "c", "pypy": "c", "py": "c", "node": "ep", "nodejs": "ep", "perl": "eE", "ruby": "e",
	"php": "rBRE", "lua": "e", "luajit": "e", "rscript": "e", "osascript": "e",
}

func (j *judge) interpreter(name string, args []string, windows bool) finding {
	if len(args) == 0 {
		return change(name, whyStdin)
	}
	afterOption := false
	for i, a := range args {
		switch {
		case a == "":
		case a == "-":
			return change(name, whyStdin)
		case strings.HasPrefix(a, "--"):
			if hasPrefixAny(a, "--eval", "--print", "--run") {
				return change(name, whyCode)
			}
			afterOption = !strings.Contains(a, "=")
		case a[0] == '-':
			if strings.HasPrefix(name, "py") && strings.HasPrefix(a, "-m") {
				// python -m pip is pip.
				return j.command(append(strings.Fields(a[2:]), args[i+1:]...), windows)
			}
			if strings.ContainsAny(a[1:], codeFlags[name]) {
				return change(name, whyCode)
			}
			afterOption = true
		case !afterOption || strings.Contains(a, "."):
			return finding{} // its script
		default:
			afterOption = false
		}
	}
	return finding{}
}

func (j *judge) findExec(args []string, windows bool) finding {
	var found finding
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-exec", "-execdir", "-ok", "-okdir", "-x", "-X", "--exec", "--exec-batch":
		default:
			continue
		}
		end := i + 1
		for end < len(args) && args[end] != ";" && args[end] != "+" && args[end] != `\;` {
			end++
		}
		found = worse(found, j.command(args[i+1:end], windows))
		i = end
	}
	return found
}

// localTools are what "npx <name>" runs in a project that has them installed.
// Anything else npx would download and run.
var localTools = set(`tsc tsx ts-node eslint prettier stylelint jest vitest mocha ava playwright cypress vite webpack
	rollup esbuild next nx turbo biome svelte-check vue-tsc`)

func (j *judge) npx(name string, args []string, windows bool) finding {
	for len(args) > 0 && (args[0] == "--no-install" || args[0] == "--no" || args[0] == "--") {
		args = args[1:]
	}
	if len(args) > 0 && localTools[args[0]] {
		return finding{}
	}
	return worse(change(name, "may download a package and run it"), j.wrapped(args, windows, true))
}

// gitSettings judges the values of git -c: an alias or a pager is a command.
func (j *judge) gitSettings(args []string) finding {
	var found finding
	for i := 0; i+1 < len(args); i++ {
		if args[i] != "-c" {
			continue
		}
		key, value, ok := strings.Cut(args[i+1], "=")
		if !ok || !strings.Contains(key, ".") {
			continue
		}
		text, isShell := strings.CutPrefix(value, "!")
		if strings.HasPrefix(strings.ToLower(key), "alias.") && !isShell {
			found = worse(found, j.command(append([]string{"git"}, strings.Fields(text)...), false))
		} else {
			found = worse(found, j.line(text, false))
		}
	}
	return found
}

// ---- What each program does ----

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

// plainChange and plainSend carry one risk whatever their arguments are.
var plainChange = map[string]map[string]bool{
	whyDelete: set(`rm rmdir unlink shred srm rimraf trash trash-put del erase deltree rd remove-item ri
		remove-itemproperty rp clear-content clc set-content out-file clear-recyclebin truncate dd wipefs mkfs fdisk
		diskpart sdelete`),
	whyInstall: set(`uvx pipx msiexec dpkg rpm install-module install-package install-script uninstall-module
		uninstall-package corepack`),
	whyNetwork: set("aria2c start-bitstransfer bitsadmin certutil"),
	whySystem: set(`reg regedit schtasks crontab systemctl service sc bcdedit shutdown reboot halt poweroff
		restart-computer stop-computer launchctl netsh setx`),
	whyCode: set("iex invoke-expression icm invoke-command"),
}

var plainSend = set(`scp sftp ssh ftp tftp lftp telnet nc ncat netcat socat mail mailx sendmail mutt msmtp swaks
	send-mailmessage kubectl oc aws gcloud az gsutil s3cmd rclone pulumi vercel netlify heroku fly flyctl wrangler
	firebase surge gh-pages ansible ansible-playbook serverless eas semantic-release`)

// tool is a program whose first word says what it does.
type tool struct {
	why    string // of its RiskChange
	send   map[string]bool
	change map[string]bool
	quiet  map[string]bool
	group  map[string]bool // the next word is the one that counts
	other  Risk            // a word in none of the lists
	bare   Risk            // no word at all
}

var packageManager = tool{
	why: whyInstall, other: RiskChange, send: set("push publish"),
	quiet: set(`list ls show info status outdated which help version run run-script exec build test check current env
		activate validate`),
}

var publisher = tool{why: whyInstall, send: set("publish upload push release deploy"), group: set("pub")}

var tools = map[string]tool{
	"git": {
		why: "rewrites history, discards work or uses the network", other: RiskChange,
		send: set("push send-email send-pack http-push imap-send p4"),
		change: set(`clean rebase filter-branch filter-repo rm gc prune repack update-ref replace fetch pull clone
			ls-remote credential maintenance read-tree checkout-index fast-import`),
		quiet: set(`add am annotate apply archive bisect blame branch bundle cat-file check-attr check-ignore
			check-ref-format checkout cherry cherry-pick commit commit-graph config count-objects describe diff diff-files
			diff-index diff-tree difftool fast-export format-patch for-each-ref fsck grep hash-object help init lfs log
			ls-files ls-tree merge merge-base merge-file merge-tree mergetool mktree mv name-rev notes patch-id range-diff
			reflog remote rerere reset restore rev-list rev-parse revert shortlog show show-branch show-ref
			sparse-checkout stash status stripspace submodule subtree svn switch symbolic-ref tag update-index var
			verify-commit verify-pack verify-tag version whatchanged worktree write-tree`),
	},
	"gh": {
		why: whyNetwork, other: RiskSend,
		send: set(`create comment merge close reopen edit review ready delete upload fork sync rerun cancel enable disable
			set add remove transfer`),
		change: set(`list view status diff checks watch download clone checkout search browse login logout refresh token
			setup-git`),
		quiet: set("api completion help version"),
		group: set(`pr issue repo release workflow run gist label secret variable cache project ruleset codespace
			extension ssh-key gpg-key org auth alias config`),
	},
	"npm": {
		why: whyInstall, other: RiskChange,
		send: set("publish unpublish deprecate dist-tag dist-tags owner access team token org star unstar hook"),
		change: set(`install i in ins add ci clean-install install-test it uninstall un remove rm r unlink update up upgrade
			dedupe prune link ln exec x create init rebuild audit cache set login logout view info outdated`),
		quiet: set(`run run-script test t tst start stop restart ls list ll la help root prefix bin explain why pack fund
			query completion version config`),
	},
	"pnpm": {
		why: whyInstall, send: set("publish deploy"),
		change: set(`install i add remove rm uninstall un update up upgrade dlx create import link unlink prune fetch store
			dedupe env self-update rebuild patch-commit`),
	},
	"yarn": {
		why: whyInstall, bare: RiskChange, send: set("publish"), group: set("npm global"),
		change: set("install add remove up upgrade upgrade-interactive dlx create import link unlink dedupe set cache autoclean"),
	},
	"bun": {
		why: whyInstall, send: set("publish"),
		change: set("install i add a remove rm update x create c link unlink upgrade pm patch"),
	},
	"deno": {
		why: "installs, downloads or runs code given in the line", send: set("publish deploy"),
		change: set("install i add remove uninstall upgrade eval cache"),
	},
	"pip":    {why: whyInstall, change: set("install uninstall download wheel cache")},
	"uv":     {why: whyInstall, send: set("publish"), change: set("add remove install uninstall sync lock python self cache tool"), group: set("pip")},
	"poetry": {why: whyInstall, send: set("publish"), change: set("install add remove update lock self cache sync")},
	"pipenv": {why: whyInstall, change: set("install uninstall update upgrade sync lock clean")},
	"cargo": {
		why: whyInstall, send: set("publish yank owner"),
		change: set("install uninstall add remove rm update fetch clean login vendor binstall"),
	},
	"go": {why: whyInstall, change: set("get install")},
	"dotnet": {
		why: whyInstall, send: set("push"), group: set("nuget"),
		change: set("add remove restore tool workload clean delete"),
	},
	"bundle": {why: whyInstall, bare: RiskChange, change: set("install update add remove clean lock cache")},
	"docker": {
		why: "downloads, runs or deletes containers and images", send: set("push"),
		change: set(`run create rm rmi remove prune pull kill stop down up load import cp commit update swarm service stack
			secret disconnect restart login`),
		group: set("container image volume network system builder buildx compose manifest plugin"),
	},
	"terraform": {
		why: whyNetwork, other: RiskSend, change: set("init get plan refresh"),
		quiet: set("fmt validate version output show graph providers"),
	},
	"helm": {
		why: whyNetwork, other: RiskSend, change: set("pull fetch repo dependency search list status get"),
		quiet: set("template lint version create show"),
	},
	"svn": {why: whyNetwork, send: set("commit ci import"), change: set("update up checkout co switch revert delete rm")},
	"hg":  {why: whyNetwork, send: set("push email"), change: set("pull clone strip purge update revert")},

	"twine": publisher, "vsce": publisher, "ovsx": publisher, "lerna": publisher, "changeset": publisher,
	"goreleaser": publisher, "hatch": publisher, "flit": publisher, "dart": publisher, "flutter": publisher,
	"jsr": publisher,
	"sls": publisher, // or PowerShell's Select-String
}

func init() {
	for name := range set(`apt apt-get aptitude yum dnf pacman apk zypper snap flatpak brew port choco scoop winget
		rustup conda mamba gem composer nuget nvm volta asdf pyenv`) {
		tools[name] = packageManager
	}
	tools["podman"], tools["nerdctl"], tools["tofu"] = tools["docker"], tools["docker"], tools["terraform"]
}

// special programs are read by their options, in program.
var special = set(`curl wget invoke-webrequest iwr invoke-restmethod irm http https xh rsync find gfind fd fdfind tee
	awk gawk mawk mvn mvnw gradle gradlew robocopy powershell pwsh format`)

func knownProgram(name string) bool {
	if _, ok := tools[name]; ok || special[name] || plainSend[name] || strings.HasPrefix(name, "mkfs.") {
		return true
	}
	for _, names := range plainChange {
		if names[name] {
			return true
		}
	}
	return false
}

// program judges a program by its own arguments.
func (j *judge) program(name string, args []string) finding {
	if len(args) == 1 && asksVersion[args[0]] {
		return finding{}
	}
	if t, ok := tools[name]; ok {
		return j.subcommand(name, name, args, t)
	}
	if plainSend[name] {
		return send(name)
	}
	if strings.HasPrefix(name, "mkfs.") {
		return change("mkfs", whyDelete)
	}
	for why, names := range plainChange {
		if names[name] {
			return change(name, why)
		}
	}
	switch name {
	case "powershell", "pwsh":
		return j.powershell(args)
	case "curl":
		if curlSends(args) {
			return send(name)
		}
		return change(name, whyNetwork)
	case "wget":
		if anyHasPrefix(args, "--post", "--body") || writes(optionValue(args, "--method")) {
			return send(name)
		}
		return change(name, whyNetwork)
	case "invoke-webrequest", "iwr", "invoke-restmethod", "irm":
		for i, a := range args {
			a = strings.ToLower(a)
			if hasPrefixAny(a, "-b", "-inf", "-fo") ||
				(hasPrefixAny(a, "-me", "-cu") && i+1 < len(args) && writes(args[i+1])) {
				return send(name)
			}
		}
		return change(name, whyNetwork)
	case "http", "https", "xh":
		for _, a := range args {
			if a == "POST" || a == "PUT" || a == "PATCH" || a == "DELETE" || strings.Contains(a, "=") {
				return send(name)
			}
		}
		if len(args) > 0 {
			return change(name, whyNetwork)
		}
	case "rsync":
		for _, a := range args {
			if strings.ContainsAny(a, ":$") {
				return send(name)
			}
		}
		return change(name, whyDelete)
	case "find", "gfind", "fd", "fdfind":
		if anyHasPrefix(args, "-delete", "-fprint", "-fls") {
			return change(name, whyDelete)
		}
	case "tee":
		if hasLong(args, "--append") || hasShort(args, "a") {
			break
		}
		for _, a := range args {
			if !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "/dev/") {
				return change(name, "writes over a file")
			}
		}
	case "awk", "gawk", "mawk":
		for _, a := range args {
			if strings.Contains(a, "system(") {
				return change(name, whyCode)
			}
		}
	case "mvn", "mvnw", "gradle", "gradlew":
		for _, a := range args {
			a = strings.ToLower(a)
			if !strings.HasPrefix(a, "-") &&
				(strings.Contains(a, "deploy") || strings.Contains(a, "publish") || strings.Contains(a, "release:")) {
				return send(name)
			}
		}
	case "robocopy":
		for _, a := range args {
			if hasPrefixAny(strings.ToLower(a), "/mir", "/purge", "/mov") {
				return change(name, whyDelete)
			}
		}
	case "format":
		// The Windows disk tool takes "C:"; elsewhere the name is a script's.
		if len(args) > 0 && len(args[0]) == 2 && args[0][1] == ':' {
			return change(name, whyDelete)
		}
	}
	return finding{}
}

// valueless: common options before a subcommand that take no value, so the
// word after them is the subcommand.
var valueless = set("-- --no-pager --paginate -P --bare --silent -s --quiet -q --verbose --yes -y --recursive -r --offline")

// subcommand finds the word that says what a tool does. As in wrapped, a word
// right after an option may be its value: it is looked up, and the search
// goes on. shown is what the reason calls the tool so far.
func (j *judge) subcommand(name, shown string, args []string, t tool) finding {
	var found finding
	known, unknown, dynamic := false, false, false
	afterOption := false
	for i, a := range args {
		if a == "" {
			continue
		}
		if a[0] == '-' || a[0] == '+' { // cargo +nightly
			afterOption = !valueless[a] && !strings.Contains(a, "=")
			continue
		}
		last := !afterOption
		afterOption = false
		sub, rest := strings.ToLower(a), args[i+1:]
		full := shown + " " + sub
		switch {
		case !literal(a):
			dynamic = true
		case t.group[sub]:
			known = true
			found = worse(found, j.subcommand(name, full, rest, t))
		case t.send[sub]:
			known = true
			found = worse(found, send(full))
		case t.change[sub]:
			known = true
			found = worse(found, change(full, t.why))
		default:
			f, ok := j.detail(name, sub, rest, t.why)
			found = worse(found, f)
			if ok || t.quiet[sub] {
				known = true
			} else {
				unknown = true
			}
		}
		if last {
			break
		}
	}
	switch {
	case known:
		return found
	case dynamic:
		j.dynamic = true
		return change(shown, whyDynamic)
	case unknown && t.other == RiskSend:
		return send(shown)
	case unknown && t.other == RiskChange:
		// It may be an alias from the user's settings.
		return change(shown, "runs a subcommand this check does not know")
	case !unknown && t.bare == RiskChange:
		return change(shown, t.why)
	}
	return finding{}
}

// detail judges the subcommands whose risk is in their options. ok: it knows
// this one.
func (j *judge) detail(name, sub string, rest []string, why string) (f finding, ok bool) {
	risky, sends := false, false
	full := name + " " + sub
	switch full {
	case "gh api":
		sends = anyHasPrefix(rest, "-f", "-F", "--field", "--raw-field", "--input") ||
			writes(optionValue(rest, "--method")) || writes(optionValue(rest, "-X"))
		risky = true
	case "npm config":
		w := firstWord(rest)
		risky = w != "" && w != "get" && w != "list"
	case "yarn workspace":
		if len(rest) > 1 {
			return j.subcommand(name, name, rest[1:], tools[name]), true
		}
	case "docker build", "podman build", "nerdctl build", "docker bake":
		sends = hasLong(rest, "--push")
	case "go mod":
		w := firstWord(rest)
		risky = w == "tidy" || w == "download" || w == "vendor"
	case "go clean":
		risky = len(rest) != 1 || rest[0] != "-testcache"
	case "go env":
		risky = anyHasPrefix(rest, "-w", "-u")
	case "go run":
		risky = strings.Contains(firstWord(rest), "@") // a module from the network
		f = j.goExec(rest)
	case "go test", "go build", "go vet":
		f = j.goExec(rest)
	default:
		if name != "git" || !tools["git"].quiet[sub] {
			return finding{}, false
		}
		f = j.gitNested(sub, rest)
		risky = gitRisky(sub, rest)
	}
	if sends {
		f = worse(f, send(full))
	}
	if risky {
		f = worse(f, change(full, why))
	}
	return f, true
}

// goExec: go test -exec prog, go build -toolexec prog.
func (j *judge) goExec(rest []string) finding {
	var found finding
	for _, o := range []string{"-exec", "-toolexec", "--exec", "--toolexec"} {
		if v := optionValue(rest, o); v != "" {
			found = worse(found, j.line(v, false))
		}
	}
	return found
}

// gitNested judges the git subcommands that have one of their own.
func (j *judge) gitNested(sub string, rest []string) finding {
	w := firstWord(rest)
	switch sub + " " + w {
	case "lfs push", "subtree push", "svn dcommit":
		return send("git " + sub + " " + w)
	case "submodule foreach", "bisect run":
		for len(rest) > 0 && rest[0] != w {
			rest = rest[1:]
		}
		rest = rest[1:]
		for len(rest) > 0 && strings.HasPrefix(rest[0], "-") { // foreach --recursive
			rest = rest[1:]
		}
		return j.line(strings.Join(rest, " "), false)
	}
	return finding{}
}

// gitWords: a git subcommand's own subcommands that delete or use the network.
var gitWords = map[string]map[string]bool{
	"stash": set("drop clear"), "worktree": set("remove prune"), "remote": set("remove rm set-url prune update"),
	"reflog": set("expire delete"), "notes": set("remove prune"), "submodule": set("add update init deinit sync set-url absorbgitdirs"),
	"lfs": set("fetch pull prune install uninstall migrate"), "subtree": set("pull add"), "svn": set("fetch rebase clone"),
}

func gitRisky(sub string, rest []string) bool {
	w := firstWord(rest)
	switch sub {
	case "commit":
		return hasLong(rest, "--amend")
	case "reset":
		// Without a commit it only takes files out of the index.
		return hasLong(rest, "--hard", "--merge", "--keep") || (w != "" && w != "HEAD")
	case "checkout":
		return checkoutDiscards(rest)
	case "switch":
		return hasLong(rest, "--force", "--discard-changes", "--force-create") || hasShort(rest, "fC")
	case "restore":
		return !(hasLong(rest, "--staged") || hasShort(rest, "S")) || hasLong(rest, "--worktree") || hasShort(rest, "W")
	case "branch":
		return hasLong(rest, "--delete", "--force") || hasShort(rest, "dDMCf")
	case "tag":
		return hasLong(rest, "--delete", "--force") || hasShort(rest, "df")
	case "archive":
		return hasLong(rest, "--remote")
	case "diff", "log", "show":
		return optionValue(rest, "--output") != ""
	case "config":
		if hasLong(rest, "--unset", "--unset-all", "--add", "--replace-all", "--edit", "--remove-section",
			"--rename-section") || hasShort(rest, "e") {
			return true
		}
		reads := hasLong(rest, "--get", "--get-all", "--get-regexp", "--list") || w == "get" || w == "list"
		return !reads && countWords(rest) > 1
	}
	return gitWords[sub][w]
}

// checkoutDiscards: it writes files over the working tree, or moves a branch
// that exists. "git checkout x" does not say whether x is a branch; a name
// with an extension is taken for a file.
func checkoutDiscards(rest []string) bool {
	if hasLong(rest, "--force", "--ours", "--theirs", "--patch", "--pathspec-from-file") || hasShort(rest, "fBp") {
		return true
	}
	for _, a := range rest {
		if a == "--" {
			return true
		}
	}
	if hasShort(rest, "bt") || hasLong(rest, "--orphan", "--track") {
		return false
	}
	w := firstWord(rest)
	dot := strings.LastIndexByte(w, '.')
	return countWords(rest) > 1 || w == "." || (dot >= 0 && dot+1 < len(w) && (w[dot+1] < '0' || w[dot+1] > '9'))
}

// curlSends: a body, a form, an upload, or a method that writes. curl takes
// any unambiguous beginning of a long option, and short ones in a bundle.
func curlSends(args []string) bool {
	next := func(i int) string {
		if i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	for i, a := range args {
		if strings.HasPrefix(a, "--") {
			name, value, attached := strings.Cut(a, "=")
			for _, o := range []string{"--data", "--form", "--json", "--upload-file"} {
				if strings.HasPrefix(name, o) || (len(name) > 3 && strings.HasPrefix(o, name)) {
					return true
				}
			}
			if len(name) > 4 && strings.HasPrefix("--request", name) {
				if !attached {
					value = next(i)
				}
				if writes(value) {
					return true
				}
			}
			continue
		}
		if len(a) < 2 || a[0] != '-' {
			continue
		}
	bundle:
		for k := 1; k < len(a); k++ {
			switch {
			case strings.IndexByte("dFT", a[k]) >= 0:
				return true
			case a[k] == 'X':
				value := a[k+1:]
				if value == "" {
					value = next(i)
				}
				if writes(value) {
					return true
				}
				break bundle
			case strings.IndexByte("AbcCDeEhHKmoPQrtuUwxyYz", a[k]) >= 0:
				break bundle // the rest is this option's value
			}
		}
	}
	return false
}

// writes: an HTTP method other than those that only read.
func writes(method string) bool {
	switch strings.ToUpper(strings.TrimPrefix(method, "=")) {
	case "", "GET", "HEAD", "OPTIONS":
		return false
	}
	return true
}

// ---- Options ----

func hasPrefixAny(a string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(a, p) {
			return true
		}
	}
	return false
}

func anyHasPrefix(args []string, prefixes ...string) bool {
	for _, a := range args {
		if hasPrefixAny(a, prefixes...) {
			return true
		}
	}
	return false
}

// hasLong: one of the options is there, whole or shortened as git allows
// ("--har"). A shortening that fits several is an error to git.
func hasLong(args []string, options ...string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		name, _, _ := strings.Cut(a, "=")
		if len(name) < 3 || !strings.HasPrefix(name, "--") {
			continue
		}
		for _, o := range options {
			if strings.HasPrefix(o, name) {
				return true
			}
		}
	}
	return false
}

// hasShort: a bundle of short options holds one of these letters.
func hasShort(args []string, letters string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if len(a) > 1 && a[0] == '-' && a[1] != '-' && strings.ContainsAny(a[1:], letters) {
			return true
		}
	}
	return false
}

// optionValue reads "-o v", "-o=v" and, for a one-letter option, "-ov".
func optionValue(args []string, option string) string {
	for i, a := range args {
		if a == option {
			if i+1 < len(args) {
				return args[i+1]
			}
			return ""
		}
		if v, ok := strings.CutPrefix(a, option); ok && (len(option) == 2 || v[0] == '=') {
			return strings.TrimPrefix(v, "=")
		}
	}
	return ""
}

func firstWord(args []string) string {
	for _, a := range args {
		if a != "" && a[0] != '-' {
			return a
		}
	}
	return ""
}

func countWords(args []string) int {
	n := 0
	for _, a := range args {
		if a != "" && a[0] != '-' {
			n++
		}
	}
	return n
}
