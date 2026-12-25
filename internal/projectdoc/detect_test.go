package projectdoc

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func project(t testing.TB, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		writeFile(t, root, name, text)
	}
	return root
}

const goMod = "module example.com/x\n\ngo 1.26.0\n"

func scripts(names ...string) string {
	for i, n := range names {
		names[i] = fmt.Sprintf("%q: \"run it\"", n)
	}
	return `{"scripts": {` + strings.Join(names, ", ") + `}}`
}

func TestDetectCommands_ByManifest(t *testing.T) {
	const program = "package main\n"
	type want map[CommandKind][]string
	for name, tc := range map[string]struct {
		files map[string]string
		want  want
		from  string
	}{
		"go": {map[string]string{"go.mod": goMod}, want{
			CommandTest: {"go test ./..."}, CommandCheck: {"go vet ./..."}}, "go.mod"},
		"go, one program": {map[string]string{"go.mod": goMod, "cmd/app/main.go": program, "cmd/lib/lib.go": "package lib\n"}, want{
			CommandDev: {"go run ./cmd/app"}, CommandTest: {"go test ./..."}, CommandCheck: {"go vet ./..."}}, "go.mod"},
		"go, two programs": {map[string]string{"go.mod": goMod, "cmd/a/main.go": program, "cmd/b/main.go": program}, want{
			CommandTest: {"go test ./..."}, CommandCheck: {"go vet ./..."}}, "go.mod"},
		"go, a program whose name is more than a name": {map[string]string{"go.mod": goMod, "cmd/a & b/main.go": program}, want{
			CommandTest: {"go test ./..."}, CommandCheck: {"go vet ./..."}}, "go.mod"},
		"npm, all": {map[string]string{"package.json": scripts("start", "dev", "test", "lint", "check", "typecheck", "preview", "demo", "deploy")}, want{
			CommandDev: {"npm run dev"}, CommandTest: {"npm run test"},
			CommandCheck: {"npm run check", "npm run typecheck", "npm run lint"},
			CommandDemo:  {"npm run demo"}, CommandProd: {"npm run deploy"}}, "package.json"},
		"npm, second choices": {map[string]string{"package.json": scripts("start", "preview", "lint")}, want{
			CommandDev: {"npm run start"}, CommandCheck: {"npm run lint"}, CommandDemo: {"npm run preview"}}, "package.json"},
		"cargo": {map[string]string{"Cargo.toml": "[package]\nname = \"x\"\n", "src/main.rs": "fn main() {}\n", "clippy.toml": ""}, want{
			CommandDev: {"cargo run"}, CommandTest: {"cargo test"}, CommandCheck: {"cargo clippy"}}, "Cargo.toml"},
		"cargo, a library": {map[string]string{"Cargo.toml": "[workspace]\n"}, want{
			CommandTest: {"cargo test"}, CommandCheck: {"cargo check"}}, "Cargo.toml"},
		"pyproject": {map[string]string{"pyproject.toml": "[tool.pytest.ini_options]\n[tool.ruff]\n"}, want{
			CommandTest: {"pytest"}, CommandCheck: {"ruff check ."}}, "pyproject.toml"},
		"requirements": {map[string]string{"requirements.txt": "flask\n# ruff one day\n", "requirements-dev.txt": "pytest>=8\n"}, want{
			CommandTest: {"pytest"}}, "requirements-dev.txt"},
		"python without tools": {map[string]string{"pyproject.toml": "[project]\nname = \"x\"\n"}, want{}, ""},
		"make": {map[string]string{"Makefile": "V := 1\nlint := no\n.PHONY: run test\nrun test: build\n\tgo x\ncheck:\nlint::\ndemo :\ndeploy:\n"}, want{
			CommandDev: {"make run"}, CommandTest: {"make test"}, CommandCheck: {"make check", "make lint"},
			CommandDemo: {"make demo"}, CommandProd: {"make deploy"}}, "Makefile"},
		"make, dev first": {map[string]string{"Makefile": "run:\ndev:\n"}, want{CommandDev: {"make dev"}}, "Makefile"},
	} {
		t.Run(name, func(t *testing.T) {
			got := DetectCommands(project(t, tc.files))
			if len(got) != len(tc.want) {
				t.Errorf("got %+v", got)
			}
			for kind, lines := range tc.want {
				c, ok := got.Of(kind)
				if !ok || !slices.Equal(c.Lines, lines) || c.Source != SourceManifest || c.From != tc.from {
					t.Errorf("%s: %+v", kind, c)
				}
			}
		})
	}
}

