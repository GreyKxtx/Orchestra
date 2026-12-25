package ckg

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLeftOut(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{
		"web/a.ts", "web/old/b.ts", "web/old/deep/c.ts", "web/gen/deep/d.go", "web/x.gen.ts", "web/style/s.css", "web/data/t.json",
		"web/node_modules/p/i.js", "web/target/o.py", "web/dist/o.js", "web/logs/node_modules/i.js",
		"build/tool/t.go", "store/s.go", "core/c.go", "single.ts",
	} {
		write(f, "")
	}
	write(".gitignore", "gen/\n*.gen.ts\nstyle/\ndata/\nlogs/\ntarget/\nstore\nsingle.ts\n")
	store, err := NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	o := NewOrchestratorWithIgnores(store, root, []string{"old", "dist"})
	left := func(folders ...string) []string {
		t.Helper()
		got, err := o.LeftOut(context.Background(), folders)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, c := range []struct {
		folders, want []string
	}{
		{[]string{"web", "web/gen", "web"}, []string{"web/gen", "web/old", "web/x.gen.ts"}},
		{[]string{"web/old/deep"}, []string{"web/old/deep"}},
		{[]string{"store", "core", "not/there", "core/c.go/x"}, []string{"store"}},
		{[]string{"build/tool", "web/node_modules"}, []string{"build/tool", "web/node_modules"}}, // named, so meant
		{[]string{"single.ts", "core/c.go"}, []string{"single.ts"}},
		{nil, nil},
	} {
		if got := left(c.folders...); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: %v, want %v", c.folders, got, c.want)
		}
	}

	// A heap of data is not looked through to its end; that there is no code in
	// it is not said then.
	was := leftOutLook
	leftOutLook = 5
	defer func() { leftOutLook = was }()
	for i := range 10 {
		write(fmt.Sprintf("core/logs/%d.txt", i), "")
	}
	if got := left("core"); !reflect.DeepEqual(got, []string{"core/logs"}) {
		t.Errorf("%v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := o.LeftOut(ctx, []string{"web"}); err == nil {
		t.Error("a cancelled look has an answer")
	}
}
