#ifndef ORCHESTRA_TREE_SITTER_BOUNDS_H_
#define ORCHESTRA_TREE_SITTER_BOUNDS_H_

#include "./api.h"

// What this copy adds to the parser's interface: a text whose parse would go
// past a bound is given up, and the parser says so.

// How the state a grammar's external scanner has written is looked at before
// the scanner reads it again.
typedef enum {
  TSScannerCheckNone,
  // The state may not fill the buffer.
  TSScannerCheckRoom,
  // Ruby's literals and heredocs: the state has to read back as it was written.
  TSScannerCheckRuby,
} TSScannerCheck;

void ts_parser_set_scanner_check(TSParser *self, TSScannerCheck check);

// Whether the last parse was given up because the text is too complex.
bool ts_parser_too_complex(const TSParser *self);

// What a parse may take, counted and not timed; 0 is no bound.
void ts_parser_set_max_work(TSParser *self, uint64_t work);

// After so many steps ts_query_cursor_next_match answers false before its end;
// ts_query_cursor_take_pause tells that from the end, and the next call goes on.
void ts_query_cursor_set_pause(TSQueryCursor *self, uint32_t steps);
bool ts_query_cursor_take_pause(TSQueryCursor *self);

// What the last parse took, in the same count.
uint64_t ts_parser_work(const TSParser *self);

#endif  // ORCHESTRA_TREE_SITTER_BOUNDS_H_
