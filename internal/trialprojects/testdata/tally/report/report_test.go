package report

import (
	"reflect"
	"strings"
	"testing"

	"example.test/tally/ledger"
)

const text = `2024-03-01 Pay
  assets:bank  1000
  income:work

2024-03-02 Market
  expenses:food  30
  assets:bank

2024-03-05 Rent
  expenses:home  600
  assets:bank

2024-04-01 Market
  expenses:food  25
  assets:cash
`

func entries(t *testing.T) []ledger.Entry {
	t.Helper()
	list, mistakes := ledger.Parse(strings.NewReader(text))
	if len(mistakes) > 0 {
		t.Fatal(mistakes)
	}
	return list
}

func TestBalance(t *testing.T) {
	got := Balance(entries(t), "assets")
	want := Table{Rows: []Row{{"assets", 34500}, {"assets:bank", 37000}, {"assets:cash", -2500}}, Total: 34500}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if all := Balance(entries(t), ""); all.Total != 0 {
		t.Errorf("everything adds up to %s", all.Total)
	}
}

func TestMonth(t *testing.T) {
	got := Month(entries(t), 2024, 3)
	want := Table{Rows: []Row{{"home", 60000}, {"food", 3000}}, Total: 63000}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestWrite(t *testing.T) {
	var out strings.Builder
	table := Month(entries(t), 2024, 3)
	table.Bars = true
	if err := table.Write(&out); err != nil {
		t.Fatal(err)
	}
	want := "home   600.00  " + strings.Repeat("█", 30) + "\nfood    30.00  █\n-------------\ntotal  630.00\n"
	if out.String() != want {
		t.Errorf("got\n%s\nwant\n%s", out.String(), want)
	}
}
