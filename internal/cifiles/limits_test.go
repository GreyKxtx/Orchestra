package cifiles

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// jobOf reads one job with these steps, started by on.
func jobOf(t *testing.T, on, steps string) (Job, Pipeline) {
	t.Helper()
	p := read(flow, "on: "+on+"\njobs:\n  a:\n    steps:\n"+steps)
	return job(t, p, "a"), p
}

func TestRead_OnlyAFewActionsRunNothing(t *testing.T) {
	const (
		head    = "    - {uses: actions/checkout@v4, with: {ref: '${{ github.event.pull_request.head.sha }}'}}\n"
		some    = "    - {uses: actions/checkout@v4, with: {ref: '${{ steps.pr.outputs.sha }}'}}\n"
		script  = "    - {uses: actions/github-script@v7, with: {script: \"%s\"}}\n"
		builder = "    - {uses: docker/build-push-action@v6, with: {%s}}\n"
	)
	for _, c := range []struct {
		name, on, steps string
		foreign         bool
		said            string
	}{
		{"a script that loads a file", "pull_request_target", head + fmt.Sprintf(script, "require('./ci/x.js')()"), true, ""},
		{"and by a path that is counted", "pull_request_target", head + fmt.Sprintf(script, "require(process.env.GITHUB_WORKSPACE + '/x')"), true, ""},
		{"a script that starts a program", "pull_request_target", head + fmt.Sprintf(script, "await exec.exec('make')"), true, ""},
		{"a script that writes a note", "pull_request_target", head + fmt.Sprintf(script, "await github.rest.issues.createComment({})"), false, "actions/github-script"},
		{"after code nobody knows", "pull_request_target", some + fmt.Sprintf(script, "require('./ci/x.js')"), false, "whose"},
		{"a script that fetches", "pull_request_target", fmt.Sprintf(script, "await exec.exec('git fetch origin pull/1/head')") + "    - run: make\n", true, ""},
		{"a script that fetches by a list", "issue_comment", fmt.Sprintf(script, "exec.exec('git', ['fetch', 'origin', 'pull/1/head'])") + "    - run: make\n", true, ""},
		{"alone", "pull_request_target", fmt.Sprintf(script, "x()"), false, ""},
		{"a script that looks for a word", "pull_request_target", head + fmt.Sprintf(script, "const m = /x/.exec(body); re.exec(m)"), false, "actions/github-script"},
		{"a script that fetches and no more", "pull_request_target", fmt.Sprintf(script, "await exec.exec('git fetch origin pull/1/head')"), false, ""},
		{"by a list", "pull_request_target", fmt.Sprintf(script, "await exec.exec('git', ['fetch', 'origin', 'pull/1/head'])"), false, ""},
		{"a script that fetches and builds", "pull_request_target", fmt.Sprintf(script, "await exec.exec('git fetch origin pull/1/head'); await exec.exec('make')"), true, ""},
		{"with the program of the system", "pull_request_target", head + fmt.Sprintf(script, "require('child_process').execSync('make')"), true, ""},
		{"and by its name", "pull_request_target", head + fmt.Sprintf(script, "const { execSync } = cp; execSync('make')"), true, ""},
		{"an action of GitHub that is not on the list", "pull_request_target", head + "    - uses: actions/labeler@v5\n", false, "actions/labeler"},
		{"the same alone", "pull_request_target", "    - uses: actions/labeler@v5\n", false, ""},
		{"and after a comment", "issue_comment", "    - uses: actions/labeler@v5\n    - run: make\n", false, ""},
		{"a builder alone", "pull_request_target", "    - uses: docker/build-push-action@v6\n", false, ""},
		{"a builder of its own code", "pull_request_target", "    - uses: actions/checkout@v4\n    - uses: golangci/golangci-lint-action@v6\n", false, ""},
		{"one that is told the code", "pull_request_target", "    - {uses: some/get@v1, with: {sha: '${{ github.event.pull_request.head.sha }}'}}\n    - run: make\n", false, "some/get"},
		{"one that is told the number", "pull_request_target", "    - {uses: some/get@v1, with: {n: '${{ github.event.pull_request.number }}'}}\n    - run: make\n", false, ""},
		{"a checkout of others, of a name nobody knows", "pull_request_target", "    - {uses: some/checkout@v1, with: {ref: '${{ steps.x.outputs.y }}'}}\n    - run: make\n", false, "whose"},
		{"and nothing runs after it", "pull_request_target", "    - {uses: some/checkout@v1, with: {ref: '${{ steps.x.outputs.y }}'}}\n", false, ""},
		{"one of others alone", "pull_request_target", "    - uses: some/thing@v1\n", false, ""},
		{"a checkout of others", "pull_request_target", "    - uses: some/checkout@v1\n", false, ""},
		{"a name for what is built", "pull_request_target", fmt.Sprintf(builder, "context: ., tags: 'x:${{ github.event.pull_request.head.sha }}', labels: 'a=${{ github.event.pull_request.head.sha }}'"), false, ""},
		{"a builder that is given the code", "pull_request_target", fmt.Sprintf(builder, "context: 'https://h/a/b.git#${{ github.event.pull_request.head.sha }}'"), true, ""},
		{"and one that has it as its source", "pull_request_target", strings.Replace(fmt.Sprintf(builder, "source: 'https://h/a/b.git#${{ github.event.pull_request.head.sha }}'"), "build-push", "bake", 1), true, ""},
		{"a builder whose arguments name it", "pull_request_target", fmt.Sprintf(builder, "build-args: 'x=${{ github.event.pull_request.head.sha }}'"), false, "docker/build-push-action"},
		{"after a builder nothing else has it", "pull_request", fmt.Sprintf(builder, "context: 'https://h/a/b.git#${{ github.event.pull_request.head.sha }}'") + "    - run: make\n", false, ""},
		{"words of a message", "pull_request_target", "    - uses: some/chat@v1\n      with: {Message: 'a ${{ github.event.pull_request.head.sha }}', title: '${{ github.event.pull_request.head.sha }}', body: '${{ github.head_ref }}', description: '${{ github.event.pull_request.head.sha }}', name: '${{ github.event.pull_request.head.sha }}', tag: '${{ github.event.pull_request.head.sha }}', label: '${{ github.event.pull_request.head.sha }}'}\n", false, ""},
		{"and the code beside them", "pull_request_target", "    - {uses: some/chat@v1, with: {title: '${{ github.event.pull_request.head.sha }}', ref: '${{ github.event.pull_request.head.sha }}'}}\n", false, "some/chat"},
		{"with no rights to lose", "pull_request", head + "    - uses: some/thing@v1\n", false, ""},
		{"those that run nothing", "pull_request_target", head + "    - uses: actions/setup-node@v4\n    - uses: actions/cache@v4\n    - uses: actions/cache/restore@v4\n" +
			"    - uses: actions/cache/save@v4\n    - uses: actions/upload-artifact@v4\n    - uses: Actions/Checkout@v4\n", false, ""},
		{"a name that only begins like them", "pull_request_target", head + "    - uses: actions/cache-buster@v4\n", false, "cache-buster"},
	} {
		j, p := jobOf(t, c.on, c.steps)
		if j.ForeignCode != c.foreign || (len(p.Unread) > 0) != (c.said != "") || !says(p, c.said) {
			t.Errorf("%s: %v, %q", c.name, j.ForeignCode, p.Unread)
		}
	}
}

