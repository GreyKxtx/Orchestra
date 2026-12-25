package cifiles

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// events are what starts a workflow and is told apart here.
type events map[string]bool

var (
	sendsCode = []string{"push", "pull_request", "pull_request_target", "merge_group"}
	// withRights run with the secrets of the project though anybody can cause them.
	withRights = []string{"pull_request_target", "workflow_run", "issue_comment"}
)

type workflow struct {
	file     string
	jobs     *object
	events   events // its own and those of the workflows that call it
	writeAll bool
	limited  bool // it says itself what its token may
	secrets  bool // every job has one
	left     int  // work for this file
	running  map[string]events
}

// workflows reads what lies in .github/workflows.
func (r *reader) workflows() {
	var all []*workflow
	byFile := map[string]*workflow{}
	for _, file := range slices.Sorted(maps.Keys(r.files)) {
		if path.Dir(file) != ".github/workflows" || path.Ext(file) != ".yml" && path.Ext(file) != ".yaml" {
			continue
		}
		doc := r.document(file)
		if doc == nil {
			continue
		}
		r.left = mostWork
		top := r.object(doc)
		w := &workflow{file: file, jobs: r.object(top.at["jobs"]), events: r.events(top.at["on"])}
		if top.at["on"] == nil || w.jobs.empty() {
			r.unread(file, 0, "this is no workflow: it has no jobs or nothing that starts them")
			continue
		}
		w.limited = top.at["permissions"] != nil
		w.writeAll = text(top.at["permissions"]) == "write-all"
		w.secrets = r.hasSecret(top.at["env"])
		w.left = r.left
		all = append(all, w)
		byFile[file] = w
	}
	// What a workflow is called for goes on to those it calls.
	for range mostDeep {
		changed := false
		for _, w := range all {
			r.left, w.running = w.left, map[string]events{}
			for _, name := range w.jobs.names {
				called := byFile[r.calls(w, name)]
				if called == nil || !r.spend(1) {
					continue
				}
				for e := range r.running(w, name, 0) {
					if !called.events[e] {
						called.events[e], changed = true, true
					}
				}
				if r.writeAll(w, name) && !called.limited && !called.writeAll {
					called.writeAll, changed = true, true
				}
			}
			w.left = r.left
		}
		if !changed {
			break
		}
	}
	for _, w := range all {
		r.left, w.running = max(w.left, mostWork/2), map[string]events{}
		for _, name := range w.jobs.names {
			if !r.spend(1) {
				break
			}
			r.workflowJob(w, name)
		}
		r.outOfWork(w.file)
	}
}

// events reads "on". A push of tags alone and a merge request that is only
// closed or labelled are not code that is sent.
func (r *reader) events(on *yaml.Node) events {
	out := events{}
	for _, name := range r.strings(on) {
		out[name] = true
	}
	o := r.object(on)
	for _, name := range o.names {
		how := r.object(o.at[name])
		has := func(key string) bool { return how.at[key] != nil }
		switch name {
		case "push":
			if (has("tags") || has("tags-ignore")) && !has("branches") && !has("branches-ignore") {
				continue
			}
		case "pull_request", "pull_request_target":
			types := r.strings(how.at["types"])
			if len(types) > 0 && !slices.ContainsFunc(types, func(t string) bool {
				return t == "opened" || t == "synchronize" || t == "reopened" || t == "ready_for_review"
			}) {
				// It still runs with the rights of the project.
				if name == "pull_request_target" {
					out["issue_comment"] = true
				}
				continue
			}
		}
		out[name] = true
	}
	return out
}

// calls is the file of this project a job calls, "" when it calls none.
func (r *reader) calls(w *workflow, name string) string {
	if file, ok := strings.CutPrefix(text(r.get(w.jobs.at[name], "uses")), "./"); ok {
		return path.Clean(file)
	}
	return ""
}

func (r *reader) writeAll(w *workflow, name string) bool {
	if own := r.get(w.jobs.at[name], "permissions"); own != nil {
		return text(own) == "write-all"
	}
	return w.writeAll
}

var evenAfterFailure = regexp.MustCompile(`(?i)\b(?:always|failure|cancelled)\s*\(`)

