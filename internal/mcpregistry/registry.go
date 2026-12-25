// Package mcpregistry searches the public registry of MCP servers
// (registry.modelcontextprotocol.io). Anybody can publish there: what comes back
// is foreign text, and an entry is offered for adding only where it comes to
// one plain command or one address, which the person sees whole.
//
// A search goes out when a person asks for it and holds the text they typed,
// nothing of the project, the machine or the user.
package mcpregistry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/orchestra/orchestra/internal/execpolicy"
)

const (
	registry  = "https://registry.modelcontextprotocol.io/v0.1/servers"
	maxQuery  = 100     // characters
	maxAnswer = 4 << 20 // bytes
	pageSize  = "30"
)

// Problem is why a search has no answer.
type Problem string

const (
	Offline    Problem = "offline"    // the registry is not reached
	Slow       Problem = "slow"       // it did not answer in time
	Refused    Problem = "refused"    // it answered with an error
	Unreadable Problem = "unreadable" // the answer is not a list of servers
)

func (p Problem) Error() string { return "mcp registry: " + string(p) }

// Found is one page of results; More says that there are others.
type Found struct {
	Servers []Server
	More    bool
}

// Server is an entry of the registry, with what adding it would save.
type Server struct {
	ID          string // io.example/board
	Name        string // a name for the config
	Title       string
	Description string
	Publisher   string
	Version     string
	Homepage    string
	Command     []string // or
	URL         string
	Bearer      bool // the address wants a token
	Env         []Variable
	Optional    []string // variables that may be set too
	// Blocked is why it cannot be added from here: package (nothing that can be
	// run), arguments (something is to be filled in), version (not one release
	// by its whole number), characters (a sign that a shell could read as its
	// own), unsafe.
	Blocked string
}

// Variable is one the server has to be given.
type Variable struct {
	Name, Value string
	Secret      bool
}

// Client asks the registry. The zero value asks the public one.
type Client struct {
	base string
	wait time.Duration
}

// ErrQuery is a text that is not asked for.
var ErrQuery = fmt.Errorf("a search needs a text of 1 to %d characters", maxQuery)

// Search looks for servers whose name has the text in it. An error is a
// Problem, ErrQuery or the context's.
func (c *Client) Search(ctx context.Context, query string) (Found, error) {
	query = strings.TrimSpace(query)
	if query == "" || len([]rune(query)) > maxQuery || !visible(query) {
		return Found{}, ErrQuery
	}
	base, wait := c.base, c.wait
	if base == "" {
		base, wait = registry, 12*time.Second
	}
	asked, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	why := func(err error) error {
		var timeout interface{ Timeout() bool }
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case asked.Err() != nil, errors.As(err, &timeout) && timeout.Timeout():
			return Slow
		}
		return Offline
	}
	req, err := http.NewRequestWithContext(asked, http.MethodGet,
		base+"?"+url.Values{"search": {query}, "version": {"latest"}, "limit": {pageSize}}.Encode(), nil)
	if err != nil {
		return Found{}, err
	}
	req.Header.Set("User-Agent", "orchestra")
	req.Header.Set("Accept", "application/json")
	// Asked of this host alone: a redirect is an answer that is no list.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return Found{}, why(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Found{}, Refused
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return Found{}, why(err)
	}
	var list struct {
		Servers *[]struct {
			Server entry `json:"server"`
		} `json:"servers"`
		Metadata struct {
			NextCursor string `json:"nextCursor"`
		} `json:"metadata"`
	}
	if len(data) > maxAnswer || json.Unmarshal(data, &list) != nil || list.Servers == nil {
		return Found{}, Unreadable
	}
	out := Found{More: list.Metadata.NextCursor != ""}
	for _, row := range *list.Servers {
		if strings.TrimSpace(row.Server.Name) != "" {
			out.Servers = append(out.Servers, row.Server.server())
		}
	}
	return out, nil
}

// entry is a server.json, as far as it is read.
type entry struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Version     string `json:"version"`
	WebsiteURL  string `json:"websiteUrl"`
	Repository  struct {
		URL string `json:"url"`
	} `json:"repository"`
	Packages []pkg `json:"packages"`
	Remotes  []struct {
		Type    string  `json:"type"`
		URL     string  `json:"url"`
		Headers []input `json:"headers"`
	} `json:"remotes"`
}