func TestRead_PatchesAndContinuedLines(t *testing.T) {
	for _, c := range []struct {
		run, env string
		foreign  bool
		said     string
	}{
		{`curl -L ${{ github.event.pull_request.diff_url }} | git apply && make`, "", true, ""},
		{`curl -L ${{ github.event.pull_request.patch_url }} | patch -p1 && make`, "", true, ""},
		{`curl -L $URL | git am && make`, "URL: '${{ github.event.pull_request.patch_url }}'", true, ""},
		{`curl -L $URL | git apply && make`, "", false, "whose"},
		{`curl -L https://codeload.test/a/tar.gz/archive/${{ github.event.pull_request.head.sha }} | tar xz && make`, "", true, ""},
		{"git \\\n  fetch origin pull/1/head\nmake", "", true, ""},
		{"git fetch origin \\\r\n  pull/1/head\r\nmake", "", true, ""},
		{"git apply fix.patch && make", "", false, ""},
		{"curl -d '${{ github.event.pull_request.head.sha }}' https://h/status && make", "", false, ""},
		{"npm version patch && make", "", false, ""},
	} {
		run := "    - env: {" + c.env + "}\n      run: |\n        " + strings.ReplaceAll(c.run, "\n", "\n        ") + "\n"
		j, p := jobOf(t, "pull_request_target", run)
		if j.ForeignCode != c.foreign || (len(p.Unread) > 0) != (c.said != "") || !says(p, c.said) {
			t.Errorf("%q: %v, %q", c.run, j.ForeignCode, p.Unread)
		}
	}
}

