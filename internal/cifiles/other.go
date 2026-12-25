package cifiles

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// azurePipeline is azure-pipelines.yml with the templates of the project.
type azurePipeline struct {
	r    *reader
	file string
	auto bool
	jobs int
	said bool // something that may hold jobs is said not to be read
}

func (r *reader) azure(file string) {
	doc := r.document(file)
	if doc == nil {
		return
	}
	top := r.object(doc)
	trigger, pr := follow(top.at["trigger"]), follow(top.at["pr"])
	how := r.object(trigger)
	tagsOnly := how.at["tags"] != nil && how.at["branches"] == nil && how.at["paths"] == nil
	a := azurePipeline{r: r, file: file, auto: text(trigger) != "none" && !tagsOnly || pr != nil && text(pr) != "none"}
	switch {
	case a.auto:
	case tagsOnly:
		r.unread(file, top.line("trigger"), "it is started by tags; whether by other code too cannot be told")
	case pr == nil:
		r.unread(file, top.line("trigger"), "whether it starts for a merge request is set on the server")
	}
	if !a.auto && r.get(top.at["resources"], "pipelines") != nil {
		r.unread(file, top.line("resources"), "it may start after another pipeline; whether code that is sent starts that one is not told here")
	}
	a.level(top, top, "", 0, 0)
	if text(r.get(doc, "extends", "template")) != "" {
		r.unread(file, top.line("extends"), "it is built from a template, which is not read")
	} else if a.jobs == 0 && !a.said {
		r.missing(file, 0, "it has no jobs")
	}
}

// level reads stages, jobs or steps, whichever the part has.
func (a *azurePipeline) level(o, above *object, name string, line, deep int) {
	pool := o
	if o.at["pool"] == nil {
		pool = above
	}
	switch {
	case o.at["stages"] != nil:
		for _, stage := range a.items(o.at["stages"], 0, 0) {
			if s := a.r.object(stage.node); stage.from == "" && text(s.at["condition"]) != "false" {
				a.level(s, pool, "", 0, deep+1)
			} else {
				a.template(stage, pool, deep)
			}
		}
	case o.at["jobs"] != nil:
		for _, job := range a.items(o.at["jobs"], 0, 0) {
			s := a.r.object(job.node)
			if job.from != "" {
				a.template(job, pool, deep)
				continue
			}
			key := "job"
			if s.at["deployment"] != nil {
				key = "deployment"
			}
			a.job(s, pool, text(s.at[key]), job.node.Line)
		}
	case o.at["steps"] != nil:
		a.job(o, pool, name, o.line("steps"))
	case deep > 0 && o.at["extends"] == nil:
		a.said = true
		a.r.missing(a.file, lineOf(o.node), "no stages, jobs or steps are found here")
	}
}

// item is an entry of a list, with those under a "${{ if }}" in its place;
// from is the template that stands there instead. What is handed in from outside
// is said; line is given when the list stands in another file.
type item struct {
	node *yaml.Node
	from string
}

func (a *azurePipeline) items(list *yaml.Node, line, deep int) (out []item) {
	for _, n := range a.r.list(list) {
		n = follow(n)
		if n == nil || !a.r.spend(1) {
			return out
		}
		if n.Kind != yaml.MappingNode {
			a.said = true
			a.r.missing(a.file, lineOr(line, n.Line), "what stands here is made or handed in from another place, and is not read")
			continue
		}
		o := a.r.object(n)
		if len(o.names) > 0 && strings.HasPrefix(o.names[0], "${{") {
			if deep >= mostDeep {
				a.said = true
				a.r.unread(a.file, lineOr(line, n.Line), "it has conditions in conditions, more than are followed")
				continue
			}
			for _, name := range o.names {
				out = append(out, a.items(o.at[name], line, deep+1)...)
			}
			continue
		}
		out = append(out, item{n, text(o.at["template"])})
	}
	return out
}

