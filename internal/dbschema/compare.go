package dbschema

import (
	"cmp"
	"slices"
	"strings"
)

// Change is one difference between two readings of a schema. A field or an
// index that is renamed has its new name here, and From the one it had.
type Change struct {
	Table  string `json:"table"`
	Column string `json:"column,omitempty"`
	Index  string `json:"index,omitempty"`
	What   string `json:"what"` // see the values below
	From   string `json:"from,omitempty"`
}

// The values of Change.What.
const (
	ChangeAdded   = "added"
	ChangeRemoved = "removed"
	ChangeRenamed = "renamed" // or it only looks so, see Compare
	ChangeChanged = "changed"
)

// Compare tells what has changed in the databases, which are known by their ID.
// What was not read is no change: look at Whole for that. A field counts as
// renamed when one of the same definition stands in its place, and so does an
// index. That is a guess: a field may have been dropped with all it held and
// another one added, and a person is to be told that it may be a rename.
func Compare(before, after []Database) []Change {
	var out []Change
	ids := map[string]int{}
	for i := range before {
		ids[before[i].ID] = i
	}
	order := []string{}
	pairs := map[string][2]*Database{}
	for i := range before {
		order = append(order, before[i].ID)
		pairs[before[i].ID] = [2]*Database{&before[i], {}}
	}
	for i := range after {
		db := &after[i]
		if n, ok := ids[db.ID]; ok {
			pairs[db.ID] = [2]*Database{&before[n], db}
			continue
		}
		order = append(order, db.ID)
		pairs[db.ID] = [2]*Database{{}, db}
	}
	slices.Sort(order)
	for _, id := range slices.Compact(order) {
		changes := compareTables(pairs[id][0], pairs[id][1])
		slices.SortStableFunc(changes, func(a, b Change) int {
			return cmp.Or(strings.Compare(a.Table, b.Table), strings.Compare(a.Column, b.Column), strings.Compare(a.Index, b.Index),
				strings.Compare(a.What, b.What), strings.Compare(a.From, b.From))
		})
		out = append(out, changes...)
	}
	return out
}

func compareTables(before, after *Database) (out []Change) {
	dialect := cmp.Or(after.Dialect, before.Dialect)
	if before.Dialect != after.Dialect && before.ID == after.ID {
		dialect = "" // the names of both have to be found
	}
	was := map[string]*Table{}
	for i := range before.Tables {
		was[foldAs(dialect, before.Tables[i].Name)] = &before.Tables[i]
	}
	for i := range after.Tables {
		t := &after.Tables[i]
		key := foldAs(dialect, t.Name)
		old := was[key]
		if old == nil {
			out = append(out, Change{Table: t.Name, What: ChangeAdded})
			continue
		}
		delete(was, key)
		out = append(out, compareTable(dialect, old, t)...)
	}
	for i := range before.Tables {
		if t := &before.Tables[i]; was[foldAs(dialect, t.Name)] == t {
			out = append(out, Change{Table: t.Name, What: ChangeRemoved})
		}
	}
	return out
}

