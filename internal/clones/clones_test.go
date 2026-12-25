package clones

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// goSum is a function of 20 lines and more than 100 words.
const goSum = `func total(orders []Order, limit int) (int, error) {
	sum, seen := 0, map[string]bool{}
	for i, order := range orders {
		if order.Price < 0 || order.Name == "" {
			return 0, fmt.Errorf("order %d is wrong: %w", i, errPrice)
		}
		if seen[order.Name] {
			continue
		}
		seen[order.Name] = true
		switch {
		case order.Count > limit:
			sum += limit * order.Price
		default:
			sum += order.Count * order.Price
		}
	}
	// what is over the limit is not paid
	return sum - len(seen)*discount, nil
}
`

// goRenamed is goSum as somebody else would have it: other names and values,
// another comment.
var goRenamed = strings.NewReplacer("total", "weight", "orders", "parcels", "order", "p", "Order", "Parcel",
	"Price", "Grams", "Count", "Boxes", "Name", "Code", "sum", "all", "seen", "known", "limit", "most",
	"discount", "wrapping", "	// what is over the limit is not paid\n", "", `"p %d is wrong: %w"`, `"no"`).Replace(goSum)

const tsLoad = `export async function load(url, tries) {
  let last = null
  for (let i = 0; i < tries; i++) {
    try {
      const answer = await fetch(url + '?try=' + i, { headers: { accept: 'text' } })
      if (!answer.ok) {
        throw new Error(` + "`status ${answer.status} of ${url}`" + `)
      }
      const body = await answer.json()
      return body.items.filter((item) => item.id > 0 && !item.hidden)
    } catch (err) {
      last = err
      await new Promise((done) => setTimeout(done, 100 * i))
    }
  }
  throw last || new Error('nothing')
}
`

const pyRead = `def read(path, limit):
    rows = []
    with open(path) as f:
        for n, line in enumerate(f):
            if n >= limit:
                break
            parts = line.strip().split(",")
            if len(parts) < 3 or not parts[0]:
                raise ValueError(f"line {n} of {path} is short")
            rows.append({"name": parts[0], "size": int(parts[1])})
    rows.sort(key=lambda r: (r["size"], r["name"]))
    while rows and rows[-1]["size"] == 0:
        rows.pop()
    return [r for r in rows if r["name"] != "total"]
`

func goFile(path string, parts ...string) File {
	return File{Path: path, Language: "go", Src: []byte("package p\n\nimport \"fmt\"\n\n" + strings.Join(parts, "\n"))}
}

func find(t *testing.T, files ...File) ([]Clone, bool) {
	t.Helper()
	var all []Facts
	for _, f := range files {
		facts := Collect(f)
		if facts.Unread != "" {
			t.Fatalf("%s was not read: %s", f.Path, facts.Unread)
		}
		all = append(all, facts)
	}
	found, partial, err := Join(t.Context(), all)
	if err != nil {
		t.Fatal(err)
	}
	return found, partial
}

func one(t *testing.T, files ...File) Clone {
	t.Helper()
	found, partial := find(t, files...)
	if len(found) != 1 || partial {
		t.Fatalf("found %d, partial %v: %+v", len(found), partial, found)
	}
	return found[0]
}

func none(t *testing.T, files ...File) {
	t.Helper()
	if found, partial := find(t, files...); len(found) != 0 || partial {
		t.Errorf("found %+v, partial %v", found, partial)
	}
}

const other = "func small(a int) int { return a + 1 }\n"

func TestClones_RenamedVariables(t *testing.T) {
	got := one(t, goFile("a.go", goSum, other), goFile("b.go", other, "var x = 1\n", goRenamed))
	if want := []Piece{{"a.go", 5, 24}, {"b.go", 9, 27}}; !reflect.DeepEqual(got.Pieces, want) {
		t.Errorf("pieces %v, want %v", got.Pieces, want)
	}
	if got.Lines != 19 || got.Words < 100 || got.Print == "" {
		t.Errorf("got %+v", got)
	}

	for _, c := range []struct{ src, from, to, a, b string }{
		{tsLoad, "answer", "reply", "typescript", "tsx"},
		{tsLoad, "tries", "times", "javascript", "typescript"},
		{pyRead, "rows", "found", "python", "python"},
	} {
		got := one(t, File{Path: "a", Language: c.a, Src: []byte(c.src)},
			File{Path: "b", Language: c.b, Src: []byte("\n" + strings.ReplaceAll(c.src, c.from, c.to))})
		n := strings.Count(c.src, "\n")
		if want := []Piece{{"a", 1, n}, {"b", 2, n + 1}}; !reflect.DeepEqual(got.Pieces, want) {
			t.Errorf("%s: pieces %v, want %v", c.a, got.Pieces, want)
		}
	}
	// The same words in two languages that share none are no repeat.
	none(t, File{Path: "a", Language: "c", Src: []byte(tsLoad)}, File{Path: "b", Language: "java", Src: []byte(tsLoad)})
}

