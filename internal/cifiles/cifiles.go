// Package cifiles reads what a project has set up to run by itself: the files
// of GitHub Actions, GitLab, Azure Pipelines, CircleCI and Jenkins, and the
// files containers are built and started from.
//
// It reads text only: nothing is run and nothing is asked of a server. What a
// file leaves to a place this program does not see (another repository, the
// settings of a server, a value counted during the run) is said in Unread and
// not guessed. Values that stand beside names (variables, passwords,
// parameters of an action) are not kept.
//
// The files may be made to keep a reader busy. What is looked at is counted,
// for a file and for all of them; where the count ends, or the context does,
// the rest is said not to be read.
package cifiles

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Step is one command of a job, or one ready-made action it uses.
type Step struct {
	Line int // in the file of its job
	// Run is the command. What is given to a variable or as a password in it
	// is replaced by "…"; it is meant to tell a build from a test, not to be
	// shown or sent anywhere.
	Run  string
	Uses string // as written
	// Secrets: a secret the file names is given to this step. The own token of
	// a GitHub job does not count, every action has it. GitLab and Azure give
	// secrets without naming them in the file: false says nothing there.
	Secrets bool
}

// Job is a part of the automatic check that runs on one kind of computer.
type Job struct {
	File, Name string // Name is the key of the job, not its title
	Line       int
	OS         []string // "linux", "windows", "macos"; empty when the file does not tell
	// Auto: it starts when code is sent or a merge is asked for. A condition
	// that cannot be told beforehand does not make it false.
	Auto bool
	// WriteAll: its token may write everything, by what the file says. When it
	// says nothing of that, the settings of the server decide and this is false.
	WriteAll bool
	// RightsUnsaid: no file says what its token may, so that the settings of the
	// server decide. Only when this and WriteAll are false is it limited by what
	// is written. The files of GitLab, Azure, CircleCI and Jenkins never say it.
	RightsUnsaid bool
	// ForeignCode: it runs the code of a merge request, which anybody can send,
	// with the rights and secrets of the project. Where that is likely and cannot
	// be told, it is false and Unread has the line. An action of others that
	// fetches such code by itself, with no sign of it in the file, is not seen.
	ForeignCode bool
	Steps       []Step // without those that are switched off for good
}

// Pipeline is all of it.
type Pipeline struct {
	Jobs   []Job
	Unread []string // "file:line: why", or "file: why"
}

const (
	mostBytes   = 1 << 20   // of a file
	mostAll     = 8 << 20   // of all files
	mostWork    = 200_000   // what is looked at in a file; a list named twice counts twice
	mostWorkAll = 5_000_000 // in all files together
	mostLook    = 4 << 10   // how much of a name or a condition is looked at
	mostSteps   = 100_000   // in all files
	mostDeep    = 10        // files that name files
	longName    = 500       // no name of a job, a label or a system is longer
)

// Read reads the files that set up an automatic check; files are by their path
// from the root of the project, with "/". Others in the map are looked at only
// when one of these names them.
func Read(ctx context.Context, files map[string][]byte) Pipeline {
	return newReader(ctx, files).pipeline()
}

func (r *reader) pipeline() Pipeline {
	files := r.files
	r.workflows()
	for _, file := range slices.Sorted(maps.Keys(files)) {
		var one func(string)
		switch base := path.Base(file); {
		case file == ".gitlab-ci.yml" || file == ".gitlab-ci.yaml":
			one = r.gitlab
		case file == ".circleci/config.yml" || file == ".circleci/config.yaml":
			one = r.circle
		case !strings.Contains(file, "/") && azureName.MatchString(file):
			one = r.azure
		case base == "Jenkinsfile" || strings.HasPrefix(base, "Jenkinsfile.") && !strings.HasSuffix(base, ".md"):
			one = r.jenkins
		default:
			continue
		}
		if r.begin(mostWork) {
			one(file)
		}
		r.outOfWork(file)
	}
	return r.done()
}

var azureName = regexp.MustCompile(`^\.?azure-pipelines?(?:[.-][\w.-]+)?\.ya?ml$`)

// reader reads files and keeps what it learned of their parts, so that a part
// named in a thousand places costs once.
type reader struct {
	ctx    context.Context
	all    int // work that is left for all files
	worked int // what was looked at so far
	looked int // the same when the context was asked last
	files  map[string][]byte
	size   int
	left   int // work that is left for the file read now
	docs   map[string]*yaml.Node
	parts  map[*yaml.Node]*object
	secret map[*yaml.Node]bool
	texts  map[*yaml.Node]string
	out    Pipeline
	steps  int
	notes  []note
	said   map[note]bool
}

// note is one thing that is not known; line 0 is the whole file.
type note struct {
	file string
	line int
	why  string
}

