package api

// Base is in everything.
type Base struct {
	ID  string `json:"id"`
	Age int    `json:"age"`
}

// User is a Base with a name.
type User struct {
	Base
	Name  string `json:"name"`
	Email string `json:"email"`
}
