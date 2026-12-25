package store

import (
	"database/sql"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS items (
	id   INTEGER PRIMARY KEY,
	name TEXT NOT NULL
);`

var added = []struct{ table, column, definition string }{
	{"items", "price", "INTEGER NOT NULL DEFAULT 0"},
	{"items", "note", "TEXT"},
}

func open(db *sql.DB) error {
	if _, err := db.Exec("DROP TABLE IF EXISTS items"); err != nil {
		return err
	}
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	for _, c := range added {
		if _, err := db.Exec("ALTER TABLE " + c.table + " ADD COLUMN " + c.column + " " + c.definition); err != nil {
			return err
		}
	}
	return nil
}
