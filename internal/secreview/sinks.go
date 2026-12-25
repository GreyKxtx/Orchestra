package secreview

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/orchestra/orchestra/internal/execpolicy"

	sitter "github.com/smacker/go-tree-sitter"
)

// The sinks only say what of an entry's code goes first when there is no room
// for all of it. One that is not known here costs order, not a finding.

var goSinks = map[string]string{
	"os/exec.Command": "run", "os/exec.CommandContext": "run", "os.StartProcess": "run", "syscall.Exec": "run", "syscall.ForkExec": "run",
	"plugin.Open":  "run",
	"os.WriteFile": "write", "os.Create": "write", "os.OpenFile": "write", "os.Rename": "write", "os.Symlink": "write", "os.Link": "write",
	"os.Chmod": "write", "io/ioutil.WriteFile": "write", "os.CopyFS": "write",
	"os.Remove": "delete", "os.RemoveAll": "delete", "os.Truncate": "delete",
	"net/http.Get": "net", "net/http.Post": "net", "net/http.PostForm": "net", "net/http.Head": "net", "net/http.NewRequest": "net",
	"net/http.NewRequestWithContext": "net", "net.Dial": "net", "net.DialTimeout": "net", "crypto/tls.Dial": "net", "net/smtp.SendMail": "net",
	"net/http.SetCookie": "auth", "crypto/subtle.ConstantTimeCompare": "auth", "crypto/hmac.Equal": "auth",
	"golang.org/x/crypto/bcrypt.CompareHashAndPassword": "auth", "golang.org/x/crypto/bcrypt.GenerateFromPassword": "auth",
}

var (
	reGoJWT   = regexp.MustCompile(`/jwt(/v\d+)?\.(Parse|New)\w*$`)
	reGoQuery = regexp.MustCompile(`^(Query|QueryRow|Exec|Queryx|QueryRowx|NamedExec|NamedQuery|MustExec|Prepare)(Context)?$|^(Raw|SelectContext|GetContext)$`)
	reGoDB    = regexp.MustCompile(`^(database/sql|.*(/sqlx|/pgx(/v\d+)?|/pgxpool|gorm\.io/gorm|/bun|/ent|/sqlite3?|/pq|/mysql))$`)
	reSQL     = regexp.MustCompile(`(?i)^\s*(select|insert|update|delete|create|alter|drop|with|replace|truncate|merge)\s`)
)

func (g *goFile) addSink(kind string, n ast.Node) {
	g.inv.Sinks = append(g.inv.Sinks, Sink{Kind: kind, At: g.piece(n, "").place(), Func: g.fn})
}

func (g *goFile) sink(n *ast.CallExpr) {
	sel, ok := n.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	if x, ok := sel.X.(*ast.Ident); ok && x.Obj == nil && g.imports[x.Name] != "" {
		full := g.imports[x.Name] + "." + sel.Sel.Name
		if kind := goSinks[full]; kind != "" {
			g.addSink(kind, n)
		} else if reGoJWT.MatchString(full) {
			g.addSink("auth", n)
		} else if (full == "os.Getenv" || full == "os.LookupEnv") && len(n.Args) == 1 {
			if name, ok := literal(n.Args[0]); !ok || execpolicy.IsSecretEnvName(name) {
				g.addSink("secret", n)
			}
		}
		return
	}
	if !reGoQuery.MatchString(sel.Sel.Name) || slices.Contains(requestTypes, strings.TrimPrefix(g.ref(sel.X, 0).base, "*")) {
		return
	}
	db := g.database
	for _, a := range n.Args[:min(len(n.Args), 2)] { // the context may be first
		if s, ok := literal(a); ok && reSQL.MatchString(s) {
			db = true
		}
	}
	if db {
		g.addSink("db", n)
	}
}

func literal(e ast.Expr) (string, bool) {
	l, ok := e.(*ast.BasicLit)
	if !ok || l.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(l.Value)
	return s, err == nil
}

