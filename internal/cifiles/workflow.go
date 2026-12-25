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

// late is a merge request with the rights of the project that is not started by
// new code but by a label or a closing.
const late = "pull_request_target:late"

var (
	sendsCode = []string{"push", "pull_request", "pull_request_target", "merge_group"}
	// withRights run with the secrets of the project though anybody can cause them.
	withRights = []string{"pull_request_target", late, "workflow_run", "issue_comment"}
)

type workflow struct {
	file     string
	jobs     *object
	env      *yaml.Node
	events   events // its own and those of the workflows that call it
	writeAll bool
	limited  bool // it says itself what its token may
	unsaid   bool // it does not, nor does one that calls it
	cut      bool // the work ended before its jobs were looked at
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
		if !r.begin(mostWork) {
			r.outOfWork(file)
			continue
		}
		doc := r.document(file)
		if doc == nil {
			continue
		}
		top := r.object(doc)
		w := &workflow{file: file, jobs: r.object(top.at["jobs"]), env: top.at["env"], events: r.events(top.at["on"])}
		if top.at["on"] == nil || w.jobs.empty() {
			r.missing(file, 0, "this is no workflow: it has no jobs or nothing that starts them")
			r.outOfWork(file)
			continue
		}
		if w.events["workflow_run"] && !slices.ContainsFunc(sendsCode, func(e string) bool { return w.events[e] }) {
			r.unread(file, top.line("on"), "it starts after another workflow; whether code that is sent starts that one is not told here")
		}
		w.limited = top.at["permissions"] != nil
		w.writeAll = text(top.at["permissions"]) == "write-all"
		w.secrets = r.hasSecret(top.at["env"])
		w.unsaid = !w.limited && r.startsItself(top.at["on"])
		w.left = r.left
		all = append(all, w)
		byFile[file] = w
	}
	r.callers(all, byFile)
	cut := false
	for _, w := range all {
		w.cut = w.left <= 0
		cut = cut || w.cut
	}
	for _, w := range all {
		w.running = map[string]events{}
		w.unsaid = w.unsaid || cut && !w.limited
		if r.begin(max(w.left, mostWork/2)); w.cut {
			r.unread(w.file, 0, r.why())
		}
		for _, name := range w.jobs.names {
			if !r.spend(1) {
				break
			}
			r.workflowJob(w, name)
		}
		r.outOfWork(w.file)
	}
}

// startsItself reports that a workflow has something else to start it than
// another one that calls it.
func (r *reader) startsItself(on *yaml.Node) bool {
	for _, name := range append(r.strings(on), r.object(on).names...) {
		if name != "workflow_call" {
			return true
		}
	}
	return false
}

// callers hands on what a workflow is called for, and with which rights.
func (r *reader) callers(all []*workflow, byFile map[string]*workflow) {
	calledBy := map[*workflow]bool{}
	for _, w := range all {
		r.left = w.left
		for _, name := range w.jobs.names {
			if !r.spend(1) {
				break
			}
			if called := byFile[r.calls(w, name)]; called != nil {
				calledBy[called] = true
			}
		}
		w.left = r.left
	}
	for _, w := range all {
		w.unsaid = w.unsaid || !w.limited && !calledBy[w]
	}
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
				if r.unsaid(w, name) && !called.limited && !called.unsaid {
					called.unsaid, changed = true, true
				}
			}
			w.left = r.left
		}
		if !changed {
			break
		}
	}
}

// events reads "on". A push of tags alone and a merge request that is only
// closed or labelled are not code that is sent.
func (r *reader) events(on *yaml.Node) events {
	out := events{}
	add := func(name string) {
		if name == late || slices.Contains(sendsCode, name) || slices.Contains(withRights, name) {
			out[name] = true
		}
	}
	for _, name := range r.strings(on) {
		add(name)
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
					add(late)
				}
				continue
			}
		}
		add(name)
	}
	return out
}

