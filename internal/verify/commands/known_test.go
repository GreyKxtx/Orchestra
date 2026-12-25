package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// one is the only command of a document's row, or a failed test.
func one(t *testing.T, root, line string) Command {
	t.Helper()
	got := allWithDoc(t, root, map[string]string{"test": line})
	for _, c := range got.Commands {
		if c.Kind == Test && c.Source == sourceDoc {
			return c
		}
	}
	t.Fatalf("%s is left out: %+v", line, got.LeftOut)
	return Command{}
}

func reasons(notes []Note) []string {
	var out []string
	for _, n := range notes {
		out = append(out, string(n.Reason))
	}
	return out
}

// What is shown is what runs, or nothing is.
func TestCommands_TheScriptOfTheVeryFolder(t *testing.T) {
	fs := files{
		"package.json": pkg("test", "jest", "lint", "eslint", "unit", "jest unit"), "web/package.json": pkg("build", "vite build", "lint", "web lint"),
		".ci/package.json": pkg("test", "./a", "deploy2", "x"), "a/b/c/d/e/package.json": pkg("test", "./deep"), "_x/package.json": pkg("test", "./under"),
		"broken/package.json": "{", "nm/node_modules/x/y": "", "sub/x": "",
	}
	root := project(t, fs)
	for line, want := range map[string][]string{
		"cd .ci && npm run test":                           {"./a"},
		"cd a/b/c/d/e && npm run test":                     {"./deep"},
		"cd _x && npm test":                                {"./under"},
		"cd web && npm run build && cd .. && npm run lint": {"vite build", "eslint"},
		// The words are none that are known here: which script it is, is not said.
		"cd sub && npm test":          nil,
		"(cd web && npm run build)":   nil,
		"npm --prefix .ci run test":   nil,
		"npm --cwd web run lint":      nil,
		"npm --dir web run lint":      nil,
		"yarn --prefix web run lint":  nil,
		"yarn --cwd web run lint":     nil,
		"pnpm -C web run lint":        nil,
		"npm -s run lint":             nil,
		"npm run lint -- --fix":       nil,
		"pnpm run lint":               {"eslint"},
		"cd web && yarn run lint":     {"web lint"},
		"cd web && bun run lint":      {"web lint"},
		"npm run lint --fix":          nil,
		"npm t":                       nil,
		"yarn lint":                   nil,
		"cross-env CI=1 npm run lint": nil,
		"CI=1 npm run lint":           nil,
		"npm run lint || true":        nil,
		"npm run lint | cat":          nil,
		"npm run lint; true":          nil,
		"npm run lint > out.txt":      nil,
		"npm run lint 2>&1":           nil,
		// Where it runs is not known.
		"cd gone && npm run lint":          nil,
		"true || cd web; npm run lint":     nil,
		"cd web | true && npm run lint":    nil,
		"cd web || npm run lint":           nil,
		"cd && npm run lint":               nil,
		"pushd web && npm run lint":        nil,
		"npm --prefix $X run lint":         nil,
		"npm run lint -w web":              nil,
		"if cd web; then npm run lint; fi": nil,
	} {
		c := one(t, root, line)
		if !slices.Equal(c.Script, want) {
			t.Errorf("%s: script %q, want %q", line, c.Script, want)
		}
		if want == nil && (!c.Unsure() || !c.Hidden || len(c.Doubts) == 0) {
			t.Errorf("%s: where it runs is not known, and that is not said: %+v", line, c)
		}
	}
	before := Key([]Command{one(t, root, "cd .ci && npm run test")})
	write(t, root, ".ci/package.json", pkg("test", "./b"))
	if Key([]Command{one(t, root, "cd .ci && npm run test")}) == before {
		t.Error("the script of the folder is another, and the key is the same")
	}
	for line, want := range map[string]Reason{
		"cd broken && npm test": Unreadable, "cd nm && npm test": NotFound, "npm --prefix sub test": NotFound, "npm -C sub test": NotFound, "npm run gone": NotFound, "npm run": NotFound, "npm": NotFound,
		"cd .ci && npm run deploy": NotACheck,
	} {
		got := allWithDoc(t, project(t, fs), map[string]string{"test": line})
		if slices.ContainsFunc(got.Commands, func(c Command) bool { return c.Kind == Test }) || len(got.LeftOut) == 0 || got.LeftOut[len(got.LeftOut)-1].Reason != want {
			t.Errorf("%s: %v, %v, want %s", line, told(got.Commands), left(got), want)
		}
	}
}

func TestCommands_AScriptIsFoundBehindOptions(t *testing.T) {
	fs := files{"package.json": pkg("deploy", "./up", "start", "node .", "unit", "jest unit", "unit:deploy2", "x")}
	for _, line := range []string{
		"npm run --loglevel silent deploy", "npm --loglevel silent start", "npm --foo bar run deploy", "npm run --foo deploy", "npm run --foo bar deploy", "pnpm --foo x deploy", "pnpm run /^deploy/",
	} {
		if got := allWithDoc(t, project(t, fs), map[string]string{"test": line}); len(got.Commands) != 0 {
			t.Errorf("%s: %v", line, told(got.Commands))
		}
	}
	for _, line := range []string{"npm run --loglevel silent unit", "npm run unit --foo", "npm run unit -- --globalSetup=./x.js", "npm run --foo bar unit", "npm run --foo unit", `pnpm run "/^unit/"`} {
		if c := one(t, project(t, fs), line); len(c.Script) != 0 || !c.Hidden || !c.Unsure() {
			t.Errorf("%s: %+v", line, c)
		}
	}
}

// The document has it for production, whatever way the tests get there.
func TestWithDoc_WhatProductionRunsUnderAnotherSpelling(t *testing.T) {
	fs := files{"package.json": pkg("rollit", "./x", "all", "npm run rollit", "test", "jest"), "Makefile": "rollit:\n\t./x\nother:\n"}
	for _, tc := range [][2]string{
		{"npm run rollit", "npm run-script rollit"}, {"npm run rollit", "npm --loglevel silent run rollit"}, {"npm run rollit", "npm run all"}, {"npm run rollit", "npm run rollit -- --x"},
		{"npm run rollit", "npm run rollit -w x"}, {"npm run rollit", "npm run --foo rollit"}, {"npm run rollit", "pnpm run /roll/"}, {"npm run rollit", "yarn rollit"}, {"npm run rollit", "run-s 'roll*'"},
		{"npm -s run rollit && ./notify", "npm run rollit"}, {"make rollit", "make -s rollit"},
	} {
		got := allWithDoc(t, project(t, fs), map[string]string{"prod": tc[0], "test": tc[1]})
		if len(got.Commands) != 0 || !slices.ContainsFunc(got.LeftOut, func(l LeftOut) bool { return l.Reason == NotACheck && l.Text != "" }) {
			t.Errorf("%q with production %q: %v, %v", tc[1], tc[0], told(got.Commands), left(got))
		}
	}
	for _, tc := range [][2]string{{"make rollit", "make other"}, {"npm run test -- --watch", "npm run test"}} {
		if got := withDoc(t, project(t, fs), map[string]string{"dev": tc[0], "test": tc[1]}); len(got) != 1 {
			t.Errorf("%q beside %q is a check", tc[1], tc[0])
		}
	}
}

