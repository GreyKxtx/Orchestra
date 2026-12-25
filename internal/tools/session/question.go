package session

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
)

type QuestionItem struct {
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
	// Kind says what the question is for when a client shows it in a way of
	// its own (wire.QuestionAsk.Kind). The agent sets it: a model that writes
	// one in its arguments is not heard.
	Kind string `json:"-"`
}

type QuestionAsker interface {
	Ask(ctx context.Context, questions []QuestionItem) ([]string, error)
}

// AskingAs is ctx for what a subagent, skill or stage asks under it: its
// question names it, as a permission's does (permission.AskingAs).
func AskingAs(ctx context.Context, agent, taskID string) context.Context {
	return context.WithValue(ctx, askerKey{}, asker{agent, taskID})
}

// AskerFrom is who asks under ctx; empty when the turn's own agent does.
func AskerFrom(ctx context.Context) (agent, taskID string) {
	a, _ := ctx.Value(askerKey{}).(asker)
	return a.agent, a.taskID
}

type askerKey struct{}

type asker struct{ agent, taskID string }

type StdinQuestionAsker struct{}

func (s *StdinQuestionAsker) Ask(_ context.Context, questions []QuestionItem) ([]string, error) {
	scanner := bufio.NewScanner(os.Stdin)
	answers := make([]string, 0, len(questions))
	for _, q := range questions {
		fmt.Fprintf(os.Stderr, "\n[Агент спрашивает] %s\n", q.Question)
		if len(q.Options) > 0 {
			for i, opt := range q.Options {
				fmt.Fprintf(os.Stderr, "  %d) %s\n", i+1, opt)
			}
			fmt.Fprint(os.Stderr, "Введите номер варианта или текст: ")
		} else {
			fmt.Fprint(os.Stderr, "Ответ: ")
		}
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("stdin closed")
		}
		answers = append(answers, strings.TrimSpace(scanner.Text()))
	}
	return answers, nil
}