// running are the events a job may run for: by its own condition, and by those
// of the jobs it waits for.
func (r *reader) running(w *workflow, name string, deep int) events {
	if known, ok := w.running[name]; ok {
		return known
	}
	out := events{}
	w.running[name] = out // a job that waits for itself never runs
	job := r.object(w.jobs.at[name])
	when := text(job.at["if"])
	for e := range w.events {
		if when == "" || r.spend(1+len(when)/16) && ask(when, atEvent(e)) != no {
			out[e] = true
		}
	}
	if evenAfterFailure.MatchString(when) {
		return out
	}
	for _, need := range r.strings(job.at["needs"]) {
		if w.jobs.at[need] == nil || deep > 1000 || !r.spend(1) {
			continue
		}
		before := r.running(w, need, deep+1)
		maps.DeleteFunc(out, func(e string, _ bool) bool { return !before[e] })
	}
	return out
}

// atEvent is what is known of a run by the event that started it.
func atEvent(event string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		switch name {
		case "github.event_name":
			return event, true
		case "github.ref_type":
			return "branch", event == "push"
		case "github.event.schedule":
			return "", true
		}
		return "", strings.HasPrefix(name, "github.event.inputs.")
	}
}

func (r *reader) workflowJob(w *workflow, name string) {
	job := r.object(w.jobs.at[name])
	line := w.jobs.line(name)
	if job.empty() {
		r.unread(w.file, line, "this is no job")
		return
	}
	runs := r.running(w, name, 0)
	has := func(names []string) bool { return slices.ContainsFunc(names, func(e string) bool { return runs[e] }) }
	out := Job{File: w.file, Name: name, Line: line, Auto: has(sendsCode), WriteAll: r.writeAll(w, name)}

	if uses := text(job.at["uses"]); uses != "" {
		at := job.line("uses")
		out.Steps = []Step{{Line: at, Uses: uses, Secrets: r.hasSecret(job.at["secrets"]) || text(job.at["secrets"]) == "inherit" || r.hasSecret(job.at["with"])}}
		if own := r.calls(w, name); own == "" {
			r.unread(w.file, at, "it runs a workflow of another repository: "+show(uses))
		} else if _, ok := r.files[own]; !ok || path.Dir(own) != ".github/workflows" {
			r.unread(w.file, at, "the workflow it runs is not here: "+show(uses))
		}
		r.add(out)
		return
	}

	out.OS = r.runsOn(w.file, job)
	s := steps{r: r, file: w.file}
	s.add(r.list(job.at["steps"]), 0, w.secrets || r.hasSecret(job.at["env"]), 0)
	out.Steps, out.ForeignCode = s.out, s.foreign && has(withRights)
	r.add(out)
}

// steps gathers the steps of a job, with those of the project's own actions.
type steps struct {
	r       *reader
	file    string
	out     []Step
	taken   bool // the code of a merge request lies in the folder
	foreign bool // and something was run there
}

var (
	ofTheRequest = regexp.MustCompile(`(?i)github\.head_ref|pull_request\.head\.|workflow_run\.head_|refs/pull/|pull/[^\s/]+/(?:head|merge)`)
	fetchedByRun = regexp.MustCompile(`\bgh\s+pr\s+checkout\b`)
	gitGets      = regexp.MustCompile(`\bgit\b[^\n]*\b(?:fetch|pull|checkout|clone|merge|switch)\b`)
)

// add takes steps; line is where they are used when they are an action's.
func (s *steps) add(list []*yaml.Node, line int, secrets bool, deep int) {
	for _, n := range list {
		if !s.r.spend(1) {
			return
		}
		o := s.r.object(n)
		if when := text(o.at["if"]); when != "" && s.r.spend(1+len(when)/16) && ask(when, func(string) (string, bool) { return "", false }) == no {
			continue
		}
		step := Step{Line: line, Uses: text(o.at["uses"]), Secrets: secrets || s.r.hasSecret(n)}
		if line == 0 {
			step.Line = follow(n).Line
		}
		if run := follow(o.at["run"]); run != nil {
			step.Run = s.r.command(run)
			if !s.r.spend(len(step.Run) / 16) {
				return
			}
			got := fetchedByRun.MatchString(step.Run) || gitGets.MatchString(step.Run) && ofTheRequest.MatchString(step.Run)
			s.foreign = s.foreign || s.taken || got && strings.ContainsAny(step.Run, "\n&;")
			s.taken = s.taken || got
		}
		if step.Run == "" && step.Uses == "" {
			continue
		}
		s.out = append(s.out, step)
		if strings.HasPrefix(step.Uses, "actions/checkout@") {
			with := s.r.object(o.at["with"])
			for _, key := range []string{"ref", "repository"} {
				from := text(with.at[key])
				s.taken = s.taken || s.r.spend(1+len(from)/16) && ofTheRequest.MatchString(from)
			}
		}
		if own, ok := strings.CutPrefix(step.Uses, "./"); ok {
			s.foreign = s.foreign || s.taken
			s.action(path.Clean(own), step, deep)
		}
	}
}

