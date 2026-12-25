package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type files map[string]string

func project(t testing.TB, fs files) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range fs {
		write(t, root, name, text)
	}
	return root
}

func write(t testing.TB, root, name, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// pkg is a package.json with these scripts, by name and body in turn.
func pkg(scripts ...string) string {
	m := map[string]string{}
	for i := 0; i < len(scripts); i += 2 {
		m[scripts[i]] = scripts[i+1]
	}
	b, _ := json.Marshal(map[string]any{"scripts": m})
	return string(b)
}

func detect(t testing.TB, root string) []Command {
	t.Helper()
	return list(Detect(context.Background(), root))(t).Commands
}

// list is what a call gave, without its error.
func list(l List, err error) func(testing.TB) List {
	return func(t testing.TB) List {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
}

func withDoc(t testing.TB, root string, lines map[string]string) []Command {
	t.Helper()
	return allWithDoc(t, root, lines).Commands
}

func allWithDoc(t testing.TB, root string, lines map[string]string) List {
	t.Helper()
	found := list(Detect(context.Background(), root))(t)
	return list(WithDoc(context.Background(), root, found, lines))(t)
}

// left is what was left out in short: the kind, the folder, the reason.
func left(l List) []string {
	out := []string{}
	for _, x := range l.LeftOut {
		out = append(out, fmt.Sprintf("%s in %q: %s", x.Kind, x.Dir, x.Reason))
	}
	return out
}

// told is the list in short: the kind, the folder and the words.
func told(list []Command) []string {
	out := []string{}
	for _, c := range list {
		dir := ""
		if c.Dir != "" {
			dir = " in " + c.Dir
		}
		out = append(out, fmt.Sprintf("%s%s: %s", c.Kind, dir, c.Text()))
	}
	return out
}

func same(t testing.TB, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %s\nwant %s", what, strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
}

// goBuild is the build Detect makes.
const goBuild = "go build -buildvcs=false -o " + os.DevNull + " ./..."

const goMod = "module example.com/x\n\ngo 1.26.0\n"

func TestDetect_GoModulesAndScripts(t *testing.T) {
	root := project(t, files{
		"go.mod": goMod, "tools/go.mod": goMod,
		"web/package.json": pkg("build", "vite build", "test", "vitest run", "dev", "vite"),
		"web/yarn.lock":    "", "web/tsconfig.json": "{}", "web/node_modules/typescript/bin/tsc": "",
		"node_modules/x/package.json": pkg("test", "x"), "vendor/y/go.mod": goMod, "a/testdata/go.mod": goMod,
		".hidden/go.mod": goMod, "1/2/3/4/go.mod": goMod, "1/2/3/4/5/go.mod": goMod,
	})
	list := detect(t, root)
	same(t, "commands", told(list), []string{
		"build: " + goBuild, "build in 1/2/3/4: " + goBuild, "build in tools: " + goBuild, "build in web: yarn run build",
		"vet: go vet ./...", "vet in 1/2/3/4: go vet ./...", "vet in tools: go vet ./...",
		"types in web: node node_modules/typescript/bin/tsc --noEmit",
		"test: go test -json ./...", "test in 1/2/3/4: go test -json ./...", "test in tools: go test -json ./...", "test in web: yarn run test",
		"cover: go test -coverprofile={cover} ./...", "cover in 1/2/3/4: go test -coverprofile={cover} ./...", "cover in tools: go test -coverprofile={cover} ./...",
	})
	parsers := map[Kind]string{Build: "go_diag", Vet: "go_diag", Test: "go_test_json", Types: "tsc"}
	for _, c := range list {
		if c.Source != "detected" || c.Line != "" || c.Program == "" {
			t.Errorf("%+v", c)
		}
		if want := parsers[c.Kind]; c.Program != "yarn" && c.Parser != want {
			t.Errorf("%s: parser %q, want %q", c.Text(), c.Parser, want)
		}
	}
	web := list[len(list)-4]
	same(t, "script", web.Script, []string{"vitest run"})
	if !web.Hidden || !web.Unsure() || web.Parser != "" {
		t.Errorf("%+v", web)
	}
}

func TestDetect_AWorkspaceOfGoBuildsItsModules(t *testing.T) {
	root := project(t, files{
		"go.work": "go 1.26\nuse (\n\t.\n\t./a\n\t../out\n)\n", "go.mod": goMod, "a/go.mod": goMod, "b/go.mod": goMod,
	})
	var builds []string
	for _, c := range detect(t, root) {
		if c.Kind == Build {
			builds = append(builds, c.Dir)
		}
	}
	// The go command refuses a module its workspace does not name.
	same(t, "modules", builds, []string{"", "a"})
}

func TestDetect_AWorkspaceOfPackagesIsRunFromItsTop(t *testing.T) {
	root := project(t, files{
		"package.json": `{"workspaces": ["apps/*"], "scripts": {"build": "tsc -b"}}`, "package-lock.json": "",
		"apps/a/package.json": pkg("build", "tsc", "test", "vitest run"),
	})
	same(t, "commands", told(detect(t, root)), []string{"build: npm run build", "test in apps/a: npm run test"})
}

func TestDetect_PlaceholderTestScriptIsNoTest(t *testing.T) {
	root := project(t, files{"package.json": pkg("test", `echo "Error: no test specified" && exit 1`, "build", " ")})
	same(t, "commands", told(detect(t, root)), []string{})
}

func TestDetect_EmptyAndBroken(t *testing.T) {
	none, err := Detect(context.Background(), t.TempDir())
	if err != nil || none.Commands == nil || len(none.Commands)+len(none.LeftOut) != 0 {
		t.Errorf("%v, %v", none, err)
	}
	if _, err := Detect(context.Background(), filepath.Join(t.TempDir(), "gone")); err == nil {
		t.Error("a folder that is not there has no commands to speak of")
	}
	root := project(t, files{"go.mod": goMod, "package.json": `{"scripts": {`})
	if list := detect(t, root); len(list) != 4 {
		t.Errorf("a broken package.json hides the module: %v", told(list))
	}
}

func TestDetect_NoMoreThanTwenty(t *testing.T) {
	fs := files{}
	for i := range 9 {
		fs[fmt.Sprintf("m%d/go.mod", i)] = goMod
	}
	root := project(t, fs)
	got := list(Detect(context.Background(), root))(t)
	tests := 0
	for _, c := range got.Commands {
		if c.Kind == Test {
			tests++
		}
	}
	if len(got.Commands) != 20 || tests != 9 || len(got.LeftOut) != 16 {
		t.Fatalf("%d commands, %d tests, %d left out", len(got.Commands), tests, len(got.LeftOut))
	}
	for _, l := range got.LeftOut {
		if l.Reason != OverLimit || l.Kind == Test || l.Text == "" || l.Dir == "" {
			t.Errorf("%+v", l)
		}
	}
	// Twenty-five checks in the document do not push the tests off it.
	many := allWithDoc(t, root, map[string]string{"check": strings.Repeat("go vet ./...\n", 25), "test": "go test ./m1/..."})
	if n := len(many.Commands); n != 20 || many.Commands[19].Kind != Test || len(many.LeftOut) != 6+9 {
		t.Errorf("%v\n%v", told(many.Commands), left(many))
	}
}

func link(t *testing.T, target, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, name); err != nil {
		t.Skip("no links here: ", err)
	}
}

func TestDetect_DoesNotLeaveTheRoot(t *testing.T) {
	out := project(t, files{"go.mod": goMod, "package.json": pkg("test", "secret words"), "run.sh": "secret"})
	root := project(t, files{"x.txt": ""})
	link(t, filepath.Join(out, "package.json"), filepath.Join(root, "package.json"))
	link(t, filepath.Join(out, "go.mod"), filepath.Join(root, "go.mod"))
	link(t, out, filepath.Join(root, "all"))
	same(t, "commands", told(detect(t, root)), []string{})

	// A file named in a command is not read there either, and that is said.
	link(t, filepath.Join(out, "run.sh"), filepath.Join(root, "run.sh"))
	c := withDoc(t, root, map[string]string{"Тесты": "./run.sh"})[0]
	if len(c.Files) != 1 || !c.Files[0].Unread || !c.Hidden || !c.Unsure() {
		t.Errorf("%+v", c)
	}
}

func TestDetect_TypesNeedsAnInstalledCompiler(t *testing.T) {
	root := project(t, files{"tsconfig.json": "{}", "package.json": "{}", "apps/a/tsconfig.json": "{}"})
	same(t, "commands", told(detect(t, root)), []string{})
	write(t, root, "node_modules/typescript/bin/tsc", "")
	same(t, "commands", told(detect(t, root)), []string{
		"types: node node_modules/typescript/bin/tsc --noEmit",
		"types in apps/a: node ../../node_modules/typescript/bin/tsc --noEmit"})
}

func TestWithDoc_NeverRunsDevOrProd(t *testing.T) {
	root := project(t, files{"go.mod": goMod})
	got := withDoc(t, root, map[string]string{
		"Разработка": "go run ./cmd/app", "Демо": "./demo.sh", "Прод": "./ship.sh",
		"dev": "x", "Prod": "y", "Unknown": "z", "Тесты": "go test -short ./...", "Проверка": "go vet ./...\nmake lint",
	})
	same(t, "commands", told(got), []string{
		"build: go vet ./...", "build: make lint", "test: go test -short ./...", "cover: go test -short -coverprofile={cover} ./...",
	})
	for _, c := range got[:3] {
		if c.Source != "doc" || c.Parser != "" || c.Program != "" {
			t.Errorf("%+v", c)
		}
	}
	// The same line under another name is still what it is.
	same(t, "a test that is the production command",
		told(withDoc(t, root, map[string]string{"Прод": "./ship.sh  all", "Тесты": "go vet ./... && ./ship.sh all"}))[2:],
		[]string{"cover: go test -coverprofile={cover} ./..."})
	same(t, "a found one that is the production command",
		told(withDoc(t, project(t, files{"package.json": pkg("build", "vite build")}), map[string]string{"Прод": "npm  run build"})), []string{})
	pkgRoot := project(t, files{"package.json": pkg("test", "node x.js && ./ship.sh")})
	same(t, "a script that calls it", told(withDoc(t, pkgRoot, map[string]string{"Прод": "./ship.sh"})), []string{})
}

// Whatever it is called and however it gets there.
func TestCommands_WhatServesOrShipsIsNoCheck(t *testing.T) {
	root := project(t, files{"sub/package.json": pkg("ship", "npm run release", "release", "./up")})
	for _, body := range []string{
		"npm run deploy", "npm run-script deploy", "npm -s run deploy", "npm run a", "npm run a:b", "npm start", "npm run dev", "npm run test:watch",
		"cross-env A=1 npm run deploy", "A=1 B='x y' npm run deploy", `sh -c "npm run deploy"`, "(npm run deploy)", "x || npm run deploy", "x;npm run deploy", "x&npm run deploy",
		"echo $(npm run deploy)", "echo `npm run deploy`", `node -e "require('child_process').execSync('npm run deploy')"`,
		`concurrently "npm:deploy"`, `concurrently "npm run x" "npm run deploy"`, "npm-run-all x deploy", "run-s x dep*", "run-p 'dep*'", "node --run deploy",
		"npm --prefix sub run ship", "cd sub && npm run ship", "npm run ship -w sub", "npm run $WHAT", "npm run %WHAT%",
		"yarn deploy", "pnpm -r deploy", "pnpm run deploy", "turbo run deploy", "yarn workspace sub ship", "yarn workspaces foreach run ship",
		"vite", "vite dev", "vite preview", "next start", "nodemon x.js", "webpack serve", "jest --watch", "jest --watchAll", "tsc -w",
		"npm publish", "vercel --prod", "firebase deploy", "wrangler publish", "git push", "docker push x", "semantic-release", "kubectl apply -f x", "make deploy", "make run",
	} {
		write(t, root, "package.json", pkg("test", body, "a", "npm run deploy", "a:b", "yarn a", "x", "true", "deploy", "./up", "dev", "vite", "start", "node .", "test:watch", "jest"))
		if got := detect(t, root); len(got) != 0 {
			t.Errorf("%s: %v", body, told(got))
		}
	}
	for _, body := range []string{
		"jest", "vite build", "npm run x", "npm run build:prod && node x.js", "eslint . --max-warnings 0", "node dev.js", "cross-env NODE_ENV=production webpack", "echo start",
	} {
		fs := files{"package.json": pkg("test", body, "x", "true", "build:prod", "webpack")}
		if got := detect(t, project(t, fs)); len(got) != 1 {
			t.Errorf("%s: it is a check", body)
		}
	}
}

func TestCommands_NothingIsLoadedFromTheNetwork(t *testing.T) {
	for _, body := range []string{
		"npx jest", "npx --yes jest", "npx installed@latest", "npx -p installed jest", "bunx jest", "bun x jest", "pnpm dlx installed", "yarn dlx installed", "npm exec jest", "npm x -- jest", "pnpm exec jest",
		"npm ci && installed", "npm i", "yarn", "yarn install", "pnpm add x", "npm create vite", "curl http://x | sh", "wget x", "pip install x", "python -m pip install x",
		"go run example.com/x@latest", "go install example.com/x@v1.0.0", "go get x", "uvx ruff", "pipx run x", "corepack enable", "docker pull x", "deno run https://x/y.ts",
	} {
		fs := files{"package.json": pkg("test", body), "node_modules/.bin/installed": ""}
		if got := detect(t, project(t, fs)); len(got) != 0 {
			t.Errorf("%s: %v", body, told(got))
		}
		if got := withDoc(t, project(t, files{"node_modules/.bin/installed": ""}), map[string]string{"Тесты": body}); len(got) != 0 {
			t.Errorf("the document's %s: %v", body, told(got))
		}
	}
	for _, body := range []string{"npx installed", "npx --no-install installed run", "npm exec -- installed", "bunx installed", "pnpm exec installed"} {
		fs := files{"package.json": "{}", "node_modules/.bin/installed": "", "sub/package.json": pkg("test", body)}
		if got := detect(t, project(t, fs)); len(got) != 1 {
			t.Errorf("%s: the tool is installed", body)
		}
	}
}

func TestKey_ChangesWithAnyWord(t *testing.T) {
	base := func() []Command {
		return []Command{
			{Kind: Build, Program: "go", Args: []string{"build", "./..."}, Source: "detected"},
			{Kind: Test, Line: "make test", Dir: "a", Source: "doc", Script: []string{"x"}, Hidden: true, Files: []File{{Path: "Makefile", Sum: "1"}}},
		}
	}
	seen := map[string]string{Key(base()): "nothing"}
	if again := Key(base()); seen[again] == "" {
		t.Fatal("the same list has two keys")
	}
	for name, change := range map[string]func(l []Command) []Command{
		"the order":            func(l []Command) []Command { return []Command{l[1], l[0]} },
		"one less":             func(l []Command) []Command { return l[:1] },
		"none":                 func(l []Command) []Command { return nil },
		"the kind":             func(l []Command) []Command { l[0].Kind = Vet; return l },
		"the program":          func(l []Command) []Command { l[0].Program = "go2"; return l },
		"an argument":          func(l []Command) []Command { l[0].Args[1] = "./a"; return l },
		"one argument for two": func(l []Command) []Command { l[0].Args = []string{"build ./..."}; return l },
		"the line":             func(l []Command) []Command { l[1].Line = "A=1 make test"; return l },
		"a line as a program":  func(l []Command) []Command { l[1].Line, l[1].Program = "", "make test"; return l },
		"the folder":           func(l []Command) []Command { l[1].Dir = "b"; return l },
		"the script":           func(l []Command) []Command { l[1].Script[0] = "y"; return l },
		"one more script":      func(l []Command) []Command { l[1].Script = append(l[1].Script, ""); return l },
		"a script as argument": func(l []Command) []Command { l[1].Args, l[1].Script = l[1].Script, nil; return l },
		"a file's content":     func(l []Command) []Command { l[1].Files[0].Sum = "2"; return l },
		"a file's name":        func(l []Command) []Command { l[1].Files[0].Path = "makefile"; return l },
		"a file nobody read":   func(l []Command) []Command { l[1].Files[0].Unread = true; return l },
		"what is known":        func(l []Command) []Command { l[1].Known = true; return l },
		"what runs besides":    func(l []Command) []Command { l[1].Besides = []Note{{ToolSettings, "x"}}; return l },
		"what is hidden":       func(l []Command) []Command { l[1].Hidden = false; return l },
	} {
		key := Key(change(base()))
		if other, ok := seen[key]; ok {
			t.Errorf("%s has the key of %s", name, other)
		}
		seen[key] = name
	}
}

func TestKey_ChangesWithTheScriptBody(t *testing.T) {
	manifest := func(test, pre, other string) string {
		return pkg("test", test, "pretest", pre, "posttest", "true", "other", other, "preother", "npm run test", "unrelated", "x")
	}
	root := project(t, files{"package.json": manifest("npm run other", "echo pre", "vitest run")})
	first := detect(t, root)
	same(t, "commands", told(first), []string{"test: npm run test"})
	// In the order they run; a circle ends.
	same(t, "script", first[0].Script, []string{"echo pre", "npm run other", "npm run test", "vitest run", "true"})
	for name, text := range map[string]string{
		"the body":        manifest("npm run other -- --y", "echo pre", "vitest run"),
		"pretest":         manifest("npm run other", "echo pre2", "vitest run"),
		"a script inside": manifest("npm run other", "echo pre", "vitest"),
	} {
		write(t, root, "package.json", text)
		got := detect(t, root)
		if got[0].Text() != first[0].Text() || Key(got) == Key(first) {
			t.Errorf("%s: the key is the same", name)
		}
	}
	write(t, root, "package.json", strings.Replace(manifest("npm run other", "echo pre", "vitest run"), `"x"`, `"y"`, 1))
	if Key(detect(t, root)) != Key(first) {
		t.Error("a script nobody calls asks again")
	}
}

// What a command names, or its manager reads, changes what the same words do.
func TestKey_ChangesWithTheFilesBehindTheWords(t *testing.T) {
	for _, tc := range []struct {
		doc, body, file string
		hidden          bool
	}{
		{"make test", "", "Makefile", true},
		{"make -C tools test", "", "tools/Makefile", true},
		{"make -f build/x.mk test", "", "build/x.mk", true},
		{"make -C tools -f x.mk test", "", "tools/x.mk", true},
		{"just web/test", "", "web/justfile", true},
		{"jest @conf/args.txt", "", "conf/args.txt", false},
		{"./scripts/test.sh", "", "scripts/test.sh", true},
		{"cd scripts && ./test.sh", "", "scripts/test.sh", true},
		{`bash "scripts/my test.sh" fast`, "", "scripts/my test.sh", true},
		{`bash -c ". ./env.sh; go test ./..."`, "", "env.sh", true},
		{"NODE_OPTIONS=--require=./hook.js npm run test", "vitest run", "hook.js", true},
		{"BASH_ENV=./rc.sh go test ./...", "", "rc.sh", true},
		{"just test", "", "justfile", true},
		{"./gradlew test", "", "gradlew", true},
		{"python scripts/t.py", "", "scripts/t.py", true},
		{"", "node scripts/t.js", "scripts/t.js", true},
		{"", "jest --config=conf/jest.json", "conf/jest.json", false},
		{"", "vitest run", ".npmrc", false},
		{"", "vitest run", ".yarnrc.yml", true},
		{"", "vitest run", "pnpm-workspace.yaml", true},
		{"", "vitest run", "bunfig.toml", true},
		{"", "vitest run", ".pnpmfile.cjs", true},
		{"", "vitest run", ".tool-versions", false},
		{"", "vitest run", ".nvmrc", false},
		{"", "vitest run", "mise.toml", false},
		{"", "vitest run", ".config/mise/config.toml", false},
		{"", "$npm_package_config_tool run", "package.json", true},
		// The manager's own set-up names a program to run in its place.
		{"", "vitest run", "tools/shell.sh", true},
		{"", "vitest run", ".yarn/releases/yarn-4.cjs", true},
		// A shell on Windows looks in the folder first.
		{"make test", "", "make.bat", true},
		{"", "vitest run", "vitest.cmd", true},
		{"npm run test -w apps/a", "npm run inner -w a", "apps/a/package.json", true},
		{"", "turbo run inner", "apps/a/package.json", true},
	} {
		name := tc.doc + tc.body
		fs := files{"package.json": pkg("test", "true"), "apps/a/package.json": pkg("test", "true", "inner", "true")}
		if tc.body != "" {
			fs["package.json"] = pkg("test", tc.body)
		}
		if _, ok := fs[tc.file]; !ok {
			fs[tc.file] = "one\n"
		}
		switch tc.file {
		case ".yarnrc.yml":
			fs["yarn.lock"] = ""
		case "pnpm-workspace.yaml", ".pnpmfile.cjs":
			fs["pnpm-lock.yaml"] = ""
		case "bunfig.toml":
			fs["bun.lock"] = ""
		case "tools/shell.sh":
			fs[".npmrc"] = "# ours\nscript-shell=./tools/shell.sh\n"
		case ".yarn/releases/yarn-4.cjs":
			fs["yarn.lock"] = ""
			fs[".yarnrc.yml"] = "yarnPath: \".yarn/releases/yarn-4.cjs\"\n"
		}
		root := project(t, fs)
		all := func() []Command {
			if tc.doc == "" {
				var out []Command
				for _, c := range detect(t, root) {
					if c.Dir == "" {
						out = append(out, c)
					}
				}
				return out
			}
			return withDoc(t, root, map[string]string{"test": tc.doc})
		}
		before := all()
		if len(before) != 1 {
			t.Errorf("%s: %v", name, told(before))
			continue
		}
		if !slices.ContainsFunc(before[0].Files, func(f File) bool { return f.Path == tc.file && !f.Unread }) || before[0].Hidden != tc.hidden {
			t.Errorf("%s: files %+v, hidden %v", name, before[0].Files, before[0].Hidden)
		}
		b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(tc.file)))
		write(t, root, tc.file, string(b)+"\n")
		if Key(all()) == Key(before) {
			t.Errorf("%s: %s is another, and the key is the same", name, tc.file)
		}
	}
}

