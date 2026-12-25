package commands

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// What is known here of programs keeps a command that serves, ships or loads
// off the list; it is no guard against one that hides it. What runs is what a
// person has read and allowed, and the rules on commands. What is Known is
// decided in known.go alone, and what is followed here for a command that is
// not may be more than what it runs.

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

var (
	// checkWords begin the name of a script that checks or makes something,
	// whatever for: build:prod is a build.
	checkWords = set("build", "compile", "bundle", "test", "tests", "check", "lint", "typecheck", "types", "tsc", "clean", "generate", "codegen", "format", "e2e", "unit", "coverage")
	serveWords = set("dev", "develop", "development", "start", "serve", "server", "demo", "preview", "storybook", "watch")
	shipWords  = set("deploy", "publish", "release", "ship", "prod", "production", "promote", "rollout")
	nameRe     = regexp.MustCompile(`[:._/-]+`)
)

// isCheckName reports the name of a script or a target that checks or makes
// something.
func isCheckName(name string) bool {
	return checkWords[nameRe.Split(strings.ToLower(name), 2)[0]]
}

// servesOrShips reports the name of a script or a target that is not a check.
func servesOrShips(name string) bool {
	words := nameRe.Split(strings.ToLower(name), -1)
	check := isCheckName(name)
	return slices.ContainsFunc(words, func(w string) bool {
		if check {
			return w == "watch" || w == "deploy" || w == "publish" || w == "serve"
		}
		return serveWords[w] || shipWords[w]
	})
}

var (
	// sayers take words and do nothing with them.
	sayers = set("echo", "printf", "cd", "rm", "rimraf", "mkdir", "cp", "mv", "cat", "ls", "test", "[", "del", "copy", "cpx", "shx", "export", "set", "unset")
	// servers only serve or ship.
	servers = set("nodemon", "webpack-dev-server", "live-server", "http-server", "serve", "json-server", "start-storybook", "storybook",
		"gh-pages", "semantic-release", "release-it", "np", "goreleaser", "vercel", "netlify", "kubectl", "helm", "terraform", "pulumi", "serverless", "sls",
		"fly", "flyctl", "eas", "ssh", "scp", "sftp", "rsync", "ansible-playbook")
	// frameworks serve unless they are told to build.
	frameworks = set("vite", "next", "nuxt", "nuxi", "astro", "remix", "gatsby", "webpack", "ng", "vue-cli-service", "react-scripts", "parcel", "expo",
		"wrangler", "hugo", "jekyll", "docusaurus", "vitepress", "svelte-kit", "tsx", "rails", "artisan", "nx", "turbo")
	bareServes = set("vite", "next", "hugo", "vitepress", "expo")
	watchers   = set("tsc", "webpack", "rollup", "tailwindcss", "mocha", "vue-tsc", "esbuild", "babel", "sass")
	// runners take the names of tasks written elsewhere.
	runners = map[string][]string{
		"make": {"GNUmakefile", "makefile", "Makefile"}, "gmake": {"GNUmakefile", "makefile", "Makefile"},
		"nmake": {"Makefile"}, "just": {"justfile", "Justfile", ".justfile"},
		"task":   {"Taskfile.yml", "Taskfile.yaml", "taskfile.yml", "taskfile.yaml"},
		"rake":   {"Rakefile", "rakefile", "Rakefile.rb"},
		"gradle": {"build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"}, "gradlew": {"build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts", "gradle/wrapper/gradle-wrapper.properties"},
		"mvn": {"pom.xml"}, "mvnw": {"pom.xml", ".mvn/wrapper/maven-wrapper.properties"}, "ant": {"build.xml"},
		"tox": {"tox.ini", "pyproject.toml", "setup.cfg"}, "nox": {"noxfile.py"}, "invoke": {"tasks.py"}, "poe": {"pyproject.toml"}, "hatch": {"pyproject.toml", "hatch.toml"},
		"composer": {"composer.json"}, "mage": {"magefile.go"}, "bazel": {"MODULE.bazel", "WORKSPACE", "BUILD.bazel", ".bazelrc"},
		"docker-compose": composeFiles, "docker": append([]string{"Dockerfile"}, composeFiles...), "podman": {"Dockerfile", "Containerfile"},
		"cargo": {".cargo/config.toml", ".cargo/config", "build.rs"}, "lefthook": {"lefthook.yml"}, "pre-commit": {".pre-commit-config.yaml"},
		"gulp": {"gulpfile.js", "gulpfile.mjs", "gulpfile.ts"}, "grunt": {"Gruntfile.js"}, "wireit": nil,
	}
	composeFiles = []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml"}
	// interpreters run text or a file this package does not read.
	interpreters = set("node", "nodejs", "deno", "tsx", "ts-node", "python", "python3", "py", "ruby", "perl", "php", "lua", "bash", "sh", "zsh", "dash", "pwsh", "powershell", "cmd", "source", ".")
	// loaders load what they are asked for: by the word after them, "" for any.
	loaders = map[string][]string{
		"curl": {""}, "wget": {""}, "uvx": {""}, "corepack": {""}, "pipx": {""}, "degit": {""}, "aria2c": {""},
		"pip": {"install", "download"}, "pip3": {"install", "download"}, "uv": {"sync", "pip", "add", "tool", "lock"}, "poetry": {"install", "add", "update"},
		"git": {"clone", "pull", "fetch", "push", "submodule"}, "docker": {"pull", "push", "login"}, "podman": {"pull", "push", "login"},
		"cargo": {"install", "publish", "add", "update", "fetch"}, "gem": {"install", "push"}, "bundle": {"install", "update"}, "composer": {"install", "update", "require"},
		"brew": {"install"}, "apt": {"install", "update"}, "apt-get": {"install", "update"}, "apk": {"add"}, "choco": {"install"}, "scoop": {"install"}, "winget": {"install"},
		"playwright": {"install"}, "cypress": {"install"},
	}
	everywhereRunners = set("turbo", "nx", "lerna", "rush", "wsrun", "moon", "ultra")
	listRunners       = set("npm-run-all", "npm-run-all2", "run-s", "run-p", "start-server-and-test", "server-test", "start-test")
	managers          = set("npm", "pnpm", "yarn", "bun", "yarnpkg")
)

