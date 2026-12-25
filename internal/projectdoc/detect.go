package projectdoc

import (
	"bytes"
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/orchestra/orchestra/patch/fsutil"
)

const (
	maxManifestBytes = 1 << 20
	maxStackDeps     = 8
)

// Names from a project's files get into a command or into the document only if
// they are no more than names.
var (
	runNameRe = regexp.MustCompile(`^[A-Za-z0-9:_.-]+$`)
	depNameRe = regexp.MustCompile(`^@?[A-Za-z0-9][A-Za-z0-9._~/-]{0,99}$`)
	versionRe = regexp.MustCompile(`^[0-9A-Za-z.<>=~^*|, +-]{1,40}$`)
)

// DetectCommands finds the project's commands in the build files of its root.
// It guesses nothing: what the files do not name is not in the list. Several
// files add their commands of a kind in turn; a Makefile only fills the kinds
// the others left out.
func DetectCommands(root string) Commands {
	found := map[CommandKind]*Command{}
	add := func(kind CommandKind, from string, lines ...string) {
		if len(lines) == 0 {
			return
		}
		c := found[kind]
		if c == nil {
			found[kind] = &Command{Kind: kind, Lines: lines, Source: SourceManifest, From: from}
			return
		}
		c.Lines, c.From = append(c.Lines, lines...), c.From+", "+from
	}

	if _, ok := readGoMod(root); ok {
		if name := onlyProgram(root); name != "" {
			add(CommandDev, "go.mod", "go run ./cmd/"+name)
		}
		add(CommandTest, "go.mod", "go test ./...")
		add(CommandCheck, "go.mod", "go vet ./...")
	}
	if p, ok := readPackageJSON(root); ok {
		run := func(kind CommandKind, most int, names ...string) {
			var lines []string
			for _, n := range names {
				if p.has(n) && len(lines) < most {
					lines = append(lines, p.manager+" run "+n)
				}
			}
			add(kind, "package.json", lines...)
		}
		run(CommandDev, 1, "dev", "start")
		run(CommandTest, 1, "test")
		run(CommandCheck, 3, "check", "typecheck", "lint")
		run(CommandDemo, 1, "demo", "preview")
		run(CommandProd, 1, "deploy")
	}
	if _, ok := readTOML(root, "Cargo.toml", "package", "workspace"); ok {
		if isFile(root, "src/main.rs") {
			add(CommandDev, "Cargo.toml", "cargo run")
		}
		add(CommandTest, "Cargo.toml", "cargo test")
		if isFile(root, "clippy.toml") {
			add(CommandCheck, "Cargo.toml", "cargo clippy")
		} else {
			add(CommandCheck, "Cargo.toml", "cargo check")
		}
	}
	python := pythonFiles(root)
	if from := mentions(python, "pytest"); from != "" {
		add(CommandTest, from, "pytest")
	}
	if from := mentions(python, "ruff"); from != "" {
		add(CommandCheck, from, "ruff check .")
	}
	if text, ok := readManifest(root, "Makefile"); ok {
		targets := makeTargets(text)
		run := func(kind CommandKind, most int, names ...string) {
			if found[kind] != nil {
				return
			}
			var lines []string
			for _, n := range names {
				if targets[n] && len(lines) < most {
					lines = append(lines, "make "+n)
				}
			}
			add(kind, "Makefile", lines...)
		}
		run(CommandDev, 1, "dev", "run")
		run(CommandTest, 1, "test")
		run(CommandCheck, 2, "check", "lint")
		run(CommandDemo, 1, "demo")
		run(CommandProd, 1, "deploy")
	}

	var out Commands
	for _, kind := range CommandKinds {
		if c := found[kind]; c != nil {
			out = append(out, *c)
		}
	}
	return out
}

