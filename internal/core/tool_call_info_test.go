package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	iofs "io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/attachments"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/tools/web"
	"github.com/orchestra/orchestra/internal/trajectory"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

const tinyPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="

type pagePanel struct{}

func (pagePanel) Call(context.Context, string, map[string]any) (json.RawMessage, error) {
	return json.Marshal(map[string]string{"image": tinyPNG})
}

// What the agent knows of a call goes out on its events, a subagent's too.
func TestEmitAgentStreamEvent_CarriesTheCall(t *testing.T) {
	var sent []any
	notify := func(_ string, params any) { sent = append(sent, params) }
	code, ms := 0, int64(0)
	child := &ChildScopeMeta{TaskID: "t1"}
	emitAgentStreamEvent(notify, EventEnvelope{TurnID: "T"}, child, agent.AgentEvent{
		Step:   2,
		Stream: llm.StreamEvent{Kind: llm.StreamEventToolCallCompleted, ToolCallID: "c1", ToolCallName: "bash"},
		Call: &agent.CallInfo{Target: &wire.ToolTarget{Action: wire.ActionRun}, ExitCode: &code, DurationMS: &ms,
			Attachments: []wire.EventAttachment{{Path: "p", MIME: "image/png"}}},
	})
	emitAgentStreamEvent(notify, EventEnvelope{TurnID: "T"}, child, agent.AgentEvent{
		Stream: llm.StreamEvent{Kind: llm.StreamEventExecOutput, ToolCallID: "c1", Content: "out"},
	})
	b, err := json.Marshal(sent)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"target":{"action":"run"}`, `"exit_code":0`, `"duration_ms":0`,
		`"attachments":[{"path":"p","mime":"image/png"}]`, `"scope":"child"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %s in %s", want, b)
		}
	}
	if chunk, ok := sent[1].(wire.ExecOutputChunk); !ok || chunk.ToolCallID != "c1" || chunk.TaskID != "t1" {
		t.Errorf("chunk %+v", sent[1])
	}
}

func TestScreenshot_IsKeptWithTheChat(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{steps: []step{
		{calls: calls(aCall("s1", "browser.screenshot", `{}`))},
		{text: "That is the page."},
	}})
	sid := startSession(t, c)
	sent := &events{}
	ctx := web.WithPanel(context.Background(), pagePanel{}, web.PanelPermits{})
	// apply is off: the shot is a record of the chat, not an edit of the project.
	if _, err := c.SessionMessage(ctx, SessionMessageParams{
		SessionID: sid, Content: "look at the page", Mode: "build", AllowBrowser: true, OnEvent: sent.on,
	}); err != nil {
		t.Fatal(err)
	}

	var shot wire.EventAttachment
	for _, ev := range sent.list() {
		if ev.Type == wire.EventToolCallCompleted && len(ev.Attachments) == 1 {
			shot = ev.Attachments[0]
		}
	}
	if shot.MIME != "image/png" || !strings.HasPrefix(shot.Path, ".orchestra/attachments/") {
		t.Fatalf("the event names no shot: %+v", shot)
	}
	file := filepath.Join(root, filepath.FromSlash(shot.Path))
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}

	kept := func(rows []sessionfile.UIMessage) (out []sessionfile.UIToolAttachment) {
		for _, m := range rows {
			for _, seg := range m.Segments {
				for _, tb := range seg.Tools {
					out = append(out, tb.Attachments...)
				}
			}
		}
		return out
	}
	want := []sessionfile.UIToolAttachment{{Path: shot.Path, MIME: shot.MIME}}
	if got := kept(getSession(t, c, sid).UIMessages); len(got) != 1 || got[0] != want[0] {
		t.Errorf("session.get names %+v", got)
	}
	disk, err := sessionfile.Load(root, sid)
	if err != nil {
		t.Fatal(err)
	}
	if got := kept(disk.UIMessages); len(got) != 1 || got[0] != want[0] {
		t.Errorf("the saved chat names %+v", got)
	}
	got, err := c.AttachmentsGet(AttachmentsGetParams{Path: shot.Path})
	if err != nil {
		t.Fatal(err)
	}
	if got.MIME != "image/png" || got.Data != tinyPNG {
		t.Errorf("attachments.get: %s, %d characters", got.MIME, len(got.Data))
	}

	// The shot goes with the chat.
	if err := c.SessionClose(context.Background(), SessionCloseParams{SessionID: sid}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, iofs.ErrNotExist) {
		t.Fatalf("after the chat was deleted: %v", err)
	}
}

