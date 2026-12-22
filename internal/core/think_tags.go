package core

import (
	"strings"
	"sync"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/llm"
)

const (
	thinkOpen  = "<think>"
	thinkClose = "</think>"
)

// splitThinking sends what a model wrote between <think> tags as the reasoning
// it is. Servers of qwen3, deepseek-r1 and the like that do not separate it
// stream it as the start of the answer; the TUI used to take it out for itself,
// and the other clients showed the tags.
func splitThinking(next func(agent.AgentEvent)) func(agent.AgentEvent) {
	var mu sync.Mutex
	var s thinkSplitter
	return func(ev agent.AgentEvent) {
		mu.Lock()
		defer mu.Unlock()
		if ev.Stream.Kind == llm.StreamEventReasoningDelta {
			next(ev)
			return
		}
		var thought, text string
		if ev.Stream.Kind == llm.StreamEventMessageDelta {
			thought, text = s.feed(ev.Stream.Content)
		} else {
			// The model's call is over or paused: what was held back as the
			// start of a tag is no tag.
			thought, text = s.end()
		}
		send := func(kind llm.StreamEventKind, content string) {
			if content != "" {
				next(agent.AgentEvent{Step: ev.Step, Stream: llm.StreamEvent{Kind: kind, Content: content}})
			}
		}
		send(llm.StreamEventReasoningDelta, thought)
		send(llm.StreamEventMessageDelta, text)
		if ev.Stream.Kind != llm.StreamEventMessageDelta {
			next(ev)
		}
	}
}

// thinkSplitter tells the thought from the answer in the text of one model
// call. A thought comes first: once the answer has begun, "<think>" in it is
// the answer talking about the tag.
type thinkSplitter struct {
	inThink  bool
	answered bool
	// carry is the end of the last piece that may be the start of a tag.
	carry string
}

func (s *thinkSplitter) feed(delta string) (thought, text string) {
	buf := s.carry + delta
	s.carry = ""
	for buf != "" {
		if s.answered {
			return thought, text + buf
		}
		tag, out := thinkOpen, &text
		if s.inThink {
			tag, out = thinkClose, &thought
		}
		i := strings.Index(buf, tag)
		if i < 0 {
			hold := tagPrefix(buf, tag)
			said := buf[:len(buf)-hold]
			*out += said
			if !s.inThink && strings.TrimSpace(said) != "" {
				s.answered = true
				text += buf[len(buf)-hold:]
				return thought, text
			}
			s.carry = buf[len(buf)-hold:]
			return thought, text
		}
		if !s.inThink && strings.TrimSpace(buf[:i]) != "" {
			s.answered = true
			return thought, text + buf
		}
		*out += buf[:i]
		buf = buf[i+len(tag):]
		s.inThink = !s.inThink
	}
	return thought, text
}

// end gives back what was held and begins anew.
func (s *thinkSplitter) end() (thought, text string) {
	if s.inThink {
		thought = s.carry
	} else {
		text = s.carry
	}
	*s = thinkSplitter{}
	return thought, text
}

// tagPrefix is how many bytes at the end of s could begin tag.
func tagPrefix(s, tag string) int {
	for n := min(len(tag)-1, len(s)); n > 0; n-- {
		if strings.HasSuffix(s, tag[:n]) {
			return n
		}
	}
	return 0
}
