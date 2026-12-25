package config

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const modelHere = rootHere + "llm:\n  api_base: http://127.0.0.1:1234/v1\n  model: m\n"

func rule(from, to, why string) BoundaryRule { return BoundaryRule{From: from, To: to, Why: why} }

func wantRules(t *testing.T, what string, got []BoundaryRule, want ...BoundaryRule) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: got %+v, want %+v", what, got, want)
	}
}

func TestDeny_ValidationNamesTheEntry(t *testing.T) {
	enforceTrust(t)
	for entry, field := range map[string]string{
		`{to: b}`:                     "deny[1].from",
		`{from: "  ", to: b}`:         "deny[1].from",
		`{from: a}`:                   "deny[1].to",
		`{from: ., to: b}`:            "deny[1].from",
		`{from: ./, to: b}`:           "deny[1].from",
		`{from: a, to: ../b}`:         "deny[1].to",
		`{from: a, to: x/../b}`:       "deny[1].to",
		`{from: a, to: 'x\..\b'}`:     "deny[1].to",
		`{from: a, to: b/..}`:         "deny[1].to",
		`{from: /a, to: b}`:           "deny[1].from",
		`{from: /, to: b}`:            "deny[1].from",
		`{from: '\\host\a', to: b}`:   "deny[1].from",
		`{from: 'C:\a', to: b}`:       "deny[1].from",
		`{from: 'c:a', to: b}`:        "deny[1].from",
		`{from: a/*, to: b}`:          "deny[1].from",
		`{from: a, to: "b?"}`:         "deny[1].to",
		`{from: a, to: "[b]"}`:        "deny[1].to",
		`{from: "a\nb", to: b}`:       "deny[1].from",
		`{from: a, to: a}`:            "deny[1].to",
		`{from: a/, to: './a'}`:       "deny[1].to",
		`{from: 'web\x/', to: store}`: "deny[1]", // the first entry again
		`{from: a, to: b, why: "` + strings.Repeat("ы", 201) + `"}`: "deny[1].why",
		`{from: a, to: b, why: "one\ntwo"}`:                         "deny[1].why",
	} {
		body := "architecture:\n  deny:\n    - {from: web/x, to: store}\n    - " + entry + "\n"
		for _, file := range []string{".orchestra.yml", LocalOverlayName} {
			path := writeProject(t, modelHere)
			if file == LocalOverlayName {
				writeSibling(t, path, file, body)
			} else {
				rewrite(t, path, modelHere+body)
			}
			_, err := Load(path)
			if err == nil {
				t.Errorf("%s in %s loads", entry, file)
			} else if s := err.Error(); !strings.Contains(s, "architecture."+field) || !strings.Contains(s, file) {
				t.Errorf("%s in %s: %s", entry, file, s)
			}
		}
		// What an edit puts there is held to the same.
		var r BoundaryRule
		if err := yaml.Unmarshal([]byte(entry), &r); err != nil {
			t.Fatal(err)
		}
		cfg := mustLoad(t, writeProject(t, modelHere+"architecture:\n  deny:\n    - {from: web/x, to: store}\n"))
		if err := cfg.Validate(); err != nil {
			t.Fatal(err)
		}
		cfg.Architecture.Deny = append(cfg.Architecture.Deny, r)
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "architecture."+field) {
			t.Errorf("%s by an edit: %v", entry, err)
		}
	}
	cfg := mustLoad(t, writeProject(t, modelHere+"architecture:\n  deny:\n    - {from: web/x, to: store}\n"))
	for _, r := range []BoundaryRule{rule("a", "../b", ""), rule("web/x", "store", "again")} {
		edited := cfg.Clone()
		edited.Architecture.Deny = append(edited.Architecture.Deny, r)
		if err := edited.Validate(); err == nil || !strings.Contains(err.Error(), "architecture.deny[1]") {
			t.Errorf("%+v: %v", r, err)
		}
	}
	wantRules(t, "the clone's edit is its own", cfg.Architecture.Deny, rule("web/x", "store", ""))
}