// DetectStack is the body of the topic "Stack" from the same files: languages
// with their versions first, then up to eight direct dependencies of each. It
// is cut by whole lines to maxRunes letters.
func DetectStack(root, lang string, maxRunes int) string {
	var languages, deps []string
	add := func(from string, names []string, parts ...string) {
		languages = append(languages, "- "+join(", ", parts...))
		header := "Dependencies"
		if lang == "ru" {
			header = "Зависимости"
		}
		n := 0
		for _, name := range names {
			if n == maxStackDeps {
				break
			}
			if !depNameRe.MatchString(name) {
				continue
			}
			if n++; n == 1 {
				deps = append(deps, "- "+header+" ("+from+"):")
			}
			deps = append(deps, "  - "+name)
		}
	}

	if m, ok := readGoMod(root); ok {
		add("go.mod", m.direct, versioned("Go", m.version))
	}
	if p, ok := readPackageJSON(root); ok {
		language := "JavaScript"
		if v, ok := p.versions["typescript"]; ok {
			language = versioned("TypeScript", v)
		}
		node := ""
		if v := p.Engines["node"]; versionRe.MatchString(v) {
			node = "Node " + v
		}
		add("package.json", p.direct, language, node, p.manager)
	}
	if t, ok := readTOML(root, "Cargo.toml", "package", "workspace"); ok {
		edition := ""
		if v := unquote(t.value("package", "edition")); versionRe.MatchString(v) {
			edition = "edition " + v
		}
		add("Cargo.toml", t.keys("dependencies"), versioned("Rust", unquote(t.value("package", "rust-version"))), edition)
	}
	if files := pythonFiles(root); len(files) > 0 {
		version, names := pythonProject(files[0])
		add(files[0].name, names, versioned("Python", version))
	}

	left := maxRunes
	var out []string
	for _, line := range append(languages, deps...) {
		n := utf8.RuneCountInString(line)
		if len(out) > 0 {
			n++
		}
		if n > left {
			break
		}
		left -= n
		out = append(out, line)
	}
	if n := len(out); n > 0 && strings.HasSuffix(out[n-1], ":") {
		out = out[:n-1] // a header whose list did not fit
	}
	return strings.Join(out, "\n")
}

func versioned(language, version string) string {
	if versionRe.MatchString(version) {
		return language + " " + version
	}
	return language
}

// readManifest reads a build file of the project's root. One that is not
// there, leads out of the project, is not text or is too large is skipped.
func readManifest(root, name string) (string, bool) {
	path := filepath.Join(root, name)
	if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() || st.Size() > maxManifestBytes {
		return "", false
	}
	data, err := fsutil.ReadInWorkspace(root, path)
	if err != nil || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", false
	}
	text := strings.TrimPrefix(string(data), byteOrderMark)
	return strings.ReplaceAll(text, "\r\n", "\n"), true
}

func isFile(root, name string) bool {
	abs, _, err := fsutil.ResolveInWorkspace(root, name)
	if err != nil {
		return false
	}
	st, err := os.Stat(abs)
	return err == nil && st.Mode().IsRegular()
}

type goModule struct {
	version string
	direct  []string
}

func readGoMod(root string) (goModule, bool) {
	text, ok := readManifest(root, "go.mod")
	if !ok {
		return goModule{}, false
	}
	var m goModule
	named, block := false, ""
	for _, line := range strings.Split(text, "\n") {
		code, comment, _ := strings.Cut(line, "//")
		words := strings.Fields(code)
		if len(words) == 0 {
			continue
		}
		if block != "" {
			if words[0] == ")" {
				block = ""
				continue
			}
			words = append([]string{block}, words...)
		} else if len(words) == 2 && words[1] == "(" {
			block = words[0]
			continue
		}
		if len(words) < 2 {
			continue
		}
		switch words[0] {
		case "module":
			named = true
		case "go":
			m.version = words[1]
		case "require":
			if strings.TrimSpace(comment) != "indirect" {
				m.direct = append(m.direct, words[1])
			}
		}
	}
	return m, named
}

