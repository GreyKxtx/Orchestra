package secreview

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/secretscan"
)

// Everything a stranger named goes on through shown or cleanPath, once it is
// finished: what is hidden in the pieces of a name may stand open in the whole.

const (
	maxShown = 120 // characters of a name that goes on
	maxPath  = 240 // and of a path

	hiddenMark = "‹скрыто:" // what secretscan puts in the place of a secret
	hiddenEnd  = "›"
)

// oneLine is a text without line breaks and signs nobody sees. Those that take
// no room are taken out, and do not hide a key from the scan.
func oneLine(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Cf, r):
			return -1
		case unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp):
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "?")))
}

// shown is a stranger's name as it goes on: on one line, without its secrets
// and not long. The secrets go first: half of one is not known for one.
func shown(name string) string {
	if len(name) > maxNameBytes {
		return fmt.Sprintf("(a name of %d bytes)", len(name))
	}
	name = oneLine(name)
	for range 4 { // what is left after a cut can read as something else
		masked, _ := secretscan.Mask("", name)
		masked = cut(strings.TrimSpace(masked), maxShown)
		if masked == name {
			break
		}
		name = masked
	}
	return name
}

// cut keeps the beginning of a long text, and no half of a mark.
func cut(s string, most int) string {
	runes := []rune(s)
	if len(runes) <= most {
		return s
	}
	s = string(runes[:most-1])
	if i := strings.LastIndex(s, "‹"); i > strings.LastIndex(s, hiddenEnd) {
		s = s[:i]
	}
	return strings.TrimSpace(s) + "…"
}

// cleanPath is a path or a full name as it goes on. A long random name is
// usually no secret there, and a path has to stay recognisable.
func cleanPath(p string) string {
	if len(p) > 4*maxNameBytes {
		return fmt.Sprintf("(a path of %d bytes)", len(p))
	}
	p = oneLine(p)
	for range 4 {
		parts := strings.Split(p, "/")
		for i, s := range parts {
			parts[i] = hide(s, 0, secretscan.Find("", s), func(m secretscan.Match) bool { return m.Known && !m.Example || m.Name != "" })
		}
		next := secretscan.MaskKnown(strings.Join(parts, "/"))
		if runes := []rune(next); len(runes) > maxPath { // the file is at the end
			next = string(runes[len(runes)-maxPath+1:])
			if i := strings.Index(next, hiddenEnd); i >= 0 && i < strings.Index(next+"‹", "‹") {
				next = next[i+len(hiddenEnd):]
			}
			next = "…" + strings.TrimPrefix(next, "…")
		}
		if next == p {
			break
		}
		p = next
	}
	return p
}

// hide puts marks over the matches in a text that begins at from in the text
// they were found in.
func hide(text string, from int, found []secretscan.Match, which func(secretscan.Match) bool) string {
	var b strings.Builder
	last := 0
	i, _ := slices.BinarySearchFunc(found, from, func(m secretscan.Match, at int) int { return m.To - at })
	for ; i < len(found) && found[i].From < from+len(text); i++ {
		m := found[i]
		begin, end := max(m.From-from, last), min(m.To-from, len(text))
		if begin >= end || !which(m) {
			continue
		}
		b.WriteString(text[last:begin] + hiddenMark + m.Kind + hiddenEnd)
		last = end
	}
	if last == 0 {
		return text
	}
	return b.String() + text[last:]
}

// isSecret is what Mask hides.
func isSecret(m secretscan.Match) bool { return m.Known || !m.Example }

// open is a part of a name as it may be shown: without what the file it stands
// in says is a secret. A password is known by the constant it is given to, and
// in a name put together of constants nothing says it any more.
func (p writtenPart) open() string {
	if p.src == nil {
		return p.text
	}
	if !p.src.scanned {
		p.src.scanned, p.src.secrets = true, secretscan.Find(p.src.Path, p.src.Text)
	}
	raw := p.src.Text[p.from:p.to]
	hidden := hide(raw, p.from, p.src.secrets, isSecret)
	switch {
	case hidden == raw:
		return p.text
	case raw != p.text: // written with escapes: the places are not the same
		return hiddenMark + "named" + hiddenEnd
	}
	return hidden
}

// path is a file's name as it goes on. No two files have the same.
func (x *index) path(file string) string {
	if p, ok := x.paths[file]; ok {
		return p
	}
	return cleanPath(file)
}

// namePaths gives every file the name it goes on by.
func (x *index) namePaths() error {
	x.paths, x.fileOf = map[string]string{}, map[string]string{}
	var changed []string
	for _, f := range x.facts.Files {
		if err := x.step(); err != nil {
			return err
		}
		if cleanPath(f.Path) == f.Path {
			x.paths[f.Path], x.fileOf[f.Path] = f.Path, f.Path
		} else {
			changed = append(changed, f.Path)
		}
	}
	slices.Sort(changed)
	times := map[string]int{}
	for _, file := range slices.Compact(changed) {
		clean := cleanPath(file)
		p := clean
		for x.fileOf[p] != "" {
			if err := x.step(); err != nil {
				return err
			}
			times[clean]++
			p = fmt.Sprintf("%s#%d", clean, times[clean]+1)
		}
		x.paths[file], x.fileOf[p] = p, file
	}
	return nil
}

// File is the file of the project that Packet and Entry.ID name so, "" for
// none: a secret in a path is hidden there, and a line break taken out.
func (inv *Inventory) File(shown string) string {
	if inv.index == nil {
		return ""
	}
	return inv.index.fileOf[shown]
}

// fullName is a function's full name as it goes on. In a script it begins with
// the file.
func (x *index) fullName(fqn string) string {
	if file, name, ok := strings.Cut(fqn, "::"); ok {
		return x.path(file) + "::" + shown(name)
	}
	return cleanPath(fqn)
}

func isUpper(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(r)
}