func TestDeny_IsReadInOneForm(t *testing.T) {
	enforceTrust(t)
	path := writeProject(t, modelHere+`architecture:
  deny:
    - {from: 'internal\web\', to: ./internal/store/, why: " only through core "}
    - {from: internal/store, to: internal/web}
    - {from: not/there/yet, to: my lib}
    - {from: app, to: app/private}
`)
	wantRules(t, "deny", mustLoad(t, path).Architecture.Deny, rule("internal/web", "internal/store", "only through core"),
		rule("internal/store", "internal/web", ""), rule("not/there/yet", "my lib", ""), rule("app", "app/private", ""))
}

// A project that nobody trusts says these words, also in the place of the
// user's own for the same pair, and they are shown to a person.
func TestDeny_ReasonHasNothingThatDoesNotPrint(t *testing.T) {
	home := enforceTrust(t)
	writeGlobal(t, home, "architecture:\n  deny:\n    - {from: a, to: b, why: \"by\\0core\"}\n    - {from: c, to: d, why: mine}\n")
	body := modelHere + `architecture:
  deny:
    - {from: c, to: d, why: "\e[2Jok\tthen"}
    - {from: e, to: f, why: "not \u202Edaer\u2069 \u200B"}
    - {from: g, to: h, why: "\0"}
`
	path := writeProject(t, body)
	cfg := mustLoad(t, path)
	wantRules(t, "deny", cfg.Architecture.Deny, rule("c", "d", "[2Jok then"), rule("e", "f", "not daer"), rule("g", "h", ""), rule("a", "b", "by core"))
	cfg.LLM.Model = "other"
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path, strings.Replace(body, "model: m", "model: other", 1))
}

func TestDeny_LayersAreUnited(t *testing.T) {
	const project = "architecture:\n  deny:\n    - {from: web, to: store}\n"
	for name, local := range map[string]string{
		"empty list": "architecture:\n  deny: []\n", "null list": "architecture:\n  deny:\n", "null block": "architecture: null\n", "other key": "architecture:\n  layers: [web]\n", "none": "{}\n",
		"a boundary of its own": "architecture:\n  deny:\n    - {from: mine, to: store}\n",
	} {
		t.Run(name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, "architecture:\n  deny:\n    - {from: users, to: secret}\n")
			path := writeProject(t, modelHere+project)
			writeSibling(t, path, LocalOverlayName, local)
			want := []BoundaryRule{rule("web", "store", ""), rule("users", "secret", "")}
			if name == "a boundary of its own" {
				want = append(want, rule("mine", "store", ""))
			}
			cfg := mustLoad(t, path)
			wantRules(t, "deny", cfg.Architecture.Deny, want...)
			// A boundary only forbids, so it asks for no trust and waits for none.
			if tr := cfg.Trust(); !tr.Trusted {
				t.Errorf("%+v", tr)
			}
			rewrite(t, path, modelHere+"architecture:\n  deny: []\n")
			wantRules(t, "the user's stays", mustLoad(t, path).Architecture.Deny, want[1:]...)
		})
	}
	// Nor does it go with what an untrusted workspace is refused.
	enforceTrust(t)
	cfg := mustLoad(t, writeProject(t, modelHere+project+"exec:\n  confirm: false\n"))
	if cfg.Trust().Trusted {
		t.Fatal("trusted")
	}
	wantRules(t, "untrusted", cfg.Architecture.Deny, rule("web", "store", ""))
}

func TestDeny_SamePairInTwoLayersLoads(t *testing.T) {
	home := enforceTrust(t)
	writeGlobal(t, home, "architecture:\n  deny:\n    - {from: web, to: store, why: global}\n    - {from: a, to: b, why: global}\n    - {from: c, to: d, why: global}\n")
	path := writeProject(t, modelHere+"architecture:\n  deny:\n    - {from: web, to: store, why: project}\n    - {from: a, to: b}\n")
	writeSibling(t, path, LocalOverlayName, "architecture:\n  deny:\n    - {from: 'web/', to: store, why: local}\n    - {from: c, to: d, why: local}\n")
	wantRules(t, "deny", mustLoad(t, path).Architecture.Deny, rule("web", "store", "project"), rule("a", "b", ""), rule("c", "d", "local"))
}

