package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	agenthistory "github.com/orchestra/orchestra/internal/agent/history"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

const (
	keptDoc    = "UNIQUE-LINE"
	keptLocal  = "UNIQUE-LOCAL-LINE"
	keptFolder = "UNIQUE-FOLDER-LINE"
)

// longModel reads files one by one and ends. It keeps every request, and
// answers one without tools, a summary, with a text of its own.
type longModel struct {
	files     []string
	step      int
	requests  []string
	summaries int
}

func (m *longModel) Plan(context.Context, string) (string, error) { return "{}", nil }

func (m *longModel) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	if len(req.Tools) == 0 {
		m.summaries++
		return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: "Files were read."}}, nil
	}
	var b strings.Builder
	for _, msg := range req.Messages {
		b.WriteString(msg.Content + "\n")
	}
	m.requests = append(m.requests, b.String())
	content := `{"type":"final","final":{"patches":[]}}`
	if m.step < len(m.files) {
		content = fmt.Sprintf(`{"type":"tool_call","tool":{"name":"read","input":{"path":%q}}}`, m.files[m.step])
	}
	m.step++
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: content}}, nil
}

func (m *longModel) last() string { return m.requests[len(m.requests)-1] }

// manyFiles is a project whose reads fill a small prompt: the folder with
// rules is read first and, with again, once more at the end.
func manyFiles(t *testing.T, again bool) (*tools.Runner, []string) {
	t.Helper()
	files := map[string]string{
		"ORCHESTRA.md":       "## About\nA tool.\n\n## Code rules\n" + strings.Repeat("rule text ", 100) + keptDoc,
		"ORCHESTRA.local.md": keptLocal,
		"e/ORCHESTRA.md":     strings.Repeat("folder rule ", 50) + keptFolder,
	}
	body := strings.Repeat("// some line of code\n", 180)
	files["e/first.go"], files["e/last.go"] = "package e\n"+body, "package e\n"+body
	names := []string{"e/first.go"}
	for i := range 11 {
		n := fmt.Sprintf("d/f%d.go", i)
		files[n] = "package d\n" + body
		names = append(names, n)
	}
	if again {
		names = append(names, "e/last.go")
	}
	return docProject(t, files), names
}

// withoutRules are the files of r an agent reads, without its instructions.
func withoutRules(t *testing.T, r *tools.Runner, names []string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join(r.WorkspaceRoot(), filepath.FromSlash(n)))
		if err != nil {
			t.Fatal(err)
		}
		files[n] = string(data)
	}
	return files
}

func runLong(t *testing.T, ctx context.Context, r *tools.Runner, names []string, o Options, before []llm.Message) (*longModel, []llm.Message) {
	t.Helper()
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	m := &longModel{files: names}
	o.MaxSteps = 30
	a, err := New(m, v, r, o)
	if err != nil {
		t.Fatal(err)
	}
	hist, _, err := a.Run(ctx, before, "do the work")
	if err != nil {
		t.Fatal(err)
	}
	if m.step != len(names)+1 {
		t.Fatalf("precondition: all files are read, %d steps", m.step)
	}
	return m, hist
}

// wantTimes also holds every request to at most one copy.
func wantTimes(t *testing.T, m *longModel, want map[string]int) {
	t.Helper()
	for s, n := range want {
		if got := strings.Count(m.last(), s); got != n {
			t.Errorf("the last request has %s %d times, not %d", s, got, n)
		}
	}
	for i, req := range m.requests {
		for _, s := range []string{keptDoc, keptLocal, keptFolder} {
			if n := strings.Count(req, s); n > 1 {
				t.Errorf("request %d has %s %d times", i+1, s, n)
			}
		}
	}
}

var worker = Options{Mode: ModeWorker, SkipMemoryInject: true}

func TestKeptInstructions_ACutRequest(t *testing.T) {
	r, names := manyFiles(t, true)
	o := worker
	o.MaxPromptBytes = 40000
	m, _ := runLong(t, runCtx("r1", "task_1"), r, names, o, nil)
	if !strings.Contains(m.last(), agenthistory.GapMarkerPrefix) {
		t.Fatal("precondition: the request is cut")
	}
	wantTimes(t, m, map[string]int{keptDoc: 1, keptLocal: 1, keptFolder: 1})
	// The document does not wait for a read: once given it is in every request.
	for i, req := range m.requests[1:] {
		if !strings.Contains(req, keptDoc) {
			t.Errorf("request %d is without the document", i+2)
		}
	}
}

