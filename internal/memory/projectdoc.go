package memory

import (
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/internal/projectdoc"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// ProjectDocOptions says which agent the document is for.
type ProjectDocOptions struct {
	Lead bool // hands the work out: what the project is and its commands are enough
}

// leadDocTokens is the Lead's part of the document, "About" and "Commands"
// whole.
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
		opts.MaxTokens = leadDocTokens
		opts.Topics = []projectdoc.TopicID{projectdoc.TopicAbout, projectdoc.TopicCommands}
		if text = doc.ForPrompt(opts); text != "" {
			return text, file
		}
		opts.Topics = nil // neither is there: the start of the file
	}
	if text = doc.ForPrompt(opts); text == "" {
		return "", ""
	}
	return text, file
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
// to say, and its name. An empty document of ours says nothing: `orchestra
// init` or a person may have made it beside a CLAUDE.md that works.
func teamFile(dir, root string) (raw, name string) {
	for _, n := range orchestraFallbackNames {
		data, err := fsutil.ReadInWorkspace(root, filepath.Join(dir, n))
		if err != nil {
			continue
		}
		raw := trimInstructions(string(data))
		if raw != "" && strings.TrimSpace(expandImports(raw, dir, root)) != "" {
			return raw, n
		}
	}
	return "", ""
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
