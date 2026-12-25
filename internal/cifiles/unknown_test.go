package cifiles

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// says reports that a word stands in what was not read.
func says(p Pipeline, word string) bool { return strings.Contains(strings.Join(p.Unread, "\n"), word) }

func TestRead_EverySecretOfAnExpression(t *testing.T) {
	for value, want := range map[string]bool{
		"${{ secrets.DEPLOY || secrets.GITHUB_TOKEN }}":         true,
		"${{ secrets.GITHUB_TOKEN || secrets.DEPLOY }}":         true,
		"${{ secrets['DEPLOY'] }}":                              true,
		"${{ toJSON(secrets) }}":                                true,
		"${{ secrets[format('A_{0}', matrix.x)] }}":             true,
		"${{ github.token }} ${{ secrets.A }}":                  true,
		"${{ secrets.GITHUB_TOKEN }}":                           false,
		"${{ secrets['GITHUB_TOKEN'] || secrets.github_token}}": false,
		"${{ steps.secrets.outputs.x }}":                        false,
		"the secrets.DEPLOY of nobody":                          false,
	} {
		p := read(flow, "on: push\njobs:\n  a:\n    steps:\n      - run: x\n        env: {T: \""+value+"\"}\n")
		if got := job(t, p, "a").Steps[0].Secrets; got != want {
			t.Errorf("%s: %v", value, got)
		}
	}
}

func TestRead_ForeignCodeIsFoundOrSaid(t *testing.T) {
	const checkout = "{uses: actions/checkout@v4, with: {ref: '%s'}}"
	head := fmt.Sprintf(checkout, "${{ github.event.pull_request.head.sha }}")
	for _, c := range []struct {
		name, on, more, steps string
		foreign               bool
		said                  string
	}{
		{"the merged commit", "pull_request_target", "", fmt.Sprintf(checkout, "${{ github.event.pull_request.merge_commit_sha }}") + ", {run: make}", true, ""},
		{"named in the job", "pull_request_target", "env: {HEAD: '${{ github.head_ref }}'}", fmt.Sprintf(checkout, "${{ env.HEAD }}") + ", {run: make}", true, ""},
		{"named nowhere", "pull_request_target", "", fmt.Sprintf(checkout, "${{ env.HEAD }}") + ", {run: make}", false, "whose"},
		{"of a step before", "issue_comment", "", fmt.Sprintf(checkout, "${{ steps.pr.outputs.sha }}") + ", {run: make}", false, "whose"},
		{"of a step before, and nothing runs it", "issue_comment", "", fmt.Sprintf(checkout, "${{ steps.pr.outputs.sha }}"), false, ""},
		{"of a step before, for who may do it anyway", "push", "", fmt.Sprintf(checkout, "${{ steps.pr.outputs.sha }}") + ", {run: make}", false, ""},
		{"of the project", "pull_request_target", "", fmt.Sprintf(checkout, "${{ github.event.pull_request.base.sha || github.sha }}") + ", {run: make}", false, ""},
		{"a name", "pull_request_target", "", fmt.Sprintf(checkout, "main") + ", {run: make}", false, ""},
		{"a builder of others", "pull_request_target", "", head + ", {uses: docker/build-push-action@v6}", true, ""},
		{"a check of others that builds", "pull_request_target", "", head + ", {uses: golangci/golangci-lint-action@v6}", true, ""},
		{"an action of others", "pull_request_target", "", head + ", {uses: some/thing@v1}", false, "some/thing"},
		{"an image of others", "pull_request_target", "", head + ", {uses: 'docker://x'}", false, "docker://x"},
		{"an action that runs nothing", "pull_request_target", "", head + ", {uses: actions/setup-go@v5}, {uses: actions/upload-artifact@v4}", false, ""},
		{"another checkout", "pull_request_target", "", "{uses: o/my-checkout@v1, with: {ref: '${{ github.head_ref }}'}}, {run: make}", true, ""},
		{"git and a variable", "issue_comment", "", "{run: \"git fetch origin $REF\\ngit checkout FETCH_HEAD\\nmake\", env: {REF: '${{ steps.x.outputs.ref }}'}}", false, "whose"},
		{"git and a variable that tells", "pull_request_target", "", "{run: \"git fetch origin $REF\\nmake\", env: {REF: '${{ github.event.pull_request.head.ref }}'}}", true, ""},
		{"git and a variable of the shell", "pull_request_target", "", "{run: \"git fetch origin $GITHUB_HEAD_REF && make\"}", true, ""},
		{"git of the project", "pull_request_target", "", "{run: \"git checkout main && git switch -c $NEW && git push https://x:$TOKEN@h/r\", env: {TOKEN: '${{ secrets.A }}'}}", false, ""},
		{"a patch", "issue_comment", "", "{run: \"gh pr diff 1 | git apply\\nmake\"}", true, ""},
		{"files of another run", "workflow_run", "", "{uses: actions/download-artifact@v4}, {run: ./x}", false, "another run"},
		{"only when labelled", "{pull_request_target: {types: [labeled]}}", "if: github.event_name == 'pull_request_target'", head + ", {run: make}", true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := read(flow, "on: "+c.on+"\njobs:\n  a:\n    runs-on: ubuntu-latest\n    "+c.more+"\n    steps: ["+c.steps+"]\n")
			if got := job(t, p, "a").ForeignCode; got != c.foreign {
				t.Errorf("%v", got)
			}
			var said []string
			for _, u := range p.Unread {
				if !strings.Contains(u, "after another workflow") {
					said = append(said, u)
				}
			}
			if (len(said) > 0) != (c.said != "") || !says(p, c.said) {
				t.Errorf("unread: %q", p.Unread)
			}
		})
	}
	// What is handed to an action of the project is followed.
	p := read(flow, "on: pull_request_target\njobs: {a: {steps: [{uses: ./get, with: {ref: '${{ github.head_ref }}'}}, {run: make}]}}",
		"get/action.yml", "runs: {using: composite, steps: ["+fmt.Sprintf(checkout, "${{ inputs.ref }}")+"]}")
	if !job(t, p, "a").ForeignCode {
		t.Errorf("through an action: %+v", p)
	}
}

