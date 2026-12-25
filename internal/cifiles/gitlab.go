package cifiles

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// gitlabFile is .gitlab-ci.yml with the files of the project it includes.
type gitlabFile struct {
	r       *reader
	file    string
	layers  []layer // the first that has a key wins
	seen    map[string]bool
	defined map[string][]layer // by the name of the job, in the order of layers
	chains  map[string][]layer
	common  map[string]found // what all jobs have
	starts  []bool           // which of the sources start anything at all
}

type found struct {
	node *yaml.Node
	file string
}

type layer struct {
	file string
	top  *object
}

var notJobs = map[string]bool{
	"stages": true, "variables": true, "default": true, "include": true, "workflow": true, "image": true, "services": true,
	"cache": true, "before_script": true, "after_script": true, "types": true, "spec": true,
}

func (r *reader) gitlab(file string) {
	doc := r.document(file)
	if doc == nil {
		return
	}
	g := gitlabFile{r: r, file: file, seen: map[string]bool{}, defined: map[string][]layer{}, chains: map[string][]layer{}, common: map[string]found{}}
	g.include(file, doc, 0)
	for _, l := range g.layers {
		for _, name := range l.top.names {
			if r.spend(1) {
				g.defined[name] = append(g.defined[name], layer{l.file, r.object(l.top.at[name])})
			}
		}
	}
	g.whole()
	done := map[string]bool{}
	found := false
	for _, l := range g.layers {
		for _, name := range l.top.names {
			if done[name] || notJobs[name] || !r.spend(1) {
				continue
			}
			done[name] = true
			if r.object(l.top.at[name]).empty() {
				continue
			}
			found = true
			if !strings.HasPrefix(name, ".") {
				g.job(l, name)
			}
		}
	}
	if !found && !slices.ContainsFunc(g.layers, func(l layer) bool { return l.top.at["include"] != nil }) {
		r.missing(file, 0, "it has no jobs")
	}
}

// include adds a file and then what it includes: what the file says itself
// goes before.
func (g *gitlabFile) include(file string, doc *yaml.Node, deep int) {
	top := g.r.object(doc)
	g.seen[file] = true
	g.layers = append(g.layers, layer{file, top})
	included := g.r.list(top.at["include"])
	for i := range included { // the later ones go before the earlier
		n := included[len(included)-1-i]
		if !g.r.spend(1) {
			return
		}
		n = follow(n)
		if n == nil {
			continue
		}
		local := text(n)
		if !g.r.spend(len(local) / 16) {
			return
		}
		if strings.Contains(local, "://") {
			local = ""
		}
		if at := g.r.get(n, "local"); at != nil {
			local = text(at)
		}
		if g.r.get(n, "rules") != nil {
			g.r.unread(file, n.Line, "whether it includes this file is told by a condition; it is read as if it did")
		}
		name := strings.TrimPrefix(path.Clean("/"+local), "/")
		_, here := g.r.files[name]
		switch {
		case local == "":
			g.r.unread(file, n.Line, "it includes a file that is not of this project")
		case !here:
			g.r.unread(file, n.Line, "a file it includes is not here: "+show(name))
		case g.seen[name]:
		case deep >= mostDeep:
			g.r.unread(file, n.Line, "files include files, more than are followed")
		default:
			if doc := g.r.document(name); doc != nil {
				g.include(name, doc, deep+1)
			}
		}
	}
}

// chain is a job and what it extends, nearest first.
func (g *gitlabFile) chain(name string) []layer {
	if known, ok := g.chains[name]; ok {
		return known
	}
	g.chains[name] = nil // one that extends itself
	if !g.r.spend(1 + len(g.defined[name])) {
		return nil
	}
	out := slices.Clone(g.defined[name])
	parents, _ := first(out, "extends")
	names := g.r.strings(parents)
	for i := range names {
		more := g.chain(names[len(names)-1-i])
		if !g.r.spend(len(more)) {
			break
		}
		out = append(out, more...)
	}
	g.chains[name] = out
	return out
}

// first is the value of a key in the first layer that has it.
func first(chain []layer, key string) (n *yaml.Node, file string) {
	for _, l := range chain {
		if n := l.top.at[key]; n != nil {
			return follow(n), l.file
		}
	}
	return nil, ""
}

func isReference(n *yaml.Node) bool {
	return n != nil && n.Kind == yaml.SequenceNode && n.Tag == "!reference"
}

// value is first with "!reference" followed. What it leads to and is not here
// is said, for the line of the job.
func (g *gitlabFile) value(chain []layer, key string, of *Job) (*yaml.Node, string) {
	n, file := first(chain, key)
	return g.referred(n, file, of)
}