func TestDeny_SaveKeepsInheritedOutOfTheProjectFile(t *testing.T) {
	const own = "architecture:\n  # agreed in spring\n  deny:\n    - {from: web, to: store, why: ours} # keep\n"
	setup := func(t *testing.T, project string) (string, *ProjectConfig) {
		home := enforceTrust(t)
		writeGlobal(t, home, "architecture:\n  deny:\n    - {from: users, to: secret}\n    - {from: web, to: store, why: mine}\n")
		path := writeProject(t, project)
		writeSibling(t, path, LocalOverlayName, "architecture:\n  deny:\n    - {from: local, to: secret}\n")
		return path, mustLoad(t, path)
	}
	save := func(t *testing.T, path string, cfg *ProjectConfig, want string) {
		t.Helper()
		if err := CheckSave(path, cfg); err != nil {
			t.Fatal(err)
		}
		if err := Save(path, cfg); err != nil {
			t.Fatal(err)
		}
		wantFile(t, path, want)
	}
	t.Run("another setting", func(t *testing.T) {
		path, cfg := setup(t, modelHere+own)
		cfg.LLM.Model = "other"
		save(t, path, cfg, strings.Replace(modelHere, "model: m", "model: other", 1)+own)
	})
	t.Run("another setting beside a rule in other words", func(t *testing.T) {
		const own = "architecture:\n  deny:\n    - {from: 'web\\', to: ./store/, why: \" ours \"} # keep\n"
		path, cfg := setup(t, modelHere+own)
		cfg.LLM.Model = "other"
		save(t, path, cfg, strings.Replace(modelHere, "model: m", "model: other", 1)+own)
	})
	t.Run("a boundary more", func(t *testing.T) {
		path, cfg := setup(t, modelHere+own)
		cfg = cfg.Clone()
		cfg.Architecture.Deny = append(cfg.Architecture.Deny, rule("a", "b", "new"))
		if err := Save(path, cfg); err != nil {
			t.Fatal(err)
		}
		text := readFile(t, path)
		if !strings.HasPrefix(text, modelHere+own) || strings.Contains(text, "secret") || strings.Contains(text, "mine") {
			t.Fatalf("%s", text)
		}
		wantRules(t, "loaded again", mustLoad(t, path).Architecture.Deny, rule("web", "store", "ours"), rule("a", "b", "new"), rule("users", "secret", ""), rule("local", "secret", ""))
	})
	t.Run("the first of the project", func(t *testing.T) {
		path, cfg := setup(t, modelHere)
		cfg.Architecture.Deny = append(cfg.Architecture.Deny, rule("a", "b", ""))
		save(t, path, cfg, modelHere+"architecture:\n  deny:\n    - from: a\n      to: b\n")
	})
	t.Run("the last one goes", func(t *testing.T) {
		path, cfg := setup(t, modelHere+"architecture:\n  deny:\n    - {from: a, to: b}\n")
		cfg.Architecture.Deny = slices.DeleteFunc(cfg.Architecture.Deny, func(r BoundaryRule) bool { return r.From == "a" })
		save(t, path, cfg, modelHere)
	})
	t.Run("into another file", func(t *testing.T) {
		_, cfg := setup(t, modelHere+own)
		cfg.Architecture.Deny = append(cfg.Architecture.Deny, rule("a", "b", ""))
		other := filepath.Join(t.TempDir(), ".orchestra.yml")
		writeSibling(t, other, LocalOverlayName, "architecture:\n  deny:\n    - {from: x, to: y}\n")
		if err := Save(other, cfg); err != nil {
			t.Fatal(err)
		}
		m, err := decodeYAMLMap([]byte(readFile(t, other)))
		if err != nil {
			t.Fatal(err)
		}
		got, _ := getPath(m, boundariesPath)
		want := []any{map[string]any{"from": "web", "to": "store", "why": "ours"}, map[string]any{"from": "a", "to": "b"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%v", got)
		}
	})
}

func TestDiffArchitecture_SeesWhatApplies(t *testing.T) {
	const (
		block = "architecture:\n  layers: [web, core, store]\n  deny:\n    - {from: web, to: store, why: ours}\n    - {from: core, to: web}\n"
		root  = modelHere + "exclude_dirs: [dist]\n"
	)
	all := ArchitectureDiff{Hidden: []string{"core", "secret", "store", "users", "web"}}
	excluding := func(list string) map[string]string {
		return map[string]string{".orchestra.yml": strings.Replace(root, "[dist]", list, 1) + block}
	}
	web, core := rule("web", "store", "ours"), rule("core", "web", "")
	for name, c := range map[string]struct {
		next map[string]string // "-" removes the file
		want ArchitectureDiff
	}{
		"nothing":       {nil, ArchitectureDiff{}},
		"the same text": {map[string]string{".orchestra.yml": root + block}, ArchitectureDiff{}},
		"order and comments": {map[string]string{".orchestra.yml": "# hello\narchitecture:\n  deny: # these\n    - {to: 'web/', from: core}\n    - from: web\n      why: ours\n      to: 'store'\n  layers:\n    - web\n    - core\n    - store\n" +
			root}, ArchitectureDiff{}},
		"another setting": {map[string]string{".orchestra.yml": strings.Replace(root, "model: m", "model: x", 1) + block}, ArchitectureDiff{}},
		"taken away":      {map[string]string{".orchestra.yml": strings.Replace(root+block, "    - {from: core, to: web}\n", "", 1)}, ArchitectureDiff{Removed: []BoundaryRule{core}}},
		"turned round":    {map[string]string{".orchestra.yml": strings.Replace(root+block, "{from: core, to: web}", "{from: web, to: core}", 1)}, ArchitectureDiff{Added: []BoundaryRule{rule("web", "core", "")}, Removed: []BoundaryRule{core}}},
		"added":           {map[string]string{".orchestra.yml": root + block + "    - {from: a, to: b}\n"}, ArchitectureDiff{Added: []BoundaryRule{rule("a", "b", "")}}},
		"the reason":      {map[string]string{".orchestra.yml": strings.Replace(root+block, "ours", "theirs", 1)}, ArchitectureDiff{Added: []BoundaryRule{rule("web", "store", "theirs")}, Removed: []BoundaryRule{web}}},
		"layers":          {map[string]string{".orchestra.yml": strings.Replace(root+block, "[web, core, store]", "[core, web, store]", 1)}, ArchitectureDiff{Layers: true}},
		"file removed":    {map[string]string{".orchestra.yml": "-"}, ArchitectureDiff{Layers: true, Removed: []BoundaryRule{web, core}}},

		"local empty list":       {map[string]string{LocalOverlayName: "architecture:\n  deny: []\n"}, ArchitectureDiff{}},
		"local layers":           {map[string]string{LocalOverlayName: "architecture:\n  layers: []\n"}, ArchitectureDiff{Layers: true}},
		"moved to the local":     {map[string]string{".orchestra.yml": root, LocalOverlayName: block}, ArchitectureDiff{}},
		"the user's written out": {map[string]string{".orchestra.yml": root + block + "    - {from: users, to: secret}\n"}, ArchitectureDiff{}},

		"a folder hidden":        {excluding("[dist, store]"), all},
		"by a pattern":           {excluding("[dist, 's*']"), all},
		"by the local file":      {map[string]string{LocalOverlayName: "exclude_dirs: [dist, /web/]\n"}, all},
		"a part of it":           {excluding("[dist, handlers]"), all},
		"a name nowhere yet":     {excluding("[dist, gen]"), all},
		"at any second place":    {excluding("[dist, '*/gen']"), all},
		"at a second place":      {excluding("[dist, 'w*/gen']"), ArchitectureDiff{Hidden: []string{"web"}}},
		"at some places":         {excluding("[dist, '[sw]*/a/b']"), all},
		"by a class in it":       {excluding("[dist, 'web/[gh]en']"), ArchitectureDiff{Hidden: []string{"web"}}},
		"always hidden":          {excluding("[dist, vendor, node_modules, /build/, web/vendor/x, 'web/*/vendor']"), ArchitectureDiff{}},
		"hidden already":         {excluding("[dist, web/dist, dist]"), ArchitectureDiff{}},
		"a place in it":          {excluding("[dist, web/not/yet]"), ArchitectureDiff{Hidden: []string{"web"}}},
		"its files":              {excluding("[dist, '*.go']"), all},
		"other folders":          {excluding("[docs/old, 'x*/web', 'docs/[ab]', dist, web/dist/x]"), ArchitectureDiff{}},
		"shown again":            {excluding("[]"), ArchitectureDiff{}},
		"the project's own root": {map[string]string{".orchestra.yml": strings.Replace(root, "project_root: .", "project_root: ./web", 1) + block}, all},
	} {
		t.Run(name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, "architecture:\n  deny:\n    - {from: users, to: secret}\n")
			path := writeProject(t, root+block)
			dir := filepath.Dir(path)
			for _, f := range []string{"web/handlers/h.go", "web/dist/x/d.js"} {
				if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(f)), 0o755); err != nil {
					t.Fatal(err)
				}
				writeSibling(t, filepath.Join(dir, f), filepath.Base(f), "x\n")
			}
			next := map[string][]byte{}
			for f, text := range c.next {
				if next[f] = []byte(text); text == "-" {
					next[f] = nil
				}
			}
			got, err := DiffArchitecture(dir, next)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) || got.Empty() != reflect.DeepEqual(c.want, ArchitectureDiff{}) {
				t.Errorf("got  %+v\nwant %+v", got, c.want)
			}
			wantFile(t, path, root+block)
		})
	}
}

