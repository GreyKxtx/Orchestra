package depfiles

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// License is what a library that lies in the project says of its license.
//
//	Unknown != ""            there is something, and it was not understood
//	Unknown == "", ID == ""  its folder was looked through: no field, no file
//	Unknown == "", ID != ""  ID is it
type License struct {
	Dep string
	// ID is an SPDX expression ("MIT OR GPL-3.0"), "UNLICENSED" for a library
	// that says it is nobody's to use, or the licenses whose texts stand side
	// by side ("Apache-2.0, MIT").
	ID   string
	File string // where it is said, from the project's root
	// Copyleft is the GPL, the AGPL or the SSPL with no other to choose and no
	// exception for linking: a program with the library in it has to be opened.
	// Others that ask for something (LGPL, MPL, OSL) are told by ID alone.
	Copyleft bool
	Unknown  string // why the license is not known, "" when it is or there is none
}

const (
	mostText     = 64 << 10 // of a license
	mostPackage  = 1 << 20  // of a library's package.json
	mostModules  = 16 << 20 // of vendor/modules.txt
	mostEntries  = 5000     // of a library's folder
	mostNameSize = 300
	mostTexts    = 20 // license files of one library
)

// mostRead is what is read for all libraries together, in bytes.
var mostRead int64 = 256 << 20

// lookFor is how long all of it may take.
var lookFor = 30 * time.Second

// Licenses looks at the libraries that lie in the project, in vendor and
// node_modules next to the file that asks for them or above it. A library that
// is not there, or that cannot be looked at, is in unseen with the reason in
// Unseen: nothing is known of its license. Tools are left out, since their
// libraries are listed on their own. Both lists are by name.
func Licenses(ctx context.Context, root string, deps []Dep) (found []License, unseen []Dep, err error) {
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, nil, errors.New("the project's folder has no path")
	}
	within, cancel := context.WithTimeout(ctx, lookFor)
	defer cancel()
	l := looker{ctx: within, root: root, parents: map[string]parent{}, vendored: map[string]modules{}, left: mostRead}
	type key struct{ dir, name, version, kind string }
	seen := map[key]bool{}
	folders := map[[2]string]bool{}
	for _, d := range deps {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if d.Scope == "tool" {
			continue
		}
		file := path.Clean(filepath.ToSlash(d.File))
		k := key{path.Dir(file), d.Name, d.Version, path.Base(file)}
		if seen[k] {
			continue
		}
		seen[k] = true
		license, folder, why := License{}, "", l.over()
		if why == "" {
			license, folder, why = l.look(file, d)
		}
		if over := l.over(); over != "" { // it may have been cut short
			license, folder, why = License{}, "", over
		}
		if why != "" {
			d.Unseen = why
			unseen = append(unseen, d)
			continue
		}
		if at := [2]string{d.Name, folder}; !folders[at] {
			folders[at] = true
			license.Dep = d.Name
			found = append(found, license)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	slices.SortStableFunc(found, func(a, b License) int {
		return cmp.Or(strings.Compare(a.Dep, b.Dep), strings.Compare(a.File, b.File))
	})
	slices.SortStableFunc(unseen, func(a, b Dep) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.File, b.File))
	})
	return found, unseen, nil
}

type looker struct {
	ctx      context.Context // of the one call it is made for
	root     string
	parents  map[string]parent  // the folders libraries lie in
	vendored map[string]modules // by the folder of vendor
	left     int64              // bytes that may still be read
}

const (
	outside    = "it leads outside the project"
	unreadable = "it could not be read"
)

type parent struct {
	there bool
	why   string
}

// parent is folder for one that is asked for by many libraries.
func (l *looker) parent(rel string) (there bool, why string) {
	p, ok := l.parents[rel]
	if !ok {
		p.there, p.why = l.folder(rel)
		l.parents[rel] = p
	}
	return p.there, p.why
}

// over says why no more is read.
func (l *looker) over() string {
	switch {
	case l.left <= 0:
		return "there is too much to read in the libraries"
	case l.ctx.Err() != nil:
		return "there was no time to look at it"
	}
	return ""
}

