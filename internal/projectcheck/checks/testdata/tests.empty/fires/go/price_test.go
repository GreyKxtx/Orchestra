package price

import "testing"

func TestTotal(t *testing.T) {
	Total(2, 50)
}

func TestShop(t *testing.T) {
	open(t)
	Pay(3)
}
