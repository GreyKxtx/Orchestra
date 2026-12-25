package cifiles

import (
	"reflect"
	"strings"
	"testing"
)

func TestGitLab_Jobs(t *testing.T) {
	p := read(".gitlab-ci.yml", `stages: [test]
default: {image: golang:1.26, before_script: [go version]}
.base:
  script:
    - go vet ./...
unit:
  extends: .base
  script:
    - !reference [.base, script]
    - go test ./...
lint: {extends: [.base], image: {name: golangci}}
win: {tags: [saas-windows-medium-amd64], before_script: [], script: go build}
vault: {secrets: {K: {vault: a/b}}, script: [make]}
`)
	unread(t, p)
	if len(p.Jobs) != 4 {
		t.Fatalf("%+v", p.Jobs)
	}
	unit := job(t, p, "unit")
	if want := []Step{{Line: 2, Run: "go version"}, {Line: 5, Run: "go vet ./..."}, {Line: 10, Run: "go test ./..."}}; !reflect.DeepEqual(unit.Steps, want) {
		t.Errorf("%+v", unit.Steps)
	}
	if !unit.Auto || unit.Line != 6 || !reflect.DeepEqual(unit.OS, []string{"linux"}) {
		t.Errorf("%+v", unit)
	}
	if got := runs(job(t, p, "lint")); !reflect.DeepEqual(got, []string{"go version", "go vet ./..."}) {
		t.Errorf("%q", got)
	}
	if win := job(t, p, "win"); !reflect.DeepEqual(win.OS, []string{"windows"}) || len(win.Steps) != 1 {
		t.Errorf("%+v", win)
	}
	if !job(t, p, "vault").Steps[1].Secrets {
		t.Error("a secret of the vault")
	}
}

func TestGitLab_ManualOnlyIsNotAuto(t *testing.T) {
	for _, c := range []struct {
		more string
		auto bool
	}{
		{"", true},
		{"when: manual", false},
		{"rules: [{when: manual}]", false},
		{"rules: [{if: '$CI_PIPELINE_SOURCE == \"schedule\"'}]", false},
		{"rules: [{if: '$CI_PIPELINE_SOURCE == \"merge_request_event\"'}]", true},
		{"rules: [{if: $CI_COMMIT_TAG}]", false},
		{"rules: [{if: $CI_COMMIT_TAG, when: never}, {when: on_success}]", true},
		{"rules: [{if: '$CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH'}]", true},
		{"rules: [{if: '$CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH', when: manual}]", false},
		{"rules: [{when: never}, {when: always}]", false},
		{"rules: [{if: '$CI_COMMIT_TAG =~ /^v/'}]", false},
		{"only: [tags]", false},
		{"only: [schedules, web]", false},
		{"only: [merge_requests]", true},
		{"only: [main]", true},
		{"only: {changes: [a]}", true},
		{"except: [branches]", false},
		{"except: [schedules]", true},
	} {
		p := read(".gitlab-ci.yml", "a:\n  script: [make]\n  "+c.more+"\n")
		if got := job(t, p, "a").Auto; got != c.auto {
			t.Errorf("%s: %v", c.more, got)
		}
	}
	p := read(".gitlab-ci.yml", "workflow: {rules: [{if: '$CI_PIPELINE_SOURCE == \"web\"'}]}\na: {script: [make]}")
	if job(t, p, "a").Auto {
		t.Error("the whole pipeline is started by hand")
	}
}

func TestGitLab_Includes(t *testing.T) {
	p := read(".gitlab-ci.yml", `include:
  - local: /ci/go.yml
  - project: some/shared
    file: x.yml
  - template: Go.gitlab-ci.yml
  - local: /ci/gone.yml
  - https://host.example/x.yml
own: {extends: .shared}
down: {trigger: {project: a/b}}
`, "ci/go.yml", ".shared: {script: [make]}\nunit: {script: [go test ./...]}\n")
	unread(t, p, ".gitlab-ci.yml:3: ", ".gitlab-ci.yml:5: ", ".gitlab-ci.yml:6: ", ".gitlab-ci.yml:7: ", ".gitlab-ci.yml:9: ")
	if j := job(t, p, "unit"); j.File != "ci/go.yml" || j.Line != 2 {
		t.Errorf("%+v", j)
	}
	// A line of another file is not given as one of this.
	if j := job(t, p, "own"); !reflect.DeepEqual(j.Steps, []Step{{Line: 8, Run: "make"}}) {
		t.Errorf("%+v", j)
	}
	unread(t, read(".gitlab-ci.yml", "a: {extends: .gone, script: [x]}"), ".gitlab-ci.yml:1: ")
	p = read(".gitlab-ci.yml", "spec: {inputs: {a: }}\n---\na: {script: [x]}")
	if len(p.Jobs) != 1 {
		t.Errorf("behind a header: %+v", p)
	}
}

