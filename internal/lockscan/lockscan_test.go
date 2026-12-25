package lockscan

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// scan reads files given as path, source, path, source.
func scan(t testing.TB, files ...string) []Spot {
	t.Helper()
	all := []Facts{Module("go.mod", []byte("module example.com/x\n"))}
	for i := 0; i < len(files); i += 2 {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, files[i], files[i+1], parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, Collect(files[i], fset, f))
	}
	return Join(all)
}

const types = `package p

import "sync"

type A struct { mu sync.Mutex; b *B; n int }
type B struct { mu sync.RWMutex; a *A }
type E struct { sync.Mutex; n int }
type Two struct { first, second sync.Mutex; next *Two }

`

func brief(spots []Spot) string {
	var out []string
	for _, s := range spots {
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s %s %s %s", s.Kind, s.Func, s.First, s.Second)))
	}
	return strings.Join(out, "; ")
}

func TestJoin_Order(t *testing.T) {
	const ab = "func (a *A) one() { a.mu.Lock(); defer a.mu.Unlock(); a.b.mu.Lock(); a.b.mu.Unlock() }\n"
	for _, c := range []struct{ name, src, want string }{
		{"both orders", ab + "func (b *B) two() { b.mu.Lock(); defer b.mu.Unlock(); b.a.mu.Lock(); b.a.mu.Unlock() }",
			"lock_order A.one A.mu B.mu"},
		{"through one call", ab + "func (b *B) two() { b.mu.Lock(); defer b.mu.Unlock(); b.a.touch() }\nfunc (a *A) touch() { a.mu.Lock(); a.n++; a.mu.Unlock() }",
			"lock_order A.one A.mu B.mu"},
		{"through a function", ab + "func two(b *B) { b.mu.Lock(); defer b.mu.Unlock(); touch(b.a) }\nfunc touch(a *A) { a.mu.Lock(); a.n++; a.mu.Unlock() }",
			"lock_order A.one A.mu B.mu"},
		{"variables of the package", "var x, y sync.Mutex\nfunc one() { x.Lock(); y.Lock(); y.Unlock(); x.Unlock() }\nfunc two() { y.Lock(); x.Lock(); x.Unlock(); y.Unlock() }",
			"lock_order one x y"},
		{"two of one value", "func (v *Two) f() { v.first.Lock(); v.second.Lock(); v.second.Unlock(); v.first.Unlock() }\nfunc (v *Two) g() { v.second.Lock(); v.first.Lock(); v.first.Unlock(); v.second.Unlock() }",
			"lock_order Two.f Two.first Two.second"},
		{"embedded", "func f(e *E, a *A) { e.Lock(); a.mu.Lock(); a.mu.Unlock(); e.Unlock() }\nfunc g(e *E, a *A) { a.mu.Lock(); e.Lock(); e.Unlock(); a.mu.Unlock() }",
			"lock_order f E.Mutex A.mu"},
		{"values made here", "func f() { a, b := &A{}, new(B); a.mu.Lock(); b.mu.Lock(); b.mu.Unlock(); a.mu.Unlock() }\nfunc g() { a, b := newA(), B{}; b.mu.Lock(); a.mu.Lock(); a.mu.Unlock(); b.mu.Unlock() }\nfunc newA() *A { return nil }",
			"lock_order f A.mu B.mu"},
		{"in the elements of a list", "type L struct { mu sync.Mutex; all []*A }\nfunc (l *L) f() { l.mu.Lock(); for _, a := range l.all { a.mu.Lock(); a.mu.Unlock() }; l.mu.Unlock() }\nfunc g(l *L) { x := l.all[0]; x.mu.Lock(); l.mu.Lock(); l.mu.Unlock(); x.mu.Unlock() }",
			"lock_order L.f L.mu A.mu"},

		{"one order", ab + "func (b *B) two() { b.a.mu.Lock(); b.mu.Lock(); b.mu.Unlock(); b.a.mu.Unlock() }", ""},
		{"let go before the second", ab + "func (b *B) two() { b.mu.Lock(); a := b.a; b.mu.Unlock(); a.mu.Lock(); a.mu.Unlock() }", ""},
		{"let go in each branch", ab + "func (b *B) two(x bool) { b.mu.Lock(); if x { b.mu.Unlock() } else { b.mu.Unlock() }; b.a.mu.Lock(); b.a.mu.Unlock() }", ""},
		{"maybe let go", ab + "func (b *B) two(x bool) { b.mu.Lock(); if x { b.mu.Unlock() }; b.a.mu.Lock(); b.a.mu.Unlock(); if !x { b.mu.Unlock() } }", ""},
		{"let go in a loop", ab + "func (b *B) two(x bool) { b.mu.Lock(); for x { b.mu.Unlock(); b.a.mu.Lock(); b.a.mu.Unlock(); b.mu.Lock() }; b.mu.Unlock() }", ""},
		{"two values of one type", "func f(x, y *A) { x.mu.Lock(); y.mu.Lock(); y.mu.Unlock(); x.mu.Unlock() }\nfunc g(x, y *A) { y.mu.Lock(); x.mu.Lock(); x.mu.Unlock(); y.mu.Unlock() }", ""},
		{"two values of one type with two locks", "func f(x, y *Two) { x.first.Lock(); y.second.Lock(); y.second.Unlock(); x.first.Unlock() }\nfunc g(x, y *Two) { x.second.Lock(); y.first.Lock(); y.first.Unlock(); x.second.Unlock() }", ""},
		{"the next one of a list through a call", "func (v *Two) f() { v.first.Lock(); v.next.g(); v.first.Unlock() }\nfunc (v *Two) g() { v.second.Lock(); v.second.Unlock() }\nfunc (v *Two) h() { v.second.Lock(); v.first.Lock(); v.first.Unlock(); v.second.Unlock() }", ""},
		{"readers do not wait for readers", "func f(a *A, b *B) { b.mu.RLock(); a.mu.Lock(); a.mu.Unlock(); b.mu.RUnlock() }\nfunc g(a *A, b *B) { a.mu.Lock(); b.mu.RLock(); b.mu.RUnlock(); a.mu.Unlock() }", ""},
		{"one more lock around both", "var all sync.Mutex\nfunc f(a *A, b *B) { all.Lock(); defer all.Unlock(); b.mu.Lock(); a.mu.Lock(); a.mu.Unlock(); b.mu.Unlock() }\nfunc g(a *A, b *B) { all.Lock(); defer all.Unlock(); a.mu.Lock(); b.mu.Lock(); b.mu.Unlock(); a.mu.Unlock() }", ""},
		{"another goroutine", ab + "func (b *B) two() { b.mu.Lock(); defer b.mu.Unlock(); go b.a.touch(); go func() { b.a.mu.Lock(); b.a.mu.Unlock() }() }\nfunc (a *A) touch() { a.mu.Lock(); a.n++; a.mu.Unlock() }", ""},
		{"two calls away", ab + "func (b *B) two() { b.mu.Lock(); defer b.mu.Unlock(); mid(b) }\nfunc mid(b *B) { b.a.touch() }\nfunc (a *A) touch() { a.mu.Lock(); a.n++; a.mu.Unlock() }", ""},
		{"a type nobody told", ab + "func two(b *B, a any) { b.mu.Lock(); defer b.mu.Unlock(); a.(interface{ Lock() }).Lock(); other.mu.Lock() }", ""},
		{"a lock of their own that is no mutex", "type F struct { n int }\nfunc (f *F) Lock() {}\nfunc (f *F) Unlock() {}\nfunc f(x *F, a *A) { x.Lock(); a.mu.Lock(); a.mu.Unlock(); x.Unlock() }\nfunc g(x *F, a *A) { a.mu.Lock(); x.Lock(); x.Unlock(); a.mu.Unlock() }", ""},
		{"pointers may lead to one mutex", "type P struct { mu *sync.Mutex }\nfunc f(p *P, a *A) { p.mu.Lock(); a.mu.Lock(); a.mu.Unlock(); p.mu.Unlock() }\nfunc g(p *P, a *A) { a.mu.Lock(); p.mu.Lock(); p.mu.Unlock(); a.mu.Unlock() }", ""},
		{"a name that hides another", "func f(x *A, b *B) { x.mu.Lock(); { x := b; x.mu.Lock(); x.mu.Unlock() }; x.mu.Unlock() }\nfunc g(x *B, y string) { x.mu.Lock(); { x := y; x.mu.Lock() }; x.mu.Unlock() }", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := brief(scan(t, "p/p.go", types+c.src)); got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestJoin_Kept(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"one way out", "func (a *A) f(x bool) int { a.mu.Lock(); if x { return 0 }; a.mu.Unlock(); return 1 }", "lock_kept A.f A.mu"},
		{"the end", "func (a *A) f(x bool) { a.mu.Lock(); if x { a.mu.Unlock(); return }; a.n++ }", "lock_kept A.f A.mu"},
		{"never let go", "func (a *A) f() { a.mu.Lock(); a.n++ }", "lock_kept A.f A.mu"},
		{"a reader", "func (b *B) f(x bool) { b.mu.RLock(); if x { return }; b.mu.RUnlock() }", "lock_kept B.f B.mu"},
		{"one case", "func (a *A) f(x int) { a.mu.Lock(); switch x { case 1: a.mu.Unlock(); case 2: return; default: a.mu.Unlock() } }", "lock_kept A.f A.mu"},
		{"in a loop", "func (a *A) f(xs []int) { for _, x := range xs { a.mu.Lock(); if x > 0 { return }; a.mu.Unlock() } }", "lock_kept A.f A.mu"},
		{"a lock of the function", "func f(x bool) { var mu sync.Mutex; mu.Lock(); if x { return }; mu.Unlock() }", "lock_kept f mu"},
		{"in a function without a name", "func f(a *A, x bool) { go func() { a.mu.Lock(); if x { return }; a.mu.Unlock() }() }", "lock_kept f A.mu"},
		{"through another name", "func (a *A) f(x bool) { mu := &a.mu; mu.Lock(); if x { return }; a.mu.Unlock() }", "lock_kept A.f A.mu"},

		{"defer", "func (a *A) f(x bool) int { a.mu.Lock(); defer a.mu.Unlock(); if x { return 0 }; return 1 }", ""},
		{"defer first", "func (a *A) f() int { defer a.mu.Unlock(); a.mu.Lock(); return 1 }", ""},
		{"defer of a function", "func (a *A) f() int { a.mu.Lock(); defer func() { a.n = 0; a.mu.Unlock() }(); return 1 }", ""},
		{"let go in each branch", "func (a *A) f(x bool) int { a.mu.Lock(); if x { a.mu.Unlock(); return 0 } else { a.n++; a.mu.Unlock() }; return 1 }", ""},
		{"each case", "func (a *A) f(x int, c chan int) { a.mu.Lock(); select { case <-c: a.mu.Unlock(); return; default: a.mu.Unlock() } }", ""},
		{"gives the lock away", "func (a *A) f() *A { a.mu.Lock(); return a }", ""},
		{"gives away the mutex", "func (a *A) f() *sync.Mutex { a.mu.Lock(); return &a.mu }", ""},
		{"gives the letting go away", "func (a *A) f() func() { a.mu.Lock(); return a.mu.Unlock }", ""},
		{"gives a function away that lets go", "func (a *A) f() func() { a.mu.Lock(); return func() { a.n = 0; a.mu.Unlock() } }", ""},
		{"another function lets go", "func (a *A) begin() { a.mu.Lock() }\nfunc (a *A) end() { a.mu.Unlock() }", ""},
		{"its name says so", "func (a *A) lockAll() { a.mu.Lock() }", ""},
		{"a goroutine lets go", "func (a *A) f() { a.mu.Lock(); go func() { a.mu.Unlock() }() }", ""},
		{"handed to somebody", "func (a *A) f(t interface{ Cleanup(func()) }) { a.mu.Lock(); t.Cleanup(a.mu.Unlock) }", ""},
		{"the program ends", "func (a *A) f(x bool) { a.mu.Lock(); if x { panic(1) }; if a.n > 1 { os.Exit(1) }; if a.n > 2 { log.Fatalf(\"\") }; a.mu.Unlock() }", ""},
		{"only when asked", "func (a *A) f(x bool) { if x { a.mu.Lock() }; a.n++; if x { a.mu.Unlock() } }", ""},
		{"asks before", "func (a *A) f() bool { if !a.mu.TryLock() { return false }; a.mu.Unlock(); return true }", ""},
		{"loop that ends inside", "func (a *A) f() { for { a.mu.Lock(); if a.n > 0 { a.mu.Unlock(); break }; a.mu.Unlock() } }", ""},
		{"loop left with the lock", "func (a *A) f() { for { a.mu.Lock(); if a.n > 0 { break }; a.mu.Unlock() }; a.mu.Unlock() }", ""},
		{"a loop that waits", "func (a *A) f() { a.mu.Lock(); for a.n > 0 { a.mu.Unlock(); wait(); a.mu.Lock() }; a.mu.Unlock() }", ""},
		{"a labelled loop", "func (a *A) f(c chan int) { a.mu.Lock(); out: for { select { case <-c: break out; default: continue out } }; a.mu.Unlock() }", ""},
		{"hand over hand", "func f(v *Two) { v.first.Lock(); for v.next != nil { n := v.next; n.first.Lock(); v.first.Unlock(); v = n }; v.first.Unlock() }", ""},
		{"goto", "func (a *A) f(x bool) { a.mu.Lock(); if x { goto end }; a.n++; end: a.mu.Unlock() }", ""},
		{"lets go of the caller's for a while", "func (a *A) f() { a.mu.Unlock(); wait(); a.mu.Lock() }", ""},
		{"lets go of the caller's for a while, in a function without a name", "func (a *A) f() { a.mu.Lock(); defer a.mu.Unlock(); func() { a.mu.Unlock(); defer func() { a.mu.Lock() }(); wait() }() }", ""},
		{"takes the caller's for writing", "func (b *B) f() { b.mu.RLock(); defer b.mu.RUnlock(); func() { b.mu.RUnlock(); b.mu.Lock(); defer func() { b.mu.Unlock(); b.mu.RLock() }(); if b.a == nil { return }; wait() }() }", ""},
		{"not a mutex", "type F struct{}\nfunc (f *F) Lock() {}\nfunc f(x *F, y any) { x.Lock(); y.Lock() }", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := brief(scan(t, "p/p.go", types+c.src)); got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestJoin_PlacesAndFiles(t *testing.T) {
	files := []string{
		"m/a/types.go", types,
		"m/a/one.go", "package p\n\nfunc (a *A) one() {\n\ta.mu.Lock()\n\ta.b.mu.Lock()\n\ta.b.mu.Unlock()\n\ta.mu.Unlock()\n}\n",
		"m/a/two.go", "package p\n\nfunc (b *B) two() {\n\tb.mu.Lock()\n\tb.a.touch()\n\tb.mu.Unlock()\n}\n",
		"m/a/touch.go", "package p\n\nfunc (a *A) touch() {\n\ta.mu.Lock()\n\tif a.n > 0 {\n\t\treturn\n\t}\n\ta.mu.Unlock()\n}\n",
	}
	want := []Spot{
		{Kind: "lock_order", File: "m/a/one.go", Func: "A.one", First: "A.mu", Second: "B.mu", Line: 5, OtherFile: "m/a/two.go", OtherLine: 5},
		{Kind: "lock_kept", File: "m/a/touch.go", Func: "A.touch", First: "A.mu", Line: 6, OtherFile: "m/a/touch.go", OtherLine: 4},
	}
	got := scan(t, files...)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	// The order of the files changes nothing.
	files = append(files[6:], files[:6]...)
	if again := scan(t, files...); !reflect.DeepEqual(again, want) {
		t.Errorf("in another order: %+v", again)
	}
}

func TestJoin_OtherPackages(t *testing.T) {
	store := "package store\nimport \"sync\"\ntype S struct { Mu sync.Mutex }\nfunc (s *S) Put() { s.Mu.Lock(); s.Mu.Unlock() }\nfunc Same(s *S, f *Same2) { s.Mu.Lock(); f.mu.Lock(); f.mu.Unlock(); s.Mu.Unlock() }\ntype Same2 struct { mu sync.Mutex }\n"
	user := "package user\nimport (\n\"sync\"\nst \"example.com/x/store\"\n)\ntype U struct { mu sync.Mutex; s *st.S }\nfunc (u *U) f() { u.mu.Lock(); u.s.Put(); u.mu.Unlock() }\nfunc (u *U) g() { u.s.Mu.Lock(); u.mu.Lock(); u.mu.Unlock(); u.s.Mu.Unlock() }\n"
	if got := brief(scan(t, "store/s.go", store, "user/u.go", user)); got != "lock_order U.f U.mu S.Mu" {
		t.Errorf("got %q", got)
	}
	// Types of the same name in two packages are two types.
	a := types + "func (a *A) one() { a.mu.Lock(); a.b.mu.Lock(); a.b.mu.Unlock(); a.mu.Unlock() }"
	b := types + "func (b *B) two() { b.mu.Lock(); b.a.mu.Lock(); b.a.mu.Unlock(); b.mu.Unlock() }"
	if got := scan(t, "x/p.go", a, "y/p.go", b); len(got) != 0 {
		t.Errorf("two packages: %+v", got)
	}
	// A type that is there twice, for two systems, tells nothing when they differ.
	other := "package p\ntype A struct { mu int }\n"
	if got := scan(t, "x/p.go", a+"\nfunc (b *B) two() { b.mu.Lock(); b.a.mu.Lock(); b.a.mu.Unlock(); b.mu.Unlock() }", "x/q.go", other); len(got) != 0 {
		t.Errorf("a type that is there twice: %+v", got)
	}
}

func TestCollect_BrokenAndEmpty(t *testing.T) {
	for _, src := range []string{"", "package", "package p\nfunc (", "package p\nfunc (a *A) f() { a.mu.Lock(; if { } for { x := }", "package p\ntype T struct { sync. }\nfunc (T) f( { T.Lock() }"} {
		fset := token.NewFileSet()
		f, _ := parser.ParseFile(fset, "x.go", src, parser.SkipObjectResolution)
		Join([]Facts{Collect("x.go", fset, f), {}})
	}
	Join([]Facts{Collect("x.go", nil, nil), Collect("x.go", token.NewFileSet(), &ast.File{})})
	if got := Join(nil); len(got) != 0 {
		t.Errorf("nothing gives %v", got)
	}
}

// TestCollect_WorkGrowsWithTheFile counts steps, not time: of a file twice as
// large there are about twice as many, however it is nested.
func TestCollect_WorkGrowsWithTheFile(t *testing.T) {
	shapes := map[string]func(n int) string{
		"nested loops": func(n int) string {
			return strings.Repeat("for {\na.mu.Lock()\n", n) + strings.Repeat("a.mu.Unlock()\n}\n", n)
		},
		"nested branches": func(n int) string {
			return "a.mu.Lock()\n" + strings.Repeat("if x {\na.b.mu.Lock()\n", n) + strings.Repeat("}\n", n)
		},
		"nested functions": func(n int) string {
			return strings.Repeat("func() {\na.mu.Lock()\n", n) + strings.Repeat("}()\n", n)
		},
		"many locks": func(n int) string {
			var b strings.Builder
			for i := range n {
				fmt.Fprintf(&b, "var m%d sync.Mutex\nm%d.Lock()\nif x { a.f() }\n", i, i)
			}
			return b.String()
		},
		"a name of a name": func(n int) string {
			return "y := a\n" + strings.Repeat("y = y.b.a\nz := y.b\nz.mu.Lock()\nz.mu.Unlock()\n", n)
		},
		"structs in structs": func(n int) string {
			names := strings.Repeat("x, ", n/500)
			return "a.mu.Lock()\n}\nvar v " + strings.Repeat("struct { "+names+"y ", 6) + "int" + strings.Repeat(" }", 6) + "\nfunc g() {\n"
		},
		"a long expression": func(n int) string {
			return "a" + strings.Repeat(".f().b.a", n) + ".mu.Lock()\n"
		},
	}
	for name, shape := range shapes {
		t.Run(name, func(t *testing.T) {
			count := func(n int) int {
				fset := token.NewFileSet()
				f, err := parser.ParseFile(fset, "x.go", types+"func (a *A) f(x bool) {\n"+shape(n)+"}\n", parser.SkipObjectResolution)
				if err != nil {
					t.Fatal(err)
				}
				facts, steps := collect("x.go", fset, f)
				_, more := join([]Facts{facts})
				return steps + more
			}
			small, large := count(1000), count(4000)
			if small == 0 || large > 6*small {
				t.Errorf("%d steps for 1000, %d for 4000", small, large)
			}
		})
	}
}

func TestJoin_DoesNotChangeItsInput(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", types+"func (a *A) f() { a.mu.Lock(); a.b.mu.Lock() }", 0)
	if err != nil {
		t.Fatal(err)
	}
	all := []Facts{{Path: "z.go"}, Collect("p.go", fset, f)}
	first := Join(all)
	if all[0].Path != "z.go" || !slices.Equal(first, Join(all)) || len(first) != 2 {
		t.Errorf("%+v", first)
	}
}

func FuzzCollect(f *testing.F) {
	for _, s := range []string{
		"func (a *A) f(x bool) { a.mu.Lock(); defer func() { a.mu.Unlock() }(); for x { select {}; break }; a.b.f() }",
		"func (b *B) f() func() { l: for i, a := range b.all[0].m() { a.mu.RLock(); goto l; continue l }; return b.mu.Unlock }",
		"type L struct { L; *A; x struct { sync.Mutex }; y []map[int]*L }\nfunc f[T any](l *L) { l.x.Lock(); l.y[0][1].Lock(); switch x := l.(type) { case T: x.Lock(); fallthrough; default: } }",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		fset := token.NewFileSet()
		file, _ := parser.ParseFile(fset, "x.go", types+src, parser.SkipObjectResolution)
		facts := []Facts{Collect("x.go", fset, file)}
		if a, b := Join(facts), Join(facts); !slices.Equal(a, b) {
			t.Errorf("%v, then %v", a, b)
		}
	})
}