func TestRead_StartedByAnotherWorkflowIsSaid(t *testing.T) {
	const jobs = "\njobs: {a: {steps: [{run: x}]}}"
	if p := read(flow, "on: {workflow_run: {workflows: [CI]}}"+jobs); !says(p, flow+":1: it starts after another workflow") || job(t, p, "a").Auto {
		t.Errorf("%+v", p)
	}
	if p := read(flow, "on: {push: , workflow_run: {workflows: [CI]}}"+jobs); len(p.Unread) != 0 || !job(t, p, "a").Auto {
		t.Errorf("%+v", p)
	}
}

func TestGitLab_References(t *testing.T) {
	const m = ".m:\n  script: [make]\n  rules: [{when: manual}]\n.n: {rules: [{if: '$CI_COMMIT_BRANCH'}]}\na:\n"
	for _, c := range []struct {
		job, said string
		auto      bool
	}{
		{"  script: [x]\n  rules: [!reference [.m, rules]]\n", "", false},
		{"  script: [x]\n  rules: !reference [.m, rules]\n", "", false},
		{"  script: [x]\n  rules: [!reference [.n, rules], !reference [.m, rules]]\n", "", true},
		{"  script: [x]\n  rules: [!reference [.gone, rules]]\n", "not here", true},
		{"  script: !reference [.m, script]\n", "", true},
		{"  script: !reference [.gone, script]\n", "not here", false},
		{"  script: [x]\n  only: {changes: [a]}\n", "", true},
		{"  stage: test\n", "no commands", false},
	} {
		p := read(".gitlab-ci.yml", m+c.job)
		auto := false
		for _, j := range p.Jobs {
			auto = auto || j.Name == "a" && j.Auto
		}
		if auto != c.auto || (len(p.Unread) > 0) != (c.said != "") || !says(p, c.said) {
			t.Errorf("%s: %+v", c.job, p)
		}
	}
	if p := read(".gitlab-ci.yml", m+"  script: !reference [.m, script]\n"); len(p.Jobs) != 1 || len(p.Jobs[0].Steps) != 1 || p.Jobs[0].Steps[0].Run != "make" {
		t.Errorf("%+v", p)
	}
	if p := read(".gitlab-ci.yml", "include: [{local: b.yml, rules: [{if: $X}]}]\na: {script: [x]}\n", "b.yml", "b: {script: [y]}"); !says(p, "a condition") || len(p.Jobs) != 2 {
		t.Errorf("%+v", p)
	}
}

