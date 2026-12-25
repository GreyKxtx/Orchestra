package sitter

import (
	"context"
	"reflect"
	"strings"
	"testing"

	library "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/golang"
	"github.com/smacker/go-tree-sitter/kotlin"
)

// Grammar reads the library's Language as one pointer.
func TestGrammar_LanguageIsOnePointer(t *testing.T) {
	lt := reflect.TypeOf(library.Language{})
	if lt.NumField() != 1 || lt.Field(0).Type.Kind() != reflect.UnsafePointer {
		t.Fatalf("the library's Language is now %v", lt)
	}
	if Grammar(nil) != nil {
		t.Error("a grammar out of none")
	}
}

// Both cores are in this binary; each reads the same grammar.
func TestGrammar_SameTreeFromBothCores(t *testing.T) {
	for _, tc := range []struct {
		lang *library.Language
		src  string
	}{
		{golang.GetLanguage(), "package p\n\nfunc F() int { return 1 }\n"},
		{kotlin.GetLanguage(), "fun f(a: String) = \"${a} ${\"${a}\"}\"\n"},
	} {
		ours, theirs := NewParser(), library.NewParser()
		l := Grammar(tc.lang)
		ours.SetLanguage(l)
		theirs.SetLanguage(tc.lang)
		a, err := ours.ParseCtx(context.Background(), nil, []byte(tc.src))
		if err != nil {
			t.Fatal(err)
		}
		b, err := theirs.ParseCtx(context.Background(), nil, []byte(tc.src))
		if err != nil {
			t.Fatal(err)
		}
		if got, want := a.RootNode().String(), b.RootNode().String(); got != want || a.RootNode().HasError() {
			t.Errorf("got %s\nwant %s", got, want)
		}
		if got, want := l.SymbolCount(), tc.lang.SymbolCount(); got != want {
			t.Errorf("%d symbols, want %d", got, want)
		}
	}
}

// A core left with a scanner's state it cannot read back gives the text up,
// and the parser goes on with the next one as if it were new.
func TestBounds_TheParserStaysUsable(t *testing.T) {
	p := NewParser()
	defer p.Close()
	p.SetLanguage(Grammar(kotlin.GetLanguage()))
	p.SetScannerCheck(ScannerCheckRoom)
	ctx := context.Background()
	if _, err := p.ParseCtx(ctx, nil, []byte(strings.Repeat("\"${", 1024))); err != ErrTooComplex {
		t.Fatalf("got %v", err)
	}
	tree, err := p.ParseCtx(ctx, nil, []byte("val a = 1\n"))
	if err != nil || tree.RootNode().HasError() {
		t.Fatalf("the next text: %v", err)
	}
	if w := p.Work(); w == 0 || w > 10_000 {
		t.Errorf("%d of work for a line", w)
	}
}