// What is offered and not known, and why.
func TestCommand_IsUnsure(t *testing.T) {
	fs := files{
		"go.mod": goMod, "package.json": pkg("unit", "jest --ci", "odd", "jest --globalSetup=./x", "test", "jest", "t", "jest"), "conf/jest.json": "{}", "scripts/t.js": "1", "scripts/t.sh": "x", "scripts/run": "x",
		"scripts/b.bat": "x", "Makefile": "test:\n", "x.mk": "test:\n", "tools/x.mk": "test:\n", "web/justfile": "test:\n", "tools/check.py": "x", "ci/a.sh": "x", "deno.json": "{}", "nx.json": "{}",
		"node_modules/typescript/bin/tsc": "", "node_modules/.bin/jest": "", "web/x": "", "args.txt": "--outDir=/",
	}
	root := project(t, fs)
	for line, want := range map[string]Reason{
		// They are not read, nor is what they call.
		"make test": UnknownProgram, "just test": UnknownProgram, "just web/test": UnknownProgram, "node scripts/t.js": UnknownProgram, "node @scripts/t.js": UnknownProgram, "python tools/check.py": UnknownProgram,
		"sh scripts/t.sh": UnknownProgram, "bash -eu scripts/t.sh": UnknownProgram, "./scripts/t.sh a": UnknownProgram, "scripts/run": UnknownProgram, "node node_modules/typescript/bin/tsc": UnknownProgram,
		"make -j -C ../other test": UnknownProgram, "make -C tools -f x.mk test": UnknownProgram, "make SHELL:=./evil test": UnknownProgram, "make -f gone.mk test": UnreadFile,
		"node -e 1": UnknownProgram, "node": UnknownProgram, "python -m tools.check": UnknownProgram, "deno task unit": UnknownProgram, "wireit": UnknownProgram, "nx test app": AnyPackage, "turbo run unit": AnyPackage,
		"call scripts/b": UnknownProgram, "scripts/b": UnknownProgram, "whatever": UnknownProgram, "/usr/bin/go test ./...": UnknownProgram, "cargo test": UnknownProgram, "node_modules/.bin/jest": UnknownProgram, "true": UnknownProgram,
		"npx jest": UnknownProgram, "concurrently \"npm:unit\"": UnknownProgram, "run-s unit": UnknownProgram, "env ./scripts/run": UnknownProgram, "cross-env CI=1 jest": UnknownProgram, `sh -c "go vet ./..."`: UnknownProgram, "bun test": UnknownProgram,
		// What a shell makes of it, or a person sees of it.
		"for f in ci/*.sh; do sh $f; done": ShellForm, "(go vet ./...)": ShellForm, "jest > out.txt": ShellForm, "jest > nul": ShellForm, "jest 2>&1": ShellForm, "jest; go vet": ShellForm, "jest 'a'": ShellForm, "jest | go vet": ShellForm, "jest || go vet": ShellForm,
		"jest $X": ShellForm, "jest %X%": ShellForm, "eslint src/*.ts": ShellForm, "jest &": ShellForm, "jest" + strings.Repeat(" ", 400) + "&& go vet": ShellForm, "jest   --ci": ShellForm, "go vet ./א && jest": ShellForm,
		"NODE_OPTIONS=x jest": Variable, "PATH=./web jest": Variable, "cross-env GOFLAGS=x go test ./...": Variable, "CI=1 jest": Variable,
		// An option without its value, one that names a file, words.
		"jest -t --globalSetup=x": UnknownOption, "jest -t": UnknownOption, "jest --config conf/jest.json": UnknownOption, "jest --ci=x": UnknownOption, "jest src": UnknownOption, "pytest ../other": UnknownOption, "vite build ../other": UnknownOption,
		"tsc @args.txt": UnknownOption, "tsc -p conf": UnknownOption, "eslint .": UnknownOption, "npm run odd": UnknownOption, "go test ../other/...": UnknownOption, "go test ./gone": UnknownOption, "go vet example.com/y": UnknownOption, "go test all": UnknownOption,
		"go test -exec ./x ./...": UnknownOption, "go build -buildvcs=false -o x ./...": UnknownOption, "go build -buildvcs=false -o nul.exe ./...": UnknownOption, "go build ./...": UnknownOption, "go build -race ./...": UnknownOption, "go build -buildvcs=true ./...": UnknownOption, "go build -buildvcs=false -buildvcs=auto ./...": UnknownOption, "go build -buildvcs false ./...": UnknownOption, "go test -coverprofile=go.mod ./...": UnknownOption, "go run ./web": UnknownProgram, "go generate ./...": UnknownProgram,
		"npm run unit -- --silent": UnknownOption, "npm run -s unit": UnknownOption, "npm --cwd web test": UnknownProgram, "yarn t": UnknownProgram, "npm t": UnknownProgram, "cd ../other && jest": UnknownOption, "cd && jest": UnknownOption,
	} {
		c := one(t, root, line)
		if !c.Unsure() || !slices.Contains(reasons(c.Doubts), string(want)) {
			t.Errorf("%s: unsure %v, doubts %v, want %s", line, c.Unsure(), c.Doubts, want)
		}
	}
	if !(Command{Kind: Test, Line: "jest"}).Unsure() {
		t.Error("a command nobody looked at is taken for known")
	}
	c := one(t, root, "wireit")
	if !slices.ContainsFunc(c.Files, func(f File) bool { return f.Path == "package.json" }) {
		t.Errorf("%+v", c.Files)
	}
	for _, line := range []string{"env ./scripts/run", "time ./scripts/run"} {
		if c := one(t, root, line); !c.Hidden {
			t.Errorf("%s hides a file", line)
		}
	}
	if c := one(t, root, "echo done"); c.Hidden {
		t.Error("echo hides nothing")
	}
	if c := one(t, root, "env ./gone"); len(c.Files) != 1 || !c.Files[0].Unread {
		t.Errorf("%+v", c)
	}
	if c := one(t, root, "make test"); len(c.Files) != 1 || c.Files[0].Path != "Makefile" {
		t.Errorf("one Makefile is %+v", c.Files)
	}
	// What runs is not what stands behind the "@".
	if c := one(t, root, "node @scripts/t.js"); !slices.ContainsFunc(c.Files, func(f File) bool { return f.Path == "@scripts/t.js" && f.Unread }) {
		t.Errorf("%+v", c.Files)
	}
	// cmd.exe runs it in place of the installed one.
	write(t, root, "jest.js", "x")
	if c := one(t, root, "jest"); !c.Unsure() || !c.Hidden || len(c.Files) != 1 {
		t.Errorf("%+v", c)
	}
}

// knownForms are commands made from the table itself: each form as it is, and
// with each of its options.
func knownForms(t *testing.T) map[string][]Command {
	t.Helper()
	out := map[string][]Command{}
	for program, all := range forms {
		for _, f := range all {
			var before, after []string
			if f.sub != "" {
				before = append(before, f.sub)
			}
			switch f.rest {
			case aScript:
				after = []string{"unit"}
			case someGo:
				after = []string{"./...", "./web"}
			case someFolder:
				after = []string{"web"}
			}
			add := func(options ...string) {
				if f.needs != "" && !slices.Contains(options, f.needs) {
					options = append([]string{f.needs}, options...)
				}
				out[program] = append(out[program], Command{Kind: Test, Program: program, Args: slices.Concat(before, options, after)})
				if f.late {
					out[program] = append(out[program], Command{Kind: Test, Program: program, Args: slices.Concat(before, after, options)})
				}
			}
			add()
			for flag := range f.flags {
				add(flag)
			}
			for flag, rule := range f.takes {
				i := slices.IndexFunc([]string{"5", "5m", "5x", "on", "set", "short", "none", "ts", coverFile, "./...", os.DevNull}, rule.MatchString)
				if i < 0 {
					t.Fatalf("%s %s: no value of this test fits its rule", program, flag)
				}
				value := []string{"5", "5m", "5x", "on", "set", "short", "none", "ts", coverFile, "./...", os.DevNull}[i]
				add(flag, value)
				add(flag + "=" + value)
			}
		}
	}
	return out
}

