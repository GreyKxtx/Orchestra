package rules

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
)

// formula is the version of how marks are made of results. Raise it when the
// same results give another mark.
const formula = 2

// limits are how long things may take. The parsing of files is counted apart
// from the checks. A check is not stopped from outside: File.Checkpoint, and
// so Walk and Inspect, leave it, Project.Checkpoint once all files were shown,
// and a Project check is told by its context.
type limits struct {
	check    time.Duration // one check, or condition, in all: over it, it has not run
	file     time.Duration // one check with one file: over it, the file was not looked at
	parse    time.Duration // one file
	parseAll time.Duration // all files: over it, no more are parsed
}

var usual = limits{check: time.Minute, file: 5 * time.Second, parse: 5 * time.Second, parseAll: 3 * time.Minute}

// Result is one line of the catalogue filled in for a project.
type Result struct {
	Sub     Sub
	Outcome Outcome
	Rev     int // of the check; 0 when there is none
}

// Run fills in the catalogue: every line but those that are not about this
// project, in the order of the catalogue. A check that fails is its line's
// state and nobody else's trouble; the only error is that of ctx. The graph
// is not asked and need not be held.
func Run(ctx context.Context, p *Project) ([]Result, error) {
	return shownAll(global.run(ctx, p, usual))
}

// RunOnly runs the given checks and no others, also those that are off, and
// asks no condition whether they are about the project. It is for the trials
// and the examples of the checks.
func RunOnly(ctx context.Context, p *Project, checks ...Check) ([]Result, error) {
	return shownAll(runOnly(ctx, p, usual, checks))
}

func runOnly(ctx context.Context, p *Project, most limits, checks []Check) ([]Result, error) {
	jobs := make([]*job, 0, len(checks))
	for _, c := range checks {
		jobs = append(jobs, checkJob(c, p))
	}
	if err := look(ctx, p, jobs, most); err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(checks))
	for i, c := range checks {
		o := judge(ctx, p, c, jobs[i], most.check)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out = append(out, Result{Sub: subs[c.Sub], Outcome: o, Rev: c.Rev})
	}
	tellLeans(out, jobs)
	return out, nil
}

// FileFindings runs the checks that need no more than one file on src, as if
// it were the file at path. ran are the lines that got through, with the
// revisions of their checks: a check that failed, does not read the language
// or could not parse all of the file, or was stopped by ctx or its time, says
// nothing of what is there. Neither does one that leaned on such a check, see
// File.LeavesTo. Whether a line is about the project at all is not
// asked: one file does not tell.
func FileFindings(ctx context.Context, path, language string, src []byte) (findings []arch.Finding, ran map[string]int) {
	findings, ran = global.fileFindings(ctx, path, language, src, usual)
	return shownFindings(findings), ran
}

// Version names the checks and the formula a mark was made with: marks of
// different versions are not to be compared. Checks that are off are no part
// of it.
func Version(checks []Check) string {
	var on []string
	for _, c := range checks {
		if c.On {
			on = append(on, fmt.Sprintf("%s %d", c.Sub, c.Rev))
		}
	}
	slices.Sort(on)
	sum := sha256.Sum256([]byte(strings.Join(on, "\n")))
	return fmt.Sprintf("%d-%s", formula, hex.EncodeToString(sum[:3]))
}

// job is a check, or a condition, on its way through the files.
type job struct {
	langs     []string
	generated bool
	file      func(*File) []Hit // of a File check
	collect   func(*File) any   // of a Join or a condition

	sub         string // whose its findings are, "" of a condition
	unsupported string // why it is not called at all
	partial     string // which languages it does not see
	hidden      bool   // a Project check: there is code for it, and none it can see
	whole       bool   // a Project check, or a condition like one: it is shown no file, and told of all those nobody can see

	findings []arch.Finding
	got      []Got
	leans    map[string][]string // by the lines whose checks it leans on, see File.LeavesTo: the files
	spent    time.Duration
	failed   string // why it is not called any more
	late     bool   // that is its time
	seen     int
	unseen   []Unseen // see Outcome.Unseen
	// Those of unseen a person is told of, and that cut the category. Broken
	// fixtures and large data are not worth a word, nor to a Project check
	// what is not in its languages.
	told    []Unseen
	skipped int // files that are there to read and not to look at
}

