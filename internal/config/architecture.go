package config

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// BoundaryRule says that the code in From must not use the code in To. Both
// are folders by their path from the project's root, with all that is below
// them; they need not be there yet.
type BoundaryRule struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
	Why  string `yaml:"why,omitempty"` // one line for whoever meets the rule
}

var boundariesPath = []string{"architecture", "deny"}

// maxBoundaryWhy is the most characters of a reason.
const maxBoundaryWhy = 200

var driveLetter = regexp.MustCompile(`^[A-Za-z]:`)

// clean gives the rule in the one form it is compared in. The error begins with
// the field it is about.
func (r BoundaryRule) clean() (BoundaryRule, error) {
	var err error
	if r.From, err = cleanBoundaryFolder(r.From); err != nil {
		return r, fmt.Errorf(".from: %w", err)
	}
	if r.To, err = cleanBoundaryFolder(r.To); err != nil {
		return r, fmt.Errorf(".to: %w", err)
	}
	if r.From == r.To {
		return r, fmt.Errorf(".to: it is the same folder as from, %q", r.To)
	}
	r.Why = strings.TrimSpace(r.Why)
	if n := utf8.RuneCountInString(r.Why); n > maxBoundaryWhy {
		return r, fmt.Errorf(".why: %d characters, at most %d fit", n, maxBoundaryWhy)
	}
	if strings.ContainsAny(r.Why, "\n\r\v\f\u0085\u2028\u2029") {
		return r, errors.New(".why: it must be one line")
	}
	return r, nil
}