// calls is the file of this project a job calls, "" when it calls none.
func (r *reader) calls(w *workflow, name string) string {
	if file, ok := strings.CutPrefix(text(r.get(w.jobs.at[name], "uses")), "./"); ok && len(file) <= mostLook {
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

func (r *reader) unsaid(w *workflow, name string) bool {
	return w.unsaid && !w.writeAll && r.get(w.jobs.at[name], "permissions") == nil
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
	for _, e := range slices.Sorted(maps.Keys(w.events)) { // the work may end here
		if r.spend(forText(when[:min(len(when), mostLook)])) && (when == "" || ask(when, atEvent(e)) != no) {
			out[e] = true
		}
	}
	if evenAfterFailure.MatchString(when[:min(len(when), mostLook)]) {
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
			event, _, _ := strings.Cut(event, ":")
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
		if !w.cut {
			r.missing(w.file, line, "this is no job")
		}
		return
	}
	runs := r.running(w, name, 0)
	has := func(names []string) bool { return slices.ContainsFunc(names, func(e string) bool { return runs[e] }) }
	out := Job{File: w.file, Name: name, Line: line, Auto: has(sendsCode), WriteAll: r.writeAll(w, name), RightsUnsaid: r.unsaid(w, name)}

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
	if len(r.list(job.at["steps"])) == 0 && !w.cut {
		r.missing(w.file, line, "it has no steps")
	}
	s := steps{r: r, file: w.file, env: []*object{r.object(w.env), r.object(job.at["env"])}}
	s.add(r.list(job.at["steps"]), 0, w.secrets || r.hasSecret(job.at["env"]), 0)
	out.Steps, out.ForeignCode = s.out, s.foreign && has(withRights)
	for _, n := range s.unsure {
		if has(withRights) && (!s.foreign || runs["workflow_run"] && n.why == whyFiles) {
			r.unread(n.file, n.line, n.why)
		}
	}
	r.add(out)
}

// steps gathers the steps of a job, with those of the project's own actions.
type steps struct {
	r       *reader
	file    string
	env     []*object // of the workflow, the job and the step
	inputs  *object   // what the action these steps are of was given
	out     []Step
	taken   bool // the code of a merge request lies in the folder
	foreign bool // and something was run there
	maybe   int  // the line of the step that fetched something and does not say what
	unsure  []note
	left    int // work for the command that is looked at
}

// mostCommand is the work for all that one command names.
const mostCommand = 50_000

// spend takes work for the command, and from that of the file.
func (s *steps) spend(n int) bool {
	s.left -= n
	return s.r.spend(n) && s.left > 0
}

const (
	whyWhose  = "it runs what it fetched here with the rights of the project, and whose code that is cannot be told"
	whyFiles  = "it takes files that another run made, and whether it runs them with the rights of the project cannot be told"
	whyHanded = "it names the code of a merge request to an action of others, and whether that runs the code with the rights of the project cannot be told: "
	whyOther  = "after the code of a merge request is fetched it uses an action of others with the rights of the project; whether that runs the code cannot be told: "
)

var (
	ofTheRequest = regexp.MustCompile(`(?i)github\.head_ref|\bGITHUB_HEAD_REF\b|pull_request\.(?:head\.|diff_url|patch_url)|merge_commit_sha|workflow_run\.(?:head_|pull_requests)|refs/pull/|pull/[^\s/]+/(?:head|merge)`)
	fetchedByRun = regexp.MustCompile(`\bgh\s+pr\s+(?:checkout|diff)\b|\bhub\s+checkout\b`)
	goesOn       = regexp.MustCompile("[\\\\`]\r?\n[ \t]*")
	// putsIn is a patch, or a packed copy of the code, that is put into the folder.
	putsIn       = regexp.MustCompile(`\bgit\b[^\n;&|]*\s(?:apply|am)\b|(?:^|[\s;&|])patch\s+[-<]`)
	aCopy        = regexp.MustCompile(`(?i)\b(?:curl|wget|gh|iwr|Invoke-WebRequest)\b[^\n]*(?:archive|zipball|tarball|codeload|tar\.gz|\.zip)[^\n]*`)
	gitGets      = regexp.MustCompile(`\bgit\b[^\n]*?\b(?:fetch|pull|checkout|clone|merge|switch|cherry-pick|am|apply)\b[^\n;&|]*`)
	newBranch    = regexp.MustCompile(`\s(?:-b|-B|-c|-C|--create|--orphan)\s`)
	aVariable    = regexp.MustCompile(`\$(?:env:)?\{?([A-Za-z_]\w*)`)
	anExpression = regexp.MustCompile(`(?s)\$\{\{(.*?)\}\}`)
	// ofTheProject are the parts of an expression that name its own code, or no
	// code at all.
	ofTheProject = regexp.MustCompile(`(?i)^\s*\(?\s*(?:github\.(?:sha|ref|ref_name|base_ref|workflow_sha|workflow_ref|repository|repository_owner|actor|token|server_url|run_id|event\.before|event\.(?:repository|pull_request\.base)\.[\w.]+)|(?:vars|secrets|runner)\.\w+|'[^']*'|[\d.]+)\s*\)?\s*$`)
	builds       = regexp.MustCompile(`(?i)^(?:docker/(?:build-push|bake)-action|golangci/golangci-lint-action|goreleaser/goreleaser-action|gradle/gradle-build-action|actions-rs/cargo|cypress-io/github-action|borales/actions-yarn|bahmutov/npm-install|github/codeql-action/autobuild)(?:@|$)`)
	buildsImage  = regexp.MustCompile(`(?i)^docker/(?:build-push|bake)-action$`)
	// onlySays are inputs that name the result or tell somebody about it.
	onlySays    = map[string]bool{"tag": true, "tags": true, "label": true, "labels": true, "name": true, "title": true, "message": true, "body": true, "description": true}
	runsNothing = regexp.MustCompile(`(?i)^actions/(?:checkout|setup-[\w-]+|cache(?:/restore|/save)?|(?:upload|download)-artifact)$`)
	aScript     = regexp.MustCompile(`(?i)^actions/github-script$`)
	// loads is a script that takes in a file by its path, or starts a program.
	loads = regexp.MustCompile(`\brequire\s*\(\s*(?:["'\x60]\.{0,2}/|[^\s"'\x60])|\brequire\s*\(\s*\x60\$|\bimport\s*\(` +
		`|(?:^|[^.\w])(?:exec|execSync|execFile|execFileSync|spawn|spawnSync|fork)\s*\(|(?:\bexec|\bcp|\bchild_process(?:["'\x60]\s*\))?)\s*\.\s*(?:getExecOutput|exec\w*|spawn\w*|fork)\s*\(`)
	// onlyGit is a call that starts git and nothing else.
	onlyGit   = regexp.MustCompile(`(?:\w+\.)?\b(?:getExecOutput|exec\w*|spawn\w*)\s*\(\s*(?:"git\b[^"\n;&|]*"|'git\b[^'\n;&|]*'|\x60git\b[^\x60\n;&|]*\x60)[^()\n;]*\)`)
	otherRuns = regexp.MustCompile(`(?i)download-artifact|\bgh\s+run\s+download\b`)
)

type whose int

const (
	own whose = iota
	unknown
	foreign
)

// whose tells whose code a name leads to.
func (s *steps) whose(name string, deep int) whose {
	if !s.spend(forText(name)) {
		return unknown
	}
	if ofTheRequest.MatchString(name) {
		return foreign
	}
	found := own
	for _, m := range anExpression.FindAllStringSubmatch(name, -1) {
		for part := range strings.SplitSeq(m[1], "||") {
			if ofTheProject.MatchString(part) {
				continue
			}
			if !s.spend(1) {
				return max(found, unknown)
			}
			from, key, _ := strings.Cut(strings.TrimSpace(part), ".")
			var n *yaml.Node
			switch from {
			case "env":
				n = s.variable(key)
			case "inputs":
				if s.inputs != nil {
					n = s.inputs.at[key]
				}
			}
			if n == nil || deep > 3 {
				found = max(found, unknown)
			} else {
				found = max(found, s.whose(text(n), deep+1))
			}
		}
	}
	return found
}

func (s *steps) variable(name string) *yaml.Node {
	for _, o := range slices.Backward(s.env) {
		if n := o.at[name]; n != nil {
			return n
		}
	}
	return nil
}

// fetched tells whose code a command brings into the folder. What the command
// may cost is bounded for all of it, however many names are in it.
func (s *steps) fetched(run string) whose {
	s.left = mostCommand
	run = goesOn.ReplaceAllString(run, " ")
	if !s.spend(forText(run)) {
		return unknown
	}
	if fetchedByRun.MatchString(run) {
		return foreign
	}
	lines := gitGets.FindAllString(run, -1)
	if putsIn.MatchString(run) {
		lines = append(lines, run) // the patch may come from anywhere in it
	}
	for _, line := range aCopy.FindAllString(run, -1) {
		if ofTheRequest.MatchString(line) {
			return foreign
		}
	}
	found := own
	seen := map[string]bool{}
	for _, line := range lines {
		if found = max(found, s.whose(line, 0)); found == foreign {
			return foreign
		}
		makes := newBranch.MatchString(line)
		for _, m := range aVariable.FindAllStringSubmatch(line, -1) {
			if !s.spend(1) {
				return max(found, unknown)
			}
			n := s.variable(m[1])
			if n == nil && !makes && !strings.HasPrefix(m[1], "GITHUB_") {
				found = max(found, unknown)
			}
			if n == nil || seen[m[1]] {
				continue
			}
			seen[m[1]] = true
			if found = max(found, s.whose(text(n), 1)); found == foreign {
				return foreign
			}
		}
	}
	return found
}

func (s *steps) note(line int, why string) { s.unsure = append(s.unsure, note{s.file, line, why}) }

// ran notes that something of the project is run, whoever wrote it.
func (s *steps) ran() {
	if s.foreign = s.foreign || s.taken; !s.foreign && s.maybe > 0 {
		s.note(s.maybe, whyWhose)
	}
}

func (s *steps) got(line int, code whose) {
	switch code {
	case foreign:
		s.taken = true
	case unknown:
		s.maybe = line
	}
}

// add takes steps; line is where they are used when they are an action's.
func (s *steps) add(list []*yaml.Node, line int, secrets bool, deep int) {
	for _, n := range list {
		if !s.r.spend(1) {
			return
		}
		o := s.r.object(n)
		if when := text(o.at["if"]); when != "" && s.r.spend(forText(when)) && ask(when, func(string) (string, bool) { return "", false }) == no {
			continue
		}
		step := Step{Line: line, Uses: text(o.at["uses"]), Secrets: secrets || s.r.hasSecret(n)}
		if line == 0 {
			step.Line = lineOf(n)
		}
		s.env = append(s.env, s.r.object(o.at["env"]))
		if !s.step(o, &step) {
			return
		}
		if step.Run == "" && step.Uses == "" {
			s.r.missing(s.file, step.Line, "this step neither runs nor uses anything")
		} else {
			s.out = append(s.out, step)
			if own, ok := strings.CutPrefix(step.Uses, "./"); ok && len(own) <= mostLook {
				s.action(path.Clean(own), s.r.object(o.at["with"]), step, deep)
			}
		}
		s.env = s.env[:len(s.env)-1]
	}
}

func lineOf(n *yaml.Node) int {
	if n = follow(n); n == nil {
		return 0
	}
	return n.Line
}

// step looks at what one step does; false when there is no work left.
func (s *steps) step(o *object, step *Step) bool {
	if run := text(o.at["run"]); run != "" {
		if step.Run = s.r.command(o.at["run"]); !s.r.spend(forText(run)) {
			return false
		}
		got := s.fetched(run)
		s.ran()
		s.got(step.Line, got)
		if got != own && strings.ContainsAny(strings.TrimSpace(run), "\n&;") {
			s.ran() // in the same command
		}
		if otherRuns.MatchString(run) {
			s.note(step.Line, whyFiles)
		}
		return true
	}
	uses := step.Uses
	if uses == "" || !s.r.spend(forText(uses)) {
		return s.r.left > 0
	}
	name, _, _ := strings.Cut(uses, "@")
	name = name[:min(len(name), mostLook)]
	with := s.r.object(o.at["with"])
	if strings.HasPrefix(uses, "./") {
		s.ran()
		return s.r.left > 0
	}
	if otherRuns.MatchString(name) {
		s.note(step.Line, whyFiles)
	}
	if !runsNothing.MatchString(name) {
		switch {
		case s.taken:
			s.note(step.Line, whyOther+show(uses))
		case s.maybe > 0:
			s.ran()
		}
	}
	switch {
	case builds.MatchString(uses) && s.taken:
		s.ran()
	case aScript.MatchString(name):
		script := text(with.at["script"])
		if loads.MatchString(script) && (s.taken || s.maybe > 0) {
			s.ran()
		}
		// What it fetches itself is run only when it does more than that.
		if s.got(step.Line, s.fetched(script)); loads.MatchString(onlyGit.ReplaceAllString(script, " ")) {
			s.ran()
		}
	default:
		checkout := strings.Contains(strings.ToLower(name), "checkout")
		s.left = mostCommand
		for _, key := range with.names {
			code := s.whose(text(with.at[key]), 0)
			if checkout && (code == foreign || key == "ref" || key == "repository") {
				s.got(step.Line, code)
			}
			switch input := strings.ToLower(key); {
			case (input == "context" || input == "source") && buildsImage.MatchString(name):
				// It builds what it is told, and leaves nothing for the next steps.
				if code == foreign {
					s.foreign = true
				} else if code == unknown && strings.Contains(text(with.at[key]), "://") {
					s.note(step.Line, whyWhose)
				}
			case code == foreign && !onlySays[input] && !runsNothing.MatchString(name):
				s.note(step.Line, whyHanded+show(uses))
			}
		}
	}
	return s.r.left > 0
}

// action adds the steps of an action of this project.
func (s *steps) action(folder string, with *object, use Step, deep int) {
	for _, name := range []string{"action.yml", "action.yaml"} {
		file := path.Join(folder, name)
		if _, ok := s.r.files[file]; !ok {
			continue
		}
		if runs := s.r.object(s.r.get(s.r.document(file), "runs")); text(runs.at["using"]) != "composite" {
			if runs.empty() {
				s.r.unread(s.file, use.Line, "what the action it uses runs is not told: "+show(use.Uses))
			}
		} else if deep >= mostDeep {
			s.r.unread(s.file, use.Line, "it uses actions in actions, more than are followed")
		} else {
			inputs := s.inputs
			s.inputs = with
			s.add(s.r.list(runs.at["steps"]), use.Line, use.Secrets, deep+1)
			s.inputs = inputs
		}
		return
	}
	s.r.unread(s.file, use.Line, "the action it uses is not here: "+show(use.Uses))
}

var (
	aSecret  = regexp.MustCompile(`(?i)(^|[^\w.-])secrets\b(?:\s*\.\s*([\w-]+)|\s*\[\s*'([^']*)'\s*\])?`)
	ownToken = "GITHUB_TOKEN"
)

// namesSecret reports a secret in the expressions of a text, other than the
// own token of the job.
func namesSecret(s string) bool {
	if !strings.Contains(s, "${{") {
		return false
	}
	for _, e := range anExpression.FindAllStringSubmatch(s, -1) {
		for _, m := range aSecret.FindAllStringSubmatch(e[1], -1) {
			if !strings.EqualFold(m[2]+m[3], ownToken) {
				return true
			}
		}
	}
	return false
}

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
		found = namesSecret(n.Value)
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
			if !r.spend(1) {
				break
			}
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
		if !r.spend(1) {
			return nil, false
		}
		if o := r.object(n); len(keys) == 1 && len(o.names) == 1 {
			left[text(o.at[keys[0]])] = true
		}
	}
	axis := r.get(matrix, keys[0])
	for _, n := range r.list(axis) {
		if !r.spend(1) {
			return nil, false
		}
		if n = r.get(n, keys[1:]...); !(left[text(n)] && text(n) != "") {
			add(n)
		}
	}
	for _, n := range r.list(r.get(matrix, "include")) {
		if !r.spend(1) {
			return nil, false
		}
		if o := r.object(n); o.at[keys[0]] != nil {
			add(r.get(o.at[keys[0]], keys[1:]...))
		} else if o.empty() {
			known = false
		}
	}
	return out, known && len(out) > 0
}
