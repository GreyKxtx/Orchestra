package cifiles

import (
	"context"
	"fmt"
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
	// HostSocket are the lines where the control socket of the containers is
	// handed in, or a folder it lies in.
	HostSocket []int
	// Unread is what was not read or not understood, and "" when there is no
	// such thing. A value from outside whose default is no danger counts too.
	Unread string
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

// say adds to what is not known; line 0 is the whole file.
func (c *Container) say(line int, why string) {
	switch had := strings.Count(c.Unread, "; "); {
	case had > 20:
		return
	case had == 20:
		why = "and more of that kind"
	case line > 0:
		why = fmt.Sprintf("line %d: %s", line, why)
	}
	if c.Unread != "" {
		c.Unread += "; "
	}
	c.Unread += why
}

var (
	buildName   = regexp.MustCompile(`(?i)^(?:(?:dockerfile|containerfile)(?:[.-][\w.-]+)?|[\w.-]+\.(?:dockerfile|containerfile))$`)
	noBuildName = regexp.MustCompile(`(?i)\.(?:md|txt|dockerignore|go|py|[cm]?[jt]sx?|rb|rs|java|sh|html|png|svg)$`)
	composeName = regexp.MustCompile(`(?i)^(?:docker-|podman-)?compose(?:[.-][\w.-]+)?\.ya?ml$`)
)

// Containers reads the files of containers in any folder, by path.
func Containers(ctx context.Context, files map[string][]byte) []Container {
	return newReader(ctx, files).containers()
}

func (r *reader) containers() []Container {
	files := r.files
	var out []Container
	for _, file := range slices.Sorted(maps.Keys(files)) {
		c := Container{File: file}
		switch base := path.Base(file); {
		case composeName.MatchString(base):
			if r.begin(mostWork) {
				r.compose(&c)
			}
			if r.left <= 0 {
				c.say(0, r.why())
			}
		case buildName.MatchString(base) && !noBuildName.MatchString(base):
			if data, err := r.bytes(file); err != nil {
				c.say(0, err.Error())
			} else if !r.begin(mostBytes) {
				c.say(0, r.why())
			} else {
				r.build(&c, string(data))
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
	hereText   = regexp.MustCompile(`(?:^|[^<])<<(-?)(?:"([\w.-]+)"|'([\w.-]+)'|([A-Za-z_][\w.-]*))`)
	firstWord  = regexp.MustCompile(`^\S+`)
)

const mostHere = 100 // texts inside one command

// builder reads a Dockerfile.
type builder struct {
	*Container
	r     *reader
	users map[string]string // of the stages by their names
}

func (r *reader) build(of *Container, src string) {
	c := builder{of, r, map[string]string{}}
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
		if number++; !r.spend(1) {
			c.say(0, r.why())
			return
		}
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
		word := firstWord.FindString(whole)
		rest := whole[len(word):]
		switch word = strings.ToUpper(word); word {
		case "RUN", "COPY", "ADD":
			for _, m := range hereText.FindAllStringSubmatch(rest, mostHere) {
				texts = append(texts, here{m[2] + m[3] + m[4], m[1] == "-"})
			}
		default:
			c.command(word, strings.Fields(rest), begins)
		}
	}
	if command.Len() > 0 {
		if words := strings.Fields(command.String()); len(words) > 0 {
			c.command(strings.ToUpper(words[0]), words[1:], begins)
		}
	}
	switch {
	case len(texts) > 0:
		c.say(0, "a text in it has no end")
	case len(c.Stages) == 0:
		c.say(0, "it has no FROM")
	default:
		c.Stages[len(c.Stages)-1].Last = true
	}
}

func (c *builder) command(word string, args []string, line int) {
	switch word {
	case "FROM":
		args = slices.DeleteFunc(args, func(a string) bool { return strings.HasPrefix(a, "--") })
		if len(args) == 0 {
			c.say(line, "this FROM names nothing")
			return
		}
		if n := len(c.Stages); n > 0 && c.Stages[n-1].Name != "" {
			c.users[strings.ToLower(c.Stages[n-1].Name)] = c.Stages[n-1].User
		}
		s := Stage{Line: line}
		if len(args) > 2 && strings.EqualFold(args[1], "as") {
			s.Name = args[2]
		}
		if user, ok := c.users[strings.ToLower(args[0])]; ok {
			s.User = user
		}
		if _, tag, ok := strings.Cut(path.Base(args[0]), ":"); ok && s.User == "" && strings.Contains(tag, "nonroot") {
			s.User = "nonroot"
		}
		c.Stages = append(c.Stages, s)
	case "USER":
		if len(c.Stages) > 0 && len(args) > 0 {
			c.Stages[len(c.Stages)-1].User = args[0]
		}
	case "RUN", "COPY", "ADD", "ARG", "CMD", "ENTRYPOINT", "ENV", "EXPOSE", "HEALTHCHECK", "LABEL", "MAINTAINER", "ONBUILD",
		"SHELL", "STOPSIGNAL", "VOLUME", "WORKDIR":
	default:
		c.say(line, "this is no instruction that is known")
	}
}

// hostSocket is the socket that rules all containers of a computer.
var hostSocket = regexp.MustCompile(`(?i)(?:/(?:docker|podman|containerd|crio)\.sock|[\\/]pipe[\\/]docker_engine)(?::|\}|$)|^(?:/|/var/run/?|/run/?)(?::|$)`)

// isOn is what compose makes of a value; known is false when it comes from
// outside or is nothing of the kind.
func isOn(n *yaml.Node) (on, known bool) {
	n = follow(n)
	if n == nil || n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return false, true
	}
	if n.Kind != yaml.ScalarNode {
		return false, false
	}
	value, outside := n.Value, false
	if m := aDefault.FindStringSubmatch(value); m != nil {
		value, outside = m[1], true
	}
	switch strings.ToLower(value) {
	case "true", "yes", "y", "on", "1", "t":
		return true, true
	case "false", "no", "n", "off", "0", "f":
		return false, !outside
	}
	return false, false
}

var (
	// aHole is a variable of compose with nothing like it inside; what stands
	// after "-" is taken when it is not set.
	aHole = regexp.MustCompile(`\$\{\w+(?:(:?-)([^{}]*)|[^{}\w][^{}]*)?\}|\$\w+`)
	// aHome is the folder of the project or of the person who starts it.
	aHome = regexp.MustCompile(`\$\{(?:PWD|HOME)\}|\$(?:PWD|HOME)\b`)
	// rulers are the places that hold the socket, or are it.
	rulers = []string{"/", "/run", "/var/run", "/run/docker.sock", "/var/run/docker.sock"}
)

const hole = "\x00"

// handsIn reports that a volume brings in the socket or a folder it lies in,
// by the defaults of its variables; maybe that it would with other values.
func handsIn(volume string, only bool) (is, maybe bool) {
	volume = aHome.ReplaceAllString(strings.ReplaceAll(volume, "$$", "\x01"), ".")
	usual, any := volume, volume
	for range 5 { // a default may have a variable
		usual = aHole.ReplaceAllStringFunc(usual, func(v string) string {
			if m := aHole.FindStringSubmatch(v); m[1] != "" {
				return m[2]
			}
			return hole
		})
		any = aHole.ReplaceAllString(any, hole)
	}
	if hostSocket.MatchString(usual) {
		return true, false
	}
	if !only {
		any, _, _ = strings.Cut(any, ":")
	}
	any = strings.TrimRight(any, "/")
	if !strings.Contains(any, hole) {
		return false, false
	}
	return false, slices.ContainsFunc(rulers, func(place string) bool { return fits(place, any) })
}

// fits reports that a text with holes can become the place.
func fits(place, text string) bool {
	parts := strings.Split(text, hole)
	place, ok := strings.CutPrefix(place, parts[0])
	if !ok {
		return false
	}
	last := parts[len(parts)-1]
	for _, part := range parts[1 : len(parts)-1] {
		at := strings.Index(place, part)
		if at < 0 {
			return false
		}
		place = place[at+len(part):]
	}
	return strings.HasSuffix(place, last)
}

var aDefault = regexp.MustCompile(`^\$\{\w+:?-([^{}]*)\}$`)

func (r *reader) compose(c *Container) {
	before := len(r.notes)
	doc := r.document(c.File)
	for _, n := range r.notes[before:] {
		c.say(n.line, n.why)
	}
	if doc == nil {
		return
	}
	top := r.object(doc)
	if top.at["include"] != nil {
		c.say(top.line("include"), "it includes other files, which are not read")
	}
	services := r.object(top.at["services"])
	if services.empty() {
		if top.at["include"] == nil && r.left > 0 {
			c.say(0, "it has no services")
		}
		return
	}
	privileged := func(o *object) {
		if o.at["privileged"] == nil {
			return
		}
		switch on, known := isOn(o.at["privileged"]); {
		case !known:
			c.say(o.line("privileged"), "whether it is privileged is set from outside")
		case on:
			c.Privileged = append(c.Privileged, o.line("privileged"))
		}
	}
	for _, name := range services.names {
		if !r.spend(1) {
			return
		}
		service := r.object(services.at[name])
		if service.empty() {
			c.say(services.line(name), "this is no service")
			continue
		}
		if n := service.at["extends"]; n != nil {
			// A service of this file is looked at itself.
			from := text(n) + text(r.get(n, "service"))
			if r.get(n, "file") != nil || services.at[from] == nil {
				c.say(service.line("extends"), "it extends a service of another file, which is not read")
			}
		}
		privileged(service)
		privileged(r.object(service.at["build"]))
		for _, when := range []string{"post_start", "pre_stop"} {
			for _, n := range r.list(service.at[when]) {
				if r.spend(1) {
					privileged(r.object(n))
				}
			}
		}
		if n := service.at["use_api_socket"]; n != nil {
			if on, known := isOn(n); on || !known {
				c.HostSocket = append(c.HostSocket, service.line("use_api_socket"))
			}
		}
		for _, n := range r.list(service.at["volumes"]) {
			if n = follow(n); n == nil || !r.spend(1) {
				continue
			}
			from := n
			if n.Kind == yaml.MappingNode {
				from = r.get(n, "source")
			}
			if from == nil || !r.spend(forText(text(from))) {
				continue
			}
			switch is, maybe := handsIn(text(from), n.Kind == yaml.MappingNode); {
			case is:
				c.HostSocket = append(c.HostSocket, from.Line)
			case maybe:
				c.say(from.Line, "where this volume comes from is set from outside")
			}
		}
	}
	for _, lines := range []*[]int{&c.Privileged, &c.HostSocket} {
		slices.Sort(*lines)
		*lines = slices.Compact(*lines) // one line that several services share
	}
}
