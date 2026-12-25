package projectdoc

import (
	"slices"
	"testing"
)

// npm reads "scripts" and nothing that only looks like it.
func TestReadPackage_TheScriptsAreTheOnesNpmRuns(t *testing.T) {
	for name, text := range map[string]string{
		"another case after it": `{"scripts": {"test": "really"}, "Scripts": {"test": "shown"}}`,
		"twice":                 `{"scripts": {"test": "shown"}, "scripts": {"test": "shown", "test": "really"}}`,
	} {
		p, ok := ReadPackage(project(t, map[string]string{"package.json": text}), ".")
		if !ok || p.Scripts["test"] != "really" {
			t.Errorf("%s: %+v", name, p)
		}
	}
	if p, ok := ReadPackage(project(t, map[string]string{"package.json": `{"SCRIPTS": {"test": "shown"}}`}), "."); !ok || p.Has("test") {
		t.Errorf("%+v", p)
	}
}

func TestReadPackage_AFolderOfTheProject(t *testing.T) {
	root := project(t, map[string]string{
		"package.json": `{"workspaces": ["apps/*"], "packageManager": "yarn@4.1.0"}`, "yarn.lock": "",
		"apps/web/package.json": scripts("test"),
		"own/package.json":      scripts("test"), "own/pnpm-lock.yaml": "", "pnpm/pnpm-workspace.yaml": "", "pnpm/package.json": "{}",
	})
	for dir, want := range map[string]Package{
		".":        {Manager: "yarn", ManagerPin: "yarn@4.1.0", Workspaces: true},
		"apps/web": {Manager: "yarn"},
		"own":      {Manager: "pnpm"},
		"pnpm":     {Manager: "yarn", Workspaces: true},
	} {
		got, ok := ReadPackage(root, dir)
		if !ok || got.Manager != want.Manager || got.ManagerPin != want.ManagerPin || got.Workspaces != want.Workspaces || got.Has("test") != (dir == "apps/web" || dir == "own") {
			t.Errorf("%s: %+v", dir, got)
		}
	}
	for text, want := range map[string]bool{`{"workspaces": null}`: false, `{"workspaces": false}`: false, `{"workspaces": {}}`: false,
		`{"workspaces": ["a"]}`: true, `{"workspaces": {"packages": ["a"]}}`: true} {
		if p, _ := ReadPackage(project(t, map[string]string{"package.json": text}), "."); p.Workspaces != want {
			t.Errorf("%s: %v", text, p.Workspaces)
		}
	}
	for _, dir := range []string{"gone", "..", "../x"} {
		if p, ok := ReadPackage(root, dir); ok {
			t.Errorf("%s: %+v", dir, p)
		}
	}
}

func TestReadGoWork_ItsModules(t *testing.T) {
	root := project(t, map[string]string{
		"go.work": "go 1.26\n\nuse ./a // first\nuse (\n\t\"./b c\"\n\t`../out`\n)\n", "a/go.mod": goMod, "x/go.mod": "not one",
	})
	dirs, ok := ReadGoWork(root, ".")
	if !ok || !slices.Equal(dirs, []string{"./a", "./b c", "../out"}) {
		t.Errorf("got %q", dirs)
	}
	if _, ok := ReadGoWork(root, "a"); ok {
		t.Error("a has no go.work")
	}
	if !IsGoModule(root, "a") || IsGoModule(root, "x") || IsGoModule(root, ".") {
		t.Error("only a is a module")
	}
}

func TestKindNamed(t *testing.T) {
	for name, want := range map[string]CommandKind{"Тесты": CommandTest, "check": CommandCheck, "prod": CommandProd, "Разработка": CommandDev, "build": ""} {
		if got := KindNamed(name); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestPackage_OwnsWhatItsWorkspacesName(t *testing.T) {
	for _, tc := range []struct {
		files  map[string]string
		in, no []string
	}{
		{map[string]string{"package.json": `{"workspaces": ["packages/*", "./tools/", "!packages/old"]}`},
			[]string{"packages/a", "tools"}, []string{"packages/a/b", "packages/old", "examples/app", "packages"}},
		{map[string]string{"package.json": `{"workspaces": {"packages": ["apps/**"]}}`}, []string{"apps/a", "apps/a/b"}, []string{"x"}},
		{map[string]string{"package.json": "{}", "pnpm-workspace.yaml": "packages:\n  # ours\n  - 'libs/*' # all\n- \"!libs/old\"\n  - tools\ncatalog:\n  - apps/a\n"}, []string{"libs/a", "tools"}, []string{"apps/a", "libs/old"}},
		{map[string]string{"package.json": "{}", "pnpm-workspace.yaml": "packages: ['a', b/*]\n"}, []string{"a", "b/c"}, []string{"c"}},
		{map[string]string{"package.json": "{}", "pnpm-workspace.yaml": ""}, []string{"any/where"}, nil},
		{map[string]string{"package.json": "{}"}, nil, []string{"a"}},
	} {
		p, _ := ReadPackage(project(t, tc.files), ".")
		for _, dir := range tc.in {
			if !p.Owns(dir) {
				t.Errorf("%v: %s is a package of it", tc.files, dir)
			}
		}
		for _, dir := range tc.no {
			if p.Owns(dir) {
				t.Errorf("%v: %s is no package of it", tc.files, dir)
			}
		}
	}
}

func TestReadGoLines_WhatChoosesTheToolchain(t *testing.T) {
	root := project(t, map[string]string{"go.mod": "module x\n\ngo 1.26 // now\ntoolchain go1.26.1\nrequire a v1\n", "w/go.work": "go 1.25\nuse .\n"})
	for file, want := range map[string][]string{"go.mod": {"go 1.26", "toolchain go1.26.1"}, "w/go.work": {"go 1.25"}} {
		if got, ok := ReadGoLines(root, file); !ok || !slices.Equal(got, want) {
			t.Errorf("%s: %q, %v", file, got, ok)
		}
	}
	if _, ok := ReadGoLines(root, "gone/go.mod"); ok {
		t.Error("there is no such file")
	}
}
