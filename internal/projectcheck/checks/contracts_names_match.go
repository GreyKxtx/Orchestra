package checks

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

var (
	contractsHost = regexp.MustCompile(`^(?:https?|wss?)://([^/?#]*)`)
	contractsHere = regexp.MustCompile(`^(?:localhost|127\.0\.0\.1|0\.0\.0\.0|\[::1\])(?::(.*))?$`)
	contractsEnds = regexp.MustCompile(`(?:^|:)(\d{2,5})$`)
)

// contractsTarget is the address a client calls.
type contractsTarget struct {
	Path    []string
	Whole   bool // its start is known, and it is at the server the page came from or at one on this computer
	Foreign bool // at a server that is named and is not on this computer
	Beside  bool // it has no slash before it: a known client has a base elsewhere
	Local   bool // it names this computer
	Port    string
}

func contractsAddress(text string) (t contractsTarget) {
	t.Whole = strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "//")
	if m := contractsHost.FindStringSubmatch(text); m != nil {
		text = text[len(m[0]):]
		host := m[1][strings.LastIndex(m[1], "@")+1:]
		here := contractsHere.FindStringSubmatch(host)
		switch {
		case here != nil:
			t.Whole, t.Local, t.Port = true, true, here[1]
			if t.Port == "" {
				t.Port = "80"
			}
		case !strings.Contains(host, contractsHole):
			t.Foreign = true
		}
	} else if !t.Whole {
		at := strings.Index(text, "/")
		if at < 0 || !strings.HasPrefix(text, contractsHole) || strings.ContainsAny(text[:at], "?#") {
			return contractsTarget{}
		}
		text = text[at:]
	}
	t.Path = contractsSplit(contractsBare(text))
	return t
}

// contractsBare is an address without its query and fragment.
func contractsBare(text string) string {
	if at := strings.IndexAny(text, "?#"); at >= 0 {
		return text[:at]
	}
	return text
}

func contractsSplit(text string) []string {
	return slices.DeleteFunc(strings.Split(text, "/"), func(s string) bool { return s == "" })
}

// contractsPort is the port of the address a server listens at, "" when it is
// not known.
func contractsPort(text string) string {
	if m := contractsEnds.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

// contractsLikeHost reports a pattern that starts with a host and not with a
// path.
func contractsLikeHost(text string) bool {
	host, _, ok := strings.Cut(text, "/")
	return ok && strings.Contains(host, ".")
}

// contractsRoute writes the parameters of every router in one way: "{}" for
// one segment, "**" for all that follow.
func contractsRoute(segments []string) []string {
	out := make([]string, 0, len(segments))
	for _, s := range segments {
		switch {
		case s == "{$}":
		case strings.HasPrefix(s, "*"), strings.HasSuffix(s, "...}"), strings.HasPrefix(s, "[..."), strings.HasPrefix(s, "[[..."),
			strings.HasPrefix(s, ":") && strings.ContainsAny(s[len(s)-1:], "*?"):
			return append(out, "**")
		case strings.HasPrefix(s, ":"), strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}"), strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"),
			strings.Contains(s, contractsHole):
			out = append(out, "{}")
		default:
			out = append(out, s)
		}
	}
	return out
}

// contractsMeets reports whether a call may be to a route. A prefix one of
// them has and the other not is no difference: a router is mounted somewhere,
// and a client has a base. The method is not compared: GET /a answers a call
// of POST /a.
func contractsMeets(call, route []string) bool {
	if len(call) == 0 || len(route) == 0 {
		return len(call) == len(route)
	}
	// Most pairs differ in their last word: this is asked of every two there
	// are.
	if r, c := route[len(route)-1], call[len(call)-1]; r != c && r != "{}" && r != "**" && !strings.Contains(c, contractsHole) {
		return false
	}
	if contractsMatch(call, route) {
		return true
	}
	for i := 1; i < len(call); i++ {
		if contractsMatch(call[i:], route) && contractsSaysSome(call[i:]) && contractsSaysSome(route) {
			return true
		}
	}
	for i := 1; i < len(route); i++ {
		if contractsMatch(call, route[i:]) && contractsSaysSome(route[i:]) && contractsSaysSome(call) {
			return true
		}
	}
	return false
}

func contractsMatch(call, route []string) bool {
	for {
		if len(route) > 0 && route[0] == "**" {
			return true
		}
		if len(call) == 0 || len(route) == 0 {
			return len(call) == len(route)
		}
		if route[0] != "{}" && call[0] != route[0] {
			before, after, unknown := strings.Cut(call[0], contractsHole)
			if !unknown || !strings.HasPrefix(route[0], before) || !strings.HasSuffix(route[0], after[strings.LastIndex(after, contractsHole)+1:]) {
				return false
			}
		}
		// What is put at the end may be more than one segment.
		if len(call) == 1 && strings.HasSuffix(call[0], contractsHole) {
			return true
		}
		call, route = call[1:], route[1:]
	}
}

// contractsSaysSome reports a path with something of its own in it.
func contractsSaysSome(segments []string) bool {
	return slices.ContainsFunc(segments, func(s string) bool { return strings.Trim(s, contractsHole) != "" && s != "{}" && s != "**" })
}

// contractsNamespace is the start of a message, with what sets it apart:
// workspace.open and workspace/symbol are of two protocols.
func contractsNamespace(message string) string { return message[:strings.IndexAny(message, "./:")+1] }

// contractsAny reports whether one of the names known in part may be name.
func contractsAny(partly []string, name string) bool {
	return slices.ContainsFunc(partly, func(p string) bool { return contractsGlob(p, name) })
}

// contractsGlob reports whether a message put together in part may be name.
func contractsGlob(text, name string) bool {
	parts := strings.Split(text, contractsHole)
	if len(parts) == 1 {
		return text == name
	}
	rest, ok := strings.CutPrefix(name, parts[0])
	return ok && strings.HasSuffix(rest, parts[len(parts)-1])
}

// contractsLongest is the longest of the words of a path that are its own.
func contractsLongest(segments []string) (word string) {
	for _, s := range segments {
		if s != "{}" && s != "**" && !strings.Contains(s, contractsHole) && len(s) > len(word) {
			word = s
		}
	}
	return word
}

// contractsHandsOut reports whether one of the packages is not the project's.
func contractsHandsOut(p *rules.Project, packages map[string]bool) bool {
	if len(packages) == 0 {
		return false
	}
	modules, dirs := map[string]bool{}, map[string]bool{}
	for _, f := range p.Files {
		p.Checkpoint()
		if f.Module != "" {
			modules[f.Module] = true
		} else if f.Language == "go" {
			dirs[path.Dir(f.Path)] = true
		}
	}
	for pkg := range packages {
		p.Checkpoint()
		own := false
		// Its own by its module, or by a folder of the name when no module is
		// known.
		for at := pkg; at != "." && at != "/" && !own; at = path.Dir(at) {
			own = modules[at]
		}
		for at := pkg; len(modules) == 0 && at != "" && !own; {
			own = dirs[at]
			_, at, _ = strings.Cut(at, "/")
		}
		if !own {
			return true
		}
	}
	return false
}
