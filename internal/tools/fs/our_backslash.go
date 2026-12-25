package fs

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/defuse"
	"github.com/orchestra/orchestra/protocol"
)

// hintOurBackslash adds a hint to the error of a search that found nothing in the
// file at path, when the search differs from the file only by the backslash that
// internal/defuse puts into text from outside: matches, asked about the search
// without it, says whether it stands there exactly once. The search is not mended:
// the model sends the edit again.
func hintOurBackslash(err error, path, search string, matches func(search string) bool) error {
	pe, ok := protocol.AsError(err)
	if !ok || pe.Code != protocol.StaleContent {
		return err
	}
	plain, line := withoutOurBackslash(search)
	if line == 0 || !matches(plain) {
		return err
	}
	data := map[string]any{}
	if was, ok := pe.Data.(map[string]any); ok {
		for k, v := range was {
			data[k] = v
		}
	}
	data["path"] = path
	data["hint"] = fmt.Sprintf("The search matches exactly once without the backslash that this program adds after an opening sign (<, [, ] or one that looks like them) in text from outside (the first is in line %d of the search). The file does not have it: send the edit again without it, and leave it out of the new text too.", line)
	return protocol.NewError(pe.Code, pe.Message, data)
}

// ourBackslashFar is how much of a text behind a backslash defuse is shown.
const ourBackslashFar = 256

// withoutOurBackslash is search without the backslashes that defuse.Tags would put
// back, and the line of the first one, 0 if there is none. Text copied out of a
// JSON answer has two of them for one, and four where the JSON is a string in JSON.
func withoutOurBackslash(search string) (plain string, line int) {
	var b strings.Builder
	from := 0
	for i := 0; i < len(search); i++ {
		if search[i] != '\\' {
			continue
		}
		n := len(search[i:]) - len(strings.TrimLeft(search[i:], `\`))
		// defuse looks at the sign it puts a backslash behind and at the one before.
		_, sign := utf8.DecodeLastRuneInString(search[:i])
		_, before := utf8.DecodeLastRuneInString(search[:i-sign])
		head, rest := search[i-sign-before:i], search[i+n:]
		rest = rest[:min(len(rest), ourBackslashFar)]
		if sign == 0 || !strings.HasPrefix(defuse.Tags(head+rest), head+`\`) {
			i += n - 1
			continue
		}
		if line == 0 {
			line = 1 + strings.Count(search[:i], "\n")
		}
		b.WriteString(search[from:i])
		from = i + n
		i = from - 1
	}
	return b.String() + search[from:], line
}