func cleanBoundaryFolder(p string) (string, error) {
	said := p
	p = strings.ReplaceAll(strings.TrimSpace(p), `\`, "/")
	switch {
	case p == "":
		return "", errors.New("a folder is required")
	case strings.HasPrefix(p, "/") || driveLetter.MatchString(p):
		return "", fmt.Errorf("%q must be a path from the project's root", said)
	case slices.Contains(strings.Split(p, "/"), ".."):
		return "", fmt.Errorf("%q must not have .. in it", said)
	case strings.ContainsAny(p, "*?["):
		return "", fmt.Errorf("%q must be one folder, not a pattern", said)
	case strings.ContainsFunc(p, func(r rune) bool { return !unicode.IsPrint(r) }):
		return "", fmt.Errorf("%q has a character in it that does not print", said)
	}
	if p = path.Clean(p); p == "." {
		return "", fmt.Errorf("%q is the whole project, not a folder of it", said)
	}
	return p, nil
}

func samePair(a, b BoundaryRule) bool { return a.From == b.From && a.To == b.To }

// cleanBoundaries is a list of rules in their one form, and what is wrong with
// it. An entry with a fault is left out.
func cleanBoundaries(list []BoundaryRule) (rules []BoundaryRule, faults []error) {
	for i, r := range list {
		r, err := r.clean()
		if err == nil {
			if slices.ContainsFunc(rules, func(had BoundaryRule) bool { return samePair(had, r) }) {
				err = fmt.Errorf(": %s and %s are in the list already", r.From, r.To)
			}
		}
		if err != nil {
			faults = append(faults, fmt.Errorf("architecture.deny[%d]%w", i, err))
			continue
		}
		rules = append(rules, r)
	}
	return rules, faults
}

// keepBoundaries unites the boundaries of all layers: a list of one takes
// nothing away from another's, as with exec.deny. The project's come first. Of
// a pair in several layers the words are the project's, else the local file's.
func (c *ProjectConfig) keepBoundaries(l configLayers) {
	c.Architecture.Deny, c.addedBoundaries, c.boundaryFaults = nil, nil, nil
	for _, layer := range []struct {
		name     string
		settings map[string]any
		own      bool
	}{{filepath.Base(l.configPath), l.project, true}, {usersFile, l.global, false}, {LocalOverlayName, l.local, false}} {
		v, _ := getPath(layer.settings, boundariesPath)
		if v == nil {
			continue
		}
		var list []BoundaryRule
		data, err := yaml.Marshal(v)
		if err == nil {
			err = yaml.Unmarshal(data, &list)
		}
		rules, faults := cleanBoundaries(list)
		if err != nil {
			faults = []error{fmt.Errorf("architecture.deny: %w", err)}
		}
		for _, f := range faults {
			c.boundaryFaults = append(c.boundaryFaults, fmt.Errorf("%s: %w", layer.name, f))
		}
		for _, r := range rules {
			same := func(had BoundaryRule) bool { return samePair(had, r) }
			if i := slices.IndexFunc(c.Architecture.Deny, same); i >= 0 {
				// The later of the two others has the last word on the reason.
				if j := slices.IndexFunc(c.addedBoundaries, same); j >= 0 {
					c.Architecture.Deny[i], c.addedBoundaries[j] = r, r
				}
				continue
			}
			c.Architecture.Deny = append(c.Architecture.Deny, r)
			if !layer.own {
				c.addedBoundaries = append(c.addedBoundaries, r)
			}
		}
	}
}

// inherited reports a boundary that is another file's and not the project's.
func (c *ProjectConfig) inherited(r BoundaryRule) bool { return slices.Contains(c.addedBoundaries, r) }

// validateArchitecture is what is wrong with the boundaries: in the files, and
// in the list as it was edited since. One the project adds may repeat another
// layer's.
func (c *ProjectConfig) validateArchitecture() []error {
	var own []BoundaryRule
	for _, r := range c.Architecture.Deny {
		if !c.inherited(r) {
			own = append(own, r)
		}
	}
	_, faults := cleanBoundaries(own)
	return append(slices.Clone(c.boundaryFaults), faults...)
}

// ArchitectureDiff is what a change of the config files does to the rules about
// the project's structure.
type ArchitectureDiff struct {
	Layers bool // another order, or other layers
	// Added and Removed are boundaries; one with another reason is in both.
	Added, Removed []BoundaryRule
	// Hidden are folders of boundaries that the check would no longer see, the
	// whole of them or a part: exclude_dirs hides it, or the project would have
	// another root.
	Hidden []string
}

// Empty reports that the same rules apply to the same code.
func (d ArchitectureDiff) Empty() bool {
	return !d.Layers && len(d.Added) == 0 && len(d.Removed) == 0 && len(d.Hidden) == 0
}

// DiffArchitecture compares what applies now in the project at root with what
// would apply after next: the name of a config file, .orchestra.yml or
// .orchestra.local.yml, and its new text, nil for a file that is removed. It
// compares settings, not lines: comments and order are no change. Nothing is
// written.
//
// An error means that it cannot be told. That is so when next cannot be read
// while there are rules that may go with it; without any there is nothing to
// lose and no difference.
func DiffArchitecture(root string, next map[string][]byte) (ArchitectureDiff, error) {
	var d ArchitectureDiff
	config := filepath.Join(root, ".orchestra.yml")
	for name := range next {
		if name != filepath.Base(config) && name != LocalOverlayName {
			return d, fmt.Errorf("%s is not a config file of the project", name)
		}
	}
	layers, err := readLayers(config)
	if err != nil {
		return d, err
	}
	now, err := architectureOf(layers, nil)
	if err != nil {
		return d, err
	}
	after, err := func() (*ProjectConfig, error) {
		if text, changed := next[LocalOverlayName]; changed {
			layers.localData = text
			if layers.local, err = parseLayer(LocalOverlayName, text); err != nil {
				return nil, err
			}
		}
		text, changed := next[filepath.Base(config)]
		if changed && text == nil {
			text = []byte{} // to loadLayers nil is no change
		}
		return architectureOf(layers, text)
	}()
	is := now.Architecture
	if err != nil {
		if len(is.Layers) == 0 && len(is.Deny) == 0 {
			return d, nil
		}
		return d, err
	}

	d.Layers = !slices.Equal(is.Layers, after.Architecture.Layers)
	d.Added = missingFrom(is.Deny, after.Architecture.Deny)
	d.Removed = missingFrom(after.Architecture.Deny, is.Deny)
	moved := after.ProjectRoot != "" && now.ProjectRoot != "" && !sameRootPath(now.ProjectRoot, after.ProjectRoot)
	was, will := newExcluded(now.ExcludeDirs), newExcluded(after.ExcludeDirs)
	at := cmp.Or(now.ProjectRoot, root)
	for _, r := range is.Deny {
		for _, folder := range []string{r.From, r.To} {
			if !slices.Contains(d.Hidden, folder) && (moved || hides(at, folder, was, will)) {
				d.Hidden = append(d.Hidden, folder)
			}
		}
	}
	slices.Sort(d.Hidden)
	return d, nil
}

func architectureOf(layers configLayers, project []byte) (*ProjectConfig, error) {
	layers.unchecked = true // another setting's fault takes no boundary away
	cfg, err := loadLayers(layers.configPath, layers, project, "")
	if err != nil {
		return nil, err
	}
	return cfg, firstFault(cfg.validateArchitecture())
}

func missingFrom(list, of []BoundaryRule) (out []BoundaryRule) {
	for _, r := range of {
		if !slices.Contains(list, r) {
			out = append(out, r)
		}
	}
	return out
}

// excluded is exclude_dirs as the code graph takes it: a name matches at any
// depth, what has a slash in it that place alone, and both may be patterns.
type excluded []string

func newExcluded(list []string) (out excluded) {
	for _, e := range list {
		if e = strings.Trim(filepath.ToSlash(strings.TrimSpace(e)), "/"); e != "" && !strings.HasPrefix(e, "!") {
			out = append(out, e)
		}
	}
	return out
}

// match is of the path alone, not of the folders above it.
func (x excluded) match(rel string) bool {
	return slices.ContainsFunc(x, func(e string) bool {
		subject := path.Base(rel)
		if strings.Contains(e, "/") {
			subject = rel
		}
		ok, _ := path.Match(e, subject)
		return ok || e == subject
	})
}

func (x excluded) hide(rel string) bool {
	for ; rel != "."; rel = path.Dir(rel) {
		if x.match(rel) {
			return true
		}
	}
	return false
}

// hides reports whether will leaves out the folder, or something in it, that
// was does not.
func hides(root, folder string, was, will excluded) bool {
	if was.hide(folder) {
		return false
	}
	if will.hide(folder) {
		return true
	}
	fresh := excluded(slices.DeleteFunc(slices.Clone(will), func(e string) bool { return slices.Contains(was, e) }))
	if len(fresh) == 0 {
		return false
	}
	for _, e := range fresh { // the place may not be there yet
		if strings.HasPrefix(e, folder+"/") && !was.hide(e) {
			return true
		}
	}
	found := false
	_ = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(folder)), func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil // it is not there, or nobody can look into it
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch name := e.Name(); {
		case rel == folder:
			return nil
		case was.match(rel) || e.IsDir() && (name == "node_modules" || name == ".git"): // unseen as it is
			if e.IsDir() {
				return fs.SkipDir
			}
		case fresh.match(rel):
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}