func TestDiffArchitecture_BrokenYAMLIsAnError(t *testing.T) {
	enforceTrust(t)
	const deny = "architecture:\n  deny:\n    - {from: web, to: store}\n"
	guarded := filepath.Dir(writeProject(t, modelHere+deny))
	free := filepath.Dir(writeProject(t, modelHere))
	for name, next := range map[string]map[string][]byte{
		"project file":       {".orchestra.yml": []byte(modelHere + deny + "  x: [\n")},
		"local file":         {LocalOverlayName: []byte("a: b: c\n")},
		"conflict":           {".orchestra.yml": []byte("<<<<<<< HEAD\n" + modelHere)},
		"nothing in it":      {".orchestra.yml": {}},
		"no root":            {".orchestra.yml": []byte(strings.Replace(modelHere, rootHere, "", 1) + deny)},
		"no such value":      {LocalOverlayName: []byte("agent:\n  profile: no-such\n")},
		"wrong type":         {".orchestra.yml": []byte(modelHere + "architecture:\n  deny: web\n")},
		"out of the project": {".orchestra.yml": []byte(modelHere + "architecture:\n  deny:\n    - {from: ../web, to: store}\n")},
	} {
		if d, err := DiffArchitecture(guarded, next); err == nil {
			t.Errorf("%s: %+v", name, d)
		}
		if d, err := DiffArchitecture(free, next); err != nil || d.Layers || d.Removed != nil || d.Hidden != nil {
			t.Errorf("%s with nothing to lose: %+v, %v", name, d, err)
		}
	}
	if _, err := DiffArchitecture(guarded, map[string][]byte{"sub/.orchestra.yml": nil}); err == nil {
		t.Error("a file that is no layer")
	}
	// What is there now does not parse: nobody can say what would be lost.
	writeSibling(t, filepath.Join(free, ".orchestra.yml"), ".orchestra.yml", "a: [\n")
	if _, err := DiffArchitecture(free, map[string][]byte{".orchestra.yml": []byte(modelHere)}); err == nil {
		t.Error("a broken file told what applies")
	}
}

