// Package store keeps names.
package store

import "errors"

// Load gives a name.
func Load(n int) (string, error) {
	if n < 0 {
		return "", errors.New("no such name")
	}
	return "a", nil
}

// Save keeps a name.
func Save(name string) error {
	if name == "" {
		return errors.New("no name")
	}
	return nil
}
