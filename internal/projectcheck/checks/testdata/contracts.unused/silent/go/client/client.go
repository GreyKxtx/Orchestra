package client

import (
	"fmt"
	"net/http"
)

func User(id int) (*http.Response, error) {
	return http.Get(fmt.Sprintf("http://localhost:3000/api/users/%d", id))
}

func Orders() (*http.Response, error) {
	return http.Post("http://localhost:3000/api/orders", "application/json", nil)
}
