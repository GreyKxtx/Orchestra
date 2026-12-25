package checks

import (
	"go/build/constraint"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

var (
	missingSystems = []string{"linux", "windows", "darwin", "freebsd", "netbsd", "openbsd", "dragonfly", "solaris", "illumos", "aix", "android", "ios", "plan9", "js", "wasip1"}
	missingChips   = []string{"amd64", "arm64", "386", "arm", "wasm", "ppc64", "ppc64le", "riscv64", "s390x", "loong64", "mips", "mipsle", "mips64", "mips64le"}
	missingUnlike  = map[string]bool{"windows": true, "plan9": true, "js": true, "wasip1": true} // the others are "unix"
)

// missingIsBuilt reports a Go file some usual build takes in: on one system or
// another, and without a tag one has to know of.
func missingIsBuilt(f *rules.File) bool {
	_, file, err := f.Go()
	if err != nil {
		return false
	}
	var all []constraint.Expr
	for _, group := range file.Comments {
		f.Checkpoint()
		for _, c := range group.List {
			if c.Pos() >= file.Package {
				continue
			}
			if constraint.IsGoBuild(c.Text) || constraint.IsPlusBuild(c.Text) {
				if e, err := constraint.Parse(c.Text); err == nil {
					all = append(all, e)
				}
			}
		}
	}
	if len(all) == 0 {
		return true
	}
	for _, system := range missingSystems {
		for _, chip := range missingChips {
			for with := range 4 {
				f.Checkpoint()
				holds := !slices.ContainsFunc(all, func(e constraint.Expr) bool {
					return !e.Eval(func(tag string) bool {
						switch tag {
						case system, chip, "gc":
							return true
						case "unix":
							return !missingUnlike[system]
						case "cgo":
							return with&1 != 0
						case "race", "msan", "asan":
							return with&2 != 0
						}
						return strings.HasPrefix(tag, "go1.")
					})
				})
				if holds {
					return true
				}
			}
		}
	}
	return false
}

func missingIsGoSetting(file string) bool {
	base := path.Base(file)
	return base == "go.mod" || base == "go.work"
}

// missingMod is a go.mod, or a go.work.
type missingMod struct {
	file, dir string
	module    string
	names     map[string]bool   // the modules it requires or replaces
	local     map[string]string // modules it replaces by a folder of the project
	uses      []string          // folders of a go.work
	early     bool              // before go 1.17 it need not name what it takes by way of others
}

type missingGo struct {
	*missing
	mods    map[string]*missingMod // by path; nil: there, and nobody can look at it
	outside bool                   // a go.work leads out of the project
}

func missingGoOf(m *missing) *missingGo {
	return &missingGo{missing: m, mods: map[string]*missingMod{}}
}

// above is the nearest file of this name at or above a folder. unknown: it is
// there and cannot be looked at.
func (g *missingGo) above(dir, name string) (mod *missingMod, unknown bool) {
	for ; ; dir = path.Dir(dir) {
		if file := path.Join(dir, name); g.tree.hasFile(file) {
			mod = g.read(file)
			return mod, mod == nil
		}
		if dir == "." {
			return nil, false
		}
	}
}

func (g *missingGo) read(file string) *missingMod {
	if mod, had := g.mods[file]; had {
		return mod
	}
	var mod *missingMod
	if src, ok := g.p.Read(file); ok {
		mod = missingReadMod(file, string(src))
	}
	g.mods[file] = mod
	return mod
}

// missingReadMod reads what matters here of the lines of a go.mod or a go.work.
func missingReadMod(file, src string) *missingMod {
	mod := &missingMod{file: file, dir: path.Dir(file), early: true, names: map[string]bool{}, local: map[string]string{}}
	block := ""
	for line := range strings.Lines(src) {
		line, _, _ = strings.Cut(line, "//")
		words := strings.Fields(line)
		for i, w := range words {
			if s, err := strconv.Unquote(w); err == nil {
				words[i] = s
			}
		}
		switch {
		case len(words) == 0:
			continue
		case words[0] == ")":
			block = ""
			continue
		case len(words) == 2 && words[1] == "(":
			block = words[0]
			continue
		case block != "":
			words = append([]string{block}, words...)
		case len(words) == 1:
			continue
		}
		switch what := words[1]; words[0] {
		case "module":
			mod.module = what
		case "go":
			minor, _ := strconv.Atoi(strings.SplitN(strings.TrimPrefix(what, "1.")+".", ".", 2)[0])
			mod.early = strings.HasPrefix(what, "1.") && minor < 17
		case "require":
			mod.names[what] = true
		case "replace":
			mod.names[what] = true
			if to := words[len(words)-1]; strings.HasPrefix(to, "./") || strings.HasPrefix(to, "../") {
				mod.local[what] = path.Join(mod.dir, to)
			}
		case "use":
			mod.uses = append(mod.uses, path.Join(mod.dir, what))
		}
	}
	return mod
}

// look judges an import that leads to no package of the graph. there: it is
// found after all.
func (g *missingGo) look(l ckg.ImportLink) (there bool) {
	first, _, _ := strings.Cut(l.Raw, "/")
	if first == "C" || first == "." || first == ".." || l.State == ckg.ImportExternal && !strings.Contains(first, ".") {
		return false // cgo, or the standard library
	}
	own, unknown := g.above(path.Dir(l.File), "go.mod")
	if own == nil || unknown {
		return false
	}
	mods := []*missingMod{own}
	rests := g.tree.place(nil, own.file)
	work, unknown := g.above(own.dir, "go.work")
	if unknown {
		return false
	}
	if work != nil {
		rests = g.tree.place(rests, work.file)
		mods = append(mods, work)
		for _, dir := range work.uses {
			file := path.Join(dir, "go.mod")
			if dir == ".." || strings.HasPrefix(dir, "../") {
				g.outside = true // whatever it requires is there for all
				return false
			}
			if file == own.file || !g.tree.hasFile(file) {
				continue
			}
			mod := g.read(file)
			if mod == nil {
				return false
			}
			mods = append(mods, mod)
			rests = g.tree.place(rests, file)
		}
	}
	// The module with the longest name that is the beginning of the import.
	name, dir, at := "", "", false
	for of := l.Raw; of != "." && of != "/" && name == ""; of = path.Dir(of) {
		for _, mod := range mods {
			switch local, replaced := mod.local[of]; {
			case mod.module == of && of != "":
				name, dir, at = of, mod.dir, true
			case replaced && !strings.HasPrefix(local, ".."):
				name, dir, at = of, local, true
			case mod.names[of] && name == "":
				name = of
			}
		}
	}
	for _, mod := range []*missingMod{own, work} {
		if mod != nil && g.tree.hasGo(path.Join(mod.dir, "vendor", l.Raw)) {
			return false
		}
	}
	h := rules.Hit{Line: l.Line, Subject: l.Raw}
	switch {
	case name != "" && !at:
		return false // somebody else's, and required
	case name == "":
		h.Kind, h.Note = missingModule, "no module "+own.file+" requires has it"
		h.ByHand = own.early
		if own.early {
			h.Note += "; before go 1.17 it need not name what comes by way of others"
		}
	default:
		dir = path.Join(dir, strings.TrimPrefix(strings.TrimPrefix(l.Raw, name), "/"))
		if g.tree.hasGo(dir) {
			return true
		}
		h.Kind, h.Note = missingTarget, "there is no Go package in "+dir
		if g.tree.isMade(dir, ".go") {
			h.ByHand, h.Note = true, h.Note+"; a program may make it"
		}
	}
	g.found(l, h, rests...)
	return false
}
