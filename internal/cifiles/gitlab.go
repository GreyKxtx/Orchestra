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
	r      *reader
	layers []layer // the first that has a key wins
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
	g := gitlabFile{r: r}
	g.include(file, doc, 0)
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
		r.unread(file, 0, "it has no jobs")
	}
}

// include adds a file and then what it includes: what the file says itself
// goes before.
func (g *gitlabFile) include(file string, doc *yaml.Node, deep int) {
	top := g.r.object(doc)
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
		name := strings.TrimPrefix(path.Clean("/"+local), "/")
		_, here := g.r.files[name]
		switch {
		case local == "":
			g.r.unread(file, n.Line, "it includes a file that is not of this project")
		case !here:
			g.r.unread(file, n.Line, "a file it includes is not here: "+show(name))
		case deep >= mostDeep || slices.ContainsFunc(g.layers, func(l layer) bool { return l.file == name }):
		default:
			if doc := g.r.document(name); doc != nil {
				g.include(name, doc, deep+1)
			}
		}
	}
}

// chain is a job and what it extends, nearest first.
func (g *gitlabFile) chain(name string, deep int) (out []layer) {
	if deep > mostDeep || !g.r.spend(1) {
		return nil
	}
	for _, l := range g.layers {
		if n := l.top.at[name]; n != nil {
			out = append(out, layer{l.file, g.r.object(n)})
		}
	}
	parents, _ := first(out, "extends")
	names := g.r.strings(parents)
	for i := range names {
		out = append(out, g.chain(names[len(names)-1-i], deep+1)...)
	}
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

// orDefault looks at what all jobs have when the job does not say.
func (g *gitlabFile) orDefault(chain []layer, key string) (*yaml.Node, string) {
	if n, file := first(chain, key); n != nil {
		return n, file
	}
	for _, l := range g.layers {
		if n := g.r.get(l.top.at["default"], key); n != nil {
			return n, l.file
		}
	}
	return first(g.layers, key)
}

func (g *gitlabFile) job(l layer, name string) {
	r := g.r
	chain := g.chain(name, 0)
	out := Job{File: l.file, Name: name, Line: l.top.line(name)}
	parents, _ := first(chain, "extends")
	for _, parent := range r.strings(parents) {
		if len(g.chain(parent, mostDeep)) == 0 && r.left > 0 {
			r.unread(l.file, out.Line, "it extends a job that is not here: "+show(parent))
		}
	}
	if trigger, _ := first(chain, "trigger"); trigger != nil {
		r.unread(l.file, out.Line, "it starts another pipeline, which is not read")
		return
	}
	secrets, _ := first(chain, "secrets")
	for _, key := range []string{"before_script", "script", "run", "after_script"} {
		var n *yaml.Node
		var file string
		if key == "script" || key == "run" {
			n, file = first(chain, key)
		} else {
			n, file = g.orDefault(chain, key)
		}
		line := 0
		if file != l.file {
			line = out.Line
		}
		g.script(&out, n, line, !r.object(secrets).empty(), 0)
	}
	if len(out.Steps) == 0 {
		return
	}
	var names []string
	tags, _ := g.orDefault(chain, "tags")
	names = append(names, strings.Join(r.strings(tags), " "))
	if system(names[0]) == "" {
		image, _ := g.orDefault(chain, "image")
		if s := text(image) + text(r.get(image, "name")); s != "" {
			names = []string{s}
			if system(s) != "windows" { // a container of any other name
				names = []string{"linux"}
			}
		}
	}
	out.OS, _ = systemsOf(names)
	out.Auto = g.auto(chain)
	r.add(out)
}

// script adds the lines of a script; line is given when they stand in another
// file or in another job.
func (g *gitlabFile) script(out *Job, n *yaml.Node, line int, secrets bool, deep int) {
	if deep > mostDeep {
		return
	}
	for _, item := range g.r.list(n) {
		item = follow(item)
		if item == nil || !g.r.spend(1) {
			return
		}
		if item.Kind == yaml.SequenceNode {
			if item.Tag == "!reference" {
				if at := g.r.strings(item); len(at) == 2 {
					from, file := first(g.chain(at[0], 0), at[1])
					if to := line; from != nil {
						if to == 0 && file != out.File {
							to = item.Line
						}
						g.script(out, from, to, secrets, deep+1)
						continue
					}
				}
				g.r.unread(out.File, lineOr(line, item.Line), "it takes lines from a place that is not here")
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

func (g *gitlabFile) auto(chain []layer) bool {
	when, _ := first(chain, "when")
	rules, _ := first(chain, "rules")
	if rules == nil && (text(when) == "manual" || text(when) == "never") {
		return false
	}
	workflow, _ := first(g.layers, "workflow")
	for i, source := range sources {
		if whole := g.r.get(workflow, "rules"); whole != nil && !g.allows(whole, source, "") {
			continue
		}
		if rules != nil {
			if g.allows(rules, source, text(when)) {
				return true
			}
			continue
		}
		if g.old(chain, i == 1) {
			return true
		}
	}
	return false
}

// allows goes through rules: the first that is met decides. One that may be
// met does not end the search.
func (g *gitlabFile) allows(rules *yaml.Node, source map[string]string, when string) bool {
	look := func(name string) (string, bool) {
		text, ok := source[name]
		return text, ok
	}
	for _, n := range g.r.list(rules) {
		o := g.r.object(n)
		met := yes
		if o.at["changes"] != nil || o.at["exists"] != nil {
			met = maybe
		}
		if cond := text(o.at["if"]); cond != "" {
			if !g.r.spend(1 + len(cond)/16) {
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
		if n != nil && n.Kind == yaml.MappingNode {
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
