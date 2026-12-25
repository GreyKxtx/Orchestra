package rules

import (
	"strings"
	"testing"
	"time"
)

// FuzzTestFacts looks at files as they are while somebody types: words cut out
// of a file, or put a second time elsewhere.
//
//	go test ./internal/projectcheck/rules -run '^$' -fuzz FuzzTestFacts -fuzztime 30s
func FuzzTestFacts(f *testing.F) {
	const more = "describe.only('a', () => { it.each([1])('b', { skip: true }, (n) => { n.t.assert.ok(n) }); test.describe.skip(`c`, async (done) => {}) })\nconst { a: b } = require('./helpers')\n"
	const goMore = "package a\n\nimport (\n\t\"testing\"\n\t\"github.com/stretchr/testify/require\"\n)\n\nfunc TestB(t *testing.T) { r := require.New(t); r.Equal(1, 2); t.Run(\"x\", func(t *testing.T) { t.Skip(); f[int](t) }) }\n\nvar x, y = 1, func(t testing.TB) (a int) { return T{t, t: t}.do(t.Fatal) }\n"
	for i := range uint16(20) {
		f.Add(goSample, false, i*7, i%5+1, i*11)
		f.Add(goMore, false, i*5, i%5+1, i*3)
		f.Add(tsSample, true, i*5, i%5+1, i*7)
		f.Add(more, true, i*5, i%7+1, i*3)
	}
	f.Fuzz(func(t *testing.T, src string, script bool, from, n, to uint16) {
		if len(src) > 20000 {
			return
		}
		words := strings.SplitAfter(strings.NewReplacer("(", "(\x00", ")", ")\x00", " ", " \x00", ".", ".\x00", "{", "{\x00", ",", ",\x00").Replace(src), "\x00")
		i := int(from) % len(words)
		cut := words[i:min(i+int(n%40), len(words))]
		j := int(to) % len(words)
		again := strings.ReplaceAll(strings.Join(words[:j], "")+strings.Join(cut, "")+strings.Join(words[j:], ""), "\x00", "")
		name, language := "a_test.go", "go"
		if script {
			name, language = "a.test.ts", "typescript"
		}
		facts := func(src string) (Tests, *TestCode) {
			file := newFile(FileInfo{Path: name, Language: language}, []byte(src))
			defer file.close()
			file.parseMost = time.Second // as in a run: the grammar has texts it finds no end of
			return TestFacts(file), TestCodeOf(file)
		}
		was, _ := facts(src)
		now, code := facts(again)
		fewer, _, removed, _ := TestsWeaker(was, now)
		if fewer < 0 || len(removed) > len(was.Names) {
			t.Errorf("%d fewer, %d of %d gone\n%s", fewer, len(removed), len(was.Names), again)
		}
		if f, d, r, _ := TestsWeaker(now, now); f != 0 || d != nil || r != nil {
			t.Errorf("weaker than itself: %d, %q, %q\n%s", f, d, r, again)
		}
		for _, m := range code.Marks {
			if m.Line < 1 || m.Line > strings.Count(again, "\n")+1 {
				t.Errorf("line %d is not there\n%s", m.Line, again)
			}
		}
	})
}