// open gives a template of this project.
func (a *azurePipeline) open(it item, deep int) *object {
	name, other, _ := strings.Cut(it.from, "@")
	at := strings.TrimPrefix(path.Clean("/"+path.Join(path.Dir(a.file), name)), "/")
	if strings.HasPrefix(name, "/") {
		at = strings.TrimPrefix(path.Clean(name), "/")
	}
	_, here := a.r.files[at]
	switch {
	case it.from == "" || a.r.left <= 0:
	case deep > mostDeep:
		a.r.unread(a.file, it.node.Line, "it uses templates in templates, more than are followed")
	case other != "" && other != "self":
		a.r.unread(a.file, it.node.Line, "it uses a template of another repository: "+show(it.from))
	case !here:
		a.r.unread(a.file, it.node.Line, "the template it uses is not here: "+show(it.from))
	default:
		return a.r.object(a.r.document(at))
	}
	return nil
}

// template reads the stages or jobs of a template; they belong to its file.
func (a *azurePipeline) template(it item, pool *object, deep int) {
	o := a.open(it, deep)
	if o == nil {
		return
	}
	// The path of a template in a template is taken from the first one's folder.
	name, _, _ := strings.Cut(it.from, "@")
	in := azurePipeline{r: a.r, auto: a.auto, file: strings.TrimPrefix(path.Clean("/"+path.Join(path.Dir(a.file), name)), "/")}
	if strings.HasPrefix(name, "/") {
		in.file = strings.TrimPrefix(path.Clean(name), "/")
	}
	in.level(o, pool, "", 0, deep+1)
	a.jobs += in.jobs
	a.said = a.said || in.said
}

func (a *azurePipeline) job(o, above *object, name string, line int) {
	a.jobs++
	out := Job{File: a.file, Name: name, Line: line, Auto: a.auto && text(o.at["condition"]) != "false"}
	pool := o.at["pool"]
	if pool == nil {
		pool = above.at["pool"]
	}
	image := text(a.r.get(pool, "vmImage"))
	matrix := a.r.object(a.r.get(o.node, "strategy", "matrix"))
	names := []string{image}
	if variable, ok := strings.CutPrefix(image, "$("); ok {
		names = nil
		for _, one := range matrix.names {
			if !a.r.spend(1) {
				return
			}
			names = append(names, text(a.r.get(matrix.at[one], strings.TrimSuffix(variable, ")"))))
		}
	}
	var known bool
	if out.OS, known = systemsOf(names); !known && len(out.OS) > 0 {
		a.r.unread(a.file, line, "not every system this job runs on can be told")
	}
	a.steps(&out, o.at["steps"], 0, 0)
	for _, way := range []string{"runOnce", "rolling", "canary"} {
		how := a.r.object(a.r.get(o.node, "strategy", way))
		for _, part := range []string{"preDeploy", "deploy", "routeTraffic", "postRouteTraffic"} {
			a.steps(&out, a.r.get(how.at[part], "steps"), 0, 0)
		}
	}
	a.r.add(out)
}

func (a *azurePipeline) steps(out *Job, list *yaml.Node, line, deep int) {
	for _, it := range a.items(list, line, 0) {
		at := lineOr(line, it.node.Line)
		if it.from != "" {
			it.node = &yaml.Node{Line: at}
			if o := a.open(it, deep); o != nil {
				a.steps(out, o.at["steps"], at, deep+1)
			}
			continue
		}
		o := a.r.object(it.node)
		if enabled := text(o.at["enabled"]); enabled == "false" || text(o.at["condition"]) == "false" {
			continue
		}
		step := Step{Line: at, Uses: text(o.at["task"])}
		for _, shell := range []string{"script", "bash", "pwsh", "powershell"} {
			if o.at[shell] != nil {
				step.Run = a.r.command(o.at[shell])
			}
		}
		if step.Run != "" || step.Uses != "" {
			out.Steps = append(out.Steps, step)
		} else if !slices.ContainsFunc(azureOwn, func(key string) bool { return o.at[key] != nil }) {
			a.r.missing(a.file, at, "what this step does is not known")
		}
	}
}

// azureOwn are the steps of Azure that run nothing of the project.
var azureOwn = []string{"checkout", "publish", "download", "downloadBuild", "getPackage", "reviewApp"}