func TestRead_OtherFilesSayWhatTheyLeaveOpen(t *testing.T) {
	deep := []string{"azure-pipelines.yml", "steps: [{template: t0.yml}]"}
	for i := range 20 {
		deep = append(deep, fmt.Sprintf("t%d.yml", i), fmt.Sprintf("steps: [{template: t%d.yml}]", i+1))
	}
	if p := read(deep...); !says(p, "templates") {
		t.Errorf("%+v", p)
	}
	if p := read(".circleci/config.yml", "jobs: {a: {steps: [checkout, run: x, mystery]}}\nworkflows: {w: {jobs: [a]}}"); len(p.Unread) != 1 || !says(p, "mystery") {
		t.Errorf("%+v", p)
	}
}

func TestContainers_BlanksAndUnknownWords(t *testing.T) {
	for src, want := range map[string][]Stage{
		"FROM a\nUSER\tapp\n":                              {{Line: 1, User: "app", Last: true}},
		"FROM a AS b\nUSER x\nFROM\tc\n":                   {{Line: 1, Name: "b", User: "x"}, {Line: 3, Last: true}},
		"FROM\ta":                                          {{Line: 1, Last: true}},
		"FROM\t a \tAS\tb\nUSER \t app":                    {{Line: 1, Name: "b", User: "app", Last: true}},
		"FROM a\nRUN\t<<X\nUSER b\nX\n":                    {{Line: 1, Last: true}},
		"FROM a\nRUN cat <<<\"x\"\nUSER b":                 {{Line: 1, User: "b", Last: true}},
		"FROM a AS b\nUSER x\nFROM c AS B\nUSER y\nFROM b": {{Line: 1, Name: "b", User: "x"}, {Line: 3, Name: "B", User: "y"}, {Line: 5, User: "y", Last: true}},
	} {
		if got := contain(t, "Dockerfile", src); !reflect.DeepEqual(got.Stages, want) || got.Unread != "" {
			t.Errorf("%q: %+v", src, got)
		}
	}
	if got := contain(t, "Dockerfile", "FROM a\n{{ if .X }}\nUSER b\n"); !strings.Contains(got.Unread, "line 2") || len(got.Stages) != 1 {
		t.Errorf("%+v", got)
	}
}

func TestContainers_ComposeIsFoundOrSaid(t *testing.T) {
	for _, c := range []struct {
		src        string
		privileged []int
		socket     []int
		said       string
	}{
		{"include: [a.yml]\nservices: {a: {image: x}}", nil, nil, "line 1: it includes"},
		{"include: [a.yml]", nil, nil, "includes"},
		{"services:\n  a:\n    extends: {file: base.yml, service: b}", nil, nil, "line 3: it extends"},
		{"services:\n  a:\n    extends: {service: b}\n  b: {privileged: true}", []int{4}, nil, ""},
		{"services:\n  a:\n    extends: gone", nil, nil, "line 3"},
		{"services:\n  a:\n    privileged: ${P:-true}", []int{3}, nil, ""},
		{"services:\n  a:\n    privileged: ${P:-false}", nil, nil, "line 3"},
		{"services:\n  a:\n    privileged: ${P}", nil, nil, "line 3"},
		{"services:\n  a:\n    privileged: True", []int{3}, nil, ""},
		{"services:\n  a:\n    privileged: \"yes\"", []int{3}, nil, ""},
		{"services:\n  a:\n    privileged: No", nil, nil, ""},
		{"services:\n  a:\n    privileged: [x]", nil, nil, "line 3"},
		{"services:\n  a:\n    build: {context: ., privileged: true}", []int{3}, nil, ""},
		{"services:\n  a:\n    volumes: ['${S:-/var/run/docker.sock}:/x']", nil, []int{3}, ""},
		{"services:\n  a:\n    volumes: ['${S}:/var/run/docker.sock']", nil, []int{3}, ""},
		{"services:\n  a:\n    volumes: ['/var/run/:/var/run:ro']", nil, []int{3}, ""},
		{"services:\n  a:\n    volumes: ['/:/host', data:/data, './run:/run']", nil, []int{3}, ""},
		{"services:\n  a:\n    use_api_socket: true", nil, []int{3}, ""},
	} {
		got := contain(t, "compose.yml", c.src)
		if !reflect.DeepEqual(got.Privileged, c.privileged) || !reflect.DeepEqual(got.HostSocket, c.socket) ||
			(got.Unread != "") != (c.said != "") || !strings.Contains(got.Unread, c.said) {
			t.Errorf("%q: %+v", c.src, got)
		}
	}
}

