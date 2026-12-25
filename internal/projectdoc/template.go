package projectdoc

import (
	_ "embed"
	"regexp"
	"strings"
)

// The files `orchestra init` wrote before the document had topics: advice on
// the tools, the same in every project. Nobody wrote them, so they may be
// replaced; one changed line makes the file its owner's.
var (
	//go:embed old/template-1.md
	oldTemplate1 string
	//go:embed old/template-2.md
	oldTemplate2 string
)

const (
	languagesLine  = "- Language / runtime:"
	languagesField = "{{LANGUAGES}}"
)

// languagesRe is what init put on the line: names of languages. A sentence
// there is a person's.
var languagesRe = regexp.MustCompile(`^(?: [\w+#.-]+(?:, [\w+#.-]+)*)?$`)

// templateLanguages are the names on the languages line of an old template.
func templateLanguages(data []byte) []string {
	for _, line := range templateLines(string(data)) {
		if langs, ok := strings.CutPrefix(line, languagesLine); ok && langs != "" {
			return strings.Split(strings.TrimSpace(langs), ", ")
		}
	}
	return nil
}

func isOldTemplate(data []byte) bool {
	got := templateLines(string(data))
	for _, old := range []string{oldTemplate1, oldTemplate2} {
		want := templateLines(strings.Replace(old, languagesField, "", 1))
		if len(got) != len(want) {
			continue
		}
		same := true
		for i := range want {
			if langs, ok := strings.CutPrefix(got[i], languagesLine); ok && want[i] == languagesLine {
				same = same && languagesRe.MatchString(langs)
			} else {
				same = same && got[i] == want[i]
			}
		}
		if same {
			return true
		}
	}
	return false
}

func templateLines(s string) []string {
	s = strings.ReplaceAll(strings.TrimPrefix(s, byteOrderMark), "\r\n", "\n")
	return strings.Split(strings.TrimRight(s, "\n"), "\n")
}
