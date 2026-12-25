//go:build cgo

package nav

import (
	"context"
	"strings"
	"testing"
)

func TestGoSymbolsViaTreeSitter_GoFile(t *testing.T) {
	src := []byte(`package main

type Foo struct{}

func Bar() {}

func (f Foo) Baz() {}
`)
	syms, ok := goSymbolsViaTreeSitter(context.Background(), src)
	if !ok {
		t.Fatal("expected tree-sitter parse to succeed with CGO")
	}
	got := make(map[string]string)
	for _, s := range syms {
		got[s.Name] = s.Kind
	}
	want := map[string]string{
		"Foo": "type",
		"Bar": "function",
		"Baz": "method",
	}
	for name, kind := range want {
		if got[name] != kind {
			t.Fatalf("symbol %q: want kind %q, got %q (all: %+v)", name, kind, got[name], syms)
		}
	}
}

// "Not parsed" is not "no symbols": the caller goes on to the regexp.
func TestGoSymbolsViaTreeSitter_TooDeepIsNoAnswer(t *testing.T) {
	src := "package main\n\nvar x = " + strings.Repeat("(", 5_000) + "1" + strings.Repeat(")", 5_000) + "\n\nfunc Bar() {}\n"
	if syms, ok := goSymbolsViaTreeSitter(context.Background(), []byte(src)); ok {
		t.Fatalf("answered with %v", syms)
	}
	if syms := goSymbolsViaRegex([]byte(src)); len(syms) != 1 || syms[0].Name != "Bar" {
		t.Fatalf("got %v", syms)
	}
}
