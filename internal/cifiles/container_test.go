package cifiles

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func contain(t *testing.T, file, src string) Container {
	t.Helper()
	all := Containers(context.Background(), map[string][]byte{file: []byte(src)})
	if len(all) != 1 || all[0].File != file {
		t.Fatalf("%q: %+v", src[:min(len(src), 40)], all)
	}
	return all[0]
}

func TestContainers_StagesAndUser(t *testing.T) {
	for _, c := range []struct {
		name, src string
		want      []Stage
	}{
		{"two stages", "ARG V=1\nFROM --platform=$BUILDPLATFORM golang:$V AS build\nUSER root\nRUN make\n\nfrom alpine as Run\nRUN adduser app\nuser app:app\nCMD [\"x\"]\n",
			[]Stage{{Line: 2, Name: "build", User: "root"}, {Line: 6, Name: "Run", User: "app:app", Last: true}}},
		{"no user", "FROM alpine\nRUN x\n", []Stage{{Line: 1, Last: true}}},
		{"the last counts", "FROM a\nUSER app\nUSER root\n", []Stage{{Line: 1, User: "root", Last: true}}},
		{"user of the stage before", "FROM a AS base\nUSER app\nFROM Base\nRUN x\n", []Stage{{Line: 1, Name: "base", User: "app"}, {Line: 3, User: "app", Last: true}}},
		{"image that says so", "FROM gcr.io/distroless/static:nonroot\n", []Stage{{Line: 1, User: "nonroot", Last: true}}},
		{"continued lines", "FROM a\nRUN x \\\n  # note\n\n  USER nobody\nUSER \\\n  app\n", []Stage{{Line: 1, User: "app", Last: true}}},
		{"text inside", "FROM a\nRUN <<EOF cat > x\nFROM b\nUSER c\nEOF\nCOPY <<-\"A\" <<B /\nUSER d\n\tA\nUSER e\nB\n", []Stage{{Line: 1, Last: true}}},
		{"other escape", "# escape=`\nFROM a\nRUN x `\n USER y\nCOPY a b\\\nUSER z\n", []Stage{{Line: 2, User: "z", Last: true}}},
		{"a variable", "FROM a\nARG U=1000\nUSER ${U}\n", []Stage{{Line: 1, User: "${U}", Last: true}}},
		{"user of the next image", "FROM a\nUSER app\nONBUILD USER b\n", []Stage{{Line: 1, User: "app", Last: true}}},
		{"windows line ends", "\ufeffFROM a\r\nUSER app\r\n", []Stage{{Line: 1, User: "app", Last: true}}},
	} {
		if got := contain(t, "Dockerfile", c.src); !reflect.DeepEqual(got.Stages, c.want) || got.Unread != "" {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	for file, want := range map[string]bool{
		"a/Dockerfile": true, "Dockerfile.prod": true, "web.Dockerfile": true, "Containerfile": true, "dockerfile": true,
		"Dockerfile.md": false, "dockerfile.go": false, "Dockerfile.dockerignore": false, "dockerfile_test.txt": false, "my.compose.yml": false,
	} {
		if got := Containers(context.Background(), map[string][]byte{file: []byte("FROM a")}); (len(got) == 1) != want {
			t.Errorf("%s: %+v", file, got)
		}
	}
	for _, src := range []string{"", "RUN x", "{{ template }}", "FROM a\nRUN <<EOF\nnever ends", "FROM a\n" + strings.Repeat("#", mostBytes)} {
		if got := contain(t, "Dockerfile", src); got.Unread == "" {
			t.Errorf("%.20q: not said: %+v", src, got)
		}
	}
}

func TestContainers_ComposePrivileged(t *testing.T) {
	got := contain(t, "deploy/docker-compose.prod.yml", `x-all: &all
  privileged: true
services:
  a:
    image: x
    privileged: true
    volumes:
      - data:/data
      - /var/run/docker.sock:/var/run/docker.sock:ro
  b:
    privileged: false
    volumes:
      - type: bind
        source: /run/docker.sock
        target: /x
  c:
    <<: *all
  d:
    volumes: ['\\.\pipe\docker_engine:\\.\pipe\docker_engine', '/var/run/docker.sock.d:/x']
    environment: {K: value}
`)
	want := Container{File: "deploy/docker-compose.prod.yml", Privileged: []int{2, 6}, HostSocket: []int{9, 14, 19}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	for _, src := range []string{"[", "", "a: b", "services: [x]"} {
		if got := contain(t, "compose.yaml", src); got.Unread == "" {
			t.Errorf("%q: not said: %+v", src, got)
		}
	}
}
