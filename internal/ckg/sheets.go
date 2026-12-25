package ckg

import (
	"context"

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
	// unread are the stylesheets not read this time, whatever the reason.
	unread map[string]bool
}

type sheetRulesKey struct{}

func (s *Store) newSheetRules(locked bool) *sheetRules {
	return &sheetRules{store: s, locked: locked, unread: map[string]bool{}}
}

func withSheetRules(ctx context.Context, r *sheetRules) context.Context {
	return context.WithValue(ctx, sheetRulesKey{}, r)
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
		rules, _ := cssRules(ctx, sheet, src, 0)
		return rules
	}
	if !r.unread[sheet] {
		key := refusalKey(".css", src)
		err := r.store.refused.get(key)
		if err == nil {
			var rules []cssRule
			if rules, err = cssRules(ctx, sheet, src, 0); err == nil {
				return rules
			}
			r.store.refused.note(key, err)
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