func linkFolder(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v\n%s", err, out)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestAttachmentsGet(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{})
	png, _ := base64.StdEncoding.DecodeString(tinyPNG)
	outside := t.TempDir()
	dir := filepath.Join(root, ".orchestra", "attachments")
	write := func(p string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "a.png"), png)
	write(filepath.Join(dir, "named.txt"), png)
	write(filepath.Join(dir, "words.png"), []byte("not a picture"))
	write(filepath.Join(dir, "page.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
	write(filepath.Join(dir, "most.png"), append(append([]byte(nil), png...), make([]byte, 10*1024*1024-len(png))...))
	write(filepath.Join(dir, "big.png"), append(append([]byte(nil), png...), make([]byte, 10*1024*1024-len(png)+1)...))
	write(filepath.Join(root, "own.png"), png)
	write(filepath.Join(outside, "secret.png"), png)
	write(filepath.Join(dir, "sub", "keep"), nil)
	linkFolder(t, outside, filepath.Join(dir, "out"))
	linkFolder(t, root, filepath.Join(dir, "project"))

	get := func(p string) (*wire.AttachmentsGetResult, error) {
		return c.AttachmentsGet(AttachmentsGetParams{Path: p})
	}
	// attachments.store answers with an absolute path; the type is the
	// content's, whatever the name says.
	for _, p := range []string{".orchestra/attachments/a.png", `.orchestra\attachments\a.png`,
		filepath.Join(dir, "a.png"), ".orchestra/attachments/named.txt", ".orchestra/attachments/most.png"} {
		if runtime.GOOS != "windows" && strings.Contains(p, `\`) {
			continue
		}
		got, err := get(p)
		if err != nil || got.MIME != "image/png" {
			t.Errorf("%s: %v", p, err)
		}
	}
	refused := []string{
		"", "a.png", "own.png", ".orchestra/attachments", ".orchestra/attachments/sub",
		".orchestra/attachments/missing.png", ".orchestra/attachments/words.png", ".orchestra/attachments/page.svg",
		".orchestra/attachments/big.png",
		".orchestra/attachments/../../own.png", ".orchestra/attachments/sub/../a.png",
		"../" + filepath.Base(outside) + "/secret.png",
		filepath.Join(outside, "secret.png"), filepath.Join(root, "own.png"), "/etc/hostname",
		".orchestra/attachments/out/secret.png", ".orchestra/attachments/project/own.png",
		".Orchestra/Attachments/a.png",
	}
	for _, p := range refused {
		got, err := get(p)
		if err == nil {
			t.Errorf("%q was served: %s", p, got.MIME)
			continue
		}
		if _, ok := protocol.AsError(err); !ok {
			t.Errorf("%q: %v is no protocol error", p, err)
		}
		if strings.Contains(err.Error(), root) || strings.Contains(err.Error(), outside) {
			t.Errorf("%q: the answer says where the project is: %v", p, err)
		}
	}
}

// The folder itself may not lead elsewhere.
func TestAttachmentsGet_LinkedFolder(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{})
	png, _ := base64.StdEncoding.DecodeString(tinyPNG)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "a.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".orchestra"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".orchestra", "attachments")
	_ = os.RemoveAll(dir)
	linkFolder(t, outside, dir)
	if _, err := c.AttachmentsGet(AttachmentsGetParams{Path: ".orchestra/attachments/a.png"}); err == nil {
		t.Fatal("served through a folder that leads out of the project")
	}
}

func TestTrajectory_OneTurn(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{steps: []step{
		{text: "Reading.", calls: calls(aCall("c1", "read", `{"path":"a.txt"}`))}, {text: "One."},
		{text: "Two."},
	}})
	sid := startSession(t, c)
	say := func() string {
		t.Helper()
		res, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "go", Mode: "ask", OnEvent: (&events{}).on})
		if err != nil {
			t.Fatal(err)
		}
		return res.TurnID
	}
	first, second := say(), say()

	// A notification that names no turn belongs to the one it was sent in.
	w, err := trajectory.NewWriter(root, sid)
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range []struct {
		typ  string
		data map[string]any
	}{
		{trajectory.TypeTurnStart, map[string]any{"turn_id": "third"}},
		{"workflow/stage_start", map[string]any{"name": "w"}},
		{trajectory.TypeTurnEnd, map[string]any{"turn_id": "third"}},
		{"workflow/stage_done", map[string]any{"name": "w"}},
	} {
		if err := w.Append(rec.typ, rec.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	read := func(turn string) *SessionTrajectoryResult {
		t.Helper()
		got, err := c.SessionTrajectory(SessionTrajectoryParams{SessionID: sid, TurnID: turn})
		if err != nil {
			t.Fatal(err)
		}
		if !got.Recorded || got.Events == nil {
			t.Fatalf("turn %q: %+v", turn, got)
		}
		return got
	}
	all := read("").Events
	counted := 0
	for _, turn := range []string{first, second, "third"} {
		events := read(turn).Events
		counted += len(events)
		if len(events) < 3 || events[0].Type != trajectory.TypeTurnStart || events[len(events)-1].Type != trajectory.TypeTurnEnd {
			t.Fatalf("turn %s: %d events", turn, len(events))
		}
		for _, ev := range events {
			if ev.Type != "workflow/stage_start" && !strings.Contains(string(ev.Data), `"`+turn+`"`) {
				t.Errorf("turn %s has %s %s", turn, ev.Type, ev.Data)
			}
		}
	}
	// Everything but the line sent between turns belongs to exactly one.
	if counted != len(all)-1 {
		t.Errorf("%d events in turns, %d in all", counted, len(all))
	}
	if got := read("no-such-turn").Events; len(got) != 0 {
		t.Errorf("an unknown turn has %d events", len(got))
	}
}

// The same from a subagent the runtime started.
func TestSubagentsCallSaysWhatItTouches(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{steps: []step{
		{calls: calls(aCall("t1", "task", `{"prompt":"read a.txt","subagent_type":"explore"}`))},
		{calls: calls(aCall("c1", "read", `{"path":"a.txt"}`))},
		{calls: calls(aCall("c2", "task_result", `{"content":"alpha"}`))},
		{text: "The helper read it."},
	}})
	sid := startSession(t, c)
	sent := &events{}
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{
		SessionID: sid, Content: "ask a helper", Mode: "build", OnEvent: sent.on,
	}); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, ev := range sent.list() {
		if ev.ToolCallID != "c1" || (ev.Type != wire.EventToolCallReady && ev.Type != wire.EventToolCallCompleted) {
			continue
		}
		seen[ev.Type] = true
		if ev.Scope != "child" || ev.TaskID == "" || ev.Target == nil ||
			*ev.Target != (wire.ToolTarget{Path: "a.txt", Action: wire.ActionRead}) {
			t.Errorf("%s: scope %q, task %q, target %+v", ev.Type, ev.Scope, ev.TaskID, ev.Target)
		}
	}
	if len(seen) != 2 {
		t.Errorf("the helper's read sent %v of its two events", seen)
	}
}

// The sweep at a core's start takes what is a week old, but not a shot that a
// stored chat still names, in its rows or only in its log.
func TestSweep_KeepsTheShotsChatsName(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{})
	sid := startSession(t, c)
	png, _ := base64.StdEncoding.DecodeString(tinyPNG)
	var shots []string
	for range 3 {
		rel, _, err := attachments.SaveShot(root, png)
		if err != nil {
			t.Fatal(err)
		}
		shots = append(shots, rel)
	}
	inRows, inLog, inNone := shots[0], shots[1], shots[2]
	if err := sessionfile.Save(root, &sessionfile.Snapshot{Version: sessionfile.Version, ID: "other",
		UIMessages: []sessionfile.UIMessage{{Role: "assistant", ToolBlocks: []sessionfile.UIToolBlock{{
			Name: "browser.screenshot", Attachments: []sessionfile.UIToolAttachment{{Path: inRows, MIME: "image/png"}},
		}}}}}); err != nil {
		t.Fatal(err)
	}
	w, err := trajectory.NewWriter(root, sid)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Append(wire.NotifyAgentEvent, wire.AgentEvent{Type: wire.EventToolCallCompleted,
		Attachments: []wire.EventAttachment{{Path: inLog, MIME: "image/png"}}}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	photo := filepath.Join(root, ".orchestra", "attachments", "photo.png")
	if err := os.WriteFile(photo, png, 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-artifactTTL - time.Hour)
	for _, file := range append([]string{".orchestra/attachments/photo.png"}, shots...) {
		if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(file)), old, old); err != nil {
			t.Fatal(err)
		}
	}
	cleanupWorkspaceArtifacts(root)
	for file, want := range map[string]bool{inRows: true, inLog: true, inNone: false, ".orchestra/attachments/photo.png": false} {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(file)))
		if (err == nil) != want {
			t.Errorf("%s: kept %v, want %v", file, err == nil, want)
		}
	}
}
