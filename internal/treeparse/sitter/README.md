# The core of tree-sitter

A copy of the C core of tree-sitter with its Go binding, taken from
[github.com/smacker/go-tree-sitter](https://github.com/smacker/go-tree-sitter/tree/dd81d9e9be82)
at `v0.0.0-20240827094217-dd81d9e9be82`, the version `go.mod` names. The licence
is in `LICENSE`; `umachine.h`, `utf8.h` and `utf16.h` are from ICU and carry
their own notice.

It is here so that the parser's work can be bounded inside the parser. Only
`internal/treeparse` parses with it. The grammars are not copied: they come from
the library, which links its own core along with them, so everything this copy
exports is renamed (`rename.h`), and `Grammar` (`grammar.go`) takes a grammar of
the library's over.

## What was left out

The grammars, `test_grammar.go`, the tests, and the directories of the
repository that belong to neither the core nor the binding.

## What was changed

Added files: `rename.h`, `grammar.go`, `grammar_test.go`, this one.

| File | Change |
|---|---|
| `api.h`, `alloc.h` | include `rename.h` first |
| `bindings.go`, `bindings.c`, `bindings.h` | `callReadFunc`, the function Go exports, is `orchestraReadFunc` |

Everything else is as it was. To see it, compare the directory with the module's
in the Go module cache.
