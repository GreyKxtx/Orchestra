package projectdoc

import (
	"bytes"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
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

	if _, ok := readGoMod(root, "."); ok {
		if name := onlyProgram(root); name != "" {
			add(CommandDev, "go.mod", "go run ./cmd/"+name)
		}
		add(CommandTest, "go.mod", "go test ./...")
		add(CommandCheck, "go.mod", "go vet ./...")
	}
	if p, ok := readPackageJSON(root, "."); ok {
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

	if m, ok := readGoMod(root, "."); ok {
		add("go.mod", m.direct, versioned("Go", m.version))
	}
	if p, ok := readPackageJSON(root, "."); ok {
		language := "JavaScript"
		if v, ok := p.versions["typescript"]; ok {
			language = versioned("TypeScript", v)
		}
		node := ""
		if versionRe.MatchString(p.node) {
			node = "Node " + p.node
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
	file := filepath.Join(root, name)
	if st, err := os.Stat(file); err != nil || !st.Mode().IsRegular() || st.Size() > maxManifestBytes {
		return "", false
	}
	data, err := fsutil.ReadInWorkspace(root, file)
	if err != nil || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", false
	}
	text := strings.TrimPrefix(string(data), byteOrderMark)
	return strings.ReplaceAll(text, "\r\n", "\n"), true
}

// IsFile reports whether a path of the project leads to a file inside it.
func IsFile(root, name string) bool { return isFile(root, name) }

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

// IsGoModule reports whether a folder of the project, "." for its root, is a
// Go module.
func IsGoModule(root, dir string) bool {
	_, ok := readGoMod(root, dir)
	return ok
}

// ReadGoWork gives the folders a folder's go.work uses, as it writes them;
// false when it has none.
func ReadGoWork(root, dir string) ([]string, bool) {
	text, ok := readManifest(root, path.Join(dir, "go.work"))
	if !ok {
		return nil, false
	}
	var dirs []string
	block := ""
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "//")
		line = strings.TrimSpace(line)
		verb, rest, _ := strings.Cut(line, " ")
		switch {
		case line == ")":
			block = ""
			continue
		case block != "":
			verb, rest = block, line
		case strings.TrimSpace(rest) == "(":
			block = verb
			continue
		}
		if rest = strings.Trim(strings.TrimSpace(rest), "\"`"); verb == "use" && rest != "" {
			dirs = append(dirs, rest)
		}
	}
	return dirs, true
}

// ReadGoLines gives the go and toolchain lines of a go.mod or a go.work, file
// from the project's root: they choose the toolchain the go command loads and
// hands over to. false when the file cannot be read.
func ReadGoLines(root, file string) ([]string, bool) {
	text, ok := readManifest(root, file)
	if !ok {
		return nil, false
	}
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		line, _, _ = strings.Cut(line, "//")
		if words := strings.Fields(line); len(words) > 1 && (words[0] == "go" || words[0] == "toolchain") {
			lines = append(lines, strings.Join(words, " "))
		}
	}
	return lines, true
}

func readGoMod(root, dir string) (goModule, bool) {
	text, ok := readManifest(root, path.Join(dir, "go.mod"))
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

type manifest struct{ name, text string }

// pythonFiles are pyproject.toml and the requirements*.txt that are there. The
// files' names get into Command.From and the document, so only names do.
func pythonFiles(root string) []manifest {
	var out []manifest
	if _, ok := readTOML(root, "pyproject.toml"); ok {
		text, _ := readManifest(root, "pyproject.toml")
		out = append(out, manifest{"pyproject.toml", text})
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if n := e.Name(); strings.HasPrefix(n, "requirements") && strings.HasSuffix(n, ".txt") && runNameRe.MatchString(n) {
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