func TestKey_ChangesWithTheManagerAndWhereALinkLeads(t *testing.T) {
	root := project(t, files{"package.json": pkg("test", "vitest run"), "a.sh": "same", "b.sh": "same"})
	key := func() string { return Key(detect(t, root)) }
	seen := map[string]bool{key(): true}
	write(t, root, "package.json", `{"packageManager": "npm@1", "scripts": {"test": "vitest run"}}`)
	if seen[key()] {
		t.Error("another version of the manager is asked for")
	}
	seen[key()] = true
	write(t, root, "package.json", `{"packageManager": "npm@1", "pnpm": {"executionEnv": {"nodeVersion": "1"}}, "scripts": {"test": "vitest run"}}`)
	if seen[key()] {
		t.Error("the manager is set up otherwise")
	}
	seen[key()] = true
	write(t, root, "yarn.lock", "")
	if seen[key()] {
		t.Error("another manager runs it")
	}

	run := func() []Command { return withDoc(t, root, map[string]string{"test": "sh run.sh"}) }
	link(t, "a.sh", filepath.Join(root, "run.sh"))
	first := run()
	if f := first[0].Files; len(f) != 1 || f[0].Path != "run.sh" || f[0].Unread {
		t.Fatalf("%+v", f)
	}
	if err := os.Remove(filepath.Join(root, "run.sh")); err != nil {
		t.Fatal(err)
	}
	link(t, "b.sh", filepath.Join(root, "run.sh"))
	if Key(run()) == Key(first) {
		t.Error("the link leads elsewhere, and the key is the same")
	}
}