// onlyProgram is the folder in cmd that holds a program, if there is exactly
// one and its name can stand in a command.
func onlyProgram(root string) string {
	cmd, _, err := fsutil.ResolveInWorkspace(root, "cmd")
	if err != nil {
		return ""
	}
	dirs, err := os.ReadDir(cmd)
	if err != nil {
		return ""
	}
	name := ""
	for _, dir := range dirs {
		if !dir.IsDir() || !isProgram(root, "cmd/"+dir.Name()) {
			continue
		}
		if name != "" {
			return ""
		}
		name = dir.Name()
	}
	if !runNameRe.MatchString(name) {
		return ""
	}
	return name
}

func isProgram(root, dir string) bool {
	files, err := os.ReadDir(filepath.Join(root, dir))
	if err != nil {
		return false
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		text, ok := readManifest(root, filepath.Join(dir, f.Name()))
		if !ok {
			continue
		}
		src, err := parser.ParseFile(token.NewFileSet(), "", text, parser.PackageClauseOnly)
		if err == nil && src.Name.Name == "main" {
			return true
		}
	}
	return false
}

type packageJSON struct {
	Scripts         map[string]string
	Engines         map[string]string
	Dependencies    json.RawMessage
	DevDependencies json.RawMessage

	manager  string
	direct   []string          // the packages it names, in file order
	versions map[string]string // of them
}

func readPackageJSON(root string) (packageJSON, bool) {
	var p packageJSON
	text, ok := readManifest(root, "package.json")
	if !ok || json.Unmarshal([]byte(text), &p) != nil {
		return p, false
	}
	p.versions = map[string]string{}
	for _, raw := range []json.RawMessage{p.Dependencies, p.DevDependencies} {
		versions := map[string]string{}
		if json.Unmarshal(raw, &versions) != nil {
			continue
		}
		// A map forgets the order of the file.
		dec := json.NewDecoder(bytes.NewReader(raw))
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			name, isString := tok.(string)
			if !isString {
				continue
			}
			if _, err := dec.Token(); err != nil { // its version
				break
			}
			if _, seen := p.versions[name]; !seen {
				p.versions[name] = versions[name]
				p.direct = append(p.direct, name)
			}
		}
	}
	p.manager = "npm"
	for _, lock := range [][2]string{
		{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"},
	} {
		if isFile(root, lock[0]) {
			p.manager = lock[1]
			break
		}
	}
	return p, true
}

// has reports a script with something in it. What `npm init` writes for "test"
// only fails.
func (p packageJSON) has(script string) bool {
	body := p.Scripts[script]
	return strings.TrimSpace(body) != "" && !strings.Contains(body, "no test specified")
}

// makeTargets are the targets a Makefile has rules for.
func makeTargets(text string) map[string]bool {
	targets := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		names, rest, ok := strings.Cut(line, ":")
		if !ok || strings.HasPrefix(line, "\t") || strings.ContainsAny(names, "=#") ||
			strings.HasPrefix(strings.TrimLeft(rest, ":"), "=") {
			continue
		}
		for _, n := range strings.Fields(names) {
			if runNameRe.MatchString(n) {
				targets[n] = true
			}
		}
	}
	return targets
}

// tomlFile is as much of a TOML file as the build files need: its keys by
// table, in order, with their values as written.
type tomlFile []tomlEntry

type tomlEntry struct{ table, key, value string }

var tomlTableRe = regexp.MustCompile(`^\[+\s*([^\]]+?)\s*\]+\s*(?:#.*)?$`)

// readTOML reads a file that has at least one of the tables, or any table when
// none is named; one without them is not what its name says.
func readTOML(root, name string, tables ...string) (tomlFile, bool) {
	text, ok := readManifest(root, name)
	if !ok {
		return nil, false
	}
	t := parseTOML(text)
	return t, slices.ContainsFunc(t, func(e tomlEntry) bool {
		return e.key == "" && (len(tables) == 0 || slices.Contains(tables, e.table))
	})
}