// One command costs what it is long, whatever is named in it.
func TestRead_VariablesOfOneCommand(t *testing.T) {
	var names, many strings.Builder
	for i := range 6000 {
		fmt.Fprintf(&names, "$a%d ", i)
		fmt.Fprintf(&many, "git fetch $a%d; ", i)
	}
	long := strings.Repeat("x", 50_000)
	for name, src := range map[string]string{
		"one variable":        "    - run: git fetch " + strings.Repeat("$a ", 17_000) + "\n",
		"many variables":      "    - run: git fetch " + names.String() + "\n",
		"many commands":       "    - run: " + many.String() + "\n",
		"a long value":        "    - env: {a: '" + long + "'}\n      run: git fetch " + strings.Repeat("$a ", 17_000) + "\n",
		"a long value filled": "    - env: {a: '" + long + "'}\n      run: git fetch " + strings.Repeat("${{ env.a }} ", 4_000) + "\n",
		"in a script":         "    - {uses: actions/github-script@v7, with: {script: '" + strings.Repeat("git fetch $a $a; ", 3_000) + "'}}\n",
	} {
		src := "on: pull_request_target\njobs:\n  a:\n    steps:\n" + src + "    - run: make\n"
		start := time.Now()
		p := Read(t.Context(), map[string][]byte{flow: []byte(src)})
		if took := time.Since(start); took > time.Second {
			t.Errorf("%s: %d KB took %v", name, len(src)>>10, took)
		}
		// The long values are known, and name nothing foreign.
		if len(p.Unread) == 0 && !strings.HasPrefix(name, "a long value") {
			t.Errorf("%s: nothing is said", name)
		}
	}
}

func TestContainers_SourcesFromOutside(t *testing.T) {
	for volume, want := range map[string]string{ // "socket", "said" or nothing
		"${S}:/x": "said", "$S:/x": "said", "${S:-/var/run}:/x": "socket", "${S:-/}:/x": "socket", "${S-/run/}:/x:ro": "socket",
		"${A:-${B:-/var/run}}:/x": "socket", "${S:-./data}:/x": "said", "${S:?must be set}:/x": "said", "${V}": "said",
		"${S:-/var}/run:/x": "socket", "/var/${S}:/x": "said", "/${S}:/x": "said", "${S:-/var/run/docker.sock}:/x": "socket",
		"${HOME}/.aws:/x": "", "./data/${S}:/x": "", "data:/x": "", "data:/x/${S}": "", "${PWD}:/x": "", "$PWD:/x": "", "${HOME}:/x": "", "$HOME/x:/x": "", "$PWDS:/x": "said", "/srv/$S:/x": "", "$$S:/x": "",
	} {
		for form, src := range map[string]string{
			"short": "services:\n  a:\n    volumes:\n    - '" + volume + "'\n",
			"long":  "services:\n  a:\n    volumes:\n    - {type: bind, target: /x, source: '" + strings.TrimSuffix(strings.TrimSuffix(volume, ":ro"), ":/x") + "'}\n",
		} {
			got := contain(t, "compose.yml", src)
			is := ""
			if len(got.HostSocket) > 0 {
				is = "socket"
			} else if strings.Contains(got.Unread, "line 4: ") {
				is = "said"
			}
			if is != want && !(form == "long" && volume == "data:/x/${S}") {
				t.Errorf("%s, %s: %q, want %q: %+v", volume, form, is, want, got)
			}
		}
	}
}

func TestHide_NeverCrossesALine(t *testing.T) {
	for _, s := range []string{
		"docker login reg -u me --password-stdin\nmake build", "gh auth login --with-token\nnpm test", "set -e\n./token-tests\nmake test",
		"docker login reg --password-stdin -u me", "./get-token\nmake", "x --token\r\nmake build", "npm config set token\nmake", "setx A\nmake",
		"docker login -p\nmake build", "mysql -p\nmake", "redis-cli -a\nmake", "sshpass -p\nmake",
		"echo basic\nmake", "echo token:\nmake", "echo authorization:\nmake", "curl -u\nme:make", "cat <<<\nmake", "secret=\nmake", "$token =\nmake",
		"ConvertTo-SecureString\nmake",
	} {
		if got := hide(s); got != s {
			t.Errorf("%q became %q", s, got)
		}
	}
	for _, s := range []string{"x --token \\\n  HUSH\nmake", "docker login --password-stdin --token HUSH", "gh auth login --with-token --password HUSH", "docker login -p \\\n HUSH"} {
		if got := hide(s); strings.Contains(got, "HUSH") {
			t.Errorf("%q: %q", s, got)
		}
	}
}