// circle reads .circleci/config.yml.
func (r *reader) circle(file string) {
	doc := r.document(file)
	if doc == nil {
		return
	}
	top := r.object(doc)
	jobs := r.object(top.at["jobs"])
	if text(top.at["setup"]) == "true" {
		r.unread(file, top.line("setup"), "the rest of it is made during the run")
	}
	if jobs.empty() && r.object(top.at["workflows"]).empty() {
		r.missing(file, 0, "it has no jobs")
		return
	}
	auto, secrets := map[string]bool{}, map[string]bool{}
	flows := r.object(top.at["workflows"])
	if flows.empty() {
		auto["build"] = true
	}
	for _, name := range flows.names {
		if name != "version" && r.spend(1) {
			r.circleFlow(file, r.object(flows.at[name]), flows.line(name), jobs, auto, secrets)
		}
	}
	for _, name := range jobs.names {
		job := r.object(jobs.at[name])
		if !r.spend(1) {
			break
		}
		if job.empty() {
			r.missing(file, jobs.line(name), "this is no job")
			continue
		}
		out := Job{File: file, Name: name, Line: jobs.line(name), Auto: auto[name], OS: r.circleSystem(top, job)}
		r.circleSteps(&out, top, job.at["steps"], 0, secrets[name], 0)
		r.add(out)
	}
}

func (r *reader) circleFlow(file string, flow *object, line int, jobs *object, auto, secrets map[string]bool) {
	byCode := flow.at["triggers"] == nil
	for _, key := range []string{"when", "unless"} {
		n := follow(flow.at[key])
		switch {
		case n == nil:
		case key == "when" && text(n) == "false", key == "unless" && text(n) == "true":
			byCode = false
		case text(n) != "true" && text(n) != "false":
			r.unread(file, line, "whether it starts is told by a condition that is not read")
		}
	}
	type use struct {
		job   string
		off   bool
		needs []string
	}
	uses := map[string]use{}
	var order []string
	for _, n := range r.list(flow.at["jobs"]) {
		n = follow(n)
		if n == nil || !r.spend(1) {
			return
		}
		name, how := text(n), &object{}
		if o := r.object(n); len(o.names) == 1 {
			name, how = o.names[0], r.object(o.at[o.names[0]])
		}
		u := use{job: name, needs: r.strings(how.at["requires"])}
		as := name
		if own := text(how.at["name"]); own != "" {
			as = own
		}
		if text(how.at["type"]) == "approval" {
			u.off = true // a person lets it go on
		} else if jobs.at[name] == nil {
			r.unread(file, n.Line, "it runs a job that is not here: "+show(name))
		}
		if ignored := r.strings(r.get(how.at["filters"], "branches", "ignore")); slices.Contains(ignored, "/.*/") {
			u.off = true
		}
		if len(r.strings(how.at["context"])) > 0 {
			secrets[name] = true
		}
		if _, ok := uses[as]; !ok {
			order = append(order, as)
		}
		uses[as] = u
	}
	state := map[string]bool{}
	var runs func(as string, deep int) bool
	runs = func(as string, deep int) bool {
		if known, ok := state[as]; ok {
			return known
		}
		u, ok := uses[as]
		state[as] = false // one that waits for itself
		on := !ok || !u.off
		for _, need := range u.needs {
			on = on && deep < 1000 && r.spend(1) && runs(need, deep+1)
		}
		state[as] = on
		return on
	}
	for _, as := range order {
		if byCode && runs(as, 0) {
			auto[uses[as].job] = true
		}
	}
}

func (r *reader) circleSystem(top, job *object) []string {
	for range 2 {
		switch {
		case job.at["docker"] != nil:
			return []string{"linux"}
		case job.at["macos"] != nil:
			return []string{"macos"}
		case job.at["machine"] != nil:
			found, _ := systemsOf([]string{text(r.get(job.at["machine"], "image"))})
			if text(job.at["machine"]) == "true" {
				found = []string{"linux"}
			}
			return found
		}
		name := text(job.at["executor"]) + text(r.get(job.at["executor"], "name"))
		own := r.get(top.at["executors"], name)
		if own == nil {
			found, _ := systemsOf([]string{name})
			return found
		}
		job = r.object(own)
	}
	return nil
}

// circleOwn are the steps of CircleCI that run nothing of the project.
var circleOwn = map[string]bool{
	"checkout": true, "setup_remote_docker": true, "save_cache": true, "restore_cache": true, "store_artifacts": true,
	"store_test_results": true, "persist_to_workspace": true, "attach_workspace": true, "add_ssh_keys": true,
}

