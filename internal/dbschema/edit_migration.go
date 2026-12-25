package dbschema

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// newStep is one more migration of a folder; the way there is the first file.
type newStep struct {
	files      []FileChange
	back       bool // it has a way back
	outOfOrder bool // by its name alone it comes before the last one
}

// The marks of the tools that keep both ways in one file.
var marks = map[string][2]string{
	ToolGoose:      {"-- +goose Up", "-- +goose Down"},
	ToolSQLMigrate: {"-- +migrate Up", "-- +migrate Down"},
	ToolDbmate:     {"-- migrate:up", "-- migrate:down"},
}

// last gives the newest step of a way that has a number, nil when there is none.
func (f *migrationFolder) last(is func(m *migrationFile) bool) (last *migrationFile) {
	for i := range f.files {
		m := &f.files[i]
		if m.way == wayAgain || !is(m) {
			continue
		}
		if last == nil || compareNumbers(m.number, last.number) > 0 {
			last = m
		}
	}
	return last
}

// example is a step that has a file for the way back, and that file: how they
// are named is how the new ones are. on is nil when there is none.
func (f *migrationFolder) example() (on, back *migrationFile) {
	steps := map[string]*migrationFile{}
	for i := range f.files {
		if m := &f.files[i]; m.way == wayUp {
			steps[m.key()] = m
		}
	}
	back = f.last(func(m *migrationFile) bool { return m.way == wayDown && steps[m.key()] != nil })
	if back == nil {
		return nil, nil
	}
	return steps[back.key()], back
}

// keepsWayBack reports whether a new step has a way back: always where the tool
// knows one, and else where the steps before it have.
func (f *migrationFolder) keepsWayBack() bool {
	if _, ok := marks[f.tool]; ok {
		return true
	}
	if _, back := f.example(); back != nil {
		return true
	}
	up := f.last(func(m *migrationFile) bool { return m.way == wayUp })
	return up != nil && f.tool == ToolMigrate && wayOn.MatchString(stemOf(up.path))
}

func stemOf(file string) string { return strings.TrimSuffix(path.Base(file), path.Ext(file)) }

// next is the step after all there are, named and laid out as its neighbours.
// up and down are statements, in the order of the edits. ok is false when the
// names here are of a form that is not known.
func (f *migrationFolder) next(slug string, now time.Time, up, down []string) (step *newStep, ok bool) {
	like := f.last(func(m *migrationFile) bool { return m.way == wayUp })
	newest := f.last(func(m *migrationFile) bool { return true })
	if like == nil || newest == nil {
		return nil, false
	}
	after := &newest.stepName
	if f.beside != nil && compareNumbers(f.beside.number, after.number) > 0 {
		after = f.beside
	}
	version := nextVersion(after.version, now)
	name, ok := like.rename(version, slug, f.saysUp())
	if !ok {
		return nil, false
	}
	eol := "\n"
	if strings.Contains(like.sql, "\r\n") {
		eol = "\r\n"
	}
	text := func(lines ...string) string { return strings.Join(lines, eol) + eol }
	begin, end := like.transaction()
	wrap := func(statements []string) []string {
		if begin == "" {
			return statements
		}
		return slices.Concat([]string{begin}, statements, []string{end})
	}
	step = &newStep{outOfOrder: name < like.path, back: f.keepsWayBack()}
	there, back := wrap(up), wrap(reversed(down))
	if mark, ok := marks[f.tool]; ok {
		lines := slices.Concat([]string{mark[0]}, there, []string{"", mark[1]}, back)
		step.files = []FileChange{{Path: name, After: text(lines...), New: true}}
		return step, true
	}
	step.files = []FileChange{{Path: name, After: text(there...), New: true}}
	if !step.back {
		return step, true
	}
	backName := ""
	if on, down := f.example(); down != nil {
		if backName, ok = down.rename(version, slug, false); !ok {
			return nil, false
		}
		// The newest step may lie in another folder than the one of the example.
		if folderOf(on.path) == folderOf(down.path) && on.folder == like.folder && !on.inFolder() {
			backName = path.Join(folderOf(name), path.Base(backName))
		}
	} else {
		stem := stemOf(name)
		backName = path.Join(folderOf(name), wayOn.ReplaceAllString(stem, ".down")+path.Ext(name))
	}
	step.files = append(step.files, FileChange{Path: backName, After: text(back...), New: true})
	return step, true
}