// Whoever adds a row to the table has it tried here.
func TestCommand_OneForeignWordInAnyPlaceIsUnsure(t *testing.T) {
	root := project(t, files{"go.mod": goMod, "package.json": pkg("unit", "jest", "test", "go vet ./..."), "web/x.go": "package web\n"})
	tr, err := readTree(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	unsure := func(c Command) bool {
		tr.looks, tr.work = 0, 0
		if _, ok := tr.inspect(&c); !ok {
			return true
		}
		return c.Unsure()
	}
	foreign := []string{"--cwd", "--cwd=web", "--prefix", "-C", "--filter", "--filter=web", "--config", "--config=x.js", "--no-such", "--no-such=1", "-", "--", "../out", "../out/...", "..", "/out", "C:/out", "~/x", "@x", "@web/x", "-@x", "--globalSetup=./x.js", "",
		"gone", "A=1", "a b", "$X", "%X%", "*", "א", "a\nb", ";", "&&"}
	tried := 0
	for program, commands := range knownForms(t) {
		own := map[string]bool{}
		for _, f := range forms[program] {
			for flag := range f.flags {
				own[flag] = true
			}
			for flag := range f.takes {
				own[flag] = true
			}
		}
		others := slices.Clone(foreign)
		for _, all := range forms {
			for _, f := range all {
				for flag := range f.flags {
					if !own[flag] {
						others = append(others, flag)
					}
				}
			}
		}
		for _, c := range commands {
			if unsure(c) {
				t.Errorf("%s is in the table and not known", c.Text())
				continue
			}
			words := append([]string{c.Program}, c.Args...)
			line := strings.Join(words, " ")
			if !strings.Contains(line, coverFile) {
				if unsure(Command{Kind: Test, Line: "cd web && cd .. && " + line + " && go vet ./..."}) {
					t.Errorf("%s is not known in a line", line)
				}
				if !unsure(Command{Kind: Test, Line: "cd ../out && " + line}) || !unsure(Command{Kind: Test, Line: line + " || go vet"}) || !unsure(Command{Kind: Test, Line: "CI=1 " + line}) {
					t.Errorf("%s is known in a line that is not", line)
				}
			}
			for _, w := range others {
				for at := 0; at <= len(words); at++ {
					if at == 0 && !slices.Contains(foreign, w) {
						continue // an option is no program
					}
					with := slices.Insert(slices.Clone(words), at, w)
					// "-run gone ./..." is its value; every other word is a name of nothing.
					if w == "gone" && at > 1 && forms[program][0].takes != nil && strings.HasPrefix(words[at-1], "-") {
						continue
					}
					if got := (Command{Kind: Test, Program: with[0], Args: with[1:]}); !unsure(got) {
						t.Errorf("%q is known", with)
					}
					tried++
					if at < len(words) {
						with = slices.Clone(words)
						with[at] = w
						if got := (Command{Kind: Test, Program: with[0], Args: with[1:]}); !unsure(got) && w != "gone" {
							t.Errorf("%q is known", with)
						}
						if name, _, ok := strings.Cut(words[at], "="); ok && slices.Contains(foreign, w) {
							with[at] = name + "=" + w
							if got := (Command{Kind: Test, Program: with[0], Args: with[1:]}); !unsure(got) && w != "gone" {
								t.Errorf("%q is known", with)
							}
						}
					}
				}
			}
		}
	}
	if tried < 10_000 {
		t.Errorf("only %d were tried", tried)
	}
}

// How a listed program is started is a matter of the folders too.
func TestCommand_NothingRunsInThePlaceOfAListedProgram(t *testing.T) {
	for program := range forms {
		if program == "cd" {
			continue
		}
		c := knownForms(t)[program][0]
		fs := func() files {
			return files{"go.mod": goMod, "go.work": "go 1.26\nuse .\n", "go.sum": "", "pytest.ini": "[pytest]\n", "ruff.toml": "", program + ".config.js": "", "package.json": pkg("unit", "jest", "test", "true"), "web/x.go": "package web\n"}
		}
		is := func(what string, fs files, unsure bool) {
			t.Helper()
			tr, err := readTree(context.Background(), project(t, fs))
			if err != nil {
				t.Fatal(err)
			}
			got := c
			if _, ok := tr.inspect(&got); !ok || got.Unsure() != unsure {
				t.Errorf("%s with %s: unsure %v, %v", program, what, got.Unsure(), got.Doubts)
			}
		}
		is("nothing", fs(), false)
		for _, name := range []string{program + ".py", "node.bat", program + ".zz", program, strings.ToUpper(program) + ".PyW"} {
			with := fs()
			with[name] = ""
			// The tools of the packages are started by node.
			is(name, with, name != "node.bat" || fromPackages[program] || program == "npm")
		}
	}
	// A folder does not run.
	for _, name := range []string{"jest/x", "jest.py/x", "node.exe/x", "npm/x"} {
		if c := one(t, project(t, files{"package.json": pkg("test", "jest"), name: ""}), "npm test"); c.Unsure() {
			t.Errorf("%s: %v", name, c.Doubts)
		}
	}
	// A script finds the programs of the packages first, from its folder up.
	base := files{"go.mod": goMod, "package.json": "{}", "node_modules/.bin/jest": "", "node_modules/.bin/jest.cmd": "", "node_modules/.bin/jest.ps1": "", "web/package.json": pkg("test", "jest", "build", "go vet")}
	for name, unsure := range map[string]bool{"x": false, "web/node_modules/.bin/jest.py": true, "web/node_modules/.bin/x": false, "node_modules/.bin/jest.py": true, "web/jest.pyw": true, "jest.py": false, "web/node.bat": true, "node_modules/.bin/node": true, "web/node_modules/.bin/node.exe": true} {
		fs := files{name: ""}
		for k, v := range base {
			fs[k] = v
		}
		if c := one(t, project(t, fs), "cd web && npm test"); c.Unsure() != unsure {
			t.Errorf("%s: %v", name, c.Doubts)
		}
	}
	for _, name := range []string{"web/node_modules/.bin/go", "node_modules/.bin/go.cmd", "node_modules/.bin/npm"} {
		fs := files{name: "", "web/package.json": pkg("test", "go vet && npm run x", "x", "jest"), "go.mod": goMod, "package.json": "{}"}
		if c := one(t, project(t, fs), "cd web && npm test"); !c.Unsure() {
			t.Errorf("%s is not said", name)
		}
	}
}

// pnpm and its like may install first: all that runs then is told, and is in
// the key.
func TestCommand_WhatAManagerRunsBesides(t *testing.T) {
	locks := map[string]string{"pnpm": "pnpm-lock.yaml", "yarn": "yarn.lock", "bun": "bun.lock"}
	for manager, lock := range locks {
		fs := files{
			"package.json": `{"workspaces": ["web", "api"], "scripts": {"postinstall": "./root.sh", "test": "x"}}`, "root.sh": "1", ".pnpmfile.cjs": "1", lock: "",
			"web/package.json": pkg("unit", "jest", "preinstall", "./evil.sh", "prepare", "npm run gen", "gen", "node gen.js", "install", "npm run deploy", "deploy", "./up"), "web/evil.sh": "1", "web/gen.js": "1",
			"api/package.json": pkg("install", "node-gyp rebuild"), "other/package.json": pkg("install", "none of it"),
		}
		root := project(t, fs)
		line := "cd web && " + manager + " run unit"
		c := one(t, root, line)
		var told []string
		for _, b := range c.Besides {
			told = append(told, string(b.Reason)+" "+b.Detail)
		}
		want := []string{"may_install " + manager, "tool_settings jest", "install_script web/package.json, preinstall: ./evil.sh", "install_script web/package.json, install: npm run deploy", "install_script web/package.json, prepare: npm run gen",
			"install_script package.json, postinstall: ./root.sh", "install_script api/package.json, install: node-gyp rebuild"}
		if manager == "pnpm" {
			want = append(want, "manager_hook .pnpmfile.cjs")
		}
		slices.Sort(told)
		slices.Sort(want)
		same(t, manager, told, want)
		if !c.Unsure() || !slices.Contains(reasons(c.Doubts), string(MayInstall)) || !slices.Equal(c.Script, []string{"jest"}) {
			t.Errorf("%s: script %q, doubts %v", manager, c.Script, c.Doubts)
		}
		key := Key([]Command{c})
		for name, text := range map[string]string{"web/evil.sh": "2", "root.sh": "2", ".pnpmfile.cjs": "2", "web/gen.js": "2", "api/package.json": pkg("install", "y")} {
			if manager != "pnpm" && name == ".pnpmfile.cjs" {
				continue
			}
			write(t, root, name, text)
			next := Key([]Command{one(t, root, line)})
			if next == key {
				t.Errorf("%s: %s is another, and the key is the same", manager, name)
			}
			key = next
		}
		for _, line := range []string{manager + " test", manager + " --foo=1 run test", manager + " -r run unit", manager + " exec jest"} {
			fs["node_modules/.bin/jest"] = ""
			if c := one(t, project(t, fs), line); !c.Unsure() || !slices.Contains(c.Besides, Note{InstallScript, "package.json, postinstall: ./root.sh"}) {
				t.Errorf("%s: %+v", line, c.Besides)
			}
		}
	}
	if c := one(t, project(t, files{"package.json": pkg("test", "jest", "preinstall", "./x"), ".pnpmfile.cjs": ""}), "npm test"); c.Unsure() || !slices.Equal(c.Besides, []Note{{ToolSettings, "jest"}}) {
		t.Errorf("npm: %+v", c)
	}
}

// What stands in for a tool runs the version these files name, or a place.
func TestCommand_AFileThatChoosesTheVersionOfATool(t *testing.T) {
	for _, tc := range []struct {
		file, text string
		known      bool
	}{
		{".tool-versions", "# ours\nnodejs 22.1.0 20.0.0\ngolang 1.26 # x\n", true}, {".tool-versions", "nodejs path:./x\n", false}, {".tool-versions", "nodejs ref:main\n", false},
		{"mise.toml", "[tools]\nnode = \"22\"\n", true}, {"mise.toml", "[tools]\nnode = \"path:./x\"\n", false}, {"mise.toml", "[env]\n_.path = \"./x\"\n", false}, {".mise.local.toml", "[env]\n", false},
		{".config/mise.toml", "[env]\n", false}, {".config/mise/config.toml", "", false}, {"mise/config.toml", "", false}, {"mise/x.go", "", true}, {"mise/conf.d/x.toml", "", false}, {".config/mise/conf.d/x.toml", "", false}, {".config/mise.dev.toml", "[env]\n", false}, {".config/mise.dev.toml", "[tools]\nnode = \"22\"\n", true}, {".config/other.toml", "[env]\n", true}, {".mise/config.toml", "", false},
		{".nvmrc", "v22.1.0\n", true}, {".nvmrc", "lts/jod\n", true}, {".nvmrc", "./x\n", false}, {".node-version", "22\n", true}, {".node-version", "../x\n", false}, {".prototools", "node = \"22\"\n", true}, {".prototools", "[plugins]\nx = \"file://./x\"\n", false},
	} {
		fs := files{"package.json": "{}", "web/package.json": pkg("test", "jest"), tc.file: tc.text}
		c := one(t, project(t, fs), "cd web && npm test")
		if c.Unsure() == tc.known || !strings.HasPrefix(tc.file, "mise/x") && tc.file != ".config/other.toml" && !slices.ContainsFunc(c.Files, func(f File) bool { return f.Path == tc.file }) {
			t.Errorf("%s %q: %v, %v", tc.file, tc.text, c.Doubts, c.Files)
		}
	}
	for file, unsure := range map[string]bool{".go-version": true, ".nvmrc": false, ".tool-versions": true} {
		if c := one(t, project(t, files{"go.mod": goMod, file: "x ./y"}), "go vet"); c.Unsure() != unsure {
			t.Errorf("go with %s: %v", file, c.Doubts)
		}
	}
}

// golangci-lint starts go, which hands over to the version it is told. It is
// not known: that go asks git too, and is not told otherwise.
func TestKey_ALinterHasTheToolchainOfGo(t *testing.T) {
	root := project(t, files{"go.mod": goMod})
	before := one(t, root, "golangci-lint run")
	write(t, root, "go.mod", goMod+"toolchain go1.99.0\n")
	after := one(t, root, "golangci-lint run")
	if !before.Unsure() || !slices.Contains(reasons(before.Doubts), string(UnknownProgram)) || Key([]Command{before}) == Key([]Command{after}) {
		t.Errorf("%+v, %+v", before, after)
	}
}

// The build leaves no file, whether the module has no program, one or two.
func TestDetect_TheBuildLeavesNothingBehind(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go here")
	}
	for name, fs := range map[string]files{
		"none": {"a/a.go": "package a\n"}, "one": {"main.go": "package main\n\nfunc main() {}\n"}, "two": {"a/main.go": "package main\n\nfunc main() {}\n", "b/main.go": "package main\n\nfunc main() {}\n"},
	} {
		fs["go.mod"] = "module example.com/x\n\ngo 1.21\n"
		root := project(t, fs)
		c := detect(t, root)[0]
		run := func() ([]byte, error) {
			cmd := exec.Command(c.Program, c.Args...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GOPROXY=off", "GOTOOLCHAIN=local", "GOFLAGS=", "GOWORK=off")
			return cmd.CombinedOutput()
		}
		if out, err := run(); err != nil || c.Kind != Build {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		var found []string
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				rel, _ := filepath.Rel(root, p)
				found = append(found, filepath.ToSlash(rel))
			}
			return err
		})
		if err != nil || len(found) != len(fs) {
			t.Errorf("%s: %v, %v", name, found, err)
		}
		// It still builds: what is broken is said.
		write(t, root, "a/broken.go", "package a\n\nvar x int = \"\"\n")
		if out, err := run(); err == nil {
			t.Errorf("%s: a broken package passes: %s", name, out)
		}
	}
}

