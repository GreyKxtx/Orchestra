package parse

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func shopDir(importPath string) string {
	if importPath == "example.com/shop" {
		return "."
	}
	dir, _ := strings.CutPrefix(importPath, "example.com/shop/")
	if dir == importPath {
		return ""
	}
	return dir
}

func TestGoCover_MergesRepeatedBlocks(t *testing.T) {
	// Two packages, each run with -coverpkg over both.
	got, err := GoCover(strings.NewReader(sample(t, "cover.out")), shopDir)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "cover", got, map[string]Cover{"calc": {Covered: 3, Total: 3}, "use": {Covered: 1, Total: 1}})
}

func TestGoCover_FoldersOfTheProject(t *testing.T) {
	profile := "mode: atomic\r\n" +
		"example.com/shop/main.go:3.1,5.2 4 0\r\n" +
		"example.com/shop/a/x.go:3.1,5.2 2 12\n" +
		"example.com/shop/a/y.go:3.1,5.2 3 0\n" +
		"example.com/other/z.go:3.1,5.2 9 9\n"
	got, err := GoCover(strings.NewReader(profile), shopDir)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "cover", got, map[string]Cover{".": {Total: 4}, "a": {Covered: 2, Total: 5}})
	if got, err := GoCover(strings.NewReader("mode: set\n"), shopDir); err != nil || len(got) != 0 {
		t.Errorf("a run without a statement: %v, %v", got, err)
	}
}

// A share worked out from half a profile looks like any other share.
func TestGoCover_ABrokenProfileIsNoShare(t *testing.T) {
	broken := errors.New("the disk is gone")
	for name, in := range map[string]io.Reader{
		"empty":            strings.NewReader(""),
		"no profile":       strings.NewReader("hello\n"),
		"cut in a line":    strings.NewReader("mode: set\np/x.go:3.1,5.2 1 1\np/x.go:7.1,9"),
		"numbers too long": strings.NewReader("mode: set\np/x.go:3.1,5.2 99999999999999999999 1\n"),
		"a line too long":  strings.NewReader("mode: set\n" + strings.Repeat("p", maxLine+1) + "/x.go:3.1,5.2 1 1\n"),
		"a broken reader":  io.MultiReader(strings.NewReader("mode: set\np/x.go:3.1,5.2 1 1\n"), iotest.ErrReader(broken)),
	} {
		if got, err := GoCover(in, shopDir); err == nil || got != nil {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
}

func FuzzGoCover(f *testing.F) {
	f.Add(sample(f, "cover.out"))
	f.Fuzz(func(t *testing.T, profile string) {
		got, err := GoCover(strings.NewReader(profile), func(p string) string { return p })
		if err != nil && got != nil {
			t.Error("an error and a share")
		}
		for dir, c := range got {
			if c.Covered < 0 || c.Covered > c.Total {
				t.Errorf("%q: %+v", dir, c)
			}
		}
	})
}