// Where the work ends in the middle, it ends at the same place every time.
func TestRead_SameWhenTheWorkEnds(t *testing.T) {
	for long := range 6 {
		var b strings.Builder
		b.WriteString("on: [push, pull_request, pull_request_target, merge_group, workflow_run, issue_comment]\nx: &c \"" +
			strings.Repeat("github.event_name == 'push' || ", 115+long) + "\"\njobs:\n")
		for i := range 200 {
			fmt.Fprintf(&b, "  j%d: {if: *c, steps: [{run: x}]}\n", i)
		}
		files := map[string][]byte{flow: []byte(b.String())}
		first := Read(t.Context(), files)
		if !says(first, "too much") {
			t.Fatalf("%q", first.Unread)
		}
		for range 8 {
			if again := Read(t.Context(), files); !reflect.DeepEqual(first, again) {
				t.Fatalf("%d jobs, then %d", len(first.Jobs), len(again.Jobs))
			}
		}
	}
}

func TestRead_KeysThatStandTwiceAreSaid(t *testing.T) {
	p := read(flow, "on: push\non: workflow_dispatch\njobs: {a: {steps: [{run: x}]}}\n")
	if !says(p, flow+":2: ") || !says(p, "twice") {
		t.Errorf("%q", p.Unread)
	}
	if p := read(flow, "on: push\nx: &x {a: 1}\ny: {<<: *x, a: 2}\njobs: {a: {steps: [{run: x}]}, b: {steps: [{run: x}]}}\n"); len(p.Unread) != 0 {
		t.Errorf("%q", p.Unread)
	}
	c := contain(t, "compose.yml", "services:\n  a:\n    privileged: true\n    privileged: false\n")
	if !strings.Contains(c.Unread, "line 4: ") {
		t.Errorf("%+v", c)
	}
	if p := read(".gitlab-ci.yml", "a: {script: [x]}\na: {script: [y]}\n"); !says(p, "twice") {
		t.Errorf("%q", p.Unread)
	}
	many := read(flow, "on: push\n"+strings.Repeat("on: push\n", 50_000)+"jobs: {a: {steps: [{run: x}]}}\n")
	if n := len(many.Unread); n == 0 || n > 100 {
		t.Errorf("%d lines", n)
	}
}

func TestRead_WorkThatEndsInTheHeadIsSaid(t *testing.T) {
	var b strings.Builder
	b.WriteString("on: push\n")
	list := func(name string, n int) {
		fmt.Fprintf(&b, "%s: &%s\n", name, name)
		for i := range n {
			fmt.Fprintf(&b, "  %s%d: 1\n", name, i)
		}
	}
	list("k", 20_000)
	b.WriteString("jobs:\n")
	for i := range 12 {
		fmt.Fprintf(&b, "  j%d: {<<: *k, steps: [{run: x}]}\n", i)
	}
	b.WriteString("  last: {steps: [{run: x}]}\n")
	p := read(flow, b.String())
	if says(p, "no job") || says(p, "no steps") || len(p.Jobs) < 13 && !says(p, "too much") {
		t.Errorf("%d jobs, %.300q", len(p.Jobs), p.Unread)
	}
	head := strings.Replace(b.String(), "on: push\n", "", 1)
	head = head[:strings.Index(head, "jobs:")]
	p = read(flow, head+"on: {push: , <<: ["+strings.TrimSuffix(strings.Repeat("*k, ", 12), ", ")+"]}\njobs: {a: {steps: [{run: x}]}}\n")
	if says(p, "no workflow") || says(p, "no job") || !says(p, "too much") {
		t.Errorf("%.300q", p.Unread)
	}
}

func TestAzure_StepsThatAreNotReadAreSaid(t *testing.T) {
	deep := "    - script: x\n"
	for i := range 12 {
		deep = "- ${{ if a" + fmt.Sprint(i) + " }}:\n" + "  " + strings.ReplaceAll(strings.TrimRight(deep, "\n"), "\n", "\n  ") + "\n"
	}
	for name, src := range map[string]string{
		"handed in":            "steps:\n- script: x\n- ${{ parameters.more }}\n",
		"all handed in":        "steps: ${{ parameters.more }}\n",
		"jobs handed in":       "jobs:\n- job: a\n  steps: [{script: x}]\n- ${{ parameters.more }}\n",
		"stages handed in":     "stages:\n- ${{ parameters.more }}\n",
		"under many questions": "steps:\n" + deep,
		"nothing known":        "steps:\n- script: x\n- mystery: y\n",
	} {
		if p := read("azure-pipelines.yml", src); !says(p, "azure-pipelines.yml:") || len(p.Unread) == 0 || says(p, "YAML") {
			t.Errorf("%s: %+v", name, p)
		}
	}
	for _, src := range []string{"steps:\n- checkout: self\n- script: x\n- publish: a\n- download: none\n", "steps:\n- ${{ if a }}:\n  - script: x\n"} {
		if p := read("azure-pipelines.yml", src); len(p.Unread) != 0 {
			t.Errorf("%q: %q", src, p.Unread)
		}
	}
	p := read("azure-pipelines.yml", "steps:\n- template: t.yml\n", "t.yml", "steps:\n- script: x\n- script: y\n- ${{ parameters.more }}\n")
	if !says(p, "azure-pipelines.yml:2: ") {
		t.Errorf("%q", p.Unread)
	}
	for _, j := range read("azure-pipelines.yml", "jobs:\n- ${{ parameters.more }}\n").Jobs {
		t.Errorf("a job out of nothing: %+v", j)
	}
}