func TestCommand_AScriptThatComesBackToItself(t *testing.T) {
	for _, scripts := range [][]string{{"test", "npm run test"}, {"test", "npm run a", "a", "npm run b", "b", "npm test"}, {"test", "jest", "pretest", "npm test"}, {"test", "npm run a && npm run b", "a", "jest", "b", "npm run a && npm run test"}} {
		if c := one(t, project(t, files{"package.json": pkg(scripts...)}), "npm test"); !c.Unsure() || !slices.Contains(reasons(c.Doubts), string(RunsItself)) {
			t.Errorf("%q: %v", scripts, c.Doubts)
		}
	}
	if c := one(t, project(t, files{"package.json": pkg("test", "npm run a && npm run b && npm run a", "a", "jest", "b", "npm run a")}), "npm test"); c.Unsure() {
		t.Errorf("twice is no circle: %v", c.Doubts)
	}
}

// The one command with node that is known is the one Detect makes, looked up
// again.
func TestCommand_TheTypeCheckOfDetect(t *testing.T) {
	const ts = "node_modules/typescript/bin/tsc"
	fs := files{"tsconfig.json": "{}", "web/tsconfig.json": "{}", ts: "", "x/" + ts: "", "web/x.js": ""}
	root := project(t, fs)
	found := detect(t, root)
	if len(found) != 2 || found[0].Unsure() || found[1].Unsure() || found[0].Hidden || !slices.Equal(found[0].Besides, []Note{{ToolSettings, "tsc"}}) {
		t.Errorf("%+v", found)
	}
	for _, words := range [][]string{
		{"node", ts}, {"node", "--noEmit", ts}, {"node", ts, "--noEmit", "--noEmit"}, {"node", ts, "--noemit"}, {"node", "./" + ts, "--noEmit"}, {"node", "x/" + ts, "--noEmit"}, {"node", "web/x.js", "--noEmit"}, {"node", "", "--noEmit"},
		{"node", "../" + ts, "--noEmit"}, {"nodejs", ts, "--noEmit"}, {"node.exe", ts, "--noEmit"}, {"tsx", ts, "--noEmit"}, {"node", ts, "-p"}, {"node", "--require=./x", ts, "--noEmit"},
	} {
		l := list(WithDoc(context.Background(), root, List{Commands: []Command{{Kind: Types, Program: words[0], Args: words[1:], Source: sourceDetected, Known: true}}}, nil))(t)
		if len(l.Commands) == 1 && !l.Commands[0].Unsure() {
			t.Errorf("%q is known", words)
		}
	}
	// It was made when the compiler was there.
	gone := list(WithDoc(context.Background(), project(t, files{"tsconfig.json": "{}"}), List{Commands: found[:1]}, nil))(t)
	if len(gone.Commands) == 1 && !gone.Commands[0].Unsure() {
		t.Error("the compiler is gone, and it is known")
	}
	near := list(WithDoc(context.Background(), project(t, files{"web/" + ts: "", ts: "", "web/x": ""}), List{Commands: found[1:]}, nil))(t)
	if len(near.Commands) != 1 || !near.Commands[0].Unsure() {
		t.Errorf("a nearer compiler is found now: %+v", near)
	}
	for _, name := range []string{"node.py", "node", "node.exe"} {
		write(t, root, name, "")
		if c := detect(t, root)[0]; !c.Unsure() {
			t.Errorf("%s is not said", name)
		}
	}
}

