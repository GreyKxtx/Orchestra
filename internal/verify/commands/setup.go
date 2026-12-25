package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/projectdoc"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// What sets up a package manager and the go command.

// setupFiles say how a package manager runs a script: in which shell, with
// which options and variables, and with what program in its own place. Each
// with the managers that read it, and the lines that change nothing of that: any
// other is a doubt. Without such lines the file itself is one.
var setupFiles = []struct {
	name string
	of   map[string]bool
	calm *regexp.Regexp
}{
	{".npmrc", set("npm", "pnpm", "bun", "yarn"), regexp.MustCompile(`^((registry|save-exact|save-prefix|engine-strict|legacy-peer-deps|strict-peer-dependencies|auto-install-peers|fund|audit|loglevel|package-lock|node-linker|@[\w.-]+:registry|//[\w.:/-]+:_authToken)\s*=.*|[#;].*)$`)},
	{".yarnrc", set("yarn"), regexp.MustCompile(`^((registry|save-prefix|network-timeout|disable-self-update-check|lastUpdateCheck) +[^ ]+|#.*)$`)},
	{".yarnrc.yml", set("yarn"), regexp.MustCompile(`^((nodeLinker|enableTelemetry|enableGlobalCache|compressionLevel|npmRegistryServer): +["\w][^ ]*|#.*)$`)},
	{"pnpm-workspace.yaml", set("pnpm"), regexp.MustCompile(`^(packages:|- +["']?[\w@!./*-]+["']?|#.*)$`)},
	{"bunfig.toml", set("bun"), regexp.MustCompile(`^#.*$`)},
	{".pnp.cjs", set("yarn"), nil}, {".pnp.loader.mjs", set("yarn"), nil},
	// Read in the place of a package.json, or beside it: not here.
	{"package.yaml", set("pnpm"), nil}, {"package.json5", set("pnpm"), nil},
	// Code that runs with every command.
	{".pnpmfile.cjs", set("pnpm"), nil}, {".pnpmfile.mjs", set("pnpm"), nil}, {".pnpmfile.js", set("pnpm"), nil},
}

var (
	// calmEnv are the lines of a .env that change nothing of what runs.
	calmEnv = regexp.MustCompile(`^((NODE_ENV|CI|FORCE_COLOR|NO_COLOR|TZ|LANG|LC_ALL) *= *[\w./:-]*|#.*)$`)
	// calmPin is a released version of a manager; it may also be an address.
	calmPin = regexp.MustCompile(`^(npm|pnpm|yarn|bun)@[0-9][\w.-]*(\+sha[0-9]+\.[0-9a-f]+)?$`)
)

// managerSetup takes down what sets a manager up, from a folder up to the root.
func (in *inspection) managerSetup(manager, dir string) {
	if manager == "yarnpkg" {
		manager = "yarn"
	}
	for ; ; dir = path.Dir(dir) {
		if in.setUp[manager+"\x00"+dir] {
			return // and the folders above it
		}
		in.setUp[manager+"\x00"+dir] = true
		if manager != "npm" {
			in.beside(MayInstall, manager)
			if !slices.Contains(in.installs, dir) {
				in.installs = append(in.installs, dir)
			}
		}
		for _, s := range setupFiles {
			if s.of[manager] {
				in.setting(dir, path.Join(dir, s.name), s.calm)
				if file := path.Join(dir, s.name); strings.HasPrefix(s.name, ".pnp") && in.files[file] {
					in.beside(ManagerHook, file)
				}
			}
		}
		names, ok := in.t.envFiles(manager, dir)
		if !ok {
			in.doubt(Setup, path.Join(dir, ".env"))
		}
		for _, name := range names {
			in.setting(dir, path.Join(dir, name), calmEnv)
		}
		file := path.Join(dir, "package.json")
		p := in.t.readPackage(dir)
		if p.state != aFile && p.state != missing {
			in.doubt(Setup, file)
		}
		if p.ManagerPin != "" {
			in.pin(file+"#packageManager", p.ManagerPin)
			if !calmPin.MatchString(p.ManagerPin) {
				in.doubt(Setup, file+": packageManager")
			}
		}
		if p.ManagerSetup != "" {
			in.pin(file+"#setup", p.ManagerSetup)
			in.doubt(Setup, file)
		}
		if dir == "." {
			return
		}
	}
}