func TestCircle_DeployRunsACommand(t *testing.T) {
	p := read(".circleci/config.yml", "jobs:\n  a:\n    steps:\n    - deploy: {command: make a}\n    - deploy: make b\n    - deploy:\n    - run: {name: x}\n  b: what\nworkflows: {w: {jobs: [a]}}\n")
	if got := strings.Join(runs(job(t, p, "a")), "|"); got != "make a|make b" {
		t.Errorf("%q", got)
	}
	for _, line := range []string{":6: ", ":7: ", ":8: "} {
		if !says(p, line) {
			t.Errorf("%s is not said: %q", line, p.Unread)
		}
	}
}

func TestCircle_ItsOwnDeployIsFollowed(t *testing.T) {
	p := read(".circleci/config.yml", "commands: {deploy: {steps: [{run: make a}]}}\njobs: {a: {steps: [deploy, {deploy: {to: x}}]}}\nworkflows: {w: {jobs: [a]}}\n")
	if got := strings.Join(runs(job(t, p, "a")), "|"); got != "make a|make a" || len(p.Unread) != 0 {
		t.Errorf("%q, %q", got, p.Unread)
	}
}

func TestRead_RightsThatAreNotSaid(t *testing.T) {
	const steps = "steps: [{run: x}]"
	for _, c := range []struct {
		name, on, top, job string
		all, unsaid        bool
	}{
		{"nothing", "push", "", "", false, true},
		{"of the workflow", "push", "permissions: {contents: read}", "", false, false},
		{"none at all", "push", "permissions: {}", "", false, false},
		{"of the job", "push", "", "permissions: read-all, ", false, false},
		{"all", "push", "permissions: write-all", "", true, false},
		{"all, but not the job", "push", "permissions: write-all", "permissions: {contents: read}, ", false, false},
	} {
		p := read(flow, "on: "+c.on+"\n"+c.top+"\njobs: {a: {"+c.job+steps+"}}\n")
		if j := job(t, p, "a"); j.WriteAll != c.all || j.RightsUnsaid != c.unsaid {
			t.Errorf("%s: %+v", c.name, j)
		}
	}
	const called = ".github/workflows/called.yml"
	for _, c := range []struct {
		name, on, callers string
		unsaid            bool
	}{
		{"called by one that says it", "workflow_call", "a: {permissions: {contents: read}, uses: ./" + called + "}", false},
		{"called by one that does not", "workflow_call", "a: {uses: ./" + called + "}", true},
		{"called by both", "workflow_call", "a: {permissions: {contents: read}, uses: ./" + called + "}, b: {uses: ./" + called + "}", true},
		{"called by nobody", "workflow_call", "a: {" + steps + "}", true},
		{"also started by itself", "[workflow_call, push]", "a: {permissions: {contents: read}, uses: ./" + called + "}", true},
	} {
		p := read(flow, "on: push\njobs: {"+c.callers+"}\n", called, "on: "+c.on+"\njobs: {inner: {"+steps+"}}\n")
		if j := job(t, p, "inner"); j.RightsUnsaid != c.unsaid {
			t.Errorf("%s: %+v", c.name, j)
		}
	}
	if j := job(t, read(".gitlab-ci.yml", "a: {script: [x]}"), "a"); !j.RightsUnsaid {
		t.Errorf("%+v", j)
	}
}

func TestRead_StopsInsideOneCommand(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	src := "on: pull_request_target\njobs: {a: {steps: [{run: 'git fetch " + strings.Repeat("$a ", 300_000) + "'}]}}\n"
	start := time.Now()
	Read(ctx, map[string][]byte{flow: []byte(src)})
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("took %v", took)
	}
}
