package cifiles

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

const flow = ".github/workflows/ci.yml"

func read(pairs ...string) Pipeline {
	files := map[string][]byte{}
	for i := 0; i < len(pairs); i += 2 {
		files[pairs[i]] = []byte(pairs[i+1])
	}
	return Read(context.Background(), files)
}

// job is the one job of that name.
func job(t *testing.T, p Pipeline, name string) Job {
	t.Helper()
	var found []Job
	for _, j := range p.Jobs {
		if j.Name == name {
			found = append(found, j)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d jobs %q in %+v", len(found), name, p)
	}
	return found[0]
}

func unread(t *testing.T, p Pipeline, want ...string) {
	t.Helper()
	if len(p.Unread) != len(want) {
		t.Fatalf("unread: %q, want %q", p.Unread, want)
	}
	for i := range want {
		if !strings.Contains(p.Unread[i], want[i]) {
			t.Errorf("unread %d: %q, want %q in it", i, p.Unread[i], want[i])
		}
	}
}

func runs(j Job) (out []string) {
	for _, s := range j.Steps {
		out = append(out, s.Run+s.Uses)
	}
	return out
}

func TestRead_Workflow(t *testing.T) {
	p := read(flow, `name: CI
on: [push, pull_request]
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - name: Build
        run: go build ./...
      - run: |
          go vet ./...
          go test ./...
`)
	unread(t, p)
	want := Job{File: flow, Name: "build", Line: 4, OS: []string{"linux"}, Auto: true, RightsUnsaid: true, Steps: []Step{
		{Line: 7, Uses: "actions/checkout@v4"},
		{Line: 8, Run: "go build ./..."},
		{Line: 10, Run: "go vet ./...\ngo test ./..."},
	}}
	if len(p.Jobs) != 1 || !reflect.DeepEqual(p.Jobs[0], want) {
		t.Fatalf("got  %+v\nwant %+v", p.Jobs, want)
	}
}

func TestRead_MatrixOfSystems(t *testing.T) {
	for _, c := range []struct {
		name, runsOn, matrix string
		want                 string
		unread               bool
	}{
		{"axis", "${{ matrix.os }}", "os: [ubuntu-latest, windows-2022, macos-14]", "linux windows macos", false},
		{"two of one system", "${{matrix.os}}", "os: [ubuntu-22.04, ubuntu-24.04]", "linux", false},
		{"include alone", "${{ matrix.os }}", "include: [{os: windows-latest}, {os: ubuntu-latest, go: 1}]", "windows linux", false},
		{"axis and include", "${{ matrix.os }}", "{os: [ubuntu-latest], include: [{os: macos-latest}]}", "linux macos", false},
		{"exclude", "${{ matrix.os }}", "{os: [ubuntu-latest, windows-latest], exclude: [{os: windows-latest}]}", "linux", false},
		{"one pair left out", "${{ matrix.os }}", "{os: [ubuntu-latest, windows-latest], go: [1, 2], exclude: [{os: windows-latest, go: 1}]}", "linux windows", false},
		{"field of an axis", "${{ matrix.on.name }}", "on: [{name: windows-latest}, {name: ubuntu-latest}]", "windows linux", false},
		{"part of the name", "${{ matrix.os }}-latest", "os: [ubuntu, macos]", "linux macos", false},
		{"labels", "[self-hosted, Windows, x64]", "a: [1]", "windows", false},
		{"group", "{group: big, labels: [ubuntu-big]}", "a: [1]", "linux", false},
		{"own label", "self-hosted", "a: [1]", "", false},
		{"counted while it runs", "${{ matrix.os }}", "os: \"${{ fromJSON(needs.x.outputs.y) }}\"", "", false},
		{"one is not known", "${{ matrix.os }}", "os: [ubuntu-latest, big-box]", "linux", true},
	} {
		p := read(flow, "on: push\njobs:\n  a:\n    runs-on: "+c.runsOn+"\n    strategy:\n      matrix:\n        "+c.matrix+"\n    steps: [{run: make}]\n")
		if got := strings.Join(job(t, p, "a").OS, " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if (len(p.Unread) > 0) != c.unread {
			t.Errorf("%s: unread %q", c.name, p.Unread)
		}
	}
}

func TestRead_ManualOnlyIsNotAuto(t *testing.T) {
	for _, c := range []struct {
		on, more string
		auto     bool
	}{
		{"workflow_dispatch", "", false},
		{"{schedule: [{cron: '0 0 * * *'}], workflow_dispatch: {}}", "", false},
		{"release", "", false},
		{"push", "", true},
		{"pull_request", "", true},
		{"merge_group", "", true},
		{"{pull_request: }", "", true},
		{"{push: {branches: [main]}}", "", true},
		{"{push: {tags: ['v*']}}", "", false},
		{"{push: {tags: ['v*'], branches: [main]}}", "", true},
		{"{pull_request: {types: [closed]}}", "", false},
		{"{pull_request: {types: [opened, labeled]}}", "", true},
		{"push", "if: false", false},
		{"push", "if: ${{ false }}", false},
		{"push", "if: github.event_name == 'workflow_dispatch'", false},
		{"push", "if: github.event_name != 'push'", false},
		{"[push, pull_request]", "if: github.event_name != 'push'", true},
		{"push", "if: startsWith(github.ref, 'refs/tags/')", false},
		{"push", "if: \"!startsWith(github.ref, 'refs/tags/')\"", true},
		{"push", "if: github.ref == 'refs/heads/main' && github.repository == 'a/b'", true},
		{"push", "if: github.event_name == 'schedule' || github.actor == 'x'", true},
		{"push", "if: (github.event_name == 'schedule' || false) && github.actor == 'x'", false},
		{"push", "if: '((('", true},
	} {
		p := read(flow, "on: "+c.on+"\njobs:\n  a:\n    runs-on: ubuntu-latest\n    "+c.more+"\n    steps: [{run: make}]\n")
		if got := job(t, p, "a").Auto; got != c.auto {
			t.Errorf("on %s, %s: %v", c.on, c.more, got)
		}
	}
}

// What waits for a job that never runs by itself never runs by itself.
func TestRead_NeedsAJobThatIsNotAuto(t *testing.T) {
	p := read(flow, `on: push
jobs:
  c: {needs: [b], steps: [{run: make}]}
  b: {needs: a, steps: [{run: make}]}
  a: {if: github.event_name == 'release', steps: [{run: make}]}
  d: {needs: a, if: always(), steps: [{run: make}]}
  e: {needs: e, steps: [{run: make}]}
`)
	for name, want := range map[string]bool{"a": false, "b": false, "c": false, "d": true} {
		if job(t, p, name).Auto != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}

func TestRead_ReusedWorkflowOfThisProject(t *testing.T) {
	own := ".github/workflows/tests.yml"
	call := func(on, uses string) string {
		return "on: " + on + "\njobs:\n  call:\n    uses: " + uses + "\n    secrets: inherit\n"
	}
	tests := "on: workflow_call\njobs:\n  unit:\n    runs-on: windows-latest\n    steps: [{run: go test ./...}]\n"

	p := read(flow, call("push", "./"+own), own, tests)
	unread(t, p)
	if j := job(t, p, "unit"); !j.Auto || j.File != own || len(j.OS) != 1 {
		t.Errorf("called: %+v", j)
	}
	if j := job(t, p, "call"); !j.Auto || len(j.Steps) != 1 || !j.Steps[0].Secrets || j.Steps[0].Line != 4 {
		t.Errorf("calling: %+v", j)
	}
	if j := job(t, read(flow, call("workflow_dispatch", "./"+own), own, tests), "unit"); j.Auto {
		t.Error("called by hand only, and Auto")
	}
	if j := job(t, read(own, tests), "unit"); j.Auto {
		t.Error("called by nobody, and Auto")
	}
	// Two that call each other end.
	read(flow, call("push", "./"+own), own, call("workflow_call", "./"+flow))

	unread(t, read(flow, call("push", "someone/shared/.github/workflows/go.yml@v2")), flow+":4: ")
	unread(t, read(flow, call("push", "./.github/workflows/gone.yml")), flow+":4: ")
}

func TestRead_ActionOfThisProject(t *testing.T) {
	const act = ".github/actions/check/action.yml"
	src := "on: push\njobs:\n  a:\n    steps:\n      - uses: ./.github/actions/check\n"
	p := read(flow, src, act, "runs:\n  using: composite\n  steps:\n    - run: go test ./...\n      shell: bash\n")
	unread(t, p)
	if j := job(t, p, "a"); !reflect.DeepEqual(j.Steps, []Step{{Line: 5, Uses: "./.github/actions/check"}, {Line: 5, Run: "go test ./..."}}) {
		t.Errorf("%+v", j.Steps)
	}
	unread(t, read(flow, src), flow+":5: ")
	unread(t, read(flow, src, act, "runs: {using: node20, main: x.js}"))
	// An action that uses itself ends.
	read(flow, src, act, "runs: {using: composite, steps: [{uses: ./.github/actions/check}, {uses: ./.github/actions/check}]}")
}

func TestRead_ForeignCodeWithSecrets(t *testing.T) {
	const head = "{uses: actions/checkout@v4, with: {ref: '${{ github.event.pull_request.head.sha }}'}}"
	for _, c := range []struct {
		name, on, steps string
		foreign         bool
	}{
		{"head and a command", "pull_request_target", head + ", {run: npm test}", true},
		{"head and an action of the project", "pull_request_target", head + ", {uses: ./act}", true},
		{"fetched by hand", "pull_request_target", "{run: 'gh pr checkout 5 && make'}", true},
		{"after a comment", "issue_comment", "{run: 'git fetch origin pull/5/head'}, {run: make}", true},
		{"nothing is run", "pull_request_target", head, false},
		{"command before", "pull_request_target", "{run: make}, " + head, false},
		{"own code", "pull_request_target", "{uses: actions/checkout@v4}, {run: make}", false},
		{"without rights", "pull_request", head + ", {run: npm test}", false},
	} {
		p := read(flow, "on: "+c.on+"\njobs:\n  a: {steps: ["+c.steps+"]}\n", "act/action.yml", "runs: {using: node20}")
		if got := job(t, p, "a").ForeignCode; got != c.foreign {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	// Which step holds a secret.
	j := job(t, read(flow, `on: push
jobs:
  a:
    steps:
      - run: make
      - {run: make, env: {K: '${{ secrets.DEPLOY }}'}}
      - {uses: a/b@v1, with: {k: '${{ secrets.DEPLOY }}'}}
      - {uses: a/b@v1, with: {k: '${{ secrets.GITHUB_TOKEN }}'}}
      - run: echo the secrets are here
`), "a")
	for i, want := range []bool{false, true, true, false, false} {
		if j.Steps[i].Secrets != want {
			t.Errorf("step %d: %v", i, !want)
		}
	}
	for _, src := range []string{
		"on: push\nenv: {K: '${{ secrets.DEPLOY }}'}\njobs: {a: {steps: [{run: make}]}}",
		"on: push\njobs: {a: {env: {K: '${{ secrets.DEPLOY }}'}, steps: [{run: make}]}}",
		"on: push\njobs: {a: {steps: [{run: make, env: {K: '${{ toJSON(secrets) }}'}}]}}",
	} {
		if !job(t, read(flow, src), "a").Steps[0].Secrets {
			t.Errorf("not seen: %s", src)
		}
	}
}

func TestRead_WriteAll(t *testing.T) {
	for _, c := range []struct {
		top, own string
		want     bool
	}{
		{"", "", false},
		{"permissions: write-all", "", true},
		{"permissions: write-all", "permissions: {contents: read}", false},
		{"permissions: read-all", "permissions: write-all", true},
		{"permissions: {contents: write}", "", false},
	} {
		p := read(flow, "on: push\n"+c.top+"\njobs:\n  a:\n    "+c.own+"\n    steps: [{run: make}]\n")
		if got := job(t, p, "a").WriteAll; got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
	p := read(flow, "on: push\npermissions: write-all\njobs: {c: {uses: ./.github/workflows/b.yml}}",
		".github/workflows/b.yml", "on: workflow_call\njobs: {b: {steps: [{run: make}]}}")
	if !job(t, p, "b").WriteAll {
		t.Error("the rights of the caller go to what it calls")
	}
}

func TestRead_StepsThatAreOff(t *testing.T) {
	p := read(flow, "on: push\njobs: {a: {steps: [{run: one, if: false}, {run: two, if: github.actor == 'x'}]}}")
	if got := runs(job(t, p, "a")); !reflect.DeepEqual(got, []string{"two"}) {
		t.Errorf("%q", got)
	}
}

func TestRead_ValuesAreNotKept(t *testing.T) {
	value := "zq" + "71kfw0pd"
	files := map[string][]byte{
		flow: []byte(`on: push
env: {API_KEY: ` + value + `}
jobs:
  a:
    env: {TOKEN: ` + value + `}
    steps:
      - {uses: a/b@v1, with: {password: ` + value + `}}
      - {run: make, env: {K: ` + value + `}}
      - run: |
          API_KEY=` + value + ` make build
          export API_KEY="` + value + ` x"
          tool --api-key ` + value + ` --password=` + value + ` go
          curl -H "Authorization: Bearer ` + value + `" -H 'X-Api-Key: ` + value + `' -u me:` + value + ` https://me:` + value + `@host/
          docker login -u me -p ` + value + ` host
          $env:API_KEY = '` + value + `'
          npm test
`),
		".gitlab-ci.yml":      []byte("variables: {API_KEY: " + value + "}\ng: {script: [make], variables: {K: " + value + "}}\nb: {script: ['K=" + value + " make']}\nbad: " + value),
		"azure-pipelines.yml": []byte("variables: {API_KEY: " + value + "}\nsteps: [{script: make, env: {K: " + value + "}}]"),
		".circleci/config.yml": []byte("version: 2.1\njobs: {c: {docker: [{image: x, auth: {password: " + value + "}}], environment: {K: " + value +
			"}, steps: [{run: {command: make, environment: {K: " + value + "}}}]}}\nworkflows: {w: {jobs: [c]}}"),
		"Jenkinsfile":                []byte("node { withEnv(['K=" + value + "']) { sh 'K=" + value + " make' } }"),
		".github/workflows/bad.yml":  []byte("on: push\nkey: " + value + "\n  : ["),
		".github/workflows/bad2.yml": []byte("API_KEY: *" + value),
	}
	p := Read(context.Background(), files)
	if len(p.Jobs) < 6 || len(p.Unread) < 2 {
		t.Fatalf("too little is read: %+v", p)
	}
	if text := fmt.Sprintf("%+v", p); strings.Contains(text, value) {
		t.Errorf("a value is kept: %s", text)
	}
	run := job(t, p, "a").Steps[2].Run
	for _, want := range []string{"API_KEY=… make build", "npm test", " go\n"} {
		if !strings.Contains(run, want) {
			t.Errorf("%q is not in %q", want, run)
		}
	}
}

func TestRead_CommandsStayAsTheyAre(t *testing.T) {
	for _, run := range []string{
		"go test -race -count=1 ./...", "go build -ldflags=-X=main.v=1 ./cmd/x", "OUT=$(go test ./...)",
		"npm ci && npm run build", "cmake -DCMAKE_BUILD_TYPE=Release ..", "docker run -p 80:80 x", `if [ "$X" = "y" ]; then make test; fi`,
	} {
		if got := hide(run); got != run {
			t.Errorf("%q became %q", run, got)
		}
	}
}

func TestRead_WhatIsNotReadIsSaid(t *testing.T) {
	for name, src := range map[string]string{
		"broken":      "on: [push\njobs: {",
		"empty":       "",
		"a list":      "- a\n- b",
		"no jobs":     "on: push",
		"no triggers": "jobs: {a: {steps: [{run: x}]}}",
		"other text":  "\x00\x01\x02",
		"too large":   "on: push\njobs: {a: {steps: [{run: x}]}}\n#" + strings.Repeat("x", mostBytes),
	} {
		for _, file := range []string{flow, ".gitlab-ci.yml", "azure-pipelines.yml", ".circleci/config.yml"} {
			if file != flow && strings.HasPrefix(name, "no ") {
				continue
			}
			if p := read(file, src); len(p.Unread) != 1 || !strings.HasPrefix(p.Unread[0], file) || len(p.Jobs) > 0 {
				t.Errorf("%s, %s: %+v", file, name, p)
			}
		}
	}
	// Other files are nobody's business, and a file beside a broken one is read.
	unread(t, read("config.yml", "[", ".github/dependabot.yml", "[", ".github/workflows/old/x.yml", "["))
	if p := read(flow, "[", ".github/workflows/z.yaml", "on: push\njobs: {a: {steps: [{run: x}]}}"); len(p.Jobs) != 1 || len(p.Unread) != 1 {
		t.Errorf("%+v", p)
	}
	if p := read(".github/workflows/a\nb.yml", "["); len(p.Unread) != 1 || strings.Contains(p.Unread[0], "\n") {
		t.Errorf("a line end in a name: %q", p.Unread)
	}
}

// Files made to take long, or all memory.
func TestRead_HostileFilesEnd(t *testing.T) {
	var many, bomb, needs, calls strings.Builder
	many.WriteString("on: push\nx: &s\n")
	for range 20000 {
		many.WriteString("  - run: make\n")
	}
	many.WriteString("jobs:\n")
	for i := range 20000 {
		fmt.Fprintf(&many, "  j%d: {steps: *s}\n", i)
	}
	bomb.WriteString("a0: &a0 {script: [x]}\n")
	for i := 1; i < 60; i++ {
		fmt.Fprintf(&bomb, "a%d: &a%d {script: [*a%d, *a%d, *a%d], extends: [a%d, a%d], <<: [*a%d, *a%d]}\n", i, i, i-1, i-1, i-1, i-1, i-1, i-1, i-1)
	}
	needs.WriteString("on: push\njobs:\n")
	for i := range 20000 {
		fmt.Fprintf(&needs, "  j%d: {needs: j%d, steps: [{run: x}]}\n", i, i+1)
	}
	calls.WriteString("on: push\nenv: &e {a: &t [\"" + strings.Repeat("secret ", 50000) + "\"]}\njobs:\n")
	for i := range 10000 {
		fmt.Fprintf(&calls, "  j%d: {steps: [{run: x, env: *t}]}\n", i)
	}
	big := `"` + strings.Repeat("K=v ", 100000) + `"`
	files := map[string][]byte{
		".github/workflows/many.yml":  []byte(many.String()),
		".github/workflows/needs.yml": []byte(needs.String()),
		".github/workflows/calls.yml": []byte(calls.String()),
		".github/workflows/deep.yml":  []byte("on: push\njobs: " + strings.Repeat("[", 500000)),
		".github/workflows/deep2.yml": []byte("on: push\njobs: {a: {if: '" + strings.Repeat("(", 400000) + "', steps: " + strings.Repeat("[", 5000) + strings.Repeat("]", 5000) + "}}"),
		".github/workflows/self.yml":  []byte("on: push\njobs: &j {a: *j, b: {<<: *j, steps: &s [*s]}, <<: *j}"),
		".github/workflows/text.yml":  []byte("on: push\nx: &t " + big + "\njobs: {a: {steps: [" + strings.Repeat("{run: *t},", 20000) + "]}}"),
		".gitlab-ci.yml":              []byte(bomb.String()),
		".circleci/config.yml":        []byte("commands: {a: {steps: [a, a, a]}}\njobs: {b: {steps: [a]}}\nworkflows: {w: {jobs: [b]}}"),
		"Jenkinsfile":                 []byte(strings.Repeat("sh '''", 100000)),
		"docker-compose.yml":          []byte(bomb.String()),
		"Dockerfile":                  []byte(strings.Repeat("RUN <<A <<B\n", 50000)),
	}
	start := time.Now()
	Read(context.Background(), files)
	Containers(context.Background(), files)
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("took %v", took)
	}
}

func TestRead_SameOrderEveryTime(t *testing.T) {
	files := map[string][]byte{}
	for i := range 20 {
		files[fmt.Sprintf(".github/workflows/%d.yml", i)] = []byte("on: push\njobs: {b: {uses: o/r/.github/workflows/x.yml@v1}, a: {steps: [{run: x}]}}")
		files[fmt.Sprintf("%d/Dockerfile", i)] = []byte("FROM x")
	}
	p, c := Read(context.Background(), files), Containers(context.Background(), files)
	if len(p.Jobs) != 40 || len(p.Unread) != 20 || len(c) != 20 {
		t.Fatalf("%d jobs, %d unread, %d containers", len(p.Jobs), len(p.Unread), len(c))
	}
	for range 10 {
		if !reflect.DeepEqual(Read(context.Background(), files), p) || !reflect.DeepEqual(Containers(context.Background(), files), c) {
			t.Fatal("another order")
		}
	}
	if q := Read(context.Background(), nil); len(q.Jobs)+len(q.Unread) != 0 || len(Containers(context.Background(), nil)) != 0 {
		t.Error("something out of nothing")
	}
}

func FuzzRead(f *testing.F) {
	for _, s := range []string{
		"on: push\njobs: {a: {if: \"github.ref == 'x' && !(a || b)\", runs-on: '${{ matrix.os }}', strategy: {matrix: {os: [a]}}, steps: [{uses: ./a}]}}",
		"include: [{local: b.yml}]\na: {extends: .b, rules: [{if: '$CI_COMMIT_TAG =~ /x/', when: never}], script: [!reference [.b, script]]}",
		"jobs: {a: {steps: [run: x]}}\nworkflows: {w: {jobs: [a: {requires: [a]}]}}",
		"stages: [{jobs: [{job: a, steps: [{script: x}, {template: t.yml}]}]}]",
		"pipeline { agent any; stages { stage('a') { steps { sh \"\"\"x\"\"\" } } } }",
		"FROM a AS b\nRUN <<X\nUSER y\nX\nUSER z \\\n\nFROM b",
		"services: {a: &a {privileged: true, volumes: [/var/run/docker.sock:/x]}, b: *a}",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		b := []byte(s)
		files := map[string][]byte{flow: b, "a/action.yml": b, ".gitlab-ci.yml": b, "b.yml": b, "azure-pipelines.yml": b, "t.yml": b,
			".circleci/config.yml": b, "Jenkinsfile": b, "Dockerfile": b, "compose.yml": b}
		Read(context.Background(), files)
		Containers(context.Background(), files)
	})
}
