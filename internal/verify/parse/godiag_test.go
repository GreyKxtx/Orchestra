package parse

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func sample(t testing.TB, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// moduleRoot is a project folder with nothing but its module's name.
func moduleRoot(t testing.TB) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("// The shop.\nmodule example.com/shop // ours\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %+v\nwant %+v", what, got, want)
	}
}

func TestDiagnostics_PathsAreOfTheProject(t *testing.T) {
	const win, unix = `D:\work\проект one`, "/home/dev/проект one"
	for _, tc := range []struct {
		root, path, want string
	}{
		{win, `calc\calc.go`, "calc/calc.go"},
		{win, `.\my files\счёт.go`, "my files/счёт.go"},
		{win, `D:\work\проект one\calc\calc.go`, "calc/calc.go"},
		{win, `d:/Work/Проект One/calc/Calc.go`, "calc/Calc.go"},
		{win, `\\?\D:\work\проект one\a.go`, "a.go"},
		{win, `..\проект one\a.go`, "a.go"},
		{win, `..\other\a.go`, ""},
		{win, `D:\work\проект one too\a.go`, ""},
		{win, `C:\work\проект one\a.go`, ""},
		{win, `C:a.go`, ""},
		{unix, "./calc/calc.go", "calc/calc.go"},
		{unix, "/home/dev/проект one/calc/calc.go", "calc/calc.go"},
		{unix, "/home/dev/Проект one/calc/calc.go", ""},
		{unix, "/usr/lib/go/src/fmt/print.go", ""},
		{unix, "calc/../../../etc/x.go", ""},
		{unix, "$WORK/b001/x.go", ""},
		{unix, "bad\xff\xfe/x.go", ""},
		{"", "calc/calc.go", "calc/calc.go"},
		{"", "/calc/calc.go", ""},
	} {
		line, col := 3, 5
		if tc.want == "" {
			line, col = 0, 0
		}
		want := []Diagnostic{{File: tc.want, Line: line, Col: col, Message: "undefined: x"}}
		same(t, "Go "+tc.path, Go(tc.path+":3:5: undefined: x\n", tc.root, 1), want)

		ts := strings.TrimSuffix(tc.path, ".go") + ".ts"
		want[0].File = strings.Replace(tc.want, ".go", ".ts", 1)
		want[0].Message = "TS2304: Cannot find name 'x'."
		same(t, "TSC "+ts, TSC(ts+"(3,5): error TS2304: Cannot find name 'x'.\n", tc.root, 2), want)
	}
}

func TestGo_BuildAndVet(t *testing.T) {
	const args = "too many arguments in call to F\n\thave (string, number)\n\twant (int)"
	same(t, "build", Go(sample(t, "go_build.txt"), `D:\work\проект one`, 1), []Diagnostic{
		{File: "bad/bad.go", Line: 6, Col: 9, Package: "example.com/shop/bad", Message: args},
		{File: "bad/bad.go", Line: 7, Col: 7, Package: "example.com/shop/bad", Message: "too many arguments in call to F\n\thave (number, number)\n\twant (int)"},
		{File: "bad/bad.go", Line: 8, Col: 1, Package: "example.com/shop/bad", Message: "missing return"},
		{File: "lib/lib.go", Line: 3, Col: 41, Package: "example.com/shop/lib", Message: "undefined: missing"},
	})
	// vet writes several packages at once, and a finding may stand under
	// another's heading: its folder says whose it is.
	same(t, "vet", Go(sample(t, "go_vet.txt"), moduleRoot(t), 1), []Diagnostic{
		{File: "lib/lib.go", Line: 3, Col: 41, Package: "example.com/shop/lib", Message: "undefined: missing"},
		{File: "vet/v.go", Line: 5, Col: 24, Package: "example.com/shop/vet", Message: `fmt.Printf format %d has arg "x" of wrong type string`},
		{File: "bad/bad.go", Line: 6, Col: 9, Package: "example.com/shop/bad", Message: args},
	})
}

