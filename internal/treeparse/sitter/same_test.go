package sitter

import (
	"context"
	"io/fs"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	library "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/bash"
	"github.com/smacker/go-tree-sitter/c"
	"github.com/smacker/go-tree-sitter/cpp"
	"github.com/smacker/go-tree-sitter/csharp"
	"github.com/smacker/go-tree-sitter/css"
	"github.com/smacker/go-tree-sitter/elixir"
	"github.com/smacker/go-tree-sitter/golang"
	"github.com/smacker/go-tree-sitter/html"
	"github.com/smacker/go-tree-sitter/java"
	"github.com/smacker/go-tree-sitter/javascript"
	"github.com/smacker/go-tree-sitter/kotlin"
	"github.com/smacker/go-tree-sitter/php"
	"github.com/smacker/go-tree-sitter/python"
	"github.com/smacker/go-tree-sitter/ruby"
	"github.com/smacker/go-tree-sitter/rust"
	"github.com/smacker/go-tree-sitter/scala"
	"github.com/smacker/go-tree-sitter/swift"
	"github.com/smacker/go-tree-sitter/typescript/tsx"
	"github.com/smacker/go-tree-sitter/typescript/typescript"
)

var byExt = map[string]*library.Language{
	".sh": bash.GetLanguage(), ".c": c.GetLanguage(), ".h": c.GetLanguage(), ".cpp": cpp.GetLanguage(), ".cc": cpp.GetLanguage(),
	".hpp": cpp.GetLanguage(), ".cs": csharp.GetLanguage(), ".css": css.GetLanguage(), ".ex": elixir.GetLanguage(),
	".exs": elixir.GetLanguage(), ".go": golang.GetLanguage(), ".html": html.GetLanguage(), ".java": java.GetLanguage(),
	".js": javascript.GetLanguage(), ".jsx": javascript.GetLanguage(), ".mjs": javascript.GetLanguage(), ".cjs": javascript.GetLanguage(),
	".kt": kotlin.GetLanguage(), ".kts": kotlin.GetLanguage(), ".php": php.GetLanguage(), ".py": python.GetLanguage(),
	".rb": ruby.GetLanguage(), ".rs": rust.GetLanguage(), ".scala": scala.GetLanguage(), ".swift": swift.GetLanguage(),
	".ts": typescript.GetLanguage(), ".tsx": tsx.GetLanguage(),
}

// TestSameTrees: the bounds change no tree. Every file under the graph's
// package and the web client's sources gets the tree the library's own core
// gives it; TREES names more directories (a list like PATH) to compare.
func TestSameTrees(t *testing.T) {
	roots := []string{"../../ckg", "../../../ui/web/src"}
	if more := os.Getenv("TREES"); more != "" {
		roots = filepath.SplitList(more)
	}
	for _, root := range roots {
		files, given, nodes, size, most := map[string]int{}, 0, 0, 0, uint64(0)
		var ours, theirs time.Duration
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				switch d.Name() {
				case ".git", ".claude", ".worktrees":
					return filepath.SkipDir
				}
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			lang := byExt[ext]
			if lang == nil {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil || len(src) > 512*1024 {
				return nil
			}
			files[ext]++
			size += len(src)
			p, l := NewParser(), library.NewParser()
			defer p.Close()
			defer l.Close()
			p.SetLanguage(Grammar(lang))
			p.SetMaxWork(min(50_000_000+400*uint64(len(src)), 200_000_000)) // as treeparse has it
			l.SetLanguage(lang)
			start := time.Now()
			a, err := p.ParseCtx(context.Background(), nil, src)
			ours += time.Since(start)
			if w := p.Work(); w > most {
				most = w
				t.Logf("%d of work: %s, %d bytes", w, filepath.Base(path), len(src))
			}
			if err != nil {
				given++
				t.Logf("%s, %d bytes: %v", path, len(src), err)
				return nil
			}
			defer a.Close()
			start = time.Now()
			b, err := l.ParseCtx(context.Background(), nil, src)
			theirs += time.Since(start)
			if err != nil {
				t.Errorf("%s: the library: %v", path, err)
				return nil
			}
			defer b.Close()
			n, same := sameTree(a, b)
			nodes += n
			if !same {
				t.Errorf("%s: the trees part at node %d", path, n)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 || given > 0 {
			t.Errorf("%s: %d files given up of %v", root, given, files)
		}
		t.Logf("%s: %v files, %d bytes, %d nodes; here %v, the library %v", root, files, size, nodes, ours, theirs)
	}
}

// Broken text takes the parser through its recovery, where the bounds are.
func TestSameTrees_OfMixedText(t *testing.T) {
	tokens := strings.Split("a|b|1|\"|'|`|(|)|[|]|{|}|<|>|=|!|?|:|;|,|.|+|-|*|/|&|#|$|${|=>|->|::|if |else |for |fn |func |def |class |return |in |do |end |\n|\n  | |<a>|</a>|case |let |var |<<A|/*|*/|//", "|")
	r := rand.New(rand.NewSource(1))
	for _, ext := range slices.Sorted(maps.Keys(byExt)) {
		lang := byExt[ext]
		for range 60 {
			var b strings.Builder
			for range 20 + r.Intn(150) {
				b.WriteString(tokens[r.Intn(len(tokens))])
			}
			src := []byte(b.String())
			p, l := NewParser(), library.NewParser()
			p.SetLanguage(Grammar(lang))
			l.SetLanguage(lang)
			p.SetMaxWork(20_000_000)
			l.SetOperationLimit(5_000_000)
			x, err := p.ParseCtx(context.Background(), nil, src)
			y, lerr := l.ParseCtx(context.Background(), nil, src)
			if err != nil || lerr != nil {
				// Not every text comes to an end; one that does, does so in both.
				if err != ErrTooComplex || lerr == nil {
					t.Fatalf("%s %q: %v, the library: %v", ext, src, err, lerr)
				}
				continue
			}
			if n, same := sameTree(x, y); !same {
				t.Errorf("%s %q: the trees part at node %d", ext, src, n)
			}
			x.Close()
			y.Close()
			p.Close()
			l.Close()
		}
	}
}

// sameTree walks both trees side by side and tells how many nodes it met.
func sameTree(a *Tree, b *library.Tree) (int, bool) {
	p, q := NewTreeCursor(a.RootNode()), library.NewTreeCursor(b.RootNode())
	defer p.Close()
	defer q.Close()
	for n := 1; ; n++ {
		x, y := p.CurrentNode(), q.CurrentNode()
		if x.Symbol() != Symbol(y.Symbol()) || x.StartByte() != y.StartByte() || x.EndByte() != y.EndByte() ||
			x.IsNamed() != y.IsNamed() || x.IsMissing() != y.IsMissing() || x.IsError() != y.IsError() ||
			x.IsExtra() != y.IsExtra() || x.HasError() != y.HasError() || p.CurrentFieldName() != q.CurrentFieldName() {
			return n, false
		}
		down := p.GoToFirstChild()
		if down != q.GoToFirstChild() {
			return n, false
		}
		for !down {
			next := p.GoToNextSibling()
			if next != q.GoToNextSibling() {
				return n, false
			}
			if next {
				break
			}
			up := p.GoToParent()
			if up != q.GoToParent() {
				return n, false
			}
			if !up {
				return n, true
			}
		}
	}
}