func TestHide_Forms(t *testing.T) {
	for _, s := range []string{
		"kubectl create secret generic a --from-literal=password=HUSH", "kubectl create secret generic a --from-literal=x=HUSH",
		"TOKEN='$HUSH' make", `DB_PASS="$PRE HUSH" make`, `DB_PASS="HUSH"$PRE make`, `X="a\"HUSH" make`,
		"echo //reg.test/:_authToken=HUSH > .npmrc", "npm config set //reg.test/:_authToken HUSH",
		"aws configure set aws_secret_access_key HUSH", "mysql -u root -pHUSH db", "mysqldump -pHUSH", "sshpass -p HUSH ssh h", "sshpass -pHUSH ssh h",
		"sqlcmd -S h -P HUSH", "echo HUSH | docker login --password-stdin", "echo -n 'HUSH' | docker login -u a --password-stdin h",
		"printf '%s' HUSH | gh auth login --with-token", "docker login --password-stdin <<< HUSH", "docker login --password-stdin <<EOF\nHUSH\nEOF",
		`curl -H "Authorization: token HUSH" h`, "curl -u me:HUSH h", "curl -ume:HUSH h", "redis-cli -a HUSH ping", "openssl rsa -passin pass:HUSH",
		"keytool -storepass HUSH", "setx API_KEY HUSH", "docker build --build-arg KEY=HUSH .", "docker run --env=KEY=HUSH a",
		`$secret = "HUSH"`, "ConvertTo-SecureString 'HUSH' -AsPlainText", "zip -P HUSH a.zip b", "7z a -pHUSH a.7z b",
	} {
		if got := hide(s); strings.Contains(got, "HUSH") {
			t.Errorf("%q: %q", s, got)
		}
	}
	for _, s := range []string{
		"go test -run TestX ./...", `docker login -u "$USER" -p "$PASS"`, `TOKEN="$TOKEN" make test`, "TOKEN=${{ secrets.T }} make", `echo "$T" | docker login --password-stdin`,
		"mkdir -p build && cp -p a b", "echo done | tee log", "npm set-script test x", "mysql -u root -p$PASS db",
	} {
		if got := hide(s); got != s {
			t.Errorf("%q became %q", s, got)
		}
	}
}

