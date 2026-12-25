package price

import "testing"

func TestTotal(t *testing.T) {
	equal(t, Total(2, 50), 100)
}

func TestShop(t *testing.T) {
	s := openShop()
	s.pays(t, 3)
}

func TestDiscount(t *testing.T) {
	for _, sum := range []int{0, 10} {
		t.Run("small", func(t *testing.T) {
			if got := Discount(sum); got != 0 {
				t.Errorf("Discount(%d) = %d", sum, got)
			}
		})
	}
}