func TestClones_ShortErrorHandling(t *testing.T) {
	step := func(name string, calls ...string) string {
		s := "func " + name + "(ctx context.Context) error {\n"
		for _, c := range calls {
			s += "\tif err := " + c + "; err != nil {\n\t\treturn fmt.Errorf(\"" + c[:3] + ": %w\", err)\n\t}\n"
		}
		return s + "\treturn nil\n}\n"
	}
	none(t, goFile("a.go", step("start", "open(ctx)", "s.read()")), goFile("b.go", step("stop", "close(ctx)", "s.write()")))
	// However many of them there are in a row.
	none(t, goFile("a.go", step("start", slices.Repeat([]string{"open(ctx)"}, 12)...)),
		goFile("b.go", step("stop", slices.Repeat([]string{"close(ctx)"}, 12)...)))
}

func TestClones_TwoDictionaries(t *testing.T) {
	dictionary := func(line, word string) string {
		var s strings.Builder
		for i := range 80 {
			fmt.Fprintf(&s, line+"\n", i, word)
		}
		return s.String()
	}
	for _, c := range []struct{ language, before, line, after string }{
		{"typescript", "export const words = {\n", "  'key.%d': '%s',", "}\n"},
		{"typescript", "export const words = {\n", "  key%d: '%s',", "}\n"},
		{"go", "package p\n\nvar words = map[string]string{\n", "\t\"key.%d\": \"%s\",", "}\n"},
		{"python", "WORDS = {\n", "    'key.%d': '%s',", "}\n"},
		{"php", "<?php\nreturn [\n", "  'key.%d' => '%s',", "];\n"},
		{"ruby", "WORDS = {\n", "  'key.%d' => '%s',", "}\n"},
	} {
		none(t, File{Path: "en", Language: c.language, Src: []byte(c.before + dictionary(c.line, "word") + c.after)},
			File{Path: "ru", Language: c.language, Src: []byte(c.before + dictionary(c.line, "слово") + c.after)})
	}
}

func TestClones_TableOfCases(t *testing.T) {
	table := func(name, row string) string {
		return "func " + name + "() {\n\tfor _, c := range []struct{ in string; n int; ok bool }{\n" +
			strings.Repeat("\t\t"+row+",\n", 30) + "\t} {\n\t\t" + name + "2(c)\n\t}\n}\n"
	}
	none(t, goFile("a.go", table("a", `{"one", 1, true}`)), goFile("b.go", table("b", `{"two", 2, false}`)))
	none(t, goFile("a.go", table("a", `{in: "one", n: 1, ok: true}`)), goFile("b.go", table("b", `{in: "two", n: 2, ok: false}`)))

	// Names in a list say no more than values do.
	none(t, goFile("a.go", "type A struct {\n"+strings.Repeat("\tName string\n", 60)+"}\n"),
		goFile("b.go", "type B struct {\n"+strings.Repeat("\tCount int\n", 60)+"}\n"))
	none(t, goFile("a.go", "func a() {\n"+strings.Repeat("\tmux.Handle(\"/one\", s.one)\n", 30)+"}\n"),
		goFile("b.go", "func b() {\n"+strings.Repeat("\troot.Add(\"two\", c.two)\n", 30)+"}\n"))

	// Nor do functions that only wrap a value each.
	wrapped := func(value string) string {
		return strings.Repeat("func f() Tool {\n\treturn Tool{\n\t\tKind: \"x\",\n\t\tDef: Def{\n\t\t\tName: \""+value+"\",\n\t\t\tText: text(\"1\"),\n\t\t},\n\t}\n}\n\n", 8)
	}
	none(t, goFile("a.go", wrapped("one")), goFile("b.go", wrapped("two")))

	var imports strings.Builder
	for i := range 60 {
		fmt.Fprintf(&imports, "import { a%d, b%d } from './m%d'\n", i, i, i)
	}
	none(t, File{Path: "a.ts", Language: "typescript", Src: []byte(imports.String())},
		File{Path: "b.ts", Language: "typescript", Src: []byte(imports.String())})
}

