package bank

import "database/sql"

func prepare(db *sql.DB) error {
	_, err := db.Exec("CREATE TABLE IF NOT EXISTS schema_migrations (version bigint NOT NULL PRIMARY KEY)")
	return err
}

func owner(db *sql.DB, id int) *sql.Row {
	return db.QueryRow("SELECT owner FROM accounts WHERE id = ?", id)
}