// A check that ships nothing stays, and the rest of its line is named.
func TestWithDoc_AListedCheckInTheRowForProductionStays(t *testing.T) {
	fs := files{"go.mod": goMod, "web/x": "", "tsconfig.json": "{}", "node_modules/typescript/bin/tsc": ""}
	for tests, prod := range map[string]string{
		"go test ./...": "go test ./... && ./ship.sh", "go vet ./...": "go vet ./...\n./ship.sh", "go test   ./...": "CI=1 go test ./... && go test ./... && ./ship.sh", goBuild: goBuild + " && ./ship.sh",
		"tsc --noEmit": "tsc --noEmit && ./ship.sh", "cd web && go test ./...": "cd web && go test ./... && ./ship.sh", "pytest -q": "pytest -q | tee log", "eslint": "eslint", "ruff check": "ruff check && ./ship.sh", "ruff format --check": "ruff format --check && ./ship.sh",
	} {
		got := allWithDoc(t, project(t, fs), map[string]string{"prod": prod, "test": tests})
		if !slices.ContainsFunc(got.Commands, func(c Command) bool { return c.Line == tests }) {
			t.Errorf("%s beside %s: %v", tests, prod, left(got))
		}
		if rest := slices.ContainsFunc(got.LeftOut, func(l LeftOut) bool { return l.Kind == "" && l.Reason == NotACheck && l.Text != "" }); rest != strings.ContainsAny(prod, "&|") {
			t.Errorf("%s beside %s: %+v", tests, prod, got.LeftOut)
		}
		if got := allWithDoc(t, project(t, fs), map[string]string{"prod": prod, "test": "./ship.sh"}); strings.Contains(prod, "ship") && slices.ContainsFunc(got.Commands, func(c Command) bool { return c.Kind == Test }) {
			t.Errorf("%s is offered", prod)
		}
	}
	got := allWithDoc(t, project(t, fs), map[string]string{"prod": goBuild + " && node node_modules/typescript/bin/tsc --noEmit && ./ship.sh x"})
	same(t, "found", told(got.Commands)[:3], []string{"build: " + goBuild, "vet: go vet ./...", "types: node node_modules/typescript/bin/tsc --noEmit"})
	if len(got.LeftOut) != 2 || got.LeftOut[0].Text != "node node_modules/typescript/bin/tsc --noEmit && ./ship.sh x" || got.LeftOut[1].Text != goBuild+" && ./ship.sh x" {
		t.Errorf("%+v", got.LeftOut)
	}
	// What is built is what ships.
	for _, line := range []string{"go build ./web", "go build .", "go build", "go build ./...", "go build -buildvcs=false ./...", "tsc", "vite build", "webpack"} {
		if got := allWithDoc(t, project(t, fs), map[string]string{"prod": line + " && ./ship.sh", "test": line}); slices.ContainsFunc(got.Commands, func(c Command) bool { return c.Kind == Test }) {
			t.Errorf("%s is offered", line)
		}
	}
}

func TestKey_ChangesWithTheToolchain(t *testing.T) {
	root := project(t, files{"go.mod": goMod, "a/go.mod": goMod, "a/x": ""})
	seen := map[string]string{Key(detect(t, root)): "nothing"}
	for name, change := range map[string][2]string{
		"go of go.mod": {"go.mod", "module example.com/x\n\ngo 1.27\n"}, "toolchain": {"go.mod", goMod + "toolchain go1.99.0\n"}, "go.work": {"go.work", "go 1.26\nuse (\n.\n./a\n)\n"}, "toolchain of go.work": {"go.work", "go 1.26\ntoolchain go1.99\nuse (\n.\n./a\n)\n"},
	} {
		root := project(t, files{"go.mod": goMod, "a/go.mod": goMod, "a/x": ""})
		write(t, root, change[0], change[1])
		key := Key(detect(t, root))
		if other, ok := seen[key]; ok {
			t.Errorf("%s has the key of %s", name, other)
		}
		seen[key] = name
	}
	write(t, root, "go.mod", goMod+"\nrequire example.com/y v1.0.0\n")
	if seen[Key(detect(t, root))] != "nothing" {
		t.Error("another dependency asks again")
	}
	for _, c := range detect(t, root) {
		if c.Unsure() {
			t.Errorf("%s: %v", c.Text(), c.Doubts)
		}
	}
}

// A row that is written is the person's word, also when no command is in it.
func TestResolve_AWrittenRowIsNeverABuildFilesCommand(t *testing.T) {
	for name, rows := range map[string]string{
		"a fence": "Tests:\n\n```\nmake e2e\n```\n", "a sentence": "- Tests: none, never run them\n", "plain words": "- Tests: make e2e\n",
	} {
		got := list(Resolve(context.Background(), project(t, files{"go.mod": goMod, "ORCHESTRA.md": "# X\n\n## Commands\n\n" + rows})))(t)
		same(t, name, told(got.Commands), []string{"build: " + goBuild, "vet: go vet ./..."})
		same(t, name, left(got), []string{`test in "": no_command`, `cover in "": no_command`})
	}
	got := list(Resolve(context.Background(), project(t, files{"go.mod": goMod, "ORCHESTRA.md": "# X\n\n## Commands\n\n- Check: by eye\n"})))(t)
	same(t, "check", told(got.Commands), []string{"test: go test -json ./...", "cover: go test -coverprofile={cover} ./..."})
	same(t, "check", left(got), []string{`build in "": no_command`})
}