func TestWithDoc_AFileThatIsNotThereIsSaid(t *testing.T) {
	root := project(t, files{"x": ""})
	c := withDoc(t, root, map[string]string{"test": "./later.sh"})[0]
	if !c.Hidden || !c.Unsure() || len(c.Files) != 1 || c.Files[0].Path != "later.sh" {
		t.Errorf("%+v", c)
	}
	write(t, root, "later.sh", "x")
	now := withDoc(t, root, map[string]string{"test": "./later.sh"})
	if slices.ContainsFunc(now[0].Files, func(f File) bool { return f.Unread }) || Key(now) == Key([]Command{c}) {
		t.Errorf("%+v", now)
	}
}

// What a person reads must be what runs.
func TestCommands_WhatCannotBeShownAsItIsIsNoCommand(t *testing.T) {
	for name, body := range map[string]string{
		"a zero-width letter": "np\u200bm test", "a joined one": "np\u034fm test", "a selector": "npm\U000e0100 test", "a blank of braille": "npm\u2800 test",
		"a space that is none": "npm\u00a0test", "an escape": "\x1b[2Ktrue", "in a script's name": "npm run te\u200bst", "in an option": "jest --wat\u200bch", "in a path": "sh scripts/\u202ex", "in a file": "sh x\ufe0f.sh",
		"in a variable": "A\u200b=1 true", "a line end in a path": "sh \"a/b\nc\"",
	} {
		if got := detect(t, project(t, files{"package.json": pkg("test", body)})); len(got) != 0 {
			t.Errorf("%s: %q", name, told(got))
		}
		if got := withDoc(t, project(t, files{"x": ""}), map[string]string{"test": body}); len(got) != 0 && !strings.Contains(body, "\n") {
			t.Errorf("the document's %s: %q", name, told(got))
		}
	}
	// Elsewhere it is written out, and the key still tells one from the other.
	seen := map[string]string{}
	for body, want := range map[string]string{"echo \"⚠\ufe0f x\"": "echo \"⚠\\ufe0f x\"", "echo \"⚠\\ufe0f x\"": "echo \"⚠\\ufe0f x\"", "true \u202e# lla": "true \\u202e# lla", "true a\rtrue": "true a\\u000dtrue"} {
		got := detect(t, project(t, files{"package.json": pkg("test", body)}))
		if len(got) != 1 || got[0].Script[0] != want {
			t.Errorf("%q: %+v", body, got)
			continue
		}
		if other, ok := seen[Key(got)]; ok {
			t.Errorf("%q and %q have one key", body, other)
		}
		seen[Key(got)] = body
		if got := withDoc(t, project(t, files{"x": ""}), map[string]string{"test": body}); len(got) != 1 || got[0].Line != body || got[0].Text() != want {
			t.Errorf("the document's %q: %+v", body, got)
		}
	}
	if got := detect(t, project(t, files{"package.json": pkg("test", "a &&\n\tпроверка")})); len(got) != 1 {
		t.Error("a line end is shown")
	}
}

