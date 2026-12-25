package memory

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/projectdoc"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// LocalInstructionsFile is the person's own file beside the project document.
const LocalInstructionsFile = localOrchestraFile

// ProjectDocOptions says which agent the document is for.
type ProjectDocOptions struct {
	Lead bool // hands the work out: what the project is and its commands are enough
}

// leadDocTokens is the Lead's part of the document: "About", "Commands" and
// the line that says what else there is.
const leadDocTokens = 400

// ProjectDoc is the project document as an agent is given it, and the file it
// is from: ORCHESTRA.md or the first of its fallbacks that has text. Its size
// is the document's own (projectdoc.TotalLimit) and depends on no setting of
// the memory. Both are empty when the project has none; ORCHESTRA.local.md is
// personal and not a part of it (LocalInstructions).
func (s *Store) ProjectDoc(o ProjectDocOptions) (text, file string) {
	if s.workspaceRoot == "" {
		return "", ""
	}
	raw, file := teamFile(s.workspaceRoot, s.workspaceRoot)
	doc := projectdoc.Parse([]byte(raw))
	opts := projectdoc.PromptOptions{
		File:   file,
		Expand: func(text string) string { return expandImports(text, s.workspaceRoot, s.workspaceRoot) },
	}
	if o.Lead {
		opts.Topics = []projectdoc.TopicID{projectdoc.TopicAbout, projectdoc.TopicCommands}
		note := leftOut(doc, opts.Topics)
		opts.MaxTokens = leadDocTokens - projectdoc.Tokens(note)
		if text = doc.ForPrompt(opts); text != "" {
			if note != "" {
				text += "\n\n" + note
			}
			return text, file
		}
		// Neither is there: the start of the file, whose cuts name it.
		opts.Topics, opts.MaxTokens = nil, leadDocTokens
	}
	if text = doc.ForPrompt(opts); text == "" {
		return "", ""
	}
	return text, file
}

// leftOut tells an agent given only some topics what else the document has and
// how to read it; empty when that is nothing.
func leftOut(doc projectdoc.Document, given []projectdoc.TopicID) string {
	// Headings alone are nothing to read.
	says := func(text string) bool { return !projectdoc.Parse([]byte(text)).Silent() }
	var names []string
	for _, t := range projectdoc.Topics {
		if !slices.Contains(given, t.ID) && says(doc.Text(t.ID)) {
			names = append(names, t.Title(doc.Lang()))
		}
	}
	if says(doc.Rest()) {
		names = append(names, "the text outside the topics")
	}
	if len(names) == 0 {
		return ""
	}
	return "Not shown here: " + strings.Join(names, ", ") + `. Read it with memory_read{"layer":"orchestra"}.`
}

// LocalInstructions is the project's ORCHESTRA.local.md, cut to the size of a
// folder's instructions.
func (s *Store) LocalInstructions() (text, file string) {
	if s.workspaceRoot == "" {
		return "", ""
	}
	if text = readLocalOrchestra(s.workspaceRoot, s.workspaceRoot); text == "" {
		return "", ""
	}
	return truncateHead(text, s.cfg.LazyBytes()), localOrchestraFile
}

// FolderInstructions is the instruction file of dir itself, ORCHESTRA.local.md
// included, and its name; empty when dir has none.
func (s *Store) FolderInstructions(dir string) (text, file string) {
	if s.workspaceRoot == "" {
		return "", ""
	}
	text, file = readOrchestraFile(dir, s.workspaceRoot)
	return truncateHead(text, s.cfg.LazyBytes()), file
}

// teamFile is the first file of the fallback chain in dir that has something
// to say, and its name. Headings alone say nothing: `orchestra init` or a
// person may have made them beside a CLAUDE.md that works. Where no file says
// more, the first with headings other than the bare topics is read: a rule may
// be written as one.
func teamFile(dir, root string) (raw, name string) {
	var first, firstName string
	for _, n := range orchestraFallbackNames {
		data, err := fsutil.ReadInWorkspace(root, filepath.Join(dir, n))
		if err != nil {
			continue
		}
		raw := trimInstructions(string(data))
		if raw == "" {
			continue
		}
		doc := projectdoc.Parse([]byte(expandImports(raw, dir, root)))
		if !doc.Silent() {
			return raw, n
		}
		if first == "" && !doc.Empty() {
			first, firstName = raw, n
		}
	}
	return first, firstName
}

// trimInstructions is an instruction file without the blank lines around it
// and, in a document Orchestra made, without its marker and the headings that
// have nothing under them: those are for the window, not for a model.
func trimInstructions(text string) string {
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if doc := projectdoc.Parse([]byte(text)); doc.Adopted() {
		return doc.ForPrompt(projectdoc.PromptOptions{Whole: true})
	}
	return text
}
