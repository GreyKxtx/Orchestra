package checks

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/gitignore"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// missingTree tells what there is, in the project as the checks have it and on
// the disk: the graph leaves out what Git ignores and what builds make, and an
// import of that is not missing. A folder is listed, and nothing in it read.
type missingTree struct {
	root    string
	files   map[string]bool
	gone    map[string]bool // on the disk still, perhaps
	ignored *gitignore.Tree
	hides   map[string]bool // what Git leaves out, of what was asked
	dirs    map[string]*missingDir
	step    func(int)
}

type missingState uint8

const (
	missingNowhere missingState = iota // there is no such folder
	missingListed                      // all that is in it is known
	missingShut                        // nobody can tell: a link, or it cannot be read
)

// missingDir is a folder.
type missingDir struct {
	state   missingState
	files   map[string]bool // by each of the shorter names, too: x of x.ios.tsx
	exact   map[string]bool
	folders map[string]bool   // and links to somewhere
	links   map[string]bool   // of the folders
	folded  map[string]string // a name of files and folders by itself in small letters
	hasGo   bool
	hasMore bool // something Go may be made of
}

func missingTreeOf(p *rules.Project) *missingTree {
	t := &missingTree{root: p.Root, files: map[string]bool{}, gone: map[string]bool{}, hides: map[string]bool{}, dirs: map[string]*missingDir{}, step: func(int) {}}
	if p.Root != "" {
		t.ignored = gitignore.Open(p.Root)
	}
	for _, name := range p.Gone {
		t.gone[path.Clean(name)] = true
	}
	for _, f := range p.Files {
		p.Checkpoint()
		t.files[f.Path] = true
		for at := f.Path; at != "."; at = path.Dir(at) {
			d, had := t.dirs[path.Dir(at)]
			if !had {
				d = &missingDir{files: map[string]bool{}, exact: map[string]bool{}, folders: map[string]bool{}, links: map[string]bool{}, folded: map[string]string{}}
				t.dirs[path.Dir(at)] = d
			}
			if at != f.Path {
				d.folders[path.Base(at)], d.folded[strings.ToLower(path.Base(at))] = true, path.Base(at)
			} else {
				d.addFile(path.Base(at))
			}
			if had {
				break
			}
		}
	}
	return t
}

func (d *missingDir) addFile(name string) {
	for i := range name {
		if name[i] == '.' && i > 0 && !missingIsBeside(name[i:]) {
			d.files[name[:i]], d.folded[strings.ToLower(name[:i])] = true, name[:i]
		}
	}
	d.files[name], d.exact[name], d.folded[strings.ToLower(name)] = true, true, name
	switch ext := path.Ext(name); {
	case ext == ".go":
		d.hasGo = true
	case !slices.Contains([]string{"", name, ".md", ".txt", ".png", ".jpg", ".svg", ".gif"}, ext):
		d.hasMore = true
	}
}

// dir is what there is in a folder: of the project's files and of the disk's,
// without those this change took away.
func (t *missingTree) dir(name string) *missingDir {
	d := t.dirs[name]
	if d != nil && d.state != missingNowhere || d != nil && d.files == nil {
		return d
	}
	known := d != nil // with files of the project in it, some perhaps not on the disk yet
	if d == nil {
		d = &missingDir{}
		t.dirs[name] = d
	}
	if name == ".." || strings.HasPrefix(name, "../") || path.IsAbs(name) || t.root == "" {
		d.state = missingShut
		return d
	}
	if name != "." {
		switch up, base := t.dir(path.Dir(name)), path.Base(name); {
		case up.state == missingShut || up.links[base]:
			d.state = missingShut
			return d
		case up.state == missingNowhere || !up.folders[base]:
			if known {
				d.state = missingListed
			}
			return d
		}
	}
	entries, err := os.ReadDir(filepath.Join(t.root, filepath.FromSlash(name)))
	t.step(len(entries))
	if err != nil && !(known && os.IsNotExist(err)) {
		d.state = missingShut
		return d
	}
	d.state = missingListed
	if !known {
		d.files, d.exact, d.folders, d.links, d.folded = map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]string{}
	}
	for _, e := range entries {
		of := e.Name()
		switch {
		case e.IsDir():
			d.folders[of], d.folded[strings.ToLower(of)] = true, of
		case !e.Type().IsRegular(): // a link, a junction: to a file or to a folder
			d.addFile(of)
			d.folders[of], d.links[of], d.hasMore = true, true, true
		case !t.gone[path.Join(name, of)]:
			d.addFile(of)
		}
	}
	return d
}

// missingIsBeside reports the end of a file's name that says it is about the
// one called by the beginning: x.test.ts is there without x.
func missingIsBeside(end string) bool {
	for _, what := range []string{".test.", ".spec.", ".stories.", ".bench.", ".cy."} {
		if strings.HasPrefix(end, what) {
			return true
		}
	}
	return false
}