// program reads a program's arguments. bases are the folders they name.
func (in *inspection) program(at place, program string, args, bases []string) {
	if in.refused {
		return
	}
	name := programName(program)
	switch name {
	case "npm", "pnpm", "yarn", "yarnpkg", "bun":
		in.manager(at, name, args, false)
		return
	case "npx", "bunx", "pnpx":
		in.tool(at, args)
		return
	}
	for _, a := range args {
		if manager, script, ok := strings.Cut(a, ":"); ok && managers[manager] { // concurrently "npm:test"
			in.script(at, manager, script, nil, false, true)
		}
	}
	if in.offFile(at, program, args) {
		return
	}
	plain := withoutFlags(args)
	word := ""
	if len(plain) > 0 {
		word = strings.ToLower(plain[0])
	}
	if words, ok := loaders[name]; ok && (words[0] == "" || slices.Contains(words, word)) {
		in.refuse(Loads, name+" "+word)
		return
	}
	switch {
	case sayers[name]:
		return
	case in.collect: // nothing is refused
	case servers[name], bareServes[name] && word == "", frameworks[name] && serveWords[word], word == "deploy", word == "publish", word == "release":
		in.refuse(NotACheck, name+" "+word)
		return
	case slices.ContainsFunc(args, func(a string) bool {
		return a == "--watch" || a == "--watchAll" || a == "--watch=true" || a == "--watchAll=true" || a == "-w" && watchers[name]
	}):
		in.refuse(NotACheck, name+" --watch")
		return
	}

	switch {
	case name == "go":
		if word == "get" || (word == "run" || word == "install") && slices.ContainsFunc(plain, func(a string) bool { return strings.Contains(a, "@") }) {
			in.refuse(Loads, "go "+word)
			return
		}
		in.goPins(at)
	case name == "golangci-lint":
		in.goPins(at) // it starts go
	case interpreters[name]:
		in.c.Hidden = true
		if i := slices.Index(args, "-m"); i >= 0 && i+1 < len(args) { // python -m pip install
			in.program(at, args[i+1], args[i+2:], bases)
		}
		if i := slices.Index(args, "--run"); i >= 0 && i+1 < len(args) {
			in.script(at, "npm", args[i+1], nil, false, false)
		}
		if name == "deno" && slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, "://") }) {
			in.refuse(Loads, "deno")
		}
	case listRunners[name]:
		for _, a := range plain {
			if !strings.Contains(a, "://") && !numberRe.MatchString(a) {
				in.script(at, "npm", strings.Fields(a + " x")[0], nil, false, true)
			}
		}
	case everywhereRunners[name]:
		in.everywhere(at, plain)
	}
	if files, ok := runners[name]; ok {
		in.runner(at, name, files, plain, bases)
	}
	if name == "wireit" { // its commands stand beside the scripts
		in.addIfThere(path.Join(in.nearest(at.dir), "package.json"))
	}
}

