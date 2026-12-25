package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/cmdresult"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/protocol/wire"
)

// printCommandEnv makes the test binary, run as a command, print a long output
// and an error and fail.
const printCommandEnv = "ORCH_TEST_PRINT_COMMAND"

func TestPrintCommandHelper(t *testing.T) {
	if os.Getenv(printCommandEnv) != "1" {
		t.Skip("run by TestSessionTurn_ACommandsResultIsReadable")
	}
	for range 2000 {
		fmt.Println("a line of the output, long enough to matter")
	}
	fmt.Println("the end of the output")
	fmt.Fprintln(os.Stderr, "error: it failed")
	os.Exit(3)
}

// The result of a command, the agent's own or a helper's, reaches the client,
// the chat and the turn's log as a result that can be read; the chat keeps
// less of it.
func TestSessionTurn_ACommandsResultIsReadable(t *testing.T) {
	t.Setenv(printCommandEnv, "1")
	args, err := json.Marshal(map[string]any{"command": os.Args[0], "args": []string{"-test.run=^TestPrintCommandHelper$"}})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := recordCore(t, &scriptedLLM{steps: []step{
		{calls: calls(aCall("own", "bash", string(args)))},
		{calls: calls(aCall("t1", "task", `{"prompt":"run it","subagent_type":"general"}`))},
		{calls: calls(aCall("helpers", "bash", string(args)))},
		{calls: calls(aCall("end", "task_result", `{"content":"ran it"}`))},
		{text: "It failed."},
	}})
	sid := startSession(t, c)
	sent := &events{}
	res, err := c.SessionMessage(context.Background(), SessionMessageParams{
		SessionID: sid, Content: "run it", Mode: "build", Apply: true, AllowExec: true, OnEvent: sent.on,
	})
	if err != nil {
		t.Fatal(err)
	}

	readable := func(where, result string, limit int) {
		t.Helper()
		var got struct {
			ExitCode  int    `json:"exit_code"`
			Stdout    string `json:"stdout"`
			Stderr    string `json:"stderr"`
			Truncated bool   `json:"truncated"`
		}
		if err := json.Unmarshal([]byte(result), &got); err != nil {
			t.Fatalf("%s: %v in %.200q", where, err, result)
		}
		if got.ExitCode != 3 || !got.Truncated || !strings.Contains(got.Stderr, "error: it failed") ||
			!strings.Contains(got.Stdout, "the end of the output") || !strings.Contains(got.Stdout, "bytes left out") {
			t.Fatalf("%s: exit %d, truncated %v, stderr %q", where, got.ExitCode, got.Truncated, got.Stderr)
		}
		// Cut to limit, and no further than the next one down.
		if n := len(got.Stdout) + len(got.Stderr); n > limit || n < limit-64 {
			t.Fatalf("%s: %d bytes of output, limit %d", where, n, limit)
		}
	}
	said := map[string]wire.AgentEvent{}
	for _, ev := range sent.list() {
		if ev.Type == wire.EventToolCallCompleted {
			said[ev.ToolCallID] = ev
		}
	}
	readable("own event", said["own"].Content, cmdresult.EventLimit)
	readable("helper's event", said["helpers"].Content, cmdresult.EventLimit)
	if said["helpers"].Scope != "child" {
		t.Errorf("the helper's event has scope %q", said["helpers"].Scope)
	}

	var rows []sessionfile.UIToolBlock
	for _, m := range getSession(t, c, sid).UIMessages {
		for _, seg := range m.Segments {
			rows = append(rows, seg.Tools...)
		}
	}
	found := false
	for _, tb := range rows {
		if tb.ID == "own" {
			found = true
			readable("session.get", tb.Result, cmdresult.StoredLimit)
		}
	}
	if !found {
		t.Fatal("session.get has no row of the command")
	}

	log, err := c.SessionTrajectory(SessionTrajectoryParams{SessionID: sid, TurnID: res.TurnID})
	if err != nil {
		t.Fatal(err)
	}
	logged := 0
	for _, ev := range log.Events {
		var data wire.AgentEvent
		if json.Unmarshal(ev.Data, &data) == nil && data.Type == wire.EventToolCallCompleted &&
			(data.ToolCallID == "own" || data.ToolCallID == "helpers") {
			logged++
			readable("session.trajectory", data.Content, cmdresult.EventLimit)
		}
	}
	if logged != 2 {
		t.Errorf("the log has %d of the two results", logged)
	}
}