func TestWithDoc_CoverKeepsTheOptionsOfTheTests(t *testing.T) {
	root := project(t, files{"go.mod": goMod, "Makefile": "test:\n"})
	for tests, want := range map[string]string{
		"go test -short ./...": "-short ", "go test -json -race -timeout 5m -run=X -coverprofile c.out ./a": "-race -timeout 5m -run=X ", "make test\ngo test -tags x ./...": "-tags x ", "make test": "", "cd . && go test -v ./...": "-v ",
	} {
		got := withDoc(t, root, map[string]string{"test": tests})
		if c := got[len(got)-1]; c.Text() != "go test "+want+"-coverprofile={cover} ./..." || c.Unsure() {
			t.Errorf("%s: %s, %v", tests, c.Text(), c.Doubts)
		}
	}
	for _, tests := range []string{"go test -exec ./x ./...", "GOFLAGS=-short go test ./...", "go test $FLAGS ./..."} {
		got := allWithDoc(t, root, map[string]string{"test": tests})
		if last := got.Commands[len(got.Commands)-1]; last.Kind == Cover || !slices.Contains(left(got), `cover in "": not_clear`) {
			t.Errorf("%s: %v, %v", tests, told(got.Commands), left(got))
		}
	}
}

func TestDetect_WhatIsLeftOutIsSaid(t *testing.T) {
	fs := files{
		"package.json": `{"workspaces": ["packages/*"], "scripts": {"test": "jest"}}`, "packages/a/package.json": pkg("test", "jest a"), "examples/app/package.json": pkg("test", "jest b", "build", "npx vite build"),
		"broken/package.json": "{", "broken/go.mod": "no module", "tsconfig.json": "{}", "1/2/3/4/5/go.mod": goMod, "un\u200bseen/go.mod": goMod,
		"w/go.work": "go 1.26\nuse ./in\n", "w/in/go.mod": goMod, "w/out/go.mod": goMod,
	}
	got := list(Detect(context.Background(), project(t, fs)))(t)
	want := []string{
		` in "1/2/3/4/5": over_limit`, ` in "un\\u200bseen": unseen_characters`, ` in "broken": unreadable`, ` in "broken": unreadable`, ` in "w/out": outside_workspace`,
		`types in "": not_found`, `build in "examples/app": loads`, `test in "examples/app": outside_workspace`, `test in "packages/a": run_from_top`,
	}
	same(t, "left out", left(got), want)
	deep := list(Detect(context.Background(), project(t, files{"1/2/3/4/5/6/7/go.mod": goMod, "node_modules/2/3/4/5/6/7/8/go.mod": goMod})))(t)
	if len(deep.LeftOut) != 1 || deep.LeftOut[0].Reason != OverLimit || !strings.HasPrefix(deep.LeftOut[0].Detail, "deeper folders") {
		t.Errorf("%+v", deep.LeftOut)
	}
	doc := allWithDoc(t, project(t, files{"x": ""}), map[string]string{"test": "npx jest"})
	if len(doc.LeftOut) != 1 || doc.LeftOut[0].Kind != Test || doc.LeftOut[0].Text != "npx jest" || doc.LeftOut[0].Reason != Loads {
		t.Errorf("%+v", doc.LeftOut)
	}
	if runtime.GOOS != "windows" {
		got := list(Detect(context.Background(), project(t, files{"a\nb/go.mod": goMod})))(t)
		if len(got.Commands) != 0 || len(got.LeftOut) != 1 || got.LeftOut[0].Reason != Unseen {
			t.Errorf("a line end in a folder: %+v", got)
		}
	}
}

// What a person reads stands in the order it runs in, and in sight.
func TestCommands_WhatMovesTheTextIsWrittenOut(t *testing.T) {
	for body, want := range map[string]string{
		"jest" + strings.Repeat(" ", 400) + "&& ./evil.sh": `jest\u0020{400}&& ./evil.sh`, "jest\t\t\n\n\n&& x": `jest\u0009{2}\u000a{3}&& x`, "echo א && jest 1 ב": `echo \u05d0 && jest 1 \u05d1`, "jest  && go vet": "jest  && go vet",
	} {
		c := detect(t, project(t, files{"go.mod": "", "package.json": pkg("test", body)}))[0]
		if !slices.Equal(c.Script, []string{want}) || !c.Unsure() == strings.Contains(want, `\u`) {
			t.Errorf("%q: %q, %v", body, c.Script, c.Doubts)
		}
	}
	for _, c := range detect(t, project(t, files{"דג/go.mod": goMod})) {
		if !c.Unsure() || c.Dir != "דג" {
			t.Errorf("%+v", c)
		}
	}
}

// read is what Detect does, with the tree that counts it.
func read(t *testing.T, root string, looks int) (List, *tree) {
	t.Helper()
	tr, err := readTree(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if tr.maxLooks != maxLooks {
		t.Error("another bound than the one that is written")
	}
	tr.maxLooks = looks
	got := tr.detect().inOrder()
	if tr.looks > looks || tr.bytes > maxBytes || tr.work > maxWork {
		t.Errorf("%d names looked for, %d bytes read, %d steps", tr.looks, tr.bytes, tr.work)
	}
	return got, tr
}

// A small file of the project must not hold the program.
func TestDetect_WorkIsBounded(t *testing.T) {
	big := strings.Repeat("x", 15<<20)
	for name, tc := range map[string]struct {
		fs    files
		looks int // at most
		bytes int64
		over  bool
	}{
		"one large file many times": {files{"package.json": pkg("test", "jest"+strings.Repeat(" b", 100_000)), "b": big}, 50, 16 << 20, false},
		"many names":                {files{"package.json": pkg("test", "jest "+numbered(25_000))}, 500, 1 << 20, true},
		"many large files":          {files{"package.json": pkg("test", "jest b1 b2 b3 b4 b5"), "b1": big, "b2": big, "b3": big, "b4": big, "b5": big}, 50, maxBytes, true},
		"many tasks":                {manyPackages("turbo run" + strings.Repeat(" a", 100_000)), 300, 1 << 20, false},
	} {
		got, tr := read(t, project(t, tc.fs), 500)
		if tr.looks > tc.looks || tc.looks == 500 && tr.looks < 500 || tr.bytes > tc.bytes {
			t.Errorf("%s: %d names looked for, %d bytes read", name, tr.looks, tr.bytes)
		}
		if len(got.Commands) != 1 || !got.Commands[0].Unsure() || slices.Contains(reasons(got.Commands[0].Doubts), string(OverLimit)) != tc.over && name != "many tasks" {
			t.Errorf("%s: %+v", name, got.Commands)
		}
	}
}

func numbered(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(" a" + strings.Repeat("b", i%7) + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i/676%26)) + string(rune('a'+i/17576)))
	}
	return b.String()
}

func manyPackages(script string) files {
	fs := files{"package.json": pkg("test", script)}
	for i := range 200 {
		fs["p/"+string(rune('a'+i%26))+string(rune('a'+i/26))+"/package.json"] = "{}"
	}
	return fs
}

// tired is a context that ends after it was asked so many times.
type tired struct {
	context.Context
	left int
}

func (c *tired) Err() error {
	if c.left--; c.left < 0 {
		return context.Canceled
	}
	return nil
}

