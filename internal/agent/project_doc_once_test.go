package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/agent/working"
	"github.com/orchestra/orchestra/internal/projectdoc"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

// readingModel reads the files one by one and ends; last is all the text of
// its last request.
type readingModel struct {
	files []string
	step  int
	last  string
}

func (m *readingModel) Plan(context.Context, string) (string, error) { return "{}", nil }

func (m *readingModel) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	var b strings.Builder
	for _, msg := range req.Messages {
		b.WriteString(msg.Content + "\n")
		for _, p := range msg.Parts {
			b.WriteString(p.Text + "\n")
		}
	}
	m.last = b.String()
	answer := llm.Message{Role: llm.RoleAssistant, Content: `{"type":"final","final":{"patches":[]}}`}
	if m.step < len(m.files) {
		// A call by name: only such a one is known for a read in a saved history.
		answer.Content = ""
		answer.ToolCalls = []llm.ToolCall{{Type: "function", Function: llm.ToolCallFunc{
			Name: "read", Arguments: llm.ToolArguments(fmt.Sprintf(`{"path":%q}`, m.files[m.step])),
		}}}
	}
	m.step++
	return &llm.CompleteResponse{Message: answer}, nil
}

func docProject(t *testing.T, files map[string]string) *tools.Runner {
	t.Helper()
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	files["pkg/a/a.go"], files["pkg/b/b.go"] = "package a\n", "package b\n"
	for name, text := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := tools.NewRunner(root, tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

// lastRequest runs an agent that reads two files, asked about one of them.
func lastRequest(t *testing.T, ctx context.Context, r *tools.Runner, o Options) string {
	t.Helper()
	last, _ := requestAfter(t, ctx, r, o, nil)
	return last
}

// requestAfter is lastRequest for an agent that goes on with a history.
func requestAfter(t *testing.T, ctx context.Context, r *tools.Runner, o Options, before []llm.Message) (string, []llm.Message) {
	t.Helper()
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	model := &readingModel{files: []string{"pkg/a/a.go", "pkg/b/b.go"}}
	o.MaxSteps = 6
	a, err := New(model, v, r, o)
	if err != nil {
		t.Fatal(err)
	}
	hist, _, err := a.Run(ctx, before, "what does @pkg/a/a.go do?")
	if err != nil {
		t.Fatal(err)
	}
	if model.step != 3 || !strings.Contains(model.last, "package b") {
		t.Fatalf("precondition: both files are read, %d steps", model.step)
	}
	return model.last, hist
}

func runCtx(run, task string) context.Context {
	return llm.WithTrace(context.Background(), llm.Trace{RunID: run, TaskID: task})
}

func TestProjectDoc_ReachesEachAgentOnce(t *testing.T) {
	const line, mine, folder = "UNIQUE-LINE-OF-THE-DOCUMENT", "UNIQUE-LOCAL-LINE", "UNIQUE-FOLDER-LINE"
	for name, files := range map[string]map[string]string{
		"a document":     {"ORCHESTRA.md": projectdoc.Marker + "\n\n## About\n\n" + line + "\n\n## Stack\n"},
		"a fallback":     {"AGENTS.md": line},
		"behind a blank": {"ORCHESTRA.md": projectdoc.Marker + "\n\n## About\n\n## Stack\n", "CLAUDE.md": line},
	} {
		files["ORCHESTRA.local.md"], files["pkg/a/ORCHESTRA.md"] = mine, folder
		t.Run(name, func(t *testing.T) {
			r := docProject(t, files)
			main := runCtx("r1", "")
			nested := func(task string) context.Context { return tools.WithLayer(runCtx("r1", task), r.ForkLayer(main)) }
			for _, agent := range []struct {
				name string
				ctx  context.Context
				o    Options
			}{
				{"the main agent", main, Options{Mode: ModeBuild}},
				{"a worker without memory", nested("task_1"), Options{Mode: ModeWorker, SkipMemoryInject: true}},
				{"a worker with it", nested("task_2"), Options{Mode: ModeWorker}},
				{"a child without memory", nested("task_3"), Options{Mode: ModeGeneral, SkipMemoryInject: true}},
				{"a nested agent", nested("task_4"), Options{Mode: ModeGeneral}},
				{"the lead", runCtx("r2", ""), Options{Mode: ModeOrchestra}},
			} {
				got := lastRequest(t, agent.ctx, r, agent.o)
				for _, s := range []string{line, mine, folder} {
					if n := strings.Count(got, s); n != 1 {
						t.Errorf("%s has %s %d times", agent.name, s, n)
					}
				}
				if strings.Contains(got, "orchestra:project-doc") || strings.Contains(got, "## Stack") {
					t.Errorf("%s has the marker or a bare heading", agent.name)
				}
			}
		})
	}
}

// With no document at the start there is nothing given: one written meanwhile
// comes with the first read.
func TestProjectDoc_NoneAtTheStartIsNotGiven(t *testing.T) {
	r := docProject(t, map[string]string{"ORCHESTRA.md": projectdoc.Marker + "\n\n## About\n"})
	ctx := runCtx("r1", "")
	a := &Agent{tools: r, opts: Options{Mode: ModeBuild}, working: working.New("q")}
	a.beginTurn(ctx, "q")
	if err := os.WriteFile(filepath.Join(r.WorkspaceRoot(), "ORCHESTRA.md"), []byte("WRITTEN MEANWHILE"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := r.InstructionsForQuery(ctx, "@pkg/a/a.go"); !strings.Contains(got, "WRITTEN MEANWHILE") {
		t.Errorf("got %q", got)
	}
}

func TestProjectDoc_NextRunGetsItAgain(t *testing.T) {
	r := docProject(t, map[string]string{"ORCHESTRA.md": "UNIQUE-LINE"})
	for _, run := range []string{"r1", "r2"} {
		for _, o := range []Options{{Mode: ModeBuild}, {Mode: ModeWorker, SkipMemoryInject: true}} {
			task := ""
			if o.SkipMemoryInject {
				task = "task_1"
			}
			if n := strings.Count(lastRequest(t, runCtx(run, task), r, o), "UNIQUE-LINE"); n != 1 {
				t.Errorf("run %s, task %q: %d times", run, task, n)
			}
		}
	}
}

func fullTopics(lang string, over int) string {
	var b strings.Builder
	b.WriteString(projectdoc.Marker + "\n")
	for _, topic := range projectdoc.Topics {
		text := "START-" + string(topic.ID) + " "
		text += strings.Repeat("ж", topic.Limit*3+over-utf8.RuneCountInString(text))
		fmt.Fprintf(&b, "\n## %s\n\n%s\n", topic.Title(lang), text)
	}
	return b.String()
}

func TestProjectDoc_StartOfEveryTopicReachesThePrompt(t *testing.T) {
	for _, lang := range []string{"ru", "en"} {
		for _, mode := range []string{"eager", "lazy", "hybrid"} {
			r := docProject(t, map[string]string{"ORCHESTRA.md": fullTopics(lang, 500)})
			a := &Agent{tools: r, opts: Options{Mode: ModeBuild}, working: working.New("q")}
			a.opts.Memory.Mode, a.opts.Memory.InjectKB = mode, 1
			got := a.buildSystemPrompt()
			for _, topic := range projectdoc.Topics {
				if want := "## " + topic.Title(lang) + "\nSTART-" + string(topic.ID); !strings.Contains(got, want) {
					t.Errorf("%s, %s: no %q", lang, mode, want)
				}
			}
		}
	}
}

// What the document adds to every request, whole or cut.
func TestConstantPart_WithAFullDocument(t *testing.T) {
	size := func(files map[string]string) int {
		a := &Agent{tools: docProject(t, files), opts: Options{Mode: ModeBuild}, working: working.New("q")}
		return utf8.RuneCountInString(a.buildSystemPrompt())
	}
	none := size(map[string]string{})
	for _, lang := range []string{"ru", "en"} {
		for _, over := range []int{0, 500} {
			if grew := size(map[string]string{"ORCHESTRA.md": fullTopics(lang, over)}) - none; grew > 4700 || grew < 4500 {
				t.Errorf("%s, %d letters over: the request grew by %d", lang, over, grew)
			}
		}
	}
}

// A worker's next attempt and the check of its work are new agents under the
// task's id: what the first one read is not in their requests.
func TestProjectDoc_EveryAttemptOfATaskGetsIt(t *testing.T) {
	const line, folder = "UNIQUE-LINE", "UNIQUE-FOLDER-LINE"
	r := docProject(t, map[string]string{"ORCHESTRA.md": line, "pkg/a/ORCHESTRA.md": folder})
	ctx := runCtx("r1", "task_1")
	worker := Options{Mode: ModeWorker, SkipMemoryInject: true}
	once := func(who, request string) {
		t.Helper()
		for _, s := range []string{line, folder} {
			if n := strings.Count(request, s); n != 1 {
				t.Errorf("%s has %s %d times", who, s, n)
			}
		}
	}
	once("the first attempt", lastRequest(t, ctx, r, worker))
	second, hist := requestAfter(t, ctx, r, worker, nil)
	once("the second attempt", second)
	goesOn, _ := requestAfter(t, ctx, r, worker, hist)
	once("the second attempt, gone on", goesOn)
	once("the verifier", lastRequest(t, ctx, r, Options{Mode: ModeVerifier, SkipMemoryInject: true}))
}
