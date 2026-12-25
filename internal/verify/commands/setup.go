package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path"
	"path/filepath"
	"regexp"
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
		for _, s := range setupFiles {
			if s.of[manager] {
				in.setting(dir, path.Join(dir, s.name), s.calm)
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
	found, ok := t.envs[dir]
	if !ok {
		if !t.look() {
			return nil, false
		}
		entries, err := os.ReadDir(filepath.Join(t.root, filepath.FromSlash(dir)))
		if err != nil {
			return nil, false
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".env") {
				found = append(found, e.Name())
			}
		}
		t.envs[dir] = found
	}
	return found, true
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