func compareTable(dialect string, before, after *Table) (out []Change) {
	fold := func(name string) string { return foldAs(dialect, name) }
	had, has := map[string]*Column{}, map[string]bool{}
	for i := range before.Columns {
		had[fold(before.Columns[i].Name)] = &before.Columns[i]
	}
	for i := range after.Columns {
		has[fold(after.Columns[i].Name)] = true
	}
	// Between two fields that stayed, those that went and those that came are
	// the same ones when there are as many, one like the other.
	runs := func(columns []Column, stayed func(name string) bool) (out [][]*Column, after []string) {
		out, after = [][]*Column{nil}, []string{""}
		for i := range columns {
			if name := fold(columns[i].Name); stayed(name) {
				out, after = append(out, nil), append(after, name)
			} else {
				out[len(out)-1] = append(out[len(out)-1], &columns[i])
			}
		}
		return out, after
	}
	gone, afterGone := runs(before.Columns, func(name string) bool { return has[name] })
	came, afterCame := runs(after.Columns, func(name string) bool { return had[name] != nil })
	at := map[string]int{}
	for i, name := range afterGone {
		at[name] = i
	}
	renamed := map[string]string{} // new names by the old, folded
	taken := map[*Column]bool{}
	for i, list := range came {
		old := gone[at[afterCame[i]]]
		alike := len(old) == len(list)
		for k := 0; alike && k < len(list); k++ {
			alike = sameColumn(old[k], list[k])
		}
		for k, c := range list {
			if alike {
				renamed[fold(old[k].Name)] = c.Name
				taken[old[k]] = true
				out = append(out, Change{Table: after.Name, Column: c.Name, What: ChangeRenamed, From: old[k].Name})
			} else {
				out = append(out, Change{Table: after.Name, Column: c.Name, What: ChangeAdded})
			}
		}
	}
	for _, list := range gone {
		for _, c := range list {
			if !taken[c] {
				out = append(out, Change{Table: after.Name, Column: c.Name, What: ChangeRemoved})
			}
		}
	}
	for i := range after.Columns {
		c := &after.Columns[i]
		if old := had[fold(c.Name)]; old != nil && !sameColumn(old, c) {
			out = append(out, Change{Table: after.Name, Column: c.Name, What: ChangeChanged})
		}
	}

	// The rest of the former table, as its fields are called now.
	names := func(list []string) []string {
		list = slices.Clone(list)
		for i := range list {
			if to, ok := renamed[fold(list[i])]; ok && list[i] != "" {
				list[i] = to
			}
		}
		return list
	}
	links := func(list []Link, now bool) []string {
		var out []string
		for _, l := range list {
			if !now {
				l.Columns = names(l.Columns)
				if fold(l.Table) == fold(before.Name) {
					l.To = names(l.To)
				}
			}
			out = append(out, shapeOfLink(dialect, &l))
		}
		slices.Sort(out)
		return out
	}
	changed := !slices.Equal(foldAll(dialect, names(before.Key)), foldAll(dialect, after.Key)) || !slices.Equal(links(before.Links, false), links(after.Links, true)) ||
		before.Virtual != after.Virtual || before.WithoutRowid != after.WithoutRowid

	// An index is known by its name, and one without by what it is.
	type oldIndex struct {
		name, shape string
		seen        bool
	}
	var olds []*oldIndex
	byName, byShape := map[string]*oldIndex{}, map[string][]*oldIndex{}
	for _, x := range before.Indexes {
		x.Columns = names(x.Columns)
		x.Where = renameAll(dialect, x.Where, renamed)
		o := &oldIndex{name: x.Name, shape: shapeOfIndex(dialect, &x)}
		olds = append(olds, o)
		if x.Name != "" {
			byName[fold(x.Name)] = o
		}
		byShape[o.shape] = append(byShape[o.shape], o)
	}
	var fresh []*Index
	for i := range after.Indexes {
		x := &after.Indexes[i]
		if o := byName[fold(x.Name)]; x.Name != "" && o != nil {
			o.seen = true
			if o.shape != shapeOfIndex(dialect, x) {
				out = append(out, Change{Table: after.Name, Index: x.Name, What: ChangeChanged})
			}
			continue
		}
		fresh = append(fresh, x)
	}
	for _, x := range fresh {
		change := Change{Table: after.Name, Index: x.Name, What: ChangeAdded}
		same := byShape[shapeOfIndex(dialect, x)]
		for len(same) > 0 && (same[0].seen || (same[0].name == "") != (x.Name == "")) {
			same = same[1:]
		}
		byShape[shapeOfIndex(dialect, x)] = same
		if len(same) > 0 {
			same[0].seen = true
			change.What, change.From = ChangeRenamed, same[0].name
			if x.Name == "" {
				continue
			}
		}
		if x.Name == "" { // a rule of the table made it
			changed = true
			continue
		}
		out = append(out, change)
	}
	for _, o := range olds {
		switch {
		case o.seen:
		case o.name == "":
			changed = true
		default:
			out = append(out, Change{Table: after.Name, Index: o.name, What: ChangeRemoved})
		}
	}
	if changed {
		out = append(out, Change{Table: after.Name, What: ChangeChanged})
	}
	return out
}

