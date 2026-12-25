package sitter

// #include "bounds.h"
import "C"

import "errors"

// ErrTooComplex is a parse given up because a bound of the core's was reached:
// the readings kept of an ambiguous text, or what the grammar's scanner keeps.
// It depends on the text and the grammar alone, not on time.
var ErrTooComplex = errors.New("too complex to parse")

// ScannerCheck is how the state of a grammar's own scanner is looked at.
type ScannerCheck int

const (
	ScannerCheckNone ScannerCheck = C.TSScannerCheckNone
	// ScannerCheckRoom: the state is a byte for each open string and may not
	// fill its buffer (Kotlin).
	ScannerCheckRoom ScannerCheck = C.TSScannerCheckRoom
	// ScannerCheckRuby: the state has to be as long as its own lengths say.
	ScannerCheckRuby ScannerCheck = C.TSScannerCheckRuby
)

// Work is what the last parse took, counted and not timed.
func (p *Parser) Work() uint64 { return uint64(C.ts_parser_work(p.c)) }

// SetScannerCheck chooses the check for the language the parser is set to.
func (p *Parser) SetScannerCheck(c ScannerCheck) {
	C.ts_parser_set_scanner_check(p.c, C.TSScannerCheck(c))
}
