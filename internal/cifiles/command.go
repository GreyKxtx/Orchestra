package cifiles

import (
	"regexp"
	"strings"
)

const (
	aValue  = `(?:"[^"$][^"]*"|'[^'$][^']*'|[^\s;&|()"'$][^\s;&|()"']*)`
	secrety = `(?:password|passwd|passphrase|token|secret|api[-_]?key|access[-_]?key|private[-_]?key|credentials?|authorization)`
)

// hidden are the places in a command where a value stands: beside a name, in
// an address, after a word that asks for one. The first group stays.
var hidden = []*regexp.Regexp{
	regexp.MustCompile(`(://)[^/\s@"']+@`),
	regexp.MustCompile(`(?m)((?:^|[\s;&|("'])[A-Za-z_]\w*=)` + aValue),
	regexp.MustCompile(`(?i)(\$env:\w+\s*=\s*)` + aValue),
	regexp.MustCompile(`(?i)(\b(?:bearer|basic)\s+)[^\s"'$]+`),
	regexp.MustCompile(`(?i)(--?[\w-]*` + secrety + `[\w-]*(?:=|\s+))` + aValue),
	regexp.MustCompile(`(?i)([\w-]*` + secrety + `[\w-]*["']?\s*:\s*)` + aValue),
	regexp.MustCompile(`(\s(?:-u|--user)[\s=]+["']?[^\s:"']+:)[^\s"'$]+`),
	regexp.MustCompile(`(\blogin\b[^\n;&|]*?\s-p[\s=]*)` + aValue),
	regexp.MustCompile(`()\b(?:gh[pousr]_|github_pat_|glpat-|sk-|AKIA|xox[abprs]-|npm_)[A-Za-z0-9_-]{10,}`),
}

// hide takes the values out of a command: a file may hold a password though
// it should not, and nobody who asks what a job does needs it.
func hide(command string) string {
	for _, re := range hidden {
		command = re.ReplaceAllString(command, "${1}…")
	}
	return command
}

var systems = []struct {
	name string
	re   *regexp.Regexp
}{
	{"windows", regexp.MustCompile(`(?i)windows|nanoserver|^win(?:$|[/-])|^vs20\d\d`)},
	{"macos", regexp.MustCompile(`(?i)mac-?os|darwin|\bosx\b|^mac(?:$|[/-])`)},
	{"linux", regexp.MustCompile(`(?i)linux|ubuntu|debian|alpine|fedora|centos|rocky|\brhel|\bsuse`)},
}

// system tells the system from the name of a computer, "" when it does not say.
func system(name string) string {
	for _, s := range systems {
		if len(name) <= longName && s.re.MatchString(name) {
			return s.name
		}
	}
	return ""
}

// systemsOf are the systems in names, each once; all is false when one of
// them does not say.
func systemsOf(names []string) (found []string, all bool) {
	all = true
	for _, name := range names {
		switch s := system(name); {
		case s == "":
			all = false
		case !strings.Contains(strings.Join(found, " "), s):
			found = append(found, s)
		}
	}
	return found, all
}