// Why a file is unseen.
const (
	whyUnread  = "it could not be read"
	whyBroken  = "it could not be parsed"
	whyFaulty  = "it could not be parsed in full: a syntax error, or newer than the parser knows"
	whySlow    = "it took too long"
	whyLarge   = "it is too large"
	whyWide    = "it is not plain text"
	whyLeftOut = "the graph did not take it in, most often for being over 512 KiB"
	whyUnclear = "the check could make nothing of it"
)

// miss notes a file nobody can look at.
func (j *job) miss(info FileInfo, why string) {
	info.Language = info.language()
	u := Unseen{info.Path, info.Language, why}
	j.unseen = append(j.unseen, u)
	if j.whole && (info.Generated && !j.generated || !slices.Contains(j.langs, info.Language)) {
		return
	}
	if why != whyUnread {
		j.skipped++
	}
	if why == whyUnread || info.own() {
		j.told = append(j.told, u)
	}
}

// partly says how much was not looked at, and names the project's own code.
func partly(told []Unseen) (parts []string) {
	files := map[string][]string{}
	for _, u := range told {
		files[u.Why] = append(files[u.Why], u.Path)
	}
	for _, of := range []struct{ why, words string }{
		{whyUnread, "files that could not be read"}, {whyBroken, "files that could not be parsed"}, {whySlow, "files that took too long"},
	} {
		if n := len(files[of.why]); n > 0 {
			parts = append(parts, fmt.Sprintf("%s: %d", of.words, n))
		}
	}
	for _, of := range []struct{ why, words string }{
		{whyLarge, "too large to look at"}, {whyWide, "not plain text"}, {whyLeftOut, "not taken in by the graph"},
	} {
		if len(files[of.why]) > 0 {
			parts = append(parts, of.words+": "+named(files[of.why]))
		}
	}
	return parts
}

func checkJob(c Check, p *Project) *job {
	j := &job{langs: c.Langs, generated: c.Generated, file: c.File, sub: c.Sub}
	if c.Join != nil {
		j.collect = c.Join.Collect
	}
	j.whole = c.Project != nil
	j.unsupported, j.partial, j.hidden = p.covers(c.Langs)
	return j
}

// left is what there is of the time of a check.
func (j *job) left(limit time.Duration) time.Duration { return max(limit-j.spent, 0) }

// lost is the outcome of a check that did not get through.
func (j *job) lost() Outcome {
	if j.late {
		return Outcome{State: StateNotRun, Why: j.failed}
	}
	return Outcome{State: StateFailed, Why: j.failed}
}

func (j *job) wants(language string, generated bool) bool {
	return j.failed == "" && j.reads(language, generated)
}

// reads is wants, whether it has failed or not.
func (j *job) reads(language string, generated bool) bool {
	return (j.file != nil || j.collect != nil) && j.unsupported == "" &&
		(j.generated || !generated) && (len(j.langs) == 0 || slices.Contains(j.langs, language))
}

// look shows the job a file. It is false when the job did not see all of it.
func (j *job) look(f *File, most limits) bool {
	j.seen++
	f.broken, f.faulty, f.by = false, false, j
	start, parsing := time.Now(), f.parsing
	f.until = start.Add(min(most.file, most.check-j.spent))
	why, left := guarded(func() {
		if j.file != nil {
			j.findings = append(j.findings, FindingsOf(j.sub, f.Path, j.file(f))...)
		} else if fact := j.collect(f); fact != nil {
			j.got = append(j.got, Got{Path: f.Path, Fact: fact})
		}
	})
	j.spent += time.Since(start) - (f.parsing - parsing)
	switch {
	case why != "":
		j.failed = f.Path + ": " + why
	case j.spent > most.check:
		j.failed, j.late = tooLong(most.check), true
	}
	if !left && !f.broken && !f.faulty {
		return true
	}
	u := Unseen{f.Path, FileInfo{Path: f.Path, Language: f.Language}.language(), whyFaulty}
	switch {
	case left:
		u.Why = whySlow
	case f.broken:
		u.Why = whyBroken
	}
	j.unseen = append(j.unseen, u)
	// A broken fixture is a fixture; the project's code and tests should parse.
	if left || f.broken && !isFixture(f.Path) {
		j.told = append(j.told, u)
	}
	return false
}

