package projectdoc

// New is a new document: Marker, the six headings, and "Stack" and "Commands"
// from the build files in root. There is nothing else in it, no title and no
// hint: any text at all would stop another instructions file being read.
func New(root, lang string) Document {
	stack, _ := TopicByID(TopicStack)
	return blank(lang).
		With(TopicStack, DetectStack(root, lang, stack.Limit*runesPerToken)).
		With(TopicCommands, RenderCommands(DetectCommands(root), lang))
}

// blank is a document of six empty topics.
func blank(lang string) Document {
	d := Parse([]byte(Marker + "\n"))
	for _, t := range Topics {
		d = d.with(t.ID, "", lang)
	}
	return d
}
