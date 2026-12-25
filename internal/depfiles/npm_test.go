package depfiles

import (
	"reflect"
	"strings"
	"testing"
)

func TestPackageJSON_Scopes(t *testing.T) {
	src := `{
  "name": "app", "dependencies": {
    "left": "^1.0.0", "@scope/right": "npm:other@2",
    "twice": "1"
  },
  "Dependencies": {"case": "1"},
  "scripts": {"dependencies": "no", "x": ["dependencies"]},
  "devDependencies": {
    "test\u0065r": "*",
    "twice": "2",
    "twice": "3"
  },
  "peerDependencies": {}, "peerDependenciesMeta": {"left": {"optional": true}},
  "peerDependencies": {"host": ">=1"},

  "optionalDependencies": {"extra": "file:../extra"}
}
`
	got, err := PackageJSON("web/package.json", []byte("\ufeff"+src))
	if err != nil {
		t.Fatal(err)
	}
	dep := func(name, version, scope string, line int) Dep {
		return Dep{Name: name, Version: version, Scope: scope, File: "web/package.json", Line: line, Direct: true}
	}
	want := []Dep{
		dep("left", "^1.0.0", "dependencies", 3), dep("@scope/right", "npm:other@2", "dependencies", 3),
		dep("twice", "1", "dependencies", 4),
		dep("tester", "*", "devDependencies", 9), dep("twice", "3", "devDependencies", 11),
		dep("host", ">=1", "peerDependencies", 14),
		dep("extra", "file:../extra", "optionalDependencies", 16),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestPackageJSON_BrokenIsAnError(t *testing.T) {
	for name, src := range map[string]string{
		"nothing":               "",
		"half of it":            `{"dependencies": {"secret": "1"`,
		"a conflict":            "{\n<<<<<<< secret\n",
		"two of them":           `{"dependencies": {}} {"secret": 1}`,
		"a list":                `["secret"]`,
		"dependencies as list":  `{"dependencies": ["secret"]}`,
		"a version of no text":  `{"dependencies": {"secret": 1}}`,
		"a lock file":           `{"name": "x", "lockfileVersion": 3, "packages": {"secret": {}}}`,
		"an old lock file":      `{"dependencies": {"secret": {"version": "1"}}}`,
		"a large file":          `{"x": "` + strings.Repeat("secret", mostManifest/6) + `"}`,
		"nested without an end": `{"x": ` + strings.Repeat("[", 100_000),
	} {
		deps, err := PackageJSON("package.json", []byte(src))
		if err == nil {
			t.Errorf("%s: read as %v", name, deps)
		} else if strings.Contains(err.Error(), "secret") || !strings.HasPrefix(err.Error(), "package.json") {
			t.Errorf("%s: the error is %q", name, err)
		}
	}
	for _, src := range []string{"{}", `{"dependencies": null}`} {
		if deps, err := PackageJSON("package.json", []byte(src)); len(deps) != 0 || err != nil {
			t.Errorf("%s: %v, %v", src, deps, err)
		}
	}
}

func FuzzPackageJSON(f *testing.F) {
	f.Add([]byte(`{"dependencies": {"a": "1"}, "devDependencies": {"a": "1", "b": "2"}}`))
	f.Fuzz(func(t *testing.T, src []byte) {
		deps, err := PackageJSON("package.json", src)
		if err != nil && deps != nil {
			t.Error("both")
		}
		for i, d := range deps {
			if d.Line < 1 || i > 0 && d.Line < deps[i-1].Line {
				t.Errorf("%+v", deps)
			}
		}
	})
}