func TestClones_ThreeCopiesAreOne(t *testing.T) {
	got := one(t, goFile("c.go", goSum), goFile("a.go", other, goRenamed), goFile("b.go", goSum, other))
	if want := []Piece{{"a.go", 7, 25}, {"b.go", 5, 24}, {"c.go", 5, 24}}; !reflect.DeepEqual(got.Pieces, want) {
		t.Errorf("pieces %v, want %v", got.Pieces, want)
	}

	// Two of them have more in common than the third: that is a second repeat,
	// and each names the copies it is about.
	more := strings.NewReplacer("total", "again", "+=", "-=", "||", "&&").Replace(goSum)
	found, _ := find(t, goFile("a.go", goSum, more), goFile("b.go", goSum, more), goFile("c.go", goSum))
	var copies []int
	for _, c := range found {
		copies = append(copies, len(c.Pieces))
	}
	slices.Sort(copies)
	if !reflect.DeepEqual(copies, []int{2, 3}) {
		t.Errorf("found %+v", found)
	}
}

func TestClones_InsideOneFile(t *testing.T) {
	got := one(t, goFile("a.go", goSum, goRenamed))
	if want := []Piece{{"a.go", 5, 24}, {"a.go", 26, 44}}; !reflect.DeepEqual(got.Pieces, want) {
		t.Errorf("pieces %v, want %v", got.Pieces, want)
	}
}

// What stands below the copies is no part of them: they keep their lines and
// their print, whatever is written there.
func TestClones_WhatFollowsChangesNothing(t *testing.T) {
	short := strings.Replace(goSum, "\t\tif seen[order.Name] {\n\t\t\tcontinue\n\t\t}\n", "", 1)
	shorter := strings.Replace(short, " || order.Name == \"\"", "", 1)
	for _, c := range []struct {
		language, before, copy string
		after                  []string
	}{
		{"go", "package p\n\n", goSum, []string{"func (s *S) c() {}\n", "func total() {}\n", "var x = 1\n"}},
		{"go", "package p\n\n", short, []string{"func (s *S) c() {}\n", "func total(orders []Order) {}\n"}},
		{"go", "package p\n\n", shorter, []string{"func (s *S) c() {}\n", "func total(orders []Order) {}\n"}},
		{"typescript", "", tsLoad, []string{"export async function c() {}\n", "export async function load(url) { let last = 1 }\n"}},
		{"python", "", pyRead, []string{"def c():\n    pass\n", "def read(path, limit):\n    rows = {}\n"}},
	} {
		n := strings.Count(c.copy, "\n")
		file := func(path, src string) File {
			return File{Path: path, Language: c.language, Src: []byte(c.before + src)}
		}
		want := one(t, file("a", c.copy), file("b", c.copy))
		first := strings.Count(c.before, "\n") + 1
		for copies := 2; copies <= 3; copies++ {
			var pieces []Piece
			for i := range copies {
				start := first + i*(n+1)
				pieces = append(pieces, Piece{"a", start, start + n - 1})
			}
			for _, after := range append(c.after, "") {
				found, _ := find(t, file("a", strings.Repeat(c.copy+"\n", copies)+after))
				if len(found) != 1 || !reflect.DeepEqual(found[0].Pieces, pieces) || found[0].Print != want.Print || found[0].Lines != want.Lines {
					t.Errorf("%s, %d words, %d copies, then %q:\n got  %+v\n want %v %s", c.language, want.Words, copies, after, found, pieces, want.Print)
				}
			}
		}
	}
}

// Where a line stands in Python is part of what it says.
func TestClones_PythonIndentation(t *testing.T) {
	body := strings.Repeat("        total += a.size * b\n        if total > c:\n            total = d(total, c)\n", 1) +
		"        while total < e(a, b):\n            total -= f[a.name]\n        g(a.name, total, c)\n" +
		"        h.append({'x': a.x + 1, 'y': a.y - 1})\n        k = [m for m in h if m['x'] > b]\n        n(k, h, total)\n        o = p(k) or q(h) or total\n"
	in := "def f(z, b, c):\n    total = 0\n    for a in z:\n" + body + "        r(o)\n        s(o)\n    return total\n"
	out := strings.Replace(in, "        s(o)\n", "    s(o)\n", 1)
	a, b := File{Path: "a.py", Language: "python", Src: []byte(in)}, File{Path: "b.py", Language: "python", Src: []byte(out)}
	whole := one(t, a, File{Path: "c.py", Language: "python", Src: []byte(in)})
	if whole.Pieces[0].Line != 1 || whole.Pieces[0].EndLine != strings.Count(in, "\n") {
		t.Fatalf("the same text: %+v", whole)
	}
	if found, _ := find(t, a, b); len(found) != 0 && found[0].Print == whole.Print {
		t.Errorf("a statement in the loop and after it: %+v", found)
	}
}

