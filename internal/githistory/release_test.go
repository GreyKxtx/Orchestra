package githistory

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func (r *repo) release(want func(string) bool) *Release {
	r.t.Helper()
	rel, err := LastRelease(r.t.Context(), r.dir, want)
	if err != nil {
		r.t.Fatal(err)
	}
	return rel
}

func TestLastRelease_LeavesTheTreeAlone(t *testing.T) {
	r := newRepo(t)
	r.put("api/a.go", "package a\n")
	r.put("b.md", "text")
	r.commit("first")
	r.git("tag", "-a", "v1.0.0", "-m", "release")
	r.put("api/a.go", "package b\n")
	r.commit("second")
	r.put("api/a.go", "package c\n")
	r.put("new.go", "package d\n")
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	kept := []string{"api/a.go", "b.md", "new.go", ".git/index", ".git/HEAD"}
	for _, f := range kept {
		if err := os.Chtimes(filepath.Join(r.dir, f), old, old); err != nil {
			t.Fatal(err)
		}
	}
	rel := r.release(func(path string) bool { return strings.HasSuffix(path, ".go") })
	if rel == nil || rel.Tag != "v1.0.0" || rel.Doubt != "" || !reflect.DeepEqual(rel.Files, []string{"api/a.go"}) {
		t.Fatalf("got %+v", rel)
	}
	if data, ok := rel.Read("api/a.go"); !ok || string(data) != "package a\n" {
		t.Errorf("api/a.go is %q", data)
	}
	for _, path := range []string{"b.md", "new.go", "", "../x"} {
		if data, ok := rel.Read(path); ok {
			t.Errorf("%q was not asked for: %q", path, data)
		}
	}
	for _, f := range kept {
		if fi, err := os.Stat(filepath.Join(r.dir, f)); err != nil || !fi.ModTime().Equal(old) {
			t.Errorf("%s was written", f)
		}
	}
	if got, want := r.git("status", "--porcelain"), "M api/a.go\n?? new.go"; got != want {
		t.Errorf("status %q, want %q", got, want)
	}
}

func TestLastRelease_NewestVersionTag(t *testing.T) {
	r := newRepo(t)
	tag := func(names ...string) {
		t.Helper()
		r.put("a", strings.Join(names, " "))
		r.commit("change")
		for _, name := range names {
			r.git("tag", name)
		}
	}
	if rel := func() *Release { tag("nightly", "20260101", "tool-v9.0.0", "part/v9.0.0"); return r.release(nil) }(); rel != nil {
		t.Errorf("no version: %+v", rel)
	}
	tag("v1.10.0")
	tag("v1.9.0", "latest")
	tag("v2.0.0-rc.1")
	rel := r.release(nil)
	if rel == nil || rel.Tag != "v1.10.0" {
		t.Fatalf("got %+v", rel)
	}
	if data, _ := rel.Read("a"); string(data) != "v1.10.0" {
		t.Errorf("a is %q", data)
	}

	r.git("checkout", "-q", "-b", "side", "v1.10.0")
	tag("v1.11.0")
	r.git("checkout", "-q", "main")
	if rel := r.release(nil); rel.Tag != "v1.10.0" || !strings.Contains(rel.Doubt, "v1.11.0") {
		t.Errorf("a newer one on another line: %+v", rel)
	}
	r.git("checkout", "-q", "--orphan", "alone")
	r.commit("alone")
	if _, err := LastRelease(t.Context(), r.dir, nil); !errors.Is(err, ErrElsewhere) {
		t.Errorf("all on another line: %v", err)
	}
}

func TestLastRelease_ATagThatCannotBeRead(t *testing.T) {
	r := newRepo(t)
	r.put("a", "a")
	r.commit("first")
	r.put(".git/refs/tags/v2.0.0", "")
	if rel, err := LastRelease(t.Context(), r.dir, nil); err == nil {
		t.Errorf("the only tag is broken: %+v without an error", rel)
	}
	r.git("tag", "v1.0.0")
	if rel := r.release(nil); rel == nil || rel.Tag != "v1.0.0" || rel.Doubt == "" {
		t.Errorf("one of two is broken: %+v", rel)
	}
}

func TestLastRelease_AllDoubtsAreSaid(t *testing.T) {
	r := newRepo(t)
	for _, tag := range []string{"", "v1.0.0", "last"} {
		r.put("a", tag)
		r.commit("change")
		if tag != "" {
			r.git("tag", tag)
		}
	}
	r.git("checkout", "-q", "-b", "side", "v1.0.0")
	r.commit("side")
	r.git("tag", "v1.1.0")
	r.git("checkout", "-q", "main")
	c := r.clone("--depth", "2", "--no-single-branch")
	if rel := c.release(nil); rel == nil || !strings.Contains(rel.Doubt, "shallow") || !strings.Contains(rel.Doubt, "v1.1.0") {
		t.Errorf("got %+v", rel)
	}
}

func TestVersions_Order(t *testing.T) {
	huge := "v1." + strings.Repeat("9", 40)
	order := []string{"0.9", "v1.0.0-alpha", "1.0.0-alpha.2", "1.0.0-alpha.10", "1.0.0-beta", "1.0rc1", "V1.0.0", "1.0.0.1", "1.9.0", "v1.10.0", huge}
	for i, tag := range order {
		v, ok := parseVersion(tag)
		if !ok {
			t.Errorf("%s is no version", tag)
			continue
		}
		for j, other := range order {
			w, _ := parseVersion(other)
			if got := v.compare(w); got > 0 != (i > j) || got < 0 != (i < j) {
				t.Errorf("%s and %s: %d", tag, other, got)
			}
		}
	}
	for _, tag := range []string{"", "v1", "20260101", "release", "v1.2.3.4.5", "vscode-v0.1.0", "v1..2", "-v1.0", "v1.0/x"} {
		if v, ok := parseVersion(tag); ok {
			t.Errorf("%q is taken for a version: %v", tag, v)
		}
	}
}

func TestLastRelease_WhatIsNotRead(t *testing.T) {
	r := newRepo(t)
	r.put("large", strings.Repeat("x", mostFileBytes+1))
	r.put("largest", strings.Repeat("x", mostFileBytes))
	r.put("empty", "")
	r.git("update-index", "--add", "--cacheinfo", "120000,"+r.git("hash-object", "-w", "empty")+",link")
	r.git("update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",module")
	r.git("-c", "core.longpaths=true", "add", "large", "largest", "empty")
	r.git("commit", "-q", "-m", "first")
	r.git("tag", "v1.0")
	rel := r.release(nil)
	if want := []string{"empty", "large", "largest", "link"}; !reflect.DeepEqual(rel.Files, want) {
		t.Errorf("files %q, want %q", rel.Files, want)
	}
	for path, want := range map[string]bool{"empty": true, "largest": true, "large": false, "link": false} {
		if _, ok := rel.Read(path); ok != want {
			t.Errorf("%s: read %v", path, ok)
		}
	}
}

func TestLastRelease_ATagOfSomethingElse(t *testing.T) {
	r := newRepo(t)
	r.put("a", "a")
	r.commit("first")
	r.git("tag", "v1.0.0")
	r.git("tag", "v9.0.0", r.git("rev-parse", "HEAD:a"))
	r.git("tag", "-a", "-m", "x", "v8.0.0", r.git("rev-parse", "HEAD:a"))
	if rel := r.release(nil); rel == nil || rel.Tag != "v1.0.0" {
		t.Errorf("got %+v", rel)
	}
}
