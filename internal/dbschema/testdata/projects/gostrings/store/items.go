package store

import "database/sql"

func cheap(db *sql.DB, price int) (*sql.Rows, error) {
	return db.Query("SELECT id, name, colour FROM items WHERE price < ?", price)
}