// reModelAddress is the address of a known service of models, or the part of
// one that all with its interface have. A client of one's own is known by it.
var reModelAddress = regexp.MustCompile(`(?i)\b(api\.openai\.com|api\.anthropic\.com|generativelanguage\.googleapis\.com|aiplatform\.googleapis\.com|openrouter\.ai/api|` +
	`api\.mistral\.ai|api\.groq\.com|api\.deepseek\.com|api\.together\.(xyz|ai)|api\.cohere\.(ai|com)|api\.x\.ai|api\.perplexity\.ai|api\.fireworks\.ai|` +
	`api\.replicate\.com|api\.moonshot\.(ai|cn)|dashscope(-intl)?\.aliyuncs\.com|api-inference\.huggingface\.co|openai\.azure\.com|bedrock-runtime\.|` +
	`integrate\.api\.nvidia\.com|api\.cerebras\.ai|(localhost|127\.0\.0\.1):11434)` +
	`|/chat/completions\b|\bv1/messages\b|\bv1beta/models/`)

var reGoModelLibrary = regexp.MustCompile(`^(github\.com/(openai/openai-go|sashabaranov/go-openai|anthropics/anthropic-sdk-go|google/generative-ai-go|` +
	`tmc/langchaingo|ollama/ollama/api|cohere-ai/cohere-go|cloudwego/eino|firebase/genkit/go|aws/aws-sdk-go-v2/service/bedrockruntime|Azure/azure-sdk-for-go/sdk/ai/azopenai)|` +
	`google\.golang\.org/genai|cloud\.google\.com/go/vertexai)(/|$)`)

var reWebModelLibrary = regexp.MustCompile(`^(openai|ai|ollama|groq-sdk|cohere-ai|replicate|langchain|llamaindex|@anthropic-ai/(sdk|claude-agent-sdk)|@google/(genai|generative-ai)|@ai-sdk/[\w-]+|` +
	`@mistralai/mistralai|@langchain/[\w-]+|@huggingface/inference|@azure/openai|@openai/agents|@aws-sdk/client-bedrock-runtime|together-ai|@openrouter/[\w-]+)(/|$)`)

// reModelCall is the end of a call to a model in the libraries above.
var reModelCall = regexp.MustCompile(`(?i)(^|\.)(CreateChatCompletion(Stream)?|CreateCompletion|(messages|responses|completions|images|embeddings)\.(new|create|stream|newstreaming|parse)|` +
	`(Beta)?(Messages|Responses|Completions)\.(New|NewStreaming)|GenerateContent(Stream)?|SendMessage(Stream)?|GenerateFromSinglePrompt|InvokeModel(WithResponseStream)?|Converse(Stream)?|` +
	`(generate|stream)(Text|Object)|chat|generate|chatCompletion(Stream)?)$`)

// ModelCalls are the places of a file that call a model, by the library or by
// the address of the service. There are none in a test, in what a program
// wrote, and in a language that has no entries: Take counts these files as
// unread, and what depends on a model being there agrees with its list.
func ModelCalls(f File) []Place {
	if f.Test || f.Generated || len(f.Text) > maxFileBytes || !mayCallModel(f.Text) {
		return nil
	}
	ctx := context.Background()
	var out []Place
	switch {
	case f.Language == "go":
		set := token.NewFileSet()
		tree, _ := parser.ParseFile(set, "", f.Text, parser.AllErrors)
		if tree == nil {
			return nil
		}
		for _, n := range newGoModelFinder(tree).places(ctx.Err, tree) {
			out = append(out, Place{File: f.Path, Line: set.Position(n.Pos()).Line, EndLine: set.Position(n.End()).Line})
		}
	case isWeb(f.Language):
		w, _, err := readWeb(ctx, &f)
		if err != nil || w == nil {
			return nil
		}
		defer w.tree.Close()
		for _, n := range w.modelCalls() {
			out = append(out, nodePlace(f.Path, n))
		}
	}
	slices.SortFunc(out, comparePlaces)
	return slices.Compact(out)
}

var reModelWord = regexp.MustCompile(`openai|anthropic|genai|generative-ai|langchain|ollama|cohere|vertexai|genkit|eino|bedrock|groq|replicate|llamaindex|ai-sdk|mistral|huggingface|together|openrouter|["']ai["'/]`)

// mayCallModel saves the parsing of a file that has no such word.
func mayCallModel(text string) bool {
	return reModelAddress.MatchString(text) || reModelWord.MatchString(text)
}

// modelFinder finds the calls to a model in a Go file.
type modelFinder struct {
	library map[string]bool // what the libraries are called in the file
	used    map[string][]piece
}