func TestClones_OverlappingWindowsMerge(t *testing.T) {
	inner := goSum[strings.Index(goSum, "\tsum, seen"):strings.LastIndex(goSum, "}")]
	long := various(7)
	got := one(t, goFile("a.go", long), goFile("b.go", other, long))
	n := strings.Count(long, "\n")
	if want := []Piece{{"a.go", 5, 4 + n}, {"b.go", 7, 6 + n}}; !reflect.DeepEqual(got.Pieces, want) {
		t.Errorf("pieces %v, want %v", got.Pieces, want)
	}

	// Only a part of two functions is the same: whole statements of it.
	got = one(t, goFile("a.go", "func a(x int) int {\n\tprepare(x)\n"+inner+"}\n"), goFile("b.go", "func b() (int, error) {\n\tlog()\n\tgo run()\n"+inner+"}\n"))
	n = strings.Count(inner, "\n")
	if want := []Piece{{"a.go", 7, 6 + n}, {"b.go", 8, 7 + n}}; !reflect.DeepEqual(got.Pieces, want) {
		t.Errorf("a part: pieces %v, want %v", got.Pieces, want)
	}
}

func TestClones_PrintIsTheText(t *testing.T) {
	first := one(t, goFile("a.go", goSum), goFile("b.go", goSum))
	moved := one(t, goFile("z/other.go", "type T struct{ a int }\n", goRenamed, "func f() {}\n"), goFile("b.go", other, other, goSum, "var y int\n"))
	if first.Print != moved.Print {
		t.Errorf("moved: %s, then %s", first.Print, moved.Print)
	}
	if changed := one(t, goFile("a.go", strings.Replace(goSum, "||", "&&", 1)), goFile("b.go", strings.Replace(goSum, "||", "&&", 1))); changed.Print == first.Print {
		t.Error("another text has the same print")
	}
}

