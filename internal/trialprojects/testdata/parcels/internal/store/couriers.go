package store

import (
	"context"
)

// Courier takes parcels to people.
type Courier struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Phone  string `json:"phone"`
	Active int    `json:"active"` // parcels on the way
}

// AddCourier saves a courier.
func (s *Store) AddCourier(ctx context.Context, c Courier) (Courier, error) {
	res, err := s.db.ExecContext(ctx, "INSERT INTO couriers (name, phone) VALUES (?, ?)", c.Name, c.Phone)
	if err != nil {
		return c, err
	}
	c.ID, err = res.LastInsertId()
	return c, err
}

// Courier finds a courier by id.
func (s *Store) Courier(ctx context.Context, id int64) (Courier, error) {
	c := Courier{ID: id}
	err := s.db.QueryRowContext(ctx, `
		SELECT c.name, c.phone, COUNT(p.id)
		FROM couriers c LEFT JOIN parcels p ON p.courier_id = c.id AND p.state = 'on_the_way'
		WHERE c.id = ? GROUP BY c.id`, id).Scan(&c.Name, &c.Phone, &c.Active)
	return c, notFound(err)
}

// Couriers lists all couriers with what each of them carries.
func (s *Store) Couriers(ctx context.Context) ([]Courier, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.name, c.phone, COUNT(p.id)
		FROM couriers c LEFT JOIN parcels p ON p.courier_id = c.id AND p.state = 'on_the_way'
		GROUP BY c.id ORDER BY c.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Courier{}
	for rows.Next() {
		var c Courier
		if err := rows.Scan(&c.ID, &c.Name, &c.Phone, &c.Active); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}