func TestDetectCommands_SeveralFiles(t *testing.T) {
	got := DetectCommands(project(t, map[string]string{
		"go.mod": goMod, "package.json": scripts("test", "dev"), "Makefile": "test:\ndeploy:\n",
	}))
	want := Commands{
		{CommandDev, []string{"npm run dev"}, "", SourceManifest, "package.json"},
		{CommandTest, []string{"go test ./...", "npm run test"}, "", SourceManifest, "go.mod, package.json"},
		{CommandCheck, []string{"go vet ./..."}, "", SourceManifest, "go.mod"},
		{CommandProd, []string{"make deploy"}, "", SourceManifest, "Makefile"},
	}
	if !slices.EqualFunc(got, want, func(a, b Command) bool { return a.From == b.From && sameCommands(Commands{a}, Commands{b}) }) {
		t.Errorf("got %+v", got)
	}
}

func TestDetectCommands_SkipsTheNpmPlaceholder(t *testing.T) {
	root := project(t, map[string]string{"package.json": `{"scripts": {"test": "echo \"Error: no test specified\" && exit 1", "dev": " "}}`})
	if got := DetectCommands(root); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestDetectCommands_PackageManagerFromTheLockFile(t *testing.T) {
	for lock, manager := range map[string]string{
		"pnpm-lock.yaml": "pnpm", "yarn.lock": "yarn", "bun.lock": "bun", "bun.lockb": "bun", "package-lock.json": "npm",
	} {
		c, _ := DetectCommands(project(t, map[string]string{"package.json": scripts("test"), lock: ""})).Of(CommandTest)
		if !slices.Equal(c.Lines, []string{manager + " run test"}) {
			t.Errorf("%s: %+v", lock, c)
		}
	}
}

func TestDetectCommands_RefusesAScriptNameThatIsMoreThanAName(t *testing.T) {
	root := project(t, map[string]string{
		"package.json": scripts("dev && x", "test\nrm", "lint; x"),
		"Makefile":     "deploy&&x:\n",
	})
	if got := DetectCommands(root); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestDetectCommands_BrokenManifestIsSkipped(t *testing.T) {
	root := project(t, map[string]string{
		"package.json": `{"scripts": {`, "go.mod": "\x00\x01", "Cargo.toml": "nothing", "pyproject.toml": "pytest",
		"Makefile": "test:\n" + strings.Repeat("# long\n", 1<<20/7),
	})
	if got := DetectCommands(root); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
	if got := DetectStack(root, "en", 450); got != "" {
		t.Errorf("got %q", got)
	}
	writeFile(t, root, "Makefile", "\ufefftest:\r\n")
	if got := DetectCommands(root); len(got) != 1 {
		t.Errorf("the good file was not read: %+v", got)
	}
}

func TestDetectCommands_EmptyFolder(t *testing.T) {
	if got := DetectCommands(t.TempDir()); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
	if got := DetectStack(t.TempDir(), "ru", 450); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestDetectStack_NamesLanguagesAndDirectDependencies(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod + "\nrequire one.dev/a v1.0.0\n\nrequire (\n\ttwo.dev/b v1.2.3\n\tthree.dev/c v1.0.0 // indirect\n)\n",
		"package.json": `{"engines": {"node": ">=20"}, "devDependencies": {"typescript": "^5.4.0"},
			"dependencies": {"zod": "1", "react": "2", "bad\n## Команды": "3"}}`,
		"Cargo.toml":     "[package]\nedition = \"2021\"\nrust-version = \"1.75\"\n[dependencies]\nserde = \"1\"\n[dependencies.tokio]\nversion = \"1\"\n[dev-dependencies]\nno = \"1\"\n",
		"pyproject.toml": "[project]\nrequires-python = \">=3.11\"\ndependencies = [\n  \"flask[async]>=2\", # web\n  'httpx',\n]\n",
	})
	want := `- Go 1.26.0
- TypeScript ^5.4.0, Node >=20, npm
- Rust 1.75, edition 2021
- Python >=3.11
- Зависимости (go.mod):
  - one.dev/a
  - two.dev/b
- Зависимости (package.json):
  - zod
  - react
  - typescript
- Зависимости (Cargo.toml):
  - serde
  - tokio
- Зависимости (pyproject.toml):
  - flask
  - httpx`
	if got := DetectStack(root, "ru", 2000); got != want {
		t.Errorf("got\n%s", got)
	}
}

func TestDetectStack_FitsItsTopic(t *testing.T) {
	var deps []string
	for i := range 200 {
		deps = append(deps, fmt.Sprintf(`"package-%03d": "1.0.0"`, i))
	}
	root := project(t, map[string]string{"package.json": `{"dependencies": {` + strings.Join(deps, ",") + `}}`})
	full := DetectStack(root, "en", 450)
	if strings.Count(full, "package-") != 8 || !strings.HasSuffix(full, "- package-007") {
		t.Errorf("got\n%s", full)
	}
	for limit := range utf8.RuneCountInString(full) {
		got := DetectStack(root, "en", limit)
		if utf8.RuneCountInString(got) > limit || strings.HasSuffix(got, ":") ||
			got != "" && !strings.HasPrefix(full+"\n", got+"\n") {
			t.Fatalf("limit %d: %q", limit, got)
		}
	}
}

func TestParseTOML_AnUnclosedArrayEndsTheFile(t *testing.T) {
	text := "[a]\nx = [\n  \"y [1]\", # ]\n]\nk = \"v\"\n" + strings.Repeat("b = [\n", 1<<16)
	got := parseTOML(text)
	want := tomlFile{{table: "a"}, {"a", "x", "y [1]"}, {"a", "k", `"v"`}}
	if !slices.Equal(got, want) {
		t.Errorf("got %d entries", len(got))
	}
}

func TestDetect_AFileNameIsNoMoreThanAName(t *testing.T) {
	root := project(t, map[string]string{
		"requirements, go.mod.txt": "pytest\n", "requirements `x`.txt": "ruff\n",
	})
	if got, stack := DetectCommands(root), DetectStack(root, "en", 450); len(got) != 0 || stack != "" {
		t.Errorf("%+v, %q", got, stack)
	}
}

func TestDetect_OneOddFieldDoesNotHideThePackage(t *testing.T) {
	for _, field := range []string{`"engines": ["node >= 0.8"]`, `"engines": {"node": 20}`, `"dependencies": {"odd": {"a": 1}, "react": "1"}`} {
		root := project(t, map[string]string{"package.json": `{` + field + `, "scripts": {"dev": {"x": 1}, "start": "s", "test": "t"}}`})
		want := Commands{{Kind: CommandDev, Lines: []string{"npm run start"}}, {Kind: CommandTest, Lines: []string{"npm run test"}}}
		if got := DetectCommands(root); !sameCommands(got, want) {
			t.Errorf("%s: %+v", field, got)
		}
		stack := DetectStack(root, "en", 450)
		if !strings.HasPrefix(stack, "- JavaScript, npm") || strings.Contains(field, "react") != strings.Contains(stack, "react") {
			t.Errorf("%s: %q", field, stack)
		}
	}
}
