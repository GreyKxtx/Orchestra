package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"example.test/parcels/internal/parcel"
)

// ErrDuplicate means the number is taken.
var ErrDuplicate = errors.New("a parcel with this number exists")

const columns = "id, number, recipient, address, grams, state, COALESCE(courier_id, 0), updated_at"

// Filter chooses parcels for a list.
type Filter struct {
	State     parcel.State
	CourierID int64
	Before    int64 // id of the last parcel of the page before
	Limit     int
}

// Event is one change in the life of a parcel.
type Event struct {
	State parcel.State `json:"state"`
	At    time.Time    `json:"at"`
}

// AddParcel saves a new parcel and gives it its id.
func (s *Store) AddParcel(ctx context.Context, p parcel.Parcel) (parcel.Parcel, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			"INSERT INTO parcels (number, recipient, address, grams, state, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
			p.Number, p.Recipient, p.Address, p.Grams, p.State, p.UpdatedAt.Unix())
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return ErrDuplicate
			}
			return err
		}
		if p.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		return addEvent(ctx, tx, p)
	})
	return p, err
}

// Parcel finds a parcel by its number.
func (s *Store) Parcel(ctx context.Context, number string) (parcel.Parcel, error) {
	return scanParcel(s.db.QueryRowContext(ctx, "SELECT "+columns+" FROM parcels WHERE number = ?", number))
}

// Parcels lists parcels, the newest first.
func (s *Store) Parcels(ctx context.Context, f Filter) ([]parcel.Parcel, error) {
	where, args := []string{"1 = 1"}, []any{}
	if f.State != "" {
		where, args = append(where, "state = ?"), append(args, f.State)
	}
	if f.CourierID != 0 {
		where, args = append(where, "courier_id = ?"), append(args, f.CourierID)
	}
	if f.Before != 0 {
		where, args = append(where, "id < ?"), append(args, f.Before)
	}
	query := "SELECT " + columns + " FROM parcels WHERE " + strings.Join(where, " AND ") + " ORDER BY id DESC LIMIT ?"
	rows, err := s.db.QueryContext(ctx, query, append(args, f.Limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []parcel.Parcel{}
	for rows.Next() {
		p, err := scanParcel(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// UpdateParcel reads a parcel, lets change make a new one of it and saves that.
func (s *Store) UpdateParcel(ctx context.Context, number string, change func(parcel.Parcel) (parcel.Parcel, error)) (parcel.Parcel, error) {
	var p parcel.Parcel
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		old, err := scanParcel(tx.QueryRowContext(ctx, "SELECT "+columns+" FROM parcels WHERE number = ?", number))
		if err != nil {
			return err
		}
		if p, err = change(old); err != nil {
			return err
		}
		var courier any
		if p.CourierID != 0 {
			courier = p.CourierID
		}
		if _, err := tx.ExecContext(ctx, "UPDATE parcels SET state = ?, courier_id = ?, updated_at = ? WHERE id = ?",
			p.State, courier, p.UpdatedAt.Unix(), p.ID); err != nil {
			return err
		}
		if p.State == old.State {
			return nil
		}
		return addEvent(ctx, tx, p)
	})
	return p, err
}

// Events gives the way of a parcel from the start.
func (s *Store) Events(ctx context.Context, parcelID int64) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT state, at FROM events WHERE parcel_id = ? ORDER BY at, id", parcelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Event{}
	for rows.Next() {
		var e Event
		var at int64
		if err := rows.Scan(&e.State, &at); err != nil {
			return nil, err
		}
		e.At = time.Unix(at, 0).UTC()
		list = append(list, e)
	}
	return list, rows.Err()
}

func addEvent(ctx context.Context, tx *sql.Tx, p parcel.Parcel) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO events (parcel_id, state, at) VALUES (?, ?, ?)", p.ID, p.State, p.UpdatedAt.Unix())
	return err
}

func scanParcel(row interface{ Scan(...any) error }) (parcel.Parcel, error) {
	var p parcel.Parcel
	var at int64
	err := row.Scan(&p.ID, &p.Number, &p.Recipient, &p.Address, &p.Grams, &p.State, &p.CourierID, &at)
	p.UpdatedAt = time.Unix(at, 0).UTC()
	return p, notFound(err)
}
