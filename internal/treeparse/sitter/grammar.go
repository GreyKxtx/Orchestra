package sitter

import (
	"unsafe"

	library "github.com/smacker/go-tree-sitter"
)

// Both types are one pointer to the grammar's table. A library whose Language
// is not that any more does not compile here.
var _ [unsafe.Sizeof(Language{})]byte = [unsafe.Sizeof(library.Language{})]byte{}

// Grammar is a grammar of the library's as this core takes it. The table is
// constant data the grammar's package holds; nothing is copied.
func Grammar(l *library.Language) *Language {
	if l == nil {
		return nil
	}
	return NewLanguage(*(*unsafe.Pointer)(unsafe.Pointer(l)))
}