func (g *gitlabFile) referred(n *yaml.Node, file string, of *Job) (*yaml.Node, string) {
	for deep := 0; isReference(n); deep++ {
		at := g.r.strings(n)
		if len(at) < 2 || deep > mostDeep || !g.r.spend(1) {
			n = nil
		} else {
			n, file = first(g.chain(at[0]), at[1])
			n = g.r.get(n, at[2:]...)
		}
		if n == nil {
			g.r.unread(of.File, of.Line, "it takes a part from a place that is not here")
			return nil, ""
		}
	}
	return n, file
}

// orDefault looks at what all jobs have when the job does not say.
func (g *gitlabFile) orDefault(chain []layer, key string, of *Job) (*yaml.Node, string) {
	if n, _ := first(chain, key); n != nil {
		return g.value(chain, key, of)
	}
	if known, ok := g.common[key]; ok {
		return known.node, known.file
	}
	var all found
	for _, l := range g.layers {
		if n := g.r.get(l.top.at["default"], key); n != nil && g.r.spend(1) {
			all = found{n, l.file}
			break
		}
	}
	if all.node == nil {
		all.node, all.file = first(g.layers, key)
	}
	all.node, all.file = g.referred(all.node, all.file, &Job{File: g.file})
	g.common[key] = all
	return all.node, all.file
}

func (g *gitlabFile) job(l layer, name string) {
	r := g.r
	chain := g.chain(name)
	out := Job{File: l.file, Name: name, Line: l.top.line(name)}
	parents, _ := first(chain, "extends")
	for _, parent := range r.strings(parents) {
		if len(g.defined[parent]) == 0 && r.left > 0 {
			r.unread(l.file, out.Line, "it extends a job that is not here: "+show(parent))
		}
	}
	if trigger, _ := first(chain, "trigger"); trigger != nil {
		r.unread(l.file, out.Line, "it starts another pipeline, which is not read")
		return
	}
	if n, _ := first(chain, "inherit"); r.get(n, "default") != nil {
		r.unread(l.file, out.Line, "what it takes of the settings for all jobs is told by \"inherit\", which is not read")
	}
	secrets, _ := first(chain, "secrets")
	for _, key := range []string{"before_script", "script", "run", "after_script"} {
		var n *yaml.Node
		var file string
		if key == "script" || key == "run" {
			n, file = g.value(chain, key, &out)
		} else {
			n, file = g.orDefault(chain, key, &out)
		}
		line := 0
		if file != l.file {
			line = out.Line
		}
		g.script(&out, n, line, !r.object(secrets).empty(), 0)
	}
	if len(out.Steps) == 0 {
		if r.left > 0 {
			r.unread(l.file, out.Line, "this job has no commands that can be read")
		}
		return
	}
	var names []string
	tags, _ := g.orDefault(chain, "tags", &out)
	names = append(names, strings.Join(r.strings(tags), " "))
	if system(names[0]) == "" {
		image, _ := g.orDefault(chain, "image", &out)
		if s := text(image) + text(r.get(image, "name")); s != "" {
			names = []string{s}
			if system(s) != "windows" { // a container of any other name
				names = []string{"linux"}
			}
		}
	}
	out.OS, _ = systemsOf(names)
	out.Auto = g.auto(chain, &out)
	r.add(out)
}

// script adds the lines of a script; line is given when they stand in another
// file or in another job.
func (g *gitlabFile) script(out *Job, n *yaml.Node, line int, secrets bool, deep int) {
	if deep > mostDeep {
		g.r.unread(out.File, out.Line, "its commands are lists in lists, more than are followed")
		return
	}
	for _, item := range g.r.list(n) {
		item = follow(item)
		if item == nil || !g.r.spend(1) {
			return
		}
		if item.Kind == yaml.SequenceNode {
			if isReference(item) {
				from, file := g.referred(item, out.File, &Job{File: out.File, Line: lineOr(line, item.Line)})
				to := line
				if to == 0 && file != out.File {
					to = item.Line
				}
				g.script(out, from, to, secrets, deep+1)
				continue
			}
			g.script(out, item, line, secrets, deep+1)
			continue
		}
		step := Step{Line: lineOr(line, item.Line), Run: g.r.command(item), Secrets: secrets}
		if o := g.r.object(item); !o.empty() {
			step.Run, step.Uses = g.r.command(o.at["script"]), text(o.at["step"])
		}
		if step.Run != "" || step.Uses != "" {
			out.Steps = append(out.Steps, step)
		}
	}
}