func parseTOML(text string) tomlFile {
	var t tomlFile
	table := ""
	for text != "" {
		line, rest, _ := strings.Cut(text, "\n")
		at := text
		text = rest
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if m := tomlTableRe.FindStringSubmatch(line); m != nil {
			table = m[1]
			t = append(t, tomlEntry{table: table})
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if strings.HasPrefix(value, "[") {
			at = at[strings.IndexByte(at, '['):]
			items, end := tomlArray(at)
			if end < 0 {
				break // never closed: nothing after it can be told apart
			}
			_, text, _ = strings.Cut(at[end:], "\n")
			value = strings.Join(items, "\n")
		}
		t = append(t, tomlEntry{table, strings.Trim(strings.TrimSpace(key), `"'`), value})
	}
	return t
}

// tomlArray reads the strings of the array s starts with and where it ends, -1
// if it does not.
func tomlArray(s string) (items []string, end int) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '[':
			depth++
		case ']':
			if depth--; depth == 0 {
				return items, i
			}
		case '#':
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				return items, -1
			}
			i += end
		case '"', '\'':
			end := strings.IndexByte(s[i+1:], c)
			if end < 0 {
				return items, -1
			}
			items = append(items, s[i+1:i+1+end])
			i += end + 1
		}
	}
	return items, -1
}

func (t tomlFile) value(table, key string) string {
	for _, e := range t {
		if e.table == table && e.key == key {
			return e.value
		}
	}
	return ""
}

// keys are the names a table gives, as `name = …` or as `[table.name]`.
func (t tomlFile) keys(table string) []string {
	var out []string
	for _, e := range t {
		switch name, sub := strings.CutPrefix(e.table, table+"."); {
		case e.table == table && e.key != "":
			out = append(out, e.key)
		case sub && e.key == "":
			out = append(out, strings.Trim(name, `"'`))
		}
	}
	return out
}

// unquote is a TOML string without its quotes; "" for anything else.
func unquote(v string) string {
	if len(v) < 2 || v[0] != '"' && v[0] != '\'' {
		return ""
	}
	s, _, ok := strings.Cut(v[1:], v[:1])
	if !ok {
		return ""
	}
	return s
}

type manifest struct{ name, text string }

// pythonFiles are pyproject.toml and the requirements*.txt that are there.
func pythonFiles(root string) []manifest {
	var out []manifest
	if _, ok := readTOML(root, "pyproject.toml"); ok {
		text, _ := readManifest(root, "pyproject.toml")
		out = append(out, manifest{"pyproject.toml", text})
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if n := e.Name(); strings.HasPrefix(n, "requirements") && strings.HasSuffix(n, ".txt") {
			if text, ok := readManifest(root, n); ok {
				out = append(out, manifest{n, text})
			}
		}
	}
	return out
}

// mentions is the first of the files that names the tool outside a comment.
func mentions(files []manifest, tool string) string {
	re := regexp.MustCompile(`(?:^|[^\w-])` + tool + `(?:\W|$)`)
	for _, f := range files {
		for _, line := range strings.Split(f.text, "\n") {
			code, _, _ := strings.Cut(line, "#")
			if re.MatchString(code) {
				return f.name
			}
		}
	}
	return ""
}

var pythonNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*`)

func pythonProject(f manifest) (version string, names []string) {
	reqs := strings.Split(f.text, "\n")
	if f.name == "pyproject.toml" {
		t := parseTOML(f.text)
		version = unquote(t.value("project", "requires-python"))
		reqs = strings.Split(t.value("project", "dependencies"), "\n")
		for _, name := range t.keys("tool.poetry.dependencies") {
			if name != "python" {
				reqs = append(reqs, name)
			} else if version == "" {
				version = unquote(t.value("tool.poetry.dependencies", "python"))
			}
		}
	}
	for _, r := range reqs {
		if name := pythonNameRe.FindString(strings.TrimSpace(r)); name != "" {
			names = append(names, name)
		}
	}
	return version, names
}
