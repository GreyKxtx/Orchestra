package client

import "net/http"

const orders = "http://localhost:3000/api/orders"

func Orders() (*http.Response, error) {
	return http.Get(orders)
}

func Totals() (*http.Response, error) {
	return http.Get(orders + "/totals")
}