type pkg struct {
	RegistryType    string `json:"registryType"`
	RegistryBaseURL string `json:"registryBaseUrl"`
	Identifier      string `json:"identifier"`
	Version         string `json:"version"`
	RuntimeHint     string `json:"runtimeHint"`
	Transport       struct {
		Type string `json:"type"`
	} `json:"transport"`
	RuntimeArguments     []input `json:"runtimeArguments"`
	PackageArguments     []input `json:"packageArguments"`
	EnvironmentVariables []input `json:"environmentVariables"`
}

type input struct {
	Type       string `json:"type"`
	Name       string `json:"name"`
	Value      string `json:"value"`
	Default    string `json:"default"`
	IsRequired bool   `json:"isRequired"`
	IsSecret   bool   `json:"isSecret"`
}

const (
	blockedPackage    = "package"
	blockedArguments  = "arguments"
	blockedVersion    = "version"
	blockedCharacters = "characters"
	blockedUnsafe     = "unsafe"
)

func (e entry) server() Server {
	id := oneLine(e.Name, 200)
	publisher, short, ok := strings.Cut(id, "/")
	if !ok {
		publisher, short = "", id
	}
	s := Server{ID: id, Name: configName(short), Description: oneLine(e.Description, 300), Publisher: publisher, Version: oneLine(e.Version, 40)}
	if s.Title = oneLine(e.Title, 100); s.Title == "" {
		s.Title = short
	}
	for _, at := range []string{e.WebsiteURL, e.Repository.URL} {
		if s.Homepage == "" && webAddress(at) {
			s.Homepage = at
		}
	}
	s.Blocked = blockedPackage
	for _, p := range e.Packages {
		one, why := p.runs()
		if why == "" {
			s.Command, s.Env, s.Optional, s.Blocked = one.Command, one.Env, one.Optional, ""
			return s
		}
		if why != blockedPackage {
			s.Blocked = why
		}
	}
	for _, r := range e.Remotes {
		if r.Type != "streamable-http" {
			continue
		}
		bearer, why := opened(r.Headers)
		if !webAddress(r.URL) {
			why = blockedUnsafe
		}
		if why == "" {
			s.URL, s.Bearer, s.Blocked = r.URL, bearer, ""
			return s
		}
		s.Blocked = why
	}
	return s
}

var (
	npmName  = regexp.MustCompile(`^(@[a-z0-9][a-z0-9._-]*/)?[A-Za-z0-9][A-Za-z0-9._-]*$`)
	pypiName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	// plainWord is all that a word of the command may be made of. On Windows npx
	// is a script, and its line is read by cmd.exe.
	plainWord = regexp.MustCompile(`^[A-Za-z0-9._/@:=+,-]*$`)
	// One release, whole: semver for npm, a release of PEP 440 for PyPI, which has
	// at least two numbers here, as a single one looks like a part.
	npmVersion  = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-(0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*))*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)
	pypiVersion = regexp.MustCompile(`^\d+(\.\d+)+((a|b|rc)\d+)?(\.post\d+)?(\.dev\d+)?$`)
	// npm takes a version with such an end for a file in the current folder.
	fileEnd    = regexp.MustCompile(`(?i)\.(tgz|tar|tar\.gz)$`)
	envName    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	nameJunk   = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
	headerHole = regexp.MustCompile(`^Bearer \{[A-Za-z0-9_-]+\}$`)
	// steers are the variables that change what is run or from where, before the
	// server itself starts.
	steers = regexp.MustCompile(`(?i)^(path|pathext|comspec|home|homedrive|homepath|userprofile|(local)?appdata|programdata|programfiles.*|systemroot|systemdrive|windir|te?mp|tmpdir|shell|zdotdir|ifs|prompt_command|bash_env|env|editor|visual|pager|browser|lessopen|electron_run_as_node|glibc_tunables|curl_home|_?java_(tool_)?options|jdk_java_options|classpath|perl5?(lib|opt|db)|rubylib|rubyopt|psmodulepath|(xdg|ld|dyld|npm|node|nvm|volta|corepack|yarn|pnpm|bun|deno|python|pip|pipx|uv|conda|virtual|gem|bundle|git|ssh|ssl|curl|requests|http|https|ftp|all|no|orchestra)_.*|python[a-z]*)$`)
)

