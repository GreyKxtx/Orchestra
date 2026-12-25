package main

import "os"

func main() {
	token := os.Getenv("API_TOKEN")
	password := "change-me"
	run(token, password)
}