func newReader(ctx context.Context, files map[string][]byte) *reader {
	return &reader{ctx: ctx, all: mostWorkAll, files: files, left: mostWork, docs: map[string]*yaml.Node{}, parts: map[*yaml.Node]*object{},
		secret: map[*yaml.Node]bool{}, texts: map[*yaml.Node]string{}, said: map[note]bool{}}
}

func (r *reader) unread(file string, line int, why string) {
	if n := (note{file, line, why}); !r.said[n] {
		r.said[n] = true
		r.notes = append(r.notes, n)
	}
}

// missing says that something is not there. Where the work has ended it may be
// there and was not looked at: that is said for the whole file.
func (r *reader) missing(file string, line int, why string) {
	if r.left > 0 {
		r.unread(file, line, why)
	}
}

// add keeps a job, unless there are too many already.
func (r *reader) add(j Job) {
	if path.Dir(j.File) != ".github/workflows" {
		j.RightsUnsaid = true
	}
	if r.steps += 1 + len(j.Steps); r.steps > mostSteps {
		r.left = 0
		return
	}
	r.out.Jobs = append(r.out.Jobs, j)
}

// done gives what was read, in the order of files and lines.
func (r *reader) done() Pipeline {
	slices.SortStableFunc(r.out.Jobs, func(a, b Job) int {
		return cmp.Or(strings.Compare(a.File, b.File), a.Line-b.Line)
	})
	slices.SortStableFunc(r.notes, func(a, b note) int {
		return cmp.Or(strings.Compare(a.file, b.file), a.line-b.line)
	})
	for _, n := range r.notes {
		where := show(n.file)
		if n.line > 0 {
			where = fmt.Sprintf("%s:%d", where, n.line)
		}
		r.out.Unread = append(r.out.Unread, where+": "+n.why)
	}
	return r.out
}

// show is a name out of a file for a line of text.
func show(name string) string {
	name = name[:min(len(name), 1000)] // it may be there a thousand times
	name = strings.Map(func(c rune) rune {
		if c < ' ' || c == 0x7f {
			return '?'
		}
		return c
	}, name)
	if len(name) > 200 {
		name = strings.ToValidUTF8(name[:200], "") + "…"
	}
	return name
}

// begin starts a file with so much work, if there is any left.
func (r *reader) begin(work int) bool {
	r.left = work
	if r.all <= 0 || r.ctx.Err() != nil {
		r.left = 0
	}
	return r.left > 0
}

// spend reports whether there is work left for n more.
func (r *reader) spend(n int) bool {
	r.worked += n
	r.left -= n
	r.all -= n
	if r.all <= 0 {
		r.left = min(r.left, 0)
	} else if r.worked-r.looked > 4096 {
		r.looked = r.worked
		if r.ctx.Err() != nil {
			r.left = min(r.left, 0)
		}
	}
	return r.left > 0
}

// forText is how much work it is to look at a text.
func forText(s string) int { return 1 + len(s)/16 }

const (
	whyStopped = "it was stopped before all of it was read"
	whyTooMuch = "there is too much in it, not all is read"
)

func (r *reader) outOfWork(file string) {
	if r.left <= 0 {
		r.unread(file, 0, r.why())
	}
}

func (r *reader) why() string {
	if r.ctx.Err() != nil {
		return whyStopped
	}
	return whyTooMuch
}

var (
	errTooLarge = fmt.Errorf("larger than %d KiB", mostBytes>>10)
	errTooMuch  = errors.New("there are too many files before it")
	errEmpty    = errors.New("it is empty")
	atLine      = regexp.MustCompile(`line (\d+)`)
)

func (r *reader) bytes(file string) ([]byte, error) {
	data := r.files[file]
	if len(data) > mostBytes {
		return nil, errTooLarge
	}
	if r.size += len(data); r.size > mostAll {
		return nil, errTooMuch
	}
	return data, nil
}

// document is the file as YAML; nil when it cannot be read, which is said.
func (r *reader) document(file string) *yaml.Node {
	if doc, ok := r.docs[file]; ok {
		return doc
	}
	data, err := r.bytes(file)
	var doc *yaml.Node
	if err == nil {
		doc, err = parse(data)
	}
	if err != nil {
		r.unread(file, 0, err.Error())
	}
	r.docs[file] = doc
	r.twice(file, doc)
	return doc
}

const mostTwice = 20 // keys of one file that are told to stand twice

