# The core of tree-sitter

A copy of the C core of tree-sitter with its Go binding, taken from
[github.com/smacker/go-tree-sitter](https://github.com/smacker/go-tree-sitter/tree/dd81d9e9be82)
at `v0.0.0-20240827094217-dd81d9e9be82`, the version `go.mod` names. The licence
of the binding is in `LICENSE`. The C core is tree-sitter's own, v0.22.5, under
`LICENSE.tree-sitter`; `umachine.h`, `utf8.h` and `utf16.h` in it are from ICU
(552b01f61127d30d6589aa4bf99468224979b661), under `LICENSE.icu`.

It is here so that the parser's work can be bounded inside the parser. Only
`internal/treeparse` parses with it. The grammars are not copied: they come from
the library, which links its own core along with them, so everything this copy
exports is renamed (`rename.h`), and `Grammar` (`grammar.go`) takes a grammar of
the library's over.

## What was left out

The grammars, `test_grammar.go`, the tests, and the directories of the
repository that belong to neither the core nor the binding.

## What was changed

Added files: `rename.h`, `bounds.h`, `bounds.go`, `grammar.go`, the tests, this
one.

| File | Change |
|---|---|
| `api.h`, `alloc.h` | include `rename.h` first |
| `bindings.go`, `bindings.c`, `bindings.h` | `callReadFunc`, the function Go exports, is `orchestraReadFunc`; `bindings.h` includes `bounds.h`; `convertTSTree` returns `ErrTooComplex` when the parser says so; `BaseTree` has `onClose`, which `Close` calls |
| `stack.c`, `stack__iter` | the subtrees copied for further ways through an ambiguous stack are counted, and over `MAX_ITERATOR_COPIES` in one walk only the first way is followed and `too_complex` is set; every entry walked is counted (`ts_stack_work`) |
| `stack.c`, `stack_node_release` | the nodes to let go of are a list through the nodes (`next_released`) in place of a recursion |
| `stack.c`, `stack_node_add_link`, `ts_stack_merge` | the recursion is bounded by `MAX_MERGE_DEPTH` and `MAX_MERGE_STEPS`; past one, `too_complex` is set |
| `stack.c`, `stack.h` | `ts_stack_too_complex`, `ts_stack_work`; `ts_stack_clear` sets both back |
| `query.c`, `bindings.go` | `ts_query_cursor_set_pause` and `ts_query_cursor_take_pause`: `ts_query_cursor__advance` stops after a number of steps and goes on with the next call, so `NextMatch` can be ended (`SetPause`); `NextCapture`, which would not know of a pause, is left out |
| `bindings.go`, `FilterPredicates` | a pattern of a query is compiled once |
| `lexer.h` | `debug_buffer` has room to spare |
| `lexer.h`, `lexer.c` | the characters read are counted, each time they are (`reads`) |
| `parser.c`, `ts_parser__lex` | the state a scanner has written is checked before it is kept (`ts_parser__external_scanner_state_is_sound`), in the way the parser was told for its language |
| `parser.c`, `ts_parser__past_bounds` | the work of a parse is counted (steps, stack entries, characters read, skipped subtrees taken along) and bounded by what `ts_parser_set_max_work` says; asked in `ts_parser__advance` and `ts_parser_parse`, which gives the parse up |
| `parser.c` | `ts_parser_set_scanner_check`, `ts_parser_set_max_work`, `ts_parser_work`, `ts_parser_too_complex` |

Everything else is as it was. To see it, compare the directory with the module's
in the Go module cache. `TestSameTrees` holds that a text within the bounds gets
the tree the library's core gives it; the `TREES` variable names more
directories to try it on.
