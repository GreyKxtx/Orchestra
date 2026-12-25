package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/internal/projectdoc"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// What sets up a package manager and the go command.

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
