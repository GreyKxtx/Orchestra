package core

import (
	"context"
	"sync"

	"github.com/orchestra/orchestra/internal/tools"
	toolsession "github.com/orchestra/orchestra/internal/tools/session"
	"github.com/orchestra/orchestra/protocol/wire"
)

// rpcQuestionAsker routes question prompts through the server-initiated
// request function the RPC handler injects (method "question/ask").
//
// Concurrent callers are serialized (FIFO), like rpcPermissionRequester.
// One source used to exist — the agent's question tool, inside a turn — but
// MCP elicitation now asks from a server goroutine, so two can overlap. The
// clients cannot take that: the TUI holds a single questionModal and a single
// questionReqID (ui/tui/app.go:90-91), so a second request overwrites the
// first and the first's caller waits on an answer nobody can send any more.
// A person answers one dialog at a time regardless; the queue makes it
// explicit instead of dropping one. One queue for all chats, then; a turn that
// is stopped leaves it.
type rpcQuestionAsker struct {
	requestFn func(ctx context.Context, method string, params any, result any) error
	queue     askQueue
}

func (r *rpcQuestionAsker) Ask(ctx context.Context, questions []tools.QuestionItem) ([]string, error) {
	if r.requestFn == nil {
		return nil, nil
	}
	if err := r.queue.enter(ctx); err != nil {
		return nil, err
	}
	defer r.queue.leave()
	var resp struct {
		Answers []string `json:"answers"`
	}
	env := askedBy(ctx)
	req := wire.QuestionAsk{SessionID: env.SessionID, TurnID: env.TurnID}
	req.Agent, req.TaskID = toolsession.AskerFrom(ctx)
	for _, q := range questions {
		req.Questions = append(req.Questions, wire.QuestionItem{Question: q.Question, Options: q.Options})
		if q.Kind != "" {
			req.Kind = q.Kind
		}
	}
	if err := r.requestFn(ctx, wire.RequestQuestionAsk, req, &resp); err != nil {
		return nil, err
	}
	return resp.Answers, nil
}

// askQueue lets one caller at a time through, in the order they came. Unlike a
// mutex it can be left while waiting: a turn stopped behind another chat's
// dialog used to run until somebody answered that. The zero value is ready.
type askQueue struct {
	once sync.Once
	turn chan struct{}
}

func (q *askQueue) enter(ctx context.Context) error {
	q.once.Do(func() { q.turn = make(chan struct{}, 1) })
	select {
	case q.turn <- struct{}{}:
		// Both may be ready at once: the one before it left as this turn was
		// stopped. A stopped turn puts up no dialog.
		if err := ctx.Err(); err != nil {
			q.leave()
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (q *askQueue) leave() { <-q.turn }