// look finds the library of one line. Either folder or unseen is set.
func (l *looker) look(file string, d Dep) (license License, folder, unseen string) {
	if !fs.ValidPath(file) {
		return License{}, "", "the file that asks for it is not in the project"
	}
	if !plainName(d.Name) {
		return License{}, "", "its name is not one of a library"
	}
	from := path.Dir(file)
	switch path.Base(file) {
	case "go.mod":
		if local, ok := localFolder(d.Version); ok {
			folder = path.Join(from, local)
			if strings.HasPrefix(local, "/") || !fs.ValidPath(folder) {
				return License{}, "", "it is replaced by a folder outside the project"
			}
			return l.own(folder)
		}
		return l.vendor(from, d.Name)
	case "package.json":
		for dir := from; ; dir = path.Dir(dir) {
			modules := path.Join(dir, "node_modules")
			there, why := l.parent(modules)
			if there {
				folder = path.Join(modules, d.Name)
				there, why = l.folder(folder)
			}
			if why != "" {
				return License{}, "", why
			}
			if there {
				return l.npm(folder, slices.ContainsFunc([]string{"workspace:", "file:", "link:", "portal:"}, func(p string) bool {
					return strings.HasPrefix(d.Version, p)
				}))
			}
			if dir == "." {
				return License{}, "", "it is not in node_modules"
			}
		}
	}
	return License{}, "", "libraries of this kind are not looked for"
}

// plainName keeps a name from leading anywhere but to its own folder.
func plainName(name string) bool {
	if !fs.ValidPath(name) || name == "." || len(name) > mostNameSize {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool { return r <= ' ' || r == '\\' || r == ':' || r == 0x7f })
}

