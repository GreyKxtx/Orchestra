package core

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	toolsession "github.com/orchestra/orchestra/internal/tools/session"
	"github.com/orchestra/orchestra/protocol/wire"
)

// A subagent's question names it, as its permission does.
func TestQuestionAskNamesTheSubagent(t *testing.T) {
	var sent wire.QuestionAsk
	a := &rpcQuestionAsker{requestFn: func(_ context.Context, _ string, params, _ any) error {
		sent = params.(wire.QuestionAsk)
		return nil
	}}
	item := []toolsession.QuestionItem{{Question: "which?"}}
	for _, want := range []wire.QuestionAsk{{}, {Agent: "backend", TaskID: "task_1_2"}} {
		ctx := context.Background()
		if want.Agent != "" {
			ctx = toolsession.AskingAs(ctx, want.Agent, want.TaskID)
		}
		if _, err := a.Ask(ctx, item); err != nil {
			t.Fatal(err)
		}
		if sent.Agent != want.Agent || sent.TaskID != want.TaskID {
			t.Errorf("asked as %q %q, want %q %q", sent.Agent, sent.TaskID, want.Agent, want.TaskID)
		}
	}
}

// A connection serves many chats at once: what a turn asks the person says
// whose turn it is, or the client can only show it in the chat on screen.
func TestTurnsQuestionsSayWhoseTheyAre(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{named: map[string][]step{
		"apples": {{calls: calls(aCall("c1", "question", `{"questions":[{"question":"which?","options":["a","b"]}]}`))}, {text: "a"}},
		"pears":  {{calls: calls(aCall("c2", "bash", `{"command":"echo pears"}`))}, {text: "done"}},
	}})
	h := NewRPCHandler(c)
	var mu sync.Mutex
	asked := map[string]map[string]string{} // method → its session_id and turn_id
	h.SetRequester(func(_ context.Context, method string, params, result any) error {
		raw, err := json.Marshal(params)
		if err != nil {
			return err
		}
		var ids map[string]any
		if err := json.Unmarshal(raw, &ids); err != nil {
			return err
		}
		mu.Lock()
		s, _ := ids["session_id"].(string)
		turn, _ := ids["turn_id"].(string)
		asked[method] = map[string]string{"session": s, "turn": turn}
		mu.Unlock()
		answer := `{"approved":true}`
		if method == wire.RequestQuestionAsk {
			answer = `{"answers":["a"]}`
		}
		return json.Unmarshal([]byte(answer), result)
	})
	ids := map[string]string{"apples": startSession(t, c), "pears": startSession(t, c)}
	turns := map[string]string{}
	var wg sync.WaitGroup
	for text, sid := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, _ := json.Marshal(SessionMessageParams{SessionID: sid, Content: text, Mode: "build"})
			res, err := h.Handle(context.Background(), wire.MethodSessionMessage, p)
			if err != nil {
				t.Errorf("%s: %v", text, err)
				return
			}
			mu.Lock()
			turns[text] = res.(*SessionMessageResult).TurnID
			mu.Unlock()
		}()
	}
	wg.Wait()
	for text, method := range map[string]string{"apples": wire.RequestQuestionAsk, "pears": wire.RequestPermission} {
		got := asked[method]
		if got["session"] != ids[text] || got["turn"] != turns[text] || got["turn"] == "" {
			t.Errorf("%s asked as %v, want session %s turn %s", method, got, ids[text], turns[text])
		}
	}
}
