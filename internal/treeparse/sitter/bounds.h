#ifndef ORCHESTRA_TREE_SITTER_BOUNDS_H_
#define ORCHESTRA_TREE_SITTER_BOUNDS_H_

#include "./api.h"

// What this copy adds to the parser's interface: a text whose parse would go
// past a bound is given up, and the parser says so.

// How the state a grammar's external scanner has written is looked at before
// the scanner reads it again.
typedef enum {
  TSScannerCheckNone,
  // One byte for each open string: the state may not fill the buffer.
  TSScannerCheckRoom,
  // Ruby's literals and heredocs, whose lengths are written as one byte each:
  // read back, the state has to come out as long as it is.
  TSScannerCheckRuby,
} TSScannerCheck;

void ts_parser_set_scanner_check(TSParser *self, TSScannerCheck check);

// Whether the last parse was given up because the text is too complex.
bool ts_parser_too_complex(const TSParser *self);

// What the last parse took, counted and not timed.
uint64_t ts_parser_work(const TSParser *self);

#endif  // ORCHESTRA_TREE_SITTER_BOUNDS_H_