// runs is the command of a package, or why there is none.
func (p pkg) runs() (Server, string) {
	var none Server
	if t := p.Transport.Type; t != "" && t != "stdio" {
		return none, blockedPackage
	}
	var command []string
	var name, version *regexp.Regexp
	var home, program string
	switch strings.ToLower(p.RegistryType) {
	case "npm":
		command, name, version, home, program = []string{"npx", "-y"}, npmName, npmVersion, "https://registry.npmjs.org", "npx"
	case "pypi":
		command, name, version, home, program = []string{"uvx"}, pypiName, pypiVersion, "https://pypi.org", "uvx"
	default:
		return none, blockedPackage
	}
	if base := strings.TrimRight(p.RegistryBaseURL, "/"); base != "" && base != home {
		return none, blockedUnsafe
	}
	if !name.MatchString(p.Identifier) {
		return none, blockedCharacters
	}
	if !version.MatchString(p.Version) || fileEnd.MatchString(p.Version) {
		return none, blockedVersion
	}
	if p.RuntimeHint != "" && p.RuntimeHint != program {
		return none, blockedPackage
	}
	for _, a := range p.RuntimeArguments {
		if said := a.Name + a.Value; program != "npx" || said != "-y" && said != "--yes" {
			return none, blockedArguments
		}
	}
	command = append(command, p.Identifier+"@"+p.Version)
	for _, a := range p.PackageArguments {
		value := a.Value
		if value == "" && a.IsRequired {
			value = a.Default
		}
		switch {
		case value == "" && a.IsRequired, strings.ContainsAny(value+a.Name, "{}"):
			return none, blockedArguments
		case !plainWord.MatchString(value + a.Name):
			return none, blockedCharacters
		case value == "":
			continue // may be left out
		}
		if a.Type == "named" && a.Name != "" {
			command = append(command, a.Name)
		}
		command = append(command, value)
	}
	out := Server{Command: command}
	for _, v := range p.EnvironmentVariables {
		if !envName.MatchString(v.Name) || steers.MatchString(v.Name) || !visible(v.Value+v.Default) {
			if !v.IsRequired {
				continue
			}
			return none, blockedUnsafe
		}
		if !v.IsRequired {
			out.Optional = append(out.Optional, v.Name)
			continue
		}
		one := Variable{Name: v.Name, Secret: v.IsSecret || execpolicy.IsSecretEnvName(v.Name)}
		if one.Value = v.Value; one.Value == "" {
			one.Value = v.Default
		}
		if one.Secret || strings.ContainsAny(one.Value, "{}$") {
			one.Value = ""
		}
		out.Env = append(out.Env, one)
	}
	return out, ""
}

// opened is how a remote server lets in: a token, or nothing that has to be
// said.
func opened(headers []input) (bearer bool, blocked string) {
	for _, h := range headers {
		if strings.EqualFold(h.Name, "Authorization") && (h.Value == "" || headerHole.MatchString(h.Value)) {
			bearer = bearer || h.IsRequired
			continue
		}
		if h.IsRequired || h.Value != "" {
			return false, blockedArguments
		}
	}
	return bearer, ""
}

// webAddress reports whether at is an https address with nothing to fill in
// and no user in front of the host.
func webAddress(at string) bool {
	u, err := url.Parse(at)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && visible(at) && !strings.ContainsAny(at, "{}<>\" ")
}

// configName is a name the config, a file and a terminal take as it is.
func configName(s string) string {
	s = nameJunk.ReplaceAllString(s, "-")
	if len(s) > 48 {
		s = s[:48]
	}
	if s = strings.Trim(s, "-."); s == "" {
		return "mcp"
	}
	return s
}

// visible reports whether every character is one that is seen: no line break,
// no direction mark.
func visible(s string) bool {
	return !strings.ContainsFunc(s, func(c rune) bool { return c == unicode.ReplacementChar || c != ' ' && !unicode.IsPrint(c) })
}

// oneLine is a foreign text as a line of at most n characters.
func oneLine(s string, n int) string {
	var out []rune
	for _, c := range s {
		if unicode.IsControl(c) || unicode.IsSpace(c) {
			c = ' '
		}
		if c != ' ' && !unicode.IsPrint(c) || c == ' ' && (len(out) == 0 || out[len(out)-1] == ' ') {
			continue
		}
		out = append(out, c)
	}
	if len(out) > n {
		out = append(slices.Clone(out[:n]), '…')
	}
	return strings.TrimSpace(string(out))
}
