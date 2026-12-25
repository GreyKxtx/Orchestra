package treeparse

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/treeparse/sitter"
)

func treeOf(t *testing.T, lang, src string) *sitter.Node {
	t.Helper()
	tree, err := Parse(context.Background(), languages[lang], []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tree.Close)
	return tree.RootNode()
}

var readTexts = map[string]string{
	"js":     "import a, {b as c} from 'x';\n// a\nclass A { m(){ if (a) { return f(`a${b}`, [1,2,,3]) } } }\nfunction f( {\n",
	"python": "from a import (b, c as d)\nimport e, f\nif x:\n    def g(): pass\nelse:\n    y = [1, 2\n",
	"html":   "<!-- a --><p a=b c='d' e><b>x</b><script>f()</script></p></div>\n",
	"go":     "",
}

// sameWalk compares the walks with those by the numbers of the children.
func sameWalk(t *testing.T, lang string, root *sitter.Node) {
	var want []string
	var walk func(n, parent *sitter.Node)
	walk = func(n, parent *sitter.Node) {
		want = append(want, fmt.Sprint("into ", n, parent != nil && n.Parent().Equal(parent)))
		for i := range int(n.NamedChildCount()) {
			walk(n.NamedChild(i), n)
		}
		want = append(want, fmt.Sprint("out ", n))
	}
	walk(root, nil)
	var got []string
	r := Read(context.Background(), ReadLimit)
	r.Walk(root, func(n, parent *sitter.Node) bool {
		got = append(got, fmt.Sprint("into ", n, parent != nil && n.Parent().Equal(parent)))
		return true
	}, func(n *sitter.Node) { got = append(got, fmt.Sprint("out ", n)) })
	if !slices.Equal(got, want) || r.Err() != nil {
		t.Errorf("%s: %v\n%v\nnot\n%v", lang, r.Err(), got, want)
	}

	want, got = nil, nil
	var all func(n *sitter.Node)
	all = func(n *sitter.Node) {
		want = append(want, n.String())
		for i := range int(n.ChildCount()) {
			all(n.Child(i))
		}
	}
	all(root)
	r.WalkAll(root, func(n, _ *sitter.Node) bool { got = append(got, n.String()); return true })
	if !slices.Equal(got, want) {
		t.Errorf("%s, with the tokens: %v\nnot\n%v", lang, got, want)
	}
	r.Walk(root, func(n, _ *sitter.Node) bool {
		var children, named []string
		for field, c := range r.Children(n) {
			children = append(children, field+":"+c.String())
		}
		for i := range int(n.ChildCount()) {
			field := n.FieldNameForChild(i)
			if n.Child(i).Type() == "ERROR" {
				field = "" // it has none; by its number it gets that of the next child
			}
			named = append(named, field+":"+n.Child(i).String())
		}
		if !slices.Equal(children, named) {
			t.Errorf("%s, under %s: %v, not %v", lang, n.Type(), children, named)
		}
		return true
	}, nil)
}

// The walk by a cursor goes over the nodes the numbers of the children give.
func TestReader_WalksEveryNodeInOrder(t *testing.T) {
	for lang, src := range readTexts {
		t.Run(lang, func(t *testing.T) { sameWalk(t, lang, treeOf(t, lang, src)) })
	}
	n := 0
	Read(context.Background(), ReadLimit).Walk(treeOf(t, "js", "f(g(a)); b"), func(n0, _ *sitter.Node) bool {
		n++
		return n0.Type() != "expression_statement"
	}, nil)
	if n != 3 {
		t.Errorf("%d nodes of a program whose two statements are not gone into", n)
	}
}

