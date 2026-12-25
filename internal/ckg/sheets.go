package ckg

import (
	"context"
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
func noteSheet(ctx context.Context, sheet string, src []byte, rules []cssRule) {
	if r, _ := ctx.Value(sheetRulesKey{}).(*sheetRules); r != nil {
		r.read[sheetKey(sheet, src)] = rules
	}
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
