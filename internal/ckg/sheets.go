package ckg

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/internal/treeparse"
)

// A page's links point at the rules of the stylesheets it names, and those are
// read when the page is parsed (web.go, web_jsx.go). A stylesheet the parser
// refuses keeps the rules the graph had of it; so the pages that name it link
// to those, and a page is not parsed again for its sake.

// sheetRules is what one pass, or one overlay, knows of stylesheets.
type sheetRules struct {
	store *Store
	// locked says that the graph's writers are held out already.
	locked bool
	// unread are the stylesheets not read this time, whatever the reason, and
	// read the rules of the others, by path and content.
	unread map[string]bool
	read   map[string][]cssRule
	kept   int // about what read takes
}

type sheetRulesKey struct{}

func (s *Store) newSheetRules(locked bool) *sheetRules {
	return &sheetRules{store: s, locked: locked, unread: map[string]bool{}, read: map[string][]cssRule{}}
}

func withSheetRules(ctx context.Context, r *sheetRules) context.Context {
	return context.WithValue(ctx, sheetRulesKey{}, r)
}

// sheetsFirst orders stylesheets before the files that may link them.
func sheetsFirst(path string) int {
	if strings.EqualFold(filepath.Ext(path), ".css") {
		return 0
	}
	return 1
}

func sheetKey(sheet string, src []byte) string { return sheet + " " + hashBytes(src) }

// noteSheet keeps the rules read from a stylesheet for the pages that link it.
// There is room for some: a sheet that is not among them is read again.
func noteSheet(ctx context.Context, sheet string, src []byte, rules []cssRule) {
	r, _ := ctx.Value(sheetRulesKey{}).(*sheetRules)
	if r == nil {
		return
	}
	size := rulesSize(rules)
	if r.kept+size > maxSheets {
		r.forget()
	}
	r.read[sheetKey(sheet, src)] = rules
	r.kept += size
}

// maxSheets is about how much, in bytes, is kept of the stylesheets read.
const maxSheets = 32 << 20

func (r *sheetRules) forget() { r.read, r.kept = map[string][]cssRule{}, 0 }

func rulesSize(rules []cssRule) int {
	n := 0
	for _, r := range rules {
		n += r.size()
	}
	return n
}

// addRules adds the rules of a stylesheet to those a page is linked by.
func addRules(ctx context.Context, rules, more []cssRule) ([]cssRule, error) {
	if err := treeparse.Keep(ctx, rulesSize(more)); err != nil {
		return nil, err
	}
	return append(rules, more...), nil
}

// withSheets is err as one that says nothing for good of the page's own text
// when that was read together with the stylesheets it links: with others the
// same text may do. A script the parser itself refuses has nothing to do with
// them.
func withSheets(err error, linked bool) error {
	if linked && treeparse.InReading(err) && errors.Is(err, treeparse.ErrTooComplex) {
		return fmt.Errorf("with the stylesheets it links: %v", err)
	}
	return err
}

// allUnread reports that there are sheets and none of them was read.
func (r *sheetRules) allUnread(sheets []string) bool {
	for _, s := range sheets {
		if !r.unread[s] {
			return false
		}
	}
	return len(sheets) > 0
}

// linkedRules are the rules of a stylesheet that a page links: those of its
// text or, when the parser refuses that, the ones the graph has.
func linkedRules(ctx context.Context, sheet string, src []byte) []cssRule {
	ctx = treeparse.OneFile(ctx) // what is kept of the stylesheet is not the page's
	r, _ := ctx.Value(sheetRulesKey{}).(*sheetRules)
	if r == nil {
		key := refusalKey(".css", src)
		if refused.getRead(key) != nil {
			return nil
		}
		rules, err := cssRules(ctx, sheet, src, 0)
		refused.noteRead(key, err)
		return rules
	}
	if rules, ok := r.read[sheetKey(sheet, src)]; ok {
		return rules
	}
	if !r.unread[sheet] {
		key := refusalKey(".css", src)
		err := refused.getRead(key)
		if err == nil {
			var rules []cssRule
			rules, err = cssRules(ctx, sheet, src, 0)
			refused.noteRead(key, err)
			if err == nil {
				noteSheet(ctx, sheet, src, rules)
				return rules
			}
		}
		if treeparse.Refused(err) {
			r.unread[sheet] = true
		}
	}
	return r.known(ctx, sheet)
}

// known are the rules the graph has of a stylesheet.
func (r *sheetRules) known(ctx context.Context, sheet string) []cssRule {
	if !r.locked {
		defer r.store.readLock(ctx)()
	}
	if r.store.db == nil {
		return nil
	}
	rows, err := r.store.q(ctx).QueryContext(ctx, `
		SELECT n.fqn, n.short_name, n.line_start, n.line_end FROM nodes n
		JOIN files f ON f.id = n.file_id
		WHERE f.path = ? AND n.kind = 'style' ORDER BY n.line_start, n.fqn`, sheet)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []cssRule
	for rows.Next() {
		var c cssRule
		if rows.Scan(&c.fqn, &c.selector, &c.lineStart, &c.lineEnd) == nil {
			c.targets = selectorTargets(c.selector)
			out = append(out, c)
		}
	}
	return out
}
