package ckg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProviderCallersChain(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	// A → B → C
	save := func(file, fqn string, edges []Edge) {
		nodes := []Node{{FQN: fqn, ShortName: lastSegment(fqn), Kind: "func", LineStart: 1, LineEnd: 3}}
		if err := s.SaveFileNodes(ctx, file, "h", "go", "ex", "ex", nodes, edges); err != nil {
			t.Fatal(err)
		}
	}
	save("c.go", "ex.C", nil)
	save("b.go", "ex.B", []Edge{{SourceFQN: "ex.B", TargetFQN: "ex.C", Relation: "calls"}})
	save("a.go", "ex.A", []Edge{{SourceFQN: "ex.A", TargetFQN: "ex.B", Relation: "calls"}})

	p := NewProvider(s, "/tmp")
	callers, err := p.Callers(ctx, "ex.C")
	if err != nil {
		t.Fatal(err)
	}
	if len(callers) != 1 || callers[0].FQN != "ex.B" {
		t.Fatalf("direct callers of C: got %+v, want [ex.B]", callers)
	}

	callers2, err := p.Callers(ctx, "ex.B")
	if err != nil {
		t.Fatal(err)
	}
	if len(callers2) != 1 || callers2[0].FQN != "ex.A" {
		t.Fatalf("direct callers of B: got %+v, want [ex.A]", callers2)
	}
}

func TestProviderImporters(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	save := func(file, pkgFQN string, edges []Edge) {
		nodes := []Node{{FQN: pkgFQN, ShortName: lastSegment(pkgFQN), Kind: "package", LineStart: 1, LineEnd: 1}}
		if err := s.SaveFileNodes(ctx, file, "h", "go", "ex", "pkg", nodes, edges); err != nil {
			t.Fatal(err)
		}
	}
	save("auth.go", "ex/auth", nil)
	save("api.go", "ex/api", []Edge{{SourceFQN: "ex/api", TargetFQN: "ex/auth", Relation: "imports"}})
	save("svc.go", "ex/svc", []Edge{{SourceFQN: "ex/svc", TargetFQN: "ex/auth", Relation: "imports"}})

	p := NewProvider(s, "/tmp")
	imps, err := p.Importers(ctx, "ex/auth")
	if err != nil {
		t.Fatal(err)
	}
	if len(imps) != 2 {
		t.Fatalf("importers of ex/auth: got %v, want 2", imps)
	}
}

func TestExploreSymbolAmbiguousShortName(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	// Two distinct Run functions in different packages — same short_name.
	save := func(file, fqn string) {
		nodes := []Node{{FQN: fqn, ShortName: "Run", Kind: "func", LineStart: 1, LineEnd: 3}}
		if err := s.SaveFileNodes(ctx, file, "h", "go", "ex", "p", nodes, nil); err != nil {
			t.Fatal(err)
		}
	}
	save("a.go", "ex/a.Run")
	save("b.go", "ex/b.Run")

	p := NewProvider(s, "/tmp")
	out, err := p.ExploreSymbol(ctx, "Run")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "is ambiguous") {
		t.Fatalf("expected ambiguity message, got: %s", out)
	}
	if !strings.Contains(out, "ex/a.Run") || !strings.Contains(out, "ex/b.Run") {
		t.Fatalf("expected both FQNs listed, got: %s", out)
	}
}

