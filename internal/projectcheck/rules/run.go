package rules

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
)

// formula is the version of how marks are made of results. Raise it when the
// same results give another mark.
const formula = 1

// limits are how long things may take. The parsing of files is counted apart
// from the checks. A check is not stopped from outside: File.Checkpoint, and
// so Walk and Inspect, leave it, and a Project check is told by its context.
type limits struct {
	check    time.Duration // one check in all: over it, it has failed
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
	return global.run(ctx, p, usual)
}

// RunOnly runs the given checks and no others, also those that are off, and
// asks no condition whether they are about the project. It is for the trials
// and the examples of the checks.
func RunOnly(ctx context.Context, p *Project, checks ...Check) ([]Result, error) {
	return runOnly(ctx, p, usual, checks)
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
	return out, nil
}

// FileFindings runs the checks that need no more than one file on src, as if
// it were the file at path. ran are the lines that got through, with the
// revisions of their checks: a check that failed, does not read the language
// or could not parse all of the file, or was stopped by ctx or its time, says
// nothing of what is there. Whether a line is about the project at all is not
// asked: one file does not tell.
func FileFindings(ctx context.Context, path, language string, src []byte) (findings []arch.Finding, ran map[string]int) {
	return global.fileFindings(ctx, path, language, src, usual)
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

	sub         string // of a File check: whose its findings are
	unsupported string // why it is not called at all
	partial     string // which languages it does not see
	hidden      bool   // a Project check: there is code for it, and none it can see
	whole       bool   // a Project check: it is shown no file, and told of those nobody can see

	findings []arch.Finding
	got      []Got
	spent    time.Duration
	failed   string // why it is not called any more
	seen     int
	unseen   []string // see Outcome.Unseen
	// How many of the unseen are why, for a person: broken fixtures and large
	// data are not worth a word.
	unread, unparsed, unfinished, skipped int
	large                                 []string // the project's own code
}