func TestKeptInstructions_ASummary(t *testing.T) {
	r, names := manyFiles(t, true)
	o := worker
	o.MaxPromptBytes, o.CompactThresholdPct, o.HistoryPruneKeepRecent = 60000, 60, 1
	m, hist := runLong(t, runCtx("r1", "task_1"), r, names, o, nil)
	if m.summaries == 0 || !strings.HasPrefix(hist[0].Content, checkpointHeader) {
		t.Fatal("precondition: the history is summarised")
	}
	// The document stands outside the history and asks for no summary more.
	plain := docProject(t, withoutRules(t, r, names))
	without, _ := runLong(t, runCtx("r2", "task_1"), plain, names, o, nil)
	if m.summaries > without.summaries+1 {
		t.Errorf("%d summaries, %d without instructions", m.summaries, without.summaries)
	}
	wantTimes(t, m, map[string]int{keptDoc: 1, keptLocal: 1, keptFolder: 1})
}

// With the instructions the last read does not fit: the read is what the
// model needs, and the log says once what it goes without.
func TestKeptInstructions_ALimitTooSmall(t *testing.T) {
	r, names := manyFiles(t, true)
	var out bytes.Buffer
	o := worker
	o.MaxPromptBytes, o.Debug, o.Logger = 13000, true, log.New(&out, "", 0)
	m, _ := runLong(t, runCtx("r1", "task_1"), r, names, o, nil)
	wantTimes(t, m, map[string]int{keptDoc: 0, keptFolder: 0})
	for i, req := range m.requests[1:] {
		if !strings.Contains(req, "some line of code") {
			t.Errorf("request %d is without the read before it", i+2)
		}
	}
	for _, file := range []string{"ORCHESTRA.md", "e/ORCHESTRA.md"} {
		if n := strings.Count(out.String(), "too small for the instructions of "+file+":"); n != 1 {
			t.Errorf("said %d times of %s", n, file)
		}
	}
	if strings.Contains(out.String(), keptDoc) {
		t.Error("the text is in the log")
	}
}

func TestKeptInstructions_AnAgentWithMemory(t *testing.T) {
	r, names := manyFiles(t, true)
	m, _ := runLong(t, runCtx("r1", ""), r, names, Options{Mode: ModeBuild, MaxPromptBytes: 50000}, nil)
	if !strings.Contains(m.last(), agenthistory.GapMarkerPrefix) {
		t.Fatal("precondition: the request is cut")
	}
	wantTimes(t, m, map[string]int{keptDoc: 1, keptLocal: 1, keptFolder: 1})
}

// A resumed run may be in another process: what was given is only in its
// history.
func TestKeptInstructions_AResumedRun(t *testing.T) {
	for name, limit := range map[string]int{"whole": 20 << 20, "summarised": 60000} {
		t.Run(name, func(t *testing.T) {
			r, names := manyFiles(t, false)
			o := worker
			o.MaxPromptBytes, o.CompactThresholdPct, o.HistoryPruneKeepRecent = limit, 60, 1
			ctx := runCtx("r1", "task_1")
			_, hist := runLong(t, ctx, r, names, o, nil)
			if name == "summarised" != strings.HasPrefix(hist[0].Content, checkpointHeader) {
				t.Fatal("precondition: the history is " + name)
			}
			next, err := tools.NewRunner(r.WorkspaceRoot(), tools.RunnerOptions{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = next.Close() })
			m, _ := runLong(t, ctx, next, []string{"e/last.go"}, o, hist)
			if !strings.Contains(m.requests[0], keptDoc) {
				t.Error("the first request is without the document")
			}
			wantTimes(t, m, map[string]int{keptDoc: 1, keptLocal: 1, keptFolder: 1})
		})
	}
}

func TestWithoutRepeats(t *testing.T) {
	answer := func(content string) llm.Message {
		data, err := json.Marshal(map[string]string{"content": content})
		if err != nil {
			t.Fatal(err)
		}
		return llm.Message{Role: llm.RoleTool, ToolCallID: "x", Content: string(data)}
	}
	both := "<system-reminder>\nInstructions from e/ORCHESTRA.md:\nE \"1\"\n\n---\n\nE 2\n\n---\n\nInstructions from ORCHESTRA.md:\nDOC\n</system-reminder>\n\n1|x"
	folder := "<system-reminder>\nInstructions from e/CLAUDE.md:\nE 3\n</system-reminder>\n\n1|y"
	quoted := "1|<system-reminder>\n2|Instructions from ORCHESTRA.md:\n3|no\n4|</system-reminder>"
	outside := answer(both)
	outside.Content = spotlight("web", outside.Content)
	in := []llm.Message{{Role: llm.RoleSystem}, {Role: llm.RoleUser, Content: "q"}, answer(both), answer(folder), answer(quoted), outside}
	before := slices.Clone(in)

	out := withoutRepeats(in, nil)
	want := answer("<system-reminder>\nInstructions from ORCHESTRA.md:\nDOC\n</system-reminder>\n\n1|x")
	if out[2].Content != want.Content {
		t.Errorf("got  %s\nwant %s", out[2].Content, want.Content)
	}
	for i := 3; i < len(in); i++ {
		if out[i].Content != in[i].Content {
			t.Errorf("message %d is changed: %s", i, out[i].Content)
		}
	}
	if out = withoutRepeats(in, map[string]bool{".": true, "e": true}); out[2].Content != answer("1|x").Content || out[3].Content != answer("1|y").Content {
		t.Errorf("got %s and %s", out[2].Content, out[3].Content)
	}
	for i := range in {
		if in[i].Content != before[i].Content {
			t.Errorf("the caller's message %d is changed", i)
		}
	}
}

