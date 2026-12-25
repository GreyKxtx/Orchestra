package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/projectdoc"
)

// The scripts of the packages.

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
		any := false
		for _, dir := range in.t.folders {
			if in.refused || in.t.ctx.Err() != nil {
				return
			}
			if p := in.t.readPackage(dir); p.state == aFile {
				if !in.compares(len(p.Scripts), name) {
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
		if !in.compares(len(p.Scripts), name) {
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

// compares counts how many names a pattern is held against, and one for a plain
// name.
func (in *inspection) compares(names int, pattern string) bool {
	if !strings.ContainsAny(pattern, "*/") {
		names = 1
	}
	return in.works(names)
}

// works counts what is done for one call; past the bound the command is not
// followed further.
func (in *inspection) works(n int) bool {
	if in.t.work+n > maxWork {
		in.refuse(OverLimit, "names of scripts")
		return false
	}
	in.t.work += n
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
	if in.off(name, len(extra) > 0, id) || servesOrShips(name) {
		in.refuse(NotACheck, name)
		return
	}
	if in.collect {
		return
	}
	if in.active[id] {
		in.doubt(RunsItself, name)
		return
	}
	with := id + "\x00" + strings.Join(extra, "\x00")
	if in.called[with] {
		return
	}
	in.called[with] = true
	in.active[id] = true
	in.within = append(in.within, dir)
	defer func() {
		delete(in.active, id)
		in.within = in.within[:len(in.within)-1]
	}()
	in.body(dir, "pre"+name, nil)
	in.body(dir, name, extra)
	in.body(dir, "post"+name, nil)
}

func (in *inspection) body(dir, name string, extra []string) {
	text := in.t.readPackage(dir).Scripts[name]
	if strings.TrimSpace(text) == "" || in.refused {
		return
	}
	if id := dir + "\x00" + name; !in.bodies[id] {
		if len(in.bodies) >= maxScripts {
			in.refuse(OverLimit, fmt.Sprintf("%d scripts", maxScripts))
			return
		}
		in.bodies[id] = true
		if in.quiet > 0 {
			in.c.Hidden = true
		} else {
			in.c.Script = append(in.c.Script, shown(text))
		}
		sum := sha256.Sum256([]byte(in.c.raw + text))
		in.c.raw = hex.EncodeToString(sum[:])
	}
	// The manager puts what it was given at the end of the script.
	for _, e := range extra {
		if plainRe.MatchString(e) {
			text += " " + e
		} else {
			text += " '" + e + "'"
		}
	}
	in.line(place{dir: dir}, text)
}