// newestBeside gives the newest step of the folders whose steps are of one row
// with those of this one of Flyway, also of those that make no schema: they may
// have rows, or steps in Java.
func (p *project) newestBeside(f *migrationFolder) (newest *stepName) {
	look := func(file string) {
		if s, ok := readStepName(file); ok && s.tool == ToolFlyway && s.way != wayAgain && f.countsWith(s.folder) &&
			(newest == nil || compareNumbers(s.number, newest.number) > 0) {
			newest = &s
		}
	}
	for _, file := range p.sql {
		look(file.path)
	}
	for _, file := range p.all {
		if ext := path.Ext(file); otherLanguages[ext] {
			look(path.Join(codeTree.ReplaceAllString(folderOf(file), "${1}resources${2}"), stemOf(file)+".sql"))
		}
	}
	return newest
}

// countsWith reports whether the steps of another folder of Flyway are of one
// row with those of this one. It goes through all the folders below the ones it
// is given: 2023 beside 2024, common beside pg, one in the other.
func (f *migrationFolder) countsWith(id string) bool {
	if f.id == id {
		return false
	}
	if folderOf(f.id) == folderOf(id) || f.id == "." || id == "." {
		return true
	}
	// What both lie in is one of the two, or is named as a folder it is given.
	a, b := strings.Split(f.id, "/"), strings.Split(id, "/")
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n == len(a) || n == len(b) || slices.ContainsFunc(a[:n], func(name string) bool { return flywayFolder[strings.ToLower(name)] })
}

var flywayFolder = map[string]bool{"migration": true, "migrations": true, "flyway": true}

// endsUp is what a name may end with to say that it is the way there.
var endsUp = regexp.MustCompile(`(?i)[-_ ]up$`)

// saysUp reports whether "_up" at the end of a name says which way it goes: a
// step has its pair with "_down", or all of them end so. 003_wake_up.sql alone
// does not.
func (f *migrationFolder) saysUp() bool {
	ups, all := map[string]bool{}, true
	for i := range f.files {
		if m := &f.files[i]; m.way == wayUp {
			stem := stemOf(m.path)
			ups[strings.ToLower(endsUp.ReplaceAllString(stem, ""))] = endsUp.MatchString(stem)
			all = all && endsUp.MatchString(stem)
		}
	}
	return all && len(ups) > 1 || slices.ContainsFunc(f.files, func(m migrationFile) bool {
		return m.way == wayDown && ups[strings.ToLower(wayBack.ReplaceAllString(stemOf(m.path), ""))]
	})
}

// inFolder reports whether the step is a folder of its own: 0001_x/up.sql.
func (m *migrationFile) inFolder() bool {
	switch strings.ToLower(stemOf(m.path)) {
	case "migration", "up", "down":
		return true
	}
	return false
}

// rename is the path of the file with another number and another name in it; up
// says that "_up" at its end is no part of the name.
func (m *migrationFile) rename(version, slug string, up bool) (string, bool) {
	folder, base := folderOf(m.path), path.Base(m.path)
	holder, ending := stemOf(m.path), path.Ext(base)
	if m.inFolder() {
		holder, ending = path.Base(folder), "/"+base
		folder = folderOf(folder)
	}
	letter := ""
	if m.tool == ToolFlyway && !m.inFolder() {
		letter, holder = holder[:1], holder[1:]
	}
	rest, ok := strings.CutPrefix(holder, m.version)
	if !ok || m.version == "" {
		return "", false
	}
	if letter == "" && !m.inFolder() {
		// What says which way it goes stays.
		way := wayOn.FindString(rest)
		if up && way == "" {
			way = endsUp.FindString(rest)
		}
		if m.way == wayDown {
			way = wayBack.FindString(rest)
		}
		rest, ending = strings.TrimSuffix(rest, way), way+ending
	}
	name := strings.TrimLeft(rest, "-_. ")
	if sign := rest[:len(rest)-len(name)]; name != "" {
		if strings.Contains(name, "-") && !strings.Contains(name, "_") {
			slug = strings.ReplaceAll(slug, "_", "-")
		}
		rest = sign + slug
	}
	return path.Join(folder, letter+version+rest+ending), true
}

var (
	opens  = wordSet("BEGIN START TRANSACTION WORK IMMEDIATE DEFERRED EXCLUSIVE")
	closes = wordSet("COMMIT END TRANSACTION WORK")
)