// hasFile reports a very file. Git may leave out a go.work, and it counts.
func (t *missingTree) hasFile(name string) bool {
	return !t.gone[name] && t.files[name] || !t.gone[name] && t.dir(path.Dir(name)).exact[path.Base(name)]
}

// place is a settings file a finding rests on, if it is one of the project's.
func (t *missingTree) place(rests []arch.Place, name string) []arch.Place {
	if t.files[name] {
		rests = append(rests, arch.Place{File: name})
	}
	return rests
}

// missingAt is what there is at the place an import means.
type missingAt uint8

const (
	missingNothing missingAt = iota // its folder was read, and it is not in it
	missingThere
	missingUntold     // nobody can tell
	missingFolderless // the folder it is to be in is not there
)

// script looks for a file a script means, in every ending and as a folder's
// index. near is what is there and nearly it: a name in other letters, a folder
// without an index.
func (t *missingTree) script(name string) (at missingAt, near string) {
	names := []string{path.Base(name)}
	if ext := path.Ext(name); slices.Contains(missingExts, ext) {
		names = append(names, strings.TrimSuffix(names[0], ext))
	}
	in := path.Dir(name)
	if name == "." {
		if d := t.dir("."); d.files["index"] || d.files["package.json"] {
			return missingThere, ""
		}
		return missingUntold, ""
	}
	d := t.dir(in)
	switch d.state {
	case missingShut:
		return missingUntold, ""
	case missingNowhere:
		return missingFolderless, t.nearly(in)
	}
	for _, n := range names {
		if d.files[n] {
			return missingThere, ""
		}
	}
	if d.folders[names[0]] {
		switch sub := t.dir(name); {
		case sub.state == missingShut:
			return missingUntold, ""
		case sub.files["index"] || sub.files["package.json"]:
			return missingThere, ""
		}
		return missingNothing, name
	}
	for _, n := range names {
		if other := d.folded[strings.ToLower(n)]; other != "" {
			return missingNothing, path.Join(in, other)
		}
	}
	return missingNothing, ""
}

// nearly is a folder that is there by the name in other letters.
func (t *missingTree) nearly(name string) string {
	name = t.top(name)
	if other := t.dir(path.Dir(name)).folded[strings.ToLower(path.Base(name))]; other != "" && other != path.Base(name) {
		return path.Join(path.Dir(name), other)
	}
	return ""
}

// top is the highest of the folders above that are not there.
func (t *missingTree) top(name string) string {
	for up := path.Dir(name); up != "." && up != "/" && t.dir(up).state == missingNowhere; up = path.Dir(up) {
		name = up
	}
	return name
}

// took is the file this change took away that an import means, "" for none.
func (t *missingTree) took(name string) string {
	if len(t.gone) == 0 {
		return ""
	}
	stem := name
	if ext := path.Ext(name); slices.Contains(missingExts, ext) {
		stem = strings.TrimSuffix(name, ext)
	}
	for _, of := range []string{stem, path.Join(name, "index")} {
		for _, ext := range missingExts {
			if t.gone[of+ext] {
				return of + ext
			}
		}
	}
	if t.gone[name] {
		return name
	}
	return ""
}

// isIgnored reports what Git leaves out in one of its endings, as a folder's
// index or as a folder with Go in it: a program may be to make it. A rule for
// all of an ending counts: which of them the import means nobody knows.
func (t *missingTree) isIgnored(name string) bool {
	if t.ignored == nil {
		return false
	}
	hidden, had := t.hides[name]
	if !had {
		hidden = t.ignored.Ignored(name, true) || t.isHidden(name) || t.isHidden(name+"/any.go")
		for _, ext := range missingExts {
			t.step(1)
			hidden = hidden || t.isHidden(name+ext) || t.isHidden(name+"/index"+ext)
		}
		t.hides[name] = hidden
	}
	return hidden
}

// isHidden reports a very file that Git leaves out.
func (t *missingTree) isHidden(file string) bool {
	return t.ignored != nil && t.ignored.Ignored(file, false)
}

// missingOutside reports a file of this name above the folder, up to the top
// of the disk or, when within, of the repository. Nothing is read.
func missingOutside(root string, within bool, names ...string) bool {
	if root == "" {
		return false
	}
	home, _ := os.UserHomeDir()
	is := func(dir, name string) bool { _, err := os.Lstat(filepath.Join(dir, name)); return err == nil }
	for dir := filepath.Clean(root); ; {
		if within && is(dir, ".git") {
			return false
		}
		up := filepath.Dir(dir)
		if up == dir || within && up == home {
			return false
		}
		dir = up
		if slices.ContainsFunc(names, func(name string) bool { return is(dir, name) }) {
			return true
		}
	}
}
