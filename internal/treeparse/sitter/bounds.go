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
	// ScannerCheckRoom: the state may not fill its buffer (Kotlin).
	ScannerCheckRoom ScannerCheck = C.TSScannerCheckRoom
	// ScannerCheckRuby: the state has to read back as it was written.
	ScannerCheckRuby ScannerCheck = C.TSScannerCheckRuby
)

// OnClose has f called once, when the tree is closed.
func (t *BaseTree) OnClose(f func()) { t.onClose = f }

// SetPause has NextMatch ask goOn after so many steps whether to go on looking;
// it finds no more matches when not.
func (qc *QueryCursor) SetPause(steps uint32, goOn func() bool) {
	qc.onPause = goOn
	C.ts_query_cursor_set_pause(qc.c, C.uint32_t(steps))
}

// SetMaxWork is what a parse may take, counted and not timed; 0 is no bound.
func (p *Parser) SetMaxWork(work uint64) { C.ts_parser_set_max_work(p.c, C.uint64_t(work)) }

// Work is what the last parse took, in the same count.
func (p *Parser) Work() uint64 { return uint64(C.ts_parser_work(p.c)) }

// SetScannerCheck chooses the check for the language the parser is set to.
func (p *Parser) SetScannerCheck(c ScannerCheck) {
	C.ts_parser_set_scanner_check(p.c, C.TSScannerCheck(c))
}