// renameAll gives the names in a condition their new ones, all at once.
func renameAll(dialect, sql string, to map[string]string) string {
	if sql == "" || len(to) == 0 {
		return sql
	}
	toks, _ := lexFor(dialect, sql)
	for i, t := range toks {
		if isName(t) && !(i+1 < len(toks) && toks[i+1].text == "(") {
			if name, ok := to[foldAs(dialect, nameOf(dialect, t))]; ok {
				toks[i].text = name
			}
		}
	}
	return textOf(toks)
}

// sameColumn compares two fields but for their names.
func sameColumn(a, b *Column) bool {
	return strings.EqualFold(a.Type, b.Type) && a.NotNull == b.NotNull && a.Generated == b.Generated &&
		(a.Default == nil) == (b.Default == nil) && (a.Default == nil || *a.Default == *b.Default)
}

// sameTable compares two tables in all but the places, the order of what has
// none, and whether they were read whole.
func sameTable(dialect string, a, b *Table) bool {
	fold := func(name string) string { return foldAs(dialect, name) }
	if fold(a.Name) != fold(b.Name) || a.Virtual != b.Virtual || a.WithoutRowid != b.WithoutRowid ||
		len(a.Columns) != len(b.Columns) || len(a.Links) != len(b.Links) || len(a.Indexes) != len(b.Indexes) ||
		!slices.Equal(foldAll(dialect, a.Key), foldAll(dialect, b.Key)) {
		return false
	}
	for i := range a.Columns {
		if fold(a.Columns[i].Name) != fold(b.Columns[i].Name) || !sameColumn(&a.Columns[i], &b.Columns[i]) {
			return false
		}
	}
	shapes := func(t *Table) []string {
		out := make([]string, 0, len(t.Links)+len(t.Indexes))
		for i := range t.Links {
			out = append(out, shapeOfLink(dialect, &t.Links[i]))
		}
		for i := range t.Indexes {
			out = append(out, hashOf(fold(t.Indexes[i].Name))+shapeOfIndex(dialect, &t.Indexes[i]))
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(shapes(a), shapes(b))
}

func foldAll(dialect string, names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		if name != "" {
			out[i] = foldAs(dialect, name)
		}
	}
	return out
}

func shapeOfLink(dialect string, l *Link) string {
	h := newHash()
	h.add("link", foldAs(dialect, l.Table), l.OnDelete, l.OnUpdate)
	h.add(foldAll(dialect, l.Columns)...)
	h.add("to")
	h.add(foldAll(dialect, l.To)...)
	return h.sum()
}

// shapeOfIndex is all of an index but its name and its place.
func shapeOfIndex(dialect string, x *Index) string {
	h := newHash()
	flag := func(on bool) string {
		if on {
			return "1"
		}
		return ""
	}
	h.add("index", flag(x.Unique), flag(x.Partial), flag(x.Implicit), x.Method, foldSQL(dialect, x.Where))
	h.add(foldAll(dialect, x.Columns)...)
	h.add("options")
	for i := range x.Columns {
		option := ""
		if i < len(x.Options) {
			option = x.Options[i]
		}
		h.add(option)
	}
	return h.sum()
}

// foldSQL is a piece of SQL in which equal names are written alike.
func foldSQL(dialect, sql string) string {
	toks, ok := lexFor(dialect, sql)
	if !ok {
		return sql
	}
	h := newHash()
	for _, t := range toks {
		if isName(t) {
			h.add("n", foldAs(dialect, nameOf(dialect, t)))
		} else {
			h.add("t", t.text)
		}
	}
	return h.sum()
}
