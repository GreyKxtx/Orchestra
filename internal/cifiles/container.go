package cifiles

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Container is one file containers are built from, with its stages, or started
// from, with the lines where they get the rights of the computer.
type Container struct {
	File       string
	Stages     []Stage // of a Dockerfile
	Privileged []int   // lines of a compose file
	HostSocket []int   // lines where the control socket of the containers is handed in
	Unread     string  // why the file is not read, or not to its end
}

// Stage is a part of a Dockerfile from one FROM to the next.
type Stage struct {
	Line int
	Name string // "" when it has none
	// User is the last one set, as written: it may be a variable. A stage built
	// on an earlier one has its user, and one on an image whose tag says so has
	// "nonroot". "" says that this file sets none; the image may.
	User string
	Last bool // the one that is built when none is asked for
}

var (
	buildName   = regexp.MustCompile(`(?i)^(?:(?:dockerfile|containerfile)(?:[.-][\w.-]+)?|[\w.-]+\.(?:dockerfile|containerfile))$`)
	noBuildName = regexp.MustCompile(`(?i)\.(?:md|txt|dockerignore|go|py|[cm]?[jt]sx?|rb|rs|java|sh|html|png|svg)$`)
	composeName = regexp.MustCompile(`(?i)^(?:docker-|podman-)?compose(?:[.-][\w.-]+)?\.ya?ml$`)
)

// Containers reads the files of containers in any folder, by path.
func Containers(files map[string][]byte) []Container {
	r := newReader(files)
	var out []Container
	for _, file := range slices.Sorted(maps.Keys(files)) {
		c := Container{File: file}
		switch base := path.Base(file); {
		case composeName.MatchString(base):
			r.left = mostWork
			r.compose(&c)
			if r.left <= 0 {
				c.Unread = "there is too much in it, not all is read"
			}
		case buildName.MatchString(base) && !noBuildName.MatchString(base):
			if data, err := r.bytes(file); err != nil {
				c.Unread = err.Error()
			} else {
				c.build(string(data))
			}
		default:
			continue
		}
		out = append(out, c)
	}
	return out
}

var (
	escapeLine = regexp.MustCompile("(?i)^#\\s*escape\\s*=\\s*([\\\\`])\\s*$")
	hereText   = regexp.MustCompile(`<<(-?)(?:"([\w.-]+)"|'([\w.-]+)'|([A-Za-z_][\w.-]*))`)
)

const mostHere = 100 // texts inside one command

// build reads a Dockerfile.
func (c *Container) build(src string) {
	src = strings.TrimPrefix(src, "\ufeff")
	escape := `\`
	var command strings.Builder
	begins := 0 // the line of the command
	type here struct {
		end  string
		tabs bool
	}
	var texts []here
	number, head := 0, true
	for raw := range strings.Lines(src) {
		number++
		line := strings.TrimRight(raw, "\r\n")
		if len(texts) > 0 {
			if t := texts[0]; line == t.end || t.tabs && strings.TrimLeft(line, "\t") == t.end {
				texts = texts[1:]
			}
			continue
		}
		bare := strings.TrimSpace(line)
		if head {
			if m := escapeLine.FindStringSubmatch(bare); m != nil {
				escape = m[1]
			}
			head = strings.HasPrefix(bare, "#")
		}
		if bare == "" || strings.HasPrefix(bare, "#") {
			continue
		}
		if command.Len() == 0 {
			begins = number
		}
		if part, more := strings.CutSuffix(bare, escape); more {
			command.WriteString(part + " ")
			continue
		}
		command.WriteString(bare)
		whole := command.String()
		command.Reset()
		word, rest, _ := strings.Cut(whole, " ")
		switch word = strings.ToUpper(strings.TrimSpace(word)); word {
		case "RUN", "COPY", "ADD":
			for _, m := range hereText.FindAllStringSubmatch(rest, mostHere) {
				texts = append(texts, here{m[2] + m[3] + m[4], m[1] == "-"})
			}
		default:
			c.command(word, strings.Fields(strings.ReplaceAll(rest, "\t", " ")), begins)
		}
	}
	if command.Len() > 0 {
		word, rest, _ := strings.Cut(command.String(), " ")
		c.command(strings.ToUpper(word), strings.Fields(rest), begins)
	}
	switch {
	case len(texts) > 0:
		c.Unread = "a text in it has no end"
	case len(c.Stages) == 0:
		c.Unread = "it has no FROM"
	default:
		c.Stages[len(c.Stages)-1].Last = true
	}
}

func (c *Container) command(word string, args []string, line int) {
	switch word {
	case "FROM":
		args = slices.DeleteFunc(args, func(a string) bool { return strings.HasPrefix(a, "--") })
		if len(args) == 0 {
			return
		}
		s := Stage{Line: line}
		if len(args) > 2 && strings.EqualFold(args[1], "as") {
			s.Name = args[2]
		}
		for _, before := range c.Stages {
			if before.Name != "" && strings.EqualFold(before.Name, args[0]) {
				s.User = before.User
			}
		}
		if _, tag, ok := strings.Cut(path.Base(args[0]), ":"); ok && s.User == "" && strings.Contains(tag, "nonroot") {
			s.User = "nonroot"
		}
		c.Stages = append(c.Stages, s)
	case "USER":
		if len(c.Stages) > 0 && len(args) > 0 {
			c.Stages[len(c.Stages)-1].User = args[0]
		}
	}
}

// hostSocket is the socket that rules all containers of a computer.
var hostSocket = regexp.MustCompile(`(?i)(?:/(?:docker|podman|containerd|crio)\.sock|[\\/]pipe[\\/]docker_engine)(?::|$)`)

func (r *reader) compose(c *Container) {
	doc := r.document(c.File)
	if doc == nil {
		c.Unread = r.notes[len(r.notes)-1].why
		return
	}
	services := r.object(r.get(doc, "services"))
	if services.empty() {
		c.Unread = "it has no services"
		return
	}
	for _, name := range services.names {
		if !r.spend(1) {
			return
		}
		service := r.object(services.at[name])
		if n := follow(service.at["privileged"]); text(n) == "true" {
			c.Privileged = append(c.Privileged, service.line("privileged"))
		}
		for _, n := range r.list(service.at["volumes"]) {
			if n = follow(n); n == nil || !r.spend(1) {
				continue
			}
			from := n
			if n.Kind == yaml.MappingNode {
				from = r.get(n, "source")
			}
			if hostSocket.MatchString(text(from)) {
				c.HostSocket = append(c.HostSocket, from.Line)
			}
		}
	}
	for _, lines := range []*[]int{&c.Privileged, &c.HostSocket} {
		slices.Sort(*lines)
		*lines = slices.Compact(*lines) // one line that several services share
	}
}
