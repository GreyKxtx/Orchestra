package price

import "testing"

func equal(t *testing.T, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("got %d, want %d", got, want)
	}
}

type shop struct{ paid int }

func openShop() *shop { return &shop{} }

func (s *shop) pays(t *testing.T, sum int) {
	t.Helper()
	s.paid += sum
	equal(t, s.paid, sum)
}