// A rule that changed since the history was written comes with the next read,
// in the old one's place.
func TestKeptInstructions_ARuleChangedMeanwhile(t *testing.T) {
	r, names := manyFiles(t, false)
	o := worker
	o.MaxPromptBytes = 20 << 20
	ctx := runCtx("r1", "task_1")
	_, hist := runLong(t, ctx, r, names, o, nil)
	if err := os.WriteFile(filepath.Join(r.WorkspaceRoot(), "e", "ORCHESTRA.md"), []byte("NEW RULE"), 0o644); err != nil {
		t.Fatal(err)
	}
	next, err := tools.NewRunner(r.WorkspaceRoot(), tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = next.Close() })
	m, _ := runLong(t, ctx, next, []string{"e/last.go"}, o, hist)
	wantTimes(t, m, map[string]int{keptDoc: 1, keptFolder: 0, "NEW RULE": 1})
}

// Rules that did not fit beside one large read come with a smaller one.
func TestKeptInstructions_ASmallReadAfterALargeOne(t *testing.T) {
	r := docProject(t, map[string]string{
		"e/ORCHESTRA.md": strings.Repeat("folder rule ", 50) + keptFolder,
		"e/large.go":     "package e\n" + strings.Repeat("// some line of code\n", 180),
		"e/small.go":     "package e\n",
	})
	var out bytes.Buffer
	o := worker
	o.MaxPromptBytes, o.Debug, o.Logger = 13000, true, log.New(&out, "", 0)
	m, _ := runLong(t, runCtx("r1", "task_1"), r, []string{"e/large.go", "e/small.go"}, o, nil)
	if !strings.Contains(m.requests[1], "some line of code") || strings.Contains(m.requests[1], keptFolder) {
		t.Fatal("precondition: the large read fits without the rules only")
	}
	wantTimes(t, m, map[string]int{keptFolder: 1})
	if n := strings.Count(out.String(), "too small for the instructions of e/ORCHESTRA.md:"); n != 1 {
		t.Errorf("said %d times", n)
	}
}

// overflowModel has a window smaller than the agent believes.
type overflowModel struct {
	longModel
	window, refused int
	again           int // refused right after a refusal
	wasRefused      bool
}

func (m *overflowModel) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	size := toolDefsBytes(req.Tools) + messagesBytes(req.Messages)
	if len(req.Tools) > 0 && size > m.window*4 {
		m.refused++
		if m.wasRefused {
			m.again++
		}
		m.wasRefused = true
		return nil, fmt.Errorf("request failed (status 400): This model's maximum context length is %d tokens. "+
			"However, you requested 0 output tokens and your prompt contains at least %d input tokens, for a total of at least %d tokens.", m.window, size/4, size/4)
	}
	if len(req.Tools) > 0 {
		m.wasRefused = false
	}
	return m.longModel.Complete(ctx, req)
}

// The provider refuses a request, the history is cut below its window, and the
// document that comes back does not push the retry over it again.
func TestKeptInstructions_AWindowTheProviderKnows(t *testing.T) {
	for _, window := range []int{12000, 15000, 18000} {
		t.Run(fmt.Sprint(window), func(t *testing.T) {
			v, err := schema.NewValidator()
			if err != nil {
				t.Fatal(err)
			}
			run := func(r *tools.Runner, names []string) (*overflowModel, error) {
				m := &overflowModel{longModel: longModel{files: names}, window: window}
				o := worker
				o.MaxPromptBytes, o.MaxSteps, o.HistoryPruneKeepRecent = 20<<20, 30, 1
				a, err := New(m, v, r, o)
				if err != nil {
					t.Fatal(err)
				}
				_, _, err = a.Run(runCtx("r1", "task_1"), nil, "do the work")
				return m, err
			}
			r, names := manyFiles(t, true)
			plain, plainErr := run(docProject(t, withoutRules(t, r, names)), names)
			m, err := run(r, names)
			if plainErr != nil || plain.refused == 0 {
				t.Fatalf("precondition: a refused run that recovers: %v, %d", plainErr, plain.refused)
			}
			if m.again > 0 {
				t.Errorf("%d retries are refused again", m.again)
			}
			if err != nil || m.step != len(names)+1 {
				t.Fatalf("the run ends after %d steps: %v", m.step, err)
			}
			wantTimes(t, &m.longModel, map[string]int{keptDoc: 1, keptLocal: 1})
		})
	}
}
