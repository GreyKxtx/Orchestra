package projectcheck

import (
	"path"
	"sort"
)

// Size is how big the project is, by the files of its code graph.
type Size struct {
	Files     int        `json:"files"`
	Lines     int        `json:"lines"`
	Folders   int        `json:"folders"` // that have code in them or below
	Links     int        `json:"links"`   // from a file to what of the project it imports
	Languages []Language `json:"languages,omitempty"`
}

// Language is a language's part of the project.
type Language struct {
	Name  string `json:"name"`
	Files int    `json:"files"`
	Lines int    `json:"lines"`
}

// dialects are what the graph tells apart and a person does not.
var dialects = map[string]string{"tsx": "typescript", "jsx": "javascript"}

// sizeOf counts the files; the languages come the most lines first.
func sizeOf(sources []source, links int) Size {
	size := Size{Links: links}
	folders, languages := map[string]bool{}, map[string]*Language{}
	for _, s := range sources {
		size.Files++
		size.Lines += s.lines
		for d := path.Dir(s.Path); d != "." && !folders[d]; d = path.Dir(d) {
			folders[d] = true
		}
		name := s.Language
		if of, ok := dialects[name]; ok {
			name = of
		}
		if languages[name] == nil {
			languages[name] = &Language{Name: name}
		}
		languages[name].Files++
		languages[name].Lines += s.lines
	}
	size.Folders = len(folders)
	for _, name := range sorted(languages) {
		size.Languages = append(size.Languages, *languages[name])
	}
	sort.SliceStable(size.Languages, func(a, b int) bool { return size.Languages[a].Lines > size.Languages[b].Lines })
	return size
}