// localFolder is the folder that stands in for a library, with "/" first when
// it is not told from the go.mod.
func localFolder(version string) (string, bool) {
	slashed := strings.ReplaceAll(version, `\`, "/")
	switch {
	case slashed == "." || slashed == ".." || strings.HasPrefix(slashed, "./") || strings.HasPrefix(slashed, "../"):
		return slashed, true
	case strings.HasPrefix(slashed, "/") || len(slashed) > 1 && slashed[1] == ':':
		return "/", true
	}
	return "", false
}

// own is a folder of the project itself. What it does not say is not missing.
func (l *looker) own(folder string) (License, string, string) {
	there, why := l.folder(folder)
	if why == "" && !there {
		why = "the folder that replaces it is not there"
	}
	if why != "" {
		return License{}, "", why
	}
	return ownWords(l.texts(folder)), folder, ""
}

func ownWords(license License) License {
	if license.ID == "" && license.Unknown == "" {
		license.Unknown = "it is a folder of the project, which says nothing of a license"
	}
	return license
}

// vendor looks where "go mod vendor" puts a module. That copies only the
// packages that are used, and says in modules.txt which: a folder may be there
// for another module inside of it alone.
func (l *looker) vendor(from, name string) (License, string, string) {
	for dir := from; ; dir = path.Dir(dir) {
		vendor := path.Join(dir, "vendor")
		there, why := l.parent(vendor)
		if why != "" {
			return License{}, "", "of vendor: " + why
		}
		if there {
			listed := l.modules(vendor)
			folder := path.Join(vendor, name)
			if there, why = l.folder(folder); why != "" {
				return License{}, "", why
			}
			if there && (listed.why != "" || listed.used[name]) {
				license := l.texts(folder)
				if listed.why != "" && license.ID == "" && license.Unknown == "" {
					return License{}, "", listed.why
				}
				if license.ID == "" && license.Unknown == "" {
					// go copies LICENSE, but not LICENCE or License.md.
					license.Unknown = "it has no license file in vendor, where go copies only those of some names"
				}
				return license, folder, ""
			}
		}
		if dir == "." {
			return License{}, "", "it is not in vendor; the store of Go modules lies outside the project"
		}
	}
}

// modules are those that have a package in vendor.
type modules struct {
	used map[string]bool
	why  string // they are not known
}

func (l *looker) modules(vendor string) modules {
	if m, ok := l.vendored[vendor]; ok {
		return m
	}
	m := modules{used: map[string]bool{}}
	data, why := l.file(path.Join(vendor, "modules.txt"), mostModules)
	if why != "" {
		m.why = "vendor/modules.txt does not say whether it is all there"
	}
	lines, module := bufio.NewScanner(bytes.NewReader(data)), ""
	lines.Buffer(nil, mostModules+1)
	for lines.Scan() {
		f := strings.Fields(lines.Text())
		switch {
		case len(f) == 0 || f[0] == "##":
		case f[0] == "#":
			if module = ""; len(f) > 1 {
				module = f[1]
			}
		case module != "":
			m.used[module] = true
		}
	}
	l.vendored[vendor] = m
	return m
}

func (l *looker) npm(folder string, own bool) (License, string, string) {
	file := path.Join(folder, "package.json")
	data, why := l.file(file, mostPackage)
	var said map[string]json.RawMessage
	if why == "" && (json.Unmarshal(bytes.TrimPrefix(data, bom), &said) != nil || said == nil) {
		why = "it is not JSON"
	}
	if why != "" {
		return License{}, "", "of its package.json: " + why
	}
	field, understood := licenseField(said)
	text := License{}
	switch {
	case !understood:
		text = License{File: file, Unknown: "the field license is no text"}
	case field == "":
		text = l.texts(folder)
	case strings.HasPrefix(strings.ToUpper(field), "SEE LICENSE IN "):
		name := path.Clean(strings.TrimSpace(field[len("SEE LICENSE IN "):]))
		text = License{File: file, Unknown: "it names a file that is not in its folder"}
		if plainName(name) {
			if data, why := l.file(path.Join(folder, name), mostText); why == "" {
				text = read(path.Join(folder, name), data)
			}
		}
	default:
		text = License{File: file}
		if text.ID, text.Copyleft, text.Unknown = expression(field); text.Unknown != "" {
			// Its text may be plainer than its name.
			if t := l.texts(folder); t.ID != "" {
				text = t
			}
		}
	}
	if own {
		text = ownWords(text)
	}
	return text, folder, ""
}

// licenseField is the license by package.json, also as it was written once:
// an object, or a list of them to choose from.
func licenseField(said map[string]json.RawMessage) (field string, understood bool) {
	one := func(raw json.RawMessage) (string, bool) {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return strings.TrimSpace(s), true
		}
		var o map[string]json.RawMessage
		if json.Unmarshal(raw, &o) == nil && json.Unmarshal(o["type"], &s) == nil {
			return strings.TrimSpace(s), true
		}
		return "", false
	}
	if raw, ok := said["license"]; ok {
		if field, ok := one(raw); !ok || field != "" {
			return field, ok
		}
	}
	raw, ok := said["licenses"]
	if !ok {
		return "", true
	}
	var many []json.RawMessage
	if json.Unmarshal(raw, &many) != nil {
		return one(raw)
	}
	var fields []string
	for _, m := range many {
		f, ok := one(m)
		if !ok {
			return "", false
		}
		fields = append(fields, f)
	}
	return strings.Join(fields, " OR "), true
}

// texts reads the license files of a folder.
func (l *looker) texts(folder string) License {
	abs, why := l.inside(folder)
	if why != "" {
		return License{File: folder, Unknown: why}
	}
	dir, err := os.Open(abs)
	if err != nil {
		return License{File: folder, Unknown: unreadable}
	}
	defer func() { _ = dir.Close() }()
	entries, err := dir.ReadDir(mostEntries + 1)
	if err != nil && err != io.EOF || len(entries) > mostEntries {
		return License{File: folder, Unknown: "its folder could not be listed whole"}
	}
	l.left -= int64(len(entries)) * 100
	var files []string
	unread := ""
	for _, e := range entries {
		if isLicenseFile(e.Name()) {
			files = append(files, e.Name())
		} else if aboutLicense.MatchString(e.Name()) && (unread == "" || e.Name() < unread) {
			unread = e.Name()
		}
	}
	if len(files) == 0 && unread != "" {
		return License{File: path.Join(folder, unread), Unknown: "by its name it may be a license, and it is not read"}
	}
	if len(files) > mostTexts {
		return License{File: folder, Unknown: "it has too many license files"}
	}
	slices.Sort(files)
	var all []License
	for _, name := range files {
		if l.ctx.Err() != nil {
			return License{File: folder, Unknown: unreadable}
		}
		file := path.Join(folder, name)
		data, why := l.file(file, mostText)
		if why != "" {
			return License{File: file, Unknown: why}
		}
		license := read(file, data)
		if license.Unknown != "" {
			return license
		}
		all = append(all, license)
	}
	return together(all)
}

// together is what several files of one library say. How they belong
// together is not said: that matters only when one of them is copyleft.
func together(all []License) License {
	if len(all) == 0 {
		return License{}
	}
	ids := map[string]License{}
	for _, l := range all {
		if _, ok := ids[l.ID]; !ok {
			ids[l.ID] = l
		}
	}
	// The LGPL is written as an addition to the GPL, whose text comes with it.
	if lesser, ok := ids["LGPL-3.0"]; ok && len(ids) == 2 && ids["GPL-3.0"].ID != "" {
		return lesser
	}
	names, copyleft := make([]string, 0, len(ids)), false
	for id, l := range ids {
		names = append(names, id)
		copyleft = copyleft || l.Copyleft
	}
	slices.Sort(names)
	one := License{File: all[0].File, ID: strings.Join(names, ", "), Copyleft: copyleft}
	if copyleft && len(names) > 1 {
		return License{File: one.File, Unknown: strings.Join(names, " and ") + " stand side by side, and how they go together is not read"}
	}
	return one
}

var (
	aboutLicense = regexp.MustCompile(`(?i)licen[cs]|copying`)
	licenseName  = regexp.MustCompile(`(?i)^copying|(?:^|[-_. ])(?:un)?licen[cs]e`)
	ofOthers     = regexp.MustCompile(`(?i)(?:3rd|third)[-_. ]?part(?:y|ies)`)
)

// isLicenseFile reports a text of a license by its name, but not a program
// about them nor the licenses of others.
func isLicenseFile(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".go", ".js", ".mjs", ".cjs", ".ts", ".jsx", ".tsx", ".map", ".json", ".py", ".css", ".png", ".svg":
		return false
	}
	return licenseName.MatchString(name) && !ofOthers.MatchString(name)
}

func read(file string, data []byte) License {
	license := recognise(data)
	license.File = file
	return license
}

// folder says whether a folder is there; why, that it cannot be told.
func (l *looker) folder(rel string) (there bool, why string) {
	abs, why := l.inside(rel)
	if why != "" {
		return false, why
	}
	info, err := os.Stat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(abs); err == nil {
			return false, "it is a link that leads nowhere"
		}
		return false, ""
	}
	if err != nil || !info.IsDir() {
		return false, unreadable
	}
	return true, ""
}

func (l *looker) inside(rel string) (abs, why string) {
	abs, _, err := fsutil.ResolveInWorkspace(l.root, filepath.Join(l.root, filepath.FromSlash(rel)))
	if errors.Is(err, fsutil.ErrOutsideWorkspace) {
		return "", outside
	}
	if err != nil {
		return "", unreadable
	}
	return abs, ""
}

// file reads a file of the project up to a size.
func (l *looker) file(rel string, most int64) (data []byte, why string) {
	if l.left <= 0 {
		return nil, unreadable
	}
	abs, why := l.inside(rel)
	if why != "" {
		return nil, why
	}
	// To open what is no file may wait for somebody to write to it.
	info, err := os.Stat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "it is not there"
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, unreadable
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, unreadable
	}
	defer func() { _ = f.Close() }()
	data, err = io.ReadAll(io.LimitReader(f, most+1))
	l.left -= int64(len(data))
	switch {
	case err != nil:
		return nil, unreadable
	case int64(len(data)) > most:
		return nil, "it is too large"
	}
	return data, ""
}