func TestResolve_JoinsTheDocument(t *testing.T) {
	root := project(t, files{"go.mod": goMod, "Cargo.toml": "[package]\nname = \"x\"\n",
		"ORCHESTRA.md": "# X\n\n## Commands\n\n- Tests: `go test -short ./...`, `make e2e`\n- Dev: `go run .`\n"})
	got := list(Resolve(context.Background(), root))(t).Commands
	// Only the document's own rows: what it takes from the build files is
	// found here with its parser.
	same(t, "commands", told(got), []string{"build: " + goBuild, "vet: go vet ./...",
		"test: go test -short ./...", "test: make e2e", "cover: go test -short -coverprofile={cover} ./..."})
}

func TestCommand_TextAndCoverFile(t *testing.T) {
	c := Command{Program: "node", Args: []string{"my dir/x.js", "", `a"b`, "-coverprofile={cover}"}}
	if got, want := c.Text(), `node "my dir/x.js" "" "a\"b" -coverprofile={cover}`; got != want {
		t.Errorf("%s", got)
	}
	got := c.WithCoverFile("/tmp/c.out")
	if got.Args[3] != "-coverprofile=/tmp/c.out" || c.Args[3] != "-coverprofile={cover}" {
		t.Errorf("%v of %v", got.Args, c.Args)
	}
}

