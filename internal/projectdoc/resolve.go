package projectdoc

// ResolveCommands gives the project's commands: those ORCHESTRA.md names, by
// hand or not, and for the kinds it does not, those of the build files. A
// project with neither gives none, and that is no error.
//
// It reads the file on the disk, never the turn's staged edits: a command the
// model changed is not run before a person took the change.
func ResolveCommands(root string) (Commands, error) {
	own, _, err := Open(root).readOwn()
	if err != nil {
		// What the document says is not known, and the build files may say
		// another thing.
		return nil, err
	}
	cs := ParseCommands(Parse(own).Text(TopicCommands), FileName)
	for _, c := range DetectCommands(root) {
		if _, ok := cs.Of(c.Kind); !ok {
			cs = append(cs, c)
		}
	}
	return cs.sorted(), nil
}
