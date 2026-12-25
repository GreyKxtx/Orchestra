package ledger

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Amount is money in cents.
type Amount int64

// ParseAmount reads "12", "12.5", "-3.40" and "1 250.00".
func ParseAmount(s string) (Amount, error) {
	text := strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	negative := strings.HasPrefix(text, "-")
	text = strings.TrimPrefix(text, "-")
	whole, cents, _ := strings.Cut(text, ".")
	if len(cents) > 2 || whole == "" {
		return 0, fmt.Errorf("%q is not an amount", s)
	}
	for len(cents) < 2 {
		cents += "0"
	}
	n, err := strconv.ParseUint(whole+cents, 10, 63)
	if err != nil || n > math.MaxInt64 {
		return 0, fmt.Errorf("%q is not an amount", s)
	}
	if negative {
		return -Amount(n), nil
	}
	return Amount(n), nil
}

func (a Amount) String() string {
	sign := ""
	if a < 0 {
		sign, a = "-", -a
	}
	return fmt.Sprintf("%s%d.%02d", sign, a/100, a%100)
}
