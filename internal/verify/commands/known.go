package commands

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// A command is Known when each of its words was matched by a rule of its very
// program, out of the table below, and so was each word of the scripts behind
// it. Whatever is not matched is a doubt. The table is short on purpose: a row
// is a promise that nothing else of the project chooses what runs. What is
// installed and the project's own code are not the project's word on that; a
// file or a folder named in an option is, and has no row here.

// form is one way to call a program.
type form struct {
	sub   string                    // the first word, when it is a command of the program's own
	flags map[string]bool           // options without a value
	takes map[string]*regexp.Regexp // options with one, and what it may be; nil: it is known to take one, no more
	rest  rest                      // the other words
	late  bool                      // options may stand behind them too
}

type rest int

const (
	nothing    rest = iota
	aScript         // one, of the package in the very folder
	itsScript       // none: sub is the script
	someGo          // packages of Go in the project
	someFolder      // one, of the project
)

// The values. None may begin with "-" or "@", or lead out of the project.
var (
	number   = regexp.MustCompile(`^[0-9]+$`)
	numbers  = regexp.MustCompile(`^[0-9]+(,[0-9]+)*$`)
	duration = regexp.MustCompile(`^(0|([0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h))+)$`)
	times    = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?(x|ns|us|ms|s|m|h)$`)
	names    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*(,[A-Za-z0-9_][A-Za-z0-9_-]*)*$`)
	endings  = regexp.MustCompile(`^\.?[a-z]+(,\.?[a-z]+)*$`)
	aName    = regexp.MustCompile(`^(\.|[\p{L}\p{N}_][\p{L}\p{N}_.,+-]*(/[\p{L}\p{N}_][\p{L}\p{N}_.,+-]*)*)$`) // of tests
	shuffles = regexp.MustCompile(`^(on|off|[0-9]+)$`)
	covers   = regexp.MustCompile(`^(set|count|atomic)$`)
	theFile  = regexp.MustCompile(`^` + regexp.QuoteMeta(coverFile) + `$`)
	allOfIt  = regexp.MustCompile(`^\./\.\.\.$`)
	traces   = regexp.MustCompile(`^(auto|long|short|line|native|no)$`)
	modes    = regexp.MustCompile(`^(development|production|none)$`)

	scriptRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_:-]*$`)
	goRe     = regexp.MustCompile(`^\.(/[\p{L}\p{N}_][\p{L}\p{N}_.+-]*)*(/\.\.\.)?$`)
)

type values = map[string]*regexp.Regexp

var (
	goTest = form{sub: "test", rest: someGo, late: true,
		flags: set("-v", "-race", "-short", "-json", "-cover", "-failfast", "-benchmem", "-trimpath"),
		takes: values{"-count": number, "-run": aName, "-skip": aName, "-bench": aName, "-benchtime": times, "-timeout": duration, "-p": number, "-parallel": number,
			"-cpu": numbers, "-shuffle": shuffles, "-tags": names, "-coverprofile": theFile, "-covermode": covers, "-coverpkg": allOfIt}}
	tsc     = form{flags: set("--noEmit", "--strict", "--skipLibCheck", "--pretty", "--incremental", "-b", "--build", "--force", "-f", "--verbose", "--emitDeclarationOnly", "--declaration")}
	run     = form{sub: "run", rest: aScript}
	ownTest = form{sub: "test", rest: itsScript}
	vitest  = form{flags: set("--run", "--coverage", "--silent", "--passWithNoTests", "--no-color"),
		takes: values{"--bail": number, "--testTimeout": number, "-t": aName, "--testNamePattern": aName}}

	forms = map[string][]form{
		"cd": {{rest: someFolder}},
		"go": {
			{sub: "build", rest: someGo, flags: set("-v", "-x", "-race", "-trimpath", "-a", "-n"), takes: values{"-p": number, "-tags": names}},
			{sub: "vet", rest: someGo, flags: set("-v", "-json"), takes: values{"-p": number, "-tags": names}},
			goTest,
		},
		// "bun test" is a program of its own, whatever the scripts are called.
		"npm": {run, ownTest}, "pnpm": {run, ownTest}, "yarn": {run, ownTest}, "bun": {run},

		"tsc": {tsc}, "vue-tsc": {tsc},
		"jest": {{flags: set("--ci", "--coverage", "--runInBand", "-i", "--silent", "--verbose", "--bail", "-b", "--passWithNoTests", "--no-cache", "--forceExit", "--detectOpenHandles", "--colors"),
			takes: values{"--maxWorkers": number, "--testTimeout": number, "--testNamePattern": aName, "-t": aName, "--testPathPattern": aName}}},
		"vitest": {{sub: "run", flags: vitest.flags, takes: vitest.takes}, vitest},
		"mocha":  {{flags: set("--exit", "--bail", "-b", "--recursive", "--colors"), takes: values{"--timeout": number, "-t": number, "--grep": aName, "-g": aName}}},
		"eslint": {{flags: set("--quiet", "--cache", "--fix", "--color", "--no-color"), takes: values{"--max-warnings": number, "--ext": endings}}},
		"vite":   {{sub: "build", flags: set("--sourcemap", "--minify", "--emptyOutDir")}},
		"webpack": {{sub: "build", flags: set("--progress", "--color"), takes: values{"--mode": modes}},
			{flags: set("--progress", "--color"), takes: values{"--mode": modes}}},
		"pytest": {{flags: set("-q", "--quiet", "-v", "-vv", "--verbose", "-x", "--exitfirst", "-s", "--lf", "--ff", "-ra"),
			takes: values{"-k": aName, "-m": aName, "--maxfail": number, "--durations": number, "--tb": traces}}},
		"ruff":          {{sub: "check", flags: set("--fix", "--diff", "--quiet", "-q")}, {sub: "format", flags: set("--check", "--diff", "--quiet", "-q")}},
		"golangci-lint": {{sub: "run", flags: set("--fix", "-v"), takes: values{"--timeout": duration}}},
	}
)

// lineRe is a line every shell reads alike: plain words and "&&". More than two
// blanks may move what follows out of sight.
var lineRe = regexp.MustCompile(strings.ReplaceAll(`^ {0,2}W( {1,2}W)*( {0,2}&& {0,2}W( {1,2}W)*)* {0,2}$`, "W", plainWord))

// notPlain is why a line is none of those, "" when it is one.
func notPlain(line string) (string, bool) {
	if lineRe.MatchString(line) && !strings.ContainsFunc(line, rightToLeft) {
		return "", true
	}
	for _, r := range line {
		if rightToLeft(r) || r != ' ' && r != '&' && !plainRe.MatchString(string(r)) {
			return string(r), false
		}
	}
	return blankRe.FindString(line), false
}

// listed reports a command every word of which has its rule, and otherwise the
// first that has none.
func (in *inspection) listed(at place, words []string) (Note, bool) {
	name := words[0]
	switch {
	case at.lost:
		return Note{UnknownFolder, ""}, false
	case assignRe.MatchString(name):
		name, _, _ = strings.Cut(name, "=")
		return Note{Variable, name}, false
	case slices.ContainsFunc(words, func(w string) bool { return strings.ContainsFunc(w, rightToLeft) }):
		return Note{Unseen, strings.Join(words, " ")}, false
	}
	for _, f := range forms[name] {
		args := words[1:]
		if f.sub != "" {
			if len(args) == 0 || args[0] != f.sub {
				continue
			}
			args = args[1:]
		}
		if word, ok := in.fits(at, f, args); !ok {
			return Note{UnknownOption, strings.Join(strings.Fields(name+" "+f.sub+" "+word), " ")}, false
		}
		if f.rest == aScript || f.rest == itsScript {
			return in.isScript(at, words[len(words)-1])
		}
		return Note{}, true
	}
	return Note{UnknownProgram, strings.Join(words[:min(len(words), 2)], " ")}, false
}

// fits reports whether the words behind the program are the form's, and the
// first that is not.
func (in *inspection) fits(at place, f form, args []string) (string, bool) {
	rest := 0
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			ok := false
			switch f.rest {
			case aScript:
				ok = rest == 0 && scriptRe.MatchString(a)
			case someFolder:
				ok = rest == 0 && in.isFolder(at, a)
			case someGo:
				ok = goRe.MatchString(a) && in.isFolder(at, strings.TrimSuffix(a, "/..."))
			}
			if !ok {
				return a, false
			}
			rest++
			continue
		}
		if rest > 0 && !f.late {
			return a, false
		}
		if f.flags[a] {
			continue
		}
		flag, value, given := strings.Cut(a, "=")
		rule := f.takes[flag]
		if rule == nil {
			return flag, false
		}
		if !given {
			if i++; i < len(args) {
				value = args[i]
			}
		}
		if !rule.MatchString(value) {
			return flag + " " + value, false
		}
	}
	return "", rest > 0 || f.rest != aScript && f.rest != someFolder
}

// isFolder reports a folder of the project by a name that is where it lies.
func (in *inspection) isFolder(at place, name string) bool {
	to := in.t.folder(at.dir, name)
	return to.ok && !to.linked
}

// isScript reports a script of the package.json in the very folder: the
// managers do not look alike for one further up.
func (in *inspection) isScript(at place, name string) (Note, bool) {
	file := path.Join(at.dir, "package.json")
	switch p := in.t.readPackage(at.dir); {
	case p.state == missing:
		return Note{UnknownFolder, file}, false
	case p.state != aFile:
		return Note{UnreadFile, file}, false
	case strings.TrimSpace(p.Scripts[name]) == "":
		return Note{UnknownProgram, name}, false
	}
	return Note{}, true
}

// goTestFlags are the options of a go test that a cover run takes over: all
// but where the profile goes and how the output is written. false when one of
// them is not known.
func goTestFlags(args []string) ([]string, bool) {
	var flags []string
	for i := 0; i < len(args); i++ {
		flag, _, given := strings.Cut(args[i], "=")
		if !strings.HasPrefix(flag, "-") {
			continue
		}
		with := args[i : i+1]
		if _, takes := goTest.takes[flag]; takes && !given {
			if i++; i >= len(args) {
				return nil, false
			}
			with = args[i-1 : i+1]
		} else if !takes && !goTest.flags[flag] {
			return nil, false
		}
		if flag != "-json" && flag != "-cover" && flag != "-coverprofile" {
			flags = append(flags, with...)
		}
	}
	return flags, true
}
