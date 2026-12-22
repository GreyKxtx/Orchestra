package uimodel

import "strings"

// SegmentKind identifies one chronological slice of an assistant turn.
type SegmentKind string

const (
	SegmentReasoning SegmentKind = "reasoning"
	SegmentText      SegmentKind = "text"
	SegmentTools     SegmentKind = "tools"
	SegmentNotice    SegmentKind = "notice"
	SegmentTodos     SegmentKind = "todos"
)

// Segment is one chronological part of an assistant message.
type Segment struct {
	Kind       SegmentKind
	Text       string
	Tools      []ToolBlock
	Todos      []TodoItem
	NoticeKind SystemKind

	// step counts a TurnRecorder's steps: what one step says is one
	// paragraph, and can be taken back as one.
	step int
}

// TodoItem is one checklist row in an assistant SegmentTodos.
type TodoItem struct {
	ID      string `json:"id"`
	Content string `json:"content"`
	Status  string `json:"status"`
}

// NormalizeSegments ensures Segments is populated from legacy flat fields.
func (m *Message) NormalizeSegments() {
	if m == nil || m.Role != RoleAssistant {
		return
	}
	if len(m.Segments) == 0 {
		if strings.TrimSpace(m.Reasoning) != "" {
			m.Segments = append(m.Segments, Segment{Kind: SegmentReasoning, Text: m.Reasoning})
		}
		if len(m.ToolBlocks) > 0 {
			m.Segments = append(m.Segments, Segment{
				Kind:  SegmentTools,
				Tools: append([]ToolBlock(nil), m.ToolBlocks...),
			})
		}
		if strings.TrimSpace(m.Text) != "" {
			m.Segments = append(m.Segments, Segment{Kind: SegmentText, Text: m.Text})
		}
		for _, n := range m.Notices {
			if strings.TrimSpace(n.Text) == "" {
				continue
			}
			m.Segments = append(m.Segments, Segment{
				Kind:       SegmentNotice,
				Text:       n.Text,
				NoticeKind: n.Kind,
			})
		}
	} else if len(m.Notices) > 0 && !m.hasNoticeSegments() {
		for _, n := range m.Notices {
			if strings.TrimSpace(n.Text) == "" {
				continue
			}
			m.Segments = append(m.Segments, Segment{
				Kind:       SegmentNotice,
				Text:       n.Text,
				NoticeKind: n.Kind,
			})
		}
	}
	m.syncProjections()
}

func (m *Message) hasNoticeSegments() bool {
	for _, seg := range m.Segments {
		if seg.Kind == SegmentNotice {
			return true
		}
	}
	return false
}

// SyncProjections refreshes flat Text/Reasoning/ToolBlocks/Notices from Segments.
func (m *Message) SyncProjections() { m.syncProjections() }

func (m *Message) syncProjections() {
	if m == nil {
		return
	}
	var reasoning, text string
	var tools []ToolBlock
	var notices []SystemNotice
	for _, seg := range m.Segments {
		switch seg.Kind {
		case SegmentReasoning:
			reasoning = joinParagraphs(reasoning, seg.Text)
		case SegmentText:
			text = joinParagraphs(text, seg.Text)
		case SegmentTools:
			tools = append(tools, seg.Tools...)
		case SegmentNotice:
			if t := strings.TrimSpace(seg.Text); t != "" {
				notices = append(notices, SystemNotice{Kind: seg.NoticeKind, Text: t})
			}
		}
	}
	m.Reasoning = reasoning
	m.Text = text
	m.ToolBlocks = tools
	m.Notices = notices
}

// joinParagraphs puts next after text as a paragraph of its own: two parts of
// an answer with a tool call between them are not one sentence.
func joinParagraphs(text, next string) string {
	if strings.TrimSpace(next) == "" {
		return text
	}
	if text == "" {
		return next
	}
	return strings.TrimRight(text, " \n") + "\n\n" + strings.TrimLeft(next, "\n")
}

// HasVisibleContent reports whether the assistant turn has anything to show.
func (m Message) HasVisibleContent() bool {
	if len(m.Segments) > 0 {
		for _, seg := range m.Segments {
			switch seg.Kind {
			case SegmentReasoning, SegmentText, SegmentNotice:
				if strings.TrimSpace(seg.Text) != "" {
					return true
				}
			case SegmentTools:
				if len(seg.Tools) > 0 {
					return true
				}
			case SegmentTodos:
				if len(seg.Todos) > 0 {
					return true
				}
			}
		}
		return false
	}
	return strings.TrimSpace(m.Reasoning) != "" || strings.TrimSpace(m.Text) != "" || len(m.ToolBlocks) > 0 || len(m.Notices) > 0
}

// FindToolBlockLoc returns segment index and tool index for id, or (-1,-1).
func (m *Message) FindToolBlockLoc(id string) (segIdx, toolIdx int) {
	for si := range m.Segments {
		if m.Segments[si].Kind != SegmentTools {
			continue
		}
		for ti := range m.Segments[si].Tools {
			if id != "" && m.Segments[si].Tools[ti].ID == id {
				return si, ti
			}
		}
	}
	return -1, -1
}