func TestAzure_Jobs(t *testing.T) {
	const file = "azure-pipelines.yml"
	p := read(file, `trigger: [main]
pool: {vmImage: ubuntu-latest}
stages:
  - stage: s
    jobs:
      - job: unit
        strategy: {matrix: {w: {img: windows-latest}, m: {img: macOS-14}}}
        pool: {vmImage: $(img)}
        steps:
          - script: go test ./...
          - task: Go@0
          - ${{ if eq(1, 1) }}:
              - bash: make
          - template: ci/steps.yml
          - template: x.yml@shared
      - deployment: ship
        strategy: {runOnce: {deploy: {steps: [{pwsh: ship}]}}}
`, "ci/steps.yml", "steps: [{script: own}]")
	unread(t, p, file+":15: ")
	unit := job(t, p, "unit")
	if got := runs(unit); !reflect.DeepEqual(got, []string{"go test ./...", "Go@0", "make", "own"}) {
		t.Errorf("%q", got)
	}
	if !unit.Auto || unit.Line != 6 || strings.Join(unit.OS, " ") != "windows macos" || unit.Steps[3].Line != 14 {
		t.Errorf("%+v", unit)
	}
	if j := job(t, p, "ship"); !reflect.DeepEqual(runs(j), []string{"ship"}) || strings.Join(j.OS, " ") != "linux" {
		t.Errorf("%+v", j)
	}
	for _, c := range []struct {
		src          string
		auto, unread bool
	}{
		{"steps: [{script: x}]", true, false},
		{"trigger: none\npr: none\nsteps: [{script: x}]", false, false},
		{"trigger: none\npr: [main]\nsteps: [{script: x}]", true, false},
		{"trigger: none\nsteps: [{script: x}]", false, true},
		{"trigger: {tags: [v*]}\npr: none\nsteps: [{script: x}]", false, true},
		{"jobs: [{job: a, condition: false, steps: [{script: x}]}]", false, false},
	} {
		p := read(file, c.src)
		if len(p.Jobs) != 1 || p.Jobs[0].Auto != c.auto || (len(p.Unread) > 0) != c.unread {
			t.Errorf("%s: %+v", c.src, p)
		}
	}
}

func TestCircle_Jobs(t *testing.T) {
	const file = ".circleci/config.yml"
	p := read(file, `version: 2.1
orbs: {go: some/go@1}
executors: {lin: {docker: [{image: cimg/go}]}}
commands:
  prep: {steps: [{run: go mod download}]}
jobs:
  unit:
    executor: lin
    steps:
      - checkout
      - prep
      - run: go test ./...
      - run: {name: Build, command: go build ./...}
      - when: {condition: x, steps: [{run: more}]}
      - go/save
  mac: {macos: {xcode: 16}, steps: [{run: make}]}
  idle: {machine: {image: ubuntu-2404}, steps: [{run: make}]}
  ship: {executor: win/default, steps: [{run: ship}]}
  night: {docker: [{image: a}], steps: [{run: x}]}
workflows:
  main:
    jobs:
      - unit
      - mac: {filters: {tags: {only: /v.*/}, branches: {ignore: /.*/}}}
      - hold: {type: approval}
      - ship: {requires: [hold], context: [deploy]}
      - go/test
  nightly:
    triggers: [{schedule: {cron: x}}]
    jobs: [night]
`)
	unread(t, p, file+":27: ")
	for name, want := range map[string]struct {
		auto bool
		os   string
	}{"unit": {true, "linux"}, "mac": {false, "macos"}, "idle": {false, "linux"}, "ship": {false, "windows"}, "night": {false, "linux"}} {
		if j := job(t, p, name); j.Auto != want.auto || strings.Join(j.OS, " ") != want.os {
			t.Errorf("%s: %+v", name, j)
		}
	}
	if got := runs(job(t, p, "unit")); !reflect.DeepEqual(got, []string{"go mod download", "go test ./...", "go build ./...", "more", "go/save"}) {
		t.Errorf("%q", got)
	}
	if !job(t, p, "ship").Steps[0].Secrets || job(t, p, "unit").Steps[0].Secrets {
		t.Error("a context holds secrets")
	}
	if p := read(file, "version: 2\njobs: {build: {docker: [{image: a}], steps: [{run: x}]}}"); !job(t, p, "build").Auto {
		t.Error("without workflows the job build runs")
	}
	if p := read(file, "jobs: {a: {steps: [{run: x}]}}\nworkflows: {w: {when: << pipeline.parameters.x >>, jobs: [a]}}"); len(p.Unread) != 1 {
		t.Errorf("a condition: %+v", p)
	}
}

func TestJenkins_Steps(t *testing.T) {
	p := read("Jenkinsfile", `// sh 'not this'
pipeline {
  agent { label 'windows' }
  stages {
    stage('Build') { steps { sh 'make build' } }
    stage("Test") {
      steps {
        /* bat 'nor this' */
        bat """
go test ./...
"""
        sh(script: 'make check', returnStatus: true)
        echo "sh 'in a text'"
        sh "x ${it} y"
      }
    }
  }
}
`)
	unread(t, p, "Jenkinsfile: ")
	if len(p.Jobs) != 2 {
		t.Fatalf("%+v", p)
	}
	b := job(t, p, "Test")
	if b.Auto || b.Line != 6 || !reflect.DeepEqual(b.OS, []string{"windows"}) ||
		!reflect.DeepEqual(b.Steps, []Step{{Line: 9, Run: "go test ./..."}, {Line: 12, Run: "make check"}, {Line: 14, Run: "x ${it} y"}}) {
		t.Errorf("%+v", b)
	}
	p = read("Jenkinsfile", "library 'shared'\nbuildAll()")
	if len(p.Jobs) != 0 || len(p.Unread) != 1 {
		t.Errorf("%+v", p)
	}
	p = read("ci/Jenkinsfile", "node { withCredentials([string(credentialsId: 'x', variable: 'K')]) { sh 'make' } }")
	if len(p.Jobs) != 1 || !p.Jobs[0].Steps[0].Secrets {
		t.Errorf("%+v", p)
	}
}