func newGoModelFinder(tree *ast.File) *modelFinder {
	m := &modelFinder{library: map[string]bool{}}
	for _, s := range tree.Imports {
		p, err := strconv.Unquote(s.Path.Value)
		if err != nil || !reGoModelLibrary.MatchString(p) {
			continue
		}
		name := importName(p)
		if s.Name != nil {
			name = s.Name.Name
		} else if path.Base(p) == "go-openai" || path.Base(p) == "openai-go" {
			name = "openai"
		} else if path.Base(p) == "anthropic-sdk-go" {
			name = "anthropic"
		}
		m.library[name] = true
	}
	return m
}

// places are the calls and the addresses. Where a library is imported and
// none of its calls is known, it is the first use of it, or the import.
func (m *modelFinder) places(stop func() error, tree *ast.File) []ast.Node {
	var out []ast.Node
	var first ast.Node
	calls := false
	for _, d := range tree.Decls {
		if gen, ok := d.(*ast.GenDecl); ok && gen.Tok == token.IMPORT {
			continue
		}
		eachGo(stop, d, func(n ast.Node) {
			switch n := n.(type) {
			case *ast.BasicLit:
				if n.Kind == token.STRING && reModelAddress.MatchString(n.Value) {
					out = append(out, n)
				}
			case *ast.CallExpr:
				if len(m.library) > 0 && reModelCall.MatchString(selectors(n.Fun)) {
					out = append(out, n)
					calls = true
				}
			case *ast.SelectorExpr:
				if x, ok := n.X.(*ast.Ident); ok && first == nil && x.Obj == nil && m.library[x.Name] {
					first = n
				}
			}
		})
	}
	if len(m.library) > 0 && !calls {
		if first == nil {
			for _, s := range tree.Imports {
				if p, err := strconv.Unquote(s.Path.Value); err == nil && reGoModelLibrary.MatchString(p) {
					first = s
					break
				}
			}
		}
		out = append(out, first)
	}
	return out
}

// selectors is the end of what is called: Chat.Completions.New.
func selectors(e ast.Expr) string {
	var parts []string
	for range 3 {
		s, ok := e.(*ast.SelectorExpr)
		if !ok {
			break
		}
		parts = append(parts, s.Sel.Name)
		e = s.X
	}
	slices.Reverse(parts)
	return strings.Join(parts, ".")
}

var webSinks = []struct {
	kind string
	call *regexp.Regexp
}{
	{"run", regexp.MustCompile(`^(eval|Function|execSync|spawnSync|execFile|execFileSync|spawn|fork|execa)$|^(child_process|cp|childProcess)\.(exec|spawn|fork)\w*$|^vm\.run\w+$`)},
	{"write", regexp.MustCompile(`(^|\.)(writeFile|writeFileSync|appendFile|appendFileSync|createWriteStream|rename|renameSync|copyFile|copyFileSync)$`)},
	{"delete", regexp.MustCompile(`(^|\.)(unlink|unlinkSync|rmSync|rmdir|rmdirSync|rimraf)$|^(fs|fsp|fs\.promises)\.rm$`)},
	{"db", regexp.MustCompile(`\.(query|execute|raw|\$queryRawUnsafe|\$executeRawUnsafe|findOne|findMany|findUnique|updateMany|updateOne|deleteOne|deleteMany|insertOne|insertMany)$`)},
	{"net", regexp.MustCompile(`^(fetch|axios|got|WebSocket|EventSource|XMLHttpRequest)$|^axios\.\w+$|^(http|https)\.(get|request)$|^net\.connect$`)},
	{"auth", regexp.MustCompile(`^(jwt|jsonwebtoken|jose)\.\w+$|^bcrypt(js)?\.\w+$|\.(cookie|setCookie|timingSafeEqual)$|^timingSafeEqual$`)},
}

// evals are the functions made of a text.
func (w *webFile) evals() {
	for _, n := range w.news {
		if w.word(n.ChildByFieldName("constructor")) == "Function" {
			w.sinkOf("Function", n)
		}
	}
}

func (w *webFile) sinkOf(callee string, n *sitter.Node) {
	for _, s := range webSinks {
		if s.call.MatchString(callee) {
			w.inv.Sinks = append(w.inv.Sinks, Sink{Kind: s.kind, At: nodePlace(w.src.Path, n), Func: w.funcAt(n)})
			return
		}
	}
}
