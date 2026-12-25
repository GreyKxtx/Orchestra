package main

import (
	"fmt"
	"os"
	"strconv"

	"example.com/app/store"
)

func main() {
	n, _ := strconv.Atoi(os.Args[1])
	name, _ := store.Load(n)
	fmt.Println(name)

	err := store.Save(name)
	err = store.Save(name + "2")
	if err != nil {
		os.Exit(1)
	}
}