// look shows every file to the jobs that want it. A file is read and parsed
// once for all of them and let go before the next.
func look(ctx context.Context, p *Project, jobs []*job, most limits) error {
	parsing := time.Duration(0)
	files := slices.Clone(p.Files)
	slices.SortFunc(files, func(a, b FileInfo) int { return cmp.Compare(a.Path, b.Path) })
	for _, info := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		leftOut := info.Language == "" && info.language() != ""
		var want []*job
		for _, j := range jobs {
			if j.wants(info.Language, info.Generated) || leftOut && j.wants(info.language(), info.Generated) ||
				j.whole && j.unsupported == "" && (info.Unreadable || leftOut) {
				want = append(want, j)
			}
		}
		if len(want) == 0 {
			continue
		}
		var src []byte
		ok := !info.Unreadable
		if ok {
			src, ok = p.Read(info.Path)
		}
		if !ok {
			for _, j := range want {
				j.miss(info, whyUnread)
			}
			continue
		}
		f := newFile(info, src)
		info.Test, info.Generated = f.Test, f.Generated
		f.ctx, f.parseMost = ctx, min(most.parse, max(most.parseAll-parsing, time.Nanosecond))
		f.jobs = jobs
		large, binary := len(src) > MaxFileBytes, isBinary(src)
		for _, j := range want {
			switch {
			case j.whole:
				if leftOut {
					j.miss(info, whyLeftOut)
				}
			case f.Generated && !j.generated:
				// its first lines say what its name did not
			case large:
				j.miss(info, whyLarge)
			case binary && (info.language() != "" || isWideText(src)):
				j.miss(info, whyWide)
			case binary:
				j.skipped++
			case len(j.langs) > 0 && info.Language == "":
				j.miss(info, whyLeftOut)
			default:
				j.look(f, most)
			}
		}
		parsing += f.parsing
		f.close()
	}
	return ctx.Err()
}

