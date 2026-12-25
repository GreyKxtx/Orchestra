package client

import "net/http"

func Orders() (*http.Response, error) {
	return http.Get("http://localhost:3000/api/orders")
}
