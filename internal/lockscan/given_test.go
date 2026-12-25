package lockscan

import (
	"fmt"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestJoin_LockGivenToAnother(t *testing.T) {
	const (
		release = "func release(m *sync.Mutex) { m.Unlock() }\n"
		locker  = "func letGo(l sync.Locker) { l.Unlock() }\n"
		order   = "func (a *A) one() { a.mu.Lock(); a.b.mu.Lock(); a.b.mu.Unlock(); a.mu.Unlock() }\n"
	)
	for _, c := range []struct{ name, src, want string }{
		{"let go at the end", release + "func (a *A) f() int { a.mu.Lock(); defer release(&a.mu); return a.n }", ""},
		{"let go in between", release + "func (a *A) f() int { a.mu.Lock(); n := a.n; release(&a.mu); return n }", ""},
		{"by another name", release + "func (a *A) f() int { mu := &a.mu; mu.Lock(); defer release(mu); return a.n }", ""},
		{"by a function nobody knows", "func (a *A) f(g func(*sync.Mutex)) int { a.mu.Lock(); g(&a.mu); return a.n }", ""},
		{"by a method", "type H struct{}\nfunc (H) done(m *sync.Mutex) { m.Unlock() }\nfunc (a *A) f(h H) int { a.mu.Lock(); defer h.done(&a.mu); return a.n }", ""},
		{"kept in a guard", "type G struct { mu *sync.Mutex }\nfunc (g G) done() { g.mu.Unlock() }\nfunc (a *A) f() int { a.mu.Lock(); g := G{&a.mu}; defer g.done(); return a.n }", ""},
		{"a struct that is a lock", locker + "func f(e *E) int { e.Lock(); defer letGo(e); return e.n }", ""},
		{"the struct", "func done(a *A) { a.mu.Unlock() }\nfunc (a *A) f() int { a.mu.Lock(); defer done(a); return a.n }", ""},
		{"not held any more", release + order + "func (b *B) two() { m := &b.a.mu; b.mu.Lock(); lend(&b.mu); m.Lock(); m.Unlock() }", ""},

		{"a struct given to who only looks", "func save(e *E) { e.n++ }\nfunc f(e *E, x bool) { e.Lock(); save(e); if x { return }; e.Unlock() }", "lock_kept f E.Mutex"},
		{"a condition", "func (a *A) f(x bool) *sync.Cond { c := sync.NewCond(&a.mu); a.mu.Lock(); if x { return c }; a.mu.Unlock(); return nil }", "lock_kept A.f A.mu"},
		{"in brackets", "func (a *A) f(x bool) { (&a.mu).Lock(); if x { return }; a.mu.Unlock() }", "lock_kept A.f A.mu"},
		{"another one", release + "func (v *Two) f() int { v.first.Lock(); v.second.Lock(); release(&v.second); return 1 }", "lock_kept Two.f Two.first"},
	} {
		if got := brief(scan(t, "p/p.go", types+c.src)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// A file may say of itself that its lines stand elsewhere.
func TestCollect_LineDirectives(t *testing.T) {
	for _, src := range []string{
		"package p\nimport \"sync\"\nvar mu sync.Mutex\n//line gen.y:900\nfunc f() {\n\tmu.Lock()\n}\n",
		"package p\nimport \"sync\"\nvar mu sync.Mutex\n/*line z.go:77:1*/\nfunc f() {\n\tmu.Lock()\n}\n",
	} {
		if got := scan(t, "p/p.go", src); len(got) != 1 || got[0].File != "p/p.go" || got[0].Line != 7 || got[0].OtherLine != 6 {
			t.Errorf("%+v", got)
		}
	}
}

func TestJoin_ForeignLibraryIsNotTheProject(t *testing.T) {
	const (
		store = "package store\nimport \"sync\"\ntype S struct { Mu sync.Mutex }\n"
		user  = "package user\nimport (\n\"sync\"\nst \"%s\"\n)\ntype U struct { mu sync.Mutex; s *st.S }\nfunc (u *U) f() { u.mu.Lock(); u.s.Mu.Lock(); u.s.Mu.Unlock(); u.mu.Unlock() }\nfunc (u *U) g() { u.s.Mu.Lock(); u.mu.Lock(); u.mu.Unlock(); u.s.Mu.Unlock() }\n"
	)
	for _, c := range []struct {
		mod, dir, path string
		found          bool
	}{
		{"module example.com/x // me\n\ngo 1.26\n", "", "example.com/x/store", true},
		{"module example.com/x\n", "", "github.com/other/lib/store", false},
		{"module \"plain\"\n", "", "plain/store", true},
		{"module example.com/x/tools\n", "tools/", "example.com/x/tools/store", true},
		{"module example.com/x/tools\n", "tools/", "example.com/x/store", false},
		{"// module example.com/x\n", "", "example.com/x/store", false},
		{"", "", "example.com/x/store", false},
	} {
		all := []Facts{Module(c.dir+"go.mod", []byte(c.mod))}
		for name, src := range map[string]string{"store/s.go": store, "user/u.go": fmt.Sprintf(user, c.path)} {
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, Collect(c.dir+name, fset, f))
		}
		if got := Join(all); (len(got) == 1) != c.found {
			t.Errorf("%q, %s: %+v", c.mod, c.path, got)
		}
	}
}

// TestJoin_WorkGrowsWithTheFile has a name of its own for each part, so that
// nothing is found again by chance.
func TestJoin_WorkGrowsWithTheFile(t *testing.T) {
	repeat := func(n int, s string) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(strings.ReplaceAll(s, "#", fmt.Sprint(i)))
		}
		return b.String()
	}
	const locks = "var h0, h1, h2, h3, h4, h5, h6, h7, h8, h9, h10, h11, h12, h13, h14, h15, h16, h17, h18, h19 sync.Mutex\n"
	thirty := repeat(20, "h#.Lock()\n")
	for name, shape := range map[string]func(n int) string{
		"nested functions that let go": func(n int) string {
			return "func f() {\n" + repeat(n, "func() {\nm#.Unlock()\n") + strings.Repeat("}()\n", n) + "}\n"
		},
		"nested functions that let go at the end": func(n int) string {
			return "func f() {\n" + repeat(n, "defer func() {\nm#.Unlock()\n") + strings.Repeat("}()\n", n) + "}\n"
		},
		"one call again and again": func(n int) string {
			return locks + "var t0" + repeat(64, ", t#x") + " sync.Mutex\nfunc c() {\n" + repeat(64, "t#x.Lock()\nt#x.Unlock()\n") + "}\nfunc f() {\n" + thirty + strings.Repeat("c()\n", n) + "}\n"
		},
		"calls with others held each time": func(n int) string {
			return locks + repeat(n, "var x# sync.Mutex\n") + "var t0" + repeat(64, ", t#x") + " sync.Mutex\nfunc c() {\n" + repeat(64, "t#x.Lock()\nt#x.Unlock()\n") + "}\nfunc f() {\n" +
				thirty + repeat(n, "x#.Lock()\nc()\nx#.Unlock()\n") + "}\n"
		},
		"locks with others held each time": func(n int) string {
			return locks + repeat(n, "var x# sync.Mutex\n") + "var y sync.Mutex\nfunc f() {\n" + thirty + repeat(n, "x#.Lock()\ny.Lock()\ny.Unlock()\nx#.Unlock()\n") + "}\n"
		},
		"many fields": func(n int) string {
			return "type S struct {\n" + repeat(n, "f# sync.Mutex\n") + "}\nfunc f(s *S) {\n" + repeat(n, "s.f#.Lock()\ns.f#.Unlock()\n") + "}\n"
		},
		"many fields before the mutex": func(n int) string {
			return "type S struct {\n" + repeat(n, "f# int\n") + "sync.Mutex\n}\nfunc f(s *S) {\n" + strings.Repeat("s.Lock()\ns.Unlock()\ns.g()\n", n) + "}\n"
		},
		"values in values given back": func(n int) string {
			return "func f(x *T) *T {\nreturn " + strings.Repeat("&T{a: x, b: ", n) + "x" + strings.Repeat("}", n) + "\n}\n"
		},
		"types of a function, then functions": func(n int) string {
			return "func f() {\n" + repeat(n, "type t# int\n") + "}\n" + repeat(n, "func g#() {}\n")
		},
		"both orders many times": func(n int) string {
			return locks + repeat(n, "var x# sync.Mutex\n") + "func f() {\n" + thirty + repeat(n, "x#.Lock()\nx#.Unlock()\n") + "}\nfunc g() {\n" +
				repeat(n, "x#.Lock()\nh0.Lock()\nh1.Lock()\nh1.Unlock()\nh0.Unlock()\nx#.Unlock()\n") + "}\n"
		},
		"functions that give a lock": func(n int) string {
			return "var m sync.Mutex\nfunc g(m *sync.Mutex) { m.Unlock() }\n" + repeat(n, "func f#() {\nm.Lock()\ng(&m)\n}\n")
		},
		"locks that are given": func(n int) string {
			return repeat(n, "var x# sync.Mutex\n") + "func f() {\n" + repeat(n, "x#.Lock()\ng(&x#)\n") + "}\nfunc g(m *sync.Mutex) { m.Unlock() }\n"
		},
	} {
		t.Run(name, func(t *testing.T) {
			count := func(n int) (steps, copied int) {
				fset := token.NewFileSet()
				f, err := parser.ParseFile(fset, "x.go", "package p\nimport \"sync\"\n"+shape(n), parser.SkipObjectResolution)
				if err != nil {
					t.Fatal(err)
				}
				facts, steps := collect("x.go", fset, f)
				_, more := join([]Facts{facts})
				return steps, more
			}
			a, b := count(500)
			c, d := count(2000)
			if a == 0 || c > 6*a+1000 || d > 6*b+100_000 {
				t.Errorf("%d and %d steps for 500, %d and %d for 2000", a, b, c, d)
			}
		})
	}
}

func TestJoin_EndsEarlyAndSaysSo(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", types+"func (a *A) f(x bool) { a.mu.Lock(); a.b.mu.Lock(); a.b.mu.Unlock() }", 0)
	if err != nil {
		t.Fatal(err)
	}
	all := []Facts{Collect("x.go", fset, f)}
	got, _ := joinWithin(all, 3)
	if len(got) == 0 || got[len(got)-1].Kind != Unread && got[0].Kind != Unread {
		t.Errorf("%+v", got)
	}
	if got := Join(all); strings.Contains(brief(got), Unread) {
		t.Errorf("%+v", got)
	}
}