func (r registry) run(ctx context.Context, p *Project, most limits) ([]Result, error) {
	var jobs []*job
	conditions, checks := map[string]*job{}, map[string]*job{}
	for _, s := range catalog {
		if s.When != "" {
			c, ok := r.conditions[s.When]
			if !ok {
				continue // nobody can tell whether it is about this project
			}
			if conditions[s.When] == nil {
				j := &job{langs: c.Langs, collect: c.Collect, whole: c.Collect == nil}
				conditions[s.When] = j
				jobs = append(jobs, j)
			}
		}
		if c := r.checks[s.ID]; c.On {
			checks[s.ID] = checkJob(c, p)
			jobs = append(jobs, checks[s.ID])
		}
	}
	if err := look(ctx, p, jobs, most); err != nil {
		return nil, err
	}
	holds, doubts := map[string]bool{}, map[string][]Unseen{}
	for when, j := range conditions {
		if j.failed == "" {
			q, missed := p.without(ctx, j.unseen, j.left(most.check))
			if j.failed, j.late = guarded(func() { holds[when] = r.conditions[when].Holds(q, j.got) }); j.late {
				j.failed = tooLong(most.check)
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if j.failed == "" && !holds[when] {
				doubts[when] = j.doubts(missed)
			}
		}
	}
	var out []Result
	for _, s := range catalog {
		var unsure Outcome
		if s.When != "" {
			switch j := conditions[s.When]; {
			case j == nil:
				continue
			case j.failed != "":
				unsure = j.lost()
			case !holds[s.When] && len(doubts[s.When]) > 0:
				unsure = Outcome{State: StateNotRun, Why: inVain(doubts[s.When])}
			case !holds[s.When]:
				continue
			}
		}
		res := Result{Sub: s, Outcome: Outcome{State: StateNotBuilt, Why: "this version does not check it"}}
		if j := checks[s.ID]; j != nil {
			c := r.checks[s.ID]
			res.Rev = c.Rev
			if unsure.State != "" {
				unsure.Why = "could not tell whether it is about this project: " + unsure.Why
				res.Outcome = unsure
			} else {
				res.Outcome = judge(ctx, p, c, j, most.check)
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if res.Outcome.State != StateNotApplicable {
			out = append(out, res)
		}
	}
	tellLeans(out, jobs)
	return out, nil
}

// tellLeans says of the checks that leaned on one that did not get through in
// which files they did. What the other had there nobody found, or this one
// does now: neither is gone or new.
func tellLeans(results []Result, jobs []*job) {
	of, outcomes := map[string]*job{}, map[string]Outcome{}
	for _, j := range jobs {
		if j.sub != "" {
			of[j.sub] = j
		}
	}
	for _, r := range results {
		outcomes[r.Sub.ID] = r.Outcome
	}
	for i := range results {
		o, j := &results[i].Outcome, of[results[i].Sub.ID]
		if o.State != StateDone || j == nil {
			continue
		}
		for _, sub := range slices.Sorted(maps.Keys(j.leans)) {
			files := j.leans[sub]
			if outcomes[sub].State == StateDone {
				unseen := map[string]bool{}
				for _, u := range of[sub].unseen {
					unseen[u.Path] = true
				}
				files = slices.DeleteFunc(slices.Clone(files), func(f string) bool { return !unseen[f] })
			}
			if len(files) == 0 {
				continue
			}
			o.Unseen = append(slices.Clone(o.Unseen), files...)
			slices.Sort(o.Unseen)
			o.Unseen = slices.Compact(o.Unseen)
			if o.Partial != "" {
				o.Partial += "; "
			}
			o.Partial += fmt.Sprintf("%s did not get through, and what both find may be missing or listed here: %s", sub, named(files))
		}
	}
}

// maxNamed is the most files Partial names.
const maxNamed = 5

func named(files []string) string {
	if n := len(files); n > maxNamed {
		return fmt.Sprintf("%s and %d more", strings.Join(files[:maxNamed], ", "), n-maxNamed)
	}
	return strings.Join(files, ", ")
}

// doubts are the files that may be why something seems not to be in the
// project: those a person is told of, code that is half written, and what was
// asked for in vain.
func (j *job) doubts(missed *misses) []Unseen {
	half := slices.DeleteFunc(slices.Clone(j.unseen), func(u Unseen) bool { return u.Why != whyFaulty || isFixture(u.Path) })
	return union(union(j.told, half), missed.all())
}

func inVain(files []Unseen) string {
	var why []string
	for _, u := range files {
		why = append(why, u.Path+" ("+u.Why+")")
	}
	return "could not look at " + named(why)
}

// hold takes out the findings that a file of unseen could prove wrong, and
// names those files. Of a check that does not say which could, all could.
func (o *Outcome) hold(unseen []Unseen, could func(arch.Finding, Unseen) bool, stop func()) (by []string) {
	o.Held = nil
	if len(unseen) == 0 {
		return nil
	}
	reasons := make([]bool, len(unseen))
	kept := make([]arch.Finding, 0, len(o.Findings))
	for _, f := range o.Findings {
		stop()
		held := false
		for i, u := range unseen {
			if could == nil || could(f, u) {
				held, reasons[i] = true, true
			}
		}
		if held {
			o.Held = append(o.Held, f.ID)
		} else {
			kept = append(kept, f)
		}
	}
	o.Findings = kept
	for i, u := range unseen {
		if reasons[i] {
			by = append(by, u.Path)
		}
	}
	return by
}

// judge is what a check has to say once every file was shown to it.
func judge(ctx context.Context, p *Project, c Check, j *job, limit time.Duration) Outcome {
	switch {
	case j.unsupported != "":
		return Outcome{State: StateUnsupported, Why: j.unsupported}
	case j.failed != "":
		return j.lost()
	case j.hidden && j.seen == 0, !j.whole && j.seen == 0 && len(j.unseen)+j.skipped > 0:
		why := "none of the files it looks at could be read"
		if j.skipped > 0 {
			why = "every file it could look at is too large, binary or unreadable"
		}
		return Outcome{State: StateNotRun, Why: why}
	case !j.whole && j.seen == 0:
		return Outcome{State: StateNotRun, Why: "the project has no file for it to look at"}
	}
	p, missed := p.without(ctx, j.unseen, j.left(limit))
	o := Outcome{State: StateDone, Findings: j.findings}
	could := c.CouldHold
	switch {
	case c.Join != nil:
		could = c.Join.CouldHold
		j.failed, j.late = guarded(func() { o = c.Join.Done(p, j.got) })
	case c.Project != nil:
		within, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		var err error
		j.failed, j.late = guarded(func() { o, err = c.Project(within, p) })
		switch {
		case err != nil && errors.Is(within.Err(), context.DeadlineExceeded):
			j.late = true
		case err != nil:
			j.failed = clip(err.Error(), maxNote)
		}
	}
	if j.late {
		j.failed = tooLong(limit)
	}
	switch {
	case j.failed != "":
		return j.lost()
	case o.State == "":
		return Outcome{State: StateFailed, Why: "the check did not say how it went"}
	case o.State == StateNotApplicable && len(j.doubts(missed)) > 0:
		// It may be about the project by a file nobody could look at.
		return Outcome{State: StateNotRun, Why: inVain(j.doubts(missed))}
	case o.State != StateDone:
		// What did not get through has found nothing one could compare.
		return Outcome{State: o.State, Counts: o.Counts, Why: o.Why}
	}
	var unclear []Unseen
	for _, name := range o.Unseen {
		unclear = append(unclear, Unseen{name, FileInfo{Path: name}.language(), whyUnclear})
	}
	unseen := union(union(j.unseen, missed.all()), unclear)
	var heldBy []string
	if c.File == nil { // what is found in one file is wrong for no other
		if j.failed, j.late = guarded(func() { heldBy = o.hold(unseen, could, p.Checkpoint) }); j.late {
			j.failed = tooLong(limit)
		}
		if j.failed != "" {
			return j.lost()
		}
	}
	parts := append([]string{o.Partial, j.partial}, partly(union(j.told, missed.all()))...)
	if n := len(o.Held); n > 0 {
		what, miss := "1 finding", "it misses"
		if n > 1 {
			what, miss = fmt.Sprintf("%d findings", n), "they miss"
		}
		parts = append(parts, fmt.Sprintf("not checked in full, %s kept back: %s could hold what %s", what, named(heldBy), miss))
	}
	o.Unseen = pathsOf(unseen)
	o.Partial = strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), "; ")
	return o
}

func (r registry) fileFindings(ctx context.Context, path, language string, src []byte, most limits) (findings []arch.Finding, ran map[string]int) {
	ran = map[string]int{}
	if len(src) > MaxFileBytes || isBinary(src) {
		return nil, ran
	}
	f := newFile(FileInfo{Path: path, Language: language}, src)
	f.ctx, f.parseMost = ctx, most.parse
	defer f.close()
	on := r.on()
	for _, c := range on {
		f.jobs = append(f.jobs, &job{langs: c.Langs, generated: c.Generated, file: c.File, sub: c.Sub})
	}
	for i, j := range f.jobs {
		if ctx.Err() != nil {
			break
		}
		if j.wants(f.Language, f.Generated) && j.look(f, most) && j.failed == "" {
			ran[j.sub] = on[i].Rev
		}
	}
	// What was left to a check that did not get through nobody has found, and
	// what was not left to it is not new.
	through := maps.Clone(ran)
	for _, j := range f.jobs {
		if slices.ContainsFunc(slices.Collect(maps.Keys(j.leans)), func(sub string) bool { return through[sub] == 0 }) {
			delete(ran, j.sub)
		}
		if ran[j.sub] > 0 {
			findings = append(findings, j.findings...)
		}
	}
	return findings, ran
}

func tooLong(limit time.Duration) string { return fmt.Sprintf("it took longer than %s", limit) }

// guarded calls f and says what it panicked with, or "", and whether it was
// left at a Checkpoint. Only the runtime's
// own words are repeated: a check may panic with a piece of the file it was
// reading, and that may be somebody's key.
func guarded(f func()) (why string, left bool) {
	defer func() {
		switch v := recover().(type) {
		case nil:
		case stopped:
			left = true
		case runtime.Error:
			why = "panic: " + clip(v.Error(), maxNote)
		default:
			why = fmt.Sprintf("panic with a %T", v)
		}
	}()
	f()
	return "", false
}
