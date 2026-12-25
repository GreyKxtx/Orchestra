package commands

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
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
		"package.json": pkg("test", "jest", "lint", "eslint .", "unit", "jest unit"), "web/package.json": pkg("build", "vite build", "lint", "web lint"),
		".ci/package.json": pkg("test", "./a", "deploy2", "x"), "a/b/c/d/e/package.json": pkg("test", "./deep"), "_x/package.json": pkg("test", "./under"),
		"broken/package.json": "{", "nm/node_modules/x/y": "", "sub/x": "",
	}
	for line, want := range map[string][]string{
		"cd .ci && npm run test":                           {"./a"},
		"npm --prefix .ci run test":                        {"./a"},
		"npm --prefix a/b/c/d/e run test":                  {"./deep"},
		"cd _x && npm test":                                {"./under"},
		"cd sub && npm test":                               {"jest"},
		"(cd web && npm run build) && npm run lint":        {"vite build", "eslint ."},
		"cd web && npm run build && cd .. && npm run lint": {"vite build", "eslint ."},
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
		root := project(t, fs)
		c := one(t, root, line)
		if !slices.Equal(c.Script, want) {
			t.Errorf("%s: script %q, want %q", line, c.Script, want)
		}
		if want == nil && (!c.Unsure() || !c.Hidden || len(c.Doubts) == 0) {
			t.Errorf("%s: where it runs is not known, and that is not said: %+v", line, c)
		}
	}
	root := project(t, fs)
	before := Key([]Command{one(t, root, "cd .ci && npm run test")})
	write(t, root, ".ci/package.json", pkg("test", "./b"))
	if Key([]Command{one(t, root, "cd .ci && npm run test")}) == before {
		t.Error("the script of the folder is another, and the key is the same")
	}
	for line, want := range map[string]Reason{
		"cd broken && npm test": Unreadable, "cd nm && npm test": NotFound, "npm --prefix sub test": NotFound, "npm run gone": NotFound, "npm run": NotFound, "npm": NotFound,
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
	c := one(t, project(t, fs), "npm run --loglevel silent unit")
	if !slices.Equal(c.Script, []string{"jest unit"}) || c.Unsure() {
		t.Errorf("%+v", c)
	}
	for _, line := range []string{"npm run --foo bar unit", "npm run --foo unit", `pnpm run "/^unit/"`} {
		if c := one(t, project(t, fs), line); len(c.Script) != 0 || !c.Hidden || !c.Unsure() {
			t.Errorf("%s: %+v", line, c)
		}
	}
	// The option stands after the script: which script is known, all of it is not.
	if c := one(t, project(t, fs), "npm run unit --foo"); !slices.Equal(c.Script, []string{"jest unit"}) || !c.Unsure() {
		t.Errorf("%+v", c)
	}
	// What the manager hands on is read with the script it goes to.
	if c := one(t, project(t, fs), "npm run unit -- --globalSetup=./x.js"); !c.Unsure() {
		t.Errorf("%+v", c)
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

func TestCommand_IsKnownOnlyInFormsReadWholly(t *testing.T) {
	fs := files{
		"go.mod": goMod, "package.json": pkg("unit", "jest --ci", "odd", "jest --globalSetup=./x"), "conf/jest.json": "{}", "scripts/t.js": "1", "scripts/index.js": "1", "scripts/t.sh": "x", "scripts/run": "x",
		"scripts/b.bat": "x", "Makefile": "test:\n", "tools/check.py": "x", "ci/a.sh": "x", "deno.json": "{}", "nx.json": "{}", "node_modules/typescript/bin/tsc": "", "node_modules/.bin/jest": "", "web/x": "",
	}
	root := project(t, fs)
	for _, line := range []string{
		"go test ./...", "go test -short -timeout 5m ./...", "go vet ./... && go build ./...", "cd web && go test ./...", "npm run unit", "npm run -s unit", "npm run unit -- --silent", "pnpm run unit",
		"jest --config conf/jest.json", "jest --config=conf/jest.json src", "node scripts/t.js --x", "sh scripts/t.sh", "bash -eu scripts/t.sh", `sh -c "go vet ./..."`, "./scripts/t.sh a b", "scripts/run",
		"make test", "make -C . test", "node node_modules/typescript/bin/tsc --noEmit", "node_modules/.bin/jest --ci", "cross-env CI=1 jest", "CI=1 go test ./...",
		"jest > nul", "jest >/dev/null 2>&1", "jest 2>/dev/null", `echo "a b" && true`, "go test ./... | true",
	} {
		c := one(t, root, line)
		if c.Unsure() || len(c.Doubts) != 0 {
			t.Errorf("%s: %v", line, c.Doubts)
		}
	}
	for line, want := range map[string]Reason{
		"node scripts/t": UnknownProgram, "node scripts": UnknownProgram, "node -e 1": UnknownProgram, "node": UnknownProgram, "python -m tools.check": UnknownProgram, "python tools": UnknownProgram,
		"for f in ci/*.sh; do sh $f; done": ShellForm, "(go vet ./...)": ShellForm, "deno task unit": UnknownProgram, "wireit": UnknownProgram, "nx test app": AnyPackage, "turbo run unit": AnyPackage,
		"call scripts/b": UnknownProgram, `call scripts\b`: UnknownProgram, "scripts/b": UnknownProgram, "whatever": UnknownProgram, "/usr/bin/go test ./...": UnknownProgram, "cargo test": UnknownProgram,
		"go test -exec ./x ./...": UnknownOption, "go build -o x ./...": UnknownOption, "go run ./x": UnknownProgram, "go generate ./...": UnknownProgram, "jest --globalSetup ./x": UnknownOption, "npm run odd": UnknownOption,
		"NODE_OPTIONS=x jest": Variable, "PATH=./web jest": Variable, "cross-env GOFLAGS=x go test ./...": Variable, "env ./scripts/run": UnknownProgram, "jest > out.txt": ShellForm, "jest; true": ShellForm, "jest 'a'": ShellForm,
		"jest $X": ShellForm, "jest %X%": ShellForm, "eslint src/*.ts": ShellForm, "true &": ShellForm, "npx jest": UnknownProgram, "make -f gone.mk test": UnreadFile, "make A=1 test": Variable, "jest --config gone.json": UnknownOption,
		"concurrently \"npm:unit\"": UnknownProgram, "run-s unit": UnknownProgram, "cp a b && ./scripts/run": UnknownProgram, ". ./scripts/t.sh": UnknownProgram, "bash scripts/gone": UnknownProgram, "tools/go test": UnknownProgram,
	} {
		c := one(t, root, line)
		if !c.Unsure() || !slices.Contains(reasons(c.Doubts), string(want)) {
			t.Errorf("%s: unsure %v, doubts %v, want %s", line, c.Unsure(), c.Doubts, want)
		}
	}
	if !(Command{Kind: Test, Line: "true"}).Unsure() {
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
	if c := one(t, root, "env ./gone"); len(c.Files) != 1 || !c.Files[0].Unread {
		t.Errorf("%+v", c)
	}
	if c := one(t, root, "make test"); len(c.Files) != 1 || c.Files[0].Path != "Makefile" {
		t.Errorf("one Makefile is %+v", c.Files)
	}
	// cmd.exe runs it in place of the installed one.
	write(t, root, "jest.js", "x")
	if c := one(t, root, "jest"); !c.Unsure() || !c.Hidden || len(c.Files) != 1 {
		t.Errorf("%+v", c)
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
		same(t, name, told(got.Commands), []string{"build: go build ./...", "vet: go vet ./..."})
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

// A small file of the project must not hold the program.
func TestDetect_WorkIsBounded(t *testing.T) {
	big := strings.Repeat("x", 15<<20)
	for name, tc := range map[string]struct {
		fs   files
		said bool
	}{
		"one large file many times": {files{"package.json": pkg("test", "jest"+strings.Repeat(" b", 100_000)), "b": big}, false},
		"many names":                {files{"package.json": pkg("test", "jest "+numbered(25_000))}, true},
		"many large files":          {files{"package.json": pkg("test", "jest b1 b2 b3 b4 b5"), "b1": big, "b2": big, "b3": big, "b4": big, "b5": big}, true},
		"many tasks":                {manyPackages("turbo run" + strings.Repeat(" a", 100_000)), true},
	} {
		root := project(t, tc.fs)
		begun := time.Now()
		got := detect(t, root)
		if took := time.Since(begun); took > 30*time.Second {
			t.Errorf("%s: it took %v", name, took)
		}
		if len(got) == 0 || got[len(got)-1].Unsure() != tc.said {
			t.Errorf("%s: %d commands", name, len(got))
		}
	}
	root := project(t, files{"package.json": pkg("test", "jest b1 b2 b3 b4 b5"), "b1": big, "b2": big, "b3": big, "b4": big, "b5": big})
	if c := detect(t, root)[0]; !slices.Contains(reasons(c.Doubts), string(OverLimit)) {
		t.Errorf("the bound is not said: %v", c.Doubts)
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
	soon, stop := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer stop()
	slow := project(t, files{"package.json": pkg("test", "jest "+numbered(25_000))})
	begun := time.Now()
	if _, err := Detect(soon, slow); err == nil && time.Since(begun) > time.Second {
		t.Error("it went on")
	} else if took := time.Since(begun); took > 5*time.Second {
		t.Errorf("it stopped after %v", took)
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

func TestKey_TheManagersSetUp(t *testing.T) {
	for text, known := range map[string]bool{
		"# ours\nregistry=https://x.example\n@me:registry=https://y.example\n//y.example/:_authToken=${T}\nfund = false\n": true,
		"script-shell=bash\n": false, "node-options=--require x\n": false, "ignore-scripts=true\n": false,
	} {
		c := detect(t, project(t, files{"package.json": pkg("test", "jest"), ".npmrc": text}))[0]
		if c.Unsure() == known {
			t.Errorf("%q: %v", text, c.Doubts)
		}
	}
}

func TestCommands_AWrapperGivesWhatFollowsItsOwnOptions(t *testing.T) {
	fs := files{"package.json": pkg("deploy", "./up", "unit", "jest")}
	for _, line := range []string{"cross-env CI=1 npm run deploy -- true", "cross-env CI=1 npm run deploy -- --x", "time npm run deploy -- true", "dotenv -e .env -- npm run deploy"} {
		if got := allWithDoc(t, project(t, fs), map[string]string{"test": line}); len(got.Commands) != 0 {
			t.Errorf("%s: %+v", line, got.Commands)
		}
	}
	c := one(t, project(t, fs), "cross-env NODE_ENV=test npm run unit -- --coverage")
	if !slices.Equal(c.Script, []string{"jest"}) || c.Unsure() {
		t.Errorf("%+v", c)
	}
	fs["cross-env.js"] = "x"
	if c := one(t, project(t, fs), "cross-env CI=1 npm run unit"); !c.Unsure() || len(c.Files) != 1 {
		t.Errorf("a file runs in the wrapper's place: %+v", c)
	}
}

func TestCommands_AFolderHoldsAsLongAsItsChain(t *testing.T) {
	fs := files{"go.mod": goMod, "package.json": pkg("lint", "root lint"), "web/package.json": pkg("lint", "web lint", "build", "vite build")}
	for line, want := range map[string][]string{
		"go vet ./... && cd web && npm run build || npm run lint": {"vite build"},
		"go vet ./... && cd web; npm run lint":                    nil,
		"go vet ./... && cd web || (npm run lint)":                nil,
		"go vet ./... && cd web && npm run build && npm run lint": {"vite build", "web lint"},
		"go vet ./... && cd web && true | npm run lint":           {"web lint"},
		"cd web && npm run build || npm run lint":                 {"vite build", "web lint"},
		"echo `cd web` && npm run lint":                           {"root lint"},
		"echo $(cd web && npm run build) && npm run lint":         {"vite build", "root lint"},
	} {
		if c := one(t, project(t, fs), line); !slices.Equal(c.Script, want) || strings.Contains(line, "&& cd web && npm run build ||") && !c.Unsure() {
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
	same(t, "alone", told(withDoc(t, project(t, fs), map[string]string{"prod": "cd . && npm run-script build"})), []string{"test: npm run test"})
}

// Before the bounds the first took over a minute; the race detector makes them ten times
// slower than they are.
func TestDetect_ALongScriptIsBounded(t *testing.T) {
	for name, body := range map[string]string{
		"go": strings.Repeat("go vet&&", 25_000) + "true", "a tool": strings.Repeat("yarn jest&&", 20_000) + "true", "all packages": strings.Repeat("npm run a -w b&&", 14_000) + "true",
		"a pattern": strings.Repeat("run-s a*&&", 20_000) + "true", "turbo": strings.Repeat("turbo run a&&", 18_000) + "true", "an installed file": strings.Repeat("node node_modules/x.js&&", 10_000) + "true",
	} {
		fs := manyPackages("")
		scripts := []string{"test", body, "a", "true"}
		for i := range 3000 {
			scripts = append(scripts, "s"+strings.Repeat("x", i%50)+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676)), "true")
		}
		fs["package.json"], fs["go.mod"], fs["node_modules/.bin/jest"], fs["node_modules/x.js"] = pkg(scripts...), goMod, "", ""
		root := project(t, fs)
		begun := time.Now()
		got := list(Detect(context.Background(), root))(t)
		if took := time.Since(begun); took > time.Minute {
			t.Errorf("%s: it took %v", name, took)
		}
		if !slices.ContainsFunc(got.Commands, func(c Command) bool { return c.Kind == Test && c.Program != "go" }) && !slices.ContainsFunc(got.LeftOut, func(l LeftOut) bool { return l.Kind == Test && l.Reason == OverLimit }) {
			t.Errorf("%s: it is gone: %v", name, left(got))
		}
	}
}
