package commands

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// What is known here of programs keeps a command that serves, ships or loads
// off the list; it is no guard against one that hides it. What runs is what a
// person has read and allowed, and the rules on commands.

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

// servesOrShips reports the name of a script or a target that is not a check.
func servesOrShips(name string) bool {
	words := nameRe.Split(strings.ToLower(name), -1)
	check := checkWords[words[0]]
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
func (in *inspection) program(dir, name string, args, bases []string) {
	if in.refused {
		return
	}
	for _, a := range args {
		if manager, script, ok := strings.Cut(a, ":"); ok && managers[manager] && !managers[name] { // concurrently "npm:test"
			in.script(dir, script, false)
		}
	}
	plain := withoutFlags(args)
	word := ""
	if len(plain) > 0 {
		word = strings.ToLower(plain[0])
	}

	switch name {
	case "npm", "pnpm", "yarn", "yarnpkg", "bun":
		in.manager(dir, name, args, false)
		return
	case "npx", "bunx", "pnpx":
		in.tool(dir, args)
		return
	}
	if words, ok := loaders[name]; ok && (words[0] == "" || slices.Contains(words, word)) {
		in.refused = true
		return
	}
	switch {
	case sayers[name]:
		return
	case servers[name], bareServes[name] && word == "", frameworks[name] && serveWords[word], word == "deploy", word == "publish", word == "release":
		in.refused = true
		return
	case slices.ContainsFunc(args, func(a string) bool {
		return a == "--watch" || a == "--watchAll" || a == "--watch=true" || a == "--watchAll=true" || a == "-w" && watchers[name]
	}):
		in.refused = true
		return
	}

	switch {
	case name == "go":
		if word == "get" || (word == "run" || word == "install") && slices.ContainsFunc(plain, func(a string) bool { return strings.Contains(a, "@") }) {
			in.refused = true
		}
		in.c.Hidden = in.c.Hidden || word == "run" || word == "generate" || word == "tool"
	case interpreters[name]:
		in.c.Hidden = true
		if i := slices.Index(args, "-m"); i >= 0 && i+1 < len(args) { // python -m pip install
			in.program(dir, args[i+1], args[i+2:], bases)
		}
		if i := slices.Index(args, "--run"); i >= 0 && i+1 < len(args) {
			in.script(dir, args[i+1], false)
		}
		if name == "deno" && slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, "://") }) {
			in.refused = true
		}
	case listRunners[name]:
		for _, a := range plain {
			if !strings.Contains(a, "://") && !numberRe.MatchString(a) {
				in.script(dir, strings.Fields(a + " x")[0], false)
			}
		}
	case everywhereRunners[name]:
		for _, a := range plain {
			if a != "run" && a != "run-many" && a != "affected" {
				in.script(dir, a, true)
			}
		}
		in.everyPackage()
	}
	if files, ok := runners[name]; ok {
		in.c.Hidden = true
		if name != "docker" && name != "podman" && slices.ContainsFunc(plain, func(a string) bool { return servesOrShips(a) || a == "run" && name != "cargo" }) {
			in.refused = true
			return
		}
		for _, base := range append([]string{dir}, bases...) {
			for _, f := range files {
				in.addIfThere(path.Join(base, f))
			}
		}
	}
}

func withoutFlags(args []string) []string {
	return slices.DeleteFunc(slices.Clone(args), func(a string) bool { return strings.HasPrefix(a, "-") || assignRe.MatchString(a) })
}

// tool is npx and its like: one that is not installed is loaded, and so is one
// asked for by version.
func (in *inspection) tool(dir string, args []string) {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch flag, _, _ := strings.Cut(args[0], "="); flag {
		case "-p", "--package", "-c", "--call":
			in.refused = true
			return
		}
		args = args[1:]
	}
	if len(args) == 0 {
		return
	}
	name := args[0]
	if strings.LastIndex(name, "@") > 0 || strings.ContainsAny(name, "$%") ||
		in.t.installed(dir, ".bin/"+name) == "" && in.t.installed(dir, ".bin/"+name+".cmd") == "" {
		in.refused = true
		return
	}
	in.program(dir, programName(name), args[1:], nil)
}

var (
	runWords  = set("run", "run-script", "rum", "urn")
	execWords = set("exec", "x")
	// loadWords change what is installed, or load a program and run it.
	loadWords = set("dlx", "install", "i", "in", "ci", "add", "update", "up", "upgrade", "create", "init", "link", "import", "fetch", "rebuild", "clean-install", "install-test", "it", "cit",
		"publish", "unpublish", "login", "deploy", "audit", "outdated", "self-update", "set")
	ownScripts = map[string]string{"test": "test", "t": "test", "tst": "test", "start": "start", "stop": "stop", "restart": "restart"}
)

// manager reads the arguments of a package manager.
func (in *inspection) manager(dir, name string, args []string, everywhere bool) {
	in.managerSetup(in.packageDir(dir))
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		if !strings.HasPrefix(a, "-") {
			rest = append(rest, a)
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
		switch flag {
		case "-w", "--workspace", "--filter", "-F":
			if !(flag == "-w" && name == "pnpm") {
				takes()
			}
			everywhere = true
		case "-r", "--recursive", "--workspaces", "-ws", "-W", "--workspace-root", "--include-workspace-root":
			everywhere = true
		case "--prefix", "--dir", "-C", "--cwd":
			if to, ok := in.folder(dir, takes()); ok {
				dir = to
				in.managerSetup(in.packageDir(dir))
			} else {
				everywhere = true
			}
		}
	}
	scripts := in.t.packages[in.packageDir(dir)].Scripts
	known := func(w string) bool {
		return runWords[w] || execWords[w] || loadWords[w] || ownScripts[w] != "" || w == "workspace" || w == "workspaces" || w == "--"
	}
	if len(rest) > 0 && !known(rest[0]) && scripts[rest[0]] == "" {
		// npm --loglevel silent run test: the first word is a flag's value.
		if i := slices.IndexFunc(rest, func(w string) bool { return runWords[w] }); i > 0 {
			rest = rest[i:]
		}
	}
	if len(rest) == 0 {
		if name == "yarn" || name == "yarnpkg" {
			in.refused = true // it installs
		}
		return
	}
	first, after := rest[0], rest[1:]
	if len(after) > 0 && after[0] == "--" {
		after = after[1:]
	}
	next := ""
	if len(after) > 0 {
		next = after[0]
	}
	yarnLike := name != "npm"
	switch {
	case runWords[first]:
		in.script(dir, next, everywhere)
	case execWords[first]:
		in.tool(dir, after)
	case first == "workspace" && len(after) > 1:
		in.everyPackage()
		in.manager(dir, name, after[1:], true)
	case first == "workspaces":
		in.everyPackage()
		if i := slices.IndexFunc(after, func(w string) bool { return runWords[w] }); i >= 0 {
			in.manager(dir, name, after[i:], true)
		} else {
			in.refused = true
		}
	case loadWords[first]:
		in.refused = true
	case name == "bun" && (first == "test" || first == "build"):
		// Its own, whatever the scripts are called.
	case ownScripts[first] != "":
		in.script(dir, ownScripts[first], everywhere)
	case yarnLike && (scripts[first] != "" || everywhere || servesOrShips(first)):
		in.script(dir, first, everywhere)
	case yarnLike:
		in.program(dir, programName(first), after, nil) // a tool of node_modules
	}
}