func FuzzWithDoc(f *testing.F) {
	for _, s := range []string{"make test", `a "b 'c`, "cd .. && npm run x -w a", "npm:x `$(", "A=B=C ./x"} {
		f.Add(s)
	}
	root := f.TempDir()
	write(f, root, "package.json", pkg("x", "npm run x", "deploy", "y", "r", `sh -c "npm run r"`))
	f.Fuzz(func(t *testing.T, line string) {
		if strings.Contains(line, "\n") {
			return
		}
		got, err := WithDoc(context.Background(), root, List{}, map[string]string{"test": line})
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(line) != "" && len(got.Commands)+len(got.LeftOut) != 1 {
			t.Errorf("%q vanished", line)
		}
		for _, l := range got.LeftOut {
			if !looksAsItIs(strings.ReplaceAll(l.Text+l.Detail, "\t", "")) && !strings.Contains(line, "\n") {
				t.Errorf("%q is shown as %q", line, l.Text)
			}
		}
		for _, c := range got.Commands {
			if c.Unsure() == (len(c.Doubts) == 0) {
				t.Errorf("%q: known %v, doubts %v", line, c.Known, c.Doubts)
			}
			if c.Line != strings.TrimSpace(line) {
				t.Errorf("%q became %q", line, c.Line)
			}
			for _, file := range c.Files {
				if !file.Unread && (strings.HasPrefix(file.Path, "..") || filepath.IsAbs(file.Path)) {
					t.Errorf("%q names %q", line, file.Path)
				}
			}
		}
	})
}