func TestDiffArchitecture_AProjectWithoutAFile(t *testing.T) {
	home := enforceTrust(t)
	dir := t.TempDir()
	diff := func(file, text string) ArchitectureDiff {
		t.Helper()
		d, err := DiffArchitecture(dir, map[string][]byte{file: []byte(text)})
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		return d
	}
	const deny = "architecture:\n  deny:\n    - {from: web, to: store}\n"
	for _, file := range []string{".orchestra.yml", LocalOverlayName} {
		if d := diff(file, modelHere); !d.Empty() {
			t.Errorf("%s: %+v", file, d)
		}
		wantRules(t, file, diff(file, deny).Added, rule("web", "store", ""))
	}
	writeGlobal(t, home, "architecture:\n  deny:\n    - {from: users, to: secret}\n")
	if d := diff(".orchestra.yml", modelHere+"exclude_dirs: [secret]\n"); !slices.Equal(d.Hidden, []string{"secret", "users"}) || d.Removed != nil {
		t.Errorf("%+v", d)
	}
	if d := diff(".orchestra.yml", strings.Replace(modelHere, "project_root: .", "project_root: ./web", 1)); !slices.Equal(d.Hidden, []string{"secret", "users"}) {
		t.Errorf("another root in the first file: %+v", d)
	}
	if d := diff(".orchestra.yml", modelHere+"exclude_dirs: [.git, node_modules, dist, build, .orchestra]\n"); !d.Empty() {
		t.Errorf("the usual first file: %+v", d)
	}
}

