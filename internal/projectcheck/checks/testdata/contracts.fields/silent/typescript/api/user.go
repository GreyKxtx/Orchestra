package api

// User is what a client gets.
type User struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Hash  string `json:"-"`
	Age   int    `json:"age,omitempty"`
	Note  string `json:"note,omitempty"`
}
