package dbschema

import "slices"

// histories says which folders of migrations are of one database. Two services
// of a repository may each have a table users, so a name both make is no sign of
// it. There are three:
//
//   - one does something to a table that it never makes, and the other makes it;
//   - a link of one leads to such a table;
//   - Flyway goes through both folders in one row, and no version is in both.
//
// Without a sign a history says nothing of the tables of another one.
type histories struct {
	p        *project
	dbs      []Database // one for each folder, in the same order
	folders  []migrationFolder
	next     []int           // to the first one of the same database
	may      map[[2]int]bool // it is one of several, and not known which; by the first ones
	versions []map[string]bool
	byID     map[string]int
}

// histories compares the folders of migrations; l has nothing but them.
func (l *lookup) histories(folders []migrationFolder, steps []*source) *histories {
	h := &histories{p: l.p, dbs: l.dbs, folders: folders, may: map[[2]int]bool{}, versions: make([]map[string]bool, len(folders)), byID: map[string]int{}}
	for i := range h.dbs {
		h.next = append(h.next, i)
		h.byID[h.dbs[i].ID] = i
	}
	if len(steps) < 2 {
		return h
	}
	// Where only one makes the table it is clear at once. The others are asked
	// after that, for one of the makers may be known by another table.
	type choice struct {
		of   int
		from []int
	}
	var open []choice
	for i, s := range steps {
		if l.p.stopped() {
			return h
		}
		for _, found := range l.others(i, s) {
			from := make([]int, 0, len(found))
			for _, at := range found {
				if a, b := h.dbs[i].Dialect, h.dbs[at.db].Dialect; (a == b || a == "" || b == "") && !slices.Contains(from, at.db) {
					from = append(from, at.db)
				}
			}
			if len(from) == 1 {
				h.join(i, from[0])
			} else if len(from) > 1 {
				open = append(open, choice{i, from})
			}
		}
	}
	for _, c := range open {
		if l.p.stopped() {
			return h
		}
		if slices.ContainsFunc(c.from, func(n int) bool { return h.first(n) == h.first(c.of) }) {
			continue
		}
		near := -1
		var nearest []int
		for _, n := range c.from {
			switch together := sharedFolders(h.dbs[n].ID, h.dbs[c.of].ID); {
			case together > near:
				near, nearest = together, []int{n}
			case together == near:
				nearest = append(nearest, n)
			}
		}
		if len(nearest) == 1 {
			h.join(c.of, nearest[0])
			continue
		}
		for _, n := range nearest {
			h.may[[2]int{c.of, n}] = true
		}
	}
	may := map[[2]int]bool{}
	for pair := range h.may {
		a, b := h.first(pair[0]), h.first(pair[1])
		may[[2]int{a, b}], may[[2]int{b, a}] = true, true
	}
	h.may = may
	return h
}

// others gives, for each table that a history has to do with and does not make,
// who makes it.
func (l *lookup) others(i int, s *source) (out [][]tableAt) {
	own := func(at tableAt) bool { return at.db == i }
	add := func(found []tableAt) {
		if len(found) > 0 && !slices.ContainsFunc(found, own) {
			out = append(out, found)
		}
	}
	for k := range s.left.changed {
		if c := &s.left.changed[k]; !isOwnTable(c.Name) {
			add(l.findAny(c.Name))
		}
	}
	for _, g := range s.left.gone {
		if g.kind != goneIndex {
			if !isOwnTable(g.name) {
				add(l.findDropped(g))
			}
			if g.to != "" { // it becomes the one the other makes
				add(l.findAny(g.to))
			}
			continue
		}
		// An index of a table that both make may be one of its own.
		add(slices.DeleteFunc(slices.Clone(l.findDropped(g)), func(at tableAt) bool {
			return !own(at) && slices.ContainsFunc(l.findAny(at.table.Name), own)
		}))
	}
	for k := range l.dbs[i].Tables {
		for _, link := range l.dbs[i].Tables[k].Links {
			add(l.find(link.Table))
		}
	}
	return out
}

func (h *histories) first(i int) int {
	for h.next[i] != i {
		h.next[i] = h.next[h.next[i]]
		i = h.next[i]
	}
	return i
}

func (h *histories) join(a, b int) { h.next[h.first(a)] = h.first(b) }

// apart reports whether two databases are two histories without a sign that
// they are one. Any other number than that of a history is apart from none.
func (h *histories) apart(a, b int) bool {
	if a == b || a < 0 || b < 0 || a >= len(h.next) || b >= len(h.next) {
		return false
	}
	x, y := h.first(a), h.first(b)
	return x != y && !h.may[[2]int{x, y}] && !h.inOneRow(a, b)
}

// inOneRow reports whether Flyway may go through both folders as one history: it
// refuses two steps with one version.
func (h *histories) inOneRow(a, b int) bool {
	f, o := &h.folders[a], &h.folders[b]
	if f.tool != ToolFlyway || o.tool != ToolFlyway || !f.countsWith(o.id) {
		return false
	}
	for _, i := range []int{a, b} {
		if h.versions[i] == nil {
			h.versions[i] = map[string]bool{}
			for _, m := range h.folders[i].files {
				if m.way == wayUp {
					h.versions[i][m.key()] = true
				}
			}
		}
	}
	for version := range h.versions[a] {
		if h.versions[b][version] {
			return false
		}
	}
	return true
}

// of is the number of the history a database was made by, -1 when it was not.
func (h *histories) of(db *Database) int {
	if i, ok := h.byID[db.ID]; ok && db.From == "migrations" {
		return i
	}
	return -1
}
