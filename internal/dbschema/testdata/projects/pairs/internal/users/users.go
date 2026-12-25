package users

import (
	"context"
	"database/sql"

	_ "github.com/lib/pq"
)

type Store struct{ db *sql.DB }

func (s *Store) ByEmail(ctx context.Context, email string) (id int64, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT id FROM users WHERE email = $1", email).Scan(&id)
	return id, err
}

func (s *Store) Names(ctx context.Context) (*sql.Rows, error) {
	return s.db.QueryContext(ctx, `
		SELECT u.name, p.title
		FROM users u JOIN posts p ON p.user_id = u.id`)
}

func (s *Store) Search(ctx context.Context, where string) (*sql.Rows, error) {
	return s.db.QueryContext(ctx, "SELECT id, nick FROM users WHERE "+where)
}
