package proof

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// folderLinks runs a test with every kind of link to a folder there is here.
func folderLinks(t *testing.T, test func(t *testing.T, link func(target, at string))) {
	t.Run("symlink", func(t *testing.T) {
		test(t, func(target, at string) {
			t.Helper()
			if err := os.Symlink(target, at); err != nil {
				t.Skip("no symlinks here:", err)
			}
		})
	})
	if runtime.GOOS != "windows" {
		return
	}
	t.Run("junction", func(t *testing.T) {
		test(t, func(target, at string) {
			t.Helper()
			if out, err := exec.Command("cmd", "/c", "mklink", "/J", at, target).CombinedOutput(); err != nil {
				t.Fatalf("mklink: %v\n%s", err, out)
			}
		})
	})
}

func TestTree_RootBehindALink(t *testing.T) {
	folderLinks(t, func(t *testing.T, link func(target, at string)) {
		p := newProject(t, sources())
		at := filepath.Join(t.TempDir(), "project")
		link(p.root, at)
		p.reopen(at)
		files, err := p.tree.Files(context.Background())
		if err != nil || !slices.Contains(files, "main.go") {
			t.Errorf("through the link there are %v, %v", files, err)
		}
		p.check(p.tree, goTest, Passed, nil)
		p.want(p.tree, goTest, StatusPassed, "before")
		p.write("main.go", "package main // new\n")
		p.want(p.tree, goTest, StatusStale, "a file changed behind the link")
	})
}

func TestTree_RootHasToBeAFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, root := range map[string]string{"a file": file, "nothing": file + "-not", "no name": ""} {
		if _, err := OpenTree(root, nil, nil); err == nil {
			t.Errorf("%s was opened as a project", name)
		}
	}
	// Gone or replaced after it was opened.
	root := filepath.Join(t.TempDir(), "p")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	tree, err := OpenTree(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if files, err := tree.Files(context.Background()); err == nil {
		t.Errorf("a file in place of the project has the files %v", files)
	}
}

// Nothing found is not nothing changed.
func TestStatus_NoCodeAtAllProvesNothing(t *testing.T) {
	p := newProject(t, map[string]string{"README.md": "hello\n"})
	p.check(p.tree, goTest, Passed, nil)
	p.want(p.tree, goTest, StatusStale, "a project without code")
	if r, ok := p.store.Latest("ORC-1", "i1"); !ok || r.Reason == "" {
		t.Errorf("no reason is given: %+v", r)
	}
}

func TestStatus_TrackedFileCountsThoughIgnored(t *testing.T) {
	files := sources()
	files["dist/icon.svg"] = "icon\n"
	files["dist/app.js"] = "built\n"
	files["node_modules/x.js"] = "x\n"
	tracked := []string{
		"main.go", "lib/a.go", "dist/icon.svg", "dist/gone.svg", // the last one is deleted
		"node_modules/x.js", ".orchestra/state.json", ".git/config", "lib/a.go.orchestra.bak", // never code
	}
	p := newProject(t, files)
	p.write(".orchestra/state.json", "{}")
	p.write(".git/config", "")
	p.write("lib/a.go.orchestra.bak", "old")
	p.reopen(p.root, tracked...)

	want := []string{".gitignore", "README.md", "dist/icon.svg", "lib/a.go", "lib2/b.go", "main.go"}
	if got, err := p.tree.Files(context.Background()); err != nil || !slices.Equal(got, want) {
		t.Fatalf("files %v, %v\nwant  %v", got, err, want)
	}
	p.check(p.tree, goTest, Passed, nil)
	p.write("dist/app.js", "built again\n")
	p.want(p.tree, goTest, StatusPassed, "build output beside it")
	p.write("dist/icon.svg", "other\n")
	p.want(p.tree, goTest, StatusStale, "the tracked file changed")

	// An edit of it that waits, and its accept.
	waiting := p.tree.With([]Edit{{Path: "dist/icon.svg", Content: []byte("waiting\n")}})
	p.want(waiting, goTest, StatusStale, "the tracked file waits for a decision")
	p.check(waiting, goTest, Passed, nil)
	p.write("dist/icon.svg", "waiting\n")
	p.want(p.tree, goTest, StatusPassed, "accepted")

	// What git tracks changes while the project is open.
	p.tree.SetTracked(append(tracked, "dist/app.js"))
	p.want(p.tree, goTest, StatusStale, "one more file is tracked")
}