func TestClones_OrderOfTheFilesIsNothing(t *testing.T) {
	files := []File{goFile("a.go", goSum, goRenamed), goFile("b.go", goSum), {Path: "c.ts", Language: "typescript", Src: []byte(tsLoad)}, {Path: "d.ts", Language: "typescript", Src: []byte(tsLoad)}}
	want, _ := find(t, files...)
	slices.Reverse(files)
	if got, _ := find(t, files...); !reflect.DeepEqual(got, want) || len(got) != 2 {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestClones_LargeTreeEnds(t *testing.T) {
	if testing.Short() {
		t.Skip("long")
	}
	// 5000 files of 200 lines: most of the text is the same in all.
	body := strings.Repeat(goSum+"\n", 9)
	common := Collect(goFile("common.go", body))
	started := time.Now()
	all := make([]Facts, 5000)
	for i := range all {
		all[i] = common
		all[i].Path = fmt.Sprintf("d%d/f%d.go", i%70, i)
	}
	_, partial, err := Join(t.Context(), all)
	if err != nil || !partial {
		t.Errorf("partial %v, %v", partial, err)
	}
	t.Logf("the same everywhere: %v", time.Since(started))

	// The same number with 25 copies of each text.
	started = time.Now()
	for i := range all {
		if i%25 == 0 {
			all[i] = Collect(goFile("", various(i)))
		} else {
			all[i] = all[i-1]
		}
		all[i].Path = fmt.Sprintf("d%d/f%d.go", i%70, i)
	}
	found, _, err := Join(t.Context(), all)
	if err != nil || len(found) < 200 {
		t.Errorf("found %d, %v", len(found), err)
	}
	t.Logf("25 copies of each: %d found, %v", len(found), time.Since(started))
}

// various is about 200 lines that differ from one n to the next.
func various(n int) string {
	ops := []string{"+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>"}
	var s strings.Builder
	x := uint32(n*2654435761 + 1)
	next := func(most uint32) int {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		return int(x % most)
	}
	for f := range 10 {
		fmt.Fprintf(&s, "func f%d(a, b int) int {\n", f)
		for range 6 {
			fmt.Fprintf(&s, "\tif a %s b %s 1 > 0 {\n\t\ta = b %s call(a)\n\t}\n", ops[next(10)], ops[next(10)], ops[next(10)])
		}
		s.WriteString("\treturn a\n}\n")
	}
	return s.String()
}

func TestClones_MoreThanFiftyIsPartial(t *testing.T) {
	var files []File
	for i := range 60 {
		files = append(files, goFile(fmt.Sprintf("f%02d.go", i), goSum))
	}
	if _, partial := find(t, files...); !partial {
		t.Error("what was passed over is not said")
	}
	// A dictionary would not be told of anyway, however many there are.
	var words []File
	for i := range 60 {
		words = append(words, File{Path: fmt.Sprintf("w%02d.ts", i), Language: "typescript",
			Src: []byte("export const words = {\n" + strings.Repeat("  open: 'Open',\n", 80) + "}\n")})
	}
	none(t, words...)
	none(t, goFile("a.go", "type A struct {\n"+strings.Repeat("\tName string\n", 3000)+"}\n"))
	if c := one(t, files[:50]...); len(c.Pieces) != 50 {
		t.Errorf("%d pieces of 50", len(c.Pieces))
	}
}

func TestCollect_KeepsNoSource(t *testing.T) {
	facts := Collect(goFile("a.go", goSum))
	if facts.Unread != "" {
		t.Fatal(facts.Unread)
	}
	var walk func(v reflect.Value, where string)
	walk = func(v reflect.Value, where string) {
		switch v.Kind() {
		case reflect.String:
			if s := v.String(); s != "" && where != ".Path" {
				t.Errorf("%s holds the text %q", where, s)
			}
		case reflect.Struct:
			for i := range v.NumField() {
				walk(v.Field(i), where+"."+v.Type().Field(i).Name)
			}
		case reflect.Slice, reflect.Array:
			if v.Type().Elem().Kind() == reflect.Uint8 {
				t.Errorf("%s holds bytes", where)
			}
			for i := range v.Len() {
				walk(v.Index(i), where+"[]")
			}
		case reflect.Pointer, reflect.Map, reflect.Interface, reflect.Func, reflect.Chan, reflect.UnsafePointer:
			t.Errorf("%s is a %s: it may lead to the source", where, v.Kind())
		}
	}
	walk(reflect.ValueOf(facts), "")
}

func TestCollect_WhatWasNotReadIsSaid(t *testing.T) {
	for name, f := range map[string]File{
		"no such language": {Path: "a", Language: "cobol", Src: []byte("x")},
		"no grammar here":  {Path: "a", Language: "css", Src: []byte("a{}")},
		"too large":        {Path: "a", Language: "go", Src: make([]byte, mostSource+1)},
	} {
		facts := Collect(f)
		if facts.Unread == "" || facts.Path != "a" {
			t.Errorf("%s: %+v", name, facts)
		}
		if found, partial, err := Join(t.Context(), []Facts{facts}); len(found) != 0 || !partial || err != nil {
			t.Errorf("%s: %v, partial %v, %v", name, found, partial, err)
		}
	}
	if found, partial, err := Join(t.Context(), nil); found != nil || partial || err != nil {
		t.Errorf("nothing: %v, %v, %v", found, partial, err)
	}
	none(t, File{Path: "a.go", Language: "go"}, File{Path: "b.go", Language: "go", Src: []byte("\x00\xff{{{ func")})
}

func TestCollect_DeepNestingEnds(t *testing.T) {
	for _, src := range []string{
		"package p\nvar x = " + strings.Repeat("(", 200_000),
		"package p\nvar x = " + strings.Repeat("[]int{", 50_000) + strings.Repeat("}", 50_000),
		"package p\n" + strings.Repeat("x\n", 300_000),
	} {
		started := time.Now()
		facts := Collect(File{Path: "a.go", Language: "go", Src: []byte(src)})
		if d := time.Since(started); d > time.Minute {
			t.Errorf("%v for %q…", d, src[:30])
		}
		if _, _, err := Join(t.Context(), []Facts{facts, facts}); err != nil {
			t.Error(err)
		}
	}
}

func TestJoin_StopsWhenTold(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	facts := Collect(goFile("a.go", goSum))
	if _, _, err := Join(ctx, []Facts{facts, facts}); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func FuzzCollect(f *testing.F) {
	f.Add(goSum, goRenamed)
	f.Add("func a() {", "{[(`")
	f.Fuzz(func(t *testing.T, a, b string) {
		var all []Facts
		for i, src := range []string{a, b, a} {
			all = append(all, Collect(File{Path: fmt.Sprint(i), Language: "go", Src: []byte(src)}))
		}
		found, _, err := Join(t.Context(), all)
		if err != nil {
			t.Error(err)
		}
		for _, c := range found {
			if len(c.Pieces) < 2 || c.Lines < leastLines || c.Words < leastWords {
				t.Errorf("found %+v", c)
			}
		}
	})
}
