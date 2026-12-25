package checks

import (
	"context"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

var fuzzed = []string{"security.tainted_path", "security.weak_protection", "errors.swallowed", "errors.unclosed", "errors.no_timeout"}

// FuzzChecksOfCode looks at files as they are while somebody types: a run of
// tokens cut out of a file, or put a second time elsewhere. A check that falls
// over one is lost for all of the project.
//
//	go test ./internal/projectcheck/checks -run '^$' -fuzz FuzzChecksOfCode -fuzztime 30s
func FuzzChecksOfCode(f *testing.F) {
	add := func(src string, script bool) {
		for i := range uint16(12) {
			f.Add(src, script, i*7, i%5+1, i*11)
		}
	}
	for _, sub := range fuzzed {
		files, err := filepath.Glob("testdata/" + sub + "/*/*/*.*")
		if err != nil || len(files) == 0 {
			f.Fatalf("no examples of %s: %v", sub, err)
		}
		for _, file := range files {
			src, err := os.ReadFile(file)
			if err != nil {
				f.Fatal(err)
			}
			if ext := filepath.Ext(file); ext == ".go" || ext == ".ts" {
				add(string(src), ext == ".ts")
			}
		}
	}
	add("package a\n\nfunc f() (int, error) { a, b := g(), h(); err = a.Do(b); return 1, nil }\n\nfunc g() () { if x { v, _ := os.ReadFile(y); return v } }\n", false)
	withAllScripts := swallowedLangs
	defer func() { swallowedLangs = withAllScripts }()
	swallowedLangs = append([]string{"go"}, rules.Scripts...)
	f.Fuzz(func(t *testing.T, src string, script bool, from, n, to uint16) {
		if len(src) > 20000 {
			return
		}
		src = retyped(src, int(from), int(n%40), int(to))
		name, language := "a.go", "go"
		if script {
			name, language = "a.ts", "typescript"
		}
		p := &rules.Project{
			Files: []rules.FileInfo{{Path: name, Language: language, Lines: strings.Count(src, "\n") + 1}},
			Read:  func(of string) ([]byte, bool) { return []byte(src), of == name },
		}
		var checks []rules.Check
		for _, sub := range fuzzed {
			c := registered(t, sub)
			if sub == "errors.swallowed" {
				c.Langs = swallowedLangs
			}
			checks = append(checks, c)
		}
		results, err := rules.RunOnly(context.Background(), p, checks...)
		if err != nil {
			t.Fatal(err)
		}
		for i, sub := range fuzzed {
			if r := results[i].Outcome; r.State == rules.StateFailed {
				t.Errorf("%s: %s\n%s", sub, r.Why, src)
			}
			for _, found := range results[i].Outcome.Findings {
				if l := found.Places[0].Line; l < 1 || l > strings.Count(src, "\n")+1 {
					t.Errorf("%s: line %d is not there\n%s", sub, l, src)
				}
			}
		}
	})
}

// retyped is src with n tokens from the one at from taken out, and put back
// before the one at to if that is another place of the file.
func retyped(src string, from, n, to int) string {
	var s scanner.Scanner
	set := token.NewFileSet()
	file := set.AddFile("", set.Base(), len(src))
	s.Init(file, []byte(src), func(token.Position, string) {}, scanner.ScanComments)
	starts := []int{0}
	for {
		at, tok, _ := s.Scan()
		if tok == token.EOF {
			break
		}
		starts = append(starts, file.Offset(at))
	}
	starts = append(starts, len(src))
	i := from % len(starts)
	j := min(i+n, len(starts)-1)
	cut, rest := src[starts[i]:starts[j]], src[:starts[i]]+src[starts[j]:]
	if at := starts[to%len(starts)]; at < starts[i] {
		return rest[:at] + cut + rest[at:]
	}
	return rest
}