// TestExploreSymbol_FQNPrefixFallback verifies that explore finds a symbol when
// the model passes a package-prefixed form ("agent.Agent.Run", "internal/agent.Agent.Run")
// instead of the bare short name ("Agent.Run"). IsLikelyFQN is true for these inputs,
// so without the fallback they would fail exact FQN match and report "not found".
func TestExploreSymbol_FQNPrefixFallback(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	node := Node{
		FQN:       "github.com/example/internal/agent.Agent.Run",
		ShortName: "Agent.Run",
		Kind:      "method",
		LineStart: 1, LineEnd: 10,
	}
	if err := s.SaveFileNodes(ctx, "internal/agent/agent.go", "h1", "go",
		"github.com/example", "agent", []Node{node}, nil); err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	// Create the source file so ExploreSymbol can read it and include the FQN header.
	srcDir := filepath.Join(root, "internal", "agent")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := "package agent\n\nfunc (a *Agent) Run() {}\n"
	if err := os.WriteFile(filepath.Join(srcDir, "agent.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	p := NewProvider(s, root)

	for _, query := range []string{
		"agent.Agent.Run",          // two dots → IsLikelyFQN=true
		"internal/agent.Agent.Run", // slash → IsLikelyFQN=true
	} {
		out, err := p.ExploreSymbol(ctx, query)
		if err != nil {
			t.Fatalf("ExploreSymbol(%q): unexpected error: %v", query, err)
		}
		if strings.Contains(out, "is not in the code graph") || strings.Contains(out, "No exact match") {
			t.Errorf("ExploreSymbol(%q): got 'not found', expected symbol to be found; output:\n%s", query, out)
		}
		if !strings.Contains(out, "Agent.Run") {
			t.Errorf("ExploreSymbol(%q): expected output to mention Agent.Run; output:\n%s", query, out)
		}
	}
}

func lastSegment(fqn string) string {
	if i := strings.LastIndex(fqn, "."); i >= 0 {
		return fqn[i+1:]
	}
	if i := strings.LastIndex(fqn, "/"); i >= 0 {
		return fqn[i+1:]
	}
	return fqn
}

func TestExplorePackage_ImportsSection(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	savePackage := func(file, pkgFQN string, edges []Edge) {
		t.Helper()
		nodes := []Node{{FQN: pkgFQN, ShortName: lastSegment(pkgFQN), Kind: "package", LineStart: 1, LineEnd: 1}}
		if err := s.SaveFileNodes(ctx, file, "h", "go", "ex", "pkg", nodes, edges); err != nil {
			t.Fatal(err)
		}
	}
	// auth imports nothing; api and svc import auth.
	savePackage("ex/auth/auth.go", "ex/auth", nil)
	savePackage("ex/api/api.go", "ex/api", []Edge{
		{SourceFQN: "ex/api", TargetFQN: "ex/auth", Relation: "imports"},
		{SourceFQN: "ex/api", TargetFQN: "ex/utils", Relation: "imports"},
	})
	savePackage("ex/svc/svc.go", "ex/svc", []Edge{
		{SourceFQN: "ex/svc", TargetFQN: "ex/auth", Relation: "imports"},
	})

	p := NewProvider(s, "/tmp")

	// Explore auth: should show importers (api, svc), no outgoing imports.
	authResult, err := p.ExploreSymbol(ctx, "ex/auth")
	if err != nil {
		t.Fatalf("ExploreSymbol(ex/auth): %v", err)
	}
	if !strings.Contains(authResult, "Imported by") {
		t.Errorf("expected 'Imported by' in auth result:\n%s", authResult)
	}
	if !strings.Contains(authResult, "ex/api") {
		t.Errorf("expected 'ex/api' importer in auth result:\n%s", authResult)
	}
	if !strings.Contains(authResult, "ex/svc") {
		t.Errorf("expected 'ex/svc' importer in auth result:\n%s", authResult)
	}

	// Explore api: should show outgoing imports (auth, utils), no importers.
	apiResult, err := p.ExploreSymbol(ctx, "ex/api")
	if err != nil {
		t.Fatalf("ExploreSymbol(ex/api): %v", err)
	}
	if !strings.Contains(apiResult, "Imports:") {
		t.Errorf("expected 'Imports:' in api result:\n%s", apiResult)
	}
	if !strings.Contains(apiResult, "ex/auth") {
		t.Errorf("expected 'ex/auth' in api imports:\n%s", apiResult)
	}
	if !strings.Contains(apiResult, "ex/utils") {
		t.Errorf("expected 'ex/utils' in api imports:\n%s", apiResult)
	}
}

// A file that got shorter since the graph read it, or that is being written
// this moment, has no lines where the symbol was.
func TestExploreSymbol_AFileShorterThanTheGraphKnows(t *testing.T) {
	root, store, _ := newIndexedTree(t)
	writeGoFile(t, root, "a.go", "")
	out, err := NewProvider(store, root).ExploreSymbol(context.Background(), "Alpha")
	if err != nil || !strings.Contains(out, "a.go") {
		t.Fatalf("%q, %v", out, err)
	}
}
