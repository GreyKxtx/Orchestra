package turnstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// late is a project in which a turn replaced, made or deleted the file a, and
// a rewind of it is about to begin.
func late(t *testing.T, kind string) (*project, Plan) {
	p := newProject(t, Limits{})
	if kind != "made" {
		p.put("a", "A")
	}
	p.start("chat", "t1", "")
	if kind == "deleted" {
		p.delete("chat", "t1", "a")
	} else {
		p.write("chat", "t1", "a", "B")
	}
	return p, p.plan("chat", "t1")
}

// exchanged swaps as Linux and macOS do, on any system: the displaced file has
// the name of the prepared one.
func exchanged(prepared, path, _ string, check func() error) (string, error) {
	if err := check(); err != nil {
		return "", err
	}
	between := prepared + ".between"
	for _, move := range [][2]string{{path, between}, {prepared, path}, {between, prepared}} {
		if err := os.Rename(move[0], move[1]); err != nil {
			return "", err
		}
	}
	return prepared, nil
}

// swaps are the ways a system swaps files.
var swaps = map[string]func(prepared, path, aside string, check func() error) (string, error){
	"this system": fsutil.SwapFileIf,
	"exchange":    exchanged,
}

var kinds = []string{"replaced", "made", "deleted"}

// saves are the ways a program writes a file.
var saves = map[string]func(p *project, rel, text string){
	"in place": func(p *project, rel, text string) { p.put(rel, text) },
	"by rename": func(p *project, rel, text string) {
		p.put("editor.tmp", text)
		if err := os.Rename(p.abs("editor.tmp"), p.abs(rel)); err != nil {
			p.t.Fatal(err)
		}
	},
}

// clean: the project holds these files and nothing of ours beside them, and
// nothing waits in the store.
func (p *project) clean(files ...string) {
	p.t.Helper()
	var got []string
	if err := filepath.WalkDir(p.root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".orchestra" {
			return filepath.SkipDir
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(p.root, path)
			got = append(got, filepath.ToSlash(rel))
		}
		return nil
	}); err != nil {
		p.t.Fatal(err)
	}
	if fmt.Sprint(got) != fmt.Sprint(files) {
		p.t.Errorf("in the project: %v, want %v", got, files)
	}
	if left, err := os.ReadDir(p.abs(".orchestra/turns/aside")); err != nil && !os.IsNotExist(err) || len(left) != 0 {
		p.t.Errorf("in the store: %v, %v", left, err)
	}
}

// once runs act at the n-th time a moment comes.
func once(want string, n int, act func()) func(string, string) {
	return func(moment, _ string) {
		if moment == want {
			if n--; n == 0 {
				act()
			}
		}
	}
}

func TestRestore_SaveAfterTheLastLookStays(t *testing.T) {
	for _, kind := range kinds {
		for way, save := range saves {
			t.Run(kind+", "+way, func(t *testing.T) {
				for _, swap := range swaps {
					p, pl := late(t, kind)
					p.swap = swap
					p.at = once(atChecked, 2, func() { save(p, "a", "a person's") }) // the first look is before the preparing
					res := p.restore(pl, "")
					if len(res.Restored) != 0 || verdicts(res.Skipped) != "a changed since" {
						t.Errorf("%+v", res)
					}
					p.want("a", "a person's")
					p.clean("a")
				}
			})
		}
	}
}

// stopped runs act on a core that stops at a moment (the last look, not the
// one before the preparing), after a save right before the swap if there is
// one; then the core is started again.
func (p *project) stopped(moment, saved string, act func()) {
	p.t.Helper()
	const stop = "the core stopped"
	looks := 0
	p.at = func(at, path string) {
		if at == atChecked {
			if looks++; looks != 2 {
				return
			}
			if saved != "" {
				p.put(path, saved)
			}
		}
		if at == moment {
			panic(stop)
		}
	}
	defer func() {
		if got := recover(); got == nil {
			p.t.Errorf("it did not come to %q", moment)
		} else if got != stop {
			panic(got)
		}
		p.reopen(Limits{})
	}()
	act()
}

func TestRestore_StoppedAroundTheSwap(t *testing.T) {
	for _, kind := range kinds {
		for _, moment := range []string{atChecked, atDisplaced} {
			if kind == "deleted" && moment == atDisplaced {
				continue // a file that is made displaces none
			}
			for _, saved := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s, %s, saved %v", kind, moment, saved), func(t *testing.T) {
					for _, swap := range swaps {
						p, pl := late(t, kind)
						p.swap = swap
						text := ""
						if saved {
							text = "a person's"
						}
						p.stopped(moment, text, func() { p.restore(pl, "talk") })
						if saved {
							p.want("a", "a person's")
							p.clean("a")
							res := p.restore(p.plan("chat", "t1"), "talk")
							if len(res.Restored) != 0 || verdicts(res.Skipped) != "a changed since" {
								t.Errorf("%+v", res)
							}
							p.want("a", "a person's")
							p.clean("a")
							continue
						}
						files := []string{"a"}
						if text, _ := os.ReadFile(p.abs("a")); kind == "made" && moment == atDisplaced || kind == "deleted" {
							files = nil
							if len(text) != 0 {
								t.Errorf("a holds %q", text)
							}
						}
						p.clean(files...)
						if res := p.restore(p.plan("chat", "t1"), "talk"); len(res.Restored) != 1 || len(res.Skipped) != 0 {
							t.Errorf("%+v", res)
						}
						if kind == "made" {
							p.wantGone("a")
						} else {
							p.want("a", "A")
						}
					}
				})
			}
		}
	}
}