// miss notes a file nobody can look at.
func (j *job) miss(info FileInfo, large bool) {
	j.unseen = append(j.unseen, info.Path)
	if !large {
		j.unread++
		return
	}
	j.skipped++
	info.Language = info.language()
	if info.own() {
		j.large = append(j.large, info.Path)
	}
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

func (j *job) wants(language string, generated bool) bool {
	return (j.file != nil || j.collect != nil || j.whole && len(j.langs) > 0) && j.unsupported == "" && j.failed == "" &&
		(j.generated || !generated) && (len(j.langs) == 0 || slices.Contains(j.langs, language))
}

// look shows the job a file. It is false when the job did not see all of it.
func (j *job) look(f *File, most limits) bool {
	j.seen++
	f.broken, f.faulty = false, false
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
		j.failed = tooLong(most.check)
	}
	if !left && !f.broken && !f.faulty {
		return true
	}
	j.unseen = append(j.unseen, f.Path)
	// A broken fixture is a fixture; the project's code and tests should parse.
	switch fixture := slices.Contains(strings.Split(f.Path, "/"), "testdata"); {
	case left:
		j.unfinished++
	case f.broken && !fixture:
		j.unparsed++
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
		var want []*job
		for _, j := range jobs {
			if j.wants(info.Language, info.Generated) || info.Language == "" && j.wants(info.language(), info.Generated) {
				want = append(want, j)
			}
		}
		if len(want) == 0 {
			continue
		}
		if info.Language != "" && !info.Unreadable && !slices.ContainsFunc(want, func(j *job) bool { return !j.whole }) {
			continue // for the checks that look at the graph it is there
		}
		var src []byte
		ok := !info.Unreadable
		if ok {
			src, ok = p.Read(info.Path)
		}
		if !ok {
			for _, j := range want {
				j.miss(info, false)
			}
			continue
		}
		f := newFile(info, src)
		info.Test, info.Generated = f.Test, f.Generated
		f.ctx, f.parseMost = ctx, min(most.parse, max(most.parseAll-parsing, time.Nanosecond))
		large, binary := len(src) > MaxFileBytes, isBinary(src)
		for _, j := range want {
			switch {
			case f.Generated && !j.generated:
				// its first lines say what its name did not
			case j.whole:
				if info.Language == "" { // code the graph did not take in
					j.miss(info, true)
				}
			case large, binary && (info.language() != "" || isWideText(src)):
				j.miss(info, true)
			case binary:
				j.skipped++
			case len(j.langs) > 0 && info.Language == "":
				j.miss(info, true)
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
				j := &job{langs: c.Langs, collect: c.Collect}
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
	holds := map[string]bool{}
	for when, j := range conditions {
		if j.failed == "" {
			j.failed, _ = guarded(func() { holds[when] = r.conditions[when].Holds(p, j.got) })
		}
	}
	var out []Result
	for _, s := range catalog {
		unsure := ""
		if s.When != "" {
			j := conditions[s.When]
			if j == nil || j.failed == "" && !holds[s.When] {
				continue
			}
			unsure = j.failed
		}
		res := Result{Sub: s, Outcome: Outcome{State: StateNotBuilt, Why: "this version does not check it"}}
		if j := checks[s.ID]; j != nil {
			c := r.checks[s.ID]
			res.Rev = c.Rev
			if unsure != "" {
				res.Outcome = Outcome{State: StateFailed, Why: "could not tell whether it is about this project: " + unsure}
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
	return out, nil
}

// maxNamed is the most files Partial names.
const maxNamed = 5

// judge is what a check has to say once every file was shown to it.
func judge(ctx context.Context, p *Project, c Check, j *job, limit time.Duration) Outcome {
	switch {
	case j.unsupported != "":
		return Outcome{State: StateUnsupported, Why: j.unsupported}
	case j.failed != "":
		return Outcome{State: StateFailed, Why: j.failed}
	case j.hidden && j.seen == 0, !j.whole && j.seen == 0 && j.unread+j.skipped > 0:
		why := "none of the files it looks at could be read"
		if j.skipped > 0 {
			why = "every file it could look at is too large, binary or unreadable"
		}
		return Outcome{State: StateNotRun, Why: why}
	case !j.whole && j.seen == 0:
		return Outcome{State: StateNotRun, Why: "the project has no file for it to look at"}
	}
	o, failed := Outcome{State: StateDone, Findings: j.findings}, ""
	switch {
	case c.Join != nil:
		failed, _ = guarded(func() { o = c.Join.Done(p, j.got) })
	case c.Project != nil:
		within, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		var err error
		failed, _ = guarded(func() { o, err = c.Project(within, p) })
		switch {
		case err != nil && errors.Is(within.Err(), context.DeadlineExceeded):
			failed = tooLong(limit)
		case err != nil:
			failed = clip(err.Error(), maxNote)
		}
	}
	switch {
	case failed != "":
		return Outcome{State: StateFailed, Why: failed}
	case o.State == "":
		return Outcome{State: StateFailed, Why: "the check did not say how it went"}
	case o.State != StateDone:
		// What did not get through has found nothing one could compare.
		return Outcome{State: o.State, Counts: o.Counts, Why: o.Why}
	}
	parts := []string{o.Partial, j.partial}
	if j.unread > 0 {
		parts = append(parts, fmt.Sprintf("files that could not be read: %d", j.unread))
	}
	if j.unparsed > 0 {
		parts = append(parts, fmt.Sprintf("files that could not be parsed: %d", j.unparsed))
	}
	if j.unfinished > 0 {
		parts = append(parts, fmt.Sprintf("files that took too long: %d", j.unfinished))
	}
	if n := len(j.large); n > 0 {
		names, more := j.large[:min(n, maxNamed)], ""
		if n > maxNamed {
			more = fmt.Sprintf(" and %d more", n-maxNamed)
		}
		parts = append(parts, "too large to look at: "+strings.Join(names, ", ")+more)
	}
	o.Unseen = append(slices.Clone(o.Unseen), j.unseen...)
	slices.Sort(o.Unseen)
	o.Unseen = slices.Compact(o.Unseen)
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
	for _, c := range r.on() {
		if ctx.Err() != nil {
			break
		}
		j := &job{langs: c.Langs, generated: c.Generated, file: c.File, sub: c.Sub}
		if !j.wants(f.Language, f.Generated) {
			continue
		}
		if !j.look(f, most) || j.failed != "" {
			continue
		}
		findings = append(findings, j.findings...)
		ran[c.Sub] = c.Rev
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
