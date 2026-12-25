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

// checkTime is the longest one check may take, the parsing of files aside. A
// check that looks at the project whole is told by its context, the others
// are not called again.
const checkTime = time.Minute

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
	return global.run(ctx, p, checkTime)
}

// RunOnly runs the given checks and no others, also those that are off, and
// asks no condition whether they are about the project. It is for the trials
// and the examples of the checks.
func RunOnly(ctx context.Context, p *Project, checks ...Check) ([]Result, error) {
	jobs := make([]*job, 0, len(checks))
	for _, c := range checks {
		jobs = append(jobs, checkJob(c, p))
	}
	if err := look(ctx, p, jobs, checkTime); err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(checks))
	for i, c := range checks {
		o := judge(ctx, p, c, jobs[i], checkTime)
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
// or could not parse all of the file says nothing of what is there. Whether a line is
// about the project at all is not asked: one file does not tell.
func FileFindings(path, language string, src []byte) (findings []arch.Finding, ran map[string]int) {
	return global.fileFindings(path, language, src)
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

	findings []arch.Finding
	got      []Got
	spent    time.Duration
	failed   string // why it is not called any more
	// The files it saw, those that could not be read, and those that could not
	// be parsed, fixtures aside.
	seen, unread, unparsed int
}

func checkJob(c Check, p *Project) *job {
	j := &job{langs: c.Langs, generated: c.Generated, file: c.File, sub: c.Sub}
	if c.Join != nil {
		j.collect = c.Join.Collect
	}
	j.unsupported, j.partial = p.covers(c.Langs)
	return j
}

func (j *job) wants(language string, generated bool) bool {
	return (j.file != nil || j.collect != nil) && j.unsupported == "" && j.failed == "" &&
		(j.generated || !generated) && (len(j.langs) == 0 || slices.Contains(j.langs, language))
}

// look shows the job a file.
func (j *job) look(f *File) {
	j.seen++
	f.broken, f.faulty = false, false
	start, parsing := time.Now(), f.parsing
	why := guarded(func() {
		if j.file != nil {
			j.findings = append(j.findings, FindingsOf(j.sub, f.Path, j.file(f))...)
		} else if fact := j.collect(f); fact != nil {
			j.got = append(j.got, Got{Path: f.Path, Fact: fact})
		}
	})
	j.spent += time.Since(start) - (f.parsing - parsing)
	if why != "" {
		j.failed = f.Path + ": " + why
	}
	// A broken fixture is a fixture; the project's code and tests should parse.
	if f.broken && !slices.Contains(strings.Split(f.Path, "/"), "testdata") {
		j.unparsed++
	}
}

// look shows every file to the jobs that want it. A file is read and parsed
// once for all of them and let go before the next.
func look(ctx context.Context, p *Project, jobs []*job, limit time.Duration) error {
	files := slices.Clone(p.Files)
	slices.SortFunc(files, func(a, b FileInfo) int { return cmp.Compare(a.Path, b.Path) })
	for _, info := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		var want []*job
		for _, j := range jobs {
			if j.wants(info.Language, info.Generated) {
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
				j.unread++
			}
			continue
		}
		if len(src) > MaxFileBytes || isBinary(src) {
			continue
		}
		f := newFile(info, src)
		for _, j := range want {
			if f.Generated && !j.generated {
				continue // its first lines say what its name did not
			}
			if j.look(f); j.spent > limit && j.failed == "" {
				j.failed = tooLong(limit)
			}
		}
		f.close()
	}
	return ctx.Err()
}

func (r registry) run(ctx context.Context, p *Project, limit time.Duration) ([]Result, error) {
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
	if err := look(ctx, p, jobs, limit); err != nil {
		return nil, err
	}
	holds := map[string]bool{}
	for when, j := range conditions {
		if j.failed == "" {
			j.failed = guarded(func() { holds[when] = r.conditions[when].Holds(p, j.got) })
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
				res.Outcome = judge(ctx, p, c, j, limit)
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

// judge is what a check has to say once every file was shown to it.
func judge(ctx context.Context, p *Project, c Check, j *job, limit time.Duration) Outcome {
	switch {
	case j.unsupported != "":
		return Outcome{State: StateUnsupported, Why: j.unsupported}
	case j.failed != "":
		return Outcome{State: StateFailed, Why: j.failed}
	case c.Project == nil && j.seen == 0 && j.unread > 0:
		return Outcome{State: StateNotRun, Why: "none of the files it looks at could be read"}
	case c.Project == nil && j.seen == 0:
		return Outcome{State: StateNotRun, Why: "the project has no file for it to look at"}
	}
	o, failed := Outcome{State: StateDone, Findings: j.findings}, ""
	switch {
	case c.Join != nil:
		failed = guarded(func() { o = c.Join.Done(p, j.got) })
	case c.Project != nil:
		within, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		var err error
		failed = guarded(func() { o, err = c.Project(within, p) })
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
	o.Partial = strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), "; ")
	return o
}

func (r registry) fileFindings(path, language string, src []byte) (findings []arch.Finding, ran map[string]int) {
	ran = map[string]int{}
	if len(src) > MaxFileBytes || isBinary(src) {
		return nil, ran
	}
	f := newFile(FileInfo{Path: path, Language: language}, src)
	defer f.close()
	for _, c := range r.on() {
		j := &job{langs: c.Langs, generated: c.Generated, file: c.File, sub: c.Sub}
		if !j.wants(f.Language, f.Generated) {
			continue
		}
		if j.look(f); j.failed != "" || f.broken || f.faulty {
			continue
		}
		findings = append(findings, j.findings...)
		ran[c.Sub] = c.Rev
	}
	return findings, ran
}

func tooLong(limit time.Duration) string { return fmt.Sprintf("it took longer than %s", limit) }

// guarded calls f and says what it panicked with, or "". Only the runtime's
// own words are repeated: a check may panic with a piece of the file it was
// reading, and that may be somebody's key.
func guarded(f func()) (why string) {
	defer func() {
		switch v := recover().(type) {
		case nil:
		case runtime.Error:
			why = "panic: " + clip(v.Error(), maxNote)
		default:
			why = fmt.Sprintf("panic with a %T", v)
		}
	}()
	f()
	return ""
}