// envFiles are the files of variables a manager loads by itself: which of them
// is a matter of a variable, so all are. false when they cannot be told.
func (t *tree) envFiles(manager, dir string) ([]string, bool) {
	switch manager {
	case "yarn":
		return []string{".env.yarn"}, true
	case "bun":
	default:
		return nil, true
	}
	l, ok := t.list(dir)
	return slices.DeleteFunc(slices.Clone(l.names), func(n string) bool { return !strings.HasPrefix(n, ".env") }), ok
}

// installWords are the scripts an install runs, of the package and of others of
// its workspace.
var installWords = []string{"pnpm:devPreinstall", "preinstall", "install", "postinstall", "prepublish", "preprepare", "prepare", "postprepare"}

// installScripts tells of what may run where a manager installs first: the
// scripts of the packages from its folder up, and of the packages a workspace
// among them has. It comes last: what the command itself calls is shown as
// that.
func (in *inspection) installScripts() {
	in.besides = true
	in.quiet++
	defer func() { in.besides = false; in.quiet-- }()
	seen := map[string]bool{}
	for i := 0; i < len(in.installs); i++ { // it grows while they are read
		dir := in.installs[i]
		in.ofInstall(dir, seen)
		if !in.t.readPackage(dir).Workspaces {
			continue
		}
		for _, d := range in.t.folders {
			if in.refused || !in.works(1) {
				return
			}
			rel := strings.TrimPrefix(d, dir+"/")
			if (dir == "." && d != "." || rel != d) && in.t.readPackage(dir).Owns(rel) {
				in.ofInstall(d, seen)
			}
		}
	}
}

func (in *inspection) ofInstall(dir string, seen map[string]bool) {
	if in.refused || seen[dir] || in.t.ctx.Err() != nil {
		return
	}
	seen[dir] = true
	p := in.t.readPackage(dir)
	for _, name := range installWords {
		text := p.Scripts[name]
		if strings.TrimSpace(text) == "" {
			continue
		}
		file := path.Join(dir, "package.json")
		in.beside(InstallScript, file+", "+name+": "+text)
		in.pin(file+"#"+name, text)
		in.within = append(in.within, dir)
		in.line(place{dir: dir}, text)
		in.within = in.within[:len(in.within)-1]
	}
}

// versionFiles choose the version of a tool, for the programs that stand in for
// it (asdf, mise, nvm and others). A line that names a version is harmless; one
// that may name a place in the project, or anything else, is a doubt.
var versionFiles = []struct {
	name *regexp.Regexp
	of   map[string]bool // nil: every program
	calm *regexp.Regexp
}{
	{regexp.MustCompile(`^\.tool-versions$`), nil, regexp.MustCompile(`^([\w-]+([ \t]+(v?[0-9][\w.+-]*|latest|system))+([ \t]*#.*)?|#.*)$`)},
	{miseRe, nil, tomlVersions},
	{regexp.MustCompile(`^\.prototools$`), nil, tomlVersions},
	{regexp.MustCompile(`^\.(nvmrc|node-version|n-node-version)$`), ofNode, regexp.MustCompile(`^(v?[0-9][\w.+-]*|lts/[\w*-]+|node|stable|latest|lts|#.*)$`)},
	{regexp.MustCompile(`^\.go-version$`), set("go", "golangci-lint"), aVersion},
	{regexp.MustCompile(`^\.python-version$`), set("pytest", "ruff"), aVersion},
}

var (
	miseRe       = regexp.MustCompile(`^\.?mise(\.[^.]+)*\.toml$`)
	aVersion     = regexp.MustCompile(`^(v?[0-9][\w.+-]*|#.*)$`)
	tomlVersions = regexp.MustCompile(`^(\[tools\]|[\w-]+ *= *"(v?[0-9][\w.+-]*|latest|lts)"|#.*)$`)
	ofNode       = set("node", "npm", "pnpm", "yarn", "yarnpkg", "bun", "tsc", "vue-tsc", "jest", "vitest", "mocha", "eslint", "vite", "webpack")
	// miseFolders may hold more files of that kind than are named here.
	miseFolders = []string{".mise", ".config/mise", "mise"}
)