// A reading ends at its time, its context or what it may keep, and stays ended.
func TestReader_Ends(t *testing.T) {
	root := treeOf(t, "js", strings.Repeat("a;", 1000))
	visits := func(r *Reader) (n int) {
		r.Walk(root, func(*sitter.Node, *sitter.Node) bool { n++; return true }, nil)
		return n
	}
	late := Read(context.Background(), -time.Second)
	if n := visits(late); n > clockEvery {
		t.Errorf("%d nodes after its time", n)
	}
	if err := late.Err(); !errors.Is(err, ErrTooSlow) || !Refused(err) || Settled(err) || !InReading(err) {
		t.Errorf("after its time: %v", err)
	}
	if late.Step(1) || visits(late) != 0 {
		t.Error("it went on")
	}

	ctx, cancel := context.WithCancel(context.Background())
	stopped := Read(ctx, ReadLimit)
	cancel()
	if n := visits(stopped); n > clockEvery {
		t.Errorf("%d nodes after its context", n)
	}
	if err := stopped.Err(); err != context.Canceled || Refused(err) || InReading(err) {
		t.Errorf("after its context: %v", err)
	}

	full := Read(context.Background(), ReadLimit)
	if !full.Keep(maxKept) || full.Keep(1) {
		t.Error("the bound on what is kept")
	}
	if err := full.Err(); !Settled(err) || !InReading(err) || visits(full) != 0 {
		t.Errorf("with too much kept: %v", err)
	}
	if InReading(ErrTooSlow) || InReading(nil) {
		t.Error("a refused parse is no refused reading")
	}
}

// A query pauses where it is, so it finds the same however often it does, and
// can be ended there.
func TestQueryCursor_Pauses(t *testing.T) {
	root := treeOf(t, "js", strings.Repeat("class A { m() { f(g()) } }\n", 50))
	q, err := sitter.NewQuery([]byte("(call_expression function: (identifier) @a) @c\n(class_declaration name: (identifier) @n) @d"), languages["js"])
	if err != nil {
		t.Fatal(err)
	}
	find := func(steps uint32, goOn func() bool) (found []string) {
		qc := sitter.NewQueryCursor()
		defer qc.Close()
		if steps > 0 {
			qc.SetPause(steps, goOn)
		}
		qc.Exec(q, root)
		for m, ok := qc.NextMatch(); ok; m, ok = qc.NextMatch() {
			at := fmt.Sprint(m.PatternIndex)
			for _, c := range m.Captures {
				at += fmt.Sprint(" ", c.Index, c.Node.Range())
			}
			found = append(found, at)
		}
		return found
	}
	want := find(0, nil)
	if len(want) != 150 {
		t.Fatalf("%d matches", len(want))
	}
	for _, steps := range []uint32{1, 2, 7, 1000} {
		pauses := 0
		if got := find(steps, func() bool { pauses++; return true }); !slices.Equal(got, want) || pauses == 0 {
			t.Errorf("a pause after %d steps: %d matches, %d pauses", steps, len(got), pauses)
		}
	}
	left := 3
	if got := find(100, func() bool { left--; return left > 0 }); len(got) == 0 || len(got) >= 150 || !slices.Equal(got, want[:len(got)]) {
		t.Errorf("ended at a pause: %d matches", len(got))
	}
}

// Who gets no place is told so: the text was not tried, so nothing is known of
// it, not even that it takes long.
func TestParse_WaitsForAPlaceForSoLong(t *testing.T) {
	ctx := WithPlaceWait(context.Background(), 20*time.Millisecond)
	large := []byte(strings.Repeat("a;\n", largeText/2))
	for name, tc := range map[string]struct {
		taken chan struct{}
		src   []byte
	}{"any": {parsing, []byte("a")}, "a large one's": {parsingLarge, large}, "the second of a large one's": {parsing, large}} {
		for range cap(tc.taken) {
			tc.taken <- struct{}{}
		}
		_, err := Parse(ctx, languages["js"], tc.src)
		if !errors.Is(err, ErrNoPlace) || !Refused(err) || Settled(err) || errors.Is(err, ErrTooSlow) {
			t.Errorf("%s: %v", name, err)
		}
		for range cap(tc.taken) {
			<-tc.taken
		}
		if len(parsing) != 0 || len(parsingLarge) != 0 {
			t.Errorf("%s: places not given back: %d, %d", name, len(parsing), len(parsingLarge))
		}
	}
	tree, err := Parse(ctx, languages["js"], large)
	if err != nil {
		t.Fatal(err)
	}
	tree.Close()
}