func TestGo_WhatHasNoPlaceInAFile(t *testing.T) {
	for _, tc := range []struct {
		name, out string
		want      []Diagnostic
	}{
		{"an import cycle", "package example.com/a\n\timports example.com/b from a.go\n\timports example.com/a from b.go: import cycle not allowed\n",
			[]Diagnostic{{Package: "example.com/a", Message: "package example.com/a\n\timports example.com/b from a.go\n\timports example.com/a from b.go: import cycle not allowed"}}},
		{"a broken go.mod", "go: errors parsing go.mod:\ngo.mod:2: unknown directive: foo\n",
			[]Diagnostic{{File: "go.mod", Line: 2, Message: "unknown directive: foo"}}},
		{"a word of the go command", "go: downloading example.com/x v1.0.0\ngo: updates to go.mod needed; to update it:\n\tgo mod tidy\n",
			[]Diagnostic{{Message: "updates to go.mod needed; to update it:\n\tgo mod tidy"}}},
		{"a list cut by the compiler", "# p\r\na.go:1:2: undefined: x\r\na.go:1:2: too many errors\r\n# p [p.test]\r\na.go:1:2: undefined: x\r\n",
			[]Diagnostic{{File: "a.go", Line: 1, Col: 2, Package: "p", Message: "undefined: x"}}},
		{"nothing of the kind", "ok\nexit status 1\nsee https://example.com:80: it is down\n10:20: x\n", nil},
	} {
		same(t, tc.name, Go(tc.out, "", 0), tc.want)
	}
}

func TestTSC_PlainAndPretty(t *testing.T) {
	const page, other = "src/(app)/page.ts", "src/мои файлы/страница.ts"
	want := []Diagnostic{
		{File: page, Line: 1, Col: 14, Message: "TS2322: Type 'string' is not assignable to type 'number'."},
		{File: other, Line: 3, Col: 21, Message: "TS2322: Type 'string' is not assignable to type 'number'."},
		{File: other, Line: 4, Col: 16, Message: "TS2741: Property 'b' is missing in type '{}' but required in type '{ b: number; }'."},
		{File: other, Line: 5, Col: 7, Message: "TS2322: Type '{ a: { b: string; }; }' is not assignable to type 'A'.\n  The types of 'a.b' are incompatible between these types.\n    Type 'string' is not assignable to type 'number'."},
		{File: other, Line: 6, Col: 1, Message: "TS2304: Cannot find name 'missing'."},
	}
	same(t, "plain", TSC(sample(t, "tsc.txt"), "/work", 2), want)
	same(t, "pretty", TSC(sample(t, "tsc_pretty.txt"), "/work", 2), want)
	same(t, "global", TSC("error TS5023: Unknown compiler option '--nosuch'.\n", "/work", 1),
		[]Diagnostic{{Message: "TS5023: Unknown compiler option '--nosuch'."}})
}

func TestDiagnostics_AreBounded(t *testing.T) {
	long := strings.Repeat("я", 1<<20)
	for name, got := range map[string][]Diagnostic{
		"go":  Go("a.go:1:1: "+long+"\n"+strings.Repeat("\t"+long[:1000]+"\n", 1000), "", 1),
		"tsc": TSC("a.ts(1,1): error TS1: "+long+"\n"+strings.Repeat("  "+long[:1000]+"\n", 1000), "", 1),
	} {
		if len(got) != 1 || len(got[0].Message) > maxMessage || !utf8.ValidString(got[0].Message) {
			t.Errorf("%s: %d diagnostics, want one with a message of at most %d bytes", name, len(got), maxMessage)
		}
	}
	var many strings.Builder
	for i := range 5 * MaxDiagnostics {
		many.WriteString("a.go:" + strings.Repeat("1", 1+i%8) + ":" + string(rune('1'+i%9)) + ": x" + string(rune(0x400+i)) + "\n")
	}
	if got := Go(many.String(), "", 1); len(got) != MaxDiagnostics {
		t.Errorf("%d diagnostics, want %d", len(got), MaxDiagnostics)
	}
}

func FuzzDiagnostics(f *testing.F) {
	for _, name := range []string{"go_build.txt", "go_vet.txt", "tsc.txt", "tsc_pretty.txt"} {
		f.Add(sample(f, name))
	}
	f.Add("\x1b]0;title a.go:1:2: x\n\x1b[31a.go:1:2: y")
	f.Fuzz(func(t *testing.T, out string) {
		for _, d := range append(Go(out, "/work/a", 1), TSC(out, "/work/a", 1)...) {
			checkDiagnostic(t, d)
		}
	})
}

func checkDiagnostic(t *testing.T, d Diagnostic) {
	t.Helper()
	checkFile(t, d.File)
	if len(d.Message) > maxMessage || !printable(d.Message) || !printable(d.Package) || d.Line < 0 || d.Col < 0 || (d.File == "" && d.Line != 0) {
		t.Errorf("diagnostic %#v", d)
	}
}

func checkFile(t *testing.T, file string) {
	t.Helper()
	if strings.HasPrefix(file, "/") || strings.HasPrefix(file+"/", "../") || strings.Contains(file, "/../") || strings.Contains(file, `\`) || isDrive(file) || !printable(file) {
		t.Errorf("%q is no path of the project", file)
	}
}

func printable(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool {
		return r != '\n' && r != '\t' && (r < 0x20 || r >= 0x7f && r < 0xa0)
	})
}