// transaction gives the statements that open and close one around the step, in
// its own words.
func (m *migrationFile) transaction() (begin, end string) {
	if len(m.up) != 1 {
		return "", ""
	}
	toks, _ := lex(blankMark(m.sql[m.up[0][0]:m.up[0][1]]))
	var first, last []token
	for _, stmt := range split(toks) {
		if stmt = code("", stmt); len(stmt) > 0 {
			if first == nil {
				first = stmt
			}
			last = stmt
		}
	}
	c := &cursor{toks: first}
	if !c.see("BEGIN") && !c.see("START", "TRANSACTION") || len(last) > 2 || !last[0].is("COMMIT") && !last[0].is("END") {
		return "", ""
	}
	// What else is said of it, as its level, is about that step.
	first = first[:cmp.Or(max(slices.IndexFunc(first, func(t token) bool { return !t.in(opens) }), 0), len(first))]
	if slices.ContainsFunc(last, func(t token) bool { return !t.in(closes) }) {
		return "", ""
	}
	return textOf(first) + ";", textOf(last) + ";"
}

func reversed(list []string) []string {
	out := slices.Clone(list)
	slices.Reverse(out)
	return out
}

var digitRuns = regexp.MustCompile(`[0-9]+`)

// timeForms is the numbers that are times, by how many digits they have.
var timeForms = []struct {
	layout string
	unit   time.Duration
}{
	{"20060102150405", time.Second}, {"200601021504", time.Minute}, {"2006010215", time.Hour}, {"20060102", 24 * time.Hour},
}

// nextVersion is a number that comes after the last one and is written as it
// is: a time where that is one, and else one more in the same width.
func nextVersion(last string, now time.Time) string {
	now = now.UTC()
	digits := strings.Join(digitRuns.FindAllString(last, -1), "")
	if m := dated.FindStringSubmatch(last); digits == last || m != nil && m[7] == "" {
		for _, form := range timeForms {
			if len(digits) != len(form.layout) || digits[:2] != "19" && digits[:2] != "20" {
				continue
			}
			was, err := time.Parse(form.layout, digits)
			if err != nil {
				break
			}
			next := now.Format(form.layout)
			if next <= digits {
				next = was.Add(form.unit).Format(form.layout)
			}
			return digitRuns.ReplaceAllStringFunc(last, func(run string) string {
				run, next = next[:len(run)], next[len(run):]
				return run
			})
		}
	}
	if digits == last && last[0] != '0' {
		// Seconds or milliseconds since 1970; nobody counts that far.
		next := ""
		switch len(last) {
		case 10:
			next = strconv.FormatInt(now.Unix(), 10)
		case 13:
			next = strconv.FormatInt(now.UnixMilli(), 10)
		}
		if len(next) == len(last) && next > last {
			return next
		}
	}
	runs := digitRuns.FindAllStringIndex(last, -1)
	if len(runs) == 0 {
		return last
	}
	at := runs[len(runs)-1]
	return last[:at[0]] + oneMore(last[at[0]:at[1]]) + last[at[1]:]
}

// oneMore adds one to a number of any length and keeps the noughts before it.
func oneMore(digits string) string {
	out := []byte(digits)
	for i := len(out) - 1; i >= 0; i-- {
		if out[i] != '9' {
			out[i]++
			return string(out)
		}
		out[i] = '0'
	}
	return "1" + string(out)
}

// maxSlug is how long what a file is called after its number may be.
const maxSlug = 60

var notInSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slug is a name for the edits: letters, digits and "_".
func (e *editor) slug(edits []Edit) string {
	first := &edits[0]
	words, of := "change_schema", "change"
	switch {
	case len(edits) > 1:
		if !slices.ContainsFunc(edits, func(o Edit) bool { return !e.same(o.Table, first.Table) }) {
			words = "change_" + first.Table
		}
	case first.Kind == EditAddColumn:
		words, of = "add_"+first.Table+"_"+first.Column, "column"
	case first.Kind == EditRenameColumn:
		words, of = "rename_"+first.Table+"_"+first.Column+"_to_"+first.To, "column"
	case first.Kind == EditDropIndex:
		words, of = "drop_"+first.Index, "index"
	}
	words = strings.Trim(notInSlug.ReplaceAllString(strings.ToLower(words), "_"), "_")
	if len(words) > maxSlug {
		words = strings.TrimRight(words[:maxSlug], "_")
	}
	// A name that ends with "rollback" is one of a way back.
	if wayBack.MatchString(words) {
		words += "_" + of
	}
	return words
}
