// Package store keeps names.
package store

import "errors"

// Find gives a name, and whether there is one.
func Find(n int) (string, bool) {
	return "a", n >= 0
}

// Save keeps a name.
func Save(name string) error {
	if name == "" {
		return errors.New("no name")
	}
	return nil
}
