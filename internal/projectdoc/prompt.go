package projectdoc

import (
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

// PromptOptions says what of a document goes into a request.
type PromptOptions struct {
	Topics    []TopicID           // empty: all of them and the other text; else only these
	MaxTokens int                 // 0: TotalLimit
	Expand    func(string) string // puts in the files a text names with @; nil: none
	File      string              // the file the mark of a cut names; "": FileName
	Whole     bool                // nothing is cut, only the marker and bare headings go
}

// ForPrompt is the text the model reads: the topics in file order, each cut
// from its end to its limit, and the other text in what the topics left of the
// whole. A line that names the file stands where something was cut. Headings
// and those lines come on top of the limits and take under 200 letters.
//
// Files are put in before the cut and inside their topic, so a file with
// headings of its own adds no topic and takes no other's room.
func (d Document) ForPrompt(o PromptOptions) string {
	max := o.MaxTokens
	if max <= 0 {
		max = TotalLimit
	}
	limit := func(t Topic) int { return t.Limit * runesPerToken }
	if o.Whole {
		max = math.MaxInt32
		limit = func(Topic) int { return math.MaxInt32 }
	}
	file := o.File
	if file == "" {
		file = FileName
	}
	text := func(s string) string {
		if s != "" && o.Expand != nil {
			s = cleanText(o.Expand(s))
		}
		return s
	}
	cutMark := "… " + file

	left := max * runesPerToken
	sections := make([]string, len(d.parts))
	for i, p := range d.parts {
		if p.topic == "" || len(o.Topics) > 0 && !slices.Contains(o.Topics, p.topic) {
			continue
		}
		s := text(bodyText(p.body))
		if s == "" {
			continue
		}
		topic, _ := TopicByID(p.topic)
		s, cut := shorten(s, min(limit(topic), left))
		left -= utf8.RuneCountInString(s)
		_, title := heading(lineText(p.head))
		sections[i] = join("\n", "## "+title, s, when(cut, cutMark))
	}
	if len(o.Topics) == 0 {
		first := true
		for i, p := range d.parts {
			if p.topic != "" {
				continue
			}
			s := text(bodyText(p.body))
			if s == "" {
				continue
			}
			if !first {
				left -= 2 // the blank line that parts it from the piece before
			}
			first = false
			s, cut := shorten(s, left)
			left -= utf8.RuneCountInString(s)
			sections[i] = join("\n", s, when(cut, cutMark))
			if cut {
				break // one mark is enough for all that follows
			}
		}
	}
	return join("\n\n", sections...)
}

func when(ok bool, s string) string {
	if ok {
		return s
	}
	return ""
}

// join joins the parts that are not empty.
func join(sep string, parts ...string) string {
	return strings.Join(slices.DeleteFunc(slices.Clone(parts), func(s string) bool { return s == "" }), sep)
}

// shorten cuts text from its end to max letters. A code block left open, by
// the cut or by the text, is closed within them: it would take the headings
// that follow for its own lines.
func shorten(text string, max int) (string, bool) {
	for room := max; room > 0; {
		s := cutAt(text, room)
		open := openFence(s)
		if open.mark == "" {
			return s, s != text
		}
		closing := "\n" + strings.Repeat(" ", open.width) + open.mark
		if utf8.RuneCountInString(s+closing) <= max {
			return s + closing, s != text
		}
		room = min(room-1, max-utf8.RuneCountInString(closing))
	}
	return "", text != ""
}

// cutAt is the first max letters of text, back to a line's end or a word's if
// that loses less than half.
func cutAt(text string, max int) string {
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	s := string(r[:max])
	if r[max] != '\n' {
		for _, sep := range []string{"\n", " "} {
			if i := strings.LastIndex(s, sep); i > len(s)/2 {
				s = s[:i]
				break
			}
		}
	}
	return strings.TrimRight(s, " \t\r\n")
}
