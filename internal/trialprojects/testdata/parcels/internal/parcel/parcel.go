// Package parcel knows what a parcel is and how its state may change.
package parcel

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// State is where a parcel is on its way.
type State string

const (
	Accepted  State = "accepted"
	Sorted    State = "sorted"
	OnTheWay  State = "on_the_way"
	Delivered State = "delivered"
	Returned  State = "returned"
)

// next lists the states a parcel can go to.
var next = map[State][]State{
	Accepted: {Sorted, Returned},
	Sorted:   {OnTheWay, Returned},
	OnTheWay: {Delivered, Sorted, Returned},
}

// Parcel is one box with an address.
type Parcel struct {
	ID        int64     `json:"id"`
	Number    string    `json:"number"`
	Recipient string    `json:"recipient"`
	Address   string    `json:"address"`
	Grams     int       `json:"grams"`
	State     State     `json:"state"`
	CourierID int64     `json:"courier_id,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ErrState is a change that a parcel in its state cannot make.
var ErrState = errors.New("the parcel cannot go to this state")

const maxGrams = 30_000

// Validate checks a parcel that a shop wants to send.
func (p Parcel) Validate() error {
	switch {
	case strings.TrimSpace(p.Number) == "":
		return errors.New("number is required")
	case strings.TrimSpace(p.Recipient) == "":
		return errors.New("recipient is required")
	case strings.TrimSpace(p.Address) == "":
		return errors.New("address is required")
	case p.Grams <= 0 || p.Grams > maxGrams:
		return fmt.Errorf("grams must be between 1 and %d", maxGrams)
	}
	return nil
}

// Move gives the parcel in its new state.
func (p Parcel) Move(to State, at time.Time) (Parcel, error) {
	for _, s := range next[p.State] {
		if s == to {
			p.State = to
			p.UpdatedAt = at
			if to == Sorted {
				p.CourierID = 0
			}
			return p, nil
		}
	}
	return p, fmt.Errorf("%w: from %s to %s", ErrState, p.State, to)
}

// Done reports whether nothing more can happen to the parcel.
func (p Parcel) Done() bool {
	return len(next[p.State]) == 0
}