func lineOr(given, own int) int {
	if given > 0 {
		return given
	}
	return own
}

// sources are the two ways a pipeline starts from code, with what is known of
// its variables then.
var sources = []map[string]string{
	{"$CI_PIPELINE_SOURCE": "push", "$CI_COMMIT_TAG": "", "$CI_MERGE_REQUEST_IID": "", "$CI_MERGE_REQUEST_ID": ""},
	{"$CI_PIPELINE_SOURCE": "merge_request_event", "$CI_COMMIT_TAG": "", "$CI_COMMIT_BRANCH": ""},
}

// whole tells which of the sources start a pipeline.
func (g *gitlabFile) whole() {
	at := &Job{File: g.file}
	workflow, _ := first(g.layers, "workflow")
	rules, _ := g.referred(g.r.get(workflow, "rules"), g.file, at)
	list := g.rules(rules, at, 0)
	for _, source := range sources {
		g.starts = append(g.starts, rules == nil || g.allows(list, source, ""))
	}
}

func (g *gitlabFile) auto(chain []layer, of *Job) bool {
	when, _ := g.value(chain, "when", of)
	asked, _ := first(chain, "rules")
	if asked == nil && (text(when) == "manual" || text(when) == "never") {
		return false
	}
	var list []*yaml.Node
	if asked != nil {
		if rules, _ := g.referred(asked, of.File, of); rules != nil {
			list = g.rules(rules, of, 0)
		} else {
			list = []*yaml.Node{nil}
		}
	}
	for i, source := range sources {
		switch {
		case !g.starts[i]:
		case asked != nil:
			if g.allows(list, source, text(when)) {
				return true
			}
		case g.old(chain, i == 1):
			return true
		}
	}
	return false
}

// rules is the list with what it refers to in place; nil stands for a rule
// that is not here.
func (g *gitlabFile) rules(n *yaml.Node, of *Job, deep int) (out []*yaml.Node) {
	for _, item := range g.r.list(n) {
		if !g.r.spend(1) {
			return append(out, nil)
		}
		item = follow(item)
		if item == nil || item.Kind != yaml.SequenceNode {
			out = append(out, item)
			continue
		}
		from, _ := g.referred(item, of.File, of)
		switch {
		case from == nil:
			out = append(out, nil)
		case deep >= mostDeep:
			g.r.unread(of.File, of.Line, "its rules are lists in lists, more than are followed")
			out = append(out, nil)
		default:
			out = append(out, g.rules(from, of, deep+1)...)
		}
	}
	return out
}

// allows goes through rules: the first that is met decides. One that may be
// met, or is not here, does not end the search.
func (g *gitlabFile) allows(rules []*yaml.Node, source map[string]string, when string) bool {
	look := func(name string) (string, bool) {
		text, ok := source[name]
		return text, ok
	}
	for _, n := range rules {
		if n == nil {
			return true // what cannot be told does not make it false
		}
		if !g.r.spend(1) {
			return false
		}
		o := g.r.object(n)
		met := yes
		if o.at["changes"] != nil || o.at["exists"] != nil {
			met = maybe
		}
		if cond := text(o.at["if"]); cond != "" {
			if !g.r.spend(forText(cond)) {
				return false
			}
			met = min(met, ask(cond, look))
		}
		if met == no {
			continue
		}
		how := text(o.at["when"])
		if how == "" {
			how = when
		}
		if how != "never" && how != "manual" {
			return true
		}
		if met == yes {
			return false
		}
	}
	return false
}

var notByCode = regexp.MustCompile(`^(?:tags|schedules|web|triggers|api|pipelines|chat|external)$`)

// old reads "only" and "except", which came before the rules.
func (g *gitlabFile) old(chain []layer, request bool) bool {
	refs := func(key string) ([]string, bool) {
		n, _ := first(chain, key)
		if n != nil && n.Kind == yaml.MappingNode { // without refs it says nothing of them
			n = g.r.get(n, "refs")
		}
		return g.r.strings(n), n != nil
	}
	forIt := func(ref string) bool {
		if ref == "merge_requests" || ref == "external_pull_requests" {
			return request
		}
		return !request && !notByCode.MatchString(ref)
	}
	if only, ok := refs("only"); ok {
		if !slices.ContainsFunc(only, forIt) {
			return false
		}
	} else if request {
		return false
	}
	except, _ := refs("except")
	return !slices.ContainsFunc(except, func(ref string) bool {
		return request && ref == "merge_requests" || !request && (ref == "branches" || ref == "pushes")
	})
}