// choosesVersion reports a name, in small letters, that versions looks at.
func choosesVersion(name string) bool {
	if name == ".config" || slices.Contains(miseFolders, name) {
		return true
	}
	for _, v := range versionFiles {
		if v.name.MatchString(name) {
			return true
		}
	}
	return false
}

// versions takes down the files that choose the version of a program, from a
// folder up to the root. Of a program that is not listed nobody asks.
func (in *inspection) versions(dir, program string) {
	if forms[program] == nil && askedForms[program] == nil && program != "node" {
		return
	}
	for ; ; dir = path.Dir(dir) {
		if in.setUp["version\x00"+program+"\x00"+dir] {
			return // and the folders above it
		}
		in.setUp["version\x00"+program+"\x00"+dir] = true
		l, ok := in.t.list(dir)
		if !ok {
			in.doubt(OverLimit, "names of files")
		}
		for _, name := range l.choose {
			lower := strings.ToLower(name)
			for _, v := range versionFiles {
				if (v.of == nil || v.of[program]) && v.name.MatchString(lower) {
					in.setting(dir, path.Join(dir, name), v.calm)
				}
			}
			if lower == ".config" {
				in.miseIn(path.Join(dir, name))
			}
			for _, folder := range miseFolders {
				if first, _, _ := strings.Cut(folder, "/"); first == lower {
					in.miseFolder(path.Join(dir, folder), folder == "mise")
				}
			}
		}
		if dir == "." {
			return
		}
	}
}

// miseIn reads mise.toml and its variants in a folder .config.
func (in *inspection) miseIn(dir string) {
	l, ok := in.t.list(dir)
	if !ok {
		in.doubt(OverLimit, "names of files")
	}
	for _, name := range l.choose {
		if miseRe.MatchString(strings.ToLower(name)) {
			in.setting(dir, path.Join(dir, name), tomlVersions)
		}
	}
}

// miseFolder is a doubt when it holds settings. plain: its name may be of
// anything, and only the files of mise make it that.
func (in *inspection) miseFolder(dir string, plain bool) {
	l, ok := in.t.list(dir)
	is := !ok || len(l.names) > 0 && !plain
	for _, name := range l.names {
		if strings.HasSuffix(name, ".toml") && strings.HasPrefix(name, "config.") {
			in.addIfThere(path.Join(dir, name))
			is = true
		}
		if name == "conf.d" {
			is = true
			more, _ := in.t.list(path.Join(dir, name))
			for _, n := range more.names {
				in.addIfThere(path.Join(dir, name, n))
			}
		}
	}
	if is {
		in.doubt(Setup, dir)
	}
}

// setting reads one of the files: script-shell=./x.sh, yarnPath: x.cjs,
// preload = ["./x.ts"].
func (in *inspection) setting(dir, file string, calm *regexp.Regexp) {
	if !in.addIfThere(file) {
		return
	}
	if calm == nil {
		in.doubt(Setup, file)
		return
	}
	text, ok := in.t.texts[file]
	if !ok {
		if in.t.takes(file) == aFile {
			data, err := fsutil.ReadInWorkspace(in.t.root, filepath.Join(in.t.root, filepath.FromSlash(file)))
			if err == nil && len(data) <= maxText {
				text = string(data)
			} else {
				text = "?"
			}
		} else {
			text = "?" // no line of any of them
		}
		in.t.texts[file] = text
	}
	for line := range strings.FieldsFuncSeq(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if !in.works(1) {
			return
		}
		if !calm.MatchString(line) || !looksAsItIs(strings.ReplaceAll(line, "\t", " ")) {
			in.doubt(Setup, strings.TrimSuffix(file+": "+settingName(line), ": "))
			for _, w := range strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(" \t=,\"'[]{}", r) }) {
				in.file(dir, w, false)
			}
		}
	}
}

// settingName is what a line sets, and never the value: it may be a secret, and
// so may a line that is no setting.
func settingName(line string) string {
	if i := strings.IndexAny(line, "= \t"); i > 0 && i <= 40 {
		return strings.TrimSuffix(line[:i], ":")
	}
	return ""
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