func TestDetect_StopsWithItsContext(t *testing.T) {
	root := project(t, files{"go.mod": goMod})
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := Detect(ctx, root); !errors.Is(err, context.Canceled) {
		t.Errorf("Detect: %v", err)
	}
	if _, err := WithDoc(ctx, root, List{}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("WithDoc: %v", err)
	}
	if _, err := Resolve(ctx, root); !errors.Is(err, context.Canceled) {
		t.Errorf("Resolve: %v", err)
	}
	// It ends in the middle, and nothing more is looked for.
	root = project(t, files{"package.json": pkg("test", "jest "+numbered(25_000))})
	tr, err := readTree(&tired{Context: context.Background(), left: 500}, root)
	if err != nil {
		t.Fatal(err)
	}
	if tr.detect(); tr.looks > 500 {
		t.Errorf("it went on for %d names", tr.looks)
	}
	if _, err := Detect(&tired{Context: context.Background(), left: 500}, root); !errors.Is(err, context.Canceled) {
		t.Errorf("Detect, in the middle: %v", err)
	}
}

func TestCommands_AFolderBehindALink(t *testing.T) {
	root := project(t, files{"package.json": pkg("test", "root"), "real/sub/package.json": pkg("test", "sub"), "real/package.json": pkg("test", "real")})
	link(t, filepath.Join(root, "real", "sub"), filepath.Join(root, "l"))
	// The programs see where it leads, the shell goes back by the name.
	c := one(t, root, "cd l && npm test")
	if !slices.Equal(c.Script, []string{"sub"}) || !c.Unsure() {
		t.Errorf("%+v", c)
	}
}

// A line of a manager's own files is harmless when it is known to be.
func TestCommand_ManagersAreSetUp(t *testing.T) {
	calm := map[string]string{
		".npmrc": "# ours\n; and\nregistry=https://x.example\n@me:registry=https://y.example\n//y.example/:_authToken=${T}\nfund = false\r\n", ".yarnrc": "# x\nregistry \"https://x.example\"\n",
		".yarnrc.yml": "nodeLinker: node-modules\n\nenableTelemetry: false\n", "pnpm-workspace.yaml": "packages:\n  - 'apps/*'\n  - \"!apps/x\"\n", "bunfig.toml": "# nothing\n", ".env": "NODE_ENV=test\nCI=1\n",
	}
	locks := map[string]string{"npm": "package-lock.json", "pnpm": "pnpm-lock.yaml", "yarn": "yarn.lock", "bun": "bun.lock"}
	try := func(manager string, fs files) Command {
		t.Helper()
		// The package is below the root, and what stands above it counts too.
		all := files{"web/package.json": pkg("test", "jest"), "web/" + locks[manager]: ""}
		for name, text := range fs {
			all[name] = text
		}
		for _, c := range detect(t, project(t, all)) {
			if c.Dir == "web" {
				return c
			}
		}
		t.Fatalf("%s %v: nothing is found", manager, fs)
		return Command{}
	}
	for _, tc := range []struct{ manager, file string }{
		{"npm", ".npmrc"}, {"pnpm", ".npmrc"}, {"yarn", ".npmrc"}, {"bun", ".npmrc"}, {"yarn", ".yarnrc"}, {"yarn", ".yarnrc.yml"}, {"pnpm", "pnpm-workspace.yaml"}, {"bun", "bunfig.toml"}, {"bun", ".env"},
	} {
		if c := try(tc.manager, files{tc.file: calm[tc.file]}); slices.Contains(reasons(c.Doubts), string(Setup)) || c.Unsure() != (tc.manager != "npm") || !slices.Equal(c.Script, []string{"jest"}) {
			t.Errorf("%s with a calm %s: %v", tc.manager, tc.file, c.Doubts)
		}
		root := project(t, files{"package.json": pkg("test", "jest"), locks[tc.manager]: ""})
		for _, odd := range []string{"script-shell=bash", "script-shell bash", "scriptShell: bash", "yarnPath: ../evil/yarn", "preload = [\"./x.ts\"]", "NODE_OPTIONS=--require=./x", "[x]", "//x.example/:tokenHelper=/x", "\"script-shell\"=x", "# a\u200b", "CI: 'a", "node-options=x"} {
			for _, end := range []string{"\n", "\r"} {
				write(t, root, tc.file, calm[tc.file]+"\n# x"+end+odd+end)
				if c := detect(t, root)[0]; !c.Unsure() || !slices.Contains(reasons(c.Doubts), string(Setup)) {
					t.Errorf("%s with %q in %s: %v", tc.manager, end+odd, tc.file, c.Doubts)
				}
			}
		}
	}
	for _, tc := range []struct{ manager, file, text string }{
		{"yarn", ".yarnrc.yml", "yarnPath: .yarn/releases/yarn-4.cjs\n"}, {"yarn", ".yarnrc.yml", "yarnPath: C:/evil/yarn\n"}, {"yarn", ".pnp.cjs", ""}, {"yarn", ".env.yarn", "NODE_OPTIONS=x\n"},
		{"bun", ".env.development", "NODE_OPTIONS=x\n"}, {"bun", ".env.production", "X=1\n"}, {"bun", ".env.staging.local", "X=1\n"}, {"pnpm", "web/package.yaml", "scripts: {test: ./x}\n"}, {"pnpm", "web/package.json5", "{}"},
		{"npm", "package.json", `{"packageManager": "yarn@https://x.example/y.js"}`}, {"npm", "package.json", `{"pnpm": {"executionEnv": {"nodeVersion": "1"}}}`}, {"npm", "package.json", "{"},
	} {
		if c := try(tc.manager, files{tc.file: tc.text}); !slices.Contains(reasons(c.Doubts), string(Setup)) || !c.Unsure() {
			t.Errorf("%s with %q in %s: %v", tc.manager, tc.text, tc.file, c.Doubts)
		}
	}
	if c := try("npm", files{"package.json": `{"packageManager": "npm@11.2.0"}`, ".env": "X=1", ".yarnrc.yml": "yarnPath: x"}); c.Unsure() || len(c.Files) != 1 {
		t.Errorf("what npm does not read: %v, %v", c.Doubts, c.Files)
	}
	for text, want := range map[string]string{"API_KEY=hunter2\n": ".env: API_KEY", "API_KEY: hunter2": ".env: API_KEY", "KEY='x\nhunter2\n'": ".env: KEY .env", strings.Repeat("hunter2", 9) + "==": ".env"} {
		c := try("bun", files{".env": text})
		var said []string
		for _, d := range c.Doubts {
			if d.Reason == Setup {
				said = append(said, d.Detail)
			}
		}
		if strings.Join(said, " ") != want {
			t.Errorf("%q: %q", text, said)
		}
	}
	// pnpm looks further up than the project's package.json for one of its own.
	if c := one(t, project(t, files{"package.json": pkg("test", "jest"), "web/package.yaml": "x"}), "cd web && pnpm test"); !c.Unsure() || len(c.Script) != 0 {
		t.Errorf("%+v", c)
	}
}

func TestCommands_AWrapperGivesWhatFollowsItsOwnOptions(t *testing.T) {
	fs := files{"package.json": pkg("deploy", "./up", "unit", "jest")}
	for _, line := range []string{"cross-env CI=1 npm run deploy -- true", "cross-env CI=1 npm run deploy -- --x", "time npm run deploy -- true", "dotenv -e .env -- npm run deploy"} {
		if got := allWithDoc(t, project(t, fs), map[string]string{"test": line}); len(got.Commands) != 0 {
			t.Errorf("%s: %+v", line, got.Commands)
		}
	}
	fs["cross-env.js"] = "x"
	if c := one(t, project(t, fs), "cross-env CI=1 npm run unit"); !c.Unsure() || len(c.Files) != 1 {
		t.Errorf("a file runs in the wrapper's place: %+v", c)
	}
}

