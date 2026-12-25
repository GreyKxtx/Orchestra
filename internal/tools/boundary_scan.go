package tools

import (
	"path"
	"regexp"
	"strings"

	"github.com/orchestra/orchestra/internal/ckg"
)

var (
	goImportLine = regexp.MustCompile("^\\s*(?:import\\s*)?(?:\\(\\s*)?(?:[\\w.]+\\s+)?(\"[^\"\\s]+\"|`[^`\\s]+`)\\s*[);]*\\s*(?://.*)?$")
	pyImportLine = regexp.MustCompile(`^\s*(from\s+[.\w]+\s+import\b.*|import\s+\w.*)$`)
	jsImport     = regexp.MustCompile("\\b(?:from|import|require)\\s*\\(?\\s*(\"[^\"\\s]+\"|'[^'\\s]+'|`[^`\\s$]+`)")
)

// importLines is a text of nothing but the imports that the lines of a text
// look like, each in its own line: for a text the parser cannot read, so that
// something broken beside an import does not hide it. "" when there are none.
func importLines(file, text string) string {
	lines := strings.Split(text, "\n")
	out, any := make([]string, len(lines)), false
	lang := ckg.LanguageFromExt(path.Ext(file))
	for i, line := range lines {
		start := strings.TrimSpace(line)
		if strings.HasPrefix(start, "//") || strings.HasPrefix(start, "*") || strings.HasPrefix(start, "/*") || strings.HasPrefix(start, "#") {
			continue
		}
		switch lang {
		case "go":
			if m := goImportLine.FindStringSubmatch(strings.TrimSuffix(line, "\r")); m != nil {
				out[i] = "import _ " + m[1]
			}
		case "python":
			if m := pyImportLine.FindStringSubmatch(strings.TrimSuffix(line, "\r")); m != nil {
				out[i] = m[1]
				if head, names, ok := strings.Cut(m[1], "import"); ok && strings.HasPrefix(head, "from") && strings.ContainsAny(names, `(\`) {
					out[i] = head + "import *" // its names go on in the next lines
				}
			}
		default:
			for _, m := range jsImport.FindAllStringSubmatch(line, -1) {
				quoted := `"` + strings.Trim(m[1], "\"'`") + `"`
				out[i] += "import " + quoted + ";"
			}
		}
		any = any || out[i] != ""
	}
	if !any {
		return ""
	}
	if lang == "go" {
		out[0] = "package p;" + out[0]
	}
	return strings.Join(out, "\n")
}