func TestTree_TrackedPathsAreCheckedLikeAnyOther(t *testing.T) {
	// Beside the project, and named by an ignore rule like the tracked files are.
	parent := t.TempDir()
	root := filepath.Join(parent, "project")
	for path, text := range map[string]string{
		"out.txt": "outside", "project/in.txt": "in", "project/sub/deep.txt": "deep", "project/.gitignore": "*.txt\n",
	} {
		abs := filepath.Join(parent, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	bad := []string{
		"../out.txt", `..\out.txt`, `sub\..\..\out.txt`, "sub/../../out.txt", filepath.Join(parent, "out.txt"), "/etc/passwd", "", ".",
		"caf\xe9.txt", "what?.txt", "nul\x00.txt", "a:b.txt", // no file, and no reason to refuse the others
	}
	tree, err := OpenTree(root, nil, append(bad, "in.txt", "sub/deep.txt"))
	if err != nil {
		t.Fatalf("one bad path refused the list: %v", err)
	}
	want := []string{".gitignore", "in.txt", "sub/deep.txt"}
	if got, err := tree.Files(context.Background()); err != nil || !slices.Equal(got, want) {
		t.Errorf("files %q, %v\nwant  %q", got, err, want)
	}
	folderLinks(t, func(t *testing.T, link func(target, at string)) {
		p := newProject(t, sources())
		outside := t.TempDir()
		if err := os.WriteFile(filepath.Join(outside, "x.go"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		link(outside, filepath.Join(p.root, "dist"))
		p.write(".gitignore", "dist\n")
		p.reopen(p.root, "dist/x.go")
		if got, err := p.tree.Files(context.Background()); err != nil || slices.Contains(got, "dist/x.go") {
			t.Errorf("a file behind a link is the project's: %v, %v", got, err)
		}
	})
}

func TestTree_ForgetsFilesThatAreGone(t *testing.T) {
	p := newProject(t, sources())
	old := p.root + "/main.go"
	info, err := os.Stat(old)
	if err != nil {
		t.Fatal(err)
	}
	long := info.ModTime().Add(-3600e9)
	for _, f := range []string{"main.go", "lib/a.go"} {
		if err := os.Chtimes(filepath.Join(p.root, filepath.FromSlash(f)), long, long); err != nil {
			t.Fatal(err)
		}
	}
	p.measure(p.tree, goTest)
	if _, ok := p.tree.known["main.go"]; !ok {
		t.Fatal("nothing is remembered, the test measures nothing")
	}
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	// A view whose rules leave a file out does not make the others forget it.
	p.measure(p.tree.With([]Edit{{Path: ".gitignore", Content: []byte("lib/\n")}}), goTest)
	if _, ok := p.tree.known["main.go"]; ok {
		t.Error("a deleted file is remembered")
	}
	if _, ok := p.tree.known["lib/a.go"]; !ok {
		t.Error("a file that is there was forgotten")
	}
}

// The folder of an item is a hash of names that come with the project, so a
// project can put a link in its place.
func TestStore_FollowsNoLink(t *testing.T) {
	item := itemDir("ORC-1", "i1")
	for _, at := range []string{".orchestra", ".orchestra/proofs", ".orchestra/proofs/" + item} {
		t.Run(filepath.Base(at), func(t *testing.T) {
			folderLinks(t, func(t *testing.T, link func(target, at string)) {
				root := t.TempDir()
				docs := filepath.Join(root, "docs")
				if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(at), ".."), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(docs, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(docs, "notes.txt"), []byte("mine"), 0o600); err != nil {
					t.Fatal(err)
				}
				link(docs, filepath.Join(root, filepath.FromSlash(at)))
				s, err := OpenStore(root, testKey)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.Put(run("ORC-1", "i1", 1), []byte("out")); err == nil {
					t.Error("recorded through a link")
				}
				if _, ok := s.Latest("ORC-1", "i1"); ok {
					t.Error("read through a link")
				}
				entries, err := os.ReadDir(docs)
				if err != nil {
					t.Fatal(err)
				}
				if len(entries) != 1 || entries[0].Name() != "notes.txt" {
					t.Errorf("the folder behind the link holds %v", entries)
				}
			})
		})
	}
}

func TestStore_DeletesOnlyWhatItMade(t *testing.T) {
	root := t.TempDir()
	s, err := OpenStore(root, testKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(run("ORC-1", "i1", 0), []byte("x")); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(root, ".orchestra", "proofs", itemDir("ORC-1", "i1"), "notes.txt")
	if err := os.WriteFile(mine, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(run("ORC-1", "i1", 1), []byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mine); err != nil {
		t.Error("a file of another name is gone:", err)
	}
}

func TestStore_NeedsAKey(t *testing.T) {
	for _, key := range [][]byte{nil, {}, []byte("short")} {
		if _, err := OpenStore(t.TempDir(), key); err == nil {
			t.Errorf("opened with the key %q", key)
		}
	}
}

func TestStore_OnlyASignedRecordCounts(t *testing.T) {
	runsAt := func(p *project) string {
		return filepath.Join(p.root, ".orchestra", "proofs", itemDir("ORC-1", "i1"), runsName)
	}
	edit := func(p *project, change func(runs []any)) {
		p.t.Helper()
		data, err := os.ReadFile(runsAt(p))
		if err != nil {
			p.t.Fatal(err)
		}
		var file map[string]any
		if err := json.Unmarshal(data, &file); err != nil {
			p.t.Fatal(err)
		}
		change(file["runs"].([]any))
		if data, err = json.Marshal(file); err != nil {
			p.t.Fatal(err)
		}
		if err := os.WriteFile(runsAt(p), data, 0o600); err != nil {
			p.t.Fatal(err)
		}
	}
	last := func(runs []any) map[string]any { return runs[len(runs)-1].(map[string]any) }
	for name, forge := range map[string]func(p *project){
		"edited by hand": func(p *project) {
			edit(p, func(runs []any) { last(runs)["result"] = "passed" })
		},
		"unsigned": func(p *project) {
			edit(p, func(runs []any) { delete(last(runs), "signature") })
		},
		"signature of another run": func(p *project) {
			edit(p, func(runs []any) {
				sig := last(runs[:1])["signature"]
				last(runs)["signature"] = sig
			})
		},
		"signature that is none": func(p *project) {
			edit(p, func(runs []any) { last(runs)["signature"] = "яяя" })
		},
		"signed with another key": func(p *project) {
			other, err := OpenStore(p.root, bytes.Repeat([]byte{7}, 32))
			if err != nil {
				p.t.Fatal(err)
			}
			r, _ := p.store.Latest("ORC-1", "i1")
			if err := other.Put(*r, nil); err != nil {
				p.t.Fatal(err)
			}
		},
		"copied from another project": func(p *project) {
			q := newProject(p.t, sources())
			q.check(q.tree, goTest, Passed, nil)
			data, err := os.ReadFile(runsAt(q))
			if err != nil {
				p.t.Fatal(err)
			}
			// Whatever the file says of where it was made.
			data = bytes.ReplaceAll(data, []byte(q.store.project), []byte(p.store.project))
			if err := os.WriteFile(runsAt(p), data, 0o600); err != nil {
				p.t.Fatal(err)
			}
		},
		"copied from another item": func(p *project) {
			r := Record{Task: "ORC-1", Item: "i2", Claim: goTest.Digest(), Result: Passed, CodeDigest: p.measure(p.tree, goTest).Digest()}
			if err := p.store.Put(r, nil); err != nil {
				p.t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(p.root, ".orchestra", "proofs", itemDir("ORC-1", "i2"), runsName))
			if err != nil {
				p.t.Fatal(err)
			}
			if err := os.WriteFile(runsAt(p), bytes.ReplaceAll(data, []byte("i2"), []byte("i1")), 0o600); err != nil {
				p.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProject(t, sources())
			p.check(p.tree, goTest, Passed, nil)
			p.check(p.tree, goTest, Failed, nil)
			p.want(p.tree, goTest, StatusFailed, "as recorded")
			forge(p)
			// Not the run before it either: something was done to the last one.
			p.want(p.tree, goTest, StatusUnchecked, name)
			p.check(p.tree, goTest, Failed, nil)
			p.want(p.tree, goTest, StatusFailed, "checked again")
		})
	}
}

// What a record says survives its way to the disk, whatever bytes it is of.
func TestStore_SignsWhatIsWritten(t *testing.T) {
	p := newProject(t, sources())
	r := run("ORC-1", "i1", 0)
	r.Reason = "the code changed during the run: a\xff\xfe<b>.go"
	if err := p.store.Put(r, []byte("x")); err != nil {
		t.Fatal(err)
	}
	got, ok := p.store.Latest("ORC-1", "i1")
	if !ok || !strings.Contains(got.Reason, "<b>.go") {
		t.Fatalf("the record was lost: %+v", got)
	}
	if _, err := p.store.Output(*got); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
}

func TestTree_OpensOnlyFiles(t *testing.T) {
	p := newProject(t, sources())
	var opened []string
	p.tree.open = func(path string) (*os.File, error) {
		opened = append(opened, path)
		return nil, os.ErrPermission
	}
	if _, err := p.tree.Hash(context.Background(), "lib"); !errors.Is(err, fs.ErrNotExist) || len(opened) != 0 {
		t.Errorf("a folder in place of a file: %v, opened %v", err, opened)
	}
}

// What a person reads as the output of a run is what the run said.
func TestStore_ChangedOutputIsNotShown(t *testing.T) {
	root := t.TempDir()
	s, err := OpenStore(root, testKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(run("ORC-1", "i1", 1), []byte("FAIL")); err != nil {
		t.Fatal(err)
	}
	r, ok := s.Latest("ORC-1", "i1")
	if !ok {
		t.Fatal("no record")
	}
	if out, err := s.Output(*r); err != nil || string(out) != "FAIL" {
		t.Fatalf("as written: %q, %v", out, err)
	}
	path := filepath.Join(root, ".orchestra", "proofs", filepath.FromSlash(r.Output))
	if err := os.WriteFile(path, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := s.Output(*r); err == nil || out != nil {
		t.Errorf("a changed output is shown: %q, %v", out, err)
	}
}