// hostile are files that make a careless reader go through one part once for
// every other; n is how large.
var hostile = map[string]func(n int) map[string]string{
	"stages with one name": func(n int) map[string]string {
		return map[string]string{"Dockerfile": strings.Repeat("FROM a as b\n", 4*n)}
	},
	"stages with a name each": func(n int) map[string]string {
		var b strings.Builder
		for i := range 4 * n {
			fmt.Fprintf(&b, "FROM s%d as s%d\n", i-1, i)
		}
		return map[string]string{"Dockerfile": b.String()}
	},
	"a matrix for every job": func(n int) map[string]string {
		var b strings.Builder
		b.WriteString("x: &m\n")
		for i := range n {
			fmt.Fprintf(&b, "  k%d: {v: ubuntu}\n", i)
		}
		b.WriteString("jobs:\n")
		for range n {
			b.WriteString("- {job: a, strategy: {matrix: *m}, pool: {vmImage: $(v)}, steps: [{script: x}]}\n")
		}
		return map[string]string{"azure-pipelines.yml": b.String()}
	},
	"files that are included": func(n int) map[string]string {
		files := map[string]string{}
		var b strings.Builder
		b.WriteString("include:\n")
		for i := range n / 4 {
			fmt.Fprintf(&b, "- {local: f%d.yml}\n", i)
			files[fmt.Sprintf("f%d.yml", i)] = ".base: {tags: [x]}\n"
		}
		for i := range n {
			fmt.Fprintf(&b, "j%d: {script: [x], extends: .base}\n", i)
		}
		files[".gitlab-ci.yml"] = b.String()
		return files
	},
	"jobs that extend each other": func(n int) map[string]string {
		var b strings.Builder
		b.WriteString("j0: {script: [x]}\n")
		for i := range n {
			fmt.Fprintf(&b, "j%d: {extends: j%d}\n", i+1, i)
		}
		return map[string]string{".gitlab-ci.yml": b.String()}
	},
	"rules of the whole for every job": func(n int) map[string]string {
		var b strings.Builder
		b.WriteString("workflow:\n  rules:\n")
		for range n {
			b.WriteString("  - {changes: [a], when: never}\n")
		}
		for i := range n {
			fmt.Fprintf(&b, "j%d: {script: [x]}\n", i)
		}
		return map[string]string{".gitlab-ci.yml": b.String()}
	},
	"events for every job": func(n int) map[string]string {
		var b strings.Builder
		b.WriteString("on:\n")
		for i := range n {
			fmt.Fprintf(&b, "- e%d\n", i)
		}
		b.WriteString("jobs:\n")
		for i := range n {
			fmt.Fprintf(&b, "  j%d: {steps: [{run: x}]}\n", i)
		}
		return map[string]string{flow: b.String()}
	},
	"what a matrix leaves out for every label": func(n int) map[string]string {
		var b strings.Builder
		b.WriteString("on: push\njobs:\n  a:\n    strategy:\n      matrix:\n        exclude:\n")
		for range n {
			b.WriteString("        - {os: a}\n")
		}
		b.WriteString("    runs-on:\n")
		for range n {
			b.WriteString("    - ${{ matrix.os }}\n")
		}
		b.WriteString("    steps: [{run: x}]\n")
		return map[string]string{flow: b.String()}
	},
	"a long condition for every job": func(n int) map[string]string {
		var b strings.Builder
		b.WriteString("on: push\nx: &c \"" + strings.Repeat("always ", n*4) + "\"\njobs:\n")
		for i := range n {
			fmt.Fprintf(&b, "  j%d: {if: *c, uses: *c, runs-on: *c, steps: [{uses: *c, run: *c}]}\n", i)
		}
		return map[string]string{flow: b.String()}
	},
	"many small files that name one list": func(n int) map[string]string {
		files := map[string]string{}
		one := "on: push\nx: &s [" + strings.Repeat("{run: x},", 200) + "]\njobs:\n"
		for i := range 200 {
			one += fmt.Sprintf("  j%d: {steps: *s}\n", i)
		}
		for i := range n / 10 {
			files[fmt.Sprintf(".github/workflows/w%d.yml", i)] = one
		}
		return files
	},
}

// TestRead_WorkGrowsWithTheFiles counts what is looked at, not the time: it is
// never much more than there is, or the files are said not to be read whole.
func TestRead_WorkGrowsWithTheFiles(t *testing.T) {
	for name, shape := range hostile {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			files, size := map[string][]byte{}, 0
			for file, src := range shape(4000) {
				files[file] = []byte(src)
				size += len(src)
			}
			r := newReader(t.Context(), files)
			r.pipeline()
			s := newReader(t.Context(), files)
			all := s.containers()
			worked := r.worked + s.worked
			if worked == 0 || worked > 20*size && worked > 2*mostWorkAll {
				t.Errorf("%d for %d bytes", worked, size)
			}
			if worked > 4*size && len(r.out.Unread) == 0 {
				t.Errorf("%d for %d bytes, and nothing is said: %d containers", worked, size, len(all))
			}
			if took := time.Since(start); took > 15*time.Second {
				t.Errorf("took %v", took)
			}
		})
	}
}

func TestRead_StopsWhenAsked(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	files := map[string][]byte{flow: []byte("on: push\njobs: {a: {steps: [{run: x}]}}"), ".gitlab-ci.yml": []byte("a: {script: [x]}"),
		"Jenkinsfile": []byte("sh 'x'"), "Dockerfile": []byte("FROM a"), "compose.yml": []byte("services: {a: {image: x}}")}
	p := Read(ctx, files)
	if len(p.Jobs) != 0 || len(p.Unread) != 3 || !says(p, flow+": it was stopped") {
		t.Errorf("%+v", p)
	}
	for _, c := range Containers(ctx, files) {
		if !strings.Contains(c.Unread, "stopped") {
			t.Errorf("%+v", c)
		}
	}
}

func TestContainers_ManyReasonsAreCut(t *testing.T) {
	got := contain(t, "Dockerfile", "FROM a\n"+strings.Repeat("what\n", 50000))
	if len(got.Unread) > 2000 || !strings.HasSuffix(got.Unread, "and more of that kind") {
		t.Errorf("%d: %.200q", len(got.Unread), got.Unread)
	}
}
