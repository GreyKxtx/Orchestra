package parcel

import (
	"errors"
	"testing"
	"time"
)

func TestMove(t *testing.T) {
	at := time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		from, to State
		ok       bool
	}{
		{Accepted, Sorted, true},
		{Accepted, Delivered, false},
		{OnTheWay, Sorted, true},
		{Delivered, Returned, false},
		{Returned, Accepted, false},
	}
	for _, tt := range tests {
		got, err := Parcel{State: tt.from, CourierID: 7}.Move(tt.to, at)
		if tt.ok != (err == nil) {
			t.Errorf("%s to %s: %v", tt.from, tt.to, err)
		}
		if err != nil && !errors.Is(err, ErrState) {
			t.Errorf("%s to %s: another error: %v", tt.from, tt.to, err)
		}
		if tt.ok && (got.State != tt.to || !got.UpdatedAt.Equal(at)) {
			t.Errorf("%s to %s: %+v", tt.from, tt.to, got)
		}
	}
}

func TestMoveBackToSortedDropsTheCourier(t *testing.T) {
	got, err := Parcel{State: OnTheWay, CourierID: 7}.Move(Sorted, time.Now())
	if err != nil || got.CourierID != 0 {
		t.Errorf("courier %d, %v", got.CourierID, err)
	}
}

func TestValidate(t *testing.T) {
	good := Parcel{Number: "A-1", Recipient: "Somebody", Address: "Main street 1", Grams: 500}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Parcel){
		"number":    func(p *Parcel) { p.Number = " " },
		"recipient": func(p *Parcel) { p.Recipient = "" },
		"address":   func(p *Parcel) { p.Address = "" },
		"weightless": func(p *Parcel) {
			p.Grams = 0
		},
		"too heavy": func(p *Parcel) { p.Grams = maxGrams + 1 },
	} {
		p := good
		change(&p)
		if p.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