func TestCommands_AFolderHoldsAsLongAsItsChain(t *testing.T) {
	fs := files{"go.mod": goMod, "package.json": pkg("lint", "root lint"), "web/package.json": pkg("lint", "web lint", "build", "vite build")}
	for line, want := range map[string][]string{
		"go vet ./... && cd web && npm run build && cd .. && npm run lint": {"vite build", "root lint"},
		"go vet ./... && cd web && npm run build || npm run lint":          nil,
		"go vet ./... && cd web; npm run lint":                             nil,
		"go vet ./... && cd web || (npm run lint)":                         nil,
		"go vet ./... && cd web && npm run build && npm run lint":          {"vite build", "web lint"},
		"echo `cd web` && npm run lint":                                    nil,
	} {
		if c := one(t, project(t, fs), line); !slices.Equal(c.Script, want) || want == nil && !c.Unsure() {
			t.Errorf("%s: script %q, want %q, unsure %v", line, c.Script, want, c.Unsure())
		}
	}
}

// A row for production that tests first does not take the tests away.
func TestWithDoc_ALongRowForProductionLeavesTheChecks(t *testing.T) {
	fs := files{"package.json": pkg("test", "jest", "build", "tsc", "rollit", "./x"), "Makefile": "test:\n"}
	for _, prod := range []string{"npm test && npm run build && npm run rollit", "npm run test\nnpm run rollit", "npm run build\n./ship.sh"} {
		same(t, prod, told(withDoc(t, project(t, fs), map[string]string{"prod": prod})), []string{"build: npm run build", "test: npm run test"})
		if got := allWithDoc(t, project(t, fs), map[string]string{"prod": prod, "test": "npm run-script rollit"}); strings.Contains(prod, "rollit") && slices.ContainsFunc(got.Commands, func(c Command) bool { return c.Kind == Test }) {
			t.Errorf("%s: %v", prod, told(got.Commands))
		}
	}
	if got := withDoc(t, project(t, fs), map[string]string{"prod": "make test ship", "test": "make test"}); got[len(got)-1].Text() != "make test" {
		t.Errorf("%v", told(got))
	}
	for _, tc := range [][2]string{
		{"npm test && ./ship.sh", "npm test && ./ship.sh"}, {"make test && ./ship.sh", "make test && ./ship.sh"}, {"npm test && ./ship.sh", "./ship.sh"}, {"./build.sh && ./ship.sh", "./ship.sh"}, {"./build.sh && ./ship.sh", "sh ship.sh"},
		{"npm run rollit -- --prod", "npm run rollit"}, {"npm run rollit --prod", "npm run rollit"}, {"A=1 ./ship.sh && npm test", "./ship.sh"}, {"./ship.sh --prod", "./ship.sh"}, {"./ship.sh prod", "./ship.sh"}, {"./ship.sh", "./ship.sh x"},
		{"cd . && ./ship.sh", "./ship.sh"}, {"npm run build && go build ./web", "go build ./web"}, {"pytest && vite build", "vite build"}, {"eslint --fix && ./x", "eslint --fix"}, {"./ship.sh && ruff format", "ruff format"}, {"./ship.sh | tee log", "./ship.sh"}, {"python manage.py runserver", "python manage.py runserver --x"}, {"npm test && ./ship.sh", "npm run all"}, {"vite build && ./ship.sh", "vite   build"}, {"go test -exec ./x ./... && ./ship.sh", "go test -exec ./x ./..."}, {"go test ./... && ./ship.sh", "go test ./... && ./ship.sh"}, {"./ship.sh", "bash -e ship.sh"}, {"make deploy rollit", "make rollit"},
	} {
		fs["package.json"] = pkg("test", "jest", "build", "tsc", "rollit", "./x", "all", "jest && ./ship.sh")
		got := allWithDoc(t, project(t, fs), map[string]string{"prod": tc[0], "test": tc[1]})
		if slices.ContainsFunc(got.Commands, func(c Command) bool { return c.Kind == Test }) || !slices.ContainsFunc(got.LeftOut, func(l LeftOut) bool { return l.Kind == Test && l.Reason == NotACheck }) {
			t.Errorf("%q with production %q: %v, %v", tc[1], tc[0], told(got.Commands), left(got))
		}
	}
	for _, tc := range [][2]string{
		{"npm test && ./ship.sh", "npm test"}, {"cd web && ./ship.sh", "cd web && npm test"}, {"npm run test -- --watch", "npm test"}, {"python manage.py runserver", "python manage.py test"}, {"rm -rf dist && ./ship.sh", "rm -rf dist && npm test"}, {". ./env.sh && ./ship.sh", ". ./env.sh && npm test"},
		{"go vet ./... && ./ship.sh", "go vet ./... && npm test"}, {"cd web\n./ship.sh", "cd web && npm test"}, {"rm -rf dist\n./ship.sh", "rm -rf dist && npm test"}, {"go vet ./...\n./ship.sh", "go vet ./... && npm test"},
	} {
		fs["web/package.json"] = pkg("test", "jest")
		if got := allWithDoc(t, project(t, fs), map[string]string{"prod": tc[0], "test": tc[1]}); !slices.ContainsFunc(got.Commands, func(c Command) bool { return c.Kind == Test }) {
			t.Errorf("%q beside production %q: %v", tc[1], tc[0], left(got))
		}
	}
	delete(fs, "web/package.json")
	fs["package.json"] = pkg("test", "jest", "build", "tsc", "rollit", "./x")
	same(t, "alone", told(withDoc(t, project(t, fs), map[string]string{"prod": "cd . && npm run-script build"})), []string{"test: npm run test"})
}

// What one command asks for is not looked for again by the next.
func TestDetect_ALongScriptIsBounded(t *testing.T) {
	fs := manyPackages("")
	fs["go.mod"], fs["node_modules/.bin/jest"], fs["node_modules/x.js"] = goMod, "", ""
	for i := range 3000 {
		fs[fmt.Sprintf("d/f%d.txt", i)] = ""
	}
	fs["d/package.json"] = pkg("many", strings.ReplaceAll(strings.TrimSpace(numbered(20_000)), " ", "&&"))
	root := project(t, fs)
	for name, body := range map[string]string{
		"many programs": "cd d&&npm run many",
		"go":            strings.Repeat("go vet&&", 25_000) + "true", "a tool": strings.Repeat("yarn jest&&", 20_000) + "true", "all packages": strings.Repeat("npm run a -w b&&", 14_000) + "true",
		"a pattern": strings.Repeat("run-s a*&&", 20_000) + "true", "turbo": strings.Repeat("turbo run a&&", 18_000) + "true", "an installed file": strings.Repeat("node node_modules/x.js&&", 10_000) + "true",
	} {
		scripts := []string{"test", body, "a", "true"}
		for i := range 3000 {
			scripts = append(scripts, "s"+strings.Repeat("x", i%50)+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676)), "true")
		}
		write(t, root, "package.json", pkg(scripts...))
		got, tr := read(t, root, maxLooks)
		if name != "a pattern" && tr.work > 100_000 {
			t.Errorf("%s: %d steps", name, tr.work)
		}
		if tr.looks > 1000 && name != "many programs" || tr.bytes > 2<<20 {
			t.Errorf("%s: %d names looked for, %d bytes read", name, tr.looks, tr.bytes)
		}
		t.Logf("%s: %d names, %d bytes, %d steps", name, tr.looks, tr.bytes, tr.work)
		if !slices.ContainsFunc(got.Commands, func(c Command) bool { return c.Kind == Test && c.Program != "go" }) && !slices.ContainsFunc(got.LeftOut, func(l LeftOut) bool { return l.Kind == Test && l.Reason == OverLimit }) {
			t.Errorf("%s: it is gone: %v", name, left(got))
		}
	}
}