func (r *reader) circleSteps(out *Job, top *object, list *yaml.Node, line int, secrets bool, deep int) {
	for _, n := range r.list(list) {
		n = follow(n)
		if n == nil || !r.spend(1) {
			return
		}
		if deep > mostDeep {
			r.unread(out.File, out.Line, "it uses commands in commands, more than are followed")
			return
		}
		step := Step{Line: lineOr(line, n.Line), Secrets: secrets}
		name := text(n)
		o := r.object(n)
		if len(o.names) > 0 {
			name = o.names[0]
		}
		if !r.spend(len(name) / 16) {
			return
		}
		own := r.get(top.at["commands"], name)
		switch {
		case name == "run" || name == "deploy" && own == nil:
			step.Run = r.command(o.at[name])
			if c := r.get(o.at[name], "command"); c != nil {
				step.Run = r.command(c)
			}
			if step.Run == "" {
				r.missing(out.File, step.Line, "this step has no command that can be read")
			}
		case name == "when" || name == "unless":
			r.circleSteps(out, top, r.get(o.at[name], "steps"), line, secrets, deep+1)
		case own != nil:
			r.circleSteps(out, top, r.get(own, "steps"), step.Line, secrets, deep+1)
		case strings.Contains(name, "/"):
			step.Uses = name
		case !circleOwn[name]:
			r.unread(out.File, step.Line, "it uses a command that is not here: "+show(name))
		}
		if step.Run != "" || step.Uses != "" {
			out.Steps = append(out.Steps, step)
		}
	}
}

// jenkins takes the commands out of a Jenkinsfile. It is a program: which of
// them run, and what starts it, cannot be told from the text.
func (r *reader) jenkins(file string) {
	data, err := r.bytes(file)
	if err != nil {
		r.unread(file, 0, err.Error())
		return
	}
	r.unread(file, 0, "what starts it is set on the server, and only its plain commands are read")
	var jobs []Job
	var systems []string
	secrets := false
	word := "" // the word a text would belong to
	line := 1
	for src := string(data); src != "" && r.spend(1); {
		token, kind := groovy(src)
		src = src[len(token):]
		at := line
		line += strings.Count(token, "\n")
		switch kind {
		case aText:
			body := strings.Trim(token, token[:1])
			switch word {
			case "stage":
				jobs = append(jobs, Job{File: file, Name: body, Line: at})
			case "label", "docker", "image":
				systems = append(systems, body)
			case "sh", "bat", "powershell", "pwsh":
				if len(jobs) == 0 {
					jobs = append(jobs, Job{File: file, Line: at})
				}
				j := &jobs[len(jobs)-1]
				j.Steps = append(j.Steps, Step{Line: at, Run: hide(strings.TrimSpace(body))})
			}
			word = ""
		case aWord:
			secrets = secrets || token == "credentials" || token == "withCredentials"
			if token != "script" || word == "" { // sh(script: '…')
				word = token
			}
		case aSign:
			if token != "(" && token != ":" && (token != "{" || word != "docker") {
				word = ""
			}
		}
	}
	found, _ := systemsOf(systems)
	for _, j := range jobs {
		if len(j.Steps) == 0 {
			continue
		}
		j.OS = found
		for i := range j.Steps {
			j.Steps[i].Secrets = secrets
		}
		r.add(j)
	}
}

const (
	nothing = iota // a note, or space
	aText
	aWord
	aSign
)

var aGroovyWord = regexp.MustCompile(`^[A-Za-z_]\w*`)

// groovy gives the next piece of a Jenkinsfile. What has no end goes to the
// end of the file.
func groovy(src string) (token string, kind int) {
	upTo := func(begin, end string) string {
		for i := len(begin); i < len(src); i++ {
			if src[i] == '\\' && end != "*/" && end != "\n" {
				i++
			} else if strings.HasPrefix(src[i:], end) {
				return src[:i+len(end)]
			}
		}
		return src
	}
	switch c := src[0]; {
	case strings.HasPrefix(src, "//"):
		return upTo("//", "\n"), nothing
	case strings.HasPrefix(src, "/*"):
		return upTo("/*", "*/"), nothing
	case strings.HasPrefix(src, `"""`), strings.HasPrefix(src, "'''"):
		return upTo(src[:3], src[:3]), aText
	case c == '"' || c == '\'':
		return upTo(src[:1], src[:1]), aText
	case c <= ' ':
		return src[:1], nothing
	}
	if word := aGroovyWord.FindString(src); word != "" {
		return word, aWord
	}
	return src[:1], aSign
}