// action adds the steps of an action of this project.
func (s *steps) action(folder string, use Step, deep int) {
	for _, name := range []string{"action.yml", "action.yaml"} {
		file := path.Join(folder, name)
		if _, ok := s.r.files[file]; !ok {
			continue
		}
		if runs := s.r.object(s.r.get(s.r.document(file), "runs")); text(runs.at["using"]) == "composite" && deep < mostDeep {
			s.add(s.r.list(runs.at["steps"]), use.Line, use.Secrets, deep+1)
		}
		return
	}
	s.r.unread(s.file, use.Line, "the action it uses is not here: "+show(use.Uses))
}

var (
	aSecret  = regexp.MustCompile(`\$\{\{[^}]*\bsecrets\b(?:\.\w+)?`)
	ownToken = regexp.MustCompile(`(?i)\bsecrets\.GITHUB_TOKEN$`)
)

// hasSecret reports that a secret is named somewhere in a part of a file.
func (r *reader) hasSecret(n *yaml.Node) bool {
	n = follow(n)
	if n == nil {
		return false
	}
	if known, ok := r.secret[n]; ok {
		return known
	}
	r.secret[n] = false // it may hold itself
	found := false
	if n.Kind == yaml.ScalarNode {
		for _, m := range aSecret.FindAllString(n.Value, -1) {
			found = found || !ownToken.MatchString(m)
		}
	}
	for _, part := range n.Content {
		found = r.hasSecret(part) || found
	}
	r.secret[n] = found
	return found
}

// runsOn tells the systems of a job.
func (r *reader) runsOn(file string, job *object) []string {
	on := follow(job.at["runs-on"])
	if labels := r.get(on, "labels"); labels != nil {
		on = labels
	}
	var names []string
	all := true
	labels := r.strings(on)
	if on != nil && on.Kind == yaml.SequenceNode && !strings.Contains(strings.Join(labels, " "), "${{") {
		// Labels of one computer: one that tells is enough.
		names = []string{strings.Join(labels, " ")}
	} else {
		for _, label := range labels {
			more, known := r.filled(label, r.get(job.node, "strategy", "matrix"))
			names, all = append(names, more...), all && known
		}
	}
	found, each := systemsOf(names)
	if len(found) > 0 && !(all && each) {
		r.unread(file, job.line("runs-on"), "not every system this job runs on can be told")
	}
	return found
}

var ofMatrix = regexp.MustCompile(`\$\{\{\s*matrix\.([\w.-]+)\s*\}\}`)

// filled puts the values of the matrix into a name; known is false when some
// of them are counted only during the run.
func (r *reader) filled(name string, matrix *yaml.Node) (out []string, known bool) {
	if !strings.Contains(name, "${{") {
		return []string{name}, true
	}
	m := ofMatrix.FindStringSubmatchIndex(name)
	if m == nil || strings.Count(name, "${{") > 1 || len(name) > longName {
		return nil, false
	}
	keys := strings.Split(name[m[2]:m[3]], ".")
	known = true
	add := func(n *yaml.Node) {
		if value := text(n); value != "" && len(value) <= longName && !strings.Contains(value, "${{") {
			out = append(out, name[:m[0]]+value+name[m[1]:])
		} else {
			known = false
		}
	}
	left := map[string]bool{} // values that are left out whatever else is chosen
	for _, n := range r.list(r.get(matrix, "exclude")) {
		if o := r.object(n); len(keys) == 1 && len(o.names) == 1 {
			left[text(o.at[keys[0]])] = true
		}
	}
	axis := r.get(matrix, keys[0])
	for _, n := range r.list(axis) {
		if n = r.get(n, keys[1:]...); r.spend(1) && !(left[text(n)] && text(n) != "") {
			add(n)
		}
	}
	for _, n := range r.list(r.get(matrix, "include")) {
		if o := r.object(n); r.spend(1) && o.at[keys[0]] != nil {
			add(r.get(o.at[keys[0]], keys[1:]...))
		} else if o.empty() {
			known = false
		}
	}
	return out, known && len(out) > 0
}