// everywhere is for a program that runs scripts in the packages it chooses.
// The words it is given may be scripts or not; the ones that are, are followed.
func (in *inspection) everywhere(at place, words []string) {
	in.everyPackage()
	has := in.t.scriptNames()
	seen := map[string]bool{}
	for _, w := range words {
		if seen[w] || in.refused || in.t.ctx.Err() != nil {
			continue
		}
		seen[w] = true
		if servesOrShips(w) {
			in.refuse(NotACheck, w)
		} else if has[w] {
			in.script(at, "npm", w, nil, true, false)
		}
	}
}

// scriptNames are the names of all scripts of the project.
func (t *tree) scriptNames() map[string]bool {
	if t.names == nil {
		t.names = map[string]bool{}
		for _, dir := range t.folders {
			if p := t.readPackage(dir); p.state == aFile {
				for n := range p.Scripts {
					t.names[n] = true
				}
			}
		}
	}
	return t.names
}

func (in *inspection) runner(at place, name string, files, plain, bases []string) {
	in.c.Hidden = true
	for _, target := range plain {
		bad := servesOrShips(target) || target == "run" && name != "cargo"
		if in.off(target, false, name+"\x00"+at.dir+"\x00"+target) || bad && name != "docker" && name != "podman" {
			in.refuse(NotACheck, name+" "+target)
		}
		if dir := path.Dir(target); name == "just" && dir != "." { // just web/test
			if to := in.t.folder(at.dir, dir); to.ok {
				bases = append(bases, to.rel)
			}
		}
	}
	for _, base := range append([]string{at.dir}, bases...) {
		for _, f := range slices.Concat(files, plain) { // make -C tools -f x.mk
			in.addIfThere(path.Join(base, f))
		}
	}
}

func withoutFlags(args []string) []string {
	return slices.DeleteFunc(slices.Clone(args), func(a string) bool { return strings.HasPrefix(a, "-") || assignRe.MatchString(a) })
}

// tool is npx and its like: one that is not installed is loaded, and so is one
// asked for by version. Where it finds the program is not followed.
func (in *inspection) tool(at place, args []string) {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch flag, _, _ := strings.Cut(args[0], "="); flag {
		case "-p", "--package", "-c", "--call":
			in.refuse(Loads, "npx "+flag)
			return
		}
		args = args[1:]
	}
	if len(args) == 0 {
		in.refuse(NotFound, "npx")
		return
	}
	name := args[0]
	if strings.LastIndex(name, "@") > 0 || strings.ContainsAny(name, "$%") || !in.hasTool(at, name) {
		in.refuse(Loads, "npx "+name)
		return
	}
	in.program(at, programName(name), args[1:], nil)
}

func (in *inspection) hasTool(at place, name string) bool {
	return in.t.installed(at.dir, ".bin/"+name) != "" || in.t.installed(at.dir, ".bin/"+name+".cmd") != ""
}

// runWord reports the words for "run"; two of them are known to npm alone.
func runWord(manager, w string) bool {
	return w == "run" || w == "run-script" || manager == "npm" && (w == "rum" || w == "urn")
}

var (
	// folderFlags are the options of a manager that say where it works. One of
	// another manager is none: its value may be any word.
	folderFlags = map[string]map[string]bool{"npm": set("--prefix", "-C"), "pnpm": set("--dir", "-C"), "yarn": set("--cwd"), "bun": set("--cwd")}
	execWords   = set("exec", "x")
	// loadWords change what is installed, or load a program and run it.
	loadWords = set("dlx", "install", "i", "in", "ci", "add", "update", "up", "upgrade", "create", "init", "link", "import", "fetch", "rebuild", "clean-install", "install-test", "it", "cit",
		"publish", "unpublish", "login", "deploy", "audit", "outdated", "self-update", "set")
	ownScripts = map[string]string{"test": "test", "t": "test", "tst": "test", "start": "start", "stop": "stop", "restart": "restart"}
)

