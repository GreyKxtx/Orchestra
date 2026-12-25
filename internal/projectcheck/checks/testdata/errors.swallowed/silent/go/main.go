package main

import (
	"fmt"
	"os"
	"strconv"

	"example.com/app/store"
)

func main() {
	// Without a number it is the first.
	n, _ := strconv.Atoi(os.Args[1])
	name, known := store.Find(n)
	fmt.Println(name, known)
	other, _ := store.Find(n + 1)
	fmt.Println(other)
	_ = store.Save(name)

	file, err := os.Open(name)
	if err != nil {
		os.Exit(1)
	}
	defer file.Close()
	if err = store.Save(name); err == nil {
		err = store.Save(other)
	}
	fmt.Println(err)
}
