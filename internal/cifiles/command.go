package cifiles

import (
	"regexp"
	"strings"
)

const (
	aValue  = `((?:"(?:[^"\\]|\\.)*"|'[^']*'|\\.|[^\s;&|()<>"'\\])+)`
	secrety = `(?:password|passwd|passphrase|passwort|storepass|keypass|token|secret|api[-_]?key|access[-_]?key|private[-_]?key|account[-_]?key|credentials?)`
	// These take a password after a "-p" of any kind.
	askers = `(?:sshpass|security|signtool|sqlcmd|bcp|osql|7z|7za|zip|unzip)`
)

// hidden are the places in a command where a value stands: beside a name, in
// an address, after a word that asks for one. The first group stays, the
// second goes unless it is only the name of a variable, a third stays.
var hidden = []*regexp.Regexp{
	regexp.MustCompile(`(://)([^/\s@"']+)(@)`),
	regexp.MustCompile(`(?i)(\bauthorization["']?\s*[:=]\s*)([^"'\n]+)`),
	regexp.MustCompile(`(?m)((?:^|[\s;&|("'])[A-Za-z_]\w*=)` + aValue),
	regexp.MustCompile(`(\s--?[\w-]+=["']?[A-Za-z_][\w.-]*=)` + aValue), // --env=K=V
	regexp.MustCompile(`(?i)(\$(?:env:)?\w+\s*=\s*)` + aValue),
	regexp.MustCompile(`(?i)(\b(?:bearer|basic)\s+)([^\s"']+)`),
	regexp.MustCompile(`(?i)(--?[\w-]*` + secrety + `[\w-]*(?:=|\s+))` + aValue),
	regexp.MustCompile(`(?i)([\w-]*` + secrety + `[\w-]*["']?\s*[:=]\s*)` + aValue),
	regexp.MustCompile(`(?i)(\bset\s+(?:--?[\w-]+\s+)*[^\s;&|]*` + secrety + `[^\s;&|=]*\s+)` + aValue), // npm config set, aws configure set
	regexp.MustCompile(`(?i)(\bsetx\s+(?:/\w\s+)?\w+\s+)` + aValue),
	regexp.MustCompile(`(?i)(\bConvertTo-SecureString\s+(?:-String\s+)?)` + aValue),
	regexp.MustCompile(`(?i)(\bpass:)` + aValue),
	regexp.MustCompile(`(\s(?:-u|--user)[\s=]*["']?[^\s:"']+:)([^\s"']+)`),
	regexp.MustCompile(`(\blogin\b[^\n;&|]*?\s-p[\s=]*)` + aValue),
	regexp.MustCompile(`(\b(?:mysql|mariadb)[\w-]*\b[^\n;&|]*?\s-p)` + aValue),
	regexp.MustCompile(`(\bredis-cli\b[^\n;&|]*?\s-a\s*)` + aValue),
	regexp.MustCompile(`(\b` + askers + `\b[^\n;&|]*?\s[-/][pP][\s=]*)` + aValue),
	// What is handed to a program that asks for a password.
	regexp.MustCompile(`(?i)(\b(?:echo|printf)\s+(?:-\w+\s+)*)([^\n;&|]+?)(\s*\|[^\n;&]*(?:stdin|\blogin\b|with-token|passwd|secret))`),
	regexp.MustCompile(`(<<<\s*)` + aValue),
	regexp.MustCompile(`(?i)((?:stdin|with-token)\b[^\n]*<<-?\s*['"]?\w+['"]?[^\n]*\n)([^\n]+)`),
	regexp.MustCompile(`()\b((?:gh[pousr]_|github_pat_|glpat-|sk-|AKIA|xox[abprs]-|npm_)[A-Za-z0-9_-]{10,})`),
}

// onlyAName is a value that stands somewhere else.
var onlyAName = regexp.MustCompile(`^["']?(?:\$\w+|\$\{\w+\}|\$env:\w+|%\w+%|\$|\$?\$?\{\{.*|\$\(.*)["']?$`)

// hide takes the values out of a command: a file may hold a password though
// it should not, and nobody who asks what a job does needs it. It knows the
// usual ways to write one, not every way.
func hide(command string) string {
	for _, re := range hidden {
		command = replace(re, command)
	}
	return command
}

func replace(re *regexp.Regexp, s string) string {
	found := re.FindAllStringSubmatchIndex(s, -1)
	if found == nil {
		return s
	}
	var out strings.Builder
	at := 0
	for _, m := range found {
		value := s[m[4]:m[5]]
		// In single quotes a shell takes "$" for a letter.
		if onlyAName.MatchString(value) && (value[0] != '\'' || strings.HasPrefix(value, "'${{")) {
			continue
		}
		out.WriteString(s[at:m[4]] + "…")
		at = m[5]
	}
	return out.String() + s[at:]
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