// manager reads the arguments of a package manager.
func (in *inspection) manager(at place, name string, args []string, everywhere bool) {
	npm := name == "npm"
	var rest, extra []string
	guess := false // an option that is not known stood before the script: its value may be any word
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			extra = append(extra, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") {
			rest = append(rest, a)
			if !npm && !guess && (len(rest) == 2 || !runWord(name, a)) {
				extra = args[i+1:] // all of it is the script's
				break
			}
			continue
		}
		flag, value, given := strings.Cut(a, "=")
		takes := func() string {
			if !given && i+1 < len(args) {
				i++
				value = args[i]
			}
			return value
		}
		if folderFlags[name][flag] {
			to := in.t.folder(at.dir, takes())
			switch {
			case !to.ok:
				in.doubt(UnknownFolder, value)
				at.lost = true
			case npm && in.t.readPackage(to.rel).state == missing:
				in.refuse(NotFound, to.rel+"/package.json") // it looks no further up
				return
			default:
				at.dir = to.rel
			}
			continue
		}
		switch flag {
		case "-s", "--silent":
		case "--loglevel":
			takes()
		case "-w", "--workspace", "--filter", "-F":
			if !(flag == "-w" && name == "pnpm") {
				takes()
			}
			everywhere = true
		case "-r", "--recursive", "--workspaces", "-ws", "-W", "--workspace-root", "--include-workspace-root":
			everywhere = true
		default:
			named := len(rest) > 1 || len(rest) == 1 && !runWord(name, rest[0])
			guess = guess || !given && !named
		}
	}
	if !npm {
		in.managerSetup(name, at.dir) // whatever it is told to do
	}
	if guess {
		in.guessed(at, name, append(rest, extra...))
		return
	}
	if len(rest) == 0 {
		if npm {
			in.refuse(NotFound, name)
		} else {
			in.refuse(Loads, name) // yarn alone installs
		}
		return
	}
	first, after := rest[0], append(slices.Clone(rest[1:]), extra...)
	next := ""
	if len(after) > 0 {
		next = after[0]
	}
	switch {
	case runWord(name, first):
		if len(rest) < 2 {
			next = ""
		} else {
			after = after[1:]
		}
		in.runScript(at, name, next, after, everywhere)
	case execWords[first]:
		in.tool(at, after)
	case first == "workspace" && len(after) > 1:
		in.everyPackage()
		in.manager(at, name, after[1:], true)
	case first == "workspaces":
		in.everyPackage()
		if i := slices.IndexFunc(after, func(w string) bool { return runWord(name, w) }); i >= 0 {
			in.manager(at, name, after[i:], true)
		} else {
			in.refuse(NotFound, name+" workspaces")
		}
	case loadWords[first]:
		in.refuse(Loads, name+" "+first)
	case name == "bun" && (first == "test" || first == "build"):
		// Its own, whatever the scripts are called.
	case ownScripts[first] != "" && (npm || name == "pnpm" || first[0] != 't' || first == "test"): // "yarn t" is a script t
		in.script(at, name, ownScripts[first], after, everywhere, false)
	case npm:
		in.refuse(NotFound, name+" "+first)
	default:
		// A script or a program by its name alone; a word of the manager's own
		// goes before both, and there are more of them than are known here.
		in.runScript(at, name, first, after, everywhere)
	}
}

// runScript is "run": of a script, and where there is none, for some managers
// of a program of the installed packages.
func (in *inspection) runScript(at place, manager, name string, extra []string, everywhere bool) {
	pattern := manager == "pnpm" && strings.HasPrefix(name, "/")
	if pattern {
		in.doubt(AnyPackage, name)
	}
	if manager != "npm" && !everywhere && !at.lost && !pattern && name != "" && !servesOrShips(name) {
		p := in.t.readPackage(in.nearest(at.dir))
		if strings.TrimSpace(p.Scripts[name]) == "" && in.hasTool(at, name) {
			in.program(at, programName(name), extra, nil)
			return
		}
	}
	in.script(at, manager, name, extra, everywhere, pattern)
}

// guessed is for a manager whose words cannot be told from the values of its
// options: whatever may be a script is followed.
func (in *inspection) guessed(at place, manager string, words []string) {
	in.managerSetup(manager, in.nearest(at.dir))
	scripts := in.t.readPackage(in.nearest(at.dir)).Scripts
	any := at.lost
	for i, w := range words {
		if runWord(manager, w) {
			continue
		}
		if own := ownScripts[w]; own != "" {
			w = own
		}
		switch {
		case servesOrShips(w):
			in.refuse(NotACheck, w)
			return
		case i < 2 && loadWords[w]:
			in.refuse(Loads, manager+" "+w)
			return
		case strings.TrimSpace(scripts[w]) != "":
			any = true
			in.script(at, manager, w, nil, false, false)
		}
	}
	if !any {
		in.refuse(NotFound, strings.Join(words, " "))
	}
}
