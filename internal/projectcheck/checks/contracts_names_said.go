package checks

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

const contractsMostShown = 120

var (
	contractsPieces = regexp.MustCompile(`[^/.:]+`)
	contractsRuns   = regexp.MustCompile(`[A-Za-z0-9]+`)
	contractsDigits = regexp.MustCompile(`[0-9]+`)
	contractsBundle = regexp.MustCompile(`\.(?:min|bundle)\.`)
)

// contractsShown is a name as a person reads it. It is stored and handed on,
// so a piece that looks more like a key than like a word is left out, and so
// is what goes on for long.
func contractsShown(text string) string {
	if len(text) > 4*contractsMostShown {
		text = text[:4*contractsMostShown] + contractsHole
	}
	text = contractsPieces.ReplaceAllStringFunc(text, func(piece string) string {
		for _, run := range contractsRuns.FindAllString(piece, -1) {
			numbers := len(contractsDigits.FindAllString(run, -1))
			letters := strings.Trim(run, "0123456789") != ""
			switch {
			case numbers == 0: // a word
			case !letters && len(run) > 16, letters && (len(run) >= 20 || len(run) >= 12 && numbers > 2 || len(run) >= 8 && run == strings.ToUpper(run)):
				return contractsHole
			}
		}
		return piece
	})
	return contractsCut(text)
}

// contractsCut leaves out what goes on for long.
func contractsCut(text string) string {
	cut := false
	if len(text) > contractsMostShown {
		at := contractsMostShown
		for at > 0 && text[at]&0xC0 == 0x80 { // not in the middle of a letter
			at--
		}
		text, cut = text[:at], true
	}
	if cut && !strings.HasSuffix(text, contractsHole) {
		text += contractsHole
	}
	return strings.ReplaceAll(text, contractsHole, "…")
}

// contractsShownPath is a path as it was compared: with no server, no query
// and no fragment, which may hold a key and are no part of the contract.
func contractsShownPath(segments []string) string {
	return contractsShown("/" + strings.Join(segments, "/"))
}

// contractsFindings makes the hits of spots findings: those of a file at once,
// each with the files of the constants its name is made of. One word for a
// subject and a file is enough.
func contractsFindings(p *rules.Project, sub string, spots []contractsSpot, hit func(contractsSpot) (rules.Hit, bool)) (out []arch.Finding) {
	type key struct{ file, subject string }
	type one struct {
		hit  rules.Hit
		from []contractsAt
	}
	at := map[key]int{}
	all := map[string][]one{}
	var files []string
	for _, s := range spots {
		p.Checkpoint()
		h, ok := hit(s)
		if !ok {
			continue
		}
		h.Line, h.Symbol = s.Line, s.Symbol
		k := key{s.File, h.Subject}
		if _, had := at[k]; had {
			continue
		}
		if all[s.File] == nil {
			files = append(files, s.File)
		}
		at[k] = len(all[s.File])
		all[s.File] = append(all[s.File], one{h, s.From})
	}
	for _, file := range files {
		hits := make([]rules.Hit, 0, len(all[file]))
		for _, o := range all[file] {
			hits = append(hits, o.hit)
		}
		for _, f := range rules.FindingsOf(sub, file, hits) {
			f.Places = append(f.Places, all[file][at[key{file, f.Subject}]].from...)
			out = append(out, f)
		}
	}
	return out
}

// contractsCouldHold reports a file that could have the other side of a name,
// or the constant it is made of. A bundle has neither: it is made of files
// that are here, or of somebody else's.
func contractsCouldHold(_ arch.Finding, u rules.Unseen) bool {
	return !rules.IsTestFile(u.Path) && contractsMayServe(u.Language) && !contractsBundle.MatchString(path.Base(u.Path))
}

// contractsMayServe reports a language a server or a client can be in.
func contractsMayServe(language string) bool {
	return !slices.Contains([]string{"", "html", "css"}, language)
}

var contractsOneSided = rules.Outcome{State: rules.StateNotApplicable, Why: "there are no two sides that call each other by name"}

// contractsNotIn are those of left that no file in a language that is not
// read here has. Each file is read once.
func contractsNotIn[T any](p *rules.Project, left []T, in func(rules.FileInfo) bool, has func(T, rules.FileInfo, []byte) bool) []T {
	for _, f := range p.Files {
		if len(left) == 0 {
			break
		}
		if p.Checkpoint(); f.Test || contractsStandIn.MatchString(f.Path) || slices.Contains(contractsLangs, f.Language) || !in(f) {
			continue
		}
		if src, ok := p.Read(f.Path); ok {
			left = slices.DeleteFunc(left, func(one T) bool { p.Checkpoint(); return has(one, f, src) })
		}
	}
	return left
}

// contractsLongest is the longest word of a path: what a file is looked
// through for first.
func contractsLongest(segments []string) (word []byte) {
	for _, s := range segments {
		if len(s) > len(word) && s != "{}" && s != "**" {
			word = []byte(s)
		}
	}
	return word
}