// Two saves, one after the last look and one after the swap: the later is the
// file, the earlier is kept and named, over a restart too.
func TestRestore_SecondSaveMeanwhileKeepsBoth(t *testing.T) {
	for _, kind := range []string{"replaced", "made"} {
		for _, moment := range []string{atDisplaced, atGiving} {
			t.Run(kind+", "+moment, func(t *testing.T) {
				for _, swap := range swaps {
					p, pl := late(t, kind)
					p.swap = swap
					n := 0
					p.at = func(at, _ string) {
						switch {
						case at == atChecked:
							if n++; n == 2 {
								p.put("a", "first")
							}
						case at == moment && n < 100:
							n = 100
							p.put("a", "second")
						}
					}
					res := p.restore(pl, "talk")
					p.want("a", "second")
					p.clean("a")
					if len(res.Restored) != 0 || verdicts(res.Skipped) != "a changed kept" {
						t.Fatalf("%+v", res)
					}
					saved := res.Skipped[0].Saved
					if !strings.HasPrefix(saved, ".orchestra/turns/saved/") || !strings.HasSuffix(saved, "/a") {
						t.Errorf("saved at %q", saved)
					}
					p.want(saved, "first")
					p.at = nil
					p.reopen(Limits{})
					if err := p.Prune(nil); err != nil {
						t.Fatal(err)
					}
					p.want(saved, "first")
				}
			})
		}
	}
}

// The core stopped before it could say so: the list and the next try do.
func TestRestore_KeptTextIsNamedAfterARestart(t *testing.T) {
	p, pl := late(t, "replaced")
	n := 0
	func() {
		defer func() { _ = recover() }()
		p.at = func(at, _ string) {
			if at == atChecked {
				if n++; n == 2 {
					p.put("a", "first")
				}
			}
			if at == atDisplaced {
				p.put("a", "second")
				panic("the core stopped")
			}
		}
		p.restore(pl, "talk")
	}()
	p.reopen(Limits{})
	p.want("a", "second")
	p.clean("a")
	again := p.plan("chat", "t1")
	if got := verdicts(again.Items); got != "a changed kept" {
		t.Fatalf("items: %s", got)
	}
	p.want(again.Items[0].Saved, "first")
	if res := p.restore(again, "talk"); verdicts(res.Skipped) != "a changed kept" || res.Skipped[0].Saved != again.Items[0].Saved {
		t.Errorf("%+v", res)
	}
	p.want("a", "second")
}

func TestUndo_SaveAfterTheLastLookStays(t *testing.T) {
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			p, pl := late(t, kind)
			res := p.restore(pl, "talk")
			p.at = once(atChecked, 2, func() { p.put("a", "a person's") })
			back, talk, err := p.Undo(context.Background(), "chat", res.ID)
			if err != nil || string(talk) != "talk" || verdicts(back.Skipped) != "a changed since" {
				t.Fatalf("%+v, %q, %v", back, talk, err)
			}
			p.want("a", "a person's")
			p.clean("a")
		})
	}
}

// Where the system cannot swap, a file is replaced as before, looked at right
// before it.
func TestRestore_WithoutSwapping(t *testing.T) {
	p, pl := late(t, "replaced")
	p.swap = func(string, string, string, func() error) (string, error) { return "", fsutil.ErrNoSwap }
	res := p.restore(pl, "")
	if len(res.Restored) != 1 {
		t.Fatalf("%+v", res)
	}
	p.want("a", "A")
	p.clean("a")
}

// The system took the file away and did not put the new one in its place: it is
// given back, by this core or by the next.
func TestRestore_SwapThatBrokeHalfway(t *testing.T) {
	for _, dies := range []bool{false, true} {
		p, pl := late(t, "replaced")
		p.swap = func(prepared, path, aside string, check func() error) (string, error) {
			if err := os.Rename(path, aside); err != nil {
				t.Fatal(err)
			}
			if dies {
				panic("the core stopped")
			}
			return aside, errors.New("half done")
		}
		func() {
			defer func() { _ = recover() }()
			if res := p.restore(pl, "talk"); verdicts(res.Skipped) != "a cannot write" {
				t.Errorf("%+v", res)
			}
		}()
		p.reopen(Limits{})
		p.want("a", "B")
		p.clean("a")
		if res := p.restore(p.plan("chat", "t1"), "talk"); len(res.Restored) != 1 {
			t.Errorf("again: %+v", res)
		}
		p.want("a", "A")
	}
}