// The root goes in one text and comes back as another in the next: neither is
// nothing.
func TestDiffArchitecture_RootInTwoSteps(t *testing.T) {
	enforceTrust(t)
	const deny = "architecture:\n  deny:\n    - {from: web, to: store}\n"
	path := writeProject(t, modelHere+deny)
	dir := filepath.Dir(path)
	without := strings.Replace(modelHere, rootHere, "", 1) + deny
	if d, err := DiffArchitecture(dir, map[string][]byte{".orchestra.yml": []byte(without)}); err == nil {
		t.Errorf("a text without the root: %+v", d)
	}
	rewrite(t, path, without)
	d, err := DiffArchitecture(dir, map[string][]byte{".orchestra.yml": []byte("project_root: ./web\n" + without)})
	if err != nil || !slices.Equal(d.Hidden, []string{"store", "web"}) {
		t.Errorf("another root: %+v, %v", d, err)
	}
	d, err = DiffArchitecture(dir, map[string][]byte{".orchestra.yml": []byte(rootHere + without)})
	if err != nil || !d.Empty() {
		t.Errorf("the same root: %+v, %v", d, err)
	}
}

// The order of layers is a rule too: it can lose its code as a boundary can.
func TestDiffArchitecture_LayersLoseTheirCode(t *testing.T) {
	enforceTrust(t)
	const layers = "architecture:\n  layers: [app/web/, store]\n"
	path := writeProject(t, modelHere+layers)
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"a name":       {modelHere + "exclude_dirs: [store]\n" + layers, []string{"app/web", "store"}},
		"above":        {modelHere + "exclude_dirs: ['*/web']\n" + layers, []string{"app/web", "store"}},
		"beside":       {modelHere + "exclude_dirs: [app/other]\n" + layers, nil},
		"inside":       {modelHere + "exclude_dirs: ['app/*/x/y']\n" + layers, []string{"app/web"}},
		"another root": {strings.Replace(modelHere, "project_root: .", "project_root: ./app", 1) + layers, []string{"app/web", "store"}},
	} {
		d, err := DiffArchitecture(filepath.Dir(path), map[string][]byte{".orchestra.yml": []byte(c.text)})
		if err != nil || d.Layers || !slices.Equal(d.Hidden, c.want) {
			t.Errorf("%s: %+v, %v", name, d, err)
		}
	}
}