// twice says which keys stand more than once in one mapping. Most programs
// refuse such a file, others take the last one, as is done here.
func (r *reader) twice(file string, doc *yaml.Node) {
	if doc == nil {
		return
	}
	found := 0
	for next := []*yaml.Node{doc}; len(next) > 0; {
		n := next[len(next)-1]
		next = append(next[:len(next)-1], n.Content...) // an alias has none: what it names is met elsewhere
		if n.Kind != yaml.MappingNode {
			continue
		}
		seen := make(map[string]bool, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := follow(n.Content[i])
			if key == nil || key.Kind != yaml.ScalarNode || key.Value == "<<" {
				continue
			}
			if !seen[key.Value] {
				seen[key.Value] = true
				continue
			}
			if found++; found > mostTwice {
				r.unread(file, 0, "more keys stand twice in it")
				return
			}
			r.unread(file, n.Content[i].Line, "this key stands twice, and only the last one is read: "+show(key.Value))
		}
	}
}

// parse gives the first document of a file, or the one behind a header of
// GitLab. The error quotes nothing of the file.
func parse(data []byte) (doc *yaml.Node, err error) {
	defer func() {
		if recover() != nil { // the parser is not ours
			doc, err = nil, errors.New("this is not YAML that can be read")
		}
	}()
	d := yaml.NewDecoder(bytes.NewReader(data))
	for range 2 {
		var n yaml.Node
		switch err := d.Decode(&n); {
		case errors.Is(err, io.EOF):
			if doc == nil {
				return nil, errEmpty
			}
			return doc, nil
		case err != nil:
			if m := atLine.FindString(err.Error()); m != "" {
				return nil, fmt.Errorf("this is not YAML that can be read (%s)", m)
			}
			return nil, errors.New("this is not YAML that can be read")
		}
		if len(n.Content) == 0 {
			return nil, errEmpty
		}
		doc = n.Content[0]
		if doc.Kind != yaml.MappingNode || len(doc.Content) != 2 || doc.Content[0].Value != "spec" {
			break
		}
	}
	return doc, nil
}

// object is a mapping with what "<<" brings into it.
type object struct {
	node  *yaml.Node
	names []string
	keys  map[string]*yaml.Node
	at    map[string]*yaml.Node
}

func (o *object) empty() bool { return len(o.names) == 0 }

// line is where a key stands.
func (o *object) line(key string) int {
	if k := o.keys[key]; k != nil {
		return k.Line
	}
	return 0
}

func follow(n *yaml.Node) *yaml.Node {
	for range mostDeep {
		if n == nil || n.Kind != yaml.AliasNode {
			return n
		}
		n = n.Alias
	}
	return nil
}

// object gives an empty one for what is no mapping.
func (r *reader) object(n *yaml.Node) *object {
	n = follow(n)
	if o, ok := r.parts[n]; ok {
		return o
	}
	o := &object{node: n, keys: map[string]*yaml.Node{}, at: map[string]*yaml.Node{}}
	if n == nil || n.Kind != yaml.MappingNode {
		return o
	}
	r.parts[n] = o // before its parts: one of them may be itself
	add := func(name string, key, value *yaml.Node) {
		r.spend(len(name) / 16)
		if _, ok := o.at[name]; !ok {
			o.names = append(o.names, name)
		}
		o.keys[name], o.at[name] = key, value
	}
	var others []*yaml.Node
	for i := 0; i+1 < len(n.Content) && r.spend(1); i += 2 {
		if key := follow(n.Content[i]); key != nil && key.Kind == yaml.ScalarNode {
			if key.Value == "<<" {
				others = append(others, r.list(n.Content[i+1])...)
				continue
			}
			add(key.Value, key, n.Content[i+1])
		}
	}
	for _, other := range others {
		from := r.object(other)
		for _, name := range from.names {
			if !r.spend(1) {
				return o
			}
			if _, ok := o.at[name]; !ok {
				add(name, from.keys[name], from.at[name])
			}
		}
	}
	return o
}

func (r *reader) get(n *yaml.Node, keys ...string) *yaml.Node {
	for _, key := range keys {
		n = r.object(n).at[key]
	}
	return follow(n)
}

// list is a list, or the one thing that stands in place of it.
func (r *reader) list(n *yaml.Node) []*yaml.Node {
	n = follow(n)
	if n == nil || n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return nil
	}
	if n.Kind == yaml.SequenceNode {
		return n.Content
	}
	return []*yaml.Node{n}
}

// text is a plain value, "" for anything else.
func text(n *yaml.Node) string {
	if n = follow(n); n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return ""
	}
	return n.Value
}

// strings are the names in a list.
func (r *reader) strings(n *yaml.Node) (out []string) {
	for _, item := range r.list(n) {
		if !r.spend(1) {
			break
		}
		if s := text(item); s != "" && len(s) <= longName {
			out = append(out, s)
		}
	}
	return out
}

// command is a command without the values in it.
func (r *reader) command(n *yaml.Node) string {
	n = follow(n)
	if s, ok := r.texts[n]; ok {
		return s
	}
	s := strings.TrimRight(text(n), "\r\n")
	if !r.spend(forText(s)) {
		return ""
	}
	s = hide(s)
	r.texts[n] = s
	return s
}
